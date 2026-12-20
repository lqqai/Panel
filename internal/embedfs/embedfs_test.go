//go:build !agent_lite

package embedfs

import (
	"net/http"
	"testing"
)

func TestSetStaticHeaders(t *testing.T) {
	cases := []struct {
		path, ct, cc string
	}{
		{"manifest.webmanifest", "application/manifest+json; charset=utf-8", "no-cache"},
		{"index.html", "", "no-cache, no-store, must-revalidate"},
		{"assets/index-abc.js", "", "public, max-age=31536000, immutable"},
		{"icons/icon-192.png", "", "public, max-age=86400"},
		{"apple-touch-icon.png", "", "public, max-age=86400"},
		{"robots.txt", "", ""},
	}
	for _, c := range cases {
		h := http.Header{}
		setStaticHeaders(h, c.path)
		if got := h.Get("Content-Type"); got != c.ct {
			t.Fatalf("%s: content-type=%q want %q", c.path, got, c.ct)
		}
		if got := h.Get("Cache-Control"); got != c.cc {
			t.Fatalf("%s: cache-control=%q want %q", c.path, got, c.cc)
		}
	}
}
