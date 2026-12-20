package deploy

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
)

// VerifyWebhook verifies GitHub (X-Hub-Signature-256), Gitea (X-Gitea-Signature),
// or GitLab (X-Gitlab-Token) webhook signatures in constant time.
func VerifyWebhook(r *http.Request, body []byte, secret string) bool {
	if secret == "" {
		return false
	}
	if sig := strings.TrimSpace(r.Header.Get("X-Hub-Signature-256")); sig != "" {
		sig = strings.TrimPrefix(sig, "sha256=")
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write(body)
		want := hex.EncodeToString(mac.Sum(nil))
		return subtle.ConstantTimeCompare([]byte(strings.ToLower(sig)), []byte(want)) == 1
	}
	if sig := strings.TrimSpace(r.Header.Get("X-Gitea-Signature")); sig != "" {
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write(body)
		want := hex.EncodeToString(mac.Sum(nil))
		return subtle.ConstantTimeCompare([]byte(strings.ToLower(sig)), []byte(want)) == 1
	}
	if tok := strings.TrimSpace(r.Header.Get("X-Gitlab-Token")); tok != "" {
		return subtle.ConstantTimeCompare([]byte(tok), []byte(secret)) == 1
	}
	return false
}

// ExtractWebhookBranch returns the branch/tag name from a Git push webhook JSON payload.
func ExtractWebhookBranch(body []byte) string {
	var p struct {
		Ref string `json:"ref"`
	}
	if err := json.Unmarshal(body, &p); err != nil {
		return ""
	}
	ref := strings.TrimSpace(p.Ref)
	ref = strings.TrimPrefix(ref, "refs/heads/")
	ref = strings.TrimPrefix(ref, "refs/tags/")
	return ref
}
