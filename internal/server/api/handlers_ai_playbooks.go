package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"panel/internal/auth"
)

func (s *Server) registerAIPlaybookRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/ai/playbooks", s.handleListAIPlaybooks)
	reg("POST /api/v1/ai/playbooks", s.handleSaveAIPlaybook)
	reg("PUT /api/v1/ai/playbooks/{id}", s.handleSaveAIPlaybook)
	reg("DELETE /api/v1/ai/playbooks/{id}", s.handleDeleteAIPlaybook)
	reg("POST /api/v1/ai/playbooks/{id}/run", s.handleRunAIPlaybook)
}

func (s *Server) seedDefaultAIPlaybooks() {
	var cnt int
	_ = s.st.DB.QueryRow(`SELECT COUNT(1) FROM ai_playbooks`).Scan(&cnt)
	if cnt > 0 {
		return
	}
	now := time.Now().Unix()
	presets := []struct {
		id, name, desc, scope, prompt string
	}{
		{"pb_fleet_daily", "全集群健康日报", "汇总所有在线节点的 CPU/内存/磁盘/流量/告警风险", "fleet", "请基于以下多节点实时快照输出简洁的中文全集群健康日报：(1) 总体评分与结论 (2) 异常/临近阈值的节点 (3) 建议优先执行的 3 项运维动作。"},
		{"pb_web_cert", "网站 502 / 证书专项体检", "排查站点状态与 14 天内到期证书", "websites", "请针对以下网站与证书状态给出风险分级与续签/修复建议。"},
		{"pb_sec_cve", "安全与 CVE 专项审查", "检查 SSH 封禁、高危 CVE 与安全基线", "security", "请汇总当前安全态势，突出需要立即修补的漏洞与加固建议。"},
		{"pb_docker_cap", "容器与磁盘容量巡检", "分析资源占用与异常容器", "containers", "请找出高占用或异常退出风险项，并提供清理/限额优化建议。"},
	}
	for _, p := range presets {
		_, _ = s.st.DB.Exec(`INSERT OR IGNORE INTO ai_playbooks(id, name, description, scope, prompt_template, checks_json, schedule, enabled, created_at, updated_at) VALUES (?,?,?,?,?, '[]', '', 1, ?, ?)`,
			p.id, p.name, p.desc, p.scope, p.prompt, now, now)
	}
}

func (s *Server) buildFleetPlaybookContext(scope string) string {
	var b strings.Builder
	now := time.Now()
	fmt.Fprintf(&b, "巡检时间: %s | 范围: %s\n", now.Format("2006-01-02 15:04:05"), scope)
	if nodes, err := s.hub.ListNodes(); err == nil {
		stats := s.hub.NodeStats()
		statMap := map[string]string{}
		for _, st := range stats {
			statMap[st.NodeID] = fmt.Sprintf("CPU %.1f%% Mem %.1f%% Disk %.1f%% Load %.2f", st.CPUPct, st.MemPct, st.DiskPct, st.Load1)
		}
		fmt.Fprintf(&b, "\n节点清单 (%d):\n", len(nodes))
		for _, n := range nodes {
			detail := statMap[n.ID]
			if n.IsLocal && s.mc != nil {
				ov := s.mc.Overview()
				detail = fmt.Sprintf("CPU %.1f%% Mem %.1f%% Disk %.1f%% Load %.2f MaxTemp %.1fC", ov.Latest.CPUPct, ov.Latest.MemPct, ov.DiskPct, ov.Latest.Load1, ov.Hardware.MaxTemp)
			}
			fmt.Fprintf(&b, "- %s (%s) status=%s %s\n", n.Name, n.NodeGroup, n.Status, detail)
		}
	}
	var certExp, highCVE, sshBans, alertCnt, domExp int
	_ = s.st.DB.QueryRow(`SELECT COUNT(1) FROM certificates WHERE not_after > 0 AND not_after <= ?`, now.Add(14*24*time.Hour).Unix()).Scan(&certExp)
	_ = s.st.DB.QueryRow(`SELECT COALESCE(SUM(high_count),0) FROM cve_scans WHERE id IN (SELECT id FROM cve_scans ORDER BY scanned_at DESC LIMIT 5)`).Scan(&highCVE)
	_ = s.st.DB.QueryRow(`SELECT COUNT(1) FROM ssh_bans WHERE banned_until > ?`, now.Unix()).Scan(&sshBans)
	_ = s.st.DB.QueryRow(`SELECT COUNT(1) FROM alert_events WHERE created_at >= ? AND level IN ('warn','critical')`, now.Add(-24*time.Hour).Unix()).Scan(&alertCnt)
	_ = s.st.DB.QueryRow(`SELECT COUNT(1) FROM domain_monitors WHERE enabled=1 AND days_left >= 0 AND days_left <= warn_days`).Scan(&domExp)
	fmt.Fprintf(&b, "\n汇总风险: 14d内到期证书=%d, 即将到期域名=%d, 高危CVE=%d, 当前SSH封禁=%d, 24h告警=%d\n", certExp, domExp, highCVE, sshBans, alertCnt)
	return b.String()
}

func (s *Server) handleListAIPlaybooks(w http.ResponseWriter, r *http.Request) {
	s.seedDefaultAIPlaybooks()
	rows, err := s.st.DB.Query(`SELECT id, name, description, scope, prompt_template, schedule, enabled, last_run_at, last_report, created_at FROM ai_playbooks ORDER BY created_at ASC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, desc, scope, prompt, sched, report string
		var en int
		var lastRun, ca int64
		if rows.Scan(&id, &name, &desc, &scope, &prompt, &sched, &en, &lastRun, &report, &ca) == nil {
			out = append(out, map[string]any{
				"id": id, "name": name, "description": desc, "scope": scope,
				"prompt_template": prompt, "schedule": sched, "enabled": en == 1,
				"last_run_at": lastRun, "last_report": report, "created_at": ca,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleSaveAIPlaybook(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID             string `json:"id"`
		Name           string `json:"name"`
		Description    string `json:"description"`
		Scope          string `json:"scope"`
		PromptTemplate string `json:"prompt_template"`
		Schedule       string `json:"schedule"`
		Enabled        *bool  `json:"enabled"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if pid := r.PathValue("id"); pid != "" {
		req.ID = pid
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || strings.TrimSpace(req.PromptTemplate) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "name and prompt_template are required")
		return
	}
	if req.Scope == "" {
		req.Scope = "fleet"
	}
	enInt := 1
	if req.Enabled != nil && !*req.Enabled {
		enInt = 0
	}
	now := time.Now().Unix()
	if req.ID != "" {
		_, err := s.st.DB.Exec(`UPDATE ai_playbooks SET name=?, description=?, scope=?, prompt_template=?, schedule=?, enabled=?, updated_at=? WHERE id=?`,
			req.Name, req.Description, req.Scope, req.PromptTemplate, req.Schedule, enInt, now, req.ID)
		if err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
		auth.WriteJSON(w, 200, 0, map[string]string{"id": req.ID}, "ok")
		return
	}
	id := newID("pb")
	_, err := s.st.DB.Exec(`INSERT INTO ai_playbooks(id, name, description, scope, prompt_template, checks_json, schedule, enabled, created_at, updated_at) VALUES (?,?,?,?,?, '[]', ?, ?, ?, ?)`,
		id, req.Name, req.Description, req.Scope, req.PromptTemplate, req.Schedule, enInt, now, now)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"id": id}, "ok")
}

func (s *Server) handleDeleteAIPlaybook(w http.ResponseWriter, r *http.Request) {
	_, _ = s.st.DB.Exec(`DELETE FROM ai_playbooks WHERE id=?`, r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleRunAIPlaybook(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var name, scope, prompt string
	if err := s.st.DB.QueryRow(`SELECT name, scope, prompt_template FROM ai_playbooks WHERE id=?`, id).Scan(&name, &scope, &prompt); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "playbook not found")
		return
	}
	snap := s.buildFleetPlaybookContext(scope)
	report, err := s.aiSvc.Complete(r.Context(), "", prompt, snap)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	now := time.Now().Unix()
	_, _ = s.st.DB.Exec(`UPDATE ai_playbooks SET last_run_at=?, last_report=?, updated_at=? WHERE id=?`, now, report, now, id)
	s.st.RecordAlertEvent("local", "ai_inspect", "info", "[Panel 巡检剧本] "+name, report)
	auth.WriteJSON(w, 200, 0, map[string]any{"id": id, "report": report, "run_at": now}, "ok")
}
