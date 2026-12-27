package iac

import (
	"encoding/json"
	"fmt"
	"time"

	"panel/internal/store"
)

// Bundle is a declarative, secret-redacted snapshot of Panel configuration.
type Bundle struct {
	Version    string           `json:"version" yaml:"version"`
	ExportedAt string           `json:"exported_at" yaml:"exported_at"`
	Nodes      []NodeAssetSpec  `json:"nodes" yaml:"nodes"`
	AlertRules []AlertRuleSpec  `json:"alert_rules" yaml:"alert_rules"`
	Domains    []DomainSpec     `json:"domain_monitors" yaml:"domain_monitors"`
	Automation []AutomationSpec `json:"automation_rules" yaml:"automation_rules"`
	Playbooks  []PlaybookSpec   `json:"ai_playbooks" yaml:"ai_playbooks"`
}

type NodeAssetSpec struct {
	Name            string  `json:"name"`
	NodeGroup       string  `json:"node_group,omitempty"`
	Provider        string  `json:"provider,omitempty"`
	BillingCycle    string  `json:"billing_cycle,omitempty"`
	RenewPrice      float64 `json:"renew_price,omitempty"`
	Currency        string  `json:"currency,omitempty"`
	TrafficLimitGB  float64 `json:"traffic_limit_gb,omitempty"`
	TrafficResetDay int     `json:"traffic_reset_day,omitempty"`
}

type AlertRuleSpec struct {
	NodeID      string  `json:"node_id"`
	MetricType  string  `json:"metric_type"`
	Threshold   float64 `json:"threshold"`
	DurationSec int     `json:"duration_sec"`
	CooldownSec int     `json:"cooldown_sec"`
	Enabled     bool    `json:"enabled"`
}

type DomainSpec struct {
	Domain   string `json:"domain"`
	WarnDays int    `json:"warn_days"`
	Enabled  bool   `json:"enabled"`
}

type AutomationSpec struct {
	Name          string         `json:"name"`
	NodeID        string         `json:"node_id"`
	TriggerType   string         `json:"trigger_type"`
	TriggerConfig map[string]any `json:"trigger_config"`
	ActionType    string         `json:"action_type"`
	ActionConfig  map[string]any `json:"action_config"`
	CooldownSec   int            `json:"cooldown_sec"`
	Enabled       bool           `json:"enabled"`
}

type PlaybookSpec struct {
	Name           string `json:"name"`
	Description    string `json:"description,omitempty"`
	Scope          string `json:"scope"`
	PromptTemplate string `json:"prompt_template"`
	Enabled        bool   `json:"enabled"`
}

// DiffItem describes one change planned or executed by Apply.
type DiffItem struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Action string `json:"action"` // create | update | unchanged
}

// Export builds a secret-free declarative Bundle from SQLite.
func Export(st *store.Store) (Bundle, error) {
	b := Bundle{
		Version:    "1.1",
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		Nodes:      []NodeAssetSpec{},
		AlertRules: []AlertRuleSpec{},
		Domains:    []DomainSpec{},
		Automation: []AutomationSpec{},
		Playbooks:  []PlaybookSpec{},
	}
	if rows, err := st.DB.Query(`SELECT name, node_group, provider, billing_cycle, renew_price, currency, traffic_limit_gb, traffic_reset_day FROM nodes ORDER BY name ASC`); err == nil {
		for rows.Next() {
			var n NodeAssetSpec
			if rows.Scan(&n.Name, &n.NodeGroup, &n.Provider, &n.BillingCycle, &n.RenewPrice, &n.Currency, &n.TrafficLimitGB, &n.TrafficResetDay) == nil {
				b.Nodes = append(b.Nodes, n)
			}
		}
		_ = rows.Close()
	}
	if rows, err := st.DB.Query(`SELECT node_id, metric_type, threshold, duration_sec, cooldown_sec, enabled FROM alert_rules`); err == nil {
		for rows.Next() {
			var a AlertRuleSpec
			var en int
			if rows.Scan(&a.NodeID, &a.MetricType, &a.Threshold, &a.DurationSec, &a.CooldownSec, &en) == nil {
				a.Enabled = en == 1
				b.AlertRules = append(b.AlertRules, a)
			}
		}
		_ = rows.Close()
	}
	if rows, err := st.DB.Query(`SELECT domain, warn_days, enabled FROM domain_monitors ORDER BY domain ASC`); err == nil {
		for rows.Next() {
			var d DomainSpec
			var en int
			if rows.Scan(&d.Domain, &d.WarnDays, &en) == nil {
				d.Enabled = en == 1
				b.Domains = append(b.Domains, d)
			}
		}
		_ = rows.Close()
	}
	if rows, err := st.DB.Query(`SELECT name, node_id, trigger_type, trigger_config_json, action_type, action_config_json, cooldown_sec, enabled FROM automation_rules ORDER BY name ASC`); err == nil {
		for rows.Next() {
			var a AutomationSpec
			var tc, ac string
			var en int
			if rows.Scan(&a.Name, &a.NodeID, &a.TriggerType, &tc, &a.ActionType, &ac, &a.CooldownSec, &en) == nil {
				a.Enabled = en == 1
				_ = json.Unmarshal([]byte(tc), &a.TriggerConfig)
				_ = json.Unmarshal([]byte(ac), &a.ActionConfig)
				b.Automation = append(b.Automation, a)
			}
		}
		_ = rows.Close()
	}
	if rows, err := st.DB.Query(`SELECT name, description, scope, prompt_template, enabled FROM ai_playbooks ORDER BY name ASC`); err == nil {
		for rows.Next() {
			var p PlaybookSpec
			var en int
			if rows.Scan(&p.Name, &p.Description, &p.Scope, &p.PromptTemplate, &en) == nil {
				p.Enabled = en == 1
				b.Playbooks = append(b.Playbooks, p)
			}
		}
		_ = rows.Close()
	}
	return b, nil
}

// Apply reconciles a Bundle into SQLite; when dryRun is true it only returns the diff.
func Apply(st *store.Store, b Bundle, dryRun bool) ([]DiffItem, error) {
	diffs := make([]DiffItem, 0)
	now := time.Now().Unix()

	for _, n := range b.Nodes {
		var id string
		if err := st.DB.QueryRow(`SELECT id FROM nodes WHERE name=?`, n.Name).Scan(&id); err != nil {
			continue
		}
		diffs = append(diffs, DiffItem{Kind: "node_asset", Name: n.Name, Action: "update"})
		if !dryRun {
			_, _ = st.DB.Exec(`UPDATE nodes SET node_group=?, provider=?, billing_cycle=?, renew_price=?, currency=?, traffic_limit_gb=?, traffic_reset_day=?, updated_at=? WHERE id=?`,
				n.NodeGroup, n.Provider, n.BillingCycle, n.RenewPrice, n.Currency, n.TrafficLimitGB, n.TrafficResetDay, now, id)
		}
	}

	for _, d := range b.Domains {
		var existing string
		err := st.DB.QueryRow(`SELECT id FROM domain_monitors WHERE domain=?`, d.Domain).Scan(&existing)
		act := "create"
		if err == nil {
			act = "update"
		}
		diffs = append(diffs, DiffItem{Kind: "domain_monitor", Name: d.Domain, Action: act})
		if !dryRun {
			en := 0
			if d.Enabled {
				en = 1
			}
			_, _ = st.DB.Exec(`INSERT INTO domain_monitors(id, domain, warn_days, enabled, created_at, updated_at) VALUES (?,?,?,?,?,?)
				ON CONFLICT(domain) DO UPDATE SET warn_days=excluded.warn_days, enabled=excluded.enabled, updated_at=excluded.updated_at`,
				fmt.Sprintf("dom_iac_%d_%s", now, sanitizeID(d.Domain)), d.Domain, d.WarnDays, en, now, now)
		}
	}

	for _, p := range b.Playbooks {
		var existing string
		err := st.DB.QueryRow(`SELECT id FROM ai_playbooks WHERE name=?`, p.Name).Scan(&existing)
		act := "create"
		if err == nil {
			act = "update"
		}
		diffs = append(diffs, DiffItem{Kind: "ai_playbook", Name: p.Name, Action: act})
		if !dryRun {
			en := 0
			if p.Enabled {
				en = 1
			}
			if existing != "" {
				_, _ = st.DB.Exec(`UPDATE ai_playbooks SET description=?, scope=?, prompt_template=?, enabled=?, updated_at=? WHERE id=?`,
					p.Description, p.Scope, p.PromptTemplate, en, now, existing)
			} else {
				_, _ = st.DB.Exec(`INSERT INTO ai_playbooks(id, name, description, scope, prompt_template, checks_json, schedule, enabled, created_at, updated_at) VALUES (?,?,?,?,?, '[]', '', ?, ?, ?)`,
					fmt.Sprintf("pb_iac_%d_%s", now, sanitizeID(p.Name)), p.Name, p.Description, p.Scope, p.PromptTemplate, en, now, now)
			}
		}
	}

	return diffs, nil
}

func sanitizeID(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s) && i < 16; i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			out = append(out, c)
		} else {
			out = append(out, '_')
		}
	}
	return string(out)
}
