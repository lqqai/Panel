package api

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExtractRegistryImageAndHMAC(t *testing.T) {
	dh := []byte(`{"repository":{"repo_name":"nginx"},"push_data":{"tag":"alpine"}}`)
	if got := extractRegistryImageFromPayload(dh); got != "nginx:alpine" {
		t.Fatalf("dockerhub parse got %q", got)
	}
	ghcr := []byte(`{"package":{"namespace":"lqqai","name":"panel","package_version":{"container_metadata":{"tag":{"name":"v1.0.14"}}}}}`)
	if got := extractRegistryImageFromPayload(ghcr); got != "ghcr.io/lqqai/panel:v1.0.14" {
		t.Fatalf("ghcr parse got %q", got)
	}
	mac := hmac.New(sha256.New, []byte("topsecret"))
	mac.Write(dh)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if !verifyWebhookHMAC("topsecret", sig, dh) {
		t.Fatalf("expected valid HMAC")
	}
	if verifyWebhookHMAC("wrong", sig, dh) {
		t.Fatalf("expected invalid HMAC rejected")
	}
}

func TestRegistryWebhookSignatureAndMatch(t *testing.T) {
	srv := newLocalTestServer(t)
	h := srv.Router(false)

	secEnc, _ := srv.st.Vault.Encrypt("whsec-123")
	_, err := srv.st.DB.Exec(`INSERT INTO container_webhooks(id, node_id, name, container_name, image_match, token, secret_enc, strategy, health_timeout, auto_rollback, enabled, created_at, updated_at)
		VALUES ('cwh_1', 'local', 'web', 'myweb', 'nginx', 'tok_abc', ?, 'blue_green', 15, 1, 1, 1, 1)`, secEnc)
	if err != nil {
		t.Fatalf("insert webhook: %v", err)
	}

	// Bad signature => 401
	payload, _ := json.Marshal(map[string]any{"image": "nginx:1.27"})
	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/public/registry-webhook/tok_abc", bytes.NewReader(payload))
	reqBad.Header.Set("X-Hub-Signature-256", "sha256=deadbeef")
	rrBad := httptest.NewRecorder()
	h.ServeHTTP(rrBad, reqBad)
	if rrBad.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for bad sig, got %d", rrBad.Code)
	}

	// Valid signature, mismatched image => 200 skipped
	mismatch, _ := json.Marshal(map[string]any{"image": "redis:7"})
	mac := hmac.New(sha256.New, []byte("whsec-123"))
	mac.Write(mismatch)
	reqSkip := httptest.NewRequest(http.MethodPost, "/api/v1/public/registry-webhook/tok_abc", bytes.NewReader(mismatch))
	reqSkip.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	rrSkip := httptest.NewRecorder()
	h.ServeHTTP(rrSkip, reqSkip)
	if rrSkip.Code != http.StatusOK || !bytes.Contains(rrSkip.Body.Bytes(), []byte("skipped")) {
		t.Fatalf("expected skipped, got %d %s", rrSkip.Code, rrSkip.Body.String())
	}
}
