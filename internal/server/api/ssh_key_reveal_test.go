package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"panel/internal/agentcore/hostsys"
	"panel/internal/auth"
	"panel/internal/provider"
	"panel/internal/store"
	"panel/internal/vault"
)

func TestRevealSSHPrivateKeySecurityAndCopy(t *testing.T) {
	hostsys.ForceMock = true
	defer func() { hostsys.ForceMock = false }()

	t.Setenv("PANEL_INIT_PASS", "SSHPrivPass123!")
	dir := t.TempDir()
	v, err := vault.LoadOrInit(dir)
	if err != nil {
		t.Fatalf("vault init: %v", err)
	}
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatalf("store open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	srv := NewServer(st, provider.NewMock(dir))
	defer srv.Close()
	h := srv.Router(true)

	login := func(user, pass string) *http.Cookie {
		res, lerr := srv.authSvc.Login(user, pass, "127.0.0.1", "test")
		if lerr != nil {
			t.Fatalf("login %s: %v", user, lerr)
		}
		return &http.Cookie{Name: auth.SessionCookieName, Value: res.Token}
	}
	adminCk := login("admin", "SSHPrivPass123!")

	doReq := func(method, path string, ck *http.Cookie, bearer string, confirm bool, body any) *httptest.ResponseRecorder {
		var rdr *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		} else {
			rdr = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, rdr)
		req.Header.Set("Content-Type", "application/json")
		if confirm {
			req.Header.Set("X-Confirm-Action", "true")
		}
		if ck != nil {
			req.AddCookie(ck)
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	// Create an Ed25519 SSH keypair
	genRR := doReq(http.MethodPost, "/api/v1/ssh/keys", adminCk, "", true, map[string]string{
		"name":      "test-jk",
		"algorithm": "ed25519",
	})
	if genRR.Code != http.StatusOK {
		t.Fatalf("gen ssh key: %d %s", genRR.Code, genRR.Body.String())
	}
	var genEnv struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(genRR.Body.Bytes(), &genEnv); err != nil || genEnv.Data.ID == "" {
		t.Fatalf("decode gen ssh key: %v body=%s", err, genRR.Body.String())
	}
	privPath := "/api/v1/ssh/keys/" + genEnv.Data.ID + "/private"

	// 1. Missing X-Confirm-Action is rejected
	if rr := doReq(http.MethodPost, privPath, adminCk, "", false, nil); rr.Code == http.StatusOK {
		t.Fatalf("expected confirm rejection without header, got 200")
	}

	// 2. Viewer is forbidden
	if rr := doReq(http.MethodPost, "/api/v1/auth/users", adminCk, "", true, map[string]string{
		"username": "viewer_ssh",
		"password": "ViewerPass123!",
		"role":     "viewer",
	}); rr.Code != http.StatusOK {
		t.Fatalf("create viewer: %d %s", rr.Code, rr.Body.String())
	}
	viewerCk := login("viewer_ssh", "ViewerPass123!")
	if rr := doReq(http.MethodPost, privPath, viewerCk, "", true, nil); rr.Code != http.StatusForbidden {
		t.Fatalf("viewer expected 403, got %d body=%s", rr.Code, rr.Body.String())
	}

	// 3. write-scoped API token is forbidden
	tokRR := doReq(http.MethodPost, "/api/v1/auth/api-keys", adminCk, "", true, map[string]any{
		"name":   "write-only",
		"scopes": `["write"]`,
	})
	if tokRR.Code != http.StatusOK {
		t.Fatalf("create write token: %d %s", tokRR.Code, tokRR.Body.String())
	}
	var tokEnv struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(tokRR.Body.Bytes(), &tokEnv)
	if rr := doReq(http.MethodPost, privPath, nil, tokEnv.Data.Token, true, nil); rr.Code != http.StatusForbidden {
		t.Fatalf("write token expected 403, got %d body=%s", rr.Code, rr.Body.String())
	}

	// 4. Admin with confirm succeeds with no-store and valid OpenSSH private key PEM
	okRR := doReq(http.MethodPost, privPath, adminCk, "", true, nil)
	if okRR.Code != http.StatusOK {
		t.Fatalf("admin reveal private key: %d %s", okRR.Code, okRR.Body.String())
	}
	if cc := okRR.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("expected Cache-Control: no-store, got %q", cc)
	}
	var privEnv struct {
		Data struct {
			PrivateKey    string `json:"private_key"`
			HasPassphrase bool   `json:"has_passphrase"`
		} `json:"data"`
	}
	if err := json.Unmarshal(okRR.Body.Bytes(), &privEnv); err != nil {
		t.Fatalf("decode priv response: %v", err)
	}
	if !strings.HasPrefix(privEnv.Data.PrivateKey, "-----BEGIN OPENSSH PRIVATE KEY-----") {
		t.Fatalf("unexpected private key header: %q", privEnv.Data.PrivateKey[:min(40, len(privEnv.Data.PrivateKey))])
	}
}
