package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"panel/internal/auth"
	"panel/internal/provider"
	"panel/internal/store"
	"panel/internal/vault"
)

func TestProductV2Features(t *testing.T) {
	t.Setenv("PANEL_INIT_PASS", "AdminPass123!")
	t.Setenv("PANEL_DEMO_MODE", "1")
	t.Setenv("PANEL_DEMO_PASS", "DemoPass999!")
	dir := t.TempDir()
	v, _ := vault.LoadOrInit(dir)
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv := NewServer(st, provider.NewMock(dir))
	defer srv.Close()
	h := srv.Router(true)

	// Public demo-info endpoint
	drr := httptest.NewRecorder()
	h.ServeHTTP(drr, httptest.NewRequest(http.MethodGet, "/api/v1/public/demo-info", nil))
	if drr.Code != http.StatusOK || !strings.Contains(drr.Body.String(), `"DemoPass999!"`) {
		t.Fatalf("demo-info failed: %d %s", drr.Code, drr.Body.String())
	}

	// Admin login
	lb, _ := json.Marshal(map[string]string{"username": "admin", "password": "AdminPass123!"})
	lreq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(lb))
	lreq.Header.Set("Content-Type", "application/json")
	lreq.AddCookie(&http.Cookie{Name: auth.EntranceCookieName, Value: "panel"})
	lrr := httptest.NewRecorder()
	h.ServeHTTP(lrr, lreq)
	var ck *http.Cookie
	for _, c := range lrr.Result().Cookies() {
		if c.Name == auth.SessionCookieName {
			ck = c
		}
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

	// Import Compose / CasaOS template
	impYAML := "services:\n  demo:\n    image: nginx:1.27\n    ports:\n      - \"${WEB_PORT:-8089}:80\"\n    environment:\n      API_TOKEN: ${API_TOKEN:-}\nx-casaos:\n  title:\n    en_us: Demo Import\n"
	if rr := do(http.MethodPost, "/api/v1/apps/templates/import-compose", map[string]string{"compose_yaml": impYAML}); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "WEB_PORT") {
		t.Fatalf("import-compose failed: %d %s", rr.Code, rr.Body.String())
	}

	// Ping targets & latency query
	if rr := do(http.MethodPut, "/api/v1/fleet/ping-targets", map[string]any{"targets": []map[string]string{{"name": "CF", "host": "1.1.1.1"}}}); rr.Code != http.StatusOK {
		t.Fatalf("put ping-targets failed: %d %s", rr.Code, rr.Body.String())
	}
	if rr := do(http.MethodGet, "/api/v1/fleet/latency?hours=24", nil); rr.Code != http.StatusOK {
		t.Fatalf("get fleet latency failed: %d %s", rr.Code, rr.Body.String())
	}

	// FX rates & CSV export
	if rr := do(http.MethodPut, "/api/v1/nodes/assets/fx-rates", map[string]any{"rates": map[string]float64{"USD": 7.5}}); rr.Code != http.StatusOK {
		t.Fatalf("put fx-rates failed: %d %s", rr.Code, rr.Body.String())
	}
	if rr := do(http.MethodGet, "/api/v1/nodes/assets/export.csv", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "MonthlyCNY") {
		t.Fatalf("export csv failed: %d %s", rr.Code, rr.Body.String())
	}

	// AI inspection latest & snapshot
	if rr := do(http.MethodGet, "/api/v1/ai/inspect/latest", nil); rr.Code != http.StatusOK {
		t.Fatalf("ai inspect latest failed: %d %s", rr.Code, rr.Body.String())
	}
	if snap := srv.buildInspectionSnapshot(); !strings.Contains(snap, "节点总数") {
		t.Fatalf("unexpected inspection snapshot: %s", snap)
	}
}
