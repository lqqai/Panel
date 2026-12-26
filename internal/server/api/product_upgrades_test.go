package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"panel/internal/agentcore/hostsys"
	"panel/internal/auth"
	"panel/internal/provider"
	"panel/internal/server/tgbot"
	"panel/internal/store"
	"panel/internal/vault"
)

func TestProductUpgradesRoutesAndTGBot(t *testing.T) {
	hostsys.ForceMock = true
	defer func() { hostsys.ForceMock = false }()
	t.Setenv("PANEL_INIT_PASS", "UpgradesPass123!")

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

	srv := NewServer(st, provider.NewMock(dir))
	defer srv.Close()
	h := srv.Router(true)

	// Verify new TG commands registered
	seen := make(map[string]bool)
	for _, c := range srv.tgCommands() {
		seen[c.Name] = true
	}
	for _, want := range []string{"cve", "certs", "backup", "ai"} {
		if !seen[want] {
			t.Fatalf("missing expected TG command /%s", want)
		}
	}
	// Verify act:restart rejects unknown action
	if _, err := srv.handleTGAction(context.Background(), tgbot.Caller{UserID: 1}, "act:delete:local:foo"); err == nil {
		t.Fatal("expected unsupported TG action to fail")
	}

	login, err := srv.authSvc.Login("admin", "UpgradesPass123!", "127.0.0.1", "test")
	if err != nil {
		t.Fatal(err)
	}
	ck := &http.Cookie{Name: auth.SessionCookieName, Value: login.Token}

	// Passkeys list endpoint works
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/passkeys", nil)
	req.AddCookie(ck)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("passkeys list: %d %s", rr.Code, rr.Body.String())
	}

	// Container batch remove requires confirm header
	body, _ := json.Marshal(map[string]any{"ids": []string{"abc"}, "action": "remove"})
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/docker/containers/batch", bytes.NewReader(body))
	req2.Header.Set("Content-Type", "application/json")
	req2.AddCookie(ck)
	rr2 := httptest.NewRecorder()
	h.ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for batch remove without confirm, got %d", rr2.Code)
	}

	// Container resources validation
	badRes, _ := json.Marshal(map[string]any{"cpus": -1, "memory_mb": 256})
	req3 := httptest.NewRequest(http.MethodPost, "/api/v1/docker/containers/abc/resources", bytes.NewReader(badRes))
	req3.Header.Set("Content-Type", "application/json")
	req3.AddCookie(ck)
	rr3 := httptest.NewRecorder()
	h.ServeHTTP(rr3, req3)
	if rr3.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for negative cpus, got %d", rr3.Code)
	}

	// Backup volume/stack name validation rejects path traversal and leading dashes
	if err := validateBackupDockerName("stack_name", "../etc"); err == nil {
		t.Fatal("expected traversal stack_name to be rejected")
	}
	if err := validateBackupDockerName("volume_name", "-bad"); err == nil {
		t.Fatal("expected leading-dash volume_name to be rejected")
	}
	if err := validateBackupDockerName("stack_name", "my-app_01.stack"); err != nil {
		t.Fatalf("unexpected error for valid stack_name: %v", err)
	}
}
