package metrics

import (
	"testing"
	"time"

	"panel/internal/provider"
)

func TestCollectorOverviewFastAndPopulated(t *testing.T) {
	c := NewCollector(provider.New(t.TempDir()), nil)
	defer c.Stop()

	ov := c.Overview()
	if ov.CPUCores <= 0 {
		t.Fatalf("expected positive CPUCores, got %d", ov.CPUCores)
	}
	if ov.TopProcesses == nil {
		t.Fatalf("expected non-nil TopProcesses slice")
	}
	if len(ov.Series) == 0 {
		t.Fatalf("expected at least 1 initial sample in Series")
	}

	// Ensure repeated Overview() calls read from memory cache cleanly and quickly.
	start := time.Now()
	for i := 0; i < 100; i++ {
		_ = c.Overview()
	}
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("100 cached Overview() calls took too long: %v", elapsed)
	}
}
