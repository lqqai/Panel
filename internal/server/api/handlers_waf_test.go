package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"panel/internal/agentcore/hostsys"
	"panel/internal/agentcore/waf"
	"panel/internal/agentcore/website"
	"panel/internal/auth"
	"panel/internal/provider"
	"panel/internal/store"
	"panel/internal/vault"
)

type wafFakeRunner struct {
	mu    sync.Mutex
	bins  map[string]bool
	out   map[string]string
	calls []string
}

func (f *wafFakeRunner) LookPath(name string) (string, error) {
	if f.bins[name] {
		return "/usr/bin/" + name, nil
	}
	return "", exec.ErrNotFound
}

func (f *wafFakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	key := strings.Join(append([]string{name}, args...), " ")
	f.mu.Lock()
	f.calls = append(f.calls, key)
	out := f.out[key]
	f.mu.Unlock()
	return []byte(out), nil
}

type wafEnv struct {
	t      *testing.T
	srv    *Server
	h      http.Handler
	cookie *http.Cookie
	dir    string
	fake   *wafFakeRunner
}

func newWAFEnv(t *testing.T) *wafEnv {
	t.Helper()
	hostsys.ForceMock = true
	t.Cleanup(func() { hostsys.ForceMock = false })
	t.Setenv("PANEL_INIT_PASS", "WafPass123!")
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
	srv := NewServer(st, provider.NewMock(dir))
	t.Cleanup(srv.Close)
	res, err := srv.authSvc.Login("admin", "WafPass123!", "127.0.0.1", "test")
	if err != nil {
		t.Fatal(err)
	}
	fake := &wafFakeRunner{bins: map[string]bool{}, out: map[string]string{}}
	old := wafRunnerFactory
	wafRunnerFactory = func() waf.Runner { return fake }
	t.Cleanup(func() { wafRunnerFactory = old })
	_ = st.SetSetting("mock_web_engine", "openresty 1.25", false)
	return &wafEnv{t: t, srv: srv, h: srv.Router(true), cookie: &http.Cookie{Name: auth.SessionCookieName, Value: res.Token}, dir: dir, fake: fake}
}

// do issues an authenticated request; the effective requester IP is 192.0.2.1 (httptest default RemoteAddr).
func (e *wafEnv) do(method, path string, body any, confirm bool) (*httptest.ResponseRecorder, map[string]any) {
	e.t.Helper()
	var rdr *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rdr)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if confirm {
		req.Header.Set("X-Confirm-Action", "true")
	}
	req.AddCookie(e.cookie)
	rr := httptest.NewRecorder()
	e.h.ServeHTTP(rr, req)
	var env map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &env)
	return rr, env
}

func dataOf(env map[string]any) map[string]any {
	m, _ := env["data"].(map[string]any)
	return m
}

func TestWAFGlobalListAntiLockAndConfirm(t *testing.T) {
	e := newWAFEnv(t)

	if rr, _ := e.do("PUT", "/api/v1/waf/global", map[string]any{"deny": []string{"203.0.113.0/24"}}, false); rr.Code != 403 {
		t.Fatalf("missing X-Confirm-Action must be 403, got %d", rr.Code)
	}
	// own IP (192.0.2.1) inside the denied CIDR
	rr, env := e.do("PUT", "/api/v1/waf/global", map[string]any{"deny": []string{"192.0.2.0/24"}}, true)
	if rr.Code != 400 || !strings.Contains(fmt.Sprint(env["message"]), "your own IP") {
		t.Fatalf("self-lock must be refused: %d %v", rr.Code, env)
	}
	for _, bad := range []string{"0.0.0.0/0", "not-an-ip", "1.2.3.4; deny all"} {
		if rr, _ := e.do("PUT", "/api/v1/waf/global", map[string]any{"deny": []string{bad}}, true); rr.Code != 400 {
			t.Fatalf("%q must be rejected, got %d", bad, rr.Code)
		}
	}
	rr, env = e.do("PUT", "/api/v1/waf/global", map[string]any{"deny": []string{"203.0.113.0/24", "2001:db8::/32"}, "allow": []string{"198.51.100.5"}}, true)
	if rr.Code != 200 {
		t.Fatalf("save: %d %v", rr.Code, env)
	}
	if _, env = e.do("GET", "/api/v1/waf/global", nil, false); len(dataOf(env)["deny"].([]any)) != 2 {
		t.Fatalf("persisted lists wrong: %v", env)
	}
	ov := func() map[string]any { _, env := e.do("GET", "/api/v1/waf/overview", nil, false); return dataOf(env) }()
	if ov["requester_ip"] != "192.0.2.1" || ov["effective_deny_count"].(float64) != 2 {
		t.Fatalf("overview: %v", ov)
	}
	// audit row written
	var n int
	_ = e.srv.st.DB.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action='waf_global_save'`).Scan(&n)
	if n != 1 {
		t.Fatalf("expected 1 audit row, got %d", n)
	}
}

func TestWAFManualBanLifecycle(t *testing.T) {
	e := newWAFEnv(t)
	if rr, _ := e.do("POST", "/api/v1/waf/bans", map[string]any{"source": "manual", "ip": "203.0.113.9"}, false); rr.Code != 403 {
		t.Fatalf("confirm required, got %d", rr.Code)
	}
	if rr, _ := e.do("POST", "/api/v1/waf/bans", map[string]any{"source": "manual", "ip": "192.0.2.1"}, true); rr.Code != 400 {
		t.Fatalf("banning requester must fail, got %d", rr.Code)
	}
	if rr, _ := e.do("POST", "/api/v1/waf/bans", map[string]any{"source": "manual", "ip": "127.0.0.1"}, true); rr.Code != 400 {
		t.Fatalf("banning loopback must fail, got %d", rr.Code)
	}
	if rr, env := e.do("POST", "/api/v1/waf/bans", map[string]any{"source": "manual", "ip": "203.0.113.9", "hours": 2, "reason": "scanner"}, true); rr.Code != 200 {
		t.Fatalf("ban: %d %v", rr.Code, env)
	}
	_, env := e.do("GET", "/api/v1/waf/bans?q=203.0.113", nil, false)
	d := dataOf(env)
	items := d["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("list: %v", d)
	}
	it := items[0].(map[string]any)
	if it["source"] != "manual" || it["ip"] != "203.0.113.9" || it["permanent"] != false || it["remaining_sec"].(float64) < 7000 {
		t.Fatalf("entry: %v", it)
	}
	if !strings.Contains(readTestFile(t, e.srv.wm.WAFSnippetPath()), "203.0.113.9 1;") {
		t.Fatal("manual ban must reach the nginx snippet")
	}
	// search miss + source filter
	_, env = e.do("GET", "/api/v1/waf/bans?q=nomatch", nil, false)
	if len(dataOf(env)["items"].([]any)) != 0 {
		t.Fatal("search miss must be empty")
	}
	// batch unban incl. a failing item
	rr, env := e.do("POST", "/api/v1/waf/bans/unban", map[string]any{"items": []map[string]any{
		{"source": "manual", "ip": "203.0.113.9"},
		{"source": "manual", "ip": "198.51.100.77"},
		{"source": "bogus", "ip": "1.1.1.1"},
	}}, true)
	d = dataOf(env)
	if rr.Code != 200 || d["removed"].(float64) != 1 || len(d["failed"].([]any)) != 2 {
		t.Fatalf("unban: %d %v", rr.Code, env)
	}
	if strings.Contains(readTestFile(t, e.srv.wm.WAFSnippetPath()), "203.0.113.9 1;") {
		t.Fatal("snippet must drop the unbanned IP")
	}
	if rr, _ := e.do("POST", "/api/v1/waf/bans/unban", map[string]any{"items": []map[string]any{}}, true); rr.Code != 400 {
		t.Fatal("empty batch must be 400")
	}
	if rr, _ := e.do("POST", "/api/v1/waf/bans/unban", map[string]any{"items": []map[string]any{{"source": "manual", "ip": "1.1.1.1"}}}, false); rr.Code != 403 {
		t.Fatal("unban needs confirm")
	}
}

func readTestFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return string(b)
}

func TestWAFExternalEnginesAndSSHGuardInUnifiedList(t *testing.T) {
	e := newWAFEnv(t)
	f := e.fake
	f.bins["fail2ban-client"], f.bins["cscli"] = true, true
	f.out["fail2ban-client status"] = "Status\n|- Number of jail:\t1\n`- Jail list:\tsshd\n"
	f.out["fail2ban-client status sshd"] = "Status for the jail: sshd\n   |- Currently banned:\t1\n   |- Total banned:\t1\n   `- Banned IP list:\t203.0.113.50\n"
	f.out["fail2ban-client get sshd banip --with-time"] = "203.0.113.50 \t2024-05-01 10:00:00 + 600 = 2024-05-01 10:10:00\n"
	f.out["cscli decisions list -o json --limit 1000"] = `[{"id":1,"created_at":"2024-05-01T10:00:00Z","scenario":"crowdsecurity/http-probing","source":{"cn":"nl"},"decisions":[{"id":9,"origin":"crowdsec","type":"ban","scope":"Ip","value":"198.51.100.99","duration":"3h","scenario":"crowdsecurity/http-probing"}]}]`

	if err := e.srv.sshg.BanIP("203.0.113.60", "root", 6, 24, "sshd_bruteforce (6 fails)"); err != nil {
		t.Fatal(err)
	}
	_, env := e.do("GET", "/api/v1/waf/bans", nil, false)
	d := dataOf(env)
	counts := d["counts"].(map[string]any)
	if counts["fail2ban"].(float64) != 1 || counts["crowdsec"].(float64) != 1 || counts["sshguard"].(float64) != 1 {
		t.Fatalf("counts: %v (%v)", counts, d["warnings"])
	}
	for _, raw := range d["items"].([]any) {
		it := raw.(map[string]any)
		if it["source"] == "crowdsec" && (it["country"] != "NL" || it["remaining_sec"].(float64) <= 0) {
			t.Fatalf("crowdsec entry: %v", it)
		}
		if it["source"] == "fail2ban" && it["jail"] != "sshd" {
			t.Fatalf("fail2ban entry: %v", it)
		}
	}

	// ban through fail2ban: argv array, validated jail
	if rr, env := e.do("POST", "/api/v1/waf/bans", map[string]any{"source": "fail2ban", "jail": "sshd", "ip": "203.0.113.77"}, true); rr.Code != 200 {
		t.Fatalf("f2b ban: %d %v", rr.Code, env)
	}
	if got := f.calls[len(f.calls)-1]; got != "fail2ban-client set sshd banip 203.0.113.77" {
		t.Fatalf("argv: %q", got)
	}
	n := len(f.calls)
	for _, bad := range []map[string]any{
		{"source": "fail2ban", "jail": "sshd; reboot", "ip": "203.0.113.77"},
		{"source": "fail2ban", "jail": "sshd", "ip": "203.0.113.77 --help"},
		{"source": "fail2ban", "jail": "", "ip": "203.0.113.77"},
		{"source": "crowdsec", "ip": "--help"},
		{"source": "fail2ban", "jail": "sshd", "ip": "192.0.2.1"}, // requester
	} {
		if rr, _ := e.do("POST", "/api/v1/waf/bans", bad, true); rr.Code != 400 {
			t.Fatalf("%v must be rejected, got %d", bad, rr.Code)
		}
	}
	if len(f.calls) != n {
		t.Fatalf("rejected requests must not reach the runner: %v", f.calls[n:])
	}
	// crowdsec ban + batch unban across engines + sshguard
	if rr, env := e.do("POST", "/api/v1/waf/bans", map[string]any{"source": "crowdsec", "ip": "198.51.100.12", "hours": 4, "reason": "probe"}, true); rr.Code != 200 {
		t.Fatalf("cs ban: %d %v", rr.Code, env)
	}
	if got := f.calls[len(f.calls)-1]; got != "cscli decisions add --ip 198.51.100.12 --duration 4h --type ban --reason panel: probe" {
		t.Fatalf("argv: %q", got)
	}
	rr, env := e.do("POST", "/api/v1/waf/bans/unban", map[string]any{"items": []map[string]any{
		{"source": "fail2ban", "jail": "sshd", "ip": "203.0.113.50"},
		{"source": "crowdsec", "ip": "198.51.100.99"},
		{"source": "sshguard", "ip": "203.0.113.60"},
	}}, true)
	if rr.Code != 200 || dataOf(env)["removed"].(float64) != 3 {
		t.Fatalf("batch unban: %d %v", rr.Code, env)
	}
	if got := f.calls[len(f.calls)-2]; got != "fail2ban-client set sshd unbanip 203.0.113.50" {
		t.Fatalf("argv: %q", got)
	}
	if got := f.calls[len(f.calls)-1]; got != "cscli decisions delete --ip 198.51.100.99" {
		t.Fatalf("argv: %q", got)
	}
	if len(e.srv.sshg.ListBans()) != 0 {
		t.Fatal("sshguard ban must be removed")
	}
}

func TestWAFSiteRulesAndSelfLockInSiteSecurity(t *testing.T) {
	e := newWAFEnv(t)
	site, err := e.srv.wm.Create(websiteForTest("blog"))
	if err != nil {
		t.Fatal(err)
	}
	// deny own IP at site level -> refused by the handler guard
	rr, env := e.do("PUT", "/api/v1/websites/"+site.ID+"/security", map[string]any{"ip_mode": "deny", "ip_list": []string{"192.0.2.0/24"}}, false)
	if rr.Code != 400 || !strings.Contains(fmt.Sprint(env["message"]), "your own IP") {
		t.Fatalf("site deny of requester must be refused: %d %v", rr.Code, env)
	}
	if rr, env = e.do("PUT", "/api/v1/websites/"+site.ID+"/security", map[string]any{"ip_mode": "deny", "ip_list": []string{"203.0.113.0/24", "bad;ip"}}, false); rr.Code != 400 {
		t.Fatalf("invalid entry must be refused: %d %v", rr.Code, env)
	}
	rr, env = e.do("PUT", "/api/v1/websites/"+site.ID+"/security", map[string]any{
		"ip_mode": "deny", "ip_list": []string{"203.0.113.0/24"},
		"waf": map[string]any{"rate_limit": map[string]any{"enabled": true, "rate": 20, "unit": "s", "burst": 40, "nodelay": true, "conn_limit": 30, "status": 429}},
	}, false)
	if rr.Code != 200 {
		t.Fatalf("save site security: %d %v", rr.Code, env)
	}
	_, env = e.do("GET", "/api/v1/websites/"+site.ID+"/security", nil, false)
	w := dataOf(env)["waf"].(map[string]any)
	if w["rate_limit"].(map[string]any)["enabled"] != true {
		t.Fatalf("GET security must return waf: %v", dataOf(env))
	}

	_, env = e.do("GET", "/api/v1/waf/bans?source=site", nil, false)
	items := dataOf(env)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["site_name"] != "blog" {
		t.Fatalf("site rule row: %v", dataOf(env))
	}
	rr, env = e.do("POST", "/api/v1/waf/bans/unban", map[string]any{"items": []map[string]any{{"source": "site", "ip": "203.0.113.0/24", "site_id": site.ID}}}, true)
	if rr.Code != 200 || dataOf(env)["removed"].(float64) != 1 {
		t.Fatalf("site unban: %d %v", rr.Code, env)
	}
	if got := e.srv.wm.LoadSiteSecurity(site.ID); len(got.IPList) != 0 || got.WAF == nil || !got.WAF.RateLimit.Enabled {
		t.Fatalf("site rule removal must keep other settings: %+v", got)
	}
}

func TestWAFHitsAndGeoEndpoints(t *testing.T) {
	e := newWAFEnv(t)
	logDir := filepath.Join(e.dir, "nginx", "logs")
	_ = os.MkdirAll(logDir, 0o755)
	now := time.Now()
	var sb strings.Builder
	for i := 0; i < 3; i++ {
		fmt.Fprintf(&sb, "203.0.113.5 - - [%s] \"GET /admin HTTP/1.1\" 403 10 \"-\" \"x\"\n", now.Add(-time.Minute).Format("02/Jan/2006:15:04:05 -0700"))
	}
	fmt.Fprintf(&sb, "198.51.100.1 - - [%s] \"GET / HTTP/1.1\" 429 10 \"-\" \"x\"\n", now.Add(-time.Minute).Format("02/Jan/2006:15:04:05 -0700"))
	_ = os.WriteFile(filepath.Join(logDir, "blog.access.log"), []byte(sb.String()), 0o644)

	_, env := e.do("GET", "/api/v1/waf/hits?minutes=30&limit=5", nil, false)
	d := dataOf(env)
	top := d["top"].([]any)
	if d["total"].(float64) != 4 || len(top) != 2 || top[0].(map[string]any)["ip"] != "203.0.113.5" {
		t.Fatalf("hits: %v", d)
	}

	if err := e.srv.wm.WAFCountryCache().Save(waf.CountryData{Country: "CN", FetchedAt: now.Unix(), Source: "t", CIDRs: []string{"1.0.0.0/24"}}); err != nil {
		t.Fatal(err)
	}
	_, env = e.do("GET", "/api/v1/waf/geo", nil, false)
	d = dataOf(env)
	if len(d["countries"].([]any)) != 1 || len(d["stale"].([]any)) != 0 {
		t.Fatalf("geo status: %v", d)
	}
	for _, bad := range []any{map[string]any{"countries": []string{}}, map[string]any{"countries": []string{"ZZ"}}, map[string]any{"countries": []string{"../x"}}} {
		if rr, _ := e.do("POST", "/api/v1/waf/geo/refresh", bad, false); rr.Code != 400 {
			t.Fatalf("%v must be 400, got %d", bad, rr.Code)
		}
	}
}

func TestWAFRequesterIPHeaderOnlyTrustedForAgentPrincipal(t *testing.T) {
	e := newWAFEnv(t)
	r := httptest.NewRequest("GET", "/x", nil)
	r.Header.Set("X-Panel-Client-IP", "198.51.100.200")
	if got := e.srv.wafRequesterIP(r); got != "192.0.2.1" {
		t.Fatalf("header must be ignored for direct requests, got %s", got)
	}
	r = auth.WithPrincipal(r, &auth.Principal{UserID: "usr_agent", Username: "agent", Role: "admin"})
	if got := e.srv.wafRequesterIP(r); got != "198.51.100.200" {
		t.Fatalf("agent-relayed header must be honoured, got %s", got)
	}
	r.Header.Set("X-Panel-Client-IP", "not-an-ip")
	if got := e.srv.wafRequesterIP(r); got != "192.0.2.1" {
		t.Fatalf("garbage header must fall back, got %s", got)
	}
}

func websiteForTest(name string) website.Site {
	return website.Site{Name: name, Domains: []string{name + ".example.com"}, ProxyTarget: "3000"}
}
