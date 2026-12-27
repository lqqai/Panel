package storage

import (
	"context"
	"strings"
	"testing"
)

func TestIncrementalRunnerMock(t *testing.T) {
	orig := incRunner
	defer func() { incRunner = orig }()

	var seenCmd string
	var seenEnv []string
	incRunner = func(_ context.Context, env []string, name string, args ...string) ([]byte, error) {
		seenCmd = name + " " + strings.Join(args, " ")
		seenEnv = env
		if name == "restic" && len(args) >= 3 && args[2] == "snapshots" {
			return []byte(`[{"short_id":"abc123","time":"2026-12-27T00:00:00Z","hostname":"vps1","paths":["/data"]}]`), nil
		}
		return []byte("ok"), nil
	}

	if _, err := InitIncrementalRepo(context.Background(), "restic", "/tmp/repo", "secretpw", nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(seenCmd, "restic -r /tmp/repo init") {
		t.Fatalf("unexpected cmd: %s", seenCmd)
	}
	hasPw := false
	for _, e := range seenEnv {
		if e == "RESTIC_PASSWORD=secretpw" {
			hasPw = true
		}
	}
	if !hasPw {
		t.Fatal("expected password in env, not argv")
	}
	if strings.Contains(seenCmd, "secretpw") {
		t.Fatal("password must never appear in argv")
	}
	snaps, err := ListIncrementalSnapshots(context.Background(), "restic", "/tmp/repo", "secretpw", nil)
	if err != nil || len(snaps) != 1 || snaps[0].ID != "abc123" {
		t.Fatalf("unexpected snapshots: %v %+v", err, snaps)
	}
	if _, err := SnapshotIncremental(context.Background(), "restic", "/tmp/repo", "secretpw", nil, []string{"/opt/app"}, []string{"daily"}); err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreIncremental(context.Background(), "restic", "/tmp/repo", "secretpw", nil, "abc123", "/"); err == nil {
		t.Fatal("refuse restore to /")
	}
}
