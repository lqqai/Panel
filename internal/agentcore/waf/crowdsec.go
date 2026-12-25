package waf

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

const cscliBin = "cscli"

// CrowdSec talks to cscli through a Runner.
type CrowdSec struct{ R Runner }

// CSDecision is one active CrowdSec decision (ban) reduced to what the panel shows.
type CSDecision struct {
	ID        int64
	Value     string // IP or range
	Scope     string
	Origin    string
	Type      string
	Scenario  string
	Country   string
	CreatedAt int64
	ExpiresAt int64
}

type csDecisionJSON struct {
	ID       int64  `json:"id"`
	Origin   string `json:"origin"`
	Type     string `json:"type"`
	Scope    string `json:"scope"`
	Value    string `json:"value"`
	Duration string `json:"duration"`
	Until    string `json:"until"`
	Scenario string `json:"scenario"`
	// Flat (older cscli) decision rows carry these directly:
	CreatedAt string `json:"created_at"`
	Source    struct {
		Cn string `json:"cn"`
	} `json:"source"`
}

type csAlertJSON struct {
	csDecisionJSON
	Decisions []csDecisionJSON `json:"decisions"`
}

func parseDuration(s string) (time.Duration, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, false
	}
	return d, true
}

func parseCSTime(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Unix()
		}
	}
	return 0
}

// ParseCrowdSecDecisions parses `cscli decisions list -o json` (a list of alerts holding decisions, or the flat
// legacy list; `null` means no decisions). Only IP / Range scoped bans are returned.
func ParseCrowdSecDecisions(out []byte, now time.Time) ([]CSDecision, error) {
	raw := strings.TrimSpace(string(out))
	if raw == "" || raw == "null" {
		return nil, nil
	}
	if i := strings.IndexAny(raw, "[{"); i > 0 { // tolerate log lines before the JSON document
		raw = raw[i:]
	}
	var alerts []csAlertJSON
	if err := json.Unmarshal([]byte(raw), &alerts); err != nil {
		return nil, fmt.Errorf("parse cscli output: %w", err)
	}
	var res []CSDecision
	add := func(d csDecisionJSON, alertCreated string, alertScenario, cn string) {
		scope := strings.ToLower(d.Scope)
		if (scope != "ip" && scope != "range") || d.Value == "" {
			return
		}
		if _, err := NormalizeEntry(d.Value); err != nil {
			return
		}
		cd := CSDecision{ID: d.ID, Value: d.Value, Scope: scope, Origin: d.Origin, Type: d.Type, Scenario: d.Scenario, Country: strings.ToUpper(cn)}
		if cd.Scenario == "" {
			cd.Scenario = alertScenario
		}
		cd.CreatedAt = parseCSTime(firstNonEmpty(d.CreatedAt, alertCreated))
		if dur, ok := parseDuration(d.Duration); ok {
			if dur <= 0 {
				return // already expired
			}
			cd.ExpiresAt = now.Add(dur).Unix()
			if cd.CreatedAt == 0 {
				cd.CreatedAt = now.Unix()
			}
		} else if u := parseCSTime(d.Until); u > 0 {
			cd.ExpiresAt = u
		}
		res = append(res, cd)
	}
	for _, a := range alerts {
		if len(a.Decisions) > 0 {
			for _, d := range a.Decisions {
				add(d, a.CreatedAt, a.Scenario, a.Source.Cn)
			}
			continue
		}
		add(a.csDecisionJSON, a.CreatedAt, a.Scenario, a.Source.Cn)
	}
	return res, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// Detect reports installation and LAPI reachability.
func (c CrowdSec) Detect(ctx context.Context) EngineInfo {
	info := EngineInfo{Name: "crowdsec"}
	if _, err := c.R.LookPath(cscliBin); err != nil {
		return info
	}
	info.Installed = true
	if out, err := c.R.Run(ctx, cscliBin, "version"); err == nil {
		for _, ln := range strings.Split(string(out), "\n") {
			if i := strings.Index(ln, "version:"); i >= 0 {
				info.Version = strings.TrimSpace(ln[i+len("version:"):])
				break
			}
		}
	}
	if _, err := c.R.Run(ctx, cscliBin, "decisions", "list", "-o", "json", "--limit", "1"); err != nil {
		info.Error = "crowdsec local API is not reachable: " + trimErr(err)
		return info
	}
	info.Running = true
	return info
}

// Decisions lists active ban decisions.
func (c CrowdSec) Decisions(ctx context.Context, now time.Time) ([]CSDecision, error) {
	if _, err := c.R.LookPath(cscliBin); err != nil {
		return nil, fmt.Errorf("crowdsec: %w", ErrNotInstalled)
	}
	out, err := c.R.Run(ctx, cscliBin, "decisions", "list", "-o", "json", "--limit", "1000")
	if err != nil {
		return nil, err
	}
	return ParseCrowdSecDecisions(out, now)
}

func csTargetArgs(value string) ([]string, error) {
	e, err := NormalizeEntry(value)
	if err != nil {
		return nil, err
	}
	if strings.Contains(e, "/") {
		return []string{"--range", e}, nil
	}
	return []string{"--ip", e}, nil
}

// Ban adds a ban decision for an IP or range with the given duration in hours (0 → 24h default).
func (c CrowdSec) Ban(ctx context.Context, value string, hours int, reason string) error {
	if _, err := c.R.LookPath(cscliBin); err != nil {
		return fmt.Errorf("crowdsec: %w", ErrNotInstalled)
	}
	tgt, err := csTargetArgs(value)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(strings.SplitN(tgt[1], "/", 2)[0]); ip != nil && (ip.IsLoopback() || ip.IsUnspecified()) {
		return errors.New("refusing to ban loopback/unspecified address")
	}
	if hours <= 0 {
		hours = 24
	}
	if hours > 24*365 {
		return errors.New("hours must be <= 8760")
	}
	args := []string{"decisions", "add"}
	args = append(args, tgt...)
	args = append(args, "--duration", fmt.Sprintf("%dh", hours), "--type", "ban", "--reason", "panel: "+firstNonEmpty(CleanReason(reason), "manual"))
	_, err = c.R.Run(ctx, cscliBin, args...)
	return err
}

// Unban deletes all decisions of an IP or range.
func (c CrowdSec) Unban(ctx context.Context, value string) error {
	if _, err := c.R.LookPath(cscliBin); err != nil {
		return fmt.Errorf("crowdsec: %w", ErrNotInstalled)
	}
	tgt, err := csTargetArgs(value)
	if err != nil {
		return err
	}
	args := append([]string{"decisions", "delete"}, tgt...)
	_, err = c.R.Run(ctx, cscliBin, args...)
	return err
}
