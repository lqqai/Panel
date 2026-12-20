package appstore

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"panel/internal/store"
	"panel/internal/vault"
)

func TestRepoTemplatesValidAndMirrorMatches(t *testing.T) {
	repoRoot := filepath.Join("..", "..", "..")
	repoIndex, err := os.ReadFile(filepath.Join(repoRoot, "appstore", "index.json"))
	if err != nil {
		t.Fatalf("read appstore/index.json: %v", err)
	}
	if !bytes.Equal(bytes.TrimSpace(repoIndex), bytes.TrimSpace(builtinIndexJSON)) {
		t.Fatal("appstore/index.json and internal/server/appstore/builtin_index.json are out of sync")
	}

	items, err := ParseIndex(repoIndex)
	if err != nil {
		t.Fatalf("parse index: %v", err)
	}
	if len(items) < 20 {
		t.Fatalf("expected >= 20 app templates, got %d", len(items))
	}

	appsDir := filepath.Join(repoRoot, "appstore", "apps")
	seen := map[string]bool{}
	for _, tpl := range items {
		if seen[tpl.Slug] {
			t.Fatalf("duplicate slug %s", tpl.Slug)
		}
		seen[tpl.Slug] = true
		if err := ValidateTemplate(tpl); err != nil {
			t.Fatalf("invalid template %s: %v", tpl.Slug, err)
		}
		// Validate directory layout matches index
		dirTpl, err := ValidateAppDir(filepath.Join(appsDir, tpl.Slug))
		if err != nil {
			t.Fatalf("appstore/apps/%s invalid: %v", tpl.Slug, err)
		}
		if dirTpl.Version != tpl.Version {
			t.Fatalf("%s version mismatch: index=%s dir=%s", tpl.Slug, tpl.Version, dirTpl.Version)
		}
		// Render with empty input to ensure defaults + random secrets satisfy validation
		res, err := RenderInstall(tpl, map[string]string{})
		if err != nil {
			t.Fatalf("RenderInstall(%s) with defaults failed: %v", tpl.Slug, err)
		}
		if res.EnvText == "" {
			t.Fatalf("%s produced empty env text", tpl.Slug)
		}
	}
	for _, req := range []string{"alist", "qbittorrent", "jellyfin", "nezha", "sing-box", "xray", "gitea", "n8n", "wordpress", "vaultwarden", "uptime-kuma"} {
		if !seen[req] {
			t.Fatalf("required template %q missing from app store", req)
		}
	}
}

func TestRenderInstallValidationAndSecrets(t *testing.T) {
	tpl := Template{
		Slug:        "demo",
		Name:        "Demo",
		Category:    "Test",
		Version:     "1.0",
		ComposeYAML: "services:\n  app:\n    image: alpine\n",
		Fields: []Field{
			{Key: "PORT", LabelZH: "端口", Type: "port", Default: "8080", Required: true},
			{Key: "SECRET", LabelZH: "密钥", Type: "password", Random: true},
			{Key: "MODE", LabelZH: "模式", Type: "select", Options: []string{"a", "b"}, Default: "a"},
		},
	}
	res, err := RenderInstall(tpl, map[string]string{"PORT": "9000\ninjected"})
	if err == nil {
		t.Fatal("invalid port should be rejected")
	}
	res, err = RenderInstall(tpl, map[string]string{"PORT": "9000"})
	if err != nil {
		t.Fatalf("valid install failed: %v", err)
	}
	if len(res.GeneratedKeys) != 1 || res.GeneratedKeys[0] != "SECRET" || len(res.Values["SECRET"]) < 16 {
		t.Fatalf("expected generated secret, got %+v", res)
	}
	if !strings.Contains(res.EnvText, "PORT=9000") {
		t.Fatalf("env text missing PORT=9000: %s", res.EnvText)
	}
}

func TestServiceSeedAndRemoteSync(t *testing.T) {
	dir := t.TempDir()
	v, _ := vault.LoadOrInit(dir)
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_ = st.SetSetting("block_private_outbound", "false", false)

	svc := NewService(st)
	var cnt int
	_ = st.DB.QueryRow(`SELECT COUNT(1) FROM app_templates`).Scan(&cnt)
	if cnt < 20 {
		t.Fatalf("expected >=20 seeded templates, got %d", cnt)
	}

	feed := Index{
		SchemaVersion: 1,
		Templates: []Template{
			{Slug: "custom-remote", Name: "Remote App", Category: "Test", Version: "2.0.0", ComposeYAML: "services:\n  r:\n    image: alpine:3.20\n", Fields: []Field{{Key: "P", LabelZH: "Port", Type: "port", Default: "7777"}}},
			{Slug: "BAD SLUG!", Name: "Bad", Category: "Test", Version: "1", ComposeYAML: "invalid"},
		},
	}
	raw, _ := json.Marshal(feed)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(raw)
	}))
	defer srv.Close()

	res, err := svc.SyncURL(t.Context(), srv.URL)
	if err != nil {
		t.Fatalf("SyncURL failed: %v", err)
	}
	if res.Imported != 1 || res.Rejected != 1 {
		t.Fatalf("expected 1 imported & 1 rejected, got %+v", res)
	}
	tpl, err := svc.GetTemplate("custom-remote")
	if err != nil || tpl.Version != "2.0.0" {
		t.Fatalf("GetTemplate failed: %+v err=%v", tpl, err)
	}
}
