package docker

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseDiscoveredStacks(t *testing.T) {
	raw := "" +
		"media\t/opt/media\t/opt/media/docker-compose.yml\temby\trunning\n" +
		"media\t/opt/media\t/opt/media/docker-compose.yml\tqbit\texited\n" +
		"blog\t/srv/blog\t/srv/blog/compose.yaml,/srv/blog/override.yml\tweb\trunning\n" +
		"old\t/srv/old\t/srv/old/docker-compose.yml\tworker\texited\n"

	got := parseDiscoveredStacks(raw, map[string]bool{"blog": true})
	if len(got) != 3 {
		t.Fatalf("expected 3 stacks, got %d: %+v", len(got), got)
	}
	// Unmanaged sorted before managed.
	if got[0].Name != "media" || got[0].Status != "partial" || got[0].Running != 1 || got[0].Total != 2 || got[0].Managed {
		t.Fatalf("unexpected first stack: %+v", got[0])
	}
	if got[1].Name != "old" || got[1].Status != "stopped" || got[1].Running != 0 || got[1].Total != 1 {
		t.Fatalf("unexpected second stack: %+v", got[1])
	}
	if got[2].Name != "blog" || got[2].Status != "running" || !got[2].Managed || len(got[2].ConfigFiles) != 2 {
		t.Fatalf("unexpected third stack: %+v", got[2])
	}
}

func TestReadVerifiedComposeAndEnvSecurity(t *testing.T) {
	dir := t.TempDir()
	composePath := filepath.Join(dir, "docker-compose.yml")
	envPath := filepath.Join(dir, ".env")
	if err := os.WriteFile(composePath, []byte("services:\n  app:\n    image: alpine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(envPath, []byte("FOO=bar\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	discovered := []DiscoveredStack{
		{Name: "my-app", WorkDir: dir, ConfigFiles: []string{composePath}},
	}

	// Reject arbitrary file not belonging to discovered project.
	otherFile := filepath.Join(dir, "secret.yml")
	_ = os.WriteFile(otherFile, []byte("secret"), 0o644)
	if _, _, _, err := readVerifiedComposeAndEnv("my-app", otherFile, discovered); err == nil {
		t.Fatal("expected error when attempting to read non-discovered config file")
	}

	// Reject wrong project name.
	if _, _, _, err := readVerifiedComposeAndEnv("other-app", composePath, discovered); err == nil {
		t.Fatal("expected error when project name does not match")
	}

	// Accept valid discovered compose file + sibling .env.
	cleanName, yml, env, err := readVerifiedComposeAndEnv("my-app", composePath, discovered)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cleanName != "my-app" || yml == "" || env != "FOO=bar\n" {
		t.Fatalf("unexpected read result: name=%q yml=%q env=%q", cleanName, yml, env)
	}
}
