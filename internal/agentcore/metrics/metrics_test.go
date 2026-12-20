package metrics

import (
	"testing"

	"panel/internal/provider"
	"panel/internal/store"
	"panel/internal/vault"
)

func TestVirtualInterfaceAndOverview(t *testing.T) {
	for _, iface := range []string{"lo", "docker0", "veth1234", "br-abc", "virbr0"} {
		if !isVirtualNetIface(iface) {
			t.Fatalf("%s should be virtual interface", iface)
		}
	}
	if isVirtualNetIface("eth0") || isVirtualNetIface("ens3") {
		t.Fatal("physical interface misclassified as virtual")
	}
	dir := t.TempDir()
	v, _ := vault.LoadOrInit(dir)
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	c := NewCollector(provider.NewMock(dir), st)
	c.sampleOnce()
	ov := c.Overview()
	if ov.CPUCores <= 0 || ov.OS == "" {
		t.Fatalf("unexpected overview: %+v", ov)
	}
	hist, err := c.History("1h")
	if err != nil || len(hist) == 0 {
		t.Fatalf("expected >=1 history point, got %d err=%v", len(hist), err)
	}
}
