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

func TestAIOpsPermissionsRiskAndExecution(t *testing.T) {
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

	login := func(u, p string) *http.Cookie {
		b, _ := json.Marshal(map[string]string{"username": u, "password": p})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: auth.EntranceCookieName, Value: "panel"})
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		for _, c := range rr.Result().Cookies() {
			if c.Name == auth.SessionCookieName {
				return c
			}
		}
		t.Fatalf("login %s failed: %d %s", u, rr.Code, rr.Body.String())
		return nil
	}
	do := func(ck *http.Cookie, method, path string, body any, confirm bool) *httptest.ResponseRecorder {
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

	adminCK := login("admin", "AdminPass123!")
	// Create viewer
	if rr := do(adminCK, http.MethodPost, "/api/v1/auth/users", map[string]string{
		"username": "v_ai", "password": "ViewerPass123!", "role": "viewer",
	}, false); rr.Code != http.StatusOK {
		t.Fatalf("create viewer: %d %s", rr.Code, rr.Body.String())
	}
	viewerCK := login("v_ai", "ViewerPass123!")

	// Viewer cannot execute commands
	if rr := do(viewerCK, http.MethodPost, "/api/v1/ai/command/execute", map[string]any{"command": "echo hi"}, true); rr.Code != http.StatusForbidden {
		t.Fatalf("viewer expected 403, got %d", rr.Code)
	}

	// Missing X-Confirm-Action rejected
	if rr := do(adminCK, http.MethodPost, "/api/v1/ai/command/execute", map[string]any{"command": "echo hi"}, false); rr.Code != http.StatusForbidden {
		t.Fatalf("missing confirm expected 403, got %d", rr.Code)
	}

	// Classify works
	rr := do(adminCK, http.MethodPost, "/api/v1/ai/command/classify", map[string]any{"command": "rm -rf /"}, false)
	if rr.Code != http.StatusOK {
		t.Fatalf("classify failed: %d", rr.Code)
	}
	if !bytes.Contains(rr.Body.Bytes(), []byte(`"dangerous"`)) {
		t.Fatalf("expected dangerous classification: %s", rr.Body.String())
	}

	// Dangerous blocked by default
	if rr := do(adminCK, http.MethodPost, "/api/v1/ai/command/execute", map[string]any{"command": "reboot", "confirm_node_name": "local"}, true); rr.Code != http.StatusForbidden {
		t.Fatalf("dangerous command should be blocked by default, got %d", rr.Code)
	}

	// Dangerous enabled still requires matching node name
	_ = st.SetSetting("ai_allow_dangerous_exec", "true", false)
	if rr := do(adminCK, http.MethodPost, "/api/v1/ai/command/execute", map[string]any{"command": "reboot", "confirm_node_name": "wrong-node"}, true); rr.Code != http.StatusForbidden {
		t.Fatalf("mismatched node name must be rejected, got %d", rr.Code)
	}

	// Read-only command executes & writes audit
	rr = do(adminCK, http.MethodPost, "/api/v1/ai/command/execute", map[string]any{"command": "echo panel-ai-ok"}, true)
	if rr.Code != http.StatusOK || !bytes.Contains(rr.Body.Bytes(), []byte("panel-ai-ok")) {
		t.Fatalf("expected ok output, got %d %s", rr.Code, rr.Body.String())
	}
	var auditCnt int
	_ = st.DB.QueryRow(`SELECT COUNT(1) FROM audit_logs WHERE module='ai' AND action='ai_command_exec'`).Scan(&auditCnt)
	if auditCnt != 1 {
		t.Fatalf("expected 1 ai_command_exec audit row, got %d", auditCnt)
	}
}
