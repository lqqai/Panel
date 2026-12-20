package api

import "testing"

func TestIsPWAStaticAsset(t *testing.T) {
	allowed := []string{"manifest.webmanifest", "favicon.svg", "icons/icon-192.png", "icons/icon-maskable-512.png"}
	for _, p := range allowed {
		if !isPWAStaticAsset(p) {
			t.Fatalf("expected %q to be a PWA asset", p)
		}
	}
	denied := []string{"", "panel", "index.html", "icons/../index.html", "icons/x.js", "assets/index.js", "api/v1/auth/me"}
	for _, p := range denied {
		if isPWAStaticAsset(p) {
			t.Fatalf("expected %q NOT to be a PWA asset", p)
		}
	}
}
