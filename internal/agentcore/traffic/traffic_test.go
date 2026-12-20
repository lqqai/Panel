package traffic

import (
	"testing"
	"time"

	"panel/internal/store"
	"panel/internal/vault"
)

func TestCycleWindowAndCountedBytes(t *testing.T) {
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	start, end := CycleWindow(now, 15)
	if start.Format("2006-01-02") != "2026-05-15" || end.Format("2006-01-02") != "2026-06-15" {
		t.Fatalf("unexpected window: %s ~ %s", start.Format("2006-01-02"), end.Format("2006-01-02"))
	}
	if got := CountedBytes(100, 250, "both"); got != 350 {
		t.Fatalf("both=%d, want 350", got)
	}
	if got := CountedBytes(100, 250, "tx_only"); got != 250 {
		t.Fatalf("tx_only=%d, want 250", got)
	}
	if got := CountedBytes(400, 250, "max_dir"); got != 400 {
		t.Fatalf("max_dir=%d, want 400", got)
	}
}

func TestManagerDeltaFlushAndQuota(t *testing.T) {
	dir := t.TempDir()
	v, _ := vault.LoadOrInit(dir)
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	m := NewManager(st)
	_, err = m.SaveConfig(Config{Enabled: true, ResetDay: 1, LimitGB: 1, Mode: "both", Warn80: true})
	if err != nil {
		t.Fatal(err)
	}
	var fired []string
	m.OnQuotaAction = func(stage string, usedBytes, limitBytes int64, cfg Config) {
		fired = append(fired, stage)
	}
	const gib = uint64(1024 * 1024 * 1024)
	m.AddDelta(gib/2, gib*4/10) // 0.9 GiB = 90%
	m.Flush()
	sum := m.Summary()
	if sum.UsedPct < 89 || sum.UsedPct > 91 {
		t.Fatalf("expected ~90%% used, got %.2f%%", sum.UsedPct)
	}
	m.CheckQuota()
	if len(fired) == 0 || fired[0] != "warn_80" {
		t.Fatalf("expected warn_80 action, got %v", fired)
	}
	if err := m.ResetCurrentCycle(); err != nil {
		t.Fatal(err)
	}
	if m.Summary().CountedBytes != 0 {
		t.Fatal("expected 0 counted bytes after reset")
	}
}

func TestDefaultConfigIsUnlimited(t *testing.T) {
	dir := t.TempDir()
	v, _ := vault.LoadOrInit(dir)
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	m := NewManager(st)
	cfg := m.GetConfig()
	if cfg.Enabled || cfg.LimitGB != 0 {
		t.Fatalf("expected default config disabled with LimitGB=0, got %+v", cfg)
	}
	sum := m.Summary()
	if sum.LimitBytes != 0 || sum.UsedPct != 0 || sum.QuotaExceeded {
		t.Fatalf("expected unlimited summary (limit=0, pct=0), got %+v", sum)
	}

	if _, err := m.SaveConfig(Config{Enabled: false, ResetDay: 1, LimitGB: 1000, Mode: "both"}); err != nil {
		t.Fatal(err)
	}
	if sum := m.Summary(); sum.LimitBytes != 0 || sum.UsedPct != 0 {
		t.Fatalf("disabled quota should yield LimitBytes=0, got %+v", sum)
	}

	if _, err := m.SaveConfig(Config{Enabled: true, ResetDay: 1, LimitGB: 0, Mode: "both"}); err != nil {
		t.Fatal(err)
	}
	if sum := m.Summary(); sum.Config.LimitGB != 0 || sum.LimitBytes != 0 || sum.UsedPct != 0 {
		t.Fatalf("enabled quota with LimitGB=0 should remain unlimited, got %+v", sum)
	}
}
