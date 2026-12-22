package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"panel/internal/provider"
	"panel/internal/server/nodehub"
	"panel/internal/store"
	"panel/internal/vault"
	"panel/internal/version"
)

func newLocalTestServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	v, err := vault.LoadOrInit(dir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(st, provider.NewMock(dir))
	t.Cleanup(func() {
		srv.Close()
		_ = st.Close()
	})
	return srv
}

func TestVersionCommitAndOutdatedUpgradeFilter(t *testing.T) {
	origVer, origCommit := version.Version, version.Commit
	t.Cleanup(func() { version.Version, version.Commit = origVer, origCommit })
	version.Version = "v1.0.1"
	version.Commit = "abc1234567"

	// 1. fillLocalNodeIP sets AgentVersion + short AgentCommit
	r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/v1/nodes", nil)
	n := &nodehub.NodeInfo{ID: "local", IsLocal: true}
	fillLocalNodeIP(r, n)
	if n.AgentVersion != "v1.0.1" || n.AgentCommit != "abc1234" {
		t.Fatalf("unexpected local node version/commit: %s / %s", n.AgentVersion, n.AgentCommit)
	}

	// 2. filterNodesForUpgrade skips local, offline, and up-to-date when onlyOutdated=true
	nodes := []nodehub.NodeInfo{
		{ID: "local", Name: "master", IsLocal: true, Status: "online", AgentVersion: "v1.0.0"},
		{ID: "n_off", Name: "offline", Status: "offline", AgentVersion: "v1.0.0"},
		{ID: "n_old_ver", Name: "old-ver", Status: "online", AgentVersion: "v1.0.0", AgentCommit: "1111111"},
		{ID: "n_old_sha", Name: "old-sha", Status: "online", AgentVersion: "v1.0.1", AgentCommit: "2222222"},
		{ID: "n_cur", Name: "current", Status: "online", AgentVersion: "v1.0.1", AgentCommit: "abc1234"},
	}

	targets, skipped := filterNodesForUpgrade(nodes, true, nil, version.Version, version.ShortCommit())
	if len(targets) != 2 || targets[0].ID != "n_old_ver" || targets[1].ID != "n_old_sha" {
		t.Fatalf("unexpected outdated targets: %+v", targets)
	}
	if len(skipped) != 1 || skipped[0].ID != "n_cur" {
		t.Fatalf("unexpected skipped nodes: %+v", skipped)
	}

	// 3. explicit node_ids filters strictly
	targetsByID, _ := filterNodesForUpgrade(nodes, false, []string{"n_cur"}, version.Version, version.ShortCommit())
	if len(targetsByID) != 1 || targetsByID[0].ID != "n_cur" {
		t.Fatalf("unexpected targeted nodes: %+v", targetsByID)
	}

	// 4. handleSystemVersion includes commit field
	s := newLocalTestServer(t)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/system/version", nil)
	s.handleSystemVersion(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"commit":"abc1234"`) {
		t.Fatalf("expected commit in system/version response, got %d %s", rr.Code, rr.Body.String())
	}

	// 5. handleAgentInstallScript pins stable self-signed FP for IP hosts even when ACME is active,
	//    and omits --tls-sha256 for domain hosts when ACME (non-self-signed) is active.
	s.SetSelfSignedFingerprint("deadbeefself")
	s.SetTLSInfo(true, false, "cafebabeacme")
	nid, tok, err := s.hub.CreatePendingNode("ip-test-node", "203.0.113.10")
	if err != nil {
		t.Fatal(err)
	}
	rrIP := httptest.NewRecorder()
	reqIP := httptest.NewRequest(http.MethodGet, "https://203.0.113.10:18888/api/v1/agent/install.sh?node_id="+nid+"&token="+tok, nil)
	reqIP.Host = "203.0.113.10:18888"
	s.handleAgentInstallScript(rrIP, reqIP)
	if rrIP.Code != http.StatusOK || !strings.Contains(rrIP.Body.String(), "--tls-sha256 deadbeefself") {
		t.Fatalf("expected IP install script to pin self-signed FP, got %d %s", rrIP.Code, rrIP.Body.String())
	}
	rrDom := httptest.NewRecorder()
	reqDom := httptest.NewRequest(http.MethodGet, "https://panel.example.com:18888/api/v1/agent/install.sh?node_id="+nid+"&token="+tok, nil)
	reqDom.Host = "panel.example.com:18888"
	s.handleAgentInstallScript(rrDom, reqDom)
	if rrDom.Code != http.StatusOK || strings.Contains(rrDom.Body.String(), "--tls-sha256") {
		t.Fatalf("expected domain ACME install script to omit --tls-sha256, got %d %s", rrDom.Code, rrDom.Body.String())
	}
}
