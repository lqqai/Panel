package iac

import (
	"testing"

	"panel/internal/store"
	"panel/internal/vault"
)

func TestExportAndApplyDryRun(t *testing.T) {
	dir := t.TempDir()
	v, _ := vault.LoadOrInit(dir)
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	b, err := Export(st)
	if err != nil || b.Version != "1.1" {
		t.Fatalf("export failed: %v %+v", err, b)
	}

	input := Bundle{
		Domains: []DomainSpec{{Domain: "test.example.com", WarnDays: 14, Enabled: true}},
		Playbooks: []PlaybookSpec{{Name: "daily-check", Scope: "fleet", PromptTemplate: "check", Enabled: true}},
	}
	diffs, err := Apply(st, input, true)
	if err != nil || len(diffs) != 2 || diffs[0].Action != "create" {
		t.Fatalf("dry-run apply failed: %v %+v", err, diffs)
	}
	var cnt int
	_ = st.DB.QueryRow(`SELECT COUNT(1) FROM domain_monitors`).Scan(&cnt)
	if cnt != 0 {
		t.Fatal("dry-run must not write DB")
	}
	if _, err := Apply(st, input, false); err != nil {
		t.Fatal(err)
	}
	_ = st.DB.QueryRow(`SELECT COUNT(1) FROM domain_monitors`).Scan(&cnt)
	if cnt != 1 {
		t.Fatalf("expected 1 domain monitor after apply, got %d", cnt)
	}
}
