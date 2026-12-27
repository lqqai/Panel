package storage

import (
	"bytes"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
)

func TestS3MultipartUploadAndAbort(t *testing.T) {
	origThresh, origPart := s3MultipartThreshold, s3MultipartPartSize
	s3MultipartThreshold = 10
	s3MultipartPartSize = 40
	defer func() {
		s3MultipartThreshold = origThresh
		s3MultipartPartSize = origPart
	}()

	var (
		mu        sync.Mutex
		parts     = map[int][]byte{}
		completed bool
		aborted   bool
		failPart2 bool
	)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodPost:
			if r.URL.Query().Has("uploads") {
				w.Header().Set("Content-Type", "application/xml")
				_, _ = w.Write([]byte(`<InitiateMultipartUploadResult><UploadId>up-123</UploadId></InitiateMultipartUploadResult>`))
				return
			}
			if r.URL.Query().Get("uploadId") == "up-123" {
				b, _ := io.ReadAll(r.Body)
				var req completeMultipartReq
				if err := xml.Unmarshal(b, &req); err != nil || len(req.Parts) != 3 {
					http.Error(w, "bad complete xml", 400)
					return
				}
				completed = true
				w.WriteHeader(200)
				return
			}
		case http.MethodPut:
			pn, _ := strconv.Atoi(r.URL.Query().Get("partNumber"))
			if failPart2 && pn == 2 {
				http.Error(w, "boom", 500)
				return
			}
			b, _ := io.ReadAll(r.Body)
			parts[pn] = b
			w.Header().Set("ETag", `"etag-`+strconv.Itoa(pn)+`"`)
			w.WriteHeader(200)
			return
		case http.MethodDelete:
			if r.URL.Query().Get("uploadId") == "up-123" {
				aborted = true
				w.WriteHeader(204)
				return
			}
		}
		http.Error(w, "unexpected", 404)
	}))
	defer ts.Close()

	dir := t.TempDir()
	data := bytes.Repeat([]byte("A"), 100)
	f := filepath.Join(dir, "big.bin")
	if err := os.WriteFile(f, data, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := s3MultipartUpload(nil, ts.URL+"/bucket/big.bin", f, "auto", "ak", "sk"); err != nil {
		t.Fatalf("multipart upload failed: %v", err)
	}
	if !completed || len(parts) != 3 {
		t.Fatalf("expected completed=true with 3 parts, got completed=%v parts=%d", completed, len(parts))
	}

	// Failure path must abort multipart upload
	mu.Lock()
	failPart2 = true
	aborted = false
	mu.Unlock()
	if err := s3MultipartUpload(nil, ts.URL+"/bucket/big.bin", f, "auto", "ak", "sk"); err == nil {
		t.Fatal("expected error when part 2 fails")
	}
	if !aborted {
		t.Fatal("expected AbortMultipartUpload DELETE call on failure")
	}
}
