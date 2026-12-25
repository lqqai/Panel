package cloudflare

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// RuleSource provides panel-side rules that can be synchronised to Cloudflare.
//
// Other panel subsystems (e.g. the local WAF: IP blacklist, country block, rate limits) can expose their
// rules to the Cloudflare integration by calling RegisterRuleSource from an init function or during server
// start-up. Each returned Rule needs a stable Ref (use the ManagedRefPrefix), Action, Expression,
// Description and Enabled; Ref is how later syncs recognise the rule again.
type RuleSource interface {
	// Name is the unique machine name, e.g. "panel_ip_blacklist".
	Name() string
	// Label is a short human-readable title.
	Label() string
	// Rules returns the current syncable rule set.
	Rules(ctx context.Context) ([]Rule, error)
}

var (
	srcMu   sync.RWMutex
	sources = map[string]RuleSource{}
)

// RegisterRuleSource registers (or replaces) a rule source.
func RegisterRuleSource(s RuleSource) {
	if s == nil || s.Name() == "" {
		return
	}
	srcMu.Lock()
	sources[s.Name()] = s
	srcMu.Unlock()
}

// UnregisterRuleSource removes a rule source (mainly for tests).
func UnregisterRuleSource(name string) {
	srcMu.Lock()
	delete(sources, name)
	srcMu.Unlock()
}

// RuleSources returns the registered sources sorted by name.
func RuleSources() []RuleSource {
	srcMu.RLock()
	defer srcMu.RUnlock()
	out := make([]RuleSource, 0, len(sources))
	for _, s := range sources {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name() < out[j].Name() })
	return out
}

// GetRuleSource looks up a registered source.
func GetRuleSource(name string) (RuleSource, bool) {
	srcMu.RLock()
	defer srcMu.RUnlock()
	s, ok := sources[name]
	return s, ok
}

// FuncSource adapts plain functions to RuleSource.
type FuncSource struct {
	SourceName  string
	SourceLabel string
	Fn          func(ctx context.Context) ([]Rule, error)
}

// Name implements RuleSource.
func (f FuncSource) Name() string { return f.SourceName }

// Label implements RuleSource.
func (f FuncSource) Label() string {
	if f.SourceLabel != "" {
		return f.SourceLabel
	}
	return f.SourceName
}

// Rules implements RuleSource.
func (f FuncSource) Rules(ctx context.Context) ([]Rule, error) { return f.Fn(ctx) }

func sanitizeRefPart(s string) string {
	b := []byte(strings.ToLower(s))
	for i, ch := range b {
		if !(ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '_') {
			b[i] = '_'
		}
	}
	return string(b)
}

// SourceRefPrefix is the ref prefix owned by one rule source ("panel_<name>_").
func SourceRefPrefix(name string) string { return ManagedRefPrefix + sanitizeRefPart(name) + "_" }

// ScopeSourceRules forces every rule ref of a source below SourceRefPrefix(name) so that a later prune
// can be limited to exactly the rules the source owns. Rules without a ref get a positional one.
func ScopeSourceRules(name string, rules []Rule) []Rule {
	prefix := SourceRefPrefix(name)
	out := make([]Rule, len(rules))
	for i, r := range rules {
		ref := r.Ref
		if !strings.HasPrefix(ref, prefix) {
			ref = strings.TrimPrefix(ref, ManagedRefPrefix)
			if ref == "" {
				ref = fmt.Sprintf("%d", i+1)
			}
			ref = prefix + sanitizeRefPart(ref)
		}
		r.Ref = ref
		out[i] = r
	}
	return out
}
