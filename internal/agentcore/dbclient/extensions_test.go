package dbclient

import (
	"os"
	"path/filepath"
	"testing"

	"panel/internal/agentcore/hostsys"
	"panel/internal/store"
	"panel/internal/vault"
)

func TestDBDumpImportAndRedisKeyCRUDMock(t *testing.T) {
	hostsys.ForceMock = true
	defer func() { hostsys.ForceMock = false }()

	dir := t.TempDir()
	v, err := vault.LoadOrInit(dir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	mgr := NewManager(st)

	pg, err := mgr.Install(InstallOptions{Engine: "postgresql", Version: "17", DeployMode: "container", Port: 5432}, nil)
	if err != nil {
		t.Fatal(err)
	}
	rd, err := mgr.Install(InstallOptions{Engine: "redis", Version: "7", DeployMode: "container", Port: 6379}, nil)
	if err != nil {
		t.Fatal(err)
	}

	if err := ValidateDBName("app;drop"); err == nil {
		t.Fatal("expected unsafe db name to fail")
	}
	out := filepath.Join(dir, "app.sql.gz")
	if err := mgr.DumpDatabase(pg.ID, "app_db", out); err != nil {
		t.Fatalf("DumpDatabase failed: %v", err)
	}
	fi, err := os.Stat(out)
	if err != nil || fi.Size() == 0 {
		t.Fatalf("expected non-empty gzipped dump: %v", err)
	}
	if err := mgr.ImportDatabase(pg.ID, "app_db", out, true); err != nil {
		t.Fatalf("ImportDatabase failed: %v", err)
	}

	res, err := mgr.RedisGetKey(rd.ID, "session:1")
	if err != nil || res["type"] != "string" {
		t.Fatalf("RedisGetKey failed: %v %+v", err, res)
	}
	if err := mgr.RedisSetKey(rd.ID, "session:1", "val", 60); err != nil {
		t.Fatalf("RedisSetKey failed: %v", err)
	}
	if err := mgr.RedisDeleteKey(rd.ID, "session:1"); err != nil {
		t.Fatalf("RedisDeleteKey failed: %v", err)
	}
}
