package website

import (
	"strings"
	"testing"
)

func TestRenderCaddyfile(t *testing.T) {
	s := Site{
		Name:     "app",
		Domains:  []string{"app.example.com"},
		SiteType: "proxy",
		Options: SiteOptions{
			LBMethod:  "least_conn",
			Upstreams: []UpstreamNode{{Addr: "127.0.0.1:8081"}, {Addr: "127.0.0.1:8082"}},
		},
	}
	got := RenderCaddyfile(s)
	for _, want := range []string{"app.example.com {", "encode zstd gzip", "reverse_proxy 127.0.0.1:8081 127.0.0.1:8082", "lb_policy least_conn"} {
		if !strings.Contains(got, want) {
			t.Errorf("Caddyfile missing %q:\n%s", want, got)
		}
	}
}
