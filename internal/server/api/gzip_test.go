package api

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGzipMiddlewareCompressesJSONAndJS(t *testing.T) {
	payload := strings.Repeat(`{"ok":true,"item":"panel-gzip-test"},`, 50)
	h := gzipMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = io.WriteString(w, payload)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)
	req.Header.Set("Accept-Encoding", "gzip, deflate")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected Content-Encoding: gzip, got %q", rec.Header().Get("Content-Encoding"))
	}
	if !strings.Contains(rec.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("expected Vary: Accept-Encoding, got %q", rec.Header().Get("Vary"))
	}

	gr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf("open gzip reader: %v", err)
	}
	defer gr.Close()
	decoded, err := io.ReadAll(gr)
	if err != nil {
		t.Fatalf("read gzip body: %v", err)
	}
	if string(decoded) != payload {
		t.Fatalf("decompressed body mismatch")
	}
}

func TestGzipMiddlewareSkipsExcludedEndpoints(t *testing.T) {
	cases := []struct {
		name        string
		path        string
		acceptEnc   string
		upgradeHdr  string
		contentType string
	}{
		{name: "no accept-encoding", path: "/api/v1/test", acceptEnc: ""},
		{name: "sse content-type", path: "/api/v1/events", acceptEnc: "gzip", contentType: "text/event-stream"},
		{name: "ai stream path", path: "/api/v1/ai/chat/stream", acceptEnc: "gzip", contentType: "application/json"},
		{name: "websocket upgrade", path: "/api/v1/test", acceptEnc: "gzip", upgradeHdr: "websocket"},
		{name: "ws path prefix", path: "/ws/v1/metrics/live", acceptEnc: "gzip"},
		{name: "download suffix", path: "/api/v1/files/download", acceptEnc: "gzip", contentType: "application/octet-stream"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := gzipMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.contentType != "" {
					w.Header().Set("Content-Type", tc.contentType)
				}
				_, _ = io.WriteString(w, "raw-body")
			}))
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if tc.acceptEnc != "" {
				req.Header.Set("Accept-Encoding", tc.acceptEnc)
			}
			if tc.upgradeHdr != "" {
				req.Header.Set("Upgrade", tc.upgradeHdr)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Header().Get("Content-Encoding") == "gzip" {
				t.Fatalf("expected response NOT to be gzip-compressed")
			}
			if rec.Body.String() != "raw-body" {
				t.Fatalf("expected raw-body, got %q", rec.Body.String())
			}
		})
	}
}
