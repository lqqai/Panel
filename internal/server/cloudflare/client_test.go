package cloudflare

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type recorded struct {
	Method string
	Path   string
	Query  string
	Body   string
	Auth   string
}

type mockCF struct {
	t       *testing.T
	mu      sync.Mutex
	calls   []recorded
	handler func(w http.ResponseWriter, r *http.Request, body string)
	srv     *httptest.Server
	sleeps  []time.Duration
}

func newMock(t *testing.T, h func(w http.ResponseWriter, r *http.Request, body string)) (*mockCF, *Client) {
	t.Helper()
	m := &mockCF{t: t, handler: h}
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		m.mu.Lock()
		m.calls = append(m.calls, recorded{r.Method, r.URL.Path, r.URL.RawQuery, string(b), r.Header.Get("Authorization")})
		m.mu.Unlock()
		m.handler(w, r, string(b))
	}))
	t.Cleanup(m.srv.Close)
	c := New("tok_1234567890abcdefghij", "acc123",
		WithBaseURL(m.srv.URL),
		WithHTTPClient(m.srv.Client()),
		WithSleep(func(_ context.Context, d time.Duration) error {
			m.mu.Lock()
			m.sleeps = append(m.sleeps, d)
			m.mu.Unlock()
			return nil
		}))
	return m, c
}

func (m *mockCF) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.calls)
}

func ok(w http.ResponseWriter, result any) {
	okInfo(w, result, nil)
}

func okInfo(w http.ResponseWriter, result any, info map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	env := map[string]any{"success": true, "errors": []any{}, "result": result}
	if info != nil {
		env["result_info"] = info
	}
	_ = json.NewEncoder(w).Encode(env)
}

func fail(w http.ResponseWriter, status, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "errors": []map[string]any{{"code": code, "message": msg}}, "result": nil})
}

func TestClientSuccessAuthAndDecode(t *testing.T) {
	m, c := newMock(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		ok(w, []map[string]any{{"id": "z1", "name": "example.com", "status": "active"}})
	})
	zones, err := c.ListZones(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(zones) != 1 || zones[0].Name != "example.com" {
		t.Fatalf("unexpected zones: %+v", zones)
	}
	call := m.calls[0]
	if call.Auth != "Bearer tok_1234567890abcdefghij" {
		t.Fatalf("auth header = %q", call.Auth)
	}
	if !strings.Contains(call.Query, "account.id=acc123") || !strings.Contains(call.Query, "per_page=50") {
		t.Fatalf("query = %q", call.Query)
	}
}

func TestClientErrorCodes(t *testing.T) {
	_, c := newMock(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		switch r.URL.Path {
		case "/zones/missing/dns_records":
			fail(w, 404, 7003, "Could not route to /zones/missing/dns_records")
		case "/zones/forbid/dns_records":
			fail(w, 403, 9109, "Unauthorized to access requested resource")
		default:
			w.WriteHeader(502)
			_, _ = w.Write([]byte("<html>bad gateway</html>"))
		}
	})
	_, err := c.ListDNSRecords(context.Background(), "missing", DNSFilter{})
	if !IsNotFound(err) {
		t.Fatalf("want not found, got %v", err)
	}
	_, err = c.ListDNSRecords(context.Background(), "forbid", DNSFilter{})
	ae, isAPI := err.(*APIError)
	if !isAPI || ae.Status != 403 || ae.Errors[0].Code != 9109 || !strings.Contains(ae.Message(), "Unauthorized") {
		t.Fatalf("want 403 APIError, got %#v", err)
	}
	// Non-JSON 5xx must still produce an APIError (and not leak the token).
	err = c.CreateTunnelNoop()
	if err == nil || strings.Contains(err.Error(), "tok_1234567890") {
		t.Fatalf("unexpected err %v", err)
	}
}

// CreateTunnelNoop exercises a non-JSON error path in tests only.
func (c *Client) CreateTunnelNoop() error {
	_, err := c.do(context.Background(), http.MethodPost, "/weird", nil, map[string]string{"a": "b"}, nil)
	return err
}

func TestPagination(t *testing.T) {
	m, c := newMock(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		page := r.URL.Query().Get("page")
		switch page {
		case "1":
			okInfo(w, []map[string]any{{"id": "a", "type": "A", "name": "a.example.com", "content": "1.1.1.1"}, {"id": "b", "type": "A", "name": "b.example.com", "content": "1.1.1.2"}},
				map[string]any{"page": 1, "per_page": 2, "total_pages": 3, "total_count": 5})
		case "2":
			okInfo(w, []map[string]any{{"id": "c", "type": "A", "name": "c.example.com", "content": "1.1.1.3"}, {"id": "d", "type": "A", "name": "d.example.com", "content": "1.1.1.4"}},
				map[string]any{"page": 2, "per_page": 2, "total_pages": 3, "total_count": 5})
		default:
			okInfo(w, []map[string]any{{"id": "e", "type": "A", "name": "e.example.com", "content": "1.1.1.5"}},
				map[string]any{"page": 3, "per_page": 2, "total_pages": 3, "total_count": 5})
		}
	})
	recs, err := listAll[DNSRecord](context.Background(), c, "/zones/z/dns_records", nil, 2, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 5 || recs[4].ID != "e" {
		t.Fatalf("got %d records: %+v", len(recs), recs)
	}
	if m.count() != 3 {
		t.Fatalf("expected 3 page requests, got %d", m.count())
	}
}

func TestPaginationFallbackWithoutResultInfo(t *testing.T) {
	m, c := newMock(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		if r.URL.Query().Get("page") == "1" {
			ok(w, []map[string]any{{"id": "a"}, {"id": "b"}})
			return
		}
		ok(w, []map[string]any{{"id": "c"}})
	})
	recs, err := listAll[DNSRecord](context.Background(), c, "/x", nil, 2, 10)
	if err != nil || len(recs) != 3 || m.count() != 2 {
		t.Fatalf("recs=%d calls=%d err=%v", len(recs), m.count(), err)
	}
}

func TestRetryOn429HonoursRetryAfter(t *testing.T) {
	var n int
	m, c := newMock(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		n++
		if n <= 2 {
			w.Header().Set("Retry-After", "3")
			fail(w, 429, 971, "rate limited")
			return
		}
		ok(w, map[string]any{"id": "ok"})
	})
	if _, err := c.do(context.Background(), http.MethodPost, "/zones/z1/purge_cache", nil, map[string]any{"purge_everything": true}, nil); err != nil {
		t.Fatal(err)
	}
	if m.count() != 3 {
		t.Fatalf("calls = %d", m.count())
	}
	if len(m.sleeps) != 2 || m.sleeps[0] != 3*time.Second {
		t.Fatalf("sleeps = %v", m.sleeps)
	}
	// Body must be replayed on every attempt.
	for _, call := range m.calls {
		if !strings.Contains(call.Body, "purge_everything") {
			t.Fatalf("body lost on retry: %q", call.Body)
		}
	}
}

func TestRetryBackoffExhausted(t *testing.T) {
	m, c := newMock(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		fail(w, 429, 971, "slow down")
	})
	_, err := c.ListZones(context.Background())
	if !IsRateLimited(err) {
		t.Fatalf("want rate limited, got %v", err)
	}
	if m.count() != defaultMaxRetries+1 {
		t.Fatalf("calls = %d", m.count())
	}
	want := []time.Duration{500 * time.Millisecond, time.Second, 2 * time.Second}
	for i, d := range want {
		if m.sleeps[i] != d {
			t.Fatalf("sleep[%d] = %v want %v", i, m.sleeps[i], d)
		}
	}
}

func TestNoRetryOnWrite5xxButRetryOnGet5xx(t *testing.T) {
	m, c := newMock(t, func(w http.ResponseWriter, r *http.Request, _ string) { fail(w, 503, 0, "unavailable") })
	_, err := c.do(context.Background(), http.MethodPost, "/x", nil, map[string]int{"a": 1}, nil)
	if err == nil || m.count() != 1 {
		t.Fatalf("POST 503 should not retry: calls=%d err=%v", m.count(), err)
	}
	_, err = c.do(context.Background(), http.MethodGet, "/x", nil, nil, nil)
	if err == nil || m.count() != 1+defaultMaxRetries+1 {
		t.Fatalf("GET 503 should retry: calls=%d err=%v", m.count(), err)
	}
}

func TestContextCancelStopsRetry(t *testing.T) {
	_, c := newMock(t, func(w http.ResponseWriter, r *http.Request, _ string) { fail(w, 429, 971, "x") })
	ctx, cancel := context.WithCancel(context.Background())
	c.sleep = func(ctx context.Context, d time.Duration) error { cancel(); return ctx.Err() }
	if _, err := c.ListZones(ctx); err == nil {
		t.Fatal("expected context error")
	}
}

func TestVerifyTokenFallsBackToUserEndpoint(t *testing.T) {
	m, c := newMock(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		if strings.HasPrefix(r.URL.Path, "/accounts/") {
			fail(w, 403, 1000, "Invalid API Token")
			return
		}
		ok(w, map[string]any{"id": "tid", "status": "active"})
	})
	info, err := c.VerifyToken(context.Background())
	if err != nil || info.Status != "active" || m.count() != 2 {
		t.Fatalf("info=%+v err=%v calls=%d", info, err, m.count())
	}
}

func TestZoneForHostname(t *testing.T) {
	zones := []Zone{{ID: "1", Name: "example.com"}, {ID: "2", Name: "dev.example.com"}, {ID: "3", Name: "other.org"}}
	cases := map[string]string{
		"app.example.com":      "1",
		"api.dev.example.com":  "2",
		"dev.example.com":      "2",
		"*.example.com":        "1",
		"notexample.com":       "",
		"example.com.evil.org": "",
	}
	for host, want := range cases {
		z, found := ZoneForHostname(zones, host)
		if want == "" && found || want != "" && (!found || z.ID != want) {
			t.Errorf("%s -> %+v found=%v, want %q", host, z, found, want)
		}
	}
}

// ---- tunnels ----

func TestCreateTunnelAndToken(t *testing.T) {
	m, c := newMock(t, func(w http.ResponseWriter, r *http.Request, body string) {
		switch {
		case r.Method == "POST" && r.URL.Path == "/accounts/acc123/cfd_tunnel":
			if !strings.Contains(body, `"config_src":"cloudflare"`) || !strings.Contains(body, `"name":"web-1"`) {
				t.Errorf("bad create body %s", body)
			}
			ok(w, map[string]any{"id": "tun-1", "name": "web-1", "status": "inactive"})
		case r.Method == "GET" && r.URL.Path == "/accounts/acc123/cfd_tunnel/tun-1/token":
			ok(w, "eyJhIjoiMSJ9")
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			fail(w, 500, 0, "unexpected")
		}
	})
	tun, tok, err := c.CreateTunnel(context.Background(), "web-1")
	if err != nil || tun.ID != "tun-1" || tok != "eyJhIjoiMSJ9" || m.count() != 2 {
		t.Fatalf("tun=%+v tok=%q err=%v calls=%d", tun, tok, err, m.count())
	}
	if _, _, err := c.CreateTunnel(context.Background(), "bad/name"); err == nil {
		t.Fatal("expected name validation error")
	}
}

func TestListTunnelsHasConnections(t *testing.T) {
	_, c := newMock(t, func(w http.ResponseWriter, r *http.Request, _ string) {
		if r.URL.Query().Get("is_deleted") != "false" {
			t.Errorf("is_deleted missing: %s", r.URL.RawQuery)
		}
		ok(w, []map[string]any{{"id": "t1", "name": "a", "status": "healthy", "connections": []map[string]any{{"colo_name": "HKG", "id": "c1", "origin_ip": "1.2.3.4"}}}})
	})
	ts, err := c.ListTunnels(context.Background())
	if err != nil || len(ts) != 1 || ts[0].Status != "healthy" || ts[0].Connections[0].ColoName != "HKG" {
		t.Fatalf("%+v %v", ts, err)
	}
}

func TestTunnelConfigPreservesUnknownKeysAndAddsCatchAll(t *testing.T) {
	var put string
	_, c := newMock(t, func(w http.ResponseWriter, r *http.Request, body string) {
		if r.Method == "GET" {
			ok(w, map[string]any{"config": map[string]any{
				"ingress":      []map[string]any{{"hostname": "a.example.com", "service": "http://localhost:8080", "originRequest": map[string]any{"connectTimeout": 10}}, {"service": "http_status:404"}},
				"warp-routing": map[string]any{"enabled": true},
			}})
			return
		}
		put = body
		ok(w, map[string]any{})
	})
	cfg, err := c.GetTunnelConfig(context.Background(), "tun-1")
	if err != nil || len(cfg.Ingress) != 2 {
		t.Fatalf("%+v %v", cfg, err)
	}
	cfg.Ingress = UpsertIngress(cfg.Ingress, IngressRule{Hostname: "B.example.com", Service: "http://localhost:9000"})
	if err := c.PutTunnelConfig(context.Background(), "tun-1", cfg); err != nil {
		t.Fatal(err)
	}
	var sent struct {
		Config struct {
			Ingress []IngressRule              `json:"ingress"`
			Warp    map[string]json.RawMessage `json:"-"`
		} `json:"config"`
	}
	if err := json.Unmarshal([]byte(put), &sent); err != nil {
		t.Fatal(err)
	}
	ing := sent.Config.Ingress
	if len(ing) != 3 || ing[1].Hostname != "b.example.com" || ing[2].Service != "http_status:404" || !ing[2].IsCatchAll() {
		t.Fatalf("ingress = %+v", ing)
	}
	if ing[0].OriginRequest["connectTimeout"] == nil {
		t.Fatal("originRequest options were dropped")
	}
	if !strings.Contains(put, `"warp-routing":{"enabled":true}`) {
		t.Fatalf("warp-routing dropped: %s", put)
	}
}

func TestIngressHelpers(t *testing.T) {
	rules := UpsertIngress(nil, IngressRule{Hostname: "a.example.com", Service: "http://localhost:1"})
	rules = UpsertIngress(rules, IngressRule{Hostname: "b.example.com", Service: "http://localhost:2"})
	rules = UpsertIngress(rules, IngressRule{Hostname: "a.example.com", Service: "http://localhost:3"}) // replace
	if len(rules) != 3 || rules[0].Service != "http://localhost:3" || !rules[2].IsCatchAll() {
		t.Fatalf("%+v", rules)
	}
	rules, removed := RemoveIngress(rules, "b.example.com", "")
	if !removed || len(rules) != 2 {
		t.Fatalf("%+v", rules)
	}
	if _, removed := RemoveIngress(rules, "zzz.example.com", ""); removed {
		t.Fatal("unexpected removal")
	}
	// Multiple catch-alls collapse into one trailing rule.
	norm := NormalizeIngress([]IngressRule{{Service: "http_status:503"}, {Hostname: "x.example.com", Service: "http://a:1"}, {Service: "http_status:404"}})
	if len(norm) != 2 || norm[1].Service != "http_status:503" && norm[1].Service != "http_status:404" {
		t.Fatalf("%+v", norm)
	}
}

func TestValidators(t *testing.T) {
	good := []string{"http://localhost:8080", "https://127.0.0.1:8443", "tcp://localhost:22", "ssh://localhost:22", "http_status:404", "unix:/var/run/x.sock", "hello_world"}
	for _, s := range good {
		if err := ValidateService(s); err != nil {
			t.Errorf("%s: %v", s, err)
		}
	}
	bad := []string{"", "localhost:8080", "ftp://x:1", "http://", "http://a b:80", "http_status:999", "http://localhost:99999"}
	for _, s := range bad {
		if err := ValidateService(s); err == nil {
			t.Errorf("%q should be rejected", s)
		}
	}
	for _, h := range []string{"a.example.com", "*.example.com", "xn--abc.example.org"} {
		if err := ValidateHostname(h); err != nil {
			t.Errorf("%s: %v", h, err)
		}
	}
	for _, h := range []string{"", "localhost", "a_b.example.com", "-a.example.com", "a..com", "exa mple.com"} {
		if err := ValidateHostname(h); err == nil {
			t.Errorf("%q should be rejected", h)
		}
	}
}

func TestDeleteTunnelCleanup(t *testing.T) {
	m, c := newMock(t, func(w http.ResponseWriter, r *http.Request, _ string) { ok(w, map[string]any{}) })
	if err := c.DeleteTunnel(context.Background(), "tun-1", true); err != nil {
		t.Fatal(err)
	}
	if m.count() != 2 || !strings.HasSuffix(m.calls[0].Path, "/connections") || m.calls[1].Method != "DELETE" {
		t.Fatalf("%+v", m.calls)
	}
}

// ---- DNS ----

func TestDNSValidation(t *testing.T) {
	tr, fa := true, false
	ttl30, ttl10 := 30, 10
	in := DNSInput{Type: "a", Name: "x.example.com", Content: "1.2.3.4", Proxied: &tr}
	if err := ValidateDNSInput(&in, true); err != nil || in.Type != "A" || in.TTL == nil || *in.TTL != 1 {
		t.Fatalf("proxied must force ttl=1: %+v %v", in, err)
	}
	if err := ValidateDNSInput(&DNSInput{Type: "TXT", Name: "x", Content: "v", Proxied: &tr}, true); err == nil {
		t.Fatal("TXT cannot be proxied")
	}
	if err := ValidateDNSInput(&DNSInput{Type: "A", Name: "x", Content: "1.1.1.1", TTL: &ttl10, Proxied: &fa}, true); err == nil {
		t.Fatal("ttl 10 should be rejected")
	}
	if err := ValidateDNSInput(&DNSInput{Type: "A", Name: "x", Content: "1.1.1.1", TTL: &ttl30}, true); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("c", MaxCommentLen+1)
	if err := ValidateDNSInput(&DNSInput{Comment: &long}, false); err == nil {
		t.Fatal("long comment should be rejected")
	}
}

func TestCreateDNSRecordSendsCommentTagsProxied(t *testing.T) {
	_, c := newMock(t, func(w http.ResponseWriter, r *http.Request, body string) {
		var got map[string]any
		_ = json.Unmarshal([]byte(body), &got)
		if got["proxied"] != true || got["comment"] != "hello" || got["ttl"] != float64(1) {
			t.Errorf("body = %s", body)
		}
		ok(w, map[string]any{"id": "r1", "type": "A", "name": "x.example.com", "content": "1.2.3.4", "proxied": true, "ttl": 1, "comment": "hello"})
	})
	tr, cm, tags := true, "hello", []string{"env:prod"}
	rec, err := c.CreateDNSRecord(context.Background(), "z1", DNSInput{Type: "A", Name: "x.example.com", Content: "1.2.3.4", Proxied: &tr, Comment: &cm, Tags: &tags})
	if err != nil || rec.ID != "r1" || !rec.Proxied || rec.Comment != "hello" {
		t.Fatalf("%+v %v", rec, err)
	}
}

func dnsMock(t *testing.T, existing []map[string]any) (*mockCF, *Client) {
	return newMock(t, func(w http.ResponseWriter, r *http.Request, body string) {
		switch {
		case r.Method == "GET":
			if r.URL.Query().Get("name") != "app.example.com" {
				t.Errorf("name filter missing: %s", r.URL.RawQuery)
			}
			ok(w, existing)
		case r.Method == "POST":
			ok(w, map[string]any{"id": "new", "type": "CNAME", "name": "app.example.com", "content": "tun-1.cfargotunnel.com", "proxied": true})
		case r.Method == "PATCH":
			ok(w, map[string]any{"id": "r1", "type": "CNAME", "name": "app.example.com", "content": "tun-1.cfargotunnel.com", "proxied": true})
		case r.Method == "DELETE":
			ok(w, map[string]any{"id": "x"})
		}
	})
}

func TestEnsureTunnelCNAME(t *testing.T) {
	ctx := context.Background()
	// 1. nothing exists -> created
	m, c := dnsMock(t, []map[string]any{})
	res, err := c.EnsureTunnelCNAME(ctx, "z1", "App.Example.com", "tun-1", false)
	if err != nil || res.Action != "created" {
		t.Fatalf("%+v %v", res, err)
	}
	last := m.calls[len(m.calls)-1]
	if last.Method != "POST" || !strings.Contains(last.Body, `"content":"tun-1.cfargotunnel.com"`) || !strings.Contains(last.Body, `"proxied":true`) {
		t.Fatalf("%+v", last)
	}
	// 2. already correct -> unchanged, no write
	m, c = dnsMock(t, []map[string]any{{"id": "r1", "type": "CNAME", "name": "app.example.com", "content": "tun-1.cfargotunnel.com", "proxied": true}})
	res, err = c.EnsureTunnelCNAME(ctx, "z1", "app.example.com", "tun-1", false)
	if err != nil || res.Action != "unchanged" || m.count() != 1 {
		t.Fatalf("%+v %v calls=%d", res, err, m.count())
	}
	// 3. conflicting A record -> error without overwrite, replaced with overwrite
	_, c = dnsMock(t, []map[string]any{{"id": "a1", "type": "A", "name": "app.example.com", "content": "9.9.9.9"}})
	if _, err = c.EnsureTunnelCNAME(ctx, "z1", "app.example.com", "tun-1", false); err == nil || !strings.Contains(err.Error(), "conflicting") {
		t.Fatalf("want conflict, got %v", err)
	}
	m, c = dnsMock(t, []map[string]any{{"id": "a1", "type": "A", "name": "app.example.com", "content": "9.9.9.9"}})
	res, err = c.EnsureTunnelCNAME(ctx, "z1", "app.example.com", "tun-1", true)
	if err != nil || res.Action != "created" {
		t.Fatalf("%+v %v", res, err)
	}
	methods := []string{}
	for _, cl := range m.calls {
		methods = append(methods, cl.Method)
	}
	if strings.Join(methods, ",") != "GET,DELETE,POST" {
		t.Fatalf("calls = %v", methods)
	}
	// 4. CNAME to elsewhere -> conflict, with overwrite patched
	_, c = dnsMock(t, []map[string]any{{"id": "r1", "type": "CNAME", "name": "app.example.com", "content": "old.example.net", "proxied": false}})
	if _, err = c.EnsureTunnelCNAME(ctx, "z1", "app.example.com", "tun-1", false); err == nil {
		t.Fatal("expected conflict")
	}
	m, c = dnsMock(t, []map[string]any{{"id": "r1", "type": "CNAME", "name": "app.example.com", "content": "old.example.net", "proxied": false}})
	if res, err = c.EnsureTunnelCNAME(ctx, "z1", "app.example.com", "tun-1", true); err != nil || res.Action != "updated" {
		t.Fatalf("%+v %v", res, err)
	}
	// 5. same target but orange cloud off -> fixed without overwrite
	_, c = dnsMock(t, []map[string]any{{"id": "r1", "type": "CNAME", "name": "app.example.com", "content": "tun-1.cfargotunnel.com", "proxied": false}})
	if res, err = c.EnsureTunnelCNAME(ctx, "z1", "app.example.com", "tun-1", false); err != nil || res.Action != "updated" {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestBatchDNSChunks(t *testing.T) {
	m, c := newMock(t, func(w http.ResponseWriter, r *http.Request, body string) { ok(w, map[string]any{}) })
	ids := make([]string, 0, 230)
	for i := 0; i < 230; i++ {
		ids = append(ids, fmt.Sprintf("r%d", i))
	}
	if err := c.BatchDNS(context.Background(), "z1", ids, nil); err != nil {
		t.Fatal(err)
	}
	if m.count() != 3 {
		t.Fatalf("expected 3 batches, got %d", m.count())
	}
	tr := true
	m2, c2 := newMock(t, func(w http.ResponseWriter, r *http.Request, body string) { ok(w, map[string]any{}) })
	err := c2.BatchDNS(context.Background(), "z1", []string{"d1"}, []BatchPatch{{ID: "p1", DNSInput: DNSInput{Proxied: &tr}}})
	if err != nil || m2.count() != 1 {
		t.Fatal(err)
	}
	var sent map[string][]map[string]any
	_ = json.Unmarshal([]byte(m2.calls[0].Body), &sent)
	if sent["deletes"][0]["id"] != "d1" || sent["patches"][0]["id"] != "p1" || sent["patches"][0]["proxied"] != true || sent["patches"][0]["ttl"] != float64(1) {
		t.Fatalf("body = %s", m2.calls[0].Body)
	}
}

func TestFilterDNS(t *testing.T) {
	recs := []DNSRecord{
		{ID: "1", Type: "A", Name: "www.example.com", Content: "1.1.1.1", Proxied: true, Comment: "frontend"},
		{ID: "2", Type: "CNAME", Name: "api.example.com", Content: "lb.example.net"},
		{ID: "3", Type: "TXT", Name: "example.com", Content: "v=spf1", Tags: []string{"mail"}},
	}
	if got := FilterDNS(recs, DNSQuery{Search: "FRONT"}); len(got) != 1 || got[0].ID != "1" {
		t.Fatalf("%+v", got)
	}
	if got := FilterDNS(recs, DNSQuery{Proxied: "false"}); len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	if got := FilterDNS(recs, DNSQuery{Type: "txt", Search: "mail"}); len(got) != 1 || got[0].ID != "3" {
		t.Fatalf("%+v", got)
	}
	if got := FilterDNS(recs, DNSQuery{}); got[0].Type != "A" || got[2].Type != "TXT" {
		t.Fatalf("sort order: %+v", got)
	}
}

// ---- cache ----

func TestPurgeValidation(t *testing.T) {
	bad := []PurgeRequest{
		{},
		{Everything: true, Hosts: []string{"a.example.com"}},
		{Files: []string{"/relative/path"}},
		{Files: []string{"ftp://a.example.com/x"}},
		{Hosts: []string{"not a host"}},
		{Prefixes: []string{"https://a.example.com/x"}},
		{Tags: []string{"a,b"}},
	}
	for i, p := range bad {
		if err := p.Validate(); err == nil {
			t.Errorf("case %d should fail: %+v", i, p)
		}
	}
	good := PurgeRequest{Files: []string{" https://a.example.com/x.css ", "https://a.example.com/x.css"}}
	if err := good.Validate(); err != nil || len(good.Files) != 1 {
		t.Fatalf("%+v %v", good, err)
	}
}

func TestPurgeCacheModesAndChunking(t *testing.T) {
	m, c := newMock(t, func(w http.ResponseWriter, r *http.Request, body string) {
		if r.URL.Path != "/zones/z1/purge_cache" || r.Method != "POST" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		ok(w, map[string]any{"id": "z1"})
	})
	res, err := c.PurgeCache(context.Background(), "z1", PurgeRequest{Everything: true})
	if err != nil || res.Mode != "everything" || m.calls[0].Body != `{"purge_everything":true}` {
		t.Fatalf("%+v %v %s", res, err, m.calls[0].Body)
	}
	files := make([]string, 65)
	for i := range files {
		files[i] = fmt.Sprintf("https://a.example.com/f%d.js", i)
	}
	m.calls = nil
	res, err = c.PurgeCache(context.Background(), "z1", PurgeRequest{Files: files})
	if err != nil || res.Batches != 3 || res.Items != 65 || m.count() != 3 {
		t.Fatalf("%+v %v calls=%d", res, err, m.count())
	}
	m.calls = nil
	if _, err = c.PurgeCache(context.Background(), "z1", PurgeRequest{Hosts: []string{"a.example.com"}}); err != nil || m.calls[0].Body != `{"hosts":["a.example.com"]}` {
		t.Fatalf("%v %s", err, m.calls[0].Body)
	}
	m.calls = nil
	if _, err = c.PurgeCache(context.Background(), "z1", PurgeRequest{Tags: []string{"t1"}}); err != nil || m.calls[0].Body != `{"tags":["t1"]}` {
		t.Fatalf("%v %s", err, m.calls[0].Body)
	}
	if _, err = c.PurgeCache(context.Background(), "../x", PurgeRequest{Everything: true}); err == nil {
		t.Fatal("invalid zone id must be rejected")
	}
}
