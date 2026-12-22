package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestToolsQRCode(t *testing.T) {
	s := newLocalTestServer(t)

	// Valid URI returns a non-empty boolean matrix
	body, _ := json.Marshal(map[string]string{"text": "hysteria2://secret@1.2.3.4:8443/?sni=bing.com&insecure=1#Hy2"})
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tools/qrcode", bytes.NewReader(body))
	s.handleToolsQRCode(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var env struct {
		Code int `json:"code"`
		Data struct {
			Matrix [][]bool `json:"matrix"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Code != 0 || len(env.Data.Matrix) < 20 {
		t.Fatalf("unexpected QR matrix size: %d", len(env.Data.Matrix))
	}

	// Empty text rejected
	rrEmpty := httptest.NewRecorder()
	s.handleToolsQRCode(rrEmpty, httptest.NewRequest(http.MethodPost, "/api/v1/tools/qrcode", strings.NewReader(`{"text":"   "}`)))
	if rrEmpty.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty text, got %d", rrEmpty.Code)
	}

	// Oversized text rejected
	bigBody, _ := json.Marshal(map[string]string{"text": strings.Repeat("a", 2050)})
	rrBig := httptest.NewRecorder()
	s.handleToolsQRCode(rrBig, httptest.NewRequest(http.MethodPost, "/api/v1/tools/qrcode", bytes.NewReader(bigBody)))
	if rrBig.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for oversized text, got %d", rrBig.Code)
	}
}
