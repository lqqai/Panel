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

	"panel/internal/auth"
	"panel/internal/provider"
	"panel/internal/store"
	"panel/internal/vault"
)

func TestGitDeployCRUDAndWebhook(t *testing.T) {
	t.Setenv("PANEL_INIT_PASS", "AdminPass123!")
	dir := t.TempDir()
	v, _ := vault.LoadOrInit(dir)
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv := NewServer(st, provider.New(dir))
	defer srv.Close()
	h := srv.Router(true)

	lb, _ := json.Marshal(map[string]string{"username": "admin", "password": "AdminPass123!"})
	lreq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(lb))
	lreq.Header.Set("Content-Type", "application/json")
	lreq.AddCookie(&http.Cookie{Name: auth.EntranceCookieName, Value: "panel"})
	lrr := httptest.NewRecorder()
	h.ServeHTTP(lrr, lreq)
	var ck *http.Cookie
	for _, c := range lrr.Result().Cookies() {
		if c.Name == auth.SessionCookieName {
			ck = c
		}
	}

	body, _ := json.Marshal(map[string]any{
		"name":        "demo-node",
		"repo_url":    "git@github.com:org/demo.git",
		"branch":      "main",
		"auth_type":   "deploy_key",
		"runtime":     "node",
		"listen_port": 3000,
		"health_path": "/health",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/deploys/projects", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(ck)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("create project failed: %d %s", rr.Code, rr.Body.String())
	}
	var cResp struct {
		Data struct {
			ID           string `json:"id"`
			DeployPubKey string `json:"deploy_pub_key"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &cResp)
	if cResp.Data.ID == "" || !bytes.HasPrefix([]byte(cResp.Data.DeployPubKey), []byte("ssh-ed25519 ")) {
		t.Fatalf("expected deploy key generated, got %+v", cResp.Data)
	}

	// Read webhook secret
	_, secret, err := srv.loadDeployProject(cResp.Data.ID)
	if err != nil || secret == "" {
		t.Fatalf("loadDeployProject failed: %v", err)
	}

	// Reject unsigned webhook
	whPayload := []byte(`{"ref":"refs/heads/main"}`)
	badReq := httptest.NewRequest(http.MethodPost, "/api/v1/public/deploy-webhook/"+cResp.Data.ID, bytes.NewReader(whPayload))
	badRR := httptest.NewRecorder()
	h.ServeHTTP(badRR, badReq)
	if badRR.Code != http.StatusUnauthorized {
		t.Fatalf("unsigned webhook expected 401, got %d", badRR.Code)
	}

	// Branch mismatch is skipped (200)
	otherPayload := []byte(`{"ref":"refs/heads/dev"}`)
	mac2 := hmac.New(sha256.New, []byte(secret))
	_, _ = mac2.Write(otherPayload)
	skipReq := httptest.NewRequest(http.MethodPost, "/api/v1/public/deploy-webhook/"+cResp.Data.ID, bytes.NewReader(otherPayload))
	skipReq.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac2.Sum(nil)))
	skipRR := httptest.NewRecorder()
	h.ServeHTTP(skipRR, skipReq)
	if skipRR.Code != http.StatusOK || !bytes.Contains(skipRR.Body.Bytes(), []byte(`"skipped":true`)) {
		t.Fatalf("branch mismatch should skip: %d %s", skipRR.Code, skipRR.Body.String())
	}

	// Valid signature triggers deploy
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(whPayload)
	okReq := httptest.NewRequest(http.MethodPost, "/api/v1/public/deploy-webhook/"+cResp.Data.ID, bytes.NewReader(whPayload))
	okReq.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	okRR := httptest.NewRecorder()
	h.ServeHTTP(okRR, okReq)
	if okRR.Code != http.StatusOK || !bytes.Contains(okRR.Body.Bytes(), []byte(`"release_id"`)) {
		t.Fatalf("valid webhook failed: %d %s", okRR.Code, okRR.Body.String())
	}
}
