package cronmgr

import (
	"testing"

	"panel/internal/store"
	"panel/internal/vault"
)

func TestJobTypeValidationAndCRUD(t *testing.T) {
	for _, jt := range []string{"db_backup", "site_backup", "dir_backup", "panel_backup", "backup"} {
		if !IsBackupJobType(jt) {
			t.Fatalf("%s should be backup job type", jt)
		}
	}
	if IsBackupJobType("shell") {
		t.Fatal("shell must not be backup job type")
	}
	if _, err := normalizeAndValidateJobType("bogus_type"); err == nil {
		t.Fatal("expected error for invalid job type")
	}

	dir := t.TempDir()
	v, _ := vault.LoadOrInit(dir)
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	m := NewManager(st)
	created, err := m.Create(Job{
		Name:        "nightly-backup",
		JobType:     "panel_backup",
		CronExpr:    "0 3 * * *",
		PayloadJSON: "{}",
		Enabled:     true,
	})
	if err != nil {
		t.Fatalf("create cron: %v", err)
	}
	if !m.Exists(created.ID) {
		t.Fatal("created job should exist")
	}
	if err := m.Toggle(created.ID); err != nil {
		t.Fatalf("toggle cron: %v", err)
	}
	list, err := m.List()
	if err != nil || len(list) != 1 || list[0].Enabled {
		t.Fatalf("unexpected list: %+v err=%v", list, err)
	}
	if err := m.Delete(created.ID); err != nil {
		t.Fatalf("delete cron: %v", err)
	}
	if m.Exists(created.ID) {
		t.Fatal("deleted job should not exist")
	}
}
