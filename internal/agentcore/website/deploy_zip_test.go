package website

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"panel/internal/store"
	"panel/internal/vault"
)

func TestDeployStaticZipAndLogStats(t *testing.T) {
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

	siteRoot := filepath.Join(dir, "site")
	_, err = st.DB.Exec(`INSERT INTO websites(id, node_id, name, domains_json, engine, site_type, root_dir, vhost_path, created_at, updated_at) VALUES ('ws_zip', 'local', 'zip.test', '["zip.test"]', 'nginx', 'static', ?, '', 1, 1)`, siteRoot)
	if err != nil {
		t.Fatal(err)
	}

	// Build a zip with single top-level dist/ directory
	zipPath := filepath.Join(dir, "dist.zip")
	zf, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	w1, _ := zw.Create("dist/index.html")
	_, _ = w1.Write([]byte("<h1>ok</h1>"))
	w2, _ := zw.Create("dist/assets/app.js")
	_, _ = w2.Write([]byte("console.log(1)"))
	_ = zw.Close()
	_ = zf.Close()

	cnt, err := mgr.DeployStaticZip("ws_zip", zipPath, true)
	if err != nil {
		t.Fatalf("DeployStaticZip failed: %v", err)
	}
	if cnt != 2 {
		t.Fatalf("expected 2 files extracted, got %d", cnt)
	}
	if _, err := os.Stat(filepath.Join(siteRoot, "index.html")); err != nil {
		t.Fatalf("expected top-level dist/ unwrapped so index.html is at root: %v", err)
	}

	// ZipSlip must be rejected
	badZip := filepath.Join(dir, "bad.zip")
	bf, _ := os.Create(badZip)
	bw := zip.NewWriter(bf)
	b1, _ := bw.Create("../evil.txt")
	_, _ = b1.Write([]byte("boom"))
	_ = bw.Close()
	_ = bf.Close()
	if _, err := mgr.DeployStaticZip("ws_zip", badZip, false); err == nil {
		t.Fatal("expected ZipSlip entry to be rejected")
	}

	// Access log analytics
	sampleLog := `1.2.3.4 - - [26/Dec/2026:10:00:00 +0800] "GET /index.html HTTP/1.1" 200 1234 "-" "curl"
1.2.3.4 - - [26/Dec/2026:10:00:01 +0800] "GET /api/data?foo=1 HTTP/1.1" 404 100 "-" "curl"
5.6.7.8 - - [26/Dec/2026:10:00:02 +0800] "POST /login HTTP/1.1" 502 50 "-" "curl"`
	stats := ParseAccessLogStats(sampleLog)
	if stats.TotalRequests != 3 || stats.Status2xx != 1 || stats.Status4xx != 1 || stats.Status5xx != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	if len(stats.TopIPs) == 0 || stats.TopIPs[0].Key != "1.2.3.4" || stats.TopIPs[0].Count != 2 {
		t.Fatalf("unexpected top IPs: %+v", stats.TopIPs)
	}
}
