package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	cronmgr "panel/internal/agentcore/cron"
	"panel/internal/auth"
	"panel/internal/server/ai"
	"panel/internal/server/cve"
	"panel/internal/server/notify"
	"panel/internal/server/tasks"
	"panel/internal/store"
)

// ==================== CRONS, CVE, AI, NOTIFY, AUDITS, SETTINGS ====================

func (s *Server) cronTargetNode(r *http.Request) string {
	n := strings.TrimSpace(r.Header.Get("X-Node-ID"))
	if n == "" && r.Method == http.MethodGet {
		n = strings.TrimSpace(r.URL.Query().Get("node_id"))
	}
	if n == "" {
		return "local"
	}
	return n
}

func (s *Server) forwardCronRaw(w http.ResponseWriter, r *http.Request, nodeID string, body []byte) {
	fwdHeaders := make(map[string]string)
	for _, hk := range []string{"Content-Type", "X-Confirm-Action", "Accept"} {
		if hv := r.Header.Get(hk); hv != "" {
			fwdHeaders[hk] = hv
		}
	}
	if p, ok := auth.GetPrincipal(r); ok && p != nil {
		fwdHeaders["X-Panel-Role"] = auth.NormalizeRole(p.Role)
	}
	resp, err := s.hub.ForwardWithOptions(r.Context(), nodeID, r.Method, r.URL.RequestURI(), fwdHeaders, body, rpcTimeoutForPath(r.URL.Path))
	if err != nil {
		auth.WriteJSON(w, http.StatusBadGateway, 50201, nil, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	status := resp.Status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = w.Write(resp.Body)
}

func (s *Server) handleListCrons(w http.ResponseWriter, r *http.Request) {
	if p, ok := auth.GetPrincipal(r); (ok && p.IsViewer()) || strings.EqualFold(r.Header.Get("X-Panel-Role"), "viewer") {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "read-only role does not permit viewing cron jobs")
		return
	}
	nodeID := s.cronTargetNode(r)
	if s.isAgentMode || nodeID == "local" {
		list, _ := s.cm.ListForNode("local")
		auth.WriteJSON(w, 200, 0, list, "ok")
		return
	}
	// Master aggregates backup jobs scheduled on Master for this node + node-local jobs executed on Agent.
	masterJobs, _ := s.cm.ListForNode(nodeID)
	out := make([]cronmgr.Job, 0, len(masterJobs))
	out = append(out, masterJobs...)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if resp, err := s.hub.ForwardWithOptions(ctx, nodeID, http.MethodGet, "/api/v1/crons", map[string]string{"X-Panel-Role": "admin"}, nil, 5*time.Second); err == nil && resp.Status < 400 {
		var env struct {
			Data []cronmgr.Job `json:"data"`
		}
		if json.Unmarshal(resp.Body, &env) == nil {
			for _, j := range env.Data {
				j.NodeID = nodeID
				out = append(out, j)
			}
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleCreateCron(w http.ResponseWriter, r *http.Request) {
	var j cronmgr.Job
	if err := decodeBody(r, &j); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	nodeID := s.cronTargetNode(r)
	if !s.isAgentMode && nodeID != "local" {
		if !cronmgr.IsBackupJobType(j.JobType) {
			b, _ := json.Marshal(j)
			s.forwardCronRaw(w, r, nodeID, b)
			return
		}
		var payload map[string]any
		if strings.TrimSpace(j.PayloadJSON) != "" {
			_ = json.Unmarshal([]byte(j.PayloadJSON), &payload)
		}
		if payload == nil {
			payload = make(map[string]any)
		}
		if cur, _ := payload["node_id"].(string); strings.TrimSpace(cur) == "" {
			payload["node_id"] = nodeID
		}
		if pb, merr := json.Marshal(payload); merr == nil {
			j.PayloadJSON = string(pb)
		}
		created, err := s.cm.CreateForNode(nodeID, j)
		if err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
		auth.WriteJSON(w, 200, 0, created, "ok")
		return
	}
	created, err := s.cm.Create(j)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, created, "ok")
}

func (s *Server) handleUpdateCron(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var j cronmgr.Job
	if err := decodeBody(r, &j); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	nodeID := s.cronTargetNode(r)
	if !s.isAgentMode && nodeID != "local" && !s.cm.Exists(id) {
		b, _ := json.Marshal(j)
		s.forwardCronRaw(w, r, nodeID, b)
		return
	}
	updated, err := s.cm.Update(id, j)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, updated, "ok")
}

func (s *Server) handleRunCron(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	nodeID := s.cronTargetNode(r)
	if !s.isAgentMode && nodeID != "local" && !s.cm.Exists(id) {
		s.forwardCronRaw(w, r, nodeID, nil)
		return
	}
	tskNode := "local"
	if !s.isAgentMode && nodeID != "local" {
		tskNode = nodeID
	}
	tsk := s.taskMgr.StartAsyncStreamContext(tskNode, "cron_run", "执行计划任务 "+id, func(ctx context.Context, appendLog func(string)) error {
		appendLog("正在执行计划任务 " + id + "...\n")
		rec, err := s.cm.RunNowContext(ctx, id, "manual")
		if err != nil {
			appendLog("执行失败: " + err.Error() + "\n")
			return err
		}
		if rec.OutputLog != "" {
			appendLog(rec.OutputLog + "\n")
		}
		appendLog(fmt.Sprintf("执行完成 status=%s exit=%d duration=%dms\n", rec.Status, rec.ExitCode, rec.DurationMs))
		if rec.Status != "success" {
			return fmt.Errorf("cron exited with code %d", rec.ExitCode)
		}
		return nil
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleToggleCron(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	nodeID := s.cronTargetNode(r)
	if !s.isAgentMode && nodeID != "local" && !s.cm.Exists(id) {
		s.forwardCronRaw(w, r, nodeID, nil)
		return
	}
	_ = s.cm.Toggle(id)
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleDeleteCron(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := r.PathValue("id")
	nodeID := s.cronTargetNode(r)
	if !s.isAgentMode && nodeID != "local" && !s.cm.Exists(id) {
		s.forwardCronRaw(w, r, nodeID, nil)
		return
	}
	_ = s.cm.Delete(id)
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleCronRuns(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	nodeID := s.cronTargetNode(r)
	if !s.isAgentMode && nodeID != "local" && !s.cm.Exists(id) {
		s.forwardCronRaw(w, r, nodeID, nil)
		return
	}
	runs, _ := s.cm.ListRuns(id)
	auth.WriteJSON(w, 200, 0, runs, "ok")
}

func (s *Server) handleCVEScan(w http.ResponseWriter, r *http.Request) {
	rep, err := s.cveSvc.ScanNow()
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, rep, "ok")
}

func (s *Server) handleCVELatest(w http.ResponseWriter, r *http.Request) {
	auth.WriteJSON(w, 200, 0, s.cveSvc.Latest(), "ok")
}

func (s *Server) handleCVEFix(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Package string `json:"package"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	clean, err := cve.SanitizePackages([]string{req.Package})
	if err != nil || len(clean) == 0 {
		msg := "invalid package name"
		if err != nil {
			msg = err.Error()
		}
		auth.WriteJSON(w, 400, 40001, nil, msg)
		return
	}
	pkg := clean[0]
	tsk := s.taskMgr.StartAsyncStreamContext("local", "cve_fix", "安全升级 "+pkg, func(ctx context.Context, appendLog func(string)) error {
		return s.cveSvc.FixPackageStreamContext(ctx, pkg, appendLog)
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleCVEFixAll(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	var req struct {
		Packages []string `json:"packages"`
	}
	if err := decodeBody(r, &req); err != nil && !errors.Is(err, io.EOF) {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if len(req.Packages) == 0 {
		for _, f := range s.cveSvc.Latest().OSFindings {
			if f.Scope == "os" && f.Package != "" && f.Upgradable {
				req.Packages = append(req.Packages, f.Package)
			}
		}
	}
	clean, err := cve.SanitizePackages(req.Packages)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if len(clean) == 0 {
		auth.WriteJSON(w, 400, 40001, nil, "no upgradable OS packages found")
		return
	}
	title := fmt.Sprintf("一键安全升级 (%d 个包)", len(clean))
	tsk := s.taskMgr.StartAsyncStreamContext("local", "cve_fix", title, func(ctx context.Context, appendLog func(string)) error {
		return s.cveSvc.FixPackagesStreamContext(ctx, clean, appendLog)
	})
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "operation", "local", "security", "cve_fix_all", fmt.Sprintf("%d packages", len(clean)), s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "")
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleCVEFixSecurity(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	tsk := s.taskMgr.StartAsyncStreamContext("local", "cve_fix", "升级全部可更新安全包", func(ctx context.Context, appendLog func(string)) error {
		return s.cveSvc.FixSecurityUpdatesStreamContext(ctx, appendLog)
	})
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "operation", "local", "security", "cve_fix_security", "*-security", s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "")
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleListAIProviders(w http.ResponseWriter, r *http.Request) {
	list, _ := s.aiSvc.ListProviders()
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleSaveAIProvider(w http.ResponseWriter, r *http.Request) {
	var p ai.Provider
	if err := decodeBody(r, &p); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	saved, err := s.aiSvc.SaveProvider(p)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, saved, "ok")
}

func (s *Server) handleDeleteAIProvider(w http.ResponseWriter, r *http.Request) {
	_ = s.aiSvc.DeleteProvider(r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleFetchAIModels(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProviderID string `json:"provider_id"`
		BaseURL    string `json:"base_url"`
		APIKey     string `json:"api_key"`
	}
	_ = decodeBody(r, &req)
	pid := strings.TrimSpace(req.ProviderID)
	if pid == "" {
		pid = strings.TrimSpace(r.URL.Query().Get("provider_id"))
	}
	models, err := s.aiSvc.FetchModelsWithCreds(r.Context(), pid, req.BaseURL, req.APIKey)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, models, "ok")
}

func (s *Server) handleAIChatStream(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProviderID string       `json:"provider_id"`
		Model      string       `json:"model"`
		Scene      string       `json:"scene"`
		Context    string       `json:"context"`
		Messages   []ai.Message `json:"messages"`
	}
	if err := decodeBody(r, &req); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	s.aiSvc.StreamChatWithModelContext(r.Context(), w, req.ProviderID, req.Model, req.Scene, req.Context, req.Messages)
}

func (s *Server) handleListNotifyChannels(w http.ResponseWriter, r *http.Request) {
	list, _ := s.notifySvc.ListChannels()
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleSaveNotifyChannel(w http.ResponseWriter, r *http.Request) {
	var c notify.Channel
	if err := decodeBody(r, &c); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	saved, err := s.notifySvc.SaveChannel(c)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	s.reloadTGBot()
	auth.WriteJSON(w, 200, 0, saved, "ok")
}

func (s *Server) handleDeleteNotifyChannel(w http.ResponseWriter, r *http.Request) {
	_ = s.notifySvc.DeleteChannel(r.PathValue("id"))
	s.reloadTGBot()
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleTestNotifyChannel(w http.ResponseWriter, r *http.Request) {
	if err := s.notifySvc.SendTest(r.PathValue("id"), "[Panel] 测试告警", "这是一条来自 Panel 的推送通道连通性测试消息。"); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleListAudits(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(strings.TrimSpace(q.Get("page")))
	pageSize, _ := strconv.Atoi(strings.TrimSpace(q.Get("page_size")))
	fromTS, _ := strconv.ParseInt(strings.TrimSpace(q.Get("from_ts")), 10, 64)
	toTS, _ := strconv.ParseInt(strings.TrimSpace(q.Get("to_ts")), 10, 64)
	items, total, err := s.st.QueryAudits(store.AuditFilter{
		Category: q.Get("category"),
		Module:   q.Get("module"),
		NodeID:   q.Get("node_id"),
		Query:    q.Get("q"),
		FromTS:   fromTS,
		ToTS:     toTS,
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{
		"items":     items,
		"total":     total,
		"page":      max(1, page),
		"page_size": clampAuditPageSize(pageSize),
	}, "ok")
}

func (s *Server) handleClearAudits(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	deleted, err := s.st.ClearAudits(r.URL.Query().Get("category"))
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"deleted": deleted}, "ok")
}

func clampAuditPageSize(n int) int {
	if n <= 0 {
		return 50
	}
	if n > 200 {
		return 200
	}
	return n
}

type remoteTaskCacheEntry struct {
	at    time.Time
	items []tasks.Task
}

