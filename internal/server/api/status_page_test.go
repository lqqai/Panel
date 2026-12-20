package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"panel/internal/auth"
	"panel/internal/provider"
	"panel/internal/store"
	"panel/internal/vault"
)

func TestPublicStatusPageProbeAndSanitization(t *testing.T) {
	t.Setenv("PANEL_INIT_PASS", "AdminPass123!")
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

	now := time.Now().Unix()
	_, err = st.DB.Exec(
		`INSERT INTO nodes(id, name, is_local, public_ip, provider, node_group, renew_price, currency, traffic_limit_gb, status, os, arch, created_at, updated_at)
		 VALUES ('node_pub_1', 'Frankfurt-DE', 0, '203.0.113.99', 'SecretHost', 'EU', 88.5, 'CNY', 1000, 'online', 'Debian 13', 'amd64', ?, ?)`,
		now, now,
	)
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.DB.Exec(
		`INSERT INTO uptime_monitors(id, name, monitor_type, target, enabled, last_status, last_latency_ms, last_checked_at, total_checks, success_checks, created_at, updated_at)
		 VALUES ('mon_1', 'Main API', 'http', 'https://api.example.com/health', 1, 'up', 42, ?, 2, 1, ?, ?)`,
		now, now, now,
	)
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.DB.Exec(
		`INSERT INTO monitor_checks(monitor_id, status, latency_ms, status_code, checked_at) VALUES ('mon_1', 'down', 999, 502, ?), ('mon_1', 'up', 42, 200, ?)`,
		now-60, now,
	)
	if err != nil {
		t.Fatal(err)
	}

	srv := NewServer(st, provider.NewMock(dir))
	defer srv.Close()
	h := srv.Router(true)

	// Login as admin to create status page.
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
	if ck == nil {
		t.Fatalf("admin login failed: %d %s", lrr.Code, lrr.Body.String())
	}

	body, _ := json.Marshal(map[string]any{
		"slug":         "probe-demo",
		"title":        "Fleet Probe",
		"description":  "Public multi-node telemetry",
		"monitor_ids":  []string{"mon_1"},
		"node_ids":     []string{"node_pub_1"},
		"enabled":      true,
		"show_targets": false,
		"show_nodes":   true,
	})
	sreq := httptest.NewRequest(http.MethodPost, "/api/v1/monitors/status-pages", bytes.NewReader(body))
	sreq.Header.Set("Content-Type", "application/json")
	sreq.AddCookie(ck)
	srr := httptest.NewRecorder()
	h.ServeHTTP(srr, sreq)
	if srr.Code != http.StatusOK {
		t.Fatalf("save status page failed: %d %s", srr.Code, srr.Body.String())
	}

	// Verify public JSON response.
	jrr := httptest.NewRecorder()
	h.ServeHTTP(jrr, httptest.NewRequest(http.MethodGet, "/api/v1/public/status/probe-demo", nil))
	if jrr.Code != http.StatusOK {
		t.Fatalf("public status json failed: %d %s", jrr.Code, jrr.Body.String())
	}
	jText := jrr.Body.String()
	for _, leaked := range []string{"203.0.113.99", "88.5", "SecretHost", "api.example.com"} {
		if strings.Contains(jText, leaked) {
			t.Fatalf("sensitive field %q leaked in public status JSON: %s", leaked, jText)
		}
	}
	var env struct {
		Data PublicStatusPayload `json:"data"`
	}
	if err := json.Unmarshal(jrr.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode public status json: %v", err)
	}
	if !env.Data.ShowNodes || len(env.Data.Nodes) != 1 || env.Data.Nodes[0].Name != "Frankfurt-DE" {
		t.Fatalf("unexpected nodes payload: %+v", env.Data.Nodes)
	}
	if len(env.Data.Monitors) != 1 || len(env.Data.Monitors[0].RecentChecks) != 2 {
		t.Fatalf("expected 2 recent checks, got %+v", env.Data.Monitors)
	}
	if env.Data.Monitors[0].RecentChecks[0].Status != "down" || env.Data.Monitors[0].RecentChecks[1].Status != "up" {
		t.Fatalf("expected chronological recent_checks order, got %+v", env.Data.Monitors[0].RecentChecks)
	}

	// Verify public HTML response.
	hrr := httptest.NewRecorder()
	h.ServeHTTP(hrr, httptest.NewRequest(http.MethodGet, "/status/probe-demo?theme=dark", nil))
	if hrr.Code != http.StatusOK {
		t.Fatalf("public status html failed: %d %s", hrr.Code, hrr.Body.String())
	}
	hText := hrr.Body.String()
	if !strings.Contains(hText, "Frankfurt-DE") || !strings.Contains(hText, "Monthly Traffic") || !strings.Contains(hText, "tick down") {
		t.Fatalf("public status html missing expected probe elements")
	}
	for _, leaked := range []string{"203.0.113.99", "88.5", "SecretHost", "api.example.com"} {
		if strings.Contains(hText, leaked) {
			t.Fatalf("sensitive field %q leaked in public status HTML", leaked)
		}
	}
}
