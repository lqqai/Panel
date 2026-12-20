package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseImageRef(t *testing.T) {
	cases := []struct {
		raw      string
		registry string
		match    string
		repo     string
		ref      string
		pinned   bool
		wantErr  bool
	}{
		{"nginx", "registry-1.docker.io", "docker.io", "library/nginx", "latest", false, false},
		{"nginx:1.27-alpine", "registry-1.docker.io", "docker.io", "library/nginx", "1.27-alpine", false, false},
		{"lqqai/panel:v1.0.0", "registry-1.docker.io", "docker.io", "lqqai/panel", "v1.0.0", false, false},
		{"ghcr.io/lqqai/panel:latest", "ghcr.io", "ghcr.io", "lqqai/panel", "latest", false, false},
		{"registry.example.com:5000/ns/app:2.1", "registry.example.com:5000", "registry.example.com:5000", "ns/app", "2.1", false, false},
		{"docker.io/library/redis@sha256:abcdef", "registry-1.docker.io", "docker.io", "library/redis", "sha256:abcdef", true, false},
		{"sha256:1234567890", "", "", "", "", false, true},
		{"", "", "", "", "", false, true},
	}
	for _, tc := range cases {
		got, err := ParseImageRef(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseImageRef(%q) expected error", tc.raw)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseImageRef(%q) unexpected error: %v", tc.raw, err)
			continue
		}
		if got.Registry != tc.registry || got.MatchHost != tc.match || got.Repository != tc.repo || got.Reference != tc.ref || got.IsDigestPinned != tc.pinned {
			t.Errorf("ParseImageRef(%q) = %+v", tc.raw, got)
		}
	}
}

func TestParseBearerChallenge(t *testing.T) {
	hdr := `Bearer realm="https://ghcr.io/token",service="ghcr.io",scope="repository:lqqai/panel:pull"`
	ch, ok := parseBearerChallenge(hdr)
	if !ok {
		t.Fatal("expected ok")
	}
	if ch.Realm != "https://ghcr.io/token" || ch.Service != "ghcr.io" || ch.Scope != "repository:lqqai/panel:pull" {
		t.Fatalf("unexpected challenge: %+v", ch)
	}
	if _, ok := parseBearerChallenge("Basic realm=\"x\""); ok {
		t.Fatal("expected false for Basic auth")
	}
}

func TestResolveRemoteDigestsWithBearerAndManifestList(t *testing.T) {
	const (
		indexDigest = "sha256:index1111"
		amd64Digest = "sha256:amd642222"
		arm64Digest = "sha256:arm643333"
	)

	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "tok_test_123"})
		case "/v2/lqqai/panel/manifests/latest":
			if r.Header.Get("Authorization") != "Bearer tok_test_123" {
				w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer realm="%s/token",service="test",scope="repository:lqqai/panel:pull"`, srv.URL))
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/vnd.oci.image.index.v1+json")
			w.Header().Set("Docker-Content-Digest", indexDigest)
			if r.Method == http.MethodHead {
				w.WriteHeader(http.StatusOK)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"manifests": []map[string]any{
					{"digest": amd64Digest, "platform": map[string]string{"os": "linux", "architecture": "amd64"}},
					{"digest": arm64Digest, "platform": map[string]string{"os": "linux", "architecture": "arm64"}},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	host := strings.TrimPrefix(srv.URL, "https://")
	ref, err := ParseImageRef(host + "/lqqai/panel:latest")
	if err != nil {
		t.Fatal(err)
	}
	top, plat, err := resolveRemoteDigests(context.Background(), srv.Client(), "https", ref, "amd64", "", "")
	if err != nil {
		t.Fatalf("resolveRemoteDigests failed: %v", err)
	}
	if top != indexDigest || plat != amd64Digest {
		t.Fatalf("got top=%q plat=%q, want %q / %q", top, plat, indexDigest, amd64Digest)
	}
	if !digestInSet(plat, []string{amd64Digest}) {
		t.Fatal("expected platform digest to match local RepoDigests")
	}
	if digestInSet(top, []string{"sha256:old9999"}) || digestInSet(plat, []string{"sha256:old9999"}) {
		t.Fatal("old digest should trigger update_available")
	}
}
