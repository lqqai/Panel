package cloudflare

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

// Rulesets phases supported by the panel.
const (
	PhaseFirewallCustom = "http_request_firewall_custom"
	PhaseRateLimit      = "http_ratelimit"
)

// ManagedRefPrefix marks rules owned by the panel. Only such rules are ever deleted by a sync.
const ManagedRefPrefix = "panel_"

// ValidPhase reports whether phase is one of the supported phases.
func ValidPhase(p string) bool { return p == PhaseFirewallCustom || p == PhaseRateLimit }

// Allowed custom-rule actions.
var allowedActions = map[string]bool{"block": true, "challenge": true, "js_challenge": true, "managed_challenge": true}

// ValidAction reports whether the action is supported for panel-managed rules.
func ValidAction(a string) bool { return allowedActions[a] }

// Rule is a Cloudflare ruleset rule (custom firewall rule model).
type Rule struct {
	ID               string          `json:"id,omitempty"`
	Ref              string          `json:"ref,omitempty"`
	Action           string          `json:"action"`
	Expression       string          `json:"expression"`
	Description      string          `json:"description"`
	Enabled          bool            `json:"enabled"`
	ActionParameters json.RawMessage `json:"action_parameters,omitempty"`
	RateLimit        json.RawMessage `json:"ratelimit,omitempty"`
	LastUpdated      string          `json:"last_updated,omitempty"`
}

// UnmarshalJSON defaults `enabled` to true when Cloudflare omits it.
func (r *Rule) UnmarshalJSON(b []byte) error {
	type alias Rule
	aux := struct {
		*alias
		Enabled *bool `json:"enabled"`
	}{alias: (*alias)(r)}
	if err := json.Unmarshal(b, &aux); err != nil {
		return err
	}
	r.Enabled = aux.Enabled == nil || *aux.Enabled
	return nil
}

// Ruleset is a Cloudflare ruleset with its rules.
type Ruleset struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Phase       string `json:"phase"`
	Kind        string `json:"kind"`
	Description string `json:"description,omitempty"`
	Version     string `json:"version,omitempty"`
	LastUpdated string `json:"last_updated,omitempty"`
	Rules       []Rule `json:"rules"`
}

// ValidateRule checks a panel-authored rule.
func ValidateRule(r Rule) error {
	if !ValidAction(r.Action) {
		return fmt.Errorf("action must be one of block, challenge, js_challenge, managed_challenge (got %q)", r.Action)
	}
	e := strings.TrimSpace(r.Expression)
	if e == "" {
		return errors.New("expression is required")
	}
	if len(e) > 4096 {
		return errors.New("expression is longer than 4096 characters")
	}
	if len([]rune(r.Description)) > 500 {
		return errors.New("description is longer than 500 characters")
	}
	return nil
}

func (c *Client) rulesetsPath(zoneID string) (string, error) {
	if err := validID(zoneID); err != nil {
		return "", fmt.Errorf("invalid zone id: %w", err)
	}
	return "/zones/" + url.PathEscape(zoneID) + "/rulesets", nil
}

// GetEntrypoint returns the zone's entrypoint ruleset for a phase, or (nil, nil) when none exists yet.
func (c *Client) GetEntrypoint(ctx context.Context, zoneID, phase string) (*Ruleset, error) {
	if !ValidPhase(phase) {
		return nil, fmt.Errorf("unsupported phase %q", phase)
	}
	base, err := c.rulesetsPath(zoneID)
	if err != nil {
		return nil, err
	}
	var rs Ruleset
	if _, err := c.do(ctx, http.MethodGet, base+"/phases/"+phase+"/entrypoint", nil, nil, &rs); err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &rs, nil
}

// ListRules returns the rules of the zone's phase entrypoint (empty when none exist).
func (c *Client) ListRules(ctx context.Context, zoneID, phase string) (*Ruleset, error) {
	rs, err := c.GetEntrypoint(ctx, zoneID, phase)
	if err != nil {
		return nil, err
	}
	if rs == nil {
		return &Ruleset{Phase: phase, Kind: "zone", Rules: []Rule{}}, nil
	}
	if rs.Rules == nil {
		rs.Rules = []Rule{}
	}
	return rs, nil
}

// CreateRule appends a rule, creating the entrypoint ruleset when needed. The created rule is returned.
func (c *Client) CreateRule(ctx context.Context, zoneID, phase string, rule Rule) (Rule, error) {
	if err := ValidateRule(rule); err != nil {
		return Rule{}, err
	}
	rule.ID, rule.LastUpdated = "", ""
	if rule.Ref == "" {
		rule.Ref = ManagedRefPrefix + randomRef()
	}
	base, err := c.rulesetsPath(zoneID)
	if err != nil {
		return Rule{}, err
	}
	rs, err := c.GetEntrypoint(ctx, zoneID, phase)
	if err != nil {
		return Rule{}, err
	}
	var out Ruleset
	if rs == nil {
		body := map[string]any{"name": "panel " + phase, "kind": "zone", "phase": phase, "rules": []Rule{rule}}
		_, err = c.do(ctx, http.MethodPut, base+"/phases/"+phase+"/entrypoint", nil, body, &out)
	} else {
		_, err = c.do(ctx, http.MethodPost, base+"/"+url.PathEscape(rs.ID)+"/rules", nil, rule, &out)
	}
	if err != nil {
		return Rule{}, err
	}
	for _, r := range out.Rules {
		if r.Ref == rule.Ref {
			return r, nil
		}
	}
	if n := len(out.Rules); n > 0 {
		return out.Rules[n-1], nil
	}
	return rule, nil
}

// UpdateRule replaces one rule (PATCH with the full rule body).
func (c *Client) UpdateRule(ctx context.Context, zoneID, phase, ruleID string, rule Rule) (Rule, error) {
	if err := ValidateRule(rule); err != nil {
		return Rule{}, err
	}
	if err := validID(ruleID); err != nil {
		return Rule{}, err
	}
	rs, err := c.GetEntrypoint(ctx, zoneID, phase)
	if err != nil {
		return Rule{}, err
	}
	if rs == nil {
		return Rule{}, &APIError{Status: http.StatusNotFound, Errors: []APIErrorItem{{Message: "no ruleset for this phase"}}, Method: http.MethodPatch, Path: phase}
	}
	base, _ := c.rulesetsPath(zoneID)
	rule.ID, rule.LastUpdated = "", ""
	var out Ruleset
	if _, err := c.do(ctx, http.MethodPatch, base+"/"+url.PathEscape(rs.ID)+"/rules/"+url.PathEscape(ruleID), nil, rule, &out); err != nil {
		return Rule{}, err
	}
	for _, r := range out.Rules {
		if r.ID == ruleID {
			return r, nil
		}
	}
	rule.ID = ruleID
	return rule, nil
}

// DeleteRule removes one rule.
func (c *Client) DeleteRule(ctx context.Context, zoneID, phase, ruleID string) error {
	if err := validID(ruleID); err != nil {
		return err
	}
	rs, err := c.GetEntrypoint(ctx, zoneID, phase)
	if err != nil {
		return err
	}
	if rs == nil {
		return nil
	}
	base, _ := c.rulesetsPath(zoneID)
	_, err = c.do(ctx, http.MethodDelete, base+"/"+url.PathEscape(rs.ID)+"/rules/"+url.PathEscape(ruleID), nil, nil, nil)
	return err
}

func randomRef() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ---- expression builders ----

// maxExprLen keeps generated expressions comfortably below Cloudflare's 4096 limit.
const maxExprLen = 3500

func normalizeIPEntry(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errors.New("empty entry")
	}
	if strings.Contains(s, "/") {
		_, n, err := net.ParseCIDR(s)
		if err != nil {
			return "", fmt.Errorf("invalid CIDR %q", s)
		}
		return n.String(), nil
	}
	ip := net.ParseIP(s)
	if ip == nil {
		return "", fmt.Errorf("invalid IP %q", s)
	}
	return ip.String(), nil
}

// BuildIPExpressions turns IP/CIDR entries into one or more `ip.src in {...}` expressions
// (split so that each stays below the expression length limit). Entries are de-duplicated and sorted.
func BuildIPExpressions(entries []string) ([]string, error) {
	seen := map[string]bool{}
	list := make([]string, 0, len(entries))
	for _, e := range entries {
		n, err := normalizeIPEntry(e)
		if err != nil {
			return nil, err
		}
		if !seen[n] {
			seen[n] = true
			list = append(list, n)
		}
	}
	sort.Strings(list)
	var out []string
	var cur []string
	size := 0
	flush := func() {
		if len(cur) > 0 {
			out = append(out, "ip.src in {"+strings.Join(cur, " ")+"}")
			cur, size = nil, 0
		}
	}
	for _, e := range list {
		if size+len(e)+1 > maxExprLen {
			flush()
		}
		cur = append(cur, e)
		size += len(e) + 1
	}
	flush()
	return out, nil
}

// BuildCountryExpression builds `ip.src.country in {"CN" "RU"}` from ISO 3166-1 alpha-2 codes.
func BuildCountryExpression(codes []string) (string, error) {
	seen := map[string]bool{}
	var list []string
	for _, c := range codes {
		c = strings.ToUpper(strings.TrimSpace(c))
		if len(c) != 2 || c[0] < 'A' || c[0] > 'Z' || c[1] < 'A' || c[1] > 'Z' {
			return "", fmt.Errorf("invalid country code %q", c)
		}
		if !seen[c] {
			seen[c] = true
			list = append(list, `"`+c+`"`)
		}
	}
	if len(list) == 0 {
		return "", errors.New("no country codes")
	}
	sort.Strings(list)
	return "ip.src.country in {" + strings.Join(list, " ") + "}", nil
}

// ---- diff / sync plan ----

// Change operations.
const (
	OpCreate = "create"
	OpUpdate = "update"
	OpDelete = "delete"
	OpNoop   = "noop"
)

// RuleChange is one planned action.
type RuleChange struct {
	Op      string   `json:"op"`
	Desired *Rule    `json:"desired,omitempty"`
	Remote  *Rule    `json:"remote,omitempty"`
	Fields  []string `json:"fields,omitempty"` // changed fields for updates
}

// PlanSummary counts changes per operation.
type PlanSummary struct {
	Create    int `json:"create"`
	Update    int `json:"update"`
	Delete    int `json:"delete"`
	Unchanged int `json:"unchanged"`
}

// Plan is a previewable synchronisation plan.
type Plan struct {
	Changes []RuleChange `json:"changes"`
	Summary PlanSummary  `json:"summary"`
	Hash    string       `json:"hash"`
}

// HasChanges reports whether applying the plan would modify the zone.
func (p Plan) HasChanges() bool { return p.Summary.Create+p.Summary.Update+p.Summary.Delete > 0 }

// DiffOptions controls DiffRules.
type DiffOptions struct {
	// Prune deletes panel-managed remote rules (ref prefix "panel_") that are not desired any more.
	Prune bool
	// PrunePrefixes, when non-empty, limits pruning to managed rules whose ref starts with one of the
	// prefixes (so syncing one rule source never deletes rules owned by another source).
	PrunePrefixes []string
}

func (o DiffOptions) prunable(ref string) bool {
	if !strings.HasPrefix(ref, ManagedRefPrefix) {
		return false
	}
	if len(o.PrunePrefixes) == 0 {
		return true
	}
	for _, p := range o.PrunePrefixes {
		if strings.HasPrefix(ref, p) {
			return true
		}
	}
	return false
}

func normExpr(s string) string { return strings.Join(strings.Fields(s), " ") }

func canonJSON(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw)
	}
	b, _ := json.Marshal(v) // map keys are sorted by encoding/json
	return string(b)
}

func diffFields(d, r Rule) []string {
	var f []string
	if d.Action != r.Action {
		f = append(f, "action")
	}
	if normExpr(d.Expression) != normExpr(r.Expression) {
		f = append(f, "expression")
	}
	if d.Description != r.Description {
		f = append(f, "description")
	}
	if d.Enabled != r.Enabled {
		f = append(f, "enabled")
	}
	if canonJSON(d.ActionParameters) != canonJSON(r.ActionParameters) {
		f = append(f, "action_parameters")
	}
	if canonJSON(d.RateLimit) != canonJSON(r.RateLimit) {
		f = append(f, "ratelimit")
	}
	return f
}

// DiffRules compares desired (panel-side) rules with the rules currently on Cloudflare.
// Matching is by Ref first, then by identical description. Unmanaged remote rules are never deleted.
func DiffRules(desired, remote []Rule, opts DiffOptions) Plan {
	usedRemote := make([]bool, len(remote))
	byRef := map[string]int{}
	for i, r := range remote {
		if r.Ref != "" {
			byRef[r.Ref] = i
		}
	}
	match := make([]int, len(desired))
	for i := range match {
		match[i] = -1
	}
	for i, d := range desired {
		if d.Ref == "" {
			continue
		}
		if j, ok := byRef[d.Ref]; ok && !usedRemote[j] {
			match[i], usedRemote[j] = j, true
		}
	}
	for i, d := range desired {
		if match[i] >= 0 || d.Description == "" {
			continue
		}
		for j, r := range remote {
			if !usedRemote[j] && r.Description == d.Description && !strings.HasPrefix(r.Ref, ManagedRefPrefix) {
				match[i], usedRemote[j] = j, true
				break
			}
		}
	}
	var plan Plan
	for i := range desired {
		d := desired[i]
		if match[i] < 0 {
			plan.Changes = append(plan.Changes, RuleChange{Op: OpCreate, Desired: &d})
			plan.Summary.Create++
			continue
		}
		r := remote[match[i]]
		if f := diffFields(d, r); len(f) > 0 {
			plan.Changes = append(plan.Changes, RuleChange{Op: OpUpdate, Desired: &d, Remote: &r, Fields: f})
			plan.Summary.Update++
		} else {
			plan.Changes = append(plan.Changes, RuleChange{Op: OpNoop, Desired: &d, Remote: &r})
			plan.Summary.Unchanged++
		}
	}
	if opts.Prune {
		for j := range remote {
			r := remote[j]
			if !usedRemote[j] && opts.prunable(r.Ref) {
				plan.Changes = append(plan.Changes, RuleChange{Op: OpDelete, Remote: &r})
				plan.Summary.Delete++
			}
		}
	}
	plan.Hash = planHash(plan)
	return plan
}

func planHash(p Plan) string {
	type item struct {
		Op      string `json:"op"`
		Ref     string `json:"ref"`
		RemoteI string `json:"rid"`
		Action  string `json:"a"`
		Expr    string `json:"e"`
		Desc    string `json:"d"`
		Enabled bool   `json:"en"`
	}
	var items []item
	for _, c := range p.Changes {
		if c.Op == OpNoop {
			continue
		}
		it := item{Op: c.Op}
		if c.Desired != nil {
			it.Ref, it.Action, it.Expr, it.Desc, it.Enabled = c.Desired.Ref, c.Desired.Action, normExpr(c.Desired.Expression), c.Desired.Description, c.Desired.Enabled
		}
		if c.Remote != nil {
			it.RemoteI = c.Remote.ID
		}
		items = append(items, it)
	}
	b, _ := json.Marshal(items)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:32]
}

// ApplyResult is the outcome of one applied change.
type ApplyResult struct {
	Op    string `json:"op"`
	Ref   string `json:"ref,omitempty"`
	ID    string `json:"id,omitempty"`
	Error string `json:"error,omitempty"`
}

// ApplyPlan executes the plan against a zone phase and stops at the first failing change.
func (c *Client) ApplyPlan(ctx context.Context, zoneID, phase string, plan Plan) ([]ApplyResult, error) {
	var res []ApplyResult
	for _, ch := range plan.Changes {
		switch ch.Op {
		case OpNoop:
			continue
		case OpCreate:
			r, err := c.CreateRule(ctx, zoneID, phase, *ch.Desired)
			if err != nil {
				res = append(res, ApplyResult{Op: ch.Op, Ref: ch.Desired.Ref, Error: err.Error()})
				return res, err
			}
			res = append(res, ApplyResult{Op: ch.Op, Ref: r.Ref, ID: r.ID})
		case OpUpdate:
			d := *ch.Desired
			if d.Ref == "" {
				d.Ref = ch.Remote.Ref
			}
			r, err := c.UpdateRule(ctx, zoneID, phase, ch.Remote.ID, d)
			if err != nil {
				res = append(res, ApplyResult{Op: ch.Op, Ref: d.Ref, ID: ch.Remote.ID, Error: err.Error()})
				return res, err
			}
			res = append(res, ApplyResult{Op: ch.Op, Ref: r.Ref, ID: r.ID})
		case OpDelete:
			if err := c.DeleteRule(ctx, zoneID, phase, ch.Remote.ID); err != nil {
				res = append(res, ApplyResult{Op: ch.Op, Ref: ch.Remote.Ref, ID: ch.Remote.ID, Error: err.Error()})
				return res, err
			}
			res = append(res, ApplyResult{Op: ch.Op, Ref: ch.Remote.Ref, ID: ch.Remote.ID})
		}
	}
	return res, nil
}
