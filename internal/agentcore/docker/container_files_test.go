package docker

import (
	"bytes"
	"testing"

	"panel/internal/agentcore/hostsys"
	"panel/internal/provider"
	"panel/internal/store"
	"panel/internal/vault"
)

func TestCleanContainerPathAndLsParse(t *testing.T) {
	hostsys.ForceMock = true
	t.Cleanup(func() { hostsys.ForceMock = false })
	if p, err := CleanContainerPath("etc//nginx/../nginx/nginx.conf"); err != nil || p != "/etc/nginx/nginx.conf" {
		t.Fatalf("unexpected cleaned path: %q err=%v", p, err)
	}
	if _, err := CleanContainerPath("/bad\x00path"); err == nil {
		t.Fatal("expected NUL path to fail")
	}

	sample := `total 12
drwxr-xr-x 2 root root 4096 2026-12-26 10:00:00.000000000 +0000 .
drwxr-xr-x 3 root root 4096 2026-12-26 10:00:00.000000000 +0000 ..
drwxr-xr-x 2 root root 4096 2026-12-26 10:00:00.000000000 +0000 conf.d
-rw-r--r-- 1 root root  512 2026-12-26 10:01:00.000000000 +0000 nginx.conf
lrwxrwxrwx 1 root root   11 2026-12-26 10:02:00.000000000 +0000 active.conf -> nginx.conf`
	items := ParseContainerLsOutput("/etc/nginx", sample)
	if len(items) != 3 {
		t.Fatalf("expected 3 entries, got %d (%+v)", len(items), items)
	}
	if !items[0].IsDir || items[0].Name != "conf.d" {
		t.Fatalf("expected conf.d dir sorted first, got %+v", items[0])
	}
	if items[1].Name != "active.conf" || items[2].Name != "nginx.conf" {
		t.Fatalf("unexpected files: %+v", items[1:])
	}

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
	mgr := NewManager(provider.NewMock(dir), st)
	if _, err := mgr.ListContainerFiles("demo", "/etc"); err != nil {
		t.Fatalf("mock ListContainerFiles failed: %v", err)
	}
	if txt, _, _, err := mgr.ReadContainerFile("demo", "/etc/app.conf"); err != nil || txt == "" {
		t.Fatalf("mock ReadContainerFile failed: %v %q", err, txt)
	}
	var buf bytes.Buffer
	if name, err := mgr.DownloadContainerFile("demo", "/etc/app.conf", &buf); err != nil || name != "app.conf" || buf.Len() == 0 {
		t.Fatalf("mock DownloadContainerFile failed: %v name=%s len=%d", err, name, buf.Len())
	}
	if err := mgr.WriteContainerFile("demo", "/etc/app.conf", []byte("ok")); err != nil {
		t.Fatalf("mock WriteContainerFile failed: %v", err)
	}
}
