package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"panel/internal/auth"
	"panel/internal/provider"
	"panel/internal/server/mcp"
	"panel/internal/store"
	"panel/internal/vault"
)

func TestV13FeaturesEndToEnd(t *testing.T) {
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

	// Login as admin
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
		t.Fatalf("login failed: %d %s", lrr.Code, lrr.Body.String())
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
		if confirm {
			req.Header.Set("X-Confirm-Action", "true")
		}
		req.AddCookie(ck)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	// 1. DR bundle encrypt + decrypt + CLI restore
	bundle := filepath.Join(dir, "dr.pmig")
	if _, err := srv.buildEncryptedDRBundle("StrongPass123!", bundle); err != nil {
		t.Fatalf("buildEncryptedDRBundle failed: %v", err)
	}
	restoreDir := filepath.Join(dir, "restored")
	if err := CLIRestoreDR(restoreDir, bundle, "", "auto", "", "", "StrongPass123!"); err != nil {
		t.Fatalf("CLIRestoreDR failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(restoreDir, "panel.db")); err != nil {
		t.Fatal("restored panel.db missing")
	}

	// 2. Automation rules & presets
	if rr := do(http.MethodGet, "/api/v1/automation/presets", nil, false); rr.Code != 200 || !strings.Contains(rr.Body.String(), "traffic_pct") {
		t.Fatalf("automation presets failed: %d %s", rr.Code, rr.Body.String())
	}
	if rr := do(http.MethodPost, "/api/v1/automation/rules", map[string]any{
		"name":           "test-rule",
		"trigger_type":   "traffic_pct",
		"trigger_config": map[string]any{"min_pct": 95},
		"action_type":    "pause_forwards",
	}, false); rr.Code != 200 {
		t.Fatalf("create automation rule failed: %d %s", rr.Code, rr.Body.String())
	}

	// 3. IaC export & dry-run apply
	exp := do(http.MethodGet, "/api/v1/iac/export", nil, false)
	if exp.Code != 200 || !strings.Contains(exp.Body.String(), `"version":"1.1"`) {
		t.Fatalf("iac export failed: %d %s", exp.Code, exp.Body.String())
	}
	appRR := do(http.MethodPost, "/api/v1/iac/apply", map[string]any{
		"dry_run": true,
		"bundle":  map[string]any{"domain_monitors": []map[string]any{{"domain": "example.com", "warn_days": 30, "enabled": true}}},
	}, false)
	if appRR.Code != 200 || !strings.Contains(appRR.Body.String(), "create") {
		t.Fatalf("iac dry-run failed: %d %s", appRR.Code, appRR.Body.String())
	}

	// 4. AI Playbooks seeded & listed
	if rr := do(http.MethodGet, "/api/v1/ai/playbooks", nil, false); rr.Code != 200 || !strings.Contains(rr.Body.String(), "pb_fleet_daily") {
		t.Fatalf("ai playbooks failed: %d %s", rr.Code, rr.Body.String())
	}

	// 5. MCP JSON-RPC initialize & tools/list
	mcpRR := do(http.MethodPost, "/api/v1/mcp", mcp.JSONRPCRequest{JSONRPC: "2.0", ID: 1, Method: "tools/list"}, false)
	if mcpRR.Code != 200 || !strings.Contains(mcpRR.Body.String(), "panel_fleet_overview") {
		t.Fatalf("mcp tools/list failed: %d %s", mcpRR.Code, mcpRR.Body.String())
	}

	// 6. SSO public/admin, WHOIS, Stream, Mesh, Incremental, Hardware, Audit export, Mobile push
	for _, path := range []string{
		"/api/v1/auth/sso/providers",
		"/api/v1/settings/sso/providers",
		"/api/v1/monitors/domains",
		"/api/v1/streams",
		"/api/v1/network/mesh/status",
		"/api/v1/backups/incremental/repos",
		"/api/v1/backups/dr/config",
		"/api/v1/metrics/hardware",
		"/api/v1/audits/export?format=json",
		"/api/v1/mobile/push-tokens",
		"/api/v1/deploys/env-groups",
		"/api/v1/logs/saved-queries",
		"/api/v1/logs/alert-rules",
	} {
		if rr := do(http.MethodGet, path, nil, false); rr.Code != 200 {
			t.Errorf("GET %s expected 200, got %d: %s", path, rr.Code, rr.Body.String())
		}
	}
}

func TestRunFleetPingRoundNilRequestDoesNotPanic(t *testing.T) {
	dir := t.TempDir()
	v, _ := vault.LoadOrInit(dir)
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv := NewServer(st, provider.New(dir))
	defer srv.Close()

	// Previously panicked with nil pointer dereference in auth.GetPrincipal(nil)
	nodes := srv.fleetOnlineNodesFor(nil)
	if len(nodes) == 0 {
		t.Fatal("expected at least local node")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = srv.runFleetPingRound(ctx)
}
