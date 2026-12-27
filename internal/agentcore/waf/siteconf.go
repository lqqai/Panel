package waf

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// SiteConfig is the per-site protection block embedded in the site security settings (security_json.waf).
type SiteConfig struct {
	RateLimit  RateLimit `json:"rate_limit"`
	Geo        GeoRule   `json:"geo"`
	L7         *L7Config `json:"l7,omitempty"`
	SkipGlobal bool      `json:"skip_global"` // true: ignore the global IP deny/allow lists for this site
	DenyStatus int       `json:"deny_status"` // 403 (default) | 444
}

// RateLimit maps to limit_req (rate/burst) and limit_conn (per-IP concurrency).
type RateLimit struct {
	Enabled   bool   `json:"enabled"`
	Rate      int    `json:"rate"`       // requests per Unit
	Unit      string `json:"unit"`       // "s" | "m"
	Burst     int    `json:"burst"`      // extra queued requests
	NoDelay   bool   `json:"nodelay"`    // serve burst immediately instead of pacing
	ConnLimit int    `json:"conn_limit"` // 0 = off; max concurrent connections per IP
	Status    int    `json:"status"`     // 429 (default) | 503
}

// GeoRule is a country allow/block rule resolved through cached country CIDR lists.
type GeoRule struct {
	Mode      string   `json:"mode"` // off | block | allow
	Countries []string `json:"countries"`
}

// DefaultSiteConfig returns the zero-protection configuration with sane parameter defaults.
func DefaultSiteConfig() SiteConfig {
	return SiteConfig{
		RateLimit:  RateLimit{Rate: 10, Unit: "s", Burst: 20, NoDelay: true, Status: 429},
		Geo:        GeoRule{Mode: "off", Countries: []string{}},
		DenyStatus: 403,
	}
}

// Validate normalizes and validates the config in place.
func (c *SiteConfig) Validate() error {
	if c.DenyStatus == 0 {
		c.DenyStatus = 403
	}
	if c.DenyStatus != 403 && c.DenyStatus != 444 {
		return errors.New("waf.deny_status must be 403 or 444")
	}
	rl := &c.RateLimit
	if rl.Unit == "" {
		rl.Unit = "s"
	}
	if rl.Unit != "s" && rl.Unit != "m" {
		return errors.New("waf.rate_limit.unit must be s or m")
	}
	if rl.Status == 0 {
		rl.Status = 429
	}
	if rl.Status != 429 && rl.Status != 503 {
		return errors.New("waf.rate_limit.status must be 429 or 503")
	}
	if rl.Rate == 0 {
		rl.Rate = 10
	}
	if rl.Rate < 1 || rl.Rate > 100000 {
		return errors.New("waf.rate_limit.rate must be 1..100000")
	}
	if rl.Burst < 0 || rl.Burst > 100000 {
		return errors.New("waf.rate_limit.burst must be 0..100000")
	}
	if rl.ConnLimit < 0 || rl.ConnLimit > 100000 {
		return errors.New("waf.rate_limit.conn_limit must be 0..100000")
	}
	switch c.Geo.Mode {
	case "":
		c.Geo.Mode = "off"
	case "off", "block", "allow":
	default:
		return errors.New("waf.geo.mode must be off, block or allow")
	}
	cs, err := NormalizeCountries(c.Geo.Countries)
	if err != nil {
		return err
	}
	c.Geo.Countries = cs
	if c.Geo.Mode != "off" && len(cs) == 0 {
		return errors.New("waf.geo.countries is required when geo mode is block or allow")
	}
	return nil
}

// UsesRateLimit / UsesConnLimit / UsesGeo describe which Nginx features a config needs.
func (c SiteConfig) UsesRateLimit() bool { return c.RateLimit.Enabled && c.RateLimit.Rate > 0 }
func (c SiteConfig) UsesConnLimit() bool { return c.RateLimit.Enabled && c.RateLimit.ConnLimit > 0 }
func (c SiteConfig) UsesGeo() bool       { return c.Geo.Mode == "block" || c.Geo.Mode == "allow" }

// Active reports whether the site needs any WAF directive/zone of its own.
func (c SiteConfig) Active() bool { return c.UsesRateLimit() || c.UsesConnLimit() || c.UsesGeo() || (c.L7 != nil && c.L7.Enabled) }

var reUnsafeID = regexp.MustCompile(`[^a-z0-9_]`)

// SafeID turns a site id into a token that is valid inside an Nginx variable / zone name.
func SafeID(siteID string) string {
	s := reUnsafeID.ReplaceAllString(strings.ToLower(strings.TrimSpace(siteID)), "_")
	if s == "" {
		s = "site"
	}
	return s
}

// RenderServer renders the server-level directives for one site. globalActive tells whether the global deny
// variable is currently defined (the global snippet always defines it, but the line is only emitted when there is
// something to enforce so untouched sites keep their original vhost text).
func RenderServer(siteID string, c SiteConfig, globalActive bool) string {
	useGlobal := globalActive && !c.SkipGlobal
	if !useGlobal && !c.Active() {
		return ""
	}
	deny := c.DenyStatus
	if deny != 444 {
		deny = 403
	}
	id := SafeID(siteID)
	var b strings.Builder
	b.WriteString("    # Panel WAF (managed)\n")
	if useGlobal {
		fmt.Fprintf(&b, "    if ($panel_waf_global_block) { return %d; }\n", deny)
	}
	if c.UsesGeo() {
		fmt.Fprintf(&b, "    if ($panel_waf_geo_%s) { return %d; }\n", id, deny)
	}
	if c.UsesRateLimit() {
		st := c.RateLimit.Status
		if st != 503 {
			st = 429
		}
		fmt.Fprintf(&b, "    limit_req_status %d;\n", st)
		nd := ""
		if c.RateLimit.NoDelay {
			nd = " nodelay"
		}
		fmt.Fprintf(&b, "    limit_req zone=panel_rl_%s burst=%d%s;\n", id, c.RateLimit.Burst, nd)
	}
	if c.UsesConnLimit() {
		st := c.RateLimit.Status
		if st != 503 {
			st = 429
		}
		fmt.Fprintf(&b, "    limit_conn_status %d;\n", st)
		fmt.Fprintf(&b, "    limit_conn panel_lc_%s %d;\n", id, c.RateLimit.ConnLimit)
	}
	if c.L7 != nil && c.L7.Enabled {
		b.WriteString(RenderL7ServerDirectives(*c.L7, deny))
	}
	return b.String()
}

// SiteRef pairs a site id with its WAF config for snippet rendering.
type SiteRef struct {
	ID     string
	Config SiteConfig
}

// SnippetInput carries everything the http-level managed snippet is generated from.
type SnippetInput struct {
	Allow     []string            // global allow list (always passes global deny and geo rules)
	Deny      []string            // global deny list including active manual bans
	Sites     []SiteRef           // sites with their WAF config
	Countries map[string][]string // country code -> CIDR list (v4+v6), only used for countries referenced by sites
}

// privateRanges are mapped to the pseudo country "LO" so allow-mode geo rules never lock out LAN / loopback.
var privateRanges = []string{
	"127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16", "100.64.0.0/10",
	"::1/128", "fc00::/7", "fe80::/10",
}

// SnippetFileName is the managed http-level include inside conf.d (sorted early so zones precede vhosts).
const SnippetFileName = "00-panel-waf.conf"

func writeGeoEntries(b *strings.Builder, entries []string, val string) {
	for _, e := range entries {
		fmt.Fprintf(b, "    %s %s;\n", e, val)
	}
}

// RenderSnippet renders the http-level managed configuration: limit zones, the global allow/deny geo blocks, the
// country geo block and the per-site geo maps. The output is deterministic (sorted) so it can be snapshot-tested.
func RenderSnippet(in SnippetInput) string {
	var b strings.Builder
	b.WriteString("# Managed by Panel WAF. DO NOT EDIT: regenerated whenever protection settings change.\n")
	b.WriteString("# http-level context (limit_req_zone / geo / map are only valid here).\n\n")

	b.WriteString("map $request_uri $panel_waf_exempt {\n    default 0;\n    ~^/\\.well-known/acme-challenge/ 1;\n}\n\n")

	allow := append([]string(nil), in.Allow...)
	deny := append([]string(nil), in.Deny...)
	sort.Strings(allow)
	sort.Strings(deny)

	b.WriteString("geo $remote_addr $panel_waf_allow {\n    default 0;\n")
	writeGeoEntries(&b, allow, "1")
	b.WriteString("}\n\n")
	b.WriteString("geo $remote_addr $panel_waf_deny {\n    default 0;\n")
	writeGeoEntries(&b, deny, "1")
	b.WriteString("}\n\n")
	b.WriteString("map \"$panel_waf_deny:$panel_waf_allow\" $panel_waf_global_block {\n    default 0;\n    \"1:0\" 1;\n}\n\n")

	sites := append([]SiteRef(nil), in.Sites...)
	sort.Slice(sites, func(i, j int) bool { return sites[i].ID < sites[j].ID })

	needed := map[string]bool{}
	for _, s := range sites {
		if s.Config.UsesGeo() {
			for _, cc := range s.Config.Geo.Countries {
				needed[cc] = true
			}
		}
	}
	if len(needed) > 0 {
		ccs := make([]string, 0, len(needed))
		for cc := range needed {
			ccs = append(ccs, cc)
		}
		sort.Strings(ccs)
		b.WriteString("geo $remote_addr $panel_waf_cc {\n    default ZZ;\n")
		writeGeoEntries(&b, privateRanges, "LO")
		for _, cc := range ccs {
			list := append([]string(nil), in.Countries[cc]...)
			sort.Strings(list)
			writeGeoEntries(&b, list, cc)
		}
		b.WriteString("}\n\n")
	}

	for _, s := range sites {
		c := s.Config
		id := SafeID(s.ID)
		if c.UsesRateLimit() {
			unit := "r/s"
			if c.RateLimit.Unit == "m" {
				unit = "r/m"
			}
			fmt.Fprintf(&b, "limit_req_zone $binary_remote_addr zone=panel_rl_%s:10m rate=%d%s;\n", id, c.RateLimit.Rate, unit)
		}
		if c.UsesConnLimit() {
			fmt.Fprintf(&b, "limit_conn_zone $binary_remote_addr zone=panel_lc_%s:10m;\n", id)
		}
		if c.UsesGeo() {
			def, hit := "0", "1"
			if c.Geo.Mode == "allow" {
				def, hit = "1", "0"
			}
			fmt.Fprintf(&b, "map $panel_waf_cc $panel_waf_gh_%s {\n    default %s;\n    LO 0;\n", id, def)
			for _, cc := range c.Geo.Countries {
				fmt.Fprintf(&b, "    %s %s;\n", cc, hit)
			}
			b.WriteString("}\n")
			fmt.Fprintf(&b, "map \"$panel_waf_gh_%s:$panel_waf_allow:$panel_waf_exempt\" $panel_waf_geo_%s {\n    default 0;\n    \"1:0:0\" 1;\n}\n", id, id)
		}
	}
	return b.String()
}
