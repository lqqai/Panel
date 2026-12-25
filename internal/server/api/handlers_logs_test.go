package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"panel/internal/agentcore/logs"
	"panel/internal/auth"
	"panel/internal/provider"
	"panel/internal/store"
	"panel/internal/vault"
)

func TestFleetNodeLogQuery(t *testing.T) {
	v := url.Values{
		"node_id":  {"n1"},
		"node_ids": {"a,b"},
		"limit":    {"20"},
		"offset":   {"40"},
		"q":        {"timeout"},
		"level":    {"warn"},
		"source":   {"docker:web"},
	}
	got, err := url.ParseQuery(fleetNodeLogQuery(v, 60))
	if err != nil {
		t.Fatal(err)
	}
	if got.Get("limit") != "60" || got.Get("offset") != "0" {
		t.Errorf("window not widened: %v", got)
	}
	if got.Get("node_id") != "" || got.Get("node_ids") != "" {
		t.Errorf("node selectors must be dropped: %v", got)
	}
	if got.Get("q") != "timeout" || got.Get("level") != "warn" || got.Get("source") != "docker:web" {
		t.Errorf("filters lost: %v", got)
	}
	if v.Get("limit") != "20" {
		t.Error("input must not be mutated")
	}
}

func TestMergeFleetLogs(t *testing.T) {
	parts := []fleetNodeLogs{
		{NodeID: "n1", NodeName: "alpha", Res: logs.Result{Supported: true, Total: 2, Items: []logs.Entry{
			{TS: 300, Source: "docker:a", Message: "a-300"},
			{TS: 100, Source: "docker:a", Message: "a-100"},
		}, Notices: []logs.Notice{{Code: logs.NoticeTruncated}}, Truncated: true}},
		{NodeID: "n2", NodeName: "beta", Res: logs.Result{Supported: true, Total: 2, Items: []logs.Entry{
			{TS: 200, Source: "agent", Message: "b-200"},
			{TS: 50, Source: "agent", Message: "b-50"},
		}}},
		{NodeID: "n3", NodeName: "gamma", Err: "unreachable"},
	}
	out := mergeFleetLogs(parts, 1, 2)
	items := out["items"].([]logs.Entry)
	if len(items) != 2 || items[0].Message != "b-200" || items[1].Message != "a-100" {
		t.Fatalf("unexpected page: %+v", items)
	}
	if items[0].NodeID != "n2" || items[0].NodeName != "beta" || items[1].NodeName != "alpha" {
		t.Errorf("node tags missing: %+v", items)
	}
	if out["total"].(int) != 4 || out["truncated"].(bool) != true {
		t.Errorf("total/truncated: %v %v", out["total"], out["truncated"])
	}
	if errs := out["errors"].([]map[string]string); len(errs) != 1 || errs[0]["node_id"] != "n3" {
		t.Errorf("errors = %+v", errs)
	}
	if n := out["notices"].([]logs.Notice); len(n) != 1 || n[0].NodeID != "n1" {
		t.Errorf("notices = %+v", n)
	}
	if nodes := out["nodes"].([]map[string]any); len(nodes) != 2 {
		t.Errorf("nodes = %+v", nodes)
	}
}

func TestLogRoutesEndToEnd(t *testing.T) {
	t.Setenv("PANEL_INIT_PASS", "TestPass123!")
	dir := t.TempDir()
	v, err := vault.LoadOrInit(dir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv := NewServer(st, provider.New(dir))
	defer srv.Close()
	h := srv.Router(false)
	login, err := srv.authSvc.Login("admin", "TestPass123!", "127.0.0.1", "test")
	if err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: auth.SessionCookieName, Value: login.Token}
	get := func(path string, authed bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if authed {
			req.AddCookie(cookie)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	if rr := get("/api/v1/logs/search", false); rr.Code != http.StatusUnauthorized {
		t.Errorf("unauthenticated search: got %d", rr.Code)
	}
	for _, bad := range []string{
		"/api/v1/logs/search?level=loud",
		"/api/v1/logs/search?source=docker%3Aa%3Bb",
		"/api/v1/logs/search?source=docker%3A%24%28id%29",
		"/api/v1/logs/search?source=systemd:--help",
		"/api/v1/logs/search?from=nope",
		"/api/v1/logs/search?limit=0",
		"/api/v1/fleet/logs?since=9y",
		"/api/v1/fleet/logs?offset=990&limit=100",
	} {
		if rr := get(bad, true); rr.Code != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400 (%s)", bad, rr.Code, rr.Body.String())
		}
	}

	var sources apiResp[logs.SourcesResult]
	rr := get("/api/v1/logs/sources", true)
	if rr.Code != http.StatusOK || json.Unmarshal(rr.Body.Bytes(), &sources) != nil || sources.Data.Sources == nil || sources.Data.Notices == nil {
		t.Fatalf("sources: %d %s", rr.Code, rr.Body.String())
	}

	var search apiResp[logs.Result]
	rr = get("/api/v1/logs/search?q=x&level=error&since=1h&limit=5", true)
	if rr.Code != http.StatusOK || json.Unmarshal(rr.Body.Bytes(), &search) != nil || search.Data.Items == nil || search.Data.Limit != 5 {
		t.Fatalf("search: %d %s", rr.Code, rr.Body.String())
	}

	var fleet apiResp[struct {
		Items  []logs.Entry        `json:"items"`
		Errors []map[string]string `json:"errors"`
	}]
	rr = get("/api/v1/fleet/logs?limit=10&type=nginx", true)
	if rr.Code != http.StatusOK || json.Unmarshal(rr.Body.Bytes(), &fleet) != nil || fleet.Data.Items == nil {
		t.Fatalf("fleet: %d %s", rr.Code, rr.Body.String())
	}
}

func TestLogRequestRestrictions(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/logs/search", nil)
	if viewer, scope := logRequestRestrictions(req); viewer || len(scope) != 0 {
		t.Errorf("default request should be unrestricted: %v %v", viewer, scope)
	}
	req.Header.Set("X-Panel-Role", "viewer")
	req.Header.Set("X-Panel-Container-Scope", "db, web")
	viewer, scope := logRequestRestrictions(req)
	if !viewer || len(scope) != 2 || scope[0] != "db" || scope[1] != "web" {
		t.Errorf("forwarded restrictions lost: %v %v", viewer, scope)
	}
	entries := []logs.Entry{{Message: "login password=hunter2 ok"}}
	redactLogEntries(entries)
	if entries[0].Message == "login password=hunter2 ok" {
		t.Error("secrets must be redacted for viewers")
	}
}
