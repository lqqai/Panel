package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"panel/internal/agentcore/waf"
	"panel/internal/auth"
	"panel/internal/server/cloudflare"
)

const cfSourceLocal = "local"
const cfSourceIPBlacklist = "ip_blacklist"
const cfSourceWAF = "panel_waf"

type cfSourceInfo struct {
	Name      string            `json:"name"`
	Label     string            `json:"label"`
	RefPrefix string            `json:"ref_prefix"`
	Rules     []cloudflare.Rule `json:"rules"`
	Error     string            `json:"error,omitempty"`
	Builtin   bool              `json:"builtin"`
}

// cfSourceRules resolves a rule source by name and returns its refs scoped below the source prefix.
// Built-in sources: "local" (rules maintained in the Cloudflare tab) and "ip_blacklist" (panel IP bans).
// Other modules (e.g. the local WAF) can plug in through cloudflare.RegisterRuleSource.
func (s *Server) cfSourceRules(ctx context.Context, name string) (label string, rules []cloudflare.Rule, err error) {
	switch name {
	case cfSourceLocal:
		locals, lerr := cloudflare.ListLocalRules(s.st)
		if lerr != nil {
			return "", nil, lerr
		}
		for _, l := range locals {
			rules = append(rules, l.ToRule())
		}
		return "Cloudflare rules (this panel)", cloudflare.ScopeSourceRules(name, rules), nil
	case cfSourceIPBlacklist:
		list, lerr := s.authSvc.ListBlacklist()
		if lerr != nil {
			return "", nil, lerr
		}
		var ips []string
		for _, b := range list {
			if b.Active {
				ips = append(ips, b.IP)
			}
		}
		valid := ips[:0]
		for _, ip := range ips {
			if _, e := cloudflare.BuildIPExpressions([]string{ip}); e == nil {
				valid = append(valid, ip)
			}
		}
		exprs, berr := cloudflare.BuildIPExpressions(valid)
		if berr != nil {
			return "", nil, berr
		}
		for i, e := range exprs {
			rules = append(rules, cloudflare.Rule{
				Ref: fmt.Sprintf("%s%d", cloudflare.SourceRefPrefix(name), i+1), Action: "block", Expression: e, Enabled: true,
				Description: fmt.Sprintf("[panel] IP blacklist (%d/%d)", i+1, len(exprs)),
			})
		}
		return "Panel IP blacklist", rules, nil
	case cfSourceWAF:
		global := waf.LoadGlobal(s.st)
		validDeny := make([]string, 0, len(global.Deny))
		for _, ip := range global.Deny {
			if _, e := cloudflare.BuildIPExpressions([]string{ip}); e == nil {
				validDeny = append(validDeny, ip)
			}
		}
		if len(validDeny) > 0 {
			exprs, berr := cloudflare.BuildIPExpressions(validDeny)
			if berr != nil {
				return "", nil, berr
			}
			for i, e := range exprs {
				rules = append(rules, cloudflare.Rule{
					Ref: fmt.Sprintf("%sip_%d", cloudflare.SourceRefPrefix(name), i+1), Action: "block", Expression: e, Enabled: true,
					Description: fmt.Sprintf("[panel] WAF global deny (%d/%d)", i+1, len(exprs)),
				})
			}
		}
		countrySet := map[string]bool{}
		if s.wm != nil {
			if sites, serr := s.wm.List(); serr == nil {
				for _, site := range sites {
					if !site.Enabled || site.Security.WAF == nil {
						continue
					}
					if site.Security.WAF.Geo.Mode == "block" {
						for _, cc := range site.Security.WAF.Geo.Countries {
							cc = strings.ToUpper(strings.TrimSpace(cc))
							if len(cc) == 2 {
								countrySet[cc] = true
							}
						}
					}
				}
			}
		}
		if len(countrySet) > 0 {
			codes := make([]string, 0, len(countrySet))
			for cc := range countrySet {
				codes = append(codes, cc)
			}
			if expr, cerr := cloudflare.BuildCountryExpression(codes); cerr == nil {
				rules = append(rules, cloudflare.Rule{
					Ref: cloudflare.SourceRefPrefix(name) + "geo_block", Action: "block", Expression: expr, Enabled: true,
					Description: "[panel] WAF blocked countries",
				})
			}
		}
		return "Panel WAF (Global IP & Geo)", rules, nil
	}
	src, ok := cloudflare.GetRuleSource(name)
	if !ok {
		return "", nil, fmt.Errorf("unknown rule source %q", name)
	}
	rs, rerr := src.Rules(ctx)
	if rerr != nil {
		return "", nil, rerr
	}
	return src.Label(), cloudflare.ScopeSourceRules(name, rs), nil
}

func (s *Server) cfSourceNames() []string {
	names := []string{cfSourceLocal, cfSourceIPBlacklist, cfSourceWAF}
	for _, src := range cloudflare.RuleSources() {
		names = append(names, src.Name())
	}
	return names
}

func (s *Server) handleCFWAFSources(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := cfCtx(r)
	defer cancel()
	out := []cfSourceInfo{}
	for _, name := range s.cfSourceNames() {
		info := cfSourceInfo{Name: name, RefPrefix: cloudflare.SourceRefPrefix(name), Builtin: name == cfSourceLocal || name == cfSourceIPBlacklist || name == cfSourceWAF, Rules: []cloudflare.Rule{}}
		label, rules, err := s.cfSourceRules(ctx, name)
		info.Label = label
		if info.Label == "" {
			info.Label = name
		}
		if err != nil {
			info.Error = err.Error()
		} else if rules != nil {
			info.Rules = rules
		}
		out = append(out, info)
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

// ---- local rule model ----

func (s *Server) handleCFListLocalRules(w http.ResponseWriter, r *http.Request) {
	list, err := cloudflare.ListLocalRules(s.st)
	if err != nil {
		cfFail(w, err)
		return
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleCFSaveLocalRule(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	var l cloudflare.LocalRule
	if err := decodeBody(r, &l); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	l.ID = r.PathValue("rid") // empty on POST
	saved, err := cloudflare.SaveLocalRule(s.st, l)
	if err != nil {
		cfFail(w, err)
		return
	}
	cfAudit(r, map[string]any{"rule": saved.ID, "action": saved.Action, "enabled": saved.Enabled})
	auth.WriteJSON(w, 200, 0, saved, "ok")
}

func (s *Server) handleCFDeleteLocalRule(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	if err := cloudflare.DeleteLocalRule(s.st, r.PathValue("rid")); err != nil {
		cfFail(w, err)
		return
	}
	cfAudit(r, map[string]any{"rule": r.PathValue("rid")})
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

// ---- remote rules ----

func cfPhase(r *http.Request) (string, error) {
	p := strings.TrimSpace(r.URL.Query().Get("phase"))
	if p == "" {
		return cloudflare.PhaseFirewallCustom, nil
	}
	if !cloudflare.ValidPhase(p) {
		return "", fmt.Errorf("unsupported phase %q", p)
	}
	return p, nil
}

func (s *Server) handleCFListWAFRules(w http.ResponseWriter, r *http.Request) {
	cl, _, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	phase, err := cfPhase(r)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	ctx, cancel := cfCtx(r)
	defer cancel()
	rs, err := cl.ListRules(ctx, r.PathValue("zid"), phase)
	if err != nil {
		cfFail(w, err)
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"phase": phase, "ruleset_id": rs.ID, "rules": rs.Rules}, "ok")
}

func (s *Server) handleCFCreateWAFRule(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	cl, acc, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	phase, err := cfPhase(r)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	var rule cloudflare.Rule
	if err := decodeBody(r, &rule); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	ctx, cancel := cfCtx(r)
	defer cancel()
	created, err := cl.CreateRule(ctx, r.PathValue("zid"), phase, rule)
	if err != nil {
		cfFail(w, err)
		return
	}
	cfAudit(r, map[string]any{"account": acc.ID, "zone": r.PathValue("zid"), "rule": created.ID, "action": created.Action, "description": created.Description})
	auth.WriteJSON(w, 200, 0, created, "ok")
}

// handleCFUpdateWAFRule merges the supplied fields into the existing rule (so toggling `enabled` is a one-field call).
func (s *Server) handleCFUpdateWAFRule(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	cl, acc, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	phase, err := cfPhase(r)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	var patch struct {
		Action      *string `json:"action"`
		Expression  *string `json:"expression"`
		Description *string `json:"description"`
		Enabled     *bool   `json:"enabled"`
	}
	if err := decodeBody(r, &patch); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	ctx, cancel := cfCtx(r)
	defer cancel()
	zid, rid := r.PathValue("zid"), r.PathValue("rid")
	rs, err := cl.ListRules(ctx, zid, phase)
	if err != nil {
		cfFail(w, err)
		return
	}
	var cur *cloudflare.Rule
	for i := range rs.Rules {
		if rs.Rules[i].ID == rid {
			cur = &rs.Rules[i]
		}
	}
	if cur == nil {
		auth.WriteJSON(w, 404, 40404, nil, "rule not found")
		return
	}
	merged := *cur
	if patch.Action != nil {
		merged.Action = *patch.Action
	}
	if patch.Expression != nil {
		merged.Expression = *patch.Expression
	}
	if patch.Description != nil {
		merged.Description = *patch.Description
	}
	if patch.Enabled != nil {
		merged.Enabled = *patch.Enabled
	}
	updated, err := cl.UpdateRule(ctx, zid, phase, rid, merged)
	if err != nil {
		cfFail(w, err)
		return
	}
	cfAudit(r, map[string]any{"account": acc.ID, "zone": zid, "rule": rid, "enabled": updated.Enabled})
	auth.WriteJSON(w, 200, 0, updated, "ok")
}

func (s *Server) handleCFDeleteWAFRule(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	cl, acc, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	phase, err := cfPhase(r)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	ctx, cancel := cfCtx(r)
	defer cancel()
	if err := cl.DeleteRule(ctx, r.PathValue("zid"), phase, r.PathValue("rid")); err != nil {
		cfFail(w, err)
		return
	}
	cfAudit(r, map[string]any{"account": acc.ID, "zone": r.PathValue("zid"), "rule": r.PathValue("rid")})
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

// ---- diff & sync ----

type cfSyncReq struct {
	Sources  []string `json:"sources"`
	Phase    string   `json:"phase"`
	Prune    bool     `json:"prune"`
	PlanHash string   `json:"plan_hash"`
}

// cfBuildPlan computes the plan for the selected sources against the live zone rules.
func (s *Server) cfBuildPlan(ctx context.Context, cl *cloudflare.Client, zoneID string, req cfSyncReq) (cloudflare.Plan, string, error) {
	phase := req.Phase
	if phase == "" {
		phase = cloudflare.PhaseFirewallCustom
	}
	if !cloudflare.ValidPhase(phase) {
		return cloudflare.Plan{}, phase, fmt.Errorf("unsupported phase %q", phase)
	}
	if len(req.Sources) == 0 {
		return cloudflare.Plan{}, phase, errors.New("select at least one rule source")
	}
	var desired []cloudflare.Rule
	var prefixes []string
	seen := map[string]bool{}
	for _, name := range req.Sources {
		if seen[name] {
			continue
		}
		seen[name] = true
		_, rules, err := s.cfSourceRules(ctx, name)
		if err != nil {
			return cloudflare.Plan{}, phase, fmt.Errorf("source %s: %w", name, err)
		}
		for _, rule := range rules {
			if err := cloudflare.ValidateRule(rule); err != nil {
				return cloudflare.Plan{}, phase, fmt.Errorf("source %s rule %q: %w", name, rule.Description, err)
			}
		}
		desired = append(desired, rules...)
		prefixes = append(prefixes, cloudflare.SourceRefPrefix(name))
	}
	rs, err := cl.ListRules(ctx, zoneID, phase)
	if err != nil {
		return cloudflare.Plan{}, phase, err
	}
	plan := cloudflare.DiffRules(desired, rs.Rules, cloudflare.DiffOptions{Prune: req.Prune, PrunePrefixes: prefixes})
	return plan, phase, nil
}

func (s *Server) handleCFWAFDiff(w http.ResponseWriter, r *http.Request) {
	cl, _, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	var req cfSyncReq
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	ctx, cancel := cfCtx(r)
	defer cancel()
	plan, phase, err := s.cfBuildPlan(ctx, cl, r.PathValue("zid"), req)
	if err != nil {
		cfFail(w, err)
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"phase": phase, "plan": plan}, "ok")
}

func (s *Server) handleCFWAFSync(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	cl, acc, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	var req cfSyncReq
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if strings.TrimSpace(req.PlanHash) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "plan_hash is required: preview the differences first")
		return
	}
	ctx, cancel := cfCtx(r)
	defer cancel()
	zid := r.PathValue("zid")
	plan, phase, err := s.cfBuildPlan(ctx, cl, zid, req)
	if err != nil {
		cfFail(w, err)
		return
	}
	if plan.Hash != req.PlanHash {
		auth.WriteJSON(w, http.StatusConflict, 40901, map[string]any{"plan": plan}, "rules changed since the preview; review the new differences and sync again")
		return
	}
	results, applyErr := cl.ApplyPlan(ctx, zid, phase, plan)
	cfAudit(r, map[string]any{"account": acc.ID, "zone": zid, "phase": phase, "sources": strings.Join(req.Sources, ","), "prune": req.Prune,
		"create": plan.Summary.Create, "update": plan.Summary.Update, "delete": plan.Summary.Delete, "applied": len(results), "failed": applyErr != nil})
	if applyErr != nil {
		cfFail(w, fmt.Errorf("%w (applied %d of %d changes)", applyErr, max(len(results)-1, 0), plan.Summary.Create+plan.Summary.Update+plan.Summary.Delete))
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"phase": phase, "summary": plan.Summary, "results": results}, "ok")
}
