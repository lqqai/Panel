package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProbeWallPublicAndEmbedCSP(t *testing.T) {
	srv := newLocalTestServer(t)
	h := srv.Router(true)

	// 1. Default JSON is login-free and never exposes IP/billing
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/v1/public/probe-wall", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 for probe-wall JSON, got %d: %s", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	for _, forbidden := range []string{"public_ip", "price", "ssh_port", "password"} {
		if strings.Contains(body, `"`+forbidden+`"`) {
			t.Fatalf("probe-wall leaked forbidden field %q in %s", forbidden, body)
		}
	}

	// 2. HTML normal mode keeps DENY frame-ancestors 'none'
	hrr := httptest.NewRecorder()
	h.ServeHTTP(hrr, httptest.NewRequest(http.MethodGet, "/probe", nil))
	if hrr.Code != http.StatusOK {
		t.Fatalf("expected 200 for /probe, got %d", hrr.Code)
	}
	if hrr.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("expected X-Frame-Options DENY on /probe, got %q", hrr.Header().Get("X-Frame-Options"))
	}
	if strings.Contains(hrr.Body.String(), "<script>") {
		t.Fatalf("/probe must not contain inline <script> (strict CSP)")
	}

	// 3. Embed mode relaxes frame-ancestors when AllowEmbed is true
	errRec := httptest.NewRecorder()
	h.ServeHTTP(errRec, httptest.NewRequest(http.MethodGet, "/probe?embed=1", nil))
	if errRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for /probe?embed=1, got %d", errRec.Code)
	}
	if errRec.Header().Get("X-Frame-Options") != "" {
		t.Fatalf("expected X-Frame-Options cleared on /probe?embed=1, got %q", errRec.Header().Get("X-Frame-Options"))
	}
	if !strings.Contains(errRec.Header().Get("Content-Security-Policy"), "frame-ancestors *") {
		t.Fatalf("expected frame-ancestors * on embed, got %q", errRec.Header().Get("Content-Security-Policy"))
	}

	// 4. Separate JS route served with application/javascript and inline SVG flag renderer
	jrr := httptest.NewRecorder()
	h.ServeHTTP(jrr, httptest.NewRequest(http.MethodGet, "/probe/app.js", nil))
	if jrr.Code != http.StatusOK || !strings.Contains(jrr.Header().Get("Content-Type"), "javascript") {
		t.Fatalf("expected /probe/app.js 200 JS, got %d %s", jrr.Code, jrr.Header().Get("Content-Type"))
	}
	if !strings.Contains(jrr.Body.String(), "flagSVG") {
		t.Fatalf("expected /probe/app.js to include flagSVG renderer")
	}

	// 5. Disable probe wall => 404
	cfg := defaultProbeWallConfig()
	cfg.Enabled = false
	b, _ := json.Marshal(cfg)
	_ = srv.st.SetSetting(probeWallSettingKey, string(b), false)
	drr := httptest.NewRecorder()
	h.ServeHTTP(drr, httptest.NewRequest(http.MethodGet, "/api/v1/public/probe-wall", nil))
	if drr.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when disabled, got %d", drr.Code)
	}
}
