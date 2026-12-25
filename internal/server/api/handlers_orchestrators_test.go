package api

import (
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

func newOrchTestMux(t *testing.T) (*http.ServeMux, *store.Store, []string) {
	t.Helper()
	t.Setenv("PANEL_INIT_PASS", "AdminPass123!")
	dir := t.TempDir()
	v, _ := vault.LoadOrInit(dir)
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	srv := NewServer(st, provider.New(dir))
	t.Cleanup(srv.Close)
	mux := http.NewServeMux()
	var patterns []string
	srv.registerOrchestratorRoutes(func(pattern string, h http.HandlerFunc) {
		patterns = append(patterns, pattern)
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			h(w, auth.WithPrincipal(r, &auth.Principal{UserID: "usr_test", Username: "tester", Role: "admin"}))
		})
	})
	return mux, st, patterns
}

func orchDo(mux *http.ServeMux, method, path, body string, hdr map[string]string) (int, map[string]any) {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var env map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	return rec.Code, env
}

func TestOrchestratorRoutesMapToContainersRBAC(t *testing.T) {
	_, _, patterns := newOrchTestMux(t)
	if len(patterns) < 20 {
		t.Fatalf("expected the orchestrator route set, got %d", len(patterns))
	}
	for _, pat := range patterns {
		parts := strings.SplitN(pat, " ", 2)
		module, _, mapped := auth.ResolveRoutePermission(parts[0], parts[1])
		if !mapped || module != "containers" {
			t.Errorf("%s resolved to module=%q mapped=%v, want containers", pat, module, mapped)
		}
	}
}

func TestRuntimeInfoIsStructuredNeverFails(t *testing.T) {
	mux, _, _ := newOrchTestMux(t)
	code, env := orchDo(mux, "GET", "/api/v1/runtime/info", "", nil)
	if code != 200 {
		t.Fatalf("status %d: %v", code, env)
	}
	data, _ := env["data"].(map[string]any)
	rts, _ := data["runtimes"].([]any)
	if len(rts) != 2 {
		t.Fatalf("runtimes: %v", data["runtimes"])
	}
	for _, k := range []string{"os", "supported", "preference", "active", "swarm", "k3s"} {
		if _, ok := data[k]; !ok {
			t.Errorf("missing %q in %v", k, data)
		}
	}
	if data["preference"] != "auto" {
		t.Errorf("default preference = %v", data["preference"])
	}
}

func TestRuntimePreferenceRoundTrip(t *testing.T) {
	mux, st, _ := newOrchTestMux(t)
	if code, _ := orchDo(mux, "PUT", "/api/v1/runtime/preference", `{"runtime":"lxc"}`, nil); code != 400 {
		t.Fatalf("invalid runtime must be 400, got %d", code)
	}
	code, env := orchDo(mux, "PUT", "/api/v1/runtime/preference", `{"runtime":"podman"}`, nil)
	if code != 200 {
		t.Fatalf("put: %d %v", code, env)
	}
	if got := st.GetSetting("container_runtime"); got != "podman" {
		t.Fatalf("persisted setting = %q", got)
	}
	if data, _ := env["data"].(map[string]any); data["preference"] != "podman" {
		t.Fatalf("response preference: %v", data["preference"])
	}
	if code, _ := orchDo(mux, "PUT", "/api/v1/runtime/preference", `{"runtime":""}`, nil); code != 200 {
		t.Fatal("empty resets to auto")
	}
	if got := st.GetSetting("container_runtime"); got != "auto" {
		t.Fatalf("reset setting = %q", got)
	}
}

func TestSwarmAndK3sReadsDegradeGracefully(t *testing.T) {
	mux, _, _ := newOrchTestMux(t)
	for _, p := range []string{"/api/v1/swarm/status", "/api/v1/swarm/nodes", "/api/v1/swarm/services", "/api/v1/swarm/tasks", "/api/v1/swarm/stacks", "/api/v1/k3s/status"} {
		if code, env := orchDo(mux, "GET", p, "", nil); code != 200 {
			t.Errorf("%s → %d %v (must never be 5xx on hosts without the runtime)", p, code, env)
		}
	}
	if orchK3s.Available() {
		t.Skip("kubectl present on this host")
	}
	code, env := orchDo(mux, "GET", "/api/v1/k3s/resources?kind=pods", "", nil)
	data, _ := env["data"].(map[string]any)
	if code != 200 || data["available"] != false {
		t.Fatalf("k3s resources: %d %v", code, env)
	}
	if code, env = orchDo(mux, "GET", "/api/v1/k3s/overview", "", nil); code != 200 {
		t.Fatalf("k3s overview: %d %v", code, env)
	}
}

func TestHighRiskOperationsRequireConfirmHeader(t *testing.T) {
	mux, _, _ := newOrchTestMux(t)
	cases := []struct{ method, path, body string }{
		{"DELETE", "/api/v1/swarm/services/web", ""},
		{"POST", "/api/v1/swarm/stacks", `{"name":"web","compose_yaml":"services: {}"}`},
		{"DELETE", "/api/v1/swarm/stacks/web", ""},
		{"DELETE", "/api/v1/k3s/pods/default/web-1", ""},
		{"POST", "/api/v1/k3s/apply", `{"yaml":"kind: Pod","dry_run":false}`},
		{"POST", "/api/v1/k3s/install", `{}`},
	}
	for _, c := range cases {
		code, env := orchDo(mux, c.method, c.path, c.body, nil)
		if code != 403 {
			t.Errorf("%s %s without confirm → %d %v, want 403", c.method, c.path, code, env)
		}
	}
}

func TestInputValidationReturns400(t *testing.T) {
	mux, _, _ := newOrchTestMux(t)
	conf := map[string]string{"X-Confirm-Action": "true"}
	cases := []struct {
		method, path, body string
		hdr                map[string]string
	}{
		{"POST", "/api/v1/swarm/services/bad;name/scale", `{"replicas":1}`, nil},
		{"POST", "/api/v1/swarm/services/web/scale", `{}`, nil},
		{"POST", "/api/v1/swarm/stacks", `{"name":"bad name","compose_yaml":"x"}`, conf},
		{"POST", "/api/v1/k3s/deployments/BAD/web/scale", `{"replicas":1}`, nil},
		{"POST", "/api/v1/k3s/deployments/default/web/scale", `{"replicas":-3}`, nil},
		{"DELETE", "/api/v1/k3s/pods/default/--all", "", conf},
		{"POST", "/api/v1/k3s/apply", `{"yaml":"   ","dry_run":true}`, nil},
		{"GET", "/api/v1/k3s/pods/default/web-1/logs?container=--all-containers", "", nil},
	}
	for _, c := range cases {
		if code, env := orchDo(mux, c.method, c.path, c.body, c.hdr); code != 400 {
			t.Errorf("%s %s → %d %v, want 400", c.method, c.path, code, env)
		}
	}
}

func TestContainerScopedPrincipalsAreDenied(t *testing.T) {
	mux, _, _ := newOrchTestMux(t)
	scope := map[string]string{"X-Panel-Container-Scope": "web"}
	for _, c := range []struct{ method, path, body string }{
		{"GET", "/api/v1/swarm/status", ""},
		{"GET", "/api/v1/k3s/resources?kind=pods", ""},
		{"PUT", "/api/v1/runtime/preference", `{"runtime":"docker"}`},
		{"POST", "/api/v1/k3s/apply", `{"yaml":"a: 1","dry_run":true}`},
	} {
		if code, _ := orchDo(mux, c.method, c.path, c.body, scope); code != 403 {
			t.Errorf("%s %s with container scope → %d, want 403", c.method, c.path, code)
		}
	}
}
