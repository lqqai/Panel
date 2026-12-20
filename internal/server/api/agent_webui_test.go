package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"panel/internal/agentcore/hostsys"
	"panel/internal/auth"
	"panel/internal/provider"
	"panel/internal/store"
	"panel/internal/vault"
)

func TestAgentInstallScriptStandaloneWebUI(t *testing.T) {
	hostsys.ForceMock = true
	defer func() { hostsys.ForceMock = false }()

	t.Setenv("PANEL_INIT_PASS", "AgentWebPass123!")
	dir := t.TempDir()
	v, err := vault.LoadOrInit(dir)
	if err != nil {
		t.Fatalf("vault init: %v", err)
	}
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatalf("store open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	srv := NewServer(st, provider.NewMock(dir))
	defer srv.Close()
	h := srv.Router(true)

	nid, tok, err := srv.hub.CreatePendingNode("edge-1", "203.0.113.20")
	if err != nil {
		t.Fatalf("CreatePendingNode: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/agent/install.sh?token=%s&node_id=%s", tok, nid), nil)
	req.Host = "master.example.com:18888"
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("install.sh status=%d body=%s", rr.Code, rr.Body.String())
	}
	script := rr.Body.String()
	for _, want := range []string{
		"PANEL_WEB_PORT=18888",
		"ln -sf /opt/panel/panel-agent /usr/local/bin/panel",
		`ufw allow "18888/tcp"`,
		"sha256sum /opt/panel/panel-agent.new",
		"mv -f /opt/panel/panel-agent.new /opt/panel/panel-agent",
		"EnvironmentFile=/etc/panel-agent/env",
		"ExecStopPost=",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("install.sh missing %q:\n%s", want, script)
		}
	}
}

func TestAgentServerStandaloneRouterAndWebPortOverview(t *testing.T) {
	hostsys.ForceMock = true
	defer func() { hostsys.ForceMock = false }()

	t.Setenv("PANEL_INIT_PASS", "NodeWebPass123!")
	dir := t.TempDir()
	v, err := vault.LoadOrInit(dir)
	if err != nil {
		t.Fatalf("vault init: %v", err)
	}
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatalf("store open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	// 1. Standalone AgentServer.Router(true) serves health & auth cleanly
	agentSrv := NewAgentServer(st, provider.NewMock(dir))
	defer agentSrv.Close()
	agentRouter := agentSrv.Router(true)

	rrH := httptest.NewRecorder()
	reqH := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	reqH.RemoteAddr = "127.0.0.1:12345"
	agentRouter.ServeHTTP(rrH, reqH)
	if rrH.Code != http.StatusOK {
		t.Fatalf("agent loopback /api/v1/health status=%d body=%s", rrH.Code, rrH.Body.String())
	}

	rrExt := httptest.NewRecorder()
	agentRouter.ServeHTTP(rrExt, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
	if rrExt.Code != http.StatusNotFound {
		t.Fatalf("agent non-loopback /api/v1/health without entrance status=%d, want 404", rrExt.Code)
	}

	rrMe := httptest.NewRecorder()
	agentRouter.ServeHTTP(rrMe, httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil))
	if rrMe.Code != http.StatusUnauthorized {
		t.Fatalf("agent unauth /api/v1/auth/me status=%d, want 401", rrMe.Code)
	}

	// 2. Master records agent web_port and exposes panel_url in /api/v1/nodes/overview
	masterDir := t.TempDir()
	mv, err := vault.LoadOrInit(masterDir)
	if err != nil {
		t.Fatalf("master vault: %v", err)
	}
	mst, err := store.Open(masterDir, mv)
	if err != nil {
		t.Fatalf("master store: %v", err)
	}
	t.Cleanup(func() { _ = mst.Close() })
	_ = mst.SetSetting("entrance_code", "abc123", false)

	masterSrv := NewServer(mst, provider.NewMock(masterDir))
	defer masterSrv.Close()
	masterSrv.SetTLSInfo(true, true, "deadbeef")

	nid, tok, err := masterSrv.hub.CreatePendingNode("remote-node", "203.0.113.20")
	if err != nil {
		t.Fatalf("CreatePendingNode: %v", err)
	}
	wsSrv := httptest.NewServer(http.HandlerFunc(masterSrv.hub.HandleAgentWS))
	defer wsSrv.Close()

	wsURL := "ws" + strings.TrimPrefix(wsSrv.URL, "http") + fmt.Sprintf("?node_id=%s&os=linux&arch=amd64&version=v1.0.0&web_port=18888", nid)
	hdr := http.Header{}
	hdr.Set("X-Enroll-Token", tok)
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, hdr)
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}
	defer conn.Close()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if masterSrv.hub.NodeWebPort(nid) == 18888 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got := masterSrv.hub.NodeWebPort(nid); got != 18888 {
		t.Fatalf("expected hub.NodeWebPort(%s)=18888, got %d", nid, got)
	}

	loginRes, err := masterSrv.authSvc.Login("admin", "NodeWebPass123!", "127.0.0.1", "test")
	if err != nil {
		t.Fatalf("master login: %v", err)
	}
	reqOv := httptest.NewRequest(http.MethodGet, "/api/v1/nodes/overview", nil)
	reqOv.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: loginRes.Token})
	rrOv := httptest.NewRecorder()
	masterSrv.Router(true).ServeHTTP(rrOv, reqOv)
	if rrOv.Code != http.StatusOK {
		t.Fatalf("overview status=%d body=%s", rrOv.Code, rrOv.Body.String())
	}
	var env struct {
		Data []NodeOverviewItem `json:"data"`
	}
	if err := json.Unmarshal(rrOv.Body.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal overview: %v", err)
	}
	found := false
	for _, n := range env.Data {
		if n.ID == nid {
			found = true
			if n.WebPort != 18888 || n.PanelURL != "https://203.0.113.20:18888/abc123" {
				t.Fatalf("unexpected remote node overview: web_port=%d panel_url=%q", n.WebPort, n.PanelURL)
			}
		}
	}
	if !found {
		t.Fatalf("remote node %s not found in overview", nid)
	}
}
