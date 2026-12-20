//go:build !agent_lite

package embedfs

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// LiteBuild reports whether this binary was compiled without embedded frontend assets.
const LiteBuild = false

//go:embed all:dist
var distFS embed.FS

// setStaticHeaders applies cache policy and explicit content types for assets whose
// extension is missing from Go's builtin MIME table (served with nosniff, so a wrong
// sniffed type would make browsers ignore e.g. the PWA manifest).
func setStaticHeaders(h http.Header, p string) {
	switch {
	case p == "index.html":
		h.Set("Cache-Control", "no-cache, no-store, must-revalidate")
	case strings.HasPrefix(p, "assets/"):
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	case strings.HasSuffix(p, ".webmanifest"):
		h.Set("Content-Type", "application/manifest+json; charset=utf-8")
		h.Set("Cache-Control", "no-cache")
	case strings.HasPrefix(p, "icons/") || p == "apple-touch-icon.png" || p == "favicon.svg":
		h.Set("Cache-Control", "public, max-age=86400")
	}
}

func Handler() http.Handler {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		return http.NotFoundHandler()
	}
	fileServer := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p == "" || p == "." {
			p = "index.html"
		}
		if _, err := fs.Stat(sub, p); err == nil {
			setStaticHeaders(w.Header(), p)
			fileServer.ServeHTTP(w, r)
			return
		}
		// SPA fallback to index.html
		b, err := fs.ReadFile(sub, "index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(b)
	})
}
