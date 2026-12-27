package store

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"panel/internal/vault"
)

func openTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	v, err := vault.LoadOrInit(dir)
	if err != nil {
		t.Fatalf("vault init: %v", err)
	}
	st, err := Open(dir, v)
	if err != nil {
		t.Fatalf("store open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st, dir
}

func TestOpenFreshSchemaV3AndDefaults(t *testing.T) {
	st, _ := openTestStore(t)
	var ver int
	if err := st.DB.QueryRow(`PRAGMA user_version`).Scan(&ver); err != nil {
		t.Fatal(err)
	}
	if ver != CurrentSchemaVersion {
		t.Fatalf("user_version=%d, want %d", ver, CurrentSchemaVersion)
	}
	if got := st.GetSetting("monitor_retention_days"); got != "30" {
		t.Fatalf("monitor_retention_days=%q, want 30", got)
	}
	if got := st.GetSetting("alert_node_expire_days"); got != "7" {
		t.Fatalf("alert_node_expire_days=%q, want 7", got)
	}
	// Verify new v3 tables exist.
	for _, tbl := range []string{"installed_apps", "roles", "deploy_projects", "deploy_releases"} {
		var name string
		if err := st.DB.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, tbl).Scan(&name); err != nil {
			t.Fatalf("expected table %s: %v", tbl, err)
		}
	}
}

func TestMigrateFromLegacyV1CreatesBackup(t *testing.T) {
	dir := t.TempDir()
	v, err := vault.LoadOrInit(dir)
	if err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "panel.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	// Simulate an old v1 database missing roadmap columns.
	stmts := []string{
		`CREATE TABLE users (id TEXT PRIMARY KEY, username TEXT NOT NULL UNIQUE, password_hash TEXT NOT NULL, totp_secret_enc TEXT DEFAULT '', totp_enabled INTEGER NOT NULL DEFAULT 0, failed_attempts INTEGER NOT NULL DEFAULT 0, locked_until INTEGER NOT NULL DEFAULT 0, last_login_at INTEGER NOT NULL DEFAULT 0, last_login_ip TEXT DEFAULT '', created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL)`,
		`CREATE TABLE nodes (id TEXT PRIMARY KEY, name TEXT NOT NULL UNIQUE, is_local INTEGER NOT NULL DEFAULT 0, public_ip TEXT DEFAULT '', agent_port INTEGER NOT NULL DEFAULT 0, region_mode TEXT NOT NULL DEFAULT 'inherit', os TEXT DEFAULT '', arch TEXT DEFAULT '', kernel_version TEXT DEFAULT '', agent_version TEXT DEFAULT '', enroll_token_hash TEXT DEFAULT '', cert_serial TEXT DEFAULT '', cert_fingerprint TEXT DEFAULT '', status TEXT NOT NULL DEFAULT 'offline', latency_ms INTEGER NOT NULL DEFAULT 0, tags_json TEXT DEFAULT '[]', last_seen_at INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL)`,
		`CREATE TABLE alert_events (id INTEGER PRIMARY KEY AUTOINCREMENT, node_id TEXT NOT NULL DEFAULT 'local', category TEXT NOT NULL, level TEXT NOT NULL DEFAULT 'warn', title TEXT NOT NULL, message TEXT NOT NULL, created_at INTEGER NOT NULL)`,
		`CREATE TABLE app_templates (id TEXT PRIMARY KEY, slug TEXT NOT NULL UNIQUE, name TEXT NOT NULL, category TEXT NOT NULL, version TEXT NOT NULL, compose_yaml TEXT NOT NULL, env_schema_json TEXT NOT NULL DEFAULT '[]', is_builtin INTEGER NOT NULL DEFAULT 0, source_url TEXT DEFAULT '', created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL)`,
		`PRAGMA user_version = 1`,
	}
	for _, q := range stmts {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("seed v1 %s: %v", q, err)
		}
	}
	_ = db.Close()

	st, err := Open(dir, v)
	if err != nil {
		t.Fatalf("upgrade v1->v%d failed: %v", CurrentSchemaVersion, err)
	}
	defer st.Close()

	var ver int
	_ = st.DB.QueryRow(`PRAGMA user_version`).Scan(&ver)
	if ver != CurrentSchemaVersion {
		t.Fatalf("expected upgraded version %d, got %d", CurrentSchemaVersion, ver)
	}
	// Verify v2 + v3 + v6 columns exist.
	var providerCol, commitCol string
	if err := st.DB.QueryRow(`SELECT provider, agent_commit FROM nodes WHERE id='local'`).Scan(&providerCol, &commitCol); err != nil {
		t.Fatalf("expected nodes.provider/agent_commit columns: %v", err)
	}
	// Verify pre-migrate backup was created.
	entries, err := os.ReadDir(filepath.Join(dir, "backups"))
	if err != nil {
		t.Fatalf("read backups dir: %v", err)
	}
	foundBak := false
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "pre-migrate-v1-") {
			foundBak = true
			break
		}
	}
	if !foundBak {
		t.Fatalf("expected pre-migrate-v1-* backup file, got %v", entries)
	}
}

func TestMigrationRollbackOnFailure(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "rollback.db")))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, _ = db.Exec(`PRAGMA user_version = 1`)

	failing := []Migration{
		{
			Version: 2,
			Name:    "should_rollback",
			Up: func(tx *sql.Tx) error {
				if _, err := tx.Exec(`CREATE TABLE partial_table (id TEXT PRIMARY KEY)`); err != nil {
					return err
				}
				return errors.New("boom")
			},
		},
	}
	if err := runMigrations(db, 1, failing); err == nil {
		t.Fatal("expected migration error")
	}
	var ver int
	_ = db.QueryRow(`PRAGMA user_version`).Scan(&ver)
	if ver != 1 {
		t.Fatalf("user_version should remain 1 after rollback, got %d", ver)
	}
	var tbl string
	if err := db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name='partial_table'`).Scan(&tbl); err == nil {
		t.Fatal("partial_table should have been rolled back")
	}
}

func TestRejectNewerSchemaVersion(t *testing.T) {
	dir := t.TempDir()
	v, err := vault.LoadOrInit(dir)
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "panel.db")))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = db.Exec(`PRAGMA user_version = 99`)
	_ = db.Close()

	if _, err := Open(dir, v); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("expected newer schema error, got %v", err)
	}
}

func TestSchemaVersionMatchesMigrationsAndReopen(t *testing.T) {
	maxVer := 0
	for _, m := range schemaMigrations {
		if m.Version > maxVer {
			maxVer = m.Version
		}
	}
	if CurrentSchemaVersion != maxVer {
		t.Fatalf("CurrentSchemaVersion=%d does not match highest migration version=%d", CurrentSchemaVersion, maxVer)
	}
	dir := t.TempDir()
	v, err := vault.LoadOrInit(dir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := Open(dir, v)
	if err != nil {
		t.Fatalf("first Open failed: %v", err)
	}
	_ = st.Close()
	st2, err := Open(dir, v)
	if err != nil {
		t.Fatalf("reopen after migration failed: %v", err)
	}
	defer st2.Close()
	var ver int
	if err := st2.DB.QueryRow(`PRAGMA user_version`).Scan(&ver); err != nil || ver != CurrentSchemaVersion {
		t.Fatalf("reopened user_version=%d err=%v, want %d", ver, err, CurrentSchemaVersion)
	}
}

func TestPruneRetentionRespectsMonitorDays(t *testing.T) {
	st, _ := openTestStore(t)
	now := time.Now().Unix()
	_, err := st.DB.Exec(`INSERT INTO uptime_monitors(id, name, monitor_type, target, created_at, updated_at) VALUES ('m1', 'demo', 'http', 'https://example.com', ?, ?)`, now, now)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = st.DB.Exec(`INSERT INTO monitor_checks(monitor_id, status, checked_at) VALUES ('m1', 'up', ?), ('m1', 'up', ?)`,
		now-10*86400, now-2*86400)
	_ = st.SetSetting("monitor_retention_days", "5", false)
	st.PruneRetention()

	var cnt int
	_ = st.DB.QueryRow(`SELECT COUNT(1) FROM monitor_checks WHERE monitor_id='m1'`).Scan(&cnt)
	if cnt != 1 {
		t.Fatalf("expected 1 check retained after 5-day prune, got %d", cnt)
	}
}

func TestPasswordAndAlertCallback(t *testing.T) {
	st, _ := openTestStore(t)
	h := HashPassword("StrongPass123!")
	if !VerifyPassword("StrongPass123!", h) || VerifyPassword("wrong", h) {
		t.Fatal("password hash/verify mismatch")
	}
	if VerifyPassword("x", "bad-format") {
		t.Fatal("invalid hash must return false")
	}

	got := make(chan int64, 1)
	st.OnAlertRecorded = func(id int64, nodeID, category, level, title, message string) {
		got <- id
	}
	st.RecordAlertEvent("local", "cpu", "warn", "High CPU", "99%")
	select {
	case id := <-got:
		if id <= 0 {
			t.Fatalf("expected positive alert event id, got %d", id)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for OnAlertRecorded callback")
	}
}
