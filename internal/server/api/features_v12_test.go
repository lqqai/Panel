package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"panel/internal/agentcore/hostsys"
	"panel/internal/auth"
	"panel/internal/provider"
	"panel/internal/store"
	"panel/internal/vault"
)

func TestFeaturesV12SharesMobileTokenAndSSHRecording(t *testing.T) {
	hostsys.ForceMock = true
	t.Cleanup(func() { hostsys.ForceMock = false })
	t.Setenv("PANEL_INIT_PASS", "Feat12Pass123!")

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
	srv := NewServer(st, provider.NewMock(dir))
	defer srv.Close()
	h := srv.Router(true)

	// 1. Mobile login with X-Panel-Client: mobile-app and X-Entrance-Code returns session_token
	_ = st.SetSetting("entrance_code", "secretent", false)
	loginBody, _ := json.Marshal(map[string]string{"username": "admin", "password": "Feat12Pass123!"})
	lreq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody))
	lreq.Header.Set("Content-Type", "application/json")
	lreq.Header.Set("X-Panel-Client", "mobile-app")
	lreq.Header.Set("X-Entrance-Code", "secretent")
	lreq.Header.Set("Origin", "capacitor://localhost")
	lrr := httptest.NewRecorder()
	h.ServeHTTP(lrr, lreq)
	if lrr.Code != http.StatusOK {
		t.Fatalf("mobile login failed: %d %s", lrr.Code, lrr.Body.String())
	}
	if lrr.Header().Get("Access-Control-Allow-Origin") != "capacitor://localhost" {
		t.Fatalf("expected capacitor CORS header, got %q", lrr.Header().Get("Access-Control-Allow-Origin"))
	}
	var loginEnv struct {
		Data struct {
			SessionToken string `json:"session_token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(lrr.Body.Bytes(), &loginEnv)
	if loginEnv.Data.SessionToken == "" {
		t.Fatalf("expected session_token in mobile login response: %s", lrr.Body.String())
	}
	bearer := "Bearer " + loginEnv.Data.SessionToken

	// 2. Mobile widget summary works with Bearer token
	wreq := httptest.NewRequest(http.MethodGet, "/api/v1/mobile/widget-summary", nil)
	wreq.Header.Set("Authorization", bearer)
	wrr := httptest.NewRecorder()
	h.ServeHTTP(wrr, wreq)
	if wrr.Code != http.StatusOK || !strings.Contains(wrr.Body.String(), `"nodes_total"`) {
		t.Fatalf("widget-summary failed: %d %s", wrr.Code, wrr.Body.String())
	}

	// 3. Temporary file share with password + max_downloads=1
	sampleFile := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(sampleFile, []byte("share-payload-123"), 0o600); err != nil {
		t.Fatal(err)
	}
	shareBody, _ := json.Marshal(map[string]any{
		"node_id":       "local",
		"path":          sampleFile,
		"password":      "abc123",
		"expires_hours": 1,
		"max_downloads": 1,
	})
	sreq := httptest.NewRequest(http.MethodPost, "/api/v1/files/shares", bytes.NewReader(shareBody))
	sreq.Header.Set("Content-Type", "application/json")
	sreq.Header.Set("Authorization", bearer)
	srr := httptest.NewRecorder()
	h.ServeHTTP(srr, sreq)
	if srr.Code != http.StatusOK {
		t.Fatalf("create share failed: %d %s", srr.Code, srr.Body.String())
	}
	var shEnv struct {
		Data fileShareRow `json:"data"`
	}
	_ = json.Unmarshal(srr.Body.Bytes(), &shEnv)
	tok := shEnv.Data.Token

	// Wrong password -> 403
	dlBad := httptest.NewRequest(http.MethodPost, "/api/v1/public/share/"+tok+"/download", strings.NewReader(`{"password":"wrong"}`))
	dlBad.Header.Set("Content-Type", "application/json")
	dlBadRR := httptest.NewRecorder()
	h.ServeHTTP(dlBadRR, dlBad)
	if dlBadRR.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for wrong passcode, got %d", dlBadRR.Code)
	}

	// Correct password -> 200 with content
	dlOK := httptest.NewRequest(http.MethodPost, "/api/v1/public/share/"+tok+"/download", strings.NewReader(`{"password":"abc123"}`))
	dlOK.Header.Set("Content-Type", "application/json")
	dlOKRR := httptest.NewRecorder()
	h.ServeHTTP(dlOKRR, dlOK)
	if dlOKRR.Code != http.StatusOK || dlOKRR.Body.String() != "share-payload-123" {
		t.Fatalf("share download failed: %d %q", dlOKRR.Code, dlOKRR.Body.String())
	}

	// Second download -> 410 Gone (max_downloads=1 exhausted)
	dl2 := httptest.NewRequest(http.MethodPost, "/api/v1/public/share/"+tok+"/download", strings.NewReader(`{"password":"abc123"}`))
	dl2.Header.Set("Content-Type", "application/json")
	dl2RR := httptest.NewRecorder()
	h.ServeHTTP(dl2RR, dl2)
	if dl2RR.Code != http.StatusGone {
		t.Fatalf("expected 410 after max downloads, got %d", dl2RR.Code)
	}

	// 4. WebSSH recorder round-trip & API list/get/delete
	rec := srv.newSSHRecorder("local", "admin", "local-pty", "127.0.0.1")
	rec.RecordInput([]byte("uname -a\r"))
	rec.RecordOutput([]byte("Linux test 6.12\r\n"))
	rec.Close()

	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/security/ssh-recordings?q=uname", nil)
	listReq.Header.Set("Authorization", bearer)
	listRR := httptest.NewRecorder()
	h.ServeHTTP(listRR, listReq)
	if listRR.Code != http.StatusOK || !strings.Contains(listRR.Body.String(), "uname -a") {
		t.Fatalf("recording list missing expected command: %d %s", listRR.Code, listRR.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/security/ssh-recordings/"+rec.id, nil)
	getReq.Header.Set("Authorization", bearer)
	getRR := httptest.NewRecorder()
	h.ServeHTTP(getRR, getReq)
	if getRR.Code != http.StatusOK || !strings.Contains(getRR.Body.String(), "Linux test 6.12") {
		t.Fatalf("recording get missing output: %d %s", getRR.Code, getRR.Body.String())
	}

	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/security/ssh-recordings/"+rec.id, nil)
	delReq.Header.Set("Authorization", bearer)
	delRR := httptest.NewRecorder()
	h.ServeHTTP(delRR, delReq)
	if delRR.Code != http.StatusOK {
		t.Fatalf("recording delete failed: %d", delRR.Code)
	}
	if _, err := os.Stat(rec.filePath); !os.IsNotExist(err) {
		t.Fatalf("expected recording file removed, got err=%v", err)
	}

	// Silence unused import check for auth package constants if any
	_ = auth.SessionCookieName
}
