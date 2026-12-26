package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"panel/internal/agentcore/waf"
	"panel/internal/agentcore/website"
	"panel/internal/auth"
	"panel/internal/server/proxyhttp"
)

// ==================== WAF & ACCESS PROTECTION ====================
//
// Node-scoped endpoints (executed on the node that runs Nginx): global IP allow/deny lists, a unified ban list that
// merges SSH Guard / fail2ban / CrowdSec / manual / site rules, recent 403/429/444 hit statistics and the country
// CIDR cache that backs geo rules. See docs/WAF.md.

// wafRunnerFactory builds the external command runner; tests replace it with a fake.
var wafRunnerFactory = func() waf.Runner { return waf.DefaultRunner() }

// wafMu serializes read-modify-write cycles over the persisted lists and nginx snippet application.
var wafMu sync.Mutex

var wafJanitors sync.Map // *Server -> struct{}

func (s *Server) registerWAFRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/waf/overview", s.handleWAFOverview)
	reg("GET /api/v1/waf/global", s.handleWAFGetGlobal)
	reg("PUT /api/v1/waf/global", s.handleWAFPutGlobal)
	reg("GET /api/v1/waf/bans", s.handleWAFListBans)
	reg("POST /api/v1/waf/bans", s.handleWAFAddBan)
	reg("POST /api/v1/waf/bans/unban", s.handleWAFUnban)
	reg("GET /api/v1/waf/hits", s.handleWAFHits)
	reg("GET /api/v1/waf/geo", s.handleWAFGeoStatus)
	reg("POST /api/v1/waf/geo/refresh", s.handleWAFGeoRefresh)
	s.startWAFJanitor()
}

// wafRequesterIP returns the effective IP of the human operator. Requests relayed by the master carry it in
// X-Panel-Client-IP, which is only trusted on the agent-local principal (never on direct browser requests).
func (s *Server) wafRequesterIP(r *http.Request) string {
	if p, ok := auth.GetPrincipal(r); ok && p != nil && p.UserID == "usr_agent" {
		if h := strings.TrimSpace(r.Header.Get("X-Panel-Client-IP")); net.ParseIP(h) != nil {
			return h
		}
	}
	return s.authSvc.ClientIP(r)
}

func (s *Server) wafAudit(r *http.Request, action, target string, detail any) {
	uid, uname := s.actor(r)
	b, _ := json.Marshal(detail)
	s.st.WriteAudit(uid, uname, "security", "local", "waf", action, target, s.wafRequesterIP(r), r.UserAgent(), 200, 0, string(b))
}

func wafMock() bool { return runtime.GOOS != "linux" }

func (s *Server) wafAccessLogGlobs() []string {
	return []string{filepath.Join(s.st.DataDir, "nginx", "logs", "*.access.log")}
}

func (s *Server) wafHTTPClient(d time.Duration) *http.Client { return proxyhttp.Client(s.st, d) }

// ---------------------------------------------------------------- overview

type wafOverview struct {
	Engine struct {
		Installed bool   `json:"installed"`
		Name      string `json:"name"`
		Version   string `json:"version"`
	} `json:"engine"`
	Global             waf.GlobalConfig `json:"global"`
	EffectiveDenyCount int              `json:"effective_deny_count"`
	ManualCount        int              `json:"manual_count"`
	Integrations       []waf.EngineInfo `json:"integrations"`
	SSHGuard           map[string]any   `json:"sshguard"`
	Geo                map[string]any   `json:"geo"`
	RequesterIP        string           `json:"requester_ip"`
	Mock               bool             `json:"mock"`
	PanelNote          string           `json:"panel_note"`
}

func (s *Server) detectEngines(ctx context.Context) []waf.EngineInfo {
	run := wafRunnerFactory()
	var wg sync.WaitGroup
	var f2b, cs waf.EngineInfo
	wg.Add(2)
	go func() { defer wg.Done(); f2b = waf.Fail2ban{R: run}.Detect(ctx) }()
	go func() { defer wg.Done(); cs = waf.CrowdSec{R: run}.Detect(ctx) }()
	wg.Wait()
	return []waf.EngineInfo{f2b, cs}
}

func (s *Server) handleWAFOverview(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	var ov wafOverview
	inst, name, ver := s.wm.EngineStatus()
	ov.Engine.Installed, ov.Engine.Name, ov.Engine.Version = inst, name, ver
	ov.Global = waf.LoadGlobal(s.st)
	manual := waf.ActiveManual(waf.LoadManual(s.st), time.Now())
	ov.ManualCount = len(manual)
	ov.EffectiveDenyCount = len(waf.EffectiveDeny(ov.Global, manual, time.Now()))
	ov.Integrations = s.detectEngines(ctx)
	sg := s.sshg.Status()
	ov.SSHGuard = map[string]any{"enabled": sg.Config.Enabled, "bans": len(sg.Bans)}
	cache := s.wm.WAFCountryCache()
	ov.Geo = map[string]any{"countries": cache.Status()}
	ov.RequesterIP = s.wafRequesterIP(r)
	ov.Mock = wafMock()
	ov.PanelNote = "site rules only affect Nginx-proxied sites; the panel Web UI / Agent Hub ports are never filtered by them"
	auth.WriteJSON(w, 200, 0, ov, "ok")
}

// ---------------------------------------------------------------- global lists

func (s *Server) handleWAFGetGlobal(w http.ResponseWriter, r *http.Request) {
	auth.WriteJSON(w, 200, 0, waf.LoadGlobal(s.st), "ok")
}

func (s *Server) handleWAFPutGlobal(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	var req struct {
		Allow []string `json:"allow"`
		Deny  []string `json:"deny"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	cand, err := waf.ValidateGlobal(waf.GlobalConfig{Allow: req.Allow, Deny: req.Deny}, s.wafRequesterIP(r))
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	wafMu.Lock()
	defer wafMu.Unlock()
	prev := waf.LoadGlobal(s.st)
	saved, err := waf.SaveGlobal(s.st, cand)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	res, aerr := s.wm.ApplyWAFGlobal(s.wafActorName(r))
	if aerr != nil {
		_, _ = waf.SaveGlobal(s.st, prev)
		auth.WriteJSON(w, 400, 40001, nil, aerr.Error())
		return
	}
	s.wafAudit(r, "waf_global_save", fmt.Sprintf("allow=%d deny=%d", len(saved.Allow), len(saved.Deny)), map[string]any{"allow": saved.Allow, "deny": saved.Deny})
	auth.WriteJSON(w, 200, 0, map[string]any{"global": saved, "apply": res}, "ok")
}

func (s *Server) wafActorName(r *http.Request) string {
	_, uname := s.actor(r)
	if uname == "" {
		return "admin"
	}
	return uname
}

// ---------------------------------------------------------------- unified ban list

func (s *Server) collectWAFBans(ctx context.Context, now time.Time) ([]waf.BanEntry, []string) {
	var list []waf.BanEntry
	var warns []string

	for _, b := range s.sshg.ListBans() {
		e := waf.BanEntry{Source: waf.SourceSSHGuard, IP: b.IP, Reason: b.Reason, CreatedAt: b.BannedAt, ExpiresAt: b.BannedUntil, Removable: true}
		if b.TargetUser != "" {
			e.Reason = strings.TrimSpace(e.Reason + " (user " + b.TargetUser + ")")
		}
		list = append(list, e)
	}
	for _, m := range waf.ActiveManual(waf.LoadManual(s.st), now) {
		list = append(list, waf.BanEntry{Source: waf.SourceManual, IP: m.IP, Reason: m.Reason, CreatedAt: m.CreatedAt, ExpiresAt: m.ExpiresAt, Removable: true})
	}
	for _, g := range s.wafGlobalDenyAsBans() {
		list = append(list, g)
	}

	run := wafRunnerFactory()
	var wg sync.WaitGroup
	var f2bList, csList []waf.BanEntry
	var f2bWarn, csWarn string
	wg.Add(2)
	go func() {
		defer wg.Done()
		f := waf.Fail2ban{R: run}
		info := f.Detect(ctx)
		if info.Installed && !info.Running {
			f2bWarn = "fail2ban: " + info.Error
			return
		}
		if !info.Running {
			return
		}
		for _, b := range f.Bans(ctx, info.Jails) {
			e := waf.BanEntry{Source: waf.SourceFail2ban, IP: b.IP, Jail: b.Jail, Reason: "fail2ban: " + b.Jail, CreatedAt: b.BannedAt, ExpiresAt: b.ExpiresAt, Removable: true}
			if b.ExpiresAt == 0 && !b.Permanent {
				e.ExpiryUnknown = true
			}
			f2bList = append(f2bList, e)
		}
	}()
	go func() {
		defer wg.Done()
		c := waf.CrowdSec{R: run}
		if _, err := run.LookPath("cscli"); err != nil {
			return
		}
		ds, err := c.Decisions(ctx, now)
		if err != nil {
			csWarn = "crowdsec: " + err.Error()
			return
		}
		for _, d := range ds {
			reason := d.Scenario
			if reason == "" {
				reason = "crowdsec"
			}
			if d.Origin != "" {
				reason += " [" + d.Origin + "]"
			}
			e := waf.BanEntry{Source: waf.SourceCrowdSec, IP: d.Value, Country: d.Country, Reason: reason, CreatedAt: d.CreatedAt, ExpiresAt: d.ExpiresAt, Removable: true}
			if d.ExpiresAt == 0 {
				e.ExpiryUnknown = true
			}
			csList = append(csList, e)
		}
	}()
	wg.Wait()
	list = append(list, f2bList...)
	list = append(list, csList...)
	if f2bWarn != "" {
		warns = append(warns, f2bWarn)
	}
	if csWarn != "" {
		warns = append(warns, csWarn)
	}

	for _, ss := range s.wm.WAFSiteSummaries() {
		if ss.IPMode != "deny" {
			continue
		}
		for _, ip := range ss.IPList {
			list = append(list, waf.BanEntry{Source: waf.SourceSite, IP: ip, Reason: "site deny rule", SiteID: ss.ID, SiteName: ss.Name, Removable: true})
		}
	}

	for i := range list {
		list[i].Finalize(now)
	}
	return list, warns
}

// wafGlobalDenyAsBans exposes the persistent global deny list (not manual bans) as permanent "manual" rows.
func (s *Server) wafGlobalDenyAsBans() []waf.BanEntry {
	g := waf.LoadGlobal(s.st)
	out := make([]waf.BanEntry, 0, len(g.Deny))
	for _, e := range g.Deny {
		out = append(out, waf.BanEntry{Source: waf.SourceManual, IP: e, Reason: "global deny list", CreatedAt: g.UpdatedAt, Removable: true})
	}
	return out
}

func (s *Server) wafEnrichCountry(list []waf.BanEntry) {
	budget := 120
	for i := range list {
		if list[i].Country != "" || strings.Contains(list[i].IP, "/") {
			continue
		}
		if budget <= 0 {
			return
		}
		budget--
		if cc, _ := s.lookupNodeGeo(list[i].IP); cc != "" {
			list[i].Country = cc
		}
	}
}

func (s *Server) handleWAFListBans(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	now := time.Now()
	all, warns := s.collectWAFBans(ctx, now)
	q := r.URL.Query().Get("q")
	bySearch := waf.FilterBans(all, "", q)
	counts := map[string]int{}
	for _, b := range bySearch {
		counts[b.Source]++
	}
	items := waf.FilterBans(bySearch, r.URL.Query().Get("source"), "")
	waf.SortBans(items)
	s.wafEnrichCountry(items)
	if items == nil {
		items = []waf.BanEntry{}
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"items": items, "total": len(items), "counts": counts, "warnings": warns}, "ok")
}

type wafBanReq struct {
	Source string `json:"source"`
	IP     string `json:"ip"`
	Hours  int    `json:"hours"`
	Reason string `json:"reason"`
	Jail   string `json:"jail"`
}

func (s *Server) handleWAFAddBan(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	var req wafBanReq
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	req.Source = strings.ToLower(strings.TrimSpace(req.Source))
	if req.Source == "" {
		req.Source = waf.SourceManual
	}
	requester := s.wafRequesterIP(r)
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	now := time.Now()

	if req.Source != waf.SourceManual {
		e, err := waf.NormalizeDenyEntry(req.IP)
		if err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
		if err := waf.CheckSelfLock(requester, []string{e}, waf.LoadGlobal(s.st).Allow); err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
		req.IP = e
	}

	var entry waf.BanEntry
	switch req.Source {
	case waf.SourceManual:
		wafMu.Lock()
		defer wafMu.Unlock()
		prev := waf.LoadManual(s.st)
		list, mb, err := waf.AddManual(prev, req.IP, req.Reason, req.Hours, s.wafActorName(r), requester, waf.LoadGlobal(s.st).Allow, now)
		if err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
		if err := waf.SaveManual(s.st, list); err != nil {
			auth.WriteJSON(w, 500, 50001, nil, err.Error())
			return
		}
		if _, aerr := s.wm.ApplyWAFGlobal(s.wafActorName(r)); aerr != nil {
			_ = waf.SaveManual(s.st, prev)
			auth.WriteJSON(w, 400, 40001, nil, aerr.Error())
			return
		}
		entry = waf.BanEntry{Source: waf.SourceManual, IP: mb.IP, Reason: mb.Reason, CreatedAt: mb.CreatedAt, ExpiresAt: mb.ExpiresAt, Removable: true}
	case waf.SourceSSHGuard:
		if net.ParseIP(req.IP) == nil {
			auth.WriteJSON(w, 400, 40001, nil, "SSH guard only bans single IPs")
			return
		}
		if req.Hours < 0 || req.Hours > 24*365 {
			auth.WriteJSON(w, 400, 40001, nil, "hours must be 0..8760")
			return
		}
		if err := s.sshg.BanIP(req.IP, "", 1, req.Hours, firstNonEmptyStr(waf.CleanReason(req.Reason), "manual")); err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
		entry = waf.BanEntry{Source: waf.SourceSSHGuard, IP: req.IP, Reason: firstNonEmptyStr(waf.CleanReason(req.Reason), "manual"), CreatedAt: now.Unix(), Removable: true}
		if req.Hours > 0 {
			entry.ExpiresAt = now.Add(time.Duration(req.Hours) * time.Hour).Unix()
		}
	case waf.SourceFail2ban:
		if net.ParseIP(req.IP) == nil {
			auth.WriteJSON(w, 400, 40001, nil, "fail2ban only bans single IPs")
			return
		}
		if err := (waf.Fail2ban{R: wafRunnerFactory()}).Ban(ctx, strings.TrimSpace(req.Jail), req.IP); err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
		entry = waf.BanEntry{Source: waf.SourceFail2ban, IP: req.IP, Jail: req.Jail, Reason: "fail2ban: " + req.Jail, CreatedAt: now.Unix(), ExpiryUnknown: true, Removable: true}
	case waf.SourceCrowdSec:
		if err := (waf.CrowdSec{R: wafRunnerFactory()}).Ban(ctx, req.IP, req.Hours, req.Reason); err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
		h := req.Hours
		if h <= 0 {
			h = 24
		}
		entry = waf.BanEntry{Source: waf.SourceCrowdSec, IP: req.IP, Reason: "panel: " + firstNonEmptyStr(waf.CleanReason(req.Reason), "manual"), CreatedAt: now.Unix(), ExpiresAt: now.Add(time.Duration(h) * time.Hour).Unix(), Removable: true}
	default:
		auth.WriteJSON(w, 400, 40001, nil, "unsupported source (manual|sshguard|fail2ban|crowdsec)")
		return
	}
	entry.Finalize(now)
	s.wafAudit(r, "waf_ban", req.Source+":"+entry.IP, map[string]any{"source": req.Source, "ip": entry.IP, "hours": req.Hours, "jail": req.Jail, "reason": entry.Reason})
	auth.WriteJSON(w, 200, 0, map[string]any{"entry": entry}, "ok")
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

type wafUnbanItem struct {
	Source string `json:"source"`
	IP     string `json:"ip"`
	Jail   string `json:"jail"`
	SiteID string `json:"site_id"`
}

type wafUnbanFail struct {
	Source string `json:"source"`
	IP     string `json:"ip"`
	Error  string `json:"error"`
}

func (s *Server) handleWAFUnban(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	var req struct {
		Items []wafUnbanItem `json:"items"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if len(req.Items) == 0 {
		auth.WriteJSON(w, 400, 40001, nil, "items is required")
		return
	}
	if len(req.Items) > 500 {
		auth.WriteJSON(w, 400, 40001, nil, "too many items (max 500)")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	removed := 0
	failed := []wafUnbanFail{}
	fail := func(it wafUnbanItem, err error) {
		failed = append(failed, wafUnbanFail{Source: it.Source, IP: it.IP, Error: err.Error()})
	}

	wafMu.Lock()
	defer wafMu.Unlock()
	manualDirty, globalDirty := false, false
	manual := waf.LoadManual(s.st)
	global := waf.LoadGlobal(s.st)
	prevManual := append([]waf.ManualBan(nil), manual...)
	prevGlobal := global

	for _, it := range req.Items {
		it.Source = strings.ToLower(strings.TrimSpace(it.Source))
		switch it.Source {
		case waf.SourceManual:
			e, err := waf.NormalizeEntry(it.IP)
			if err != nil {
				fail(it, err)
				continue
			}
			var ok bool
			manual, ok = waf.RemoveManual(manual, e)
			if ok {
				manualDirty = true
				removed++
				continue
			}
			kept := global.Deny[:0:0]
			found := false
			for _, d := range global.Deny {
				if d == e {
					found = true
					continue
				}
				kept = append(kept, d)
			}
			if found {
				global.Deny = kept
				globalDirty = true
				removed++
			} else {
				fail(it, errors.New("entry not found"))
			}
		case waf.SourceSSHGuard:
			if err := s.sshg.UnbanIP(it.IP); err != nil {
				fail(it, err)
				continue
			}
			removed++
		case waf.SourceFail2ban:
			if err := (waf.Fail2ban{R: wafRunnerFactory()}).Unban(ctx, strings.TrimSpace(it.Jail), it.IP); err != nil {
				fail(it, err)
				continue
			}
			removed++
		case waf.SourceCrowdSec:
			if err := (waf.CrowdSec{R: wafRunnerFactory()}).Unban(ctx, it.IP); err != nil {
				fail(it, err)
				continue
			}
			removed++
		case waf.SourceSite:
			if err := s.wafRemoveSiteRule(strings.TrimSpace(it.SiteID), it.IP); err != nil {
				fail(it, err)
				continue
			}
			removed++
		default:
			fail(it, errors.New("unsupported source"))
		}
	}
	if manualDirty || globalDirty {
		if manualDirty {
			_ = waf.SaveManual(s.st, manual)
		}
		if globalDirty {
			_, _ = waf.SaveGlobal(s.st, global)
		}
		if _, aerr := s.wm.ApplyWAFGlobal(s.wafActorName(r)); aerr != nil {
			_ = waf.SaveManual(s.st, prevManual)
			_, _ = waf.SaveGlobal(s.st, prevGlobal)
			auth.WriteJSON(w, 400, 40001, nil, aerr.Error())
			return
		}
	}
	s.wafAudit(r, "waf_unban", fmt.Sprintf("%d item(s)", len(req.Items)), map[string]any{"items": req.Items, "removed": removed, "failed": len(failed)})
	auth.WriteJSON(w, 200, 0, map[string]any{"removed": removed, "failed": failed}, "ok")
}

// wafRemoveSiteRule removes one entry from a site's IP deny list through the regular (validated, snapshotted,
// nginx -t protected) site-security save path.
func (s *Server) wafRemoveSiteRule(siteID, ip string) error {
	if siteID == "" {
		return errors.New("site_id is required")
	}
	e, err := waf.NormalizeEntry(ip)
	if err != nil {
		return err
	}
	cfg := s.wm.LoadSiteSecurity(siteID)
	kept := make([]string, 0, len(cfg.IPList))
	found := false
	for _, x := range cfg.IPList {
		if n, nerr := waf.NormalizeEntry(x); nerr == nil && n == e {
			found = true
			continue
		}
		kept = append(kept, x)
	}
	if !found {
		return errors.New("entry not found in site rules")
	}
	cfg.IPList = kept
	_, err = s.wm.SaveSiteSecurity(siteID, cfg)
	return err
}

// ---------------------------------------------------------------- hit statistics

func (s *Server) handleWAFHits(w http.ResponseWriter, r *http.Request) {
	minutes, _ := strconv.Atoi(r.URL.Query().Get("minutes"))
	if minutes <= 0 || minutes > 7*24*60 {
		minutes = 60
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	files := waf.AccessLogFiles(s.wafAccessLogGlobs()...)
	stats := waf.CollectHits(files, time.Duration(minutes)*time.Minute, time.Now(), limit)
	for i := range stats.Top {
		if cc, _ := s.lookupNodeGeo(stats.Top[i].IP); cc != "" {
			stats.Top[i].Country = cc
		}
	}
	auth.WriteJSON(w, 200, 0, stats, "ok")
}

// ---------------------------------------------------------------- geo data

func (s *Server) handleWAFGeoStatus(w http.ResponseWriter, r *http.Request) {
	cache := s.wm.WAFCountryCache()
	st := cache.Status()
	codes := make([]string, 0, len(st))
	for _, c := range st {
		codes = append(codes, c.Country)
	}
	stale := waf.StaleCountries(cache, codes, time.Now())
	if stale == nil {
		stale = []string{}
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"countries": st, "stale": stale}, "ok")
}

func (s *Server) handleWAFGeoRefresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Countries []string `json:"countries"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	ccs, err := waf.NormalizeCountries(req.Countries)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if len(ccs) == 0 || len(ccs) > 40 {
		auth.WriteJSON(w, 400, 40001, nil, "countries must contain 1..40 codes")
		return
	}
	refreshed, failed := s.refreshCountries(r.Context(), ccs)
	s.wafAudit(r, "waf_geo_refresh", strings.Join(ccs, ","), map[string]any{"refreshed": refreshed, "failed": len(failed)})
	auth.WriteJSON(w, 200, 0, map[string]any{"refreshed": refreshed, "failed": failed}, "ok")
}

type wafGeoFail struct {
	Country string `json:"country"`
	Error   string `json:"error"`
}

func (s *Server) refreshCountries(ctx context.Context, ccs []string) ([]string, []wafGeoFail) {
	cache := s.wm.WAFCountryCache()
	client := s.wafHTTPClient(45 * time.Second)
	refreshed := []string{}
	failed := []wafGeoFail{}
	for _, cc := range ccs {
		cctx, cancel := context.WithTimeout(ctx, 60*time.Second)
		_, err := waf.FetchCountry(cctx, client, cache, cc, time.Now())
		cancel()
		if err != nil {
			failed = append(failed, wafGeoFail{Country: cc, Error: err.Error()})
			continue
		}
		refreshed = append(refreshed, cc)
	}
	sort.Strings(refreshed)
	return refreshed, failed
}

// ---------------------------------------------------------------- site security guard

// wafGuardSiteSecurity enforces anti-lockout rules for the site security editor and makes sure the country data a geo
// rule needs is cached before the configuration is rendered.
func (s *Server) wafGuardSiteSecurity(ctx context.Context, r *http.Request, cfg *website.SiteSecurityConfig) error {
	requester := s.wafRequesterIP(r)
	if cfg.IPMode == "deny" {
		list, err := waf.NormalizeList(cfg.IPList, true)
		if err != nil {
			return err
		}
		if err := waf.CheckSelfLock(requester, list, waf.LoadGlobal(s.st).Allow); err != nil {
			return err
		}
	}
	if cfg.WAF == nil || cfg.WAF.Geo.Mode == "off" || cfg.WAF.Geo.Mode == "" {
		return nil
	}
	g := *cfg.WAF
	if err := g.Validate(); err != nil {
		return err
	}
	if cc, _ := s.lookupNodeGeo(requester); cc != "" && !wafCountryAllowed(g.Geo, cc) {
		return fmt.Errorf("this rule would block your own country (%s); change the mode or add it to the list", cc)
	}
	cache := s.wm.WAFCountryCache()
	if missing := waf.StaleCountries(cache, g.Geo.Countries, time.Now()); len(missing) > 0 {
		_, failed := s.refreshCountries(ctx, missing)
		for _, f := range failed {
			if _, lerr := cache.Load(f.Country); lerr != nil { // stale data is fine, no data is not
				return fmt.Errorf("cannot fetch country CIDR data for %s: %s", f.Country, f.Error)
			}
		}
	}
	return nil
}

func wafCountryAllowed(g waf.GeoRule, cc string) bool {
	in := false
	for _, c := range g.Countries {
		if c == cc {
			in = true
			break
		}
	}
	switch g.Mode {
	case "block":
		return !in
	case "allow":
		return in
	}
	return true
}

// ---------------------------------------------------------------- background maintenance

func (s *Server) startWAFJanitor() {
	if s == nil || s.pruneStop == nil || testing.Testing() {
		return
	}
	if _, loaded := wafJanitors.LoadOrStore(s, struct{}{}); loaded {
		return
	}
	go func() {
		defer wafJanitors.Delete(s)
		first := time.NewTimer(25 * time.Second)
		defer first.Stop()
		select {
		case <-s.pruneStop:
			return
		case <-first.C:
			s.wm.EnsureWAFSnippet()
		}
		tick := time.NewTicker(time.Minute)
		defer tick.Stop()
		lastGeo := time.Now()
		for {
			select {
			case <-s.pruneStop:
				return
			case now := <-tick.C:
				s.wafMaintain(now, now.Sub(lastGeo) > 6*time.Hour)
				if now.Sub(lastGeo) > 6*time.Hour {
					lastGeo = now
				}
			}
		}
	}()
}

// wafMaintain drops expired manual bans (re-rendering Nginx when something changed) and, when refreshGeo is set,
// refreshes stale country lists that are cached on this node.
func (s *Server) wafMaintain(now time.Time, refreshGeo bool) {
	wafMu.Lock()
	defer wafMu.Unlock()
	changed := false
	all := waf.LoadManual(s.st)
	if active := waf.ActiveManual(all, now); len(active) != len(all) {
		if waf.SaveManual(s.st, active) == nil {
			changed = true
		}
	}
	if refreshGeo {
		cache := s.wm.WAFCountryCache()
		var codes []string
		for _, c := range cache.Status() {
			codes = append(codes, c.Country)
		}
		if stale := waf.StaleCountries(cache, codes, now); len(stale) > 0 {
			if ok, _ := s.refreshCountries(context.Background(), stale); len(ok) > 0 {
				changed = true
			}
		}
	}
	if changed {
		_, _ = s.wm.ApplyWAFGlobal("system")
	}
}
