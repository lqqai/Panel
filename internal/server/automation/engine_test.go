package automation

import (
	"context"
	"testing"

	"panel/internal/store"
	"panel/internal/vault"
)

func TestMatchesRuleAndRun(t *testing.T) {
	r := Rule{
		ID:            "ar_1",
		Name:          "traffic breaker",
		NodeID:        "*",
		TriggerType:   "traffic_pct",
		TriggerConfig: map[string]any{"min_pct": float64(95)},
		ActionType:    "stop_containers",
		ActionConfig:  map[string]any{"containers": []any{"qbittorrent"}},
		Enabled:       true,
	}
	if MatchesRule(r, Event{Type: "traffic_pct", NodeID: "n1", Meta: map[string]any{"pct": 90.0}}) {
		t.Fatal("should not match below threshold")
	}
	if !MatchesRule(r, Event{Type: "traffic_pct", NodeID: "n1", Meta: map[string]any{"pct": 96.5}}) {
		t.Fatal("expected match at 96.5%")
	}

	dir := t.TempDir()
	v, _ := vault.LoadOrInit(dir)
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	called := false
	eng := NewEngine(st, ActionExecutor{
		StopContainers: func(_ context.Context, nodeID string, names []string) (string, error) {
			called = nodeID == "n1" && len(names) == 1 && names[0] == "qbittorrent"
			return "stopped qbittorrent", nil
		},
	})
	out, err := eng.RunRule(context.Background(), r, Event{Type: "traffic_pct", NodeID: "n1", Summary: "96.5%"})
	if err != nil || !called || out != "stopped qbittorrent" {
		t.Fatalf("unexpected run result: out=%q err=%v called=%v", out, err, called)
	}
	var cnt int
	_ = st.DB.QueryRow(`SELECT COUNT(1) FROM automation_runs`).Scan(&cnt)
	if cnt != 1 {
		t.Fatalf("expected 1 automation_run row, got %d", cnt)
	}
}
