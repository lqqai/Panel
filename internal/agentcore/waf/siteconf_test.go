package waf

import (
	"strings"
	"testing"
)

func TestSiteConfigValidate(t *testing.T) {
	c := SiteConfig{}
	if err := c.Validate(); err != nil {
		t.Fatalf("zero config should normalize: %v", err)
	}
	if c.DenyStatus != 403 || c.RateLimit.Status != 429 || c.RateLimit.Unit != "s" || c.Geo.Mode != "off" || c.RateLimit.Rate != 10 {
		t.Fatalf("defaults not applied: %+v", c)
	}
	bad := []SiteConfig{
		{DenyStatus: 500},
		{RateLimit: RateLimit{Unit: "h"}},
		{RateLimit: RateLimit{Rate: -1}},
		{RateLimit: RateLimit{Rate: 1000001}},
		{RateLimit: RateLimit{Burst: -2}},
		{RateLimit: RateLimit{ConnLimit: -1}},
		{RateLimit: RateLimit{Status: 418}},
		{Geo: GeoRule{Mode: "weird"}},
		{Geo: GeoRule{Mode: "block"}},
		{Geo: GeoRule{Mode: "allow", Countries: []string{"CHN"}}},
	}
	for i, b := range bad {
		if err := b.Validate(); err == nil {
			t.Errorf("case %d should fail: %+v", i, b)
		}
	}
	g := SiteConfig{Geo: GeoRule{Mode: "block", Countries: []string{"ru", "cn", "RU"}}}
	if err := g.Validate(); err != nil || strings.Join(g.Geo.Countries, ",") != "CN,RU" {
		t.Fatalf("geo normalize failed: %v %+v", err, g.Geo)
	}
}

func TestRenderServer(t *testing.T) {
	if got := RenderServer("site_ab12", DefaultSiteConfig(), false); got != "" {
		t.Fatalf("inactive config must render nothing, got %q", got)
	}
	cfg := SiteConfig{
		RateLimit:  RateLimit{Enabled: true, Rate: 5, Unit: "s", Burst: 10, NoDelay: true, ConnLimit: 20, Status: 429},
		Geo:        GeoRule{Mode: "block", Countries: []string{"CN"}},
		DenyStatus: 444,
	}
	want := `    # Panel WAF (managed)
    if ($panel_waf_global_block) { return 444; }
    if ($panel_waf_geo_site_ab12) { return 444; }
    limit_req_status 429;
    limit_req zone=panel_rl_site_ab12 burst=10 nodelay;
    limit_conn_status 429;
    limit_conn panel_lc_site_ab12 20;
`
	if got := RenderServer("site_ab12", cfg, true); got != want {
		t.Fatalf("server render mismatch:\n%s\nwant:\n%s", got, want)
	}
	cfg.SkipGlobal = true
	if got := RenderServer("site_ab12", cfg, true); strings.Contains(got, "panel_waf_global_block") {
		t.Fatalf("skip_global must drop the global line:\n%s", got)
	}
	only := SiteConfig{DenyStatus: 403}
	if got := RenderServer("s1", only, true); got != "    # Panel WAF (managed)\n    if ($panel_waf_global_block) { return 403; }\n" {
		t.Fatalf("global-only render wrong: %q", got)
	}
	// Rate without nodelay, 503 status
	r := SiteConfig{RateLimit: RateLimit{Enabled: true, Rate: 1, Unit: "m", Burst: 0, Status: 503}}
	if got := RenderServer("s1", r, false); !strings.Contains(got, "limit_req_status 503;") || !strings.Contains(got, "limit_req zone=panel_rl_s1 burst=0;") || strings.Contains(got, "nodelay") {
		t.Fatalf("unexpected render: %s", got)
	}
}

func TestSafeID(t *testing.T) {
	if SafeID("site_AB12;rm -rf") != "site_ab12_rm__rf" {
		t.Fatalf("got %q", SafeID("site_AB12;rm -rf"))
	}
	if SafeID("") != "site" {
		t.Fatal("empty id fallback")
	}
}

const goldenSnippet = `# Managed by Panel WAF. DO NOT EDIT: regenerated whenever protection settings change.
# http-level context (limit_req_zone / geo / map are only valid here).

map $request_uri $panel_waf_exempt {
    default 0;
    ~^/\.well-known/acme-challenge/ 1;
}

geo $remote_addr $panel_waf_allow {
    default 0;
    198.51.100.10 1;
}

geo $remote_addr $panel_waf_deny {
    default 0;
    198.51.100.0/24 1;
    2001:db8::/32 1;
}

map "$panel_waf_deny:$panel_waf_allow" $panel_waf_global_block {
    default 0;
    "1:0" 1;
}

geo $remote_addr $panel_waf_cc {
    default ZZ;
    127.0.0.0/8 LO;
    10.0.0.0/8 LO;
    172.16.0.0/12 LO;
    192.168.0.0/16 LO;
    169.254.0.0/16 LO;
    100.64.0.0/10 LO;
    ::1/128 LO;
    fc00::/7 LO;
    fe80::/10 LO;
    1.0.0.0/24 CN;
    2400:3200::/32 CN;
    5.8.0.0/16 RU;
}

limit_req_zone $binary_remote_addr zone=panel_rl_site_aaaa:10m rate=10r/s;
limit_conn_zone $binary_remote_addr zone=panel_lc_site_aaaa:10m;
map $panel_waf_cc $panel_waf_gh_site_aaaa {
    default 0;
    LO 0;
    CN 1;
    RU 1;
}
map "$panel_waf_gh_site_aaaa:$panel_waf_allow:$panel_waf_exempt" $panel_waf_geo_site_aaaa {
    default 0;
    "1:0:0" 1;
}
limit_req_zone $binary_remote_addr zone=panel_rl_site_bbbb:10m rate=30r/m;
map $panel_waf_cc $panel_waf_gh_site_bbbb {
    default 1;
    LO 0;
    CN 0;
}
map "$panel_waf_gh_site_bbbb:$panel_waf_allow:$panel_waf_exempt" $panel_waf_geo_site_bbbb {
    default 0;
    "1:0:0" 1;
}
`

func TestRenderSnippetGolden(t *testing.T) {
	in := SnippetInput{
		Allow: []string{"198.51.100.10"},
		Deny:  []string{"2001:db8::/32", "198.51.100.0/24"},
		Sites: []SiteRef{
			{ID: "site_bbbb", Config: SiteConfig{RateLimit: RateLimit{Enabled: true, Rate: 30, Unit: "m", Burst: 5, Status: 429}, Geo: GeoRule{Mode: "allow", Countries: []string{"CN"}}}},
			{ID: "site_aaaa", Config: SiteConfig{RateLimit: RateLimit{Enabled: true, Rate: 10, Unit: "s", ConnLimit: 5, Status: 429}, Geo: GeoRule{Mode: "block", Countries: []string{"CN", "RU"}}}},
			{ID: "site_cccc", Config: DefaultSiteConfig()}, // inactive: must not appear
		},
		Countries: map[string][]string{
			"CN": {"2400:3200::/32", "1.0.0.0/24"},
			"RU": {"5.8.0.0/16"},
			"US": {"8.8.8.0/24"}, // unreferenced: must not appear
		},
	}
	got := RenderSnippet(in)
	if got != goldenSnippet {
		t.Fatalf("snippet mismatch.\n--- got ---\n%s\n--- want ---\n%s", got, goldenSnippet)
	}
	if got2 := RenderSnippet(in); got2 != got {
		t.Fatal("render must be deterministic")
	}
}

func TestRenderSnippetMinimal(t *testing.T) {
	got := RenderSnippet(SnippetInput{})
	for _, must := range []string{"panel_waf_exempt", "panel_waf_allow", "panel_waf_deny", "panel_waf_global_block"} {
		if !strings.Contains(got, must) {
			t.Errorf("minimal snippet lacks %s", must)
		}
	}
	for _, mustNot := range []string{"zone=panel_rl_", "panel_waf_cc", "zone=panel_lc_"} {
		if strings.Contains(got, mustNot) {
			t.Errorf("minimal snippet must not contain %s", mustNot)
		}
	}
}
