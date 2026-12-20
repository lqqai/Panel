package ddns

import (
	"testing"

	"panel/internal/store"
	"panel/internal/vault"
)

func TestDDNSTaskCRUD(t *testing.T) {
	dir := t.TempDir()
	v, _ := vault.LoadOrInit(dir)
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	enc, _ := v.Encrypt(`{"token":"dummy"}`)
	_, err = st.DB.Exec(`INSERT INTO dns_accounts(id, name, provider, credentials_enc, created_at, updated_at) VALUES ('dns_1', 'cf', 'cloudflare', ?, 1, 1)`, enc)
	if err != nil {
		t.Fatal(err)
	}

	svc := NewService(st)
	task, err := svc.Save(Task{
		Name:         "home-v4",
		DNSAccountID: "dns_1",
		Domain:       "example.com",
		RecordName:   "home",
		RecordType:   "A",
		IPSource:     "public_v4",
		IntervalSec:  300,
		TTL:          600,
		Enabled:      true,
	})
	if err != nil {
		t.Fatalf("save ddns task: %v", err)
	}
	got, err := svc.Get(task.ID)
	if err != nil || got.Domain != "example.com" {
		t.Fatalf("get task failed: %+v err=%v", got, err)
	}
	if _, err := svc.Toggle(task.ID); err != nil {
		t.Fatal(err)
	}
	if list, err := svc.List(); err != nil || len(list) != 1 || list[0].Enabled {
		t.Fatalf("unexpected list: %+v err=%v", list, err)
	}
	if err := svc.Delete(task.ID); err != nil {
		t.Fatal(err)
	}
}
