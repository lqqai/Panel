package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"panel/internal/agentcore/hostsys"
	"panel/internal/agentcore/waf"
	"panel/internal/agentcore/website"
	"panel/internal/auth"
	"panel/internal/provider"
	"panel/internal/server/cloudflare"
	"panel/internal/store"
	"panel/internal/vault"
)

const cfTestToken = "cfut_TestTokenValue_0123456789abcdef"

// cfMock is a tiny in-memory Cloudflare API used to drive the handlers end to end.
type cfMock struct {
	mu        sync.Mutex
	calls     []string
	bodies    map[string]string
	ingress   []map[string]any
	dns       []map[string]any
	rules     []map[string]any
	purges    []string
	forbid    bool
	tokenSeen string
}

func (m *cfMock) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, _ := io.ReadAll(r.Body)
	key := r.Method + " " + r.URL.Path
	m.calls = append(m.calls, key)
	if m.bodies == nil {
		m.bodies = map[string]string{}
	}
	m.bodies[key] = string(b)
	m.tokenSeen = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	reply := func(status int, result any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"success": status < 400, "errors": []any{}, "result": result})
	}
	if m.forbid {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(403)
		_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":9109,"message":"Unauthorized to access requested resource"}],"result":null}`))
		return
	}
	p := r.URL.Path
	switch {
	case p == "/accounts/acc0123456789abcdef0123456789abcd/tokens/verify" || p == "/user/tokens/verify":
		reply(200, map[string]any{"id": "tid", "status": "active"})
	case p == "/accounts" && r.Method == "GET":
		reply(200, []map[string]any{{"id": "acc0123456789abcdef0123456789abcd", "name": "me"}})
	case p == "/zones" && r.Method == "GET":
		reply(200, []map[string]any{{"id": "zone1", "name": "example.com", "status": "active"}})
	case strings.HasSuffix(p, "/cfd_tunnel") && r.Method == "POST":
		reply(200, map[string]any{"id": "tun-1", "name": "web", "status": "inactive", "token": "RUN-TOKEN-SECRET"})
	case strings.HasSuffix(p, "/cfd_tunnel") && r.Method == "GET":
		reply(200, []map[string]any{{"id": "tun-1", "name": "web", "status": "healthy", "connections": []any{}}})
	case strings.HasSuffix(p, "/cfd_tunnel/tun-1") && r.Method == "GET":
		reply(200, map[string]any{"id": "tun-1", "name": "web", "status": "healthy"})
	case strings.HasSuffix(p, "/cfd_tunnel/tun-1/token"):
		reply(200, "RUN-TOKEN-SECRET")
	case strings.HasSuffix(p, "/cfd_tunnel/tun-1/configurations") && r.Method == "GET":
		reply(200, map[string]any{"config": map[string]any{"ingress": m.ingress}})
	case strings.HasSuffix(p, "/cfd_tunnel/tun-1/configurations") && r.Method == "PUT":
		var req struct {
			Config struct {
				Ingress []map[string]any `json:"ingress"`
			} `json:"config"`
		}
		_ = json.Unmarshal(b, &req)
		m.ingress = req.Config.Ingress
		reply(200, map[string]any{})
	case strings.HasSuffix(p, "/dns_records") && r.Method == "GET":
		reply(200, m.dns)
	case strings.HasSuffix(p, "/dns_records") && r.Method == "POST":
		var rec map[string]any
		_ = json.Unmarshal(b, &rec)
		rec["id"] = "dns" + string(rune('a'+len(m.dns)))
		m.dns = append(m.dns, rec)
		reply(200, rec)
	case strings.HasSuffix(p, "/dns_records/batch"):
		reply(200, map[string]any{})
	case strings.Contains(p, "/dns_records/") && (r.Method == "PATCH" || r.Method == "PUT"):
		id := p[strings.LastIndex(p, "/")+1:]
		var patch map[string]any
		_ = json.Unmarshal(b, &patch)
		for i, rec := range m.dns {
			if rec["id"] == id {
				for k, v := range patch {
					rec[k] = v
				}
				m.dns[i] = rec
				reply(200, rec)
				return
			}
		}
		reply(404, nil)
	case strings.Contains(p, "/dns_records/") && r.Method == "DELETE":
		id := p[strings.LastIndex(p, "/")+1:]
		for i, rec := range m.dns {
			if rec["id"] == id {
				m.dns = append(m.dns[:i], m.dns[i+1:]...)
				reply(200, map[string]any{"id": id})
				return
			}
		}
		reply(404, nil)
	case strings.HasSuffix(p, "/purge_cache"):
		m.purges = append(m.purges, string(b))
		reply(200, map[string]any{"id": "zone1"})
	case strings.Contains(p, "/rulesets/phases/") && r.Method == "GET":
		if m.rules == nil {
			reply(404, nil)
			return
		}
		reply(200, map[string]any{"id": "rs1", "phase": "http_request_firewall_custom", "rules": m.rules})
	case strings.Contains(p, "/rulesets/phases/") && r.Method == "PUT":
		var req struct {
			Rules []map[string]any `json:"rules"`
		}
		_ = json.Unmarshal(b, &req)
		for i := range req.Rules {
			req.Rules[i]["id"] = "rule" + string(rune('a'+i))
		}
		m.rules = req.Rules
		reply(200, map[string]any{"id": "rs1", "rules": m.rules})
	case strings.HasSuffix(p, "/rulesets/rs1/rules") && r.Method == "POST":
		var rule map[string]any
		_ = json.Unmarshal(b, &rule)
		rule["id"] = "rule" + string(rune('a'+len(m.rules)))
		m.rules = append(m.rules, rule)
		reply(200, map[string]any{"id": "rs1", "rules": m.rules})
	case strings.Contains(p, "/rulesets/rs1/rules/") && r.Method == "PATCH":
		id := p[strings.LastIndex(p, "/")+1:]
		var rule map[string]any
		_ = json.Unmarshal(b, &rule)
		for i := range m.rules {
			if m.rules[i]["id"] == id {
				rule["id"] = id
				m.rules[i] = rule
			}
		}
		reply(200, map[string]any{"id": "rs1", "rules": m.rules})
	case strings.Contains(p, "/rulesets/rs1/rules/") && r.Method == "DELETE":
		id := p[strings.LastIndex(p, "/")+1:]
		kept := m.rules[:0]
		for _, rl := range m.rules {
			if rl["id"] != id {
				kept = append(kept, rl)
			}
		}
		m.rules = kept
		reply(200, map[string]any{"id": "rs1", "rules": m.rules})
	default:
		reply(404, nil)
	}
}

type cfEnv struct {
	t      *testing.T
	srv    *Server
	h      http.Handler
	cookie *http.Cookie
	mock   *cfMock
}

func newCFEnv(t *testing.T) *cfEnv {
	t.Helper()
	t.Setenv("PANEL_INIT_PASS", "AdminPass123!")
	dir := t.TempDir()
	v, err := vault.LoadOrInit(dir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	srv := NewServer(st, provider.New(dir))
	t.Cleanup(srv.Close)
	mock := &cfMock{}
	ts := httptest.NewServer(mock)
	t.Cleanup(ts.Close)
	orig := cfClientFactory
	cfClientFactory = func(s *Server, accountID, token string) *cloudflare.Client {
		return cloudflare.New(token, accountID, cloudflare.WithBaseURL(ts.URL), cloudflare.WithHTTPClient(ts.Client()), cloudflare.WithMaxRetries(0))
	}
	t.Cleanup(func() { cfClientFactory = orig })

	e := &cfEnv{t: t, srv: srv, h: srv.Router(true), mock: mock}
	b, _ := json.Marshal(map[string]string{"username": "admin", "password": "AdminPass123!"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: auth.EntranceCookieName, Value: "panel"})
	rr := httptest.NewRecorder()
	e.h.ServeHTTP(rr, req)
	if rr.Code != 200 {
		t.Fatalf("login: %d %s", rr.Code, rr.Body.String())
	}
	for _, c := range rr.Result().Cookies() {
		if c.Name == auth.SessionCookieName {
			e.cookie = c
		}
	}
	return e
}

type cfResp struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func (e *cfEnv) do(method, path string, body any, confirm bool, hdr ...string) (int, cfResp) {
	e.t.Helper()
	var rdr io.Reader = http.NoBody
	if body != nil {
		raw, _ := json.Marshal(body)
		rdr = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, rdr)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.AddCookie(e.cookie)
	if confirm {
		req.Header.Set("X-Confirm-Action", "true")
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rr := httptest.NewRecorder()
	e.h.ServeHTTP(rr, req)
	var out cfResp
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	if out.Code == 0 && rr.Code >= 400 && out.Message == "" {
		out.Message = rr.Body.String()
	}
	return rr.Code, out
}

func (e *cfEnv) mustOK(method, path string, body any) cfResp {
	e.t.Helper()
	code, resp := e.do(method, path, body, true)
	if code != 200 || resp.Code != 0 {
		e.t.Fatalf("%s %s -> %d %d %s", method, path, code, resp.Code, resp.Message)
	}
	return resp
}

func (e *cfEnv) addAccount() string {
	e.t.Helper()
	resp := e.mustOK("POST", "/api/v1/cloudflare/accounts", map[string]string{"name": "main", "api_token": cfTestToken})
	var acc cloudflare.Account
	_ = json.Unmarshal(resp.Data, &acc)
	if acc.AccountID != "acc0123456789abcdef0123456789abcd" {
		e.t.Fatalf("account id should be auto-detected, got %q", acc.AccountID)
	}
	return acc.ID
}

func TestCloudflareRoutesHaveRBACMapping(t *testing.T) {
	e := newCFEnv(t)
	var patterns []string
	e.srv.registerCloudflareRoutes(func(p string, _ http.HandlerFunc) { patterns = append(patterns, p) })
	if len(patterns) < 30 {
		t.Fatalf("expected the full route set, got %d", len(patterns))
	}
	repl := strings.NewReplacer("{id}", "x", "{tid}", "x", "{zid}", "x", "{rid}", "x", "{hid}", "x")
	for _, pat := range patterns {
		parts := strings.SplitN(pat, " ", 2)
		if _, _, mapped := auth.ResolveRoutePermission(parts[0], repl.Replace(parts[1])); !mapped {
			t.Errorf("unmapped RBAC route %s", pat)
		}
	}
}

func TestCloudflareAccountLifecycleAndTokenMasking(t *testing.T) {
	e := newCFEnv(t)
	// Writes require X-Confirm-Action.
	if code, _ := e.do("POST", "/api/v1/cloudflare/accounts", map[string]string{"name": "x", "api_token": cfTestToken}, false); code != http.StatusForbidden {
		t.Fatalf("expected 403 without confirm header, got %d", code)
	}
	id := e.addAccount()
	if e.mock.tokenSeen != cfTestToken {
		t.Fatalf("token was not sent as bearer to the API: %q", e.mock.tokenSeen)
	}
	_, list := e.do("GET", "/api/v1/cloudflare/accounts", nil, false)
	if strings.Contains(string(list.Data), "TestTokenValue") || !strings.Contains(string(list.Data), "token_hint") {
		t.Fatalf("account listing leaks token or lacks hint: %s", list.Data)
	}
	// The token is encrypted at rest.
	var enc string
	if err := e.srv.st.DB.QueryRow(`SELECT token_enc FROM cloudflare_accounts WHERE id=?`, id).Scan(&enc); err != nil || enc == "" || strings.Contains(enc, "TestTokenValue") {
		t.Fatalf("token not encrypted: %q %v", enc, err)
	}
	// Even with a remote node selected the master-level route is served locally (not proxied).
	if code, _ := e.do("GET", "/api/v1/cloudflare/accounts", nil, false, "X-Node-ID", "node_does_not_exist"); code != 200 {
		t.Fatalf("X-Node-ID must be ignored for cloudflare routes, got %d", code)
	}
	code, _ := e.do("DELETE", "/api/v1/cloudflare/accounts/"+id, nil, false)
	if code != http.StatusForbidden {
		t.Fatalf("delete needs confirm, got %d", code)
	}
	e.mustOK("DELETE", "/api/v1/cloudflare/accounts/"+id, nil)
	if code, _ := e.do("GET", "/api/v1/cloudflare/accounts/"+id+"/zones", nil, false); code != 404 {
		t.Fatalf("deleted account should 404, got %d", code)
	}
}

func TestCloudflareErrorMappingNeverReturns401(t *testing.T) {
	e := newCFEnv(t)
	id := e.addAccount()
	e.mock.forbid = true
	code, resp := e.do("GET", "/api/v1/cloudflare/accounts/"+id+"/zones", nil, false)
	if code != 400 || !strings.Contains(resp.Message, "Unauthorized to access requested resource") || !strings.Contains(resp.Message, "permissions") {
		t.Fatalf("code=%d msg=%q", code, resp.Message)
	}
	// Invalid token on account creation is rejected and nothing is stored.
	code, _ = e.do("POST", "/api/v1/cloudflare/accounts", map[string]string{"name": "bad", "api_token": cfTestToken}, true)
	if code != 400 {
		t.Fatalf("verification failure should be 400, got %d", code)
	}
}

func TestCloudflareExposeFlow(t *testing.T) {
	e := newCFEnv(t)
	id := e.addAccount()
	base := "/api/v1/cloudflare/accounts/" + id
	resp := e.mustOK("POST", base+"/expose", map[string]any{
		"tunnel_name": "web", "hostname": "App.Example.com", "service": "http://localhost:8080", "deploy": false,
	})
	if strings.Contains(string(resp.Data), "RUN-TOKEN-SECRET") {
		t.Fatalf("run token must never be returned to the browser: %s", resp.Data)
	}
	var out struct {
		Steps    []string `json:"steps"`
		URL      string   `json:"url"`
		Hostname struct {
			Ingress []cloudflare.IngressRule `json:"ingress"`
			DNS     *cloudflare.EnsureResult `json:"dns"`
		} `json:"hostname"`
	}
	_ = json.Unmarshal(resp.Data, &out)
	if strings.Join(out.Steps, ",") != "tunnel_created,ingress_configured,dns_created" || out.URL != "https://app.example.com" {
		t.Fatalf("steps=%v url=%s", out.Steps, out.URL)
	}
	if len(out.Hostname.Ingress) != 2 || out.Hostname.Ingress[0].Hostname != "app.example.com" || out.Hostname.Ingress[1].Service != "http_status:404" {
		t.Fatalf("ingress = %+v", out.Hostname.Ingress)
	}
	if len(e.mock.dns) != 1 || e.mock.dns[0]["content"] != "tun-1.cfargotunnel.com" || e.mock.dns[0]["proxied"] != true || e.mock.dns[0]["type"] != "CNAME" {
		t.Fatalf("dns = %+v", e.mock.dns)
	}
	// The tunnel list shows it, hostnames can be listed and removed.
	_, list := e.do("GET", base+"/tunnels", nil, false)
	if !strings.Contains(string(list.Data), `"status":"healthy"`) {
		t.Fatalf("%s", list.Data)
	}
	// Invalid service rejected before any write.
	code, r := e.do("POST", base+"/tunnels/tun-1/hostnames", map[string]any{"hostname": "x.example.com", "service": "javascript:alert(1)"}, true)
	if code != 400 {
		t.Fatalf("invalid service accepted: %d %s", code, r.Message)
	}
	// Existing foreign A record -> dns_conflict flagged, ingress still saved.
	e.mock.dns = []map[string]any{{"id": "a1", "type": "A", "name": "b.example.com", "content": "9.9.9.9"}}
	resp = e.mustOK("POST", base+"/tunnels/tun-1/hostnames", map[string]any{"hostname": "b.example.com", "service": "http://localhost:9"})
	if !strings.Contains(string(resp.Data), `"dns_conflict":true`) {
		t.Fatalf("expected dns_conflict: %s", resp.Data)
	}
	resp = e.mustOK("POST", base+"/tunnels/tun-1/hostnames", map[string]any{"hostname": "b.example.com", "service": "http://localhost:9", "overwrite_dns": true})
	if strings.Contains(string(resp.Data), "dns_error") {
		t.Fatalf("overwrite should resolve the conflict: %s", resp.Data)
	}
	// Remove hostname (+DNS).
	code, _ = e.do("DELETE", base+"/tunnels/tun-1/hostnames?hostname=app.example.com&delete_dns=1", nil, true)
	if code != 200 {
		t.Fatalf("remove hostname failed: %d", code)
	}
	for _, ing := range e.mock.ingress {
		if ing["hostname"] == "app.example.com" {
			t.Fatal("hostname still in ingress")
		}
	}
}

func TestCloudflareDNSBatchAndPurge(t *testing.T) {
	e := newCFEnv(t)
	id := e.addAccount()
	base := "/api/v1/cloudflare/accounts/" + id + "/zones/zone1"
	e.mock.dns = []map[string]any{
		{"id": "r1", "type": "A", "name": "www.example.com", "content": "1.1.1.1", "proxied": true, "ttl": 1, "comment": "web"},
		{"id": "r2", "type": "TXT", "name": "example.com", "content": "v=spf1", "proxied": false, "ttl": 300},
	}
	resp := e.mustOK("GET", base+"/dns?search=web", nil)
	if !strings.Contains(string(resp.Data), `"matched":1`) || !strings.Contains(string(resp.Data), `"total":2`) {
		t.Fatalf("%s", resp.Data)
	}
	e.mustOK("POST", base+"/dns/batch", map[string]any{"action": "set_proxied", "ids": []string{"r1"}, "proxied": false})
	body := e.mock.bodies["POST /zones/zone1/dns_records/batch"]
	if !strings.Contains(body, `"patches":[{"id":"r1","proxied":false}]`) {
		t.Fatalf("batch body = %s", body)
	}
	if code, _ := e.do("POST", base+"/dns/batch", map[string]any{"action": "explode", "ids": []string{"r1"}}, true); code != 400 {
		t.Fatal("unknown action must be rejected")
	}
	e.mustOK("POST", base+"/purge", map[string]any{"hosts": []string{"www.example.com"}})
	e.mustOK("POST", base+"/purge", map[string]any{"everything": true})
	if len(e.mock.purges) != 2 || e.mock.purges[0] != `{"hosts":["www.example.com"]}` || e.mock.purges[1] != `{"purge_everything":true}` {
		t.Fatalf("purges = %v", e.mock.purges)
	}
	if code, _ := e.do("POST", base+"/purge", map[string]any{"files": []string{"relative"}}, true); code != 400 {
		t.Fatal("invalid purge must be rejected")
	}
}

func TestCloudflareAutoPurgeAfterDeploy(t *testing.T) {
	e := newCFEnv(t)
	id := e.addAccount()
	e.mustOK("POST", "/api/v1/cloudflare/purge-hooks", map[string]any{
		"project_id": "dep_1", "account_ref": id, "zone_id": "zone1", "mode": "hosts", "hosts": []string{"www.example.com"}, "enabled": true,
	})
	if code, _ := e.do("POST", "/api/v1/cloudflare/purge-hooks", map[string]any{"project_id": "dep_1", "account_ref": "nope", "zone_id": "zone1", "mode": "everything"}, true); code != 404 {
		t.Fatalf("unknown account must 404, got %d", code)
	}
	var logs []string
	e.srv.cloudflareAfterDeploy("dep_1", func(s string) { logs = append(logs, s) })
	e.srv.cloudflareAfterDeploy("other_project", func(s string) { logs = append(logs, "SHOULD NOT RUN") })
	if len(e.mock.purges) != 1 || len(logs) != 1 || !strings.Contains(logs[0], "ok") {
		t.Fatalf("purges=%v logs=%v", e.mock.purges, logs)
	}
	hooks, _ := cloudflare.ListPurgeHooks(e.srv.st, "dep_1")
	if len(hooks) != 1 || hooks[0].LastStatus != "ok" {
		t.Fatalf("%+v", hooks)
	}
}

func TestCloudflareWAFPreviewThenSync(t *testing.T) {
	e := newCFEnv(t)
	id := e.addAccount()
	base := "/api/v1/cloudflare/accounts/" + id + "/zones/zone1/waf"
	// Two local rules + the built-in panel IP blacklist source.
	e.mustOK("POST", "/api/v1/cloudflare/waf/local-rules", map[string]any{"action": "managed_challenge", "expression": `ip.src.country in {"RU"}`, "description": "challenge RU", "enabled": true})
	e.mustOK("POST", "/api/v1/cloudflare/waf/local-rules", map[string]any{"action": "block", "expression": "ip.src eq 6.6.6.6", "description": "block 6.6.6.6", "enabled": false})
	if code, _ := e.do("POST", "/api/v1/cloudflare/waf/local-rules", map[string]any{"action": "log", "expression": "true"}, true); code != 400 {
		t.Fatal("unsupported action must be rejected")
	}
	if err := e.srv.authSvc.BanIP("203.0.113.9", "test", 1); err != nil {
		t.Fatal(err)
	}
	// An unmanaged rule that already lives in the zone must survive every sync.
	e.mock.rules = []map[string]any{{"id": "userrule", "ref": "user1", "action": "block", "expression": "http.host eq \"x\"", "description": "mine", "enabled": true}}

	req := map[string]any{"sources": []string{"local", "ip_blacklist"}, "prune": true}
	resp := e.mustOK("POST", base+"/diff", req)
	var diff struct {
		Plan cloudflare.Plan `json:"plan"`
	}
	_ = json.Unmarshal(resp.Data, &diff)
	if diff.Plan.Summary.Create != 3 || diff.Plan.Summary.Delete != 0 || diff.Plan.Hash == "" {
		t.Fatalf("plan = %+v", diff.Plan.Summary)
	}
	if len(e.mock.rules) != 1 {
		t.Fatal("diff must not modify the zone")
	}
	// Sync without a preview hash is refused; a stale hash is a conflict.
	if code, _ := e.do("POST", base+"/sync", req, true); code != 400 {
		t.Fatal("sync without plan_hash must be refused")
	}
	req["plan_hash"] = "deadbeef"
	if code, r := e.do("POST", base+"/sync", req, true); code != http.StatusConflict {
		t.Fatalf("stale hash must 409, got %d %s", code, r.Message)
	}
	req["plan_hash"] = diff.Plan.Hash
	if code, _ := e.do("POST", base+"/sync", req, false); code != http.StatusForbidden {
		t.Fatal("sync needs X-Confirm-Action")
	}
	e.mustOK("POST", base+"/sync", req)
	if len(e.mock.rules) != 4 {
		t.Fatalf("expected 4 rules (1 user + 3 synced), got %d: %+v", len(e.mock.rules), e.mock.rules)
	}
	// Second preview is clean; removing a local rule + prune deletes only that managed rule.
	resp = e.mustOK("POST", base+"/diff", req)
	_ = json.Unmarshal(resp.Data, &diff)
	if diff.Plan.HasChanges() {
		t.Fatalf("expected no further changes: %+v", diff.Plan.Summary)
	}
	_, locals := e.do("GET", "/api/v1/cloudflare/waf/local-rules", nil, false)
	var ll []cloudflare.LocalRule
	_ = json.Unmarshal(locals.Data, &ll)
	e.mustOK("DELETE", "/api/v1/cloudflare/waf/local-rules/"+ll[1].ID, nil)
	resp = e.mustOK("POST", base+"/diff", req)
	_ = json.Unmarshal(resp.Data, &diff)
	if diff.Plan.Summary.Delete != 1 || diff.Plan.Summary.Create != 0 {
		t.Fatalf("plan = %+v", diff.Plan.Summary)
	}
	req["plan_hash"] = diff.Plan.Hash
	e.mustOK("POST", base+"/sync", req)
	foundUser := false
	for _, r := range e.mock.rules {
		if r["id"] == "userrule" {
			foundUser = true
		}
	}
	if !foundUser || len(e.mock.rules) != 3 {
		t.Fatalf("unmanaged rule must survive: %+v", e.mock.rules)
	}

	// Remote rule management: list, disable, delete.
	resp = e.mustOK("GET", base+"/rules", nil)
	if !strings.Contains(string(resp.Data), "userrule") {
		t.Fatalf("%s", resp.Data)
	}
	e.mustOK("PUT", base+"/rules/userrule", map[string]any{"enabled": false})
	for _, r := range e.mock.rules {
		if r["id"] == "userrule" && r["enabled"] != false {
			t.Fatalf("rule not disabled: %+v", r)
		}
	}
	e.mustOK("DELETE", base+"/rules/userrule", nil)
	if code, _ := e.do("GET", base+"/rules?phase=bogus", nil, false); code != 400 {
		t.Fatal("bogus phase must be rejected")
	}
}

func TestCloudflareRegisteredRuleSourceIsScoped(t *testing.T) {
	e := newCFEnv(t)
	cloudflare.RegisterRuleSource(cloudflare.FuncSource{SourceName: "agent_waf", SourceLabel: "Agent WAF", Fn: func(context.Context) ([]cloudflare.Rule, error) {
		return []cloudflare.Rule{{Ref: "whatever", Action: "block", Expression: "ip.src eq 8.8.8.8", Description: "x", Enabled: true}}, nil
	}})
	defer cloudflare.UnregisterRuleSource("agent_waf")
	_, resp := e.do("GET", "/api/v1/cloudflare/waf/sources", nil, false)
	if !strings.Contains(string(resp.Data), `"panel_agent_waf_whatever"`) {
		t.Fatalf("registered source refs must be scoped: %s", resp.Data)
	}
}

func TestCloudflarePanelWAFSourceExportAndDiff(t *testing.T) {
	hostsys.ForceMock = true
	t.Cleanup(func() { hostsys.ForceMock = false })
	e := newCFEnv(t)
	id := e.addAccount()
	if _, err := waf.SaveGlobal(e.srv.st, waf.GlobalConfig{Deny: []string{"198.51.100.7"}}); err != nil {
		t.Fatal(err)
	}
	_ = e.srv.st.SetSetting("mock_web_engine", "openresty 1.25", false)
	site, err := e.srv.wm.Create(website.Site{
		Name:        "wafsite",
		Domains:     []string{"waf.example.com"},
		ProxyTarget: "8080",
		Enabled:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.srv.st.DB.Exec(`UPDATE websites SET security_json=? WHERE id=?`, `{"waf":{"geo":{"mode":"block","countries":["ru","cn"]}}}`, site.ID); err != nil {
		t.Fatal(err)
	}
	_, srcResp := e.do("GET", "/api/v1/cloudflare/waf/sources", nil, false)
	body := string(srcResp.Data)
	if !strings.Contains(body, `"name":"panel_waf"`) || !strings.Contains(body, `198.51.100.7`) || !strings.Contains(body, `ip.src.country in`) {
		t.Fatalf("panel_waf source missing expected rules: %s", body)
	}
	resp := e.mustOK("POST", "/api/v1/cloudflare/accounts/"+id+"/zones/zone1/waf/diff", map[string]any{
		"sources": []string{"panel_waf"},
		"prune":   true,
	})
	var diff struct {
		Plan cloudflare.Plan `json:"plan"`
	}
	_ = json.Unmarshal(resp.Data, &diff)
	if diff.Plan.Summary.Create != 2 {
		t.Fatalf("expected 2 creates (global IP + geo block), got %+v", diff.Plan)
	}
}
