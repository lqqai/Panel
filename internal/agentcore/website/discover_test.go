package website

import (
	"os"
	"path/filepath"
	"testing"

	"panel/internal/store"
	"panel/internal/vault"
)

func TestParseAndAdoptExternalNginxVhost(t *testing.T) {
	dir := t.TempDir()
	confPath := filepath.Join(dir, "api.example.com.conf")
	raw := `server {
    listen 443 ssl;
    server_name api.example.com www.example.com;
    location / {
        proxy_pass http://127.0.0.1:8088;
    }
}
`
	if err := os.WriteFile(confPath, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	// Default block must be ignored.
	_ = os.WriteFile(filepath.Join(dir, "00-panel-default-block.conf"), []byte("server { server_name _; }"), 0o644)

	v, err := vault.LoadOrInit(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(t.TempDir(), v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	mgr := NewManager(st)
	found := mgr.DiscoverExternalConfigsInDirs([]string{dir})
	if len(found) != 1 {
		t.Fatalf("expected 1 discovered site, got %d", len(found))
	}
	it := found[0]
	if it.SiteType != "reverse_proxy" || it.ProxyTarget != "http://127.0.0.1:8088" || !it.HTTPSEnabled || len(it.Domains) != 2 {
		t.Fatalf("unexpected parsed site: %+v", it)
	}
	if it.Managed {
		t.Fatalf("expected unmanaged before adopt")
	}

	// Disallowed path outside allowed dirs must fail.
	if _, err := mgr.AdoptExternalConfig(confPath); err == nil {
		t.Fatalf("expected error adopting path outside allowed nginx dirs")
	}

	// Allowed dir adopts cleanly and preserves file untouched.
	adopted, err := mgr.AdoptExternalConfig(confPath, dir)
	if err != nil {
		t.Fatalf("adopt failed: %v", err)
	}
	if adopted.ProxyTarget != "http://127.0.0.1:8088" || !adopted.HTTPSEnabled {
		t.Fatalf("unexpected adopted site: %+v", adopted)
	}
	foundAfter := mgr.DiscoverExternalConfigsInDirs([]string{dir})
	if len(foundAfter) != 1 || !foundAfter[0].Managed {
		t.Fatalf("expected site to be marked managed after adopt, got %+v", foundAfter)
	}
}
