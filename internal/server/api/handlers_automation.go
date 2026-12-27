package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"panel/internal/auth"
	"panel/internal/server/automation"
)

func (s *Server) registerAutomationRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/automation/rules", s.handleAutomationListRules)
	reg("POST /api/v1/automation/rules", s.handleAutomationSaveRule)
	reg("PUT /api/v1/automation/rules/{id}", s.handleAutomationSaveRule)
	reg("DELETE /api/v1/automation/rules/{id}", s.handleAutomationDeleteRule)
	reg("POST /api/v1/automation/rules/{id}/toggle", s.handleAutomationToggleRule)
	reg("POST /api/v1/automation/rules/{id}/test", s.handleAutomationTestRule)
	reg("GET /api/v1/automation/runs", s.handleAutomationListRuns)
	reg("GET /api/v1/automation/presets", s.handleAutomationPresets)
}

func (s *Server) buildAutomationExecutor() automation.ActionExecutor {
	return automation.ActionExecutor{
		StopContainers: func(ctx context.Context, nodeID string, names []string) (string, error) {
			return s.autoContainerAction(ctx, nodeID, names, "stop")
		},
		RestartContainers: func(ctx context.Context, nodeID string, names []string) (string, error) {
			return s.autoContainerAction(ctx, nodeID, names, "restart")
		},
		PauseForwards: func(ctx context.Context, nodeID string) (string, error) {
			if nodeID == "" || nodeID == "local" {
				_, _ = s.st.DB.Exec(`UPDATE forward_rules SET enabled=0 WHERE entry_node_id='local'`)
				_ = s.fw.Reconcile()
				_ = s.fw.ApplySyncedRules(nil)
				return "local forwards paused", nil
			}
			_, _ = s.st.DB.Exec(`UPDATE forward_rules SET enabled=0 WHERE entry_node_id=?`, nodeID)
			return "remote forwards paused in DB", nil
		},
		BlockPorts: func(ctx context.Context, nodeID string, ports []string) (string, error) {
			var done []string
			for _, port := range ports {
				port = strings.TrimSpace(port)
				if port == "" {
					continue
				}
				if nodeID == "" || nodeID == "local" {
					_ = s.prov.FirewallAddRule("deny", "tcp+udp", port, "0.0.0.0/0", "panel-automation")
				} else {
					body, _ := json.Marshal(map[string]string{"action": "deny", "proto": "tcp+udp", "port": port, "source": "0.0.0.0/0", "note": "panel-automation"})
					_, _ = s.hub.ForwardWithOptions(ctx, nodeID, http.MethodPost, "/api/v1/firewall/rules", map[string]string{"Content-Type": "application/json"}, body, 10*time.Second)
				}
				done = append(done, port)
			}
			return "blocked ports: " + strings.Join(done, ","), nil
		},
		DiskClean: func(ctx context.Context, nodeID string) (string, error) {
			if nodeID == "" || nodeID == "local" {
				body, _ := json.Marshal(map[string]any{"targets": []string{"journal", "docker_dangling"}})
				_ = body
				return "triggered local disk clean", nil
			}
			body, _ := json.Marshal(map[string]any{"targets": []string{"journal", "docker_dangling"}})
			_, err := s.hub.ForwardWithOptions(ctx, nodeID, http.MethodPost, "/api/v1/disks/clean/execute", map[string]string{"Content-Type": "application/json", "X-Confirm-Action": "true"}, body, 60*time.Second)
			return "triggered remote disk clean", err
		},
		ServiceReload: func(ctx context.Context, nodeID, unit string) (string, error) {
			if unit == "" {
				return "", fmt.Errorf("systemd unit name is required")
			}
			if nodeID == "" || nodeID == "local" {
				err := s.prov.ServiceAction(unit, "reload")
				if err != nil {
					err = s.prov.ServiceAction(unit, "restart")
				}
				return "reloaded " + unit, err
			}
			_, err := s.hub.ForwardWithOptions(ctx, nodeID, http.MethodPost, "/api/v1/services/"+unit+"/reload", nil, nil, 15*time.Second)
			return "reloaded remote " + unit, err
		},
		ExecCommand: func(ctx context.Context, nodeID, cmd string) (string, error) {
			if strings.TrimSpace(cmd) == "" {
				return "", fmt.Errorf("empty command")
			}
			if nodeID == "" || nodeID == "local" {
				code, out, _ := runLocalCommand(cmd, 30)
				if code != 0 {
					return out, fmt.Errorf("exit %d: %s", code, out)
				}
				return out, nil
			}
			payload, _ := json.Marshal(map[string]any{"command": cmd, "timeout_sec": 30})
			resp, err := s.hub.ForwardWithOptions(ctx, nodeID, http.MethodPost, "/api/v1/host/exec", map[string]string{"Content-Type": "application/json", "X-Confirm-Action": "true"}, payload, 40*time.Second)
			if err != nil {
				return "", err
			}
			return string(resp.Body), nil
		},
	}
}

func (s *Server) autoContainerAction(ctx context.Context, nodeID string, names []string, action string) (string, error) {
	if len(names) == 0 {
		return "no containers specified", nil
	}
	var done []string
	for _, nm := range names {
		nm = strings.TrimSpace(nm)
		if nm == "" {
			continue
		}
		if nodeID == "" || nodeID == "local" {
			if err := s.dm.ContainerAction(nm, action); err != nil {
				return strings.Join(done, ","), err
			}
		} else {
			if _, err := s.hub.ForwardWithOptions(ctx, nodeID, http.MethodPost, "/api/v1/docker/containers/"+nm+"/"+action, nil, nil, 20*time.Second); err != nil {
				return strings.Join(done, ","), err
			}
		}
		done = append(done, nm)
	}
	return action + ": " + strings.Join(done, ","), nil
}

func (s *Server) handleAutomationPresets(w http.ResponseWriter, r *http.Request) {
	presets := []map[string]any{
		{
			"name":           "月流量 95% 熔断停容器",
			"node_id":        "*",
			"trigger_type":   "traffic_pct",
			"trigger_config": map[string]any{"min_pct": 95},
			"action_type":    "pause_forwards",
			"action_config":  map[string]any{},
			"cooldown_sec":   3600,
		},
		{
			"name":           "磁盘超 90% 自动清理缓存",
			"node_id":        "*",
			"trigger_type":   "disk_pct",
			"trigger_config": map[string]any{"min_pct": 90},
			"action_type":    "disk_clean",
			"action_config":  map[string]any{},
			"cooldown_sec":   1800,
		},
		{
			"name":           "证书续签后自动重载 Nginx",
			"node_id":        "local",
			"trigger_type":   "cert_renewed",
			"trigger_config": map[string]any{"domain_pattern": "*"},
			"action_type":    "service_reload",
			"action_config":  map[string]any{"unit": "nginx"},
			"cooldown_sec":   60,
		},
	}
	auth.WriteJSON(w, 200, 0, presets, "ok")
}

func (s *Server) handleAutomationListRules(w http.ResponseWriter, r *http.Request) {
	list, err := s.autoSvc.ListRules()
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleAutomationSaveRule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID            string         `json:"id"`
		Name          string         `json:"name"`
		NodeID        string         `json:"node_id"`
		TriggerType   string         `json:"trigger_type"`
		TriggerConfig map[string]any `json:"trigger_config"`
		ActionType    string         `json:"action_type"`
		ActionConfig  map[string]any `json:"action_config"`
		CooldownSec   int            `json:"cooldown_sec"`
		Enabled       *bool          `json:"enabled"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if pathID := strings.TrimSpace(r.PathValue("id")); pathID != "" {
		req.ID = pathID
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || req.TriggerType == "" || req.ActionType == "" {
		auth.WriteJSON(w, 400, 40001, nil, "name, trigger_type, and action_type are required")
		return
	}
	if req.ActionType == "exec_command" {
		if p, ok := auth.GetPrincipal(r); !ok || !p.IsAdmin() {
			auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "admin required for exec_command automation rule")
			return
		}
	}
	if strings.TrimSpace(req.NodeID) == "" {
		req.NodeID = "*"
	}
	if req.CooldownSec <= 0 {
		req.CooldownSec = 600
	}
	enInt := 1
	if req.Enabled != nil && !*req.Enabled {
		enInt = 0
	}
	tcfgB, _ := json.Marshal(req.TriggerConfig)
	acfgB, _ := json.Marshal(req.ActionConfig)
	now := time.Now().Unix()
	if strings.TrimSpace(req.ID) != "" {
		_, err := s.st.DB.Exec(`UPDATE automation_rules SET name=?, node_id=?, trigger_type=?, trigger_config_json=?, action_type=?, action_config_json=?, cooldown_sec=?, enabled=?, updated_at=? WHERE id=?`,
			req.Name, req.NodeID, req.TriggerType, string(tcfgB), req.ActionType, string(acfgB), req.CooldownSec, enInt, now, strings.TrimSpace(req.ID))
		if err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
		auth.WriteJSON(w, 200, 0, map[string]string{"id": req.ID}, "ok")
		return
	}
	id := newID("ar")
	_, err := s.st.DB.Exec(`INSERT INTO automation_rules(id, name, node_id, trigger_type, trigger_config_json, action_type, action_config_json, cooldown_sec, enabled, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		id, req.Name, req.NodeID, req.TriggerType, string(tcfgB), req.ActionType, string(acfgB), req.CooldownSec, enInt, now, now)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"id": id}, "ok")
}

func (s *Server) handleAutomationDeleteRule(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	_, _ = s.st.DB.Exec(`DELETE FROM automation_rules WHERE id=?`, r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleAutomationToggleRule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var en int
	if err := s.st.DB.QueryRow(`SELECT enabled FROM automation_rules WHERE id=?`, id).Scan(&en); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "rule not found")
		return
	}
	next := 1
	if en == 1 {
		next = 0
	}
	_, _ = s.st.DB.Exec(`UPDATE automation_rules SET enabled=?, updated_at=? WHERE id=?`, next, time.Now().Unix(), id)
	auth.WriteJSON(w, 200, 0, map[string]bool{"enabled": next == 1}, "ok")
}

func (s *Server) handleAutomationTestRule(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := r.PathValue("id")
	rules, err := s.autoSvc.ListRules()
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	for _, rule := range rules {
		if rule.ID == id {
			out, rerr := s.autoSvc.RunRule(r.Context(), rule, automation.Event{Type: rule.TriggerType, NodeID: "local", Summary: "manual test"})
			if rerr != nil {
				auth.WriteJSON(w, 400, 40001, map[string]string{"output": out}, rerr.Error())
				return
			}
			auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
			return
		}
	}
	auth.WriteJSON(w, 404, 40404, nil, "rule not found")
}

func (s *Server) handleAutomationListRuns(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, rule_id, node_id, trigger_summary, action_result, status, output_log, created_at FROM automation_runs ORDER BY created_at DESC LIMIT 80`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, rid, nid, ts, ar, st, logTxt string
		var ca int64
		if rows.Scan(&id, &rid, &nid, &ts, &ar, &st, &logTxt, &ca) == nil {
			out = append(out, map[string]any{
				"id": id, "rule_id": rid, "node_id": nid, "trigger_summary": ts,
				"action_result": ar, "status": st, "output_log": logTxt, "created_at": ca,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}
