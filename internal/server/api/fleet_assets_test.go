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

func TestNodeAssetsAndFleetEndpoints(t *testing.T) {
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

	srv := NewServer(st, provider.New(dir))
	defer srv.Close()
	h := srv.Router(true)

	// Login as admin
	loginBody, _ := json.Marshal(map[string]string{"username": "admin", "password": "AdminPass123!"})
	lreq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody))
	lreq.Header.Set("Content-Type", "application/json")
	lreq.AddCookie(&http.Cookie{Name: auth.EntranceCookieName, Value: "panel"})
	lrr := httptest.NewRecorder()
	h.ServeHTTP(lrr, lreq)
	var adminCookie *http.Cookie
	for _, c := range lrr.Result().Cookies() {
		if c.Name == auth.SessionCookieName {
			adminCookie = c
		}
	}
	if adminCookie == nil {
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
		req.AddCookie(adminCookie)
		if confirm {
			req.Header.Set("X-Confirm-Action", "true")
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	expireAt := time.Now().Add(5 * 24 * time.Hour).Unix()
	rr := do(http.MethodPut, "/api/v1/nodes/local", map[string]any{
		"provider":          "Hetzner",
		"node_group":        "prod-eu",
		"expire_at":         expireAt,
		"billing_cycle":     "annual",
		"renew_price":       120.0,
		"currency":          "CNY",
		"traffic_limit_gb":  1000,
		"traffic_reset_day": 15,
		"traffic_mode":      "tx_only",
		"asset_notes":       "main box",
	}, false)
	if rr.Code != http.StatusOK {
		t.Fatalf("update node assets failed: %d %s", rr.Code, rr.Body.String())
	}

	// Reject invalid billing cycle
	if rr := do(http.MethodPut, "/api/v1/nodes/local", map[string]any{"billing_cycle": "weekly"}, false); rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid billing cycle, got %d", rr.Code)
	}

	// Asset summary should reflect the annual 120 CNY => 10 CNY/mo node expiring in 5 days
	rr = do(http.MethodGet, "/api/v1/nodes/assets/summary", nil, false)
	if rr.Code != http.StatusOK {
		t.Fatalf("assets summary failed: %d %s", rr.Code, rr.Body.String())
	}
	var sumEnv struct {
		Data struct {
			TotalMonthlyCNY float64 `json:"total_monthly_cny"`
			ExpiringCount   int     `json:"expiring_count"`
			ByGroup         map[string]int `json:"by_group"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &sumEnv)
	if sumEnv.Data.TotalMonthlyCNY != 10 {
		t.Fatalf("expected monthly cost 10, got %.2f", sumEnv.Data.TotalMonthlyCNY)
	}
	if sumEnv.Data.ExpiringCount != 1 || sumEnv.Data.ByGroup["prod-eu"] != 1 {
		t.Fatalf("unexpected assets summary: %+v", sumEnv.Data)
	}

	// Group resolution works
	if ids := srv.resolveTargetNodeIDs(nil, "prod-eu", ""); len(ids) != 1 || ids[0] != "local" {
		t.Fatalf("resolveTargetNodeIDs by group failed: %v", ids)
	}

	// Fleet overview endpoints return 200
	for _, ep := range []string{"/api/v1/fleet/containers", "/api/v1/fleet/websites", "/api/v1/fleet/certs", "/api/v1/fleet/alerts"} {
		if rr := do(http.MethodGet, ep, nil, false); rr.Code != http.StatusOK {
			t.Fatalf("GET %s failed: %d %s", ep, rr.Code, rr.Body.String())
		}
	}

	// Fleet compose deploy requires X-Confirm-Action
	if rr := do(http.MethodPost, "/api/v1/fleet/compose-deploy", map[string]any{
		"group":        "prod-eu",
		"name":         "demo",
		"compose_yaml": "services:\n  a:\n    image: alpine\n",
	}, false); rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without confirm header, got %d", rr.Code)
	}
}
