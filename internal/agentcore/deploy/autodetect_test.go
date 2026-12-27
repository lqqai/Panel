package deploy

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectProject(t *testing.T) {
	d1 := t.TempDir()
	_ = os.WriteFile(filepath.Join(d1, "package.json"), []byte(`{"dependencies":{"next":"15.0.0"}}`), 0o600)
	if got := DetectProject(d1); got.Runtime != "node" || got.Framework != "Next.js" || got.PortHint != 3000 {
		t.Fatalf("unexpected Next.js detection: %+v", got)
	}
	d2 := t.TempDir()
	_ = os.WriteFile(filepath.Join(d2, "go.mod"), []byte("module demo\n"), 0o600)
	if got := DetectProject(d2); got.Runtime != "go" {
		t.Fatalf("unexpected Go detection: %+v", got)
	}
	d3 := t.TempDir()
	_ = os.WriteFile(filepath.Join(d3, "Dockerfile"), []byte("FROM alpine\n"), 0o600)
	if got := DetectProject(d3); got.Runtime != "dockerfile" {
		t.Fatalf("unexpected Dockerfile detection: %+v", got)
	}
	d4 := t.TempDir()
	_ = os.WriteFile(filepath.Join(d4, "docker-compose.yml"), []byte("services:{}\n"), 0o600)
	if got := DetectProject(d4); got.Runtime != "compose" {
		t.Fatalf("unexpected Compose detection: %+v", got)
	}
}
