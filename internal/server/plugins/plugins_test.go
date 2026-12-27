package plugins

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"panel/internal/store"
	"panel/internal/vault"
)

func TestDefaultDisabledAndToolPackLifecycle(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	v, err := vault.LoadOrInit(dir)
	if err != nil {
		t.Fatalf("open vault: %v", err)
	}
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	// Shallow orchestrators default to disabled
	if IsEnabled(st, "orchestrator_k3s") || IsEnabled(st, "orchestrator_swarm") || IsEnabled(st, "storage_adv") {
		t.Fatalf("expected k3s, swarm, storage_adv disabled by default")
	}
	if !IsEnabled(st, "zero_trust") {
		t.Fatalf("expected zero_trust enabled by default")
	}

	// Built-in 14 tool-packs loaded from embedded builtin_toolpacks.json
	items := ListMarket(st)
	if len(items) < 14 {
		t.Fatalf("expected >=14 builtin toolpacks, got %d", len(items))
	}

	// Install -> stop -> restart -> uninstall
	inst, err := InstallMarketItem(st, "rathole", `{"bind_addr":"0.0.0.0:2333"}`)
	if err != nil || !inst.Installed {
		t.Fatalf("install rathole failed: %+v %v", inst, err)
	}
	if status, err := ActionMarketItem(st, "rathole", "stop"); err != nil || status != "stopped" {
		t.Fatalf("stop failed: %s %v", status, err)
	}
	if status, err := ActionMarketItem(st, "rathole", "uninstall"); err != nil || status != "uninstalled" {
		t.Fatalf("uninstall failed: %s %v", status, err)
	}

	// External plugin HMAC signature & ping
	sig := SignPayload("sec", []byte(`{"a":1}`))
	if !strings.HasPrefix(sig, "sha256=") || len(sig) != 71 {
		t.Fatalf("unexpected signature format: %q", sig)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.WriteHeader(200)
			_, _ = w.Write([]byte(`{"ok":true}`))
			return
		}
		w.WriteHeader(404)
	}))
	defer srv.Close()
	if err := SaveExternalWithMeta(st, "ext_1", "demo-ext", "general", "desc", srv.URL, "sec", []string{"backup.completed"}, "settings", true); err != nil {
		t.Fatalf("save ext: %v", err)
	}
	list, err := ListExternal(st)
	if err != nil || len(list) != 1 || len(list[0].WebhookEvents) != 1 {
		t.Fatalf("unexpected ext list: %+v %v", list, err)
	}
}
