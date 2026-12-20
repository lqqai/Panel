package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"panel/internal/auth"
	"panel/internal/provider"
	"panel/internal/store"
	"panel/internal/vault"
)

func TestAppStoreEndpoints(t *testing.T) {
	t.Setenv("PANEL_INIT_PASS", "AdminPass123!")
	dir := t.TempDir()
	v, _ := vault.LoadOrInit(dir)
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv := NewServer(st, provider.New(dir))
	defer srv.Close()
	h := srv.Router(true)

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

	do := func(method, path string, body any, confirm bool) *httptest.ResponseRecorder {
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
		if confirm {
			req.Header.Set("X-Confirm-Action", "true")
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	rr := do(http.MethodGet, "/api/v1/apps/templates", nil, false)
	if rr.Code != http.StatusOK {
		t.Fatalf("list templates: %d %s", rr.Code, rr.Body.String())
	}
	var tplEnv struct {
		Data []map[string]any `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &tplEnv)
	if len(tplEnv.Data) < 20 {
		t.Fatalf("expected >= 20 templates, got %d", len(tplEnv.Data))
	}

	// Sources CRUD
	if rr := do(http.MethodPut, "/api/v1/apps/sources", map[string]any{"sources": []string{"https://example.com/index.json"}}, false); rr.Code != http.StatusOK {
		t.Fatalf("put sources: %d %s", rr.Code, rr.Body.String())
	}
	if rr := do(http.MethodPut, "/api/v1/apps/sources", map[string]any{"sources": []string{"ftp://bad"}}, false); rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for bad source url, got %d", rr.Code)
	}

	// Validate install port error
	if rr := do(http.MethodPost, "/api/v1/apps/install", map[string]any{"slug": "memos", "name": "memos-bad", "values": map[string]string{"MEMOS_PORT": "99999"}}, false); rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid port, got %d", rr.Code)
	}

	// Installed list works
	if rr := do(http.MethodGet, "/api/v1/apps/installed", nil, false); rr.Code != http.StatusOK {
		t.Fatalf("list installed: %d %s", rr.Code, rr.Body.String())
	}
}
