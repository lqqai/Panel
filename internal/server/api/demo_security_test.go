package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"panel/internal/auth"
	"panel/internal/provider"
	"panel/internal/store"
	"panel/internal/vault"
)

func TestDemoModeSecuritySandbox(t *testing.T) {
	t.Setenv("PANEL_DEMO_MODE", "1")
	t.Setenv("PANEL_DEMO_PASS", "DemoTest123!")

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

	// Ensure init_admin.txt is not written in demo mode.
	if _, err := os.Stat(filepath.Join(dir, "init_admin.txt")); err == nil {
		t.Fatalf("init_admin.txt must not be created when PANEL_DEMO_MODE=1")
	}

	// Clear entrance for direct demo test.
	_ = st.SetSetting("entrance_code", "", false)

	srv := NewServer(st, provider.NewMock(dir))
	defer srv.Close()
	h := srv.Router(true)

	// Public demo-info endpoint returns demo account.
	drr := httptest.NewRecorder()
	h.ServeHTTP(drr, httptest.NewRequest(http.MethodGet, "/api/v1/public/demo-info", nil))
	if drr.Code != http.StatusOK || !strings.Contains(drr.Body.String(), `"DemoTest123!"`) {
		t.Fatalf("demo-info failed: %d %s", drr.Code, drr.Body.String())
	}

	// Admin login must be blocked in demo mode.
	adminBody, _ := json.Marshal(map[string]string{"username": "admin", "password": "any"})
	areq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(adminBody))
	areq.Header.Set("Content-Type", "application/json")
	arr := httptest.NewRecorder()
	h.ServeHTTP(arr, areq)
	if arr.Code != http.StatusForbidden {
		t.Fatalf("admin login should return 403 in demo mode, got %d: %s", arr.Code, arr.Body.String())
	}

	// Demo login must succeed.
	demoBody, _ := json.Marshal(map[string]string{"username": "demo", "password": "DemoTest123!"})
	lreq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(demoBody))
	lreq.Header.Set("Content-Type", "application/json")
	lrr := httptest.NewRecorder()
	h.ServeHTTP(lrr, lreq)
	if lrr.Code != http.StatusOK {
		t.Fatalf("demo login failed: %d %s", lrr.Code, lrr.Body.String())
	}
	var ck *http.Cookie
	for _, c := range lrr.Result().Cookies() {
		if c.Name == auth.SessionCookieName {
			ck = c
		}
	}
	if ck == nil {
		t.Fatalf("demo login did not set session cookie")
	}

	do := func(method, path string, body any) *httptest.ResponseRecorder {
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
		req.AddCookie(ck)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	// Mutating endpoints must all be blocked (403).
	mutating := [][2]string{
		{http.MethodPut, "/api/v1/settings/password"},
		{http.MethodPost, "/api/v1/auth/2fa/setup"},
		{http.MethodPost, "/api/v1/auth/2fa/enable"},
		{http.MethodDelete, "/api/v1/auth/sessions/s_123"},
		{http.MethodPost, "/api/v1/host/exec"},
		{http.MethodPost, "/api/v1/ai/chat/stream"},
		{http.MethodPost, "/api/v1/docker/containers"},
		{http.MethodPost, "/api/v1/onboarding/dismiss"},
		{http.MethodPost, "/api/v1/public/deploy-webhook/dep_1"},
	}
	for _, tc := range mutating {
		rr := do(tc[0], tc[1], map[string]string{})
		if rr.Code != http.StatusForbidden {
			t.Errorf("expected 403 for %s %s in demo mode, got %d: %s", tc[0], tc[1], rr.Code, rr.Body.String())
		}
	}

	// Sensitive reads & forbidden WebSocket endpoints must all be blocked (403).
	deniedReads := []string{
		"/api/v1/files/list",
		"/api/v1/files/content?path=/etc/passwd",
		"/api/v1/databases/sqlite/inspect",
		"/api/v1/settings",
		"/api/v1/audits",
		"/api/v1/journal",
		"/api/v1/docker/stacks",
		"/api/v1/auth/sessions",
		"/api/v1/agent/install.sh",
		"/api/v1/databases/servers/s1/password",
		"/api/v1/metrics/prometheus",
		"/ws/v1/ssh/terminal",
		"/ws/agent",
		"/ws/v1/docker/containers/abc/logs",
		"/ws/v1/docker/containers/abc/exec",
	}
	for _, p := range deniedReads {
		rr := do(http.MethodGet, p, nil)
		if rr.Code != http.StatusForbidden {
			t.Errorf("expected 403 for GET %s in demo mode, got %d: %s", p, rr.Code, rr.Body.String())
		}
	}

	// AgentRouter must also block agent enrollment in demo mode.
	ar := srv.AgentRouter()
	arrAgent := httptest.NewRecorder()
	ar.ServeHTTP(arrAgent, httptest.NewRequest(http.MethodGet, "/api/v1/agent/install.sh", nil))
	if arrAgent.Code != http.StatusForbidden {
		t.Errorf("expected 403 on AgentRouter /api/v1/agent/install.sh in demo mode, got %d", arrAgent.Code)
	}

	// Safe showcase reads must return 200.
	allowedReads := []string{
		"/api/v1/public/demo-info",
		"/api/v1/auth/me",
		"/api/v1/metrics/overview",
		"/api/v1/nodes",
		"/api/v1/nodes/assets/summary",
		"/api/v1/fleet/containers",
		"/api/v1/fleet/alerts",
		"/api/v1/fleet/latency?hours=24",
		"/api/v1/apps/templates",
		"/api/v1/monitors/uptime",
		"/api/v1/monitors/events",
		"/api/v1/ai/inspect/latest",
	}
	for _, p := range allowedReads {
		rr := do(http.MethodGet, p, nil)
		if rr.Code != http.StatusOK {
			t.Errorf("expected 200 for GET %s in demo mode, got %d: %s", p, rr.Code, rr.Body.String())
		}
	}
}
