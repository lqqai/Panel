package automation

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"panel/internal/server/proxyhttp"
	"panel/internal/store"
	"panel/internal/vault"
)

// Rule represents an event-driven automation runbook rule.
type Rule struct {
	ID              string         `json:"id"`
	Name            string         `json:"name"`
	NodeID          string         `json:"node_id"` // "*" or specific node ID
	TriggerType     string         `json:"trigger_type"`
	TriggerConfig   map[string]any `json:"trigger_config"`
	ActionType      string         `json:"action_type"`
	ActionConfig    map[string]any `json:"action_config"`
	CooldownSec     int            `json:"cooldown_sec"`
	Enabled         bool           `json:"enabled"`
	LastTriggeredAt int64          `json:"last_triggered_at"`
	CreatedAt       int64          `json:"created_at"`
	UpdatedAt       int64          `json:"updated_at"`
}

// Event describes a trigger event fired by Panel subsystems.
type Event struct {
	Type    string         // traffic_pct | disk_pct | cert_renewed | alert_fired | container_exit | log_match
	NodeID  string
	Summary string
	Meta    map[string]any
}

// ActionExecutor executes concrete side effects wired by the API server.
type ActionExecutor struct {
	StopContainers    func(ctx context.Context, nodeID string, names []string) (string, error)
	RestartContainers func(ctx context.Context, nodeID string, names []string) (string, error)
	PauseForwards     func(ctx context.Context, nodeID string) (string, error)
	BlockPorts        func(ctx context.Context, nodeID string, ports []string) (string, error)
	DiskClean         func(ctx context.Context, nodeID string) (string, error)
	ServiceReload     func(ctx context.Context, nodeID, unit string) (string, error)
	ExecCommand       func(ctx context.Context, nodeID, cmd string) (string, error)
}

// Engine evaluates automation rules and executes matching actions asynchronously.
type Engine struct {
	st   *store.Store
	exec ActionExecutor
	mu   sync.Mutex
}

func NewEngine(st *store.Store, exec ActionExecutor) *Engine {
	return &Engine{st: st, exec: exec}
}

func (e *Engine) SetExecutor(exec ActionExecutor) {
	e.mu.Lock()
	e.exec = exec
	e.mu.Unlock()
}

// MatchesRule reports whether ev triggers rule based on node scope and trigger_config.
func MatchesRule(r Rule, ev Event) bool {
	if !r.Enabled || r.TriggerType != ev.Type {
		return false
	}
	if r.NodeID != "" && r.NodeID != "*" && r.NodeID != ev.NodeID {
		return false
	}
	cfg := r.TriggerConfig
	switch ev.Type {
	case "traffic_pct", "disk_pct":
		minPct, _ := toFloat(cfg["min_pct"])
		if minPct <= 0 {
			minPct = 95
		}
		curPct, ok := toFloat(ev.Meta["pct"])
		return ok && curPct >= minPct
	case "cert_renewed":
		pattern, _ := cfg["domain_pattern"].(string)
		pattern = strings.TrimSpace(pattern)
		if pattern == "" || pattern == "*" {
			return true
		}
		dom, _ := ev.Meta["domain"].(string)
		if m, err := filepath.Match(strings.ToLower(pattern), strings.ToLower(dom)); err == nil && m {
			return true
		}
		return strings.Contains(strings.ToLower(dom), strings.ToLower(strings.TrimPrefix(pattern, "*.")))
	case "alert_fired":
		if lvlFilter, _ := cfg["level"].(string); lvlFilter != "" && lvlFilter != "*" {
			if cur, _ := ev.Meta["level"].(string); !strings.EqualFold(lvlFilter, cur) {
				return false
			}
		}
		if catFilter, _ := cfg["category"].(string); catFilter != "" && catFilter != "*" {
			if cur, _ := ev.Meta["category"].(string); !strings.EqualFold(catFilter, cur) {
				return false
			}
		}
		return true
	case "container_exit":
		nameFilter, _ := cfg["container_name"].(string)
		nameFilter = strings.TrimSpace(nameFilter)
		if nameFilter == "" || nameFilter == "*" {
			return true
		}
		cur, _ := ev.Meta["container_name"].(string)
		return strings.EqualFold(nameFilter, cur)
	case "log_match":
		if rid, _ := cfg["rule_id"].(string); rid != "" && rid != "*" {
			if cur, _ := ev.Meta["rule_id"].(string); cur != rid {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	default:
		return 0, false
	}
}

func toStringSlice(v any) []string {
	var out []string
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		for _, it := range x {
			if s := strings.TrimSpace(fmt.Sprint(it)); s != "" {
				out = append(out, s)
			}
		}
	case string:
		for _, s := range strings.Split(x, ",") {
			if t := strings.TrimSpace(s); t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}

func (e *Engine) ListRules() ([]Rule, error) {
	rows, err := e.st.DB.Query(`SELECT id, name, node_id, trigger_type, trigger_config_json, action_type, action_config_json, cooldown_sec, enabled, last_triggered_at, created_at, updated_at FROM automation_rules ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Rule, 0)
	for rows.Next() {
		var r Rule
		var tcfg, acfg string
		var en int
		if rows.Scan(&r.ID, &r.Name, &r.NodeID, &r.TriggerType, &tcfg, &r.ActionType, &acfg, &r.CooldownSec, &en, &r.LastTriggeredAt, &r.CreatedAt, &r.UpdatedAt) == nil {
			r.Enabled = en == 1
			r.TriggerConfig = map[string]any{}
			r.ActionConfig = map[string]any{}
			_ = json.Unmarshal([]byte(tcfg), &r.TriggerConfig)
			_ = json.Unmarshal([]byte(acfg), &r.ActionConfig)
			out = append(out, r)
		}
	}
	return out, nil
}

// Fire matches ev against enabled rules and executes matching actions asynchronously.
func (e *Engine) Fire(ev Event) int {
	if e == nil || e.st == nil {
		return 0
	}
	rules, err := e.ListRules()
	if err != nil {
		return 0
	}
	now := time.Now().Unix()
	matched := 0
	for _, r := range rules {
		if !MatchesRule(r, ev) {
			continue
		}
		if r.CooldownSec > 0 && r.LastTriggeredAt > 0 && now-r.LastTriggeredAt < int64(r.CooldownSec) {
			continue
		}
		matched++
		ruleCopy := r
		evCopy := ev
		_, _ = e.st.DB.Exec(`UPDATE automation_rules SET last_triggered_at=?, updated_at=? WHERE id=?`, now, now, ruleCopy.ID)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			_, _ = e.RunRule(ctx, ruleCopy, evCopy)
		}()
	}
	return matched
}

// RunRule executes a single rule immediately and records the outcome in automation_runs.
func (e *Engine) RunRule(ctx context.Context, r Rule, ev Event) (string, error) {
	nodeID := strings.TrimSpace(ev.NodeID)
	if nodeID == "" {
		if r.NodeID != "" && r.NodeID != "*" {
			nodeID = r.NodeID
		} else {
			nodeID = "local"
		}
	}
	e.mu.Lock()
	ex := e.exec
	e.mu.Unlock()

	var (
		out string
		err error
	)
	switch r.ActionType {
	case "stop_containers":
		if ex.StopContainers != nil {
			out, err = ex.StopContainers(ctx, nodeID, toStringSlice(r.ActionConfig["containers"]))
		}
	case "restart_containers":
		if ex.RestartContainers != nil {
			out, err = ex.RestartContainers(ctx, nodeID, toStringSlice(r.ActionConfig["containers"]))
		}
	case "pause_forwards":
		if ex.PauseForwards != nil {
			out, err = ex.PauseForwards(ctx, nodeID)
		}
	case "firewall_block_ports":
		if ex.BlockPorts != nil {
			out, err = ex.BlockPorts(ctx, nodeID, toStringSlice(r.ActionConfig["ports"]))
		}
	case "disk_clean":
		if ex.DiskClean != nil {
			out, err = ex.DiskClean(ctx, nodeID)
		}
	case "service_reload":
		unit, _ := r.ActionConfig["unit"].(string)
		if ex.ServiceReload != nil {
			out, err = ex.ServiceReload(ctx, nodeID, strings.TrimSpace(unit))
		}
	case "webhook":
		out, err = e.sendWebhook(ctx, r, ev)
	case "exec_command":
		cmd, _ := r.ActionConfig["command"].(string)
		if ex.ExecCommand != nil {
			out, err = ex.ExecCommand(ctx, nodeID, cmd)
		}
	default:
		err = fmt.Errorf("unsupported action_type: %s", r.ActionType)
	}
	status := "ok"
	resText := out
	if err != nil {
		status = "failed"
		resText = err.Error()
	}
	_, _ = e.st.DB.Exec(`INSERT INTO automation_runs(id, rule_id, node_id, trigger_summary, action_result, status, output_log, created_at) VALUES (?,?,?,?,?,?,?,?)`,
		"arun_"+vault.RandomHex(6), r.ID, nodeID, ev.Summary, r.ActionType, status, truncateStr(resText, 8192), time.Now().Unix())
	return out, err
}

func (e *Engine) sendWebhook(ctx context.Context, r Rule, ev Event) (string, error) {
	urlStr, _ := r.ActionConfig["url"].(string)
	urlStr = strings.TrimSpace(urlStr)
	if urlStr == "" {
		return "", fmt.Errorf("webhook url is required")
	}
	payload, _ := json.Marshal(map[string]any{
		"rule_id":   r.ID,
		"rule_name": r.Name,
		"event":     ev.Type,
		"node_id":   ev.NodeID,
		"summary":   ev.Summary,
		"meta":      ev.Meta,
		"ts":        time.Now().Unix(),
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, urlStr, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if sec, _ := r.ActionConfig["secret"].(string); strings.TrimSpace(sec) != "" {
		mac := hmac.New(sha256.New, []byte(strings.TrimSpace(sec)))
		mac.Write(payload)
		req.Header.Set("X-Panel-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}
	resp, err := proxyhttp.SafeClient(e.st, 15*time.Second).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("webhook HTTP %d", resp.StatusCode)
	}
	return fmt.Sprintf("HTTP %d", resp.StatusCode), nil
}

func truncateStr(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "...(truncated)"
}
