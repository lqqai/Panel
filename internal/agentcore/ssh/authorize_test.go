package sshmgr

import (
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func genTestPubKey(t *testing.T) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sp, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp)))
}

func TestWriteAuthorizedKeyToDir(t *testing.T) {
	home := t.TempDir()
	existingKey := genTestPubKey(t)
	newKey := genTestPubKey(t)

	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	akPath := filepath.Join(sshDir, "authorized_keys")
	// Existing file without trailing newline and with a commented-out copy of newKey
	seed := "# " + newKey + "\n" + existingKey
	if err := os.WriteFile(akPath, []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}

	gotPath, err := writeAuthorizedKeyToDir(home, newKey)
	if err != nil {
		t.Fatalf("writeAuthorizedKeyToDir: %v", err)
	}
	if gotPath != akPath {
		t.Fatalf("got path %q, want %q", gotPath, akPath)
	}
	b, err := os.ReadFile(akPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines (comment, existing, new), got %d:\n%s", len(lines), string(b))
	}
	if lines[1] != existingKey || lines[2] != newKey {
		t.Fatalf("keys corrupted or concatenated:\n%q\n%q", lines[1], lines[2])
	}

	// Second call with same key is idempotent (no duplicate line)
	if _, err := writeAuthorizedKeyToDir(home, newKey+" extra-comment"); err != nil {
		t.Fatalf("idempotent write failed: %v", err)
	}
	b2, _ := os.ReadFile(akPath)
	if strings.TrimSpace(string(b2)) != strings.TrimSpace(string(b)) {
		t.Fatalf("expected idempotent authorized_keys without duplicate:\n%s", string(b2))
	}

	// Invalid keys rejected
	if _, err := writeAuthorizedKeyToDir(home, "not-a-valid-key"); err == nil {
		t.Fatalf("expected error for invalid public key")
	}
	if _, err := writeAuthorizedKeyToDir(home, newKey+"\n"+existingKey); err == nil {
		t.Fatalf("expected error for multi-line public key")
	}
}

func TestResolveSSHHomeDirFallback(t *testing.T) {
	t.Setenv("HOME", "")
	home, err := resolveSSHHomeDir()
	if err != nil {
		t.Fatalf("resolveSSHHomeDir with empty HOME: %v", err)
	}
	if !filepath.IsAbs(home) {
		t.Fatalf("expected absolute home dir, got %q", home)
	}
}
