package website

import (
	"strings"
	"testing"
)

func TestRenderVhostUpstreamsCacheAndErrorPages(t *testing.T) {
	_, m, _ := openTestWebsiteMgr(t)
	site := Site{
		ID:          "site_lb1",
		Name:        "lb-app",
		Domains:     []string{"lb.example.com"},
		SiteType:    "proxy",
		ProxyTarget: "http://127.0.0.1:8080",
		Enabled:     true,
		Options: SiteOptions{
			ListenPort:        80,
			ClientMaxBodySize: "50m",
			ProxyTimeoutSec:   60,
			LBMethod:          "least_conn",
			Upstreams: []UpstreamNode{
				{Addr: "127.0.0.1:8081", Weight: 2, MaxFails: 3, FailTimeout: 10},
				{Addr: "127.0.0.1:8082", Backup: true},
			},
			ProxyCache: &ProxyCacheConfig{Enabled: true, TTL: "15m", BypassCookie: "session_id"},
			ErrorPages: map[string]string{"404": "/404.html", "502": "/502.html"},
		},
	}
	conf := m.renderVhostWithSecurity(site, "", "", "")
	for _, want := range []string{
		"upstream panel_up_site_lb1 {",
		"least_conn;",
		"server 127.0.0.1:8081 weight=2 max_fails=3 fail_timeout=10s;",
		"server 127.0.0.1:8082 backup;",
		"proxy_pass http://panel_up_site_lb1;",
		"proxy_cache_valid 200 302 15m;",
		"proxy_cache_bypass $cookie_session_id;",
		"error_page 404 /404.html;",
		"error_page 502 /502.html;",
	} {
		if !strings.Contains(conf, want) {
			t.Errorf("expected %q in rendered vhost:\n%s", want, conf)
		}
	}
}
