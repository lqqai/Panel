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

func TestAllRegisteredRoutesHaveRBACMapping(t *testing.T) {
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

	// Check every node route pattern registered via registerNodeAPIRoutes
	var patterns []string
	srv.registerNodeAPIRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerAppStoreRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerFleetRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerAIOpsRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerRBACRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerDeployRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerFleetExtraRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerAIInspectRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerAutomationRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerWhoisRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerBackupExtRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerSSORoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerAuditExtRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerAIPlaybookRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerMCPRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerIaCRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerMobileRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerLogExtRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerDeployExtRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerStreamRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerDatabaseExtRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerMeshRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerExtraSystemRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerPluginRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerZeroTrustRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerStorageAdvRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerPVERoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerAIInfraRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})
	srv.registerDockerGitOpsRoutes(func(pattern string, _ http.HandlerFunc) {
		patterns = append(patterns, pattern)
	})

	for _, pat := range patterns {
		parts := strings.SplitN(pat, " ", 2)
		if len(parts) != 2 {
			continue
		}
		method, path := parts[0], parts[1]
		samplePath := strings.NewReplacer("{id}", "x", "{name}", "x", "{action}", "x", "{rid}", "x", "{lang}", "node", "{version}", "1", "{lineNo}", "1", "{username}", "u", "{ip}", "1.2.3.4", "{host}", "h", "{slug}", "s").Replace(path)
		if _, _, mapped := auth.ResolveRoutePermission(method, samplePath); !mapped {
			t.Errorf("unmapped RBAC route %s %s (sample %s): add prefix rule in internal/auth/rbac.go", method, path, samplePath)
		}
	}
}

func TestCustomRoleNodeAndContainerGrants(t *testing.T) {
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

	// Add a second node for grant testing
	_, err = st.DB.Exec(`INSERT INTO nodes(id, name, is_local, public_ip, status, created_at, updated_at) VALUES ('node_b', 'hk-b', 0, '203.0.113.2', 'offline', 1, 1)`)
	if err != nil {
		t.Fatal(err)
	}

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
	do := func(ck *http.Cookie, method, path, nodeID string, body any, confirm bool) *httptest.ResponseRecorder {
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
		if nodeID != "" {
			req.Header.Set("X-Node-ID", nodeID)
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

	// Built-in roles seeded
	rr := do(adminCK, http.MethodGet, "/api/v1/auth/roles", "local", nil, false)
	if rr.Code != http.StatusOK || !bytes.Contains(rr.Body.Bytes(), []byte(`"operator"`)) {
		t.Fatalf("expected builtin operator role: %d %s", rr.Code, rr.Body.String())
	}

	// Create custom role allowing only containers read/write and nodes read
	rr = do(adminCK, http.MethodPost, "/api/v1/auth/roles", "local", map[string]any{
		"name":        "friend_box",
		"description": "single node containers only",
		"permissions": map[string][]string{
			"nodes":      {"read"},
			"containers": {"read", "write"},
		},
	}, false)
	if rr.Code != http.StatusOK {
		t.Fatalf("create role failed: %d %s", rr.Code, rr.Body.String())
	}

	// Create user granted only node "local" and container "allowed-app"
	rr = do(adminCK, http.MethodPost, "/api/v1/auth/users", "local", map[string]any{
		"username":         "friend",
		"password":         "FriendPass123!",
		"role":             "friend_box",
		"node_grants":      []string{"local"},
		"container_grants": map[string][]string{"local": {"allowed-app"}},
	}, false)
	if rr.Code != http.StatusOK {
		t.Fatalf("create friend user failed: %d %s", rr.Code, rr.Body.String())
	}

	friendCK := login("friend", "FriendPass123!")

	// /auth/me includes effective permissions & grants
	rr = do(friendCK, http.MethodGet, "/api/v1/auth/me", "local", nil, false)
	if rr.Code != http.StatusOK || !bytes.Contains(rr.Body.Bytes(), []byte(`"allowed-app"`)) {
		t.Fatalf("auth/me missing grants: %d %s", rr.Code, rr.Body.String())
	}

	// /api/v1/nodes only shows granted node "local"
	rr = do(friendCK, http.MethodGet, "/api/v1/nodes", "local", nil, false)
	if rr.Code != http.StatusOK || bytes.Contains(rr.Body.Bytes(), []byte(`"node_b"`)) {
		t.Fatalf("friend should not see ungranted node_b: %s", rr.Body.String())
	}

	// Access to ungranted node_b is rejected with 403
	if rr := do(friendCK, http.MethodGet, "/api/v1/docker/containers", "node_b", nil, false); rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for ungranted node_b, got %d", rr.Code)
	}

	// Unpermitted module (settings / users) is rejected with 403
	if rr := do(friendCK, http.MethodGet, "/api/v1/settings", "local", nil, false); rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for settings, got %d", rr.Code)
	}

	// Container scope blocks ungranted container action
	if rr := do(friendCK, http.MethodPost, "/api/v1/docker/containers/other-secret/restart", "local", nil, false); rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for ungranted container, got %d", rr.Code)
	}

	// Denial should be audited
	var denyCnt int
	_ = st.DB.QueryRow(`SELECT COUNT(1) FROM audit_logs WHERE action IN ('rbac_denied','node_grant_denied')`).Scan(&denyCnt)
	if denyCnt == 0 {
		t.Fatal("expected RBAC denial audit rows")
	}

	// Cannot delete in-use role
	if rr := do(adminCK, http.MethodDelete, "/api/v1/auth/roles/role_friend_box", "local", nil, true); rr.Code != http.StatusConflict {
		t.Fatalf("expected 409 deleting role in use, got %d", rr.Code)
	}
}
