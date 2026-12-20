package deploy

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidateProjectAndRepoURL(t *testing.T) {
	good := Project{
		Name:       "my-api",
		RepoURL:    "https://github.com/org/repo.git",
		Branch:     "main",
		AuthType:   "none",
		Runtime:    "node",
		ListenPort: 3000,
		HealthPath: "/healthz",
	}
	if err := ValidateProject(good); err != nil {
		t.Fatalf("valid project rejected: %v", err)
	}
	goodSSH := good
	goodSSH.RepoURL = "git@github.com:org/repo.git"
	if err := ValidateProject(goodSSH); err != nil {
		t.Fatalf("ssh git@ repo rejected: %v", err)
	}
	for _, tc := range []struct {
		name string
		mod  func(*Project)
	}{
		{"bad name", func(p *Project) { p.Name = "../evil" }},
		{"shell in repo", func(p *Project) { p.RepoURL = "https://x.com/a;id" }},
		{"dash branch", func(p *Project) { p.Branch = "--upload-pack=sh" }},
		{"traversal root_dir", func(p *Project) { p.RootDir = "../etc" }},
		{"bad runtime", func(p *Project) { p.Runtime = "php" }},
		{"bad health path", func(p *Project) { p.HealthPath = "health" }},
	} {
		cp := good
		tc.mod(&cp)
		if err := ValidateProject(cp); err == nil {
			t.Fatalf("%s: expected validation error", tc.name)
		}
	}
}

func TestGenerateDeployKeyAndWebhook(t *testing.T) {
	priv, pub, err := GenerateDeployKey("panel-demo")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(priv, "OPENSSH PRIVATE KEY") || !strings.HasPrefix(pub, "ssh-ed25519 ") || !strings.Contains(pub, "panel-demo") {
		t.Fatalf("unexpected key format: pub=%q", pub)
	}

	body := []byte(`{"ref":"refs/heads/main"}`)
	if got := ExtractWebhookBranch(body); got != "main" {
		t.Fatalf("branch=%q, want main", got)
	}
	secret := "whsec_test_123"
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	sig := hex.EncodeToString(mac.Sum(nil))

	ghReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	ghReq.Header.Set("X-Hub-Signature-256", "sha256="+sig)
	if !VerifyWebhook(ghReq, body, secret) {
		t.Fatal("valid GitHub signature rejected")
	}
	gtReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	gtReq.Header.Set("X-Gitea-Signature", sig)
	if !VerifyWebhook(gtReq, body, secret) {
		t.Fatal("valid Gitea signature rejected")
	}
	glReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	glReq.Header.Set("X-Gitlab-Token", secret)
	if !VerifyWebhook(glReq, body, secret) {
		t.Fatal("valid GitLab token rejected")
	}
	badReq := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	badReq.Header.Set("X-Hub-Signature-256", "sha256=deadbeef")
	if VerifyWebhook(badReq, body, secret) {
		t.Fatal("invalid signature must be rejected")
	}
}
