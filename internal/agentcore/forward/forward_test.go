package forward

import (
	"testing"

	"panel/internal/provider"
	"panel/internal/store"
	"panel/internal/vault"
)

func TestEngineListAndEmptyPorts(t *testing.T) {
	dir := t.TempDir()
	v, _ := vault.LoadOrInit(dir)
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	e := NewEngine(st, provider.New(dir))
	list, err := e.List()
	if err != nil {
		t.Fatalf("list forwards: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("expected 0 rules, got %d", len(list))
	}
	if ports := e.ActiveListenPorts(); len(ports) != 0 {
		t.Fatalf("expected 0 active ports, got %v", ports)
	}
	if stats := e.CollectSyncedStats(); len(stats) != 0 {
		t.Fatalf("expected 0 synced stats, got %v", stats)
	}
}
