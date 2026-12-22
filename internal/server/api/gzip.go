package api

import (
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"sync"
)

var gzipWriterPool = sync.Pool{
	New: func() any {
		gw, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
		return gw
	},
}

func shouldSkipGzipPath(path string) bool {
	if strings.HasPrefix(path, "/ws/") {
		return true
	}
	switch path {
	case "/api/v1/ai/chat/stream",
		"/api/v1/files/download",
		"/api/v1/docker/images/export",
		"/api/v1/agent/binary",
		"/api/v1/settings/migration/export":
		return true
	}
	if strings.HasSuffix(path, "/download") || strings.HasSuffix(path, "/export") {
		return true
	}
	return false
}

func shouldSkipGzipContentType(ct string) bool {
	lct := strings.ToLower(strings.TrimSpace(ct))
	for _, pre := range []string{
		"text/event-stream",
		"image/png",
		"image/jpeg",
		"image/webp",
		"application/gzip",
		"application/zip",
		"application/octet-stream",
	} {
		if strings.HasPrefix(lct, pre) {
			return true
		}
	}
	return false
}

type gzipResponseWriter struct {
	http.ResponseWriter
	gw          *gzip.Writer
	decided     bool
	compress    bool
	wroteHeader bool
}

func (g *gzipResponseWriter) decide(status int) {
	if g.decided {
		return
	}
	g.decided = true
	if status == http.StatusNoContent || status == http.StatusNotModified || status < 200 {
		return
	}
	h := g.Header()
	if h.Get("Content-Encoding") != "" {
		return
	}
	if shouldSkipGzipContentType(h.Get("Content-Type")) {
		return
	}
	g.compress = true
	h.Del("Content-Length")
	h.Set("Content-Encoding", "gzip")
	h.Add("Vary", "Accept-Encoding")
	gw := gzipWriterPool.Get().(*gzip.Writer)
	gw.Reset(g.ResponseWriter)
	g.gw = gw
}

func (g *gzipResponseWriter) WriteHeader(status int) {
	if g.wroteHeader {
		return
	}
	g.wroteHeader = true
	g.decide(status)
	g.ResponseWriter.WriteHeader(status)
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) {
	if !g.wroteHeader {
		g.WriteHeader(http.StatusOK)
	}
	if g.compress && g.gw != nil {
		return g.gw.Write(b)
	}
	return g.ResponseWriter.Write(b)
}

func (g *gzipResponseWriter) Flush() {
	if g.compress && g.gw != nil {
		_ = g.gw.Flush()
	}
	if fl, ok := g.ResponseWriter.(http.Flusher); ok {
		fl.Flush()
	}
}

func (g *gzipResponseWriter) Unwrap() http.ResponseWriter {
	return g.ResponseWriter
}

func (g *gzipResponseWriter) close() {
	if g.compress && g.gw != nil {
		_ = g.gw.Close()
		gzipWriterPool.Put(g.gw)
		g.gw = nil
	}
}

func gzipMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead ||
			r.Header.Get("Upgrade") != "" ||
			!strings.Contains(strings.ToLower(r.Header.Get("Accept-Encoding")), "gzip") ||
			shouldSkipGzipPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		grw := &gzipResponseWriter{ResponseWriter: w}
		defer grw.close()
		next.ServeHTTP(grw, r)
	})
}
