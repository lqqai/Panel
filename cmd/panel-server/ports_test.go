package main

import (
	"testing"

	"panel/internal/store"
	"panel/internal/vault"
)

func TestIsValidTCPPort(t *testing.T) {
	valid := []string{"1", "80", "443", "18888", "65535", " 8080 "}
	for _, p := range valid {
		if !isValidTCPPort(p) {
			t.Errorf("isValidTCPPort(%q) = false, want true", p)
		}
	}
	invalid := []string{"", " ", "0", "00", "08080", "65536", "-1", "abc", "18888a"}
	for _, p := range invalid {
		if isValidTCPPort(p) {
			t.Errorf("isValidTCPPort(%q) = true, want false", p)
		}
	}
}

func TestResolveAndSyncServerPorts(t *testing.T) {
	dir := t.TempDir()
	v, err := vault.LoadOrInit(dir)
	if err != nil {
		t.Fatalf("vault init: %v", err)
	}
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatalf("store open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	// 1. Defaults when env vars are empty
	w, a := resolveAndSyncServerPorts(st, "", "")
	if w != "18888" || a != "19999" {
		t.Fatalf("default ports = (%q, %q), want (18888, 19999)", w, a)
	}

	// 2. Custom env vars override and persist to SQLite settings
	w, a = resolveAndSyncServerPorts(st, "28888", "29999")
	if w != "28888" || a != "29999" {
		t.Fatalf("custom ports = (%q, %q), want (28888, 29999)", w, a)
	}
	if got := st.GetSetting("web_port"); got != "28888" {
		t.Fatalf("persisted web_port = %q, want 28888", got)
	}
	if got := st.GetSetting("api_port"); got != "29999" {
		t.Fatalf("persisted api_port = %q, want 29999", got)
	}

	// 3. Subsequent call without env vars keeps persisted custom ports
	w, a = resolveAndSyncServerPorts(st, "", "")
	if w != "28888" || a != "29999" {
		t.Fatalf("reloaded ports = (%q, %q), want (28888, 29999)", w, a)
	}

	// 4. Invalid env values are ignored and do not overwrite stored settings
	w, a = resolveAndSyncServerPorts(st, "08080", "70000")
	if w != "28888" || a != "29999" {
		t.Fatalf("ports after invalid env = (%q, %q), want (28888, 29999)", w, a)
	}
	if got := st.GetSetting("web_port"); got != "28888" {
		t.Fatalf("web_port overwritten by invalid env: %q", got)
	}
	if got := st.GetSetting("api_port"); got != "29999" {
		t.Fatalf("api_port overwritten by invalid env: %q", got)
	}
}
