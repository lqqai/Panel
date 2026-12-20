package api

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"panel/internal/auth"
)

func (s *Server) registerAIInspectRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/ai/inspect/latest", s.handleGetLatestAIInspect)
	reg("POST /api/v1/ai/inspect/run", s.handleRunAIInspect)
}

func (s *Server) handlePublicDemoInfo(w http.ResponseWriter, r *http.Request) {
	if os.Getenv("PANEL_DEMO_MODE") != "1" {
		auth.WriteJSON(w, 200, 0, map[string]any{"enabled": false}, "ok")
		return
	}
	demoPass := strings.TrimSpace(os.Getenv("PANEL_DEMO_PASS"))
	if demoPass == "" {
		demoPass = "DemoPanel123!"
	}
	auth.WriteJSON(w, 200, 0, map[string]any{
		"enabled":  true,
		"username": "demo",
		"password": demoPass,
		"note":     "当前为公开只读演示环境，仅可浏览非敏感监控信息。",
	}, "ok")
}

func (s *Server) buildInspectionSnapshot() string {
	var b strings.Builder
	now := time.Now()
	fmt.Fprintf(&b, "巡检时间: %s\n", now.Format("2006-01-02 15:04:05"))

	if nodes, err := s.hub.ListNodes(); err == nil {
		online := 0
		expiring := 0
		for _, n := range nodes {
			if n.IsLocal || n.Status == "online" {
				online++
			}
			if n.ExpireAt > 0 && n.ExpireAt-now.Unix() <= 14*86400 {
				expiring++
			}
		}
		fmt.Fprintf(&b, "节点总数: %d, 在线: %d, 14天内到期: %d\n", len(nodes), online, expiring)
	}
	if s.mc != nil {
		ov := s.mc.Overview()
		fmt.Fprintf(&b, "本机资源: CPU %.1f%%, 内存 %.1f%%, 磁盘 %.1f%%, 负载 %.2f\n",
			ov.Latest.CPUPct, ov.Latest.MemPct, ov.DiskPct, ov.Latest.Load1)
	}
	var certExp, highCVE, sshBans, alertCnt int
	_ = s.st.DB.QueryRow(`SELECT COUNT(1) FROM certificates WHERE not_after > 0 AND not_after <= ?`, now.Add(14*24*time.Hour).Unix()).Scan(&certExp)
	_ = s.st.DB.QueryRow(`SELECT COALESCE(SUM(high_count),0) FROM cve_scans WHERE id IN (SELECT id FROM cve_scans ORDER BY scanned_at DESC LIMIT 5)`).Scan(&highCVE)
	_ = s.st.DB.QueryRow(`SELECT COUNT(1) FROM ssh_bans WHERE banned_until > ?`, now.Unix()).Scan(&sshBans)
	_ = s.st.DB.QueryRow(`SELECT COUNT(1) FROM alert_events WHERE created_at >= ? AND level IN ('warn','critical')`, now.Add(-24*time.Hour).Unix()).Scan(&alertCnt)
	fmt.Fprintf(&b, "14天内到期证书: %d\n最近CVE高危数: %d\n当前SSH封禁IP: %d\n过去24h告警事件: %d\n", certExp, highCVE, sshBans, alertCnt)
	return b.String()
}

func (s *Server) runAIInspection(ctx context.Context) (string, error) {
	snapshot := s.buildInspectionSnapshot()
	sysPrompt := "你是 Panel 多节点运维巡检顾问。请基于以下只读快照输出简洁的中文巡检简报，包含：(1) 健康结论 (2) 需要关注的风险项 (3) 建议优先执行的 2-3 项动作。"
	report, err := s.aiSvc.Complete(ctx, "", sysPrompt, snapshot)
	if err != nil {
		return "", err
	}
	now := time.Now().Unix()
	_ = s.st.SetSetting("ai_inspect_last_run", strconv.FormatInt(now, 10), false)
	s.st.RecordAlertEvent("local", "ai_inspect", "info", "[Panel AI 巡检简报] "+time.Now().Format("2006-01-02"), report)
	if s.notifySvc != nil {
		summary := report
		if len([]rune(summary)) > 1200 {
			summary = string([]rune(summary)[:1200]) + "…"
		}
		s.notifySvc.Broadcast("alert", "[Panel AI 巡检简报]", summary)
	}
	return report, nil
}

func (s *Server) handleGetLatestAIInspect(w http.ResponseWriter, r *http.Request) {
	var title, msg string
	var ts int64
	err := s.st.DB.QueryRow(`SELECT title, message, created_at FROM alert_events WHERE category='ai_inspect' ORDER BY id DESC LIMIT 1`).Scan(&title, &msg, &ts)
	if err != nil {
		auth.WriteJSON(w, 200, 0, map[string]any{"report": "", "created_at": 0}, "ok")
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"title": title, "report": msg, "created_at": ts}, "ok")
}

func (s *Server) handleRunAIInspect(w http.ResponseWriter, r *http.Request) {
	report, err := s.runAIInspection(r.Context())
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"report": report, "created_at": time.Now().Unix()}, "ok")
}

func (s *Server) startAIInspectScheduler() {
	go func() {
		t := time.NewTicker(15 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-s.pruneStop:
				return
			case <-t.C:
				if s.st.GetSetting("ai_inspect_enabled") != "true" {
					continue
				}
				now := time.Now()
				targetHour, _ := strconv.Atoi(strings.TrimSpace(s.st.GetSetting("ai_inspect_hour")))
				if targetHour < 0 || targetHour > 23 {
					targetHour = 9
				}
				if now.Hour() != targetHour {
					continue
				}
				sched := strings.ToLower(strings.TrimSpace(s.st.GetSetting("ai_inspect_schedule")))
				minGap := int64(20 * 3600)
				if sched == "weekly" {
					if now.Weekday() != time.Monday {
						continue
					}
					minGap = 6 * 86400
				}
				lastRun, _ := strconv.ParseInt(strings.TrimSpace(s.st.GetSetting("ai_inspect_last_run")), 10, 64)
				if lastRun > 0 && now.Unix()-lastRun < minGap {
					continue
				}
				ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
				_, _ = s.runAIInspection(ctx)
				cancel()
			}
		}
	}()
}
