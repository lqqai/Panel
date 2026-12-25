package website

import (
	"os"
	"strings"
	"testing"
	"time"

	"panel/internal/agentcore/waf"
)

func seedCountry(t *testing.T, m *Manager, cc string, cidrs ...string) {
	t.Helper()
	if err := m.WAFCountryCache().Save(waf.CountryData{Country: cc, FetchedAt: time.Now().Unix(), Source: "test", CIDRs: cidrs}); err != nil {
		t.Fatal(err)
	}
}

func newWAFSite(t *testing.T, m *Manager, name string) Site {
	t.Helper()
	_ = m.st.SetSetting("mock_web_engine", "openresty 1.25", false)
	s, err := m.Create(Site{Name: name, Domains: []string{name + ".example.com"}, ProxyTarget: "3000"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	return s
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return string(b)
}

func TestSecurityValidationRejectsBadIPsAndWAF(t *testing.T) {
	cfg := SiteSecurityConfig{IPMode: "deny", IPList: []string{"1.2.3.4;deny all"}}
	if err := ValidateSecurityConfig(&cfg); err == nil {
		t.Fatal("injection attempt in ip_list must be rejected")
	}
	cfg = SiteSecurityConfig{IPMode: "allow", IPList: []string{"10.0.0.9/24", " 2001:db8::1 ", "10.0.0.0/24"}}
	if err := ValidateSecurityConfig(&cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.IPList) != 3 || cfg.IPList[0] != "10.0.0.0/24" || cfg.IPList[1] != "2001:db8::1" {
		t.Fatalf("ip list must be canonicalized: %v", cfg.IPList)
	}
	cfg = SiteSecurityConfig{WAF: &waf.SiteConfig{Geo: waf.GeoRule{Mode: "block"}}}
	if err := ValidateSecurityConfig(&cfg); err == nil {
		t.Fatal("geo block without countries must fail")
	}
}

func TestRenderVhostWAFSnapshot(t *testing.T) {
	_, m, _ := openTestWebsiteMgr(t)
	site := Site{
		ID: "site_ab12cd", Name: "blog", Domains: []string{"blog.example.com"}, SiteType: "proxy", ProxyTarget: "http://127.0.0.1:3000",
		Options: DefaultSiteOptions(), Enabled: true,
		Security: SiteSecurityConfig{IPMode: "deny", IPList: []string{"203.0.113.0/24"}, WAF: &waf.SiteConfig{
			RateLimit:  waf.RateLimit{Enabled: true, Rate: 10, Unit: "s", Burst: 20, NoDelay: true, ConnLimit: 15, Status: 429},
			Geo:        waf.GeoRule{Mode: "block", Countries: []string{"CN"}},
			DenyStatus: 403,
		}},
	}
	conf := m.renderVhostWithSecurity(site, "", "", "")
	want := `    # Panel WAF (managed)
    if ($panel_waf_geo_site_ab12cd) { return 403; }
    limit_req_status 429;
    limit_req zone=panel_rl_site_ab12cd burst=20 nodelay;
    limit_conn_status 429;
    limit_conn panel_lc_site_ab12cd 15;
    deny 203.0.113.0/24;
`
	if !strings.Contains(conf, want) {
		t.Fatalf("WAF block not rendered in the expected position/order:\n%s", conf)
	}
	if strings.Index(conf, "# Panel WAF") > strings.Index(conf, "location / {") {
		t.Fatal("WAF directives must precede the location block")
	}

	// Sites without WAF config keep byte-identical vhosts (no Panel WAF text at all)
	site.Security = SiteSecurityConfig{IPMode: "off"}
	if strings.Contains(m.renderVhostWithSecurity(site, "", "", ""), "Panel WAF") {
		t.Fatal("untouched site must not get WAF text")
	}
}

func TestSaveSiteSecurityWritesSnippetAndRevertsOnMissingGeo(t *testing.T) {
	_, m, _ := openTestWebsiteMgr(t)
	site := newWAFSite(t, m, "blog")

	cfg := SiteSecurityConfig{IPMode: "off", WAF: &waf.SiteConfig{Geo: waf.GeoRule{Mode: "block", Countries: []string{"CN"}}}}
	before := readFile(t, site.VhostPath)
	if _, err := m.SaveSiteSecurity(site.ID, cfg); err == nil || !strings.Contains(err.Error(), "country data not cached") {
		t.Fatalf("expected missing-country-data error, got %v", err)
	}
	if readFile(t, site.VhostPath) != before {
		t.Fatal("vhost must be untouched after a failed save")
	}
	if _, err := os.Stat(m.WAFSnippetPath()); err == nil {
		t.Fatal("snippet must not exist after a failed save")
	}

	seedCountry(t, m, "CN", "1.0.0.0/24", "2400:3200::/32")
	cfg.WAF = &waf.SiteConfig{
		RateLimit: waf.RateLimit{Enabled: true, Rate: 5, Unit: "s", Burst: 10, ConnLimit: 8, Status: 429},
		Geo:       waf.GeoRule{Mode: "block", Countries: []string{"CN"}},
	}
	if _, err := m.SaveSiteSecurity(site.ID, cfg); err != nil {
		t.Fatalf("save: %v", err)
	}
	id := waf.SafeID(site.ID)
	vhost := readFile(t, site.VhostPath)
	for _, must := range []string{"limit_req zone=panel_rl_" + id + " burst=10;", "limit_conn panel_lc_" + id + " 8;", "if ($panel_waf_geo_" + id + ") { return 403; }"} {
		if !strings.Contains(vhost, must) {
			t.Errorf("vhost lacks %q:\n%s", must, vhost)
		}
	}
	snippet := readFile(t, m.WAFSnippetPath())
	for _, must := range []string{"zone=panel_rl_" + id + ":10m rate=5r/s;", "zone=panel_lc_" + id + ":10m;", "1.0.0.0/24 CN;", "2400:3200::/32 CN;", "$panel_waf_geo_" + id} {
		if !strings.Contains(snippet, must) {
			t.Errorf("snippet lacks %q:\n%s", must, snippet)
		}
	}
	if m.IsMainConfCustomized(site) {
		t.Fatal("saved vhost must match the structured render")
	}
	// Round trip through the loader
	loaded := m.LoadSiteSecurity(site.ID)
	if loaded.WAF == nil || !loaded.WAF.RateLimit.Enabled || loaded.WAF.Geo.Countries[0] != "CN" {
		t.Fatalf("round trip lost WAF config: %+v", loaded.WAF)
	}

	// A save from a client that does not know about WAF keeps the stored config
	plain := loaded
	plain.WAF = nil
	plain.BasicAuthPass = ""
	if _, err := m.SaveSiteSecurity(site.ID, plain); err != nil {
		t.Fatal(err)
	}
	if got := m.LoadSiteSecurity(site.ID); got.WAF == nil || !got.WAF.RateLimit.Enabled {
		t.Fatalf("nil waf must keep previous value: %+v", got.WAF)
	}

	// Turning everything off removes the zones but keeps a valid snippet
	off := waf.DefaultSiteConfig()
	cfg.WAF = &off
	if _, err := m.SaveSiteSecurity(site.ID, cfg); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(readFile(t, site.VhostPath), "Panel WAF") {
		t.Fatal("disabled WAF must disappear from the vhost")
	}
	if strings.Contains(readFile(t, m.WAFSnippetPath()), "zone=panel_rl_") {
		t.Fatal("disabled WAF must disappear from the snippet")
	}
}

func TestPrepareSiteWAFRestore(t *testing.T) {
	_, m, _ := openTestWebsiteMgr(t)
	seedCountry(t, m, "RU", "5.8.0.0/16")
	cfg := waf.SiteConfig{Geo: waf.GeoRule{Mode: "allow", Countries: []string{"RU"}}}
	restore, err := m.PrepareSiteWAF("site_x1", cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readFile(t, m.WAFSnippetPath()), "5.8.0.0/16 RU;") {
		t.Fatal("snippet not written")
	}
	restore()
	if _, err := os.Stat(m.WAFSnippetPath()); err == nil {
		t.Fatal("restore must remove a snippet that did not exist before")
	}

	// Existing snippet content comes back on restore
	_ = os.MkdirAll(strings.TrimSuffix(strings.ReplaceAll(m.WAFSnippetPath(), "\\", "/"), "/"+waf.SnippetFileName), 0o755)
	if err := os.WriteFile(m.WAFSnippetPath(), []byte("# old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	restore, err = m.PrepareSiteWAF("site_x1", cfg)
	if err != nil {
		t.Fatal(err)
	}
	restore()
	if readFile(t, m.WAFSnippetPath()) != "# old\n" {
		t.Fatal("previous content must be restored")
	}
}

func TestApplyWAFGlobalRerendersVhostsAndRollsBack(t *testing.T) {
	_, m, _ := openTestWebsiteMgr(t)
	site := newWAFSite(t, m, "shop")
	hand := newWAFSite(t, m, "handmade")
	// hand-edit the second vhost so it is detected as customized
	if err := os.WriteFile(hand.VhostPath, []byte(readFile(t, hand.VhostPath)+"# my tweak\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := m.ApplyWAFGlobal("tester")
	if err != nil || res.SitesRerendered != 0 {
		t.Fatalf("no-op apply: %v %+v", err, res)
	}
	if strings.Contains(readFile(t, site.VhostPath), "panel_waf_global_block") {
		t.Fatal("global line must not appear while nothing is denied")
	}

	if _, err := waf.SaveGlobal(m.st, waf.GlobalConfig{Deny: []string{"203.0.113.0/24"}, Allow: []string{"198.51.100.5"}}); err != nil {
		t.Fatal(err)
	}
	res, err = m.ApplyWAFGlobal("tester")
	if err != nil {
		t.Fatal(err)
	}
	if res.SitesRerendered != 1 || !res.Reloaded {
		t.Fatalf("expected 1 re-rendered site + reload: %+v", res)
	}
	if !strings.Contains(readFile(t, site.VhostPath), "if ($panel_waf_global_block) { return 403; }") {
		t.Fatal("vhost missing the global deny line")
	}
	if strings.Contains(readFile(t, hand.VhostPath), "panel_waf_global_block") {
		t.Fatal("hand-edited vhost must not be overwritten")
	}
	warned := false
	for _, w := range res.Warnings {
		if strings.Contains(w, "handmade") {
			warned = true
		}
	}
	if !warned {
		t.Fatalf("expected a warning for the customized site: %v", res.Warnings)
	}
	snippet := readFile(t, m.WAFSnippetPath())
	if !strings.Contains(snippet, "203.0.113.0/24 1;") || !strings.Contains(snippet, "198.51.100.5 1;") {
		t.Fatalf("snippet lacks global lists:\n%s", snippet)
	}
	cur, _ := m.List()
	for _, s := range cur {
		if s.ID == site.ID && s.ConfCustomized {
			t.Fatal("re-rendered site must not be reported as customized")
		}
	}

	// Manual ban entries are merged into the deny geo block and expire
	now := time.Now()
	manual, _, err := waf.AddManual(nil, "192.0.2.44", "test", 1, "tester", "", nil, now)
	if err != nil {
		t.Fatal(err)
	}
	_ = waf.SaveManual(m.st, manual)
	if _, err := m.ApplyWAFGlobal("tester"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readFile(t, m.WAFSnippetPath()), "192.0.2.44 1;") {
		t.Fatal("manual ban missing from snippet")
	}

	// Clearing everything removes the vhost line again
	_, _ = waf.SaveGlobal(m.st, waf.GlobalConfig{})
	_ = waf.SaveManual(m.st, nil)
	res, err = m.ApplyWAFGlobal("tester")
	if err != nil || res.SitesRerendered != 1 {
		t.Fatalf("clear: %v %+v", err, res)
	}
	if strings.Contains(readFile(t, site.VhostPath), "panel_waf_global_block") {
		t.Fatal("global line must disappear after clearing")
	}
}

func TestApplyWAFGlobalWithoutEngineIsSkipped(t *testing.T) {
	_, m, _ := openTestWebsiteMgr(t)
	_, _ = waf.SaveGlobal(m.st, waf.GlobalConfig{Deny: []string{"203.0.113.0/24"}})
	res, err := m.ApplyWAFGlobal("tester")
	if err != nil || !res.Skipped || len(res.Warnings) == 0 {
		t.Fatalf("expected skipped apply with a warning: %v %+v", err, res)
	}
	if _, err := os.Stat(m.WAFSnippetPath()); err == nil {
		t.Fatal("no snippet may be written without a web engine")
	}
}

func TestEnsureWAFSnippetRecreatesMissingFile(t *testing.T) {
	_, m, _ := openTestWebsiteMgr(t)
	site := newWAFSite(t, m, "recover")
	cfg := SiteSecurityConfig{WAF: &waf.SiteConfig{RateLimit: waf.RateLimit{Enabled: true, Rate: 3, Unit: "m", Burst: 1, Status: 429}}}
	if _, err := m.SaveSiteSecurity(site.ID, cfg); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(m.WAFSnippetPath())
	m.EnsureWAFSnippet()
	if !strings.Contains(readFile(t, m.WAFSnippetPath()), "rate=3r/m") {
		t.Fatal("snippet not regenerated")
	}
}
