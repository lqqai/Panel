package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveAgentWebPortAndCopy(t *testing.T) {
	if got := resolveAgentWebPort("28888", "18888"); got != "28888" {
		t.Fatalf("flag should win, got %q", got)
	}
	if got := resolveAgentWebPort("0", "18888"); got != "" {
		t.Fatalf("explicit 0 should disable webui (return empty), got %q", got)
	}
	if got := resolveAgentWebPort("", "19000"); got != "19000" {
		t.Fatalf("stored port fallback failed, got %q", got)
	}
	if got := resolveAgentWebPort("invalid", ""); got != "18888" {
		t.Fatalf("default fallback failed, got %q", got)
	}

	dir := t.TempDir()
	src := filepath.Join(dir, "src.bin")
	dst := filepath.Join(dir, "dst.bin")
	if err := os.WriteFile(src, []byte("agent-payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := copySimpleFile(src, dst); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(dst)
	if err != nil || string(b) != "agent-payload" {
		t.Fatalf("copy mismatch: %q err=%v", string(b), err)
	}
}
