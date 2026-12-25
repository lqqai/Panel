package website

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"panel/internal/agentcore/waf"
)

// WAFConfig returns the effective WAF block of a security config (defaults when unset).
func (c SiteSecurityConfig) WAFConfig() waf.SiteConfig {
	if c.WAF == nil {
		return waf.DefaultSiteConfig()
	}
	return *c.WAF
}

// WAFSnippetPath is the managed http-level include file that carries limit zones, geo maps and global deny lists.
func (m *Manager) WAFSnippetPath() string {
	_, confDir := m.resolvePaths()
	return filepath.Join(confDir, waf.SnippetFileName)
}

// WAFCountryCache is the on-disk country CIDR cache used for geo rules.
func (m *Manager) WAFCountryCache() waf.CountryCache {
	return waf.CountryCache{Dir: filepath.Join(m.st.DataDir, "waf", "geo")}
}

// WAFApplyResult reports what ApplyWAFGlobal did.
type WAFApplyResult struct {
	Warnings        []string `json:"warnings"`
	SitesRerendered int      `json:"sites_rerendered"`
	Reloaded        bool     `json:"reloaded"`
	Skipped         bool     `json:"skipped"` // web engine is not installed: settings saved, nothing to reload
}

// wafSiteRefs reads the WAF config of every site, optionally overriding one site with an unsaved config.
func (m *Manager) wafSiteRefs(overrideID string, override *waf.SiteConfig) []waf.SiteRef {
	var refs []waf.SiteRef
	rows, err := m.st.DB.Query(`SELECT id, COALESCE(security_json,'{}') FROM websites`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var id, raw string
			if rows.Scan(&id, &raw) != nil {
				continue
			}
			if id == overrideID {
				continue
			}
			sec := decodeSiteSecurity(m.st, raw, true)
			c := sec.WAFConfig()
			if c.Validate() != nil || !c.Active() {
				continue
			}
			refs = append(refs, waf.SiteRef{ID: id, Config: c})
		}
	}
	if override != nil {
		c := *override
		if c.Validate() == nil && c.Active() {
			refs = append(refs, waf.SiteRef{ID: overrideID, Config: c})
		}
	}
	return refs
}

// buildWAFSnippet renders the managed snippet. Sites whose country data is not cached are downgraded (geo off) and
// reported in warnings, except overrideID whose missing data is a hard error (so a half-applied rule never ships).
func (m *Manager) buildWAFSnippet(overrideID string, override *waf.SiteConfig) (content string, warnings []string, err error) {
	now := time.Now()
	g := waf.LoadGlobal(m.st)
	refs := m.wafSiteRefs(overrideID, override)
	cache := m.WAFCountryCache()

	need := map[string]bool{}
	for _, r := range refs {
		if r.Config.UsesGeo() {
			for _, cc := range r.Config.Geo.Countries {
				need[cc] = true
			}
		}
	}
	list := make([]string, 0, len(need))
	for cc := range need {
		list = append(list, cc)
	}
	sort.Strings(list)
	data, missing := cache.Collect(list)
	if len(missing) > 0 {
		miss := map[string]bool{}
		for _, cc := range missing {
			miss[cc] = true
		}
		for i := range refs {
			if !refs[i].Config.UsesGeo() {
				continue
			}
			var gone []string
			for _, cc := range refs[i].Config.Geo.Countries {
				if miss[cc] {
					gone = append(gone, cc)
				}
			}
			if len(gone) == 0 {
				continue
			}
			if refs[i].ID == overrideID && override != nil {
				return "", nil, fmt.Errorf("country data not cached for %s: refresh GeoIP data first", strings.Join(gone, ","))
			}
			warnings = append(warnings, fmt.Sprintf("site %s: geo rule disabled, country data missing for %s", refs[i].ID, strings.Join(gone, ",")))
			refs[i].Config.Geo = waf.GeoRule{Mode: "off"}
		}
	}
	in := waf.SnippetInput{
		Allow:     g.Allow,
		Deny:      waf.EffectiveDeny(g, waf.LoadManual(m.st), now),
		Sites:     refs,
		Countries: data,
	}
	return waf.RenderSnippet(in), warnings, nil
}

// wafFileWrite writes content to path, snapshotting the previous content, and returns a restore func.
func (m *Manager) wafFileWrite(path, content, actor string) (restore func(), changed bool, err error) {
	prev, rerr := os.ReadFile(path)
	existed := rerr == nil
	if existed && string(prev) == content {
		return func() {}, false, nil
	}
	if existed {
		m.snapshotConfigFile(path, string(prev), actor)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return func() {}, false, err
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return func() {}, false, err
	}
	return func() {
		if existed {
			_ = os.WriteFile(path, prev, 0o644)
		} else {
			_ = os.Remove(path)
		}
	}, true, nil
}

// PrepareSiteWAF rewrites the managed snippet for a site config that is about to be saved and returns a func that
// restores the previous snippet if the caller's subsequent `nginx -t` fails.
func (m *Manager) PrepareSiteWAF(siteID string, cfg waf.SiteConfig) (restore func(), err error) {
	if _, serr := os.Stat(m.WAFSnippetPath()); serr != nil && !cfg.Active() &&
		len(m.wafSiteRefs(siteID, nil)) == 0 && !waf.GlobalActive(m.st, time.Now()) {
		return func() {}, nil // nothing depends on the snippet yet: do not create it for untouched installs
	}
	content, _, err := m.buildWAFSnippet(siteID, &cfg)
	if err != nil {
		return func() {}, err
	}
	rs, _, err := m.wafFileWrite(m.WAFSnippetPath(), content, "admin")
	if err != nil {
		return func() {}, err
	}
	return rs, nil
}

// ApplyWAFGlobal regenerates the managed snippet from current settings (global lists, manual bans, site configs and
// cached country data), re-renders site vhosts when the global-deny line must appear/disappear, validates with
// `nginx -t` and reloads. Any failure restores every file touched (configuration snapshot rollback).
func (m *Manager) ApplyWAFGlobal(actor string) (WAFApplyResult, error) {
	var res WAFApplyResult
	desired := waf.GlobalActive(m.st, time.Now())
	installed, _, _ := m.EngineStatus()
	if !installed {
		waf.SetRenderedGlobal(m.st, desired)
		res.Skipped = true
		res.Warnings = append(res.Warnings, "web engine is not installed: rules are saved and will take effect once a site is created")
		return res, nil
	}

	content, warns, err := m.buildWAFSnippet("", nil)
	if err != nil {
		return res, err
	}
	res.Warnings = append(res.Warnings, warns...)

	var restores []func()
	rollback := func() {
		for i := len(restores) - 1; i >= 0; i-- {
			restores[i]()
		}
	}
	rs, snippetChanged, err := m.wafFileWrite(m.WAFSnippetPath(), content, actor)
	if err != nil {
		return res, err
	}
	restores = append(restores, rs)

	prevState := waf.RenderedGlobal(m.st)
	flagFlipped := prevState != desired
	changedSites := 0
	if flagFlipped {
		sites, lerr := m.List()
		if lerr != nil {
			rollback()
			return res, lerr
		}
		type pending struct {
			site Site
			path string
		}
		var todo []pending
		for _, s := range sites {
			if s.VhostPath == "" || s.ConfCustomized {
				if s.ConfCustomized {
					res.Warnings = append(res.Warnings, fmt.Sprintf("site %s has a hand-edited vhost: add `if ($panel_waf_global_block) { return 403; }` manually", s.Name))
				}
				continue
			}
			target := s.VhostPath
			if !s.Enabled {
				if _, serr := os.Stat(target + ".disabled"); serr == nil {
					target += ".disabled"
				}
			}
			todo = append(todo, pending{s, target})
		}
		waf.SetRenderedGlobal(m.st, desired)
		for _, p := range todo {
			s := p.site
			s.Security = m.LoadSiteSecurity(s.ID)
			cp, kp := m.CertPaths(s.CertID)
			extra := ""
			if strings.TrimSpace(s.ExtraConf) != "" && s.ExtraConfPath != "" {
				extra = s.ExtraConfPath
			}
			conf := m.renderVhostWithSecurity(s, cp, kp, extra)
			rs, ch, werr := m.wafFileWrite(p.path, conf, actor)
			if werr != nil {
				waf.SetRenderedGlobal(m.st, prevState)
				rollback()
				return res, werr
			}
			restores = append(restores, rs)
			if ch {
				changedSites++
				_, _ = m.st.DB.Exec(`UPDATE websites SET custom_conf=?, updated_at=? WHERE id=?`, conf, time.Now().Unix(), s.ID)
			}
		}
	}
	res.SitesRerendered = changedSites

	if snippetChanged || changedSites > 0 {
		if out, terr := m.Test(); terr != nil {
			if flagFlipped {
				waf.SetRenderedGlobal(m.st, prevState)
			}
			rollback()
			return res, fmt.Errorf("nginx -t failed (reverted): %s (%w)", strings.TrimSpace(out), terr)
		}
		if _, rerr := m.Reload(); rerr == nil {
			res.Reloaded = true
		}
	}
	return res, nil
}

// EnsureWAFSnippet recreates the managed snippet when it is missing although sites/global rules depend on it
// (for example after restoring a backup). It is cheap and idempotent.
func (m *Manager) EnsureWAFSnippet() {
	if _, err := os.Stat(m.WAFSnippetPath()); err == nil {
		return
	}
	if len(m.wafSiteRefs("", nil)) == 0 && !waf.GlobalActive(m.st, time.Now()) && !waf.RenderedGlobal(m.st) {
		return
	}
	_, _ = m.ApplyWAFGlobal("system")
}

// WAFSiteSummary is a lightweight view of a site's protection state used for the ban list and overview.
type WAFSiteSummary struct {
	ID      string
	Name    string
	IPMode  string
	IPList  []string
	Enabled bool
}

// WAFSiteSummaries lists site-level IP rules (for the unified ban list) without exposing secrets.
func (m *Manager) WAFSiteSummaries() []WAFSiteSummary {
	var out []WAFSiteSummary
	rows, err := m.st.DB.Query(`SELECT id, name, enabled, COALESCE(security_json,'{}') FROM websites ORDER BY created_at DESC`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id, name, raw string
		var en int
		if rows.Scan(&id, &name, &en, &raw) != nil {
			continue
		}
		var probe struct {
			IPMode string   `json:"ip_mode"`
			IPList []string `json:"ip_list"`
		}
		_ = json.Unmarshal([]byte(raw), &probe)
		out = append(out, WAFSiteSummary{ID: id, Name: name, IPMode: probe.IPMode, IPList: probe.IPList, Enabled: en == 1})
	}
	return out
}
