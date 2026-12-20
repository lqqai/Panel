package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"panel/internal/auth"
	"panel/internal/provider"
	"panel/internal/store"
	"panel/internal/vault"
)

type onboardingResp struct {
	Code int              `json:"code"`
	Data onboardingStatus `json:"data"`
}

func TestOnboardingStatusAndDismiss(t *testing.T) {
	t.Setenv("PANEL_INIT_PASS", "AdminPass123!")
	dir := t.TempDir()
	v, err := vault.LoadOrInit(dir)
	if err != nil {
		t.Fatalf("vault init: %v", err)
	}
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatalf("store open: %v", err)
	}
	defer st.Close()

	srv := NewServer(st, provider.New(dir))
	h := srv.Router(true)

	login := func(user, pass string) *http.Cookie {
		b, _ := json.Marshal(map[string]string{"username": user, "password": pass})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: auth.EntranceCookieName, Value: "panel"})
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("login %s failed: %d %s", user, rr.Code, rr.Body.String())
		}
		for _, c := range rr.Result().Cookies() {
			if c.Name == auth.SessionCookieName {
				return c
			}
		}
		t.Fatalf("missing session cookie for %s", user)
		return nil
	}
	do := func(method, path string, cookie *http.Cookie, body any) *httptest.ResponseRecorder {
		var rdr *bytes.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rdr = bytes.NewReader(raw)
		} else {
			rdr = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, rdr)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}
	status := func(cookie *http.Cookie) onboardingStatus {
		t.Helper()
		rr := do(http.MethodGet, "/api/v1/onboarding/status", cookie, nil)
		if rr.Code != http.StatusOK {
			t.Fatalf("onboarding status: %d %s", rr.Code, rr.Body.String())
		}
		var resp onboardingResp
		if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return resp.Data
	}

	// Unauthenticated access is rejected.
	if rr := do(http.MethodGet, "/api/v1/onboarding/status", nil, nil); rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without session, got %d", rr.Code)
	}

	admin := login("admin", "AdminPass123!")
	s0 := status(admin)
	if s0.PasswordChanged || s0.TOTPEnabled || s0.NotifyChannels != 0 || s0.RemoteNodes != 0 || s0.BackupJobs != 0 || s0.HTTPSTrusted || s0.Dismissed {
		t.Fatalf("fresh install should have nothing completed: %+v", s0)
	}
	if s0.Total != 5 || s0.Completed != 0 || len(s0.Steps) != 6 {
		t.Fatalf("unexpected totals: total=%d completed=%d steps=%d", s0.Total, s0.Completed, len(s0.Steps))
	}

	// Password change is tracked.
	if rr := do(http.MethodPut, "/api/v1/settings/password", admin, map[string]string{
		"current_password": "AdminPass123!",
		"new_password":     "AdminPassNew1!",
	}); rr.Code != http.StatusOK {
		t.Fatalf("change password: %d %s", rr.Code, rr.Body.String())
	}

	// Seed a notify channel, a remote node and a backup cron job.
	now := time.Now().Unix()
	mustExec := func(q string, args ...any) {
		if _, err := st.DB.Exec(q, args...); err != nil {
			t.Fatalf("exec %q: %v", q, err)
		}
	}
	mustExec(`INSERT INTO notify_channels(id, name, channel_type, config_enc, subscribed_events_json, enabled, created_at, updated_at) VALUES('nc_1','tg','telegram','x','[]',1,?,?)`, now, now)
	mustExec(`INSERT INTO nodes(id, name, is_local, created_at, updated_at) VALUES('node_r1','remote-1',0,?,?)`, now, now)
	mustExec(`INSERT INTO cron_jobs(id, node_id, name, job_type, cron_expr, payload_json, created_at, updated_at) VALUES('cj_1','local','nightly','db_backup','0 3 * * *','{}',?,?)`, now, now)
	mustExec(`INSERT INTO cron_jobs(id, node_id, name, job_type, cron_expr, payload_json, created_at, updated_at) VALUES('cj_2','local','shell','shell','0 3 * * *','{}',?,?)`, now, now)

	s1 := status(admin)
	if !s1.PasswordChanged {
		t.Fatalf("password change should be detected")
	}
	if s1.NotifyChannels != 1 || s1.RemoteNodes != 1 || s1.BackupJobs != 1 {
		t.Fatalf("unexpected counts: %+v", s1)
	}
	if s1.Completed != 4 || s1.Total != 5 {
		t.Fatalf("expected 4/5 completed, got %d/%d", s1.Completed, s1.Total)
	}

	// The per-user keys cannot be forged through the generic settings API.
	_ = do(http.MethodPut, "/api/v1/settings", admin, map[string]string{"onboarding_dismissed:usr_admin": "1"})
	if status(admin).Dismissed {
		t.Fatalf("settings API must not be able to write onboarding keys")
	}

	// Dismiss + reopen.
	if rr := do(http.MethodPost, "/api/v1/onboarding/dismiss", admin, nil); rr.Code != http.StatusOK {
		t.Fatalf("dismiss: %d %s", rr.Code, rr.Body.String())
	}
	if s := status(admin); !s.Dismissed || s.DismissedAt == 0 {
		t.Fatalf("expected dismissed state, got %+v", s)
	}
	if rr := do(http.MethodPost, "/api/v1/onboarding/dismiss", admin, map[string]bool{"dismissed": false}); rr.Code != http.StatusOK {
		t.Fatalf("reopen: %d %s", rr.Code, rr.Body.String())
	}
	if status(admin).Dismissed {
		t.Fatalf("expected checklist reopened")
	}

	// Viewer: only account steps count, dismissal is allowed and isolated per user.
	if rr := do(http.MethodPost, "/api/v1/auth/users", admin, map[string]string{
		"username": "readonly", "password": "ViewerPass123!", "role": "viewer",
	}); rr.Code != http.StatusOK {
		t.Fatalf("create viewer: %d %s", rr.Code, rr.Body.String())
	}
	viewer := login("readonly", "ViewerPass123!")
	vs := status(viewer)
	if vs.Total != 2 || vs.PasswordChanged {
		t.Fatalf("viewer totals unexpected: %+v", vs)
	}
	if rr := do(http.MethodPost, "/api/v1/onboarding/dismiss", viewer, nil); rr.Code != http.StatusOK {
		t.Fatalf("viewer dismiss: %d %s", rr.Code, rr.Body.String())
	}
	if !status(viewer).Dismissed {
		t.Fatalf("viewer dismissal not persisted")
	}
	if status(admin).Dismissed {
		t.Fatalf("viewer dismissal leaked to admin")
	}
}

func TestOnboardingUserKey(t *testing.T) {
	if onboardingUserKey(onboardingDismissKeyPrefix, "  ") != "" {
		t.Fatalf("blank user id must yield empty key")
	}
	long := make([]byte, onboardingMaxUserIDKeyLength+1)
	for i := range long {
		long[i] = 'a'
	}
	if onboardingUserKey(onboardingDismissKeyPrefix, string(long)) != "" {
		t.Fatalf("over-long user id must yield empty key")
	}
	if got := onboardingUserKey(onboardingPasswordKeyPrefix, "usr_admin"); got != "password_changed:usr_admin" {
		t.Fatalf("unexpected key %q", got)
	}
}
