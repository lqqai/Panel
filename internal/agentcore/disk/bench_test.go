package disk

import (
	"context"
	"os"
	"testing"
)

func TestRunBenchmarkAndCleanup(t *testing.T) {
	dir := t.TempDir()
	res, err := runBenchmarkWithMin(context.Background(), BenchRequest{Path: dir, SizeMB: 8}, 8)
	if err != nil {
		t.Fatalf("runBenchmarkWithMin failed: %v", err)
	}
	if res.SeqWriteMBs <= 0 || res.SeqReadMBs <= 0 {
		t.Fatalf("expected positive sequential speeds, got write=%v read=%v", res.SeqWriteMBs, res.SeqReadMBs)
	}
	if res.Rand4kReadIOPS <= 0 || res.Rand4kWriteIOPS <= 0 {
		t.Fatalf("expected positive 4k IOPS, got r=%v w=%v", res.Rand4kReadIOPS, res.Rand4kWriteIOPS)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("readdir failed: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected benchmark temp file cleaned up, found %d entries", len(entries))
	}
}

func TestIsVirtualBenchPath(t *testing.T) {
	for _, bad := range []string{"/proc", "/proc/sys", "/sys", "/dev", "/run/lock", "/snap/core"} {
		if !isVirtualBenchPath(bad) {
			t.Fatalf("expected virtual path %q to be rejected", bad)
		}
	}
	for _, ok := range []string{"/", "/tmp", "/opt/panel/data", "/mnt/data"} {
		if isVirtualBenchPath(ok) {
			t.Fatalf("expected path %q to be allowed", ok)
		}
	}
}
