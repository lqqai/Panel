package api

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	cronmgr "panel/internal/agentcore/cron"
	"panel/internal/auth"
	"panel/internal/server/ai"
	"panel/internal/server/cve"
	"panel/internal/server/notify"
	"panel/internal/server/storage"
	"panel/internal/server/tasks"
	"panel/internal/store"
	"panel/internal/vault"
	"panel/internal/version"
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

func (s *Server) invalidateRemoteTasksCache() {
	s.remoteTasksMu.Lock()
	s.remoteTasksCache = nil
	s.remoteTasksMu.Unlock()
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	nodeFilter := strings.TrimSpace(q.Get("node_id"))
	status := q.Get("status")
	taskType := q.Get("task_type")
	search := q.Get("q")
	limit, _ := strconv.Atoi(strings.TrimSpace(q.Get("limit")))
	if limit <= 0 {
		limit = 40
	}
	if limit > 200 {
		limit = 200
	}
	if s.isAgentMode {
		list, _ := s.taskMgr.ListFiltered("", status, taskType, search, limit)
		auth.WriteJSON(w, 200, 0, list, "ok")
		return
	}

	merged := make([]tasks.Task, 0, limit)
	seen := make(map[string]bool)
	addTask := func(t tasks.Task) {
		if t.ID == "" || seen[t.ID] {
			return
		}
		seen[t.ID] = true
		merged = append(merged, t)
	}

	if localList, err := s.taskMgr.ListFiltered(nodeFilter, status, taskType, search, limit); err == nil {
		for _, t := range localList {
			addTask(t)
		}
	}

	var remoteTargets []string
	if nodeFilter != "" && nodeFilter != "all" && nodeFilter != "local" {
		remoteTargets = []string{nodeFilter}
	} else if nodeFilter == "" || nodeFilter == "all" {
		remoteTargets = s.hub.OnlineNodeIDs()
	}

	if len(remoteTargets) > 0 {
		rqs := url.Values{}
		rqs.Set("limit", strconv.Itoa(limit))
		if status != "" {
			rqs.Set("status", status)
		}
		if taskType != "" {
			rqs.Set("task_type", taskType)
		}
		if search != "" {
			rqs.Set("q", search)
		}
		remotePath := "/api/v1/tasks?" + rqs.Encode()

		useCache := status == "" && taskType == "" && search == ""
		var mu sync.Mutex
		var wg sync.WaitGroup
		for _, nid := range remoteTargets {
			if useCache {
				s.remoteTasksMu.Lock()
				ent, ok := s.remoteTasksCache[nid]
				s.remoteTasksMu.Unlock()
				if ok && time.Since(ent.at) < 2500*time.Millisecond {
					mu.Lock()
					for _, t := range ent.items {
						addTask(t)
					}
					mu.Unlock()
					continue
				}
			}
			wg.Add(1)
			go func(id string) {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(r.Context(), 1500*time.Millisecond)
				defer cancel()
				resp, err := s.hub.ForwardWithOptions(ctx, id, http.MethodGet, remotePath, map[string]string{"X-Panel-Role": "admin"}, nil, 1500*time.Millisecond)
				if err != nil || resp.Status >= 400 {
					return
				}
				var env struct {
					Data []tasks.Task `json:"data"`
				}
				if json.Unmarshal(resp.Body, &env) != nil {
					return
				}
				copied := make([]tasks.Task, len(env.Data))
				for i, t := range env.Data {
					t.NodeID = id
					copied[i] = t
				}
				if useCache {
					s.remoteTasksMu.Lock()
					if s.remoteTasksCache == nil {
						s.remoteTasksCache = make(map[string]remoteTaskCacheEntry)
					}
					s.remoteTasksCache[id] = remoteTaskCacheEntry{at: time.Now(), items: copied}
					s.remoteTasksMu.Unlock()
				}
				mu.Lock()
				for _, t := range copied {
					addTask(t)
				}
				mu.Unlock()
			}(nid)
		}
		wg.Wait()
	}

	sort.Slice(merged, func(i, j int) bool {
		return merged[i].StartedAt > merged[j].StartedAt
	})
	if len(merged) > limit {
		merged = merged[:limit]
	}
	auth.WriteJSON(w, 200, 0, merged, "ok")
}

func (s *Server) handleClearTasks(w http.ResponseWriter, r *http.Request) {
	s.invalidateRemoteTasksCache()
	_ = s.taskMgr.ClearFinished()
	if !s.isAgentMode {
		online := s.hub.OnlineNodeIDs()
		var wg sync.WaitGroup
		for _, nid := range online {
			wg.Add(1)
			go func(id string) {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
				defer cancel()
				_, _ = s.hub.ForwardWithOptions(ctx, id, http.MethodDelete, "/api/v1/tasks", map[string]string{"X-Panel-Role": "admin"}, nil, 2*time.Second)
			}(nid)
		}
		wg.Wait()
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleCancelTask(w http.ResponseWriter, r *http.Request) {
	s.invalidateRemoteTasksCache()
	id := r.PathValue("id")
	if s.isAgentMode {
		if err := s.taskMgr.Cancel(id); err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
		auth.WriteJSON(w, 200, 0, nil, "ok")
		return
	}
	targetNode := strings.TrimSpace(r.URL.Query().Get("node_id"))
	if targetNode == "" {
		targetNode = strings.TrimSpace(r.Header.Get("X-Node-ID"))
	}
	if targetNode != "" && targetNode != "local" {
		resp, err := s.hub.ForwardWithOptions(r.Context(), targetNode, http.MethodPost, "/api/v1/tasks/"+url.PathEscape(id)+"/cancel", map[string]string{"X-Panel-Role": "admin"}, nil, 10*time.Second)
		if err != nil {
			auth.WriteJSON(w, http.StatusBadGateway, 50201, nil, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(resp.Status)
		_, _ = w.Write(resp.Body)
		return
	}
	if err := s.taskMgr.Cancel(id); err == nil {
		auth.WriteJSON(w, 200, 0, nil, "ok")
		return
	}
	// Fallback: search connected remote agents when node_id wasn't specified.
	for _, nid := range s.hub.OnlineNodeIDs() {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		resp, err := s.hub.ForwardWithOptions(ctx, nid, http.MethodPost, "/api/v1/tasks/"+url.PathEscape(id)+"/cancel", map[string]string{"X-Panel-Role": "admin"}, nil, 3*time.Second)
		cancel()
		if err == nil && resp.Status == http.StatusOK {
			auth.WriteJSON(w, 200, 0, nil, "ok")
			return
		}
	}
	auth.WriteJSON(w, 400, 40001, nil, "task is not running")
}

func isMaskedProxyValue(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "••••••••" || strings.Contains(s, "•••") || strings.Contains(strings.ToUpper(s), "%E2%80%A2%E2%80%A2%E2%80%A2") {
		return true
	}
	if u, err := url.Parse(s); err == nil && u.User != nil {
		if pw, ok := u.User.Password(); ok && (strings.Contains(pw, "••") || pw == "***") {
			return true
		}
		if strings.Contains(u.User.Username(), "••") {
			return true
		}
	}
	return false
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	all, _ := s.st.GetAllSettings()
	if rawProxy, ok := all["outbound_proxy"]; ok && rawProxy != "" && rawProxy != "••••••••" {
		if u, err := url.Parse(rawProxy); err == nil && u.User != nil {
			u.User = url.UserPassword("•••", "•••")
			all["outbound_proxy"] = strings.ReplaceAll(u.String(), "%E2%80%A2", "•")
		}
	}
	auth.WriteJSON(w, 200, 0, all, "ok")
}

var allowedSettingKeys = map[string]bool{
	"panel_name":              true,
	"theme":                   true,
	"panel_lang":              true,
	"network_region":          true,
	"sync_docker_mirrors":     true,
	"outbound_proxy":          true,
	"entrance_code":           true,
	"ip_whitelist":            true,
	"trusted_proxies":         true,
	"panel_https":             true,
	"panel_https_cert_id":     true,
	"block_unmatched_domains": true,
	"block_private_outbound":  true,
	"fw_protect_15s":          true,
	"metrics_retention_days":  true,
	"audit_retention_days":    true,
	"monitor_retention_days":  true,
	"alert_enabled":           true,
	"alert_cpu_threshold":     true,
	"alert_mem_threshold":     true,
	"alert_disk_threshold":    true,
	"alert_consec_count":      true,
	"alert_cert_days":         true,
	"alert_panel_cert_days":   true,
	"alert_node_expire_days":  true,
	"alert_notify_recovery":   true,
	"alert_container_exit":    true,
	"geoip_provider":          true,
	"appstore_sources":        true,
	"ai_alert_analysis":       true,
	"ai_allow_dangerous_exec": true,
	"ai_inspect_enabled":      true,
	"ai_inspect_schedule":     true,
	"ai_inspect_hour":         true,
	"fleet_ping_targets":      true,
	"asset_fx_rates":          true,
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var kv map[string]string
	if err := decodeBody(r, &kv); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	for k, v := range kv {
		if !allowedSettingKeys[k] {
			auth.WriteJSON(w, 400, 40001, nil, "unsupported setting key: "+k)
			return
		}
		if k == "geoip_provider" {
			norm := normalizeGeoProvider(v)
			if norm == "" {
				auth.WriteJSON(w, 400, 40001, nil, "geoip_provider must be one of: none, ipinfo, ip-api, geojs")
				return
			}
			kv[k] = norm
			s.clearNegativeGeoCache()
		}
		if k == "monitor_retention_days" || k == "audit_retention_days" || k == "metrics_retention_days" || k == "alert_node_expire_days" {
			n, err := strconv.Atoi(strings.TrimSpace(v))
			maxDays := 3650
			if k == "alert_node_expire_days" {
				maxDays = 365
			}
			if err != nil || n < 1 || n > maxDays {
				auth.WriteJSON(w, 400, 40001, nil, fmt.Sprintf("%s must be an integer between 1 and %d", k, maxDays))
				return
			}
			kv[k] = strconv.Itoa(n)
		}
		if k == "appstore_sources" {
			var list []string
			if err := json.Unmarshal([]byte(strings.TrimSpace(v)), &list); err != nil {
				auth.WriteJSON(w, 400, 40001, nil, "appstore_sources must be a JSON string array")
				return
			}
			for _, u := range list {
				pu, perr := url.Parse(strings.TrimSpace(u))
				if perr != nil || (pu.Scheme != "http" && pu.Scheme != "https") || pu.Host == "" {
					auth.WriteJSON(w, 400, 40001, nil, "appstore_sources contains invalid URL: "+u)
					return
				}
			}
		}
		if k == "ip_whitelist" || k == "trusted_proxies" {
			tr := strings.TrimSpace(v)
			if tr != "" {
				var list []string
				if err := json.Unmarshal([]byte(tr), &list); err != nil {
					auth.WriteJSON(w, 400, 40001, nil, k+" must be a JSON string array")
					return
				}
				for _, entry := range list {
					e := strings.TrimSpace(entry)
					if e == "" {
						continue
					}
					if strings.Contains(e, "/") {
						if _, _, cerr := net.ParseCIDR(e); cerr != nil {
							auth.WriteJSON(w, 400, 40001, nil, k+" contains invalid CIDR: "+entry)
							return
						}
					} else if net.ParseIP(e) == nil {
						auth.WriteJSON(w, 400, 40001, nil, k+" contains invalid IP: "+entry)
						return
					}
				}
			}
		}
		if k == "outbound_proxy" && strings.TrimSpace(v) != "" && !isMaskedProxyValue(v) {
			pu, perr := url.Parse(strings.TrimSpace(v))
			scheme := ""
			if pu != nil {
				scheme = strings.ToLower(pu.Scheme)
			}
			if perr != nil || pu.Host == "" || (scheme != "http" && scheme != "https" && scheme != "socks5" && scheme != "socks5h") {
				auth.WriteJSON(w, 400, 40001, nil, "outbound_proxy must be a valid http(s):// or socks5(h):// URL")
				return
			}
		}
	}
	for k, v := range kv {
		if k == "entrance_code" {
			v = strings.Trim(strings.TrimSpace(v), "/")
		}
		if k == "outbound_proxy" {
			if isMaskedProxyValue(v) {
				continue
			}
			_ = s.st.SetSetting(k, strings.TrimSpace(v), strings.TrimSpace(v) != "")
			continue
		}
		_ = s.st.SetSetting(k, v, false)
	}
	if ent, ok := kv["entrance_code"]; ok {
		clean := strings.Trim(strings.TrimSpace(ent), "/")
		if clean != "" {
			s.setEntranceCookie(w, r, clean)
		}
		if s.isAgentMode {
			_ = s.st.SetSetting("local_auth_override", "true", false)
		}
	}
	if certID, ok := kv["panel_https_cert_id"]; ok {
		cleanID := strings.TrimSpace(certID)
		if cleanID != "" {
			if err := SyncPanelCertFromDB(s.st, cleanID); err != nil {
				auth.WriteJSON(w, 400, 40001, nil, err.Error())
				return
			}
			s.reloadTLS()
		}
	}
	if reg, ok := kv["network_region"]; ok && kv["sync_docker_mirrors"] == "true" {
		if reg == "cn" {
			_ = s.dm.WriteDaemonMirrors([]string{"https://docker.1ms.run"})
		} else {
			_ = s.dm.WriteDaemonMirrors(nil)
		}
	}
	_, hasReg := kv["network_region"]
	_, hasEnt := kv["entrance_code"]
	pv, hasProxy := kv["outbound_proxy"]
	if hasReg || hasEnt || (hasProxy && !isMaskedProxyValue(pv)) {
		s.syncAllOnlineNodesConfig()
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.GetPrincipal(r)
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if msg := validatePasswordMsg(req.NewPassword); msg != "" {
		auth.WriteJSON(w, 400, 40001, nil, msg)
		return
	}
	var curHash string
	if err := s.st.DB.QueryRow(`SELECT password_hash FROM users WHERE id=?`, p.UserID).Scan(&curHash); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "user not found")
		return
	}
	if !store.VerifyPassword(req.CurrentPassword, curHash) {
		auth.WriteJSON(w, 401, 40101, nil, "current password is incorrect")
		return
	}
	_, _ = s.st.DB.Exec(`UPDATE users SET password_hash=?, updated_at=? WHERE id=?`, store.HashPassword(req.NewPassword), time.Now().Unix(), p.UserID)
	_, _ = s.st.DB.Exec(`DELETE FROM sessions WHERE user_id=? AND id != ?`, p.UserID, p.SessionID)
	_ = os.Remove(filepath.Join(s.st.DataDir, "init_admin.txt"))
	if p.Username == "admin" {
		if s.isAgentMode {
			_ = s.st.SetSetting("local_auth_override", "true", false)
		} else {
			s.syncAllOnlineNodesConfig()
		}
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleExportMigration(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	var req struct {
		Passphrase string `json:"passphrase"`
	}
	if b, rerr := io.ReadAll(io.LimitReader(r.Body, 4096)); rerr == nil && len(strings.TrimSpace(string(b))) > 0 {
		_ = json.Unmarshal(b, &req)
	}
	passphrase := req.Passphrase
	if passphrase == "" {
		passphrase = r.FormValue("passphrase")
	}
	if len(passphrase) < 8 {
		auth.WriteJSON(w, 400, 40001, nil, "migration export requires a passphrase of at least 8 characters")
		return
	}

	now := time.Now().Unix()
	tmpDir, err := os.MkdirTemp("", "panel-export-*")
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer os.RemoveAll(tmpDir)

	dbSnap := filepath.Join(tmpDir, "panel.db")
	if err := s.st.SafeBackup(dbSnap); err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	manifestBytes, _ := json.Marshal(map[string]any{
		"format":         1,
		"app_version":    version.Version,
		"schema_version": store.CurrentSchemaVersion,
		"exported_at":    now,
	})
	manifestPath := filepath.Join(tmpDir, "manifest.json")
	if err := os.WriteFile(manifestPath, manifestBytes, 0o600); err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	rawTarPath := filepath.Join(os.TempDir(), fmt.Sprintf("panel-migration-raw-%d-%s.tar.gz", now, vault.RandomHex(6)))
	defer os.Remove(rawTarPath)
	encPath := filepath.Join(os.TempDir(), fmt.Sprintf("panel-migration-%d-%s.pmig", now, vault.RandomHex(6)))
	defer os.Remove(encPath)

	srcList := []string{dbSnap, manifestPath}
	if kp := vault.KeyFilePath(s.st.DataDir); fileExists(kp) {
		srcList = append(srcList, kp)
	}
	if certsDir := filepath.Join(s.st.DataDir, "certs"); fileExists(certsDir) {
		srcList = append(srcList, certsDir)
	}
	for _, fn := range []string{"panel-acme.crt", "panel-acme.key", "panel-tls.crt", "panel-tls.key"} {
		if fp := filepath.Join(s.st.DataDir, fn); fileExists(fp) {
			srcList = append(srcList, fp)
		}
	}
	if err := s.fm.Compress(srcList, rawTarPath); err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	if err := storage.EncryptFileWithPassphrase(passphrase, rawTarPath, encPath); err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	serveSafeAttachment(w, r, encPath, fmt.Sprintf("panel-migration-%d.pmig", now))
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func copyStreamFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, cerr := io.Copy(out, in)
	if err := out.Close(); err != nil && cerr == nil {
		cerr = err
	}
	return cerr
}

func (s *Server) replacePanelDataDir(stageDir, dbSrc string) error {
	dbSchemaVer, err := store.ReadSchemaVersion(dbSrc)
	if err != nil {
		return fmt.Errorf("invalid panel.db schema: %w", err)
	}
	if dbSchemaVer > store.CurrentSchemaVersion {
		return fmt.Errorf("database schema version %d is newer than supported version %d", dbSchemaVer, store.CurrentSchemaVersion)
	}

	stagedDB := filepath.Join(s.st.DataDir, "panel.db.restore.tmp")
	if err := copyStreamFile(dbSrc, stagedDB, 0o600); err != nil {
		_ = os.Remove(stagedDB)
		return err
	}

	bakDir := filepath.Join(s.st.DataDir, "backups", fmt.Sprintf("pre-restore-%d", time.Now().Unix()))
	if err := os.MkdirAll(bakDir, 0o700); err != nil {
		_ = os.Remove(stagedDB)
		return err
	}
	bakDB := filepath.Join(bakDir, "panel.db")
	if err := s.st.SafeBackup(bakDB); err != nil {
		_ = os.Remove(stagedDB)
		return fmt.Errorf("pre-restore backup failed: %w", err)
	}
	liveKeyPath := vault.KeyFilePath(s.st.DataDir)
	bakKeyPath := filepath.Join(bakDir, "master.key")
	hadKey := fileExists(liveKeyPath)
	if hadKey {
		if err := copyStreamFile(liveKeyPath, bakKeyPath, 0o600); err != nil {
			_ = os.Remove(stagedDB)
			return fmt.Errorf("backup master.key failed: %w", err)
		}
	}
	if certsLive := filepath.Join(s.st.DataDir, "certs"); fileExists(certsLive) {
		_ = copyDirTree(certsLive, filepath.Join(bakDir, "certs"))
	}
	for _, fn := range []string{"panel-acme.crt", "panel-acme.key", "panel-tls.crt", "panel-tls.key"} {
		if fp := filepath.Join(s.st.DataDir, fn); fileExists(fp) {
			mode := os.FileMode(0o600)
			if strings.HasSuffix(fn, ".crt") {
				mode = 0o644
			}
			_ = copyStreamFile(fp, filepath.Join(bakDir, fn), mode)
		}
	}

	_ = s.st.Close()
	_ = os.Remove(filepath.Join(s.st.DataDir, "panel.db-wal"))
	_ = os.Remove(filepath.Join(s.st.DataDir, "panel.db-shm"))
	liveDB := filepath.Join(s.st.DataDir, "panel.db")
	if err := os.Rename(stagedDB, liveDB); err != nil {
		_ = os.Remove(stagedDB)
		_ = copyStreamFile(bakDB, liveDB, 0o600)
		return err
	}

	newKeySrc := filepath.Join(stageDir, "master.key")
	if !fileExists(newKeySrc) {
		newKeySrc = filepath.Join(stageDir, "vault.key")
	}
	if fileExists(newKeySrc) {
		if err := copyStreamFile(newKeySrc, liveKeyPath, 0o600); err != nil {
			_ = copyStreamFile(bakDB, liveDB, 0o600)
			if hadKey {
				_ = copyStreamFile(bakKeyPath, liveKeyPath, 0o600)
			}
			return fmt.Errorf("replace master.key failed: %w", err)
		}
	}
	if certsSrc := filepath.Join(stageDir, "certs"); fileExists(certsSrc) {
		_ = filepath.Walk(certsSrc, func(cur string, info os.FileInfo, werr error) error {
			if werr != nil || info.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(certsSrc, cur)
			return copyStreamFile(cur, filepath.Join(s.st.DataDir, "certs", rel), 0o600)
		})
	}
	for _, fn := range []string{"panel-acme.crt", "panel-acme.key", "panel-tls.crt", "panel-tls.key"} {
		if sp := filepath.Join(stageDir, fn); fileExists(sp) {
			mode := os.FileMode(0o600)
			if strings.HasSuffix(fn, ".crt") {
				mode = 0o644
			}
			_ = copyStreamFile(sp, filepath.Join(s.st.DataDir, fn), mode)
		}
	}
	return nil
}

func (s *Server) handleImportMigration(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 512<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	f, _, err := r.FormFile("bundle")
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	defer f.Close()

	tmpDir, err := os.MkdirTemp("", "panel-migrate-*")
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer os.RemoveAll(tmpDir)

	upFile, uerr := os.CreateTemp("", "panel-mig-upload-*")
	if uerr != nil {
		auth.WriteJSON(w, 500, 50001, nil, uerr.Error())
		return
	}
	upPath := upFile.Name()
	defer os.Remove(upPath)
	const maxUploadBytes = int64(512 << 20)
	un, ucerr := io.Copy(upFile, io.LimitReader(f, maxUploadBytes+1))
	_ = upFile.Close()
	if ucerr != nil {
		auth.WriteJSON(w, 400, 40001, nil, ucerr.Error())
		return
	}
	if un > maxUploadBytes {
		auth.WriteJSON(w, 400, 40001, nil, "migration bundle exceeds 512 MiB limit")
		return
	}

	tarPath := upPath
	passphrase := r.FormValue("passphrase")
	if storage.IsPassphraseEncrypted(upPath) {
		if passphrase == "" {
			auth.WriteJSON(w, 400, 40001, nil, "passphrase is required for encrypted migration bundle")
			return
		}
		decPath := upPath + ".tar.gz"
		defer os.Remove(decPath)
		if derr := storage.DecryptFileWithPassphrase(passphrase, upPath, decPath); derr != nil {
			auth.WriteJSON(w, 400, 40001, nil, "invalid passphrase or corrupted migration bundle")
			return
		}
		tarPath = decPath
	} else if r.FormValue("allow_legacy") != "true" {
		auth.WriteJSON(w, 400, 40001, nil, "unencrypted legacy migration bundle requires allow_legacy=true")
		return
	}

	tf, terr := os.Open(tarPath)
	if terr != nil {
		auth.WriteJSON(w, 500, 50001, nil, terr.Error())
		return
	}
	defer tf.Close()

	gz, err := gzip.NewReader(tf)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, "invalid gzip migration bundle")
		return
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	const maxTotalExtract = int64(1 << 30)
	var totalWritten int64
	hasDB := false
	for {
		hdr, terr := tr.Next()
		if terr == io.EOF {
			break
		}
		if terr != nil {
			auth.WriteJSON(w, 400, 40001, nil, terr.Error())
			return
		}
		if hdr.Typeflag != tar.TypeDir && hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			continue
		}
		clean := filepath.Clean(hdr.Name)
		if clean == "." || strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
			continue
		}
		dst := filepath.Join(tmpDir, clean)
		rel, rerr := filepath.Rel(tmpDir, dst)
		if rerr != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		if hdr.Typeflag == tar.TypeDir {
			_ = os.MkdirAll(dst, 0o755)
			continue
		}
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		out, oerr := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if oerr != nil {
			auth.WriteJSON(w, 500, 50001, nil, oerr.Error())
			return
		}
		rem := maxTotalExtract - totalWritten
		if rem <= 0 {
			_ = out.Close()
			auth.WriteJSON(w, 400, 40001, nil, "migration bundle exceeds maximum extracted size (1 GiB)")
			return
		}
		n, cerr := io.Copy(out, io.LimitReader(tr, rem+1))
		_ = out.Close()
		if cerr != nil {
			auth.WriteJSON(w, 400, 40001, nil, cerr.Error())
			return
		}
		totalWritten += n
		if totalWritten > maxTotalExtract {
			auth.WriteJSON(w, 400, 40001, nil, "migration bundle exceeds maximum extracted size (1 GiB)")
			return
		}
		if filepath.ToSlash(clean) == "panel.db" {
			hasDB = true
		}
	}
	if !hasDB {
		auth.WriteJSON(w, 400, 40001, nil, "migration bundle missing root panel.db")
		return
	}
	dbSrc := filepath.Join(tmpDir, "panel.db")
	magic := make([]byte, 16)
	if df, derr := os.Open(dbSrc); derr == nil {
		_, _ = io.ReadFull(df, magic)
		_ = df.Close()
	}
	if string(magic) != "SQLite format 3\x00" {
		auth.WriteJSON(w, 400, 40001, nil, "invalid panel.db SQLite header")
		return
	}

	var manifest struct {
		SchemaVersion int `json:"schema_version"`
	}
	if mb, merr := os.ReadFile(filepath.Join(tmpDir, "manifest.json")); merr == nil {
		if jerr := json.Unmarshal(mb, &manifest); jerr != nil {
			auth.WriteJSON(w, 400, 40001, nil, "invalid migration manifest.json")
			return
		}
		if manifest.SchemaVersion > store.CurrentSchemaVersion {
			auth.WriteJSON(w, 400, 40001, nil, fmt.Sprintf("migration bundle schema version %d is newer than supported version %d", manifest.SchemaVersion, store.CurrentSchemaVersion))
			return
		}
	}
	dbVer, verr := store.ReadSchemaVersion(dbSrc)
	if verr != nil {
		auth.WriteJSON(w, 400, 40001, nil, "failed to verify panel.db schema version: "+verr.Error())
		return
	}
	if dbVer > store.CurrentSchemaVersion {
		auth.WriteJSON(w, 400, 40001, nil, fmt.Sprintf("panel.db schema version %d is newer than supported version %d", dbVer, store.CurrentSchemaVersion))
		return
	}
	if manifest.SchemaVersion > 0 && dbVer > 0 && manifest.SchemaVersion != dbVer {
		auth.WriteJSON(w, 400, 40001, nil, fmt.Sprintf("migration manifest schema version %d does not match panel.db version %d", manifest.SchemaVersion, dbVer))
		return
	}

	if err := s.replacePanelDataDir(tmpDir, dbSrc); err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}

	auth.WriteJSON(w, 200, 0, map[string]string{"message": "restored, restarting panel..."}, "ok")
	go func() {
		time.Sleep(600 * time.Millisecond)
		s.exitFn()
	}()
}

func (s *Server) handleGetTuning(w http.ResponseWriter, r *http.Request) {
	bbr := false
	ipForward := false
	tz := "UTC"
	swappiness := 60
	if runtime.GOOS == "linux" {
		if out, err := exec.Command("sysctl", "-n", "net.ipv4.tcp_congestion_control").Output(); err == nil {
			bbr = strings.TrimSpace(string(out)) == "bbr"
		}
		if out, err := exec.Command("sysctl", "-n", "net.ipv4.ip_forward").Output(); err == nil {
			ipForward = strings.TrimSpace(string(out)) == "1"
		}
		if out, err := exec.Command("sysctl", "-n", "vm.swappiness").Output(); err == nil {
			if v, perr := strconv.Atoi(strings.TrimSpace(string(out))); perr == nil {
				swappiness = v
			}
		}
		if out, err := exec.Command("timedatectl", "show", "-p", "Timezone", "--value").Output(); err == nil {
			tz = strings.TrimSpace(string(out))
		}
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"bbr": bbr, "ip_forward": ipForward, "ulimit": true, "timezone": tz, "swappiness": swappiness}, "ok")
}

func (s *Server) handlePutTuning(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BBR        *bool  `json:"bbr"`
		IPForward  *bool  `json:"ip_forward"`
		Ulimit     *bool  `json:"ulimit"`
		Swappiness *int   `json:"swappiness"`
		Timezone   string `json:"timezone"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if runtime.GOOS == "linux" {
		if req.BBR != nil && *req.BBR {
			_ = exec.Command("sysctl", "-w", "net.core.default_qdisc=fq", "net.ipv4.tcp_congestion_control=bbr").Run()
		}
		if req.IPForward != nil {
			v := "0"
			if *req.IPForward {
				v = "1"
			}
			_ = exec.Command("sysctl", "-w", "net.ipv4.ip_forward="+v).Run()
		}
		if req.Ulimit != nil && *req.Ulimit {
			_ = exec.Command("sysctl", "-w", "fs.file-max=1048576").Run()
		}
		if req.Swappiness != nil && *req.Swappiness >= 0 && *req.Swappiness <= 100 {
			_ = exec.Command("sysctl", "-w", fmt.Sprintf("vm.swappiness=%d", *req.Swappiness)).Run()
		}
		if req.Timezone != "" {
			_ = exec.Command("timedatectl", "set-timezone", req.Timezone).Run()
		}
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}
