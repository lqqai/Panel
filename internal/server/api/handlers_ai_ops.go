package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"panel/internal/auth"
	"panel/internal/server/ai"
)

func (s *Server) registerAIOpsRoutes(reg func(string, http.HandlerFunc)) {
	reg("POST /api/v1/ai/command/classify", s.handleAICommandClassify)
	reg("POST /api/v1/ai/command/execute", s.handleAICommandExecute)
	reg("POST /api/v1/monitors/events/{id}/analyze", s.handleAnalyzeAlertEvent)
}

// onAlertRecordedAnalyze runs async, rate-limited AI root-cause analysis when ai_alert_analysis is enabled.
func (s *Server) onAlertRecordedAnalyze(eventID int64, nodeID, category, level, title, message string) {
	if s.isAgentMode || s.st.GetSetting("ai_alert_analysis") != "true" {
		return
	}
	if level == "recovery" || level == "info" {
		return
	}
	if s.aiLimiter == nil {
		return
	}
	sig := nodeID + "|" + category + "|" + title
	if !s.aiLimiter.Allow(sig) {
		return
	}
	analysis, err := s.runAlertEventAnalysis(context.Background(), eventID, nodeID, category, level, title, message)
	if err != nil {
		log.Printf("[ai-ops] alert analysis skipped event=%d: %v", eventID, err)
		return
	}
	if analysis != "" && s.notifySvc != nil {
		summary := analysis
		if len([]rune(summary)) > 600 {
			summary = string([]rune(summary)[:600]) + "…"
		}
		s.notifySvc.Broadcast("alert", "[Panel AI 分析] "+title, summary)
	}
}

func (s *Server) runAlertEventAnalysis(ctx context.Context, eventID int64, nodeID, category, level, title, message string) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "节点: %s\n类别: %s | 级别: %s\n标题: %s\n详情: %s\n", nodeID, category, level, title, message)
	if nodeID == "local" && s.mc != nil {
		ov := s.mc.Overview()
		fmt.Fprintf(&b, "\n当前本机指标: CPU %.1f%%, 内存 %.1f%%, 磁盘 %.1f%%, 负载 %.2f/%.2f/%.2f\n",
			ov.Latest.CPUPct, ov.Latest.MemPct, ov.DiskPct, ov.Latest.Load1, ov.Latest.Load5, ov.Latest.Load15)
		if len(ov.TopProcesses) > 0 {
			b.WriteString("Top 进程:\n")
			for i, p := range ov.TopProcesses {
				if i >= 5 {
					break
				}
				fmt.Fprintf(&b, "- %s (PID %d) CPU %.1f%% RSS %d MiB\n", p.Name, p.PID, p.CPUPct, p.RSS/(1024*1024))
			}
		}
	}
	sysPrompt := "你是 Panel 运维面板的告警根因分析助手。请用简洁中文输出：(1) 最可能原因 (2) 2-3 条具体排查步骤（可附简短 bash 命令块）。不要输出客套话。"
	analysis, err := s.aiSvc.Complete(ctx, "", sysPrompt, b.String())
	if err != nil {
		return "", err
	}
	_, _ = s.st.DB.Exec(`UPDATE alert_events SET ai_analysis=? WHERE id=?`, analysis, eventID)
	return analysis, nil
}

func (s *Server) handleAnalyzeAlertEvent(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("id")), 10, 64)
	if err != nil || id <= 0 {
		auth.WriteJSON(w, 400, 40001, nil, "invalid event id")
		return
	}
	var nodeID, category, level, title, message string
	if err := s.st.DB.QueryRow(`SELECT node_id, category, level, title, message FROM alert_events WHERE id=?`, id).
		Scan(&nodeID, &category, &level, &title, &message); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "alert event not found")
		return
	}
	analysis, err := s.runAlertEventAnalysis(r.Context(), id, nodeID, category, level, title, message)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"id": id, "ai_analysis": analysis}, "ok")
}

func (s *Server) handleAICommandClassify(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Command string `json:"command"`
	}
	if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.Command) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "command is required")
		return
	}
	risk := ai.ClassifyCommand(req.Command)
	allowDangerous := s.st.GetSetting("ai_allow_dangerous_exec") == "true"
	auth.WriteJSON(w, 200, 0, map[string]any{
		"level":              risk.Level,
		"reasons":            risk.Reasons,
		"blocked_by_default": risk.BlockedByDefault,
		"allow_dangerous":    allowDangerous,
	}, "ok")
}

func (s *Server) handleAICommandExecute(w http.ResponseWriter, r *http.Request) {
	if p, ok := auth.GetPrincipal(r); !ok || p.IsViewer() {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "admin permission required to execute AI commands")
		return
	}
	if !auth.RequireConfirm(w, r) {
		return
	}
	var req struct {
		Command         string `json:"command"`
		TimeoutSec      int    `json:"timeout_sec"`
		ConfirmNodeName string `json:"confirm_node_name"`
	}
	if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.Command) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "command is required")
		return
	}
	risk := ai.ClassifyCommand(req.Command)
	nodeID := strings.TrimSpace(r.Header.Get("X-Node-ID"))
	if nodeID == "" {
		nodeID = "local"
	}
	if risk.Level == "dangerous" {
		if s.st.GetSetting("ai_allow_dangerous_exec") != "true" {
			auth.WriteJSON(w, http.StatusForbidden, 40304, map[string]any{"risk": risk}, "高危命令默认禁止执行，请在「设置 → AI」中显式开启允许高危命令")
			return
		}
		var targetName string
		_ = s.st.DB.QueryRow(`SELECT name FROM nodes WHERE id=? LIMIT 1`, nodeID).Scan(&targetName)
		confirmName := strings.TrimSpace(req.ConfirmNodeName)
		if confirmName == "" || (confirmName != targetName && confirmName != nodeID) {
			auth.WriteJSON(w, http.StatusForbidden, 40304, map[string]any{"risk": risk, "expected_node": targetName}, "执行高危命令必须准确输入目标节点名称确认")
			return
		}
	}
	to := req.TimeoutSec
	if to <= 0 || to > 60 {
		to = 30
	}
	var (
		exitCode int
		out      string
		dur      int64
	)
	if nodeID == "local" {
		exitCode, out, dur = runLocalCommand(req.Command, to)
	} else {
		payload, _ := json.Marshal(map[string]any{"command": req.Command, "timeout_sec": to})
		start := time.Now()
		resp, err := s.hub.ForwardWithOptions(r.Context(), nodeID, http.MethodPost, "/api/v1/host/exec",
			map[string]string{"Content-Type": "application/json", "X-Confirm-Action": "true"}, payload, time.Duration(to+15)*time.Second)
		dur = time.Since(start).Milliseconds()
		if err != nil {
			auth.WriteJSON(w, http.StatusBadGateway, 50201, nil, err.Error())
			return
		}
		var env struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Data    struct {
				ExitCode   int    `json:"exit_code"`
				Output     string `json:"output"`
				DurationMs int64  `json:"duration_ms"`
			} `json:"data"`
		}
		if json.Unmarshal(resp.Body, &env) == nil && env.Code == 0 && resp.Status < 400 {
			exitCode = env.Data.ExitCode
			out = env.Data.Output
			if env.Data.DurationMs > 0 {
				dur = env.Data.DurationMs
			}
		} else {
			exitCode = -1
			if env.Message != "" {
				out = env.Message
			} else {
				out = string(resp.Body)
			}
		}
	}
	const maxOut = 64 << 10
	if len(out) > maxOut {
		out = out[:maxOut] + "\n…(output truncated at 64 KiB)"
	}
	uid, uname := s.actor(r)
	detail, _ := json.Marshal(map[string]any{
		"command":     ai.RedactSecrets(req.Command),
		"risk_level":  risk.Level,
		"exit_code":   exitCode,
		"duration_ms": dur,
	})
	s.st.WriteAudit(uid, uname, "operation", nodeID, "ai", "ai_command_exec", risk.Level, s.authSvc.ClientIP(r), r.UserAgent(), 200, dur, string(detail))
	auth.WriteJSON(w, 200, 0, map[string]any{
		"risk":        risk,
		"exit_code":   exitCode,
		"output":      out,
		"duration_ms": dur,
		"executed_at": time.Now().Unix(),
	}, "ok")
}
