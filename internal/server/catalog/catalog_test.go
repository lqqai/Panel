package catalog

import (
	"testing"

	"panel/internal/store"
	"panel/internal/vault"
)

func TestFallbackCatalogAndCache(t *testing.T) {
	dir := t.TempDir()
	v, _ := vault.LoadOrInit(dir)
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	svc := NewService(st)
	for _, target := range []string{"openresty", "nginx", "postgresql", "mysql", "redis", "python"} {
		vers := svc.GetVersions(target, false)
		if len(vers) == 0 {
			t.Fatalf("expected non-empty fallback versions for %s", target)
		}
	}
	if len(svc.GetVersions("unknown-software", false)) != 0 {
		t.Fatal("expected empty slice for unknown target")
	}
}
