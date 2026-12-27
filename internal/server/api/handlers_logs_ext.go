package api

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"panel/internal/agentcore/logs"
	"panel/internal/auth"
	"panel/internal/server/automation"
)

func (s *Server) registerLogExtRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/logs/export", s.handleLogExport)
	reg("GET /api/v1/logs/saved-queries", s.handleListLogSavedQueries)
	reg("POST /api/v1/logs/saved-queries", s.handleSaveLogQuery)
	reg("DELETE /api/v1/logs/saved-queries/{id}", s.handleDeleteLogQuery)
	reg("GET /api/v1/logs/alert-rules", s.handleListLogAlertRules)
	reg("POST /api/v1/logs/alert-rules", s.handleSaveLogAlertRule)
	reg("PUT /api/v1/logs/alert-rules/{id}", s.handleSaveLogAlertRule)
	reg("DELETE /api/v1/logs/alert-rules/{id}", s.handleDeleteLogAlertRule)
}

func (s *Server) handleLogTailWS(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	sourceType := strings.TrimSpace(q.Get("source_type"))
	source := strings.TrimSpace(q.Get("source"))
	keyword := strings.ToLower(strings.TrimSpace(q.Get("q")))
	levelFilter := strings.ToLower(strings.TrimSpace(q.Get("level")))
	viewer, scope := logRequestRestrictions(r)
	if viewer && (sourceType == logs.TypeAgent || strings.HasPrefix(strings.ToLower(source), "panel-")) {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "viewer cannot read panel service logs")
		return
	}
	if len(scope) > 0 && sourceType == logs.TypeDocker {
		ok := false
		for _, sc := range scope {
			if sc == "*" || strings.EqualFold(sc, source) {
				ok = true
				break
			}
		}
		if !ok {
			auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "container log not permitted")
			return
		}
	}

	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go func() {
		for {
			if _, _, rerr := conn.ReadMessage(); rerr != nil {
				cancel()
				return
			}
		}
	}()

	err = logService().Tail(ctx, sourceType, source, func(e logs.Entry) {
		if levelFilter != "" && !strings.EqualFold(e.Level, levelFilter) {
			return
		}
		if keyword != "" && !strings.Contains(strings.ToLower(e.Message), keyword) {
			return
		}
		if viewer {
			e.Message = redactLogSecrets(e.Message)
		}
		b, _ := json.Marshal(e)
		_ = conn.WriteMessage(websocket.TextMessage, b)
	})
	if err != nil {
		b, _ := json.Marshal(map[string]string{"error": err.Error()})
		_ = conn.WriteMessage(websocket.TextMessage, b)
	}
}

func (s *Server) handleLogExport(w http.ResponseWriter, r *http.Request) {
	q, err := logs.ParseQuery(r.URL.Query(), time.Now())
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if q.Limit <= 0 || q.Limit > 1000 {
		q.Limit = 500
	}
	viewer, scope := logRequestRestrictions(r)
	q.ExcludeSensitive = viewer
	q.ContainerScope = scope
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	res := logService().Search(ctx, q)
	if viewer {
		redactLogEntries(res.Items)
	}
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	switch format {
	case "json":
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="panel-logs.json"`)
		_ = json.NewEncoder(w).Encode(res.Items)
	case "csv":
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="panel-logs.csv"`)
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{"ts", "source_type", "source", "level", "message"})
		for _, it := range res.Items {
			_ = cw.Write([]string{time.UnixMilli(it.TS).Format(time.RFC3339), it.Type, it.Source, it.Level, it.Message})
		}
		cw.Flush()
	default:
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="panel-logs.log"`)
		for _, it := range res.Items {
			_, _ = fmt.Fprintf(w, "%s [%s] %s/%s: %s\n", time.UnixMilli(it.TS).Format(time.RFC3339), it.Level, it.Type, it.Source, it.Message)
		}
	}
}

func (s *Server) handleListLogSavedQueries(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, name, query_json, created_by, created_at FROM log_saved_queries ORDER BY created_at DESC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, qj, cb string
		var ca int64
		if rows.Scan(&id, &name, &qj, &cb, &ca) == nil {
			out = append(out, map[string]any{"id": id, "name": name, "query_json": qj, "created_by": cb, "created_at": ca})
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleSaveLogQuery(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name      string `json:"name"`
		QueryJSON string `json:"query_json"`
	}
	if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "name is required")
		return
	}
	_, uname := s.actor(r)
	id := newID("lsq")
	_, err := s.st.DB.Exec(`INSERT INTO log_saved_queries(id, name, query_json, created_by, created_at) VALUES (?,?,?,?,?)`,
		id, strings.TrimSpace(req.Name), req.QueryJSON, uname, time.Now().Unix())
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"id": id}, "ok")
}

func (s *Server) handleDeleteLogQuery(w http.ResponseWriter, r *http.Request) {
	_, _ = s.st.DB.Exec(`DELETE FROM log_saved_queries WHERE id=?`, r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleListLogAlertRules(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, name, node_id, sources_json, pattern, is_regex, level_filter, threshold_count, window_sec, cooldown_sec, enabled, last_triggered_at, created_at FROM log_alert_rules ORDER BY created_at DESC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, nid, sj, pat, lvl string
		var isRe, thresh, win, cd, en int
		var lastTrig, ca int64
		if rows.Scan(&id, &name, &nid, &sj, &pat, &isRe, &lvl, &thresh, &win, &cd, &en, &lastTrig, &ca) == nil {
			out = append(out, map[string]any{
				"id": id, "name": name, "node_id": nid, "sources_json": sj, "pattern": pat,
				"is_regex": isRe == 1, "level_filter": lvl, "threshold_count": thresh,
				"window_sec": win, "cooldown_sec": cd, "enabled": en == 1,
				"last_triggered_at": lastTrig, "created_at": ca,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleSaveLogAlertRule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID             string `json:"id"`
		Name           string `json:"name"`
		NodeID         string `json:"node_id"`
		SourcesJSON    string `json:"sources_json"`
		Pattern        string `json:"pattern"`
		IsRegex        bool   `json:"is_regex"`
		LevelFilter    string `json:"level_filter"`
		ThresholdCount int    `json:"threshold_count"`
		WindowSec      int    `json:"window_sec"`
		CooldownSec    int    `json:"cooldown_sec"`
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
	req.Pattern = strings.TrimSpace(req.Pattern)
	if req.Name == "" || req.Pattern == "" {
		auth.WriteJSON(w, 400, 40001, nil, "name and pattern are required")
		return
	}
	if req.IsRegex {
		if _, err := regexp.Compile(req.Pattern); err != nil {
			auth.WriteJSON(w, 400, 40001, nil, "invalid regex: "+err.Error())
			return
		}
	}
	if req.NodeID == "" {
		req.NodeID = "local"
	}
	if req.SourcesJSON == "" {
		req.SourcesJSON = "[]"
	}
	if req.ThresholdCount <= 0 {
		req.ThresholdCount = 1
	}
	if req.WindowSec <= 0 {
		req.WindowSec = 300
	}
	if req.CooldownSec <= 0 {
		req.CooldownSec = 900
	}
	reInt, enInt := 0, 1
	if req.IsRegex {
		reInt = 1
	}
	if req.Enabled != nil && !*req.Enabled {
		enInt = 0
	}
	if req.ID != "" {
		_, err := s.st.DB.Exec(`UPDATE log_alert_rules SET name=?, node_id=?, sources_json=?, pattern=?, is_regex=?, level_filter=?, threshold_count=?, window_sec=?, cooldown_sec=?, enabled=? WHERE id=?`,
			req.Name, req.NodeID, req.SourcesJSON, req.Pattern, reInt, req.LevelFilter, req.ThresholdCount, req.WindowSec, req.CooldownSec, enInt, req.ID)
		if err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
		auth.WriteJSON(w, 200, 0, map[string]string{"id": req.ID}, "ok")
		return
	}
	id := newID("lar")
	_, err := s.st.DB.Exec(`INSERT INTO log_alert_rules(id, name, node_id, sources_json, pattern, is_regex, level_filter, threshold_count, window_sec, cooldown_sec, enabled, created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, req.Name, req.NodeID, req.SourcesJSON, req.Pattern, reInt, req.LevelFilter, req.ThresholdCount, req.WindowSec, req.CooldownSec, enInt, time.Now().Unix())
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"id": id}, "ok")
}

func (s *Server) handleDeleteLogAlertRule(w http.ResponseWriter, r *http.Request) {
	_, _ = s.st.DB.Exec(`DELETE FROM log_alert_rules WHERE id=?`, r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) startLogAlertScheduler() {
	if s.isAgentMode {
		return
	}
	s.safeTicker("log_alerts", 60*time.Second, func() {
		s.evaluateLogAlertRules()
	})
}

func (s *Server) evaluateLogAlertRules() {
	rows, err := s.st.DB.Query(`SELECT id, name, node_id, pattern, is_regex, level_filter, threshold_count, window_sec, cooldown_sec, last_triggered_at FROM log_alert_rules WHERE enabled=1`)
	if err != nil {
		return
	}
	type ruleRow struct {
		id, name, nodeID, pattern, level string
		isRe                             bool
		thresh, win, cd                  int
		lastTrig                         int64
	}
	var rules []ruleRow
	for rows.Next() {
		var r ruleRow
		var reInt int
		if rows.Scan(&r.id, &r.name, &r.nodeID, &r.pattern, &reInt, &r.level, &r.thresh, &r.win, &r.cd, &r.lastTrig) == nil {
			r.isRe = reInt == 1
			rules = append(rules, r)
		}
	}
	_ = rows.Close()
	if len(rules) == 0 {
		return
	}
	now := time.Now()
	for _, r := range rules {
		if r.lastTrig > 0 && now.Unix()-r.lastTrig < int64(r.cd) {
			continue
		}
		q := logs.Query{
			FromMs:  now.Add(-time.Duration(r.win) * time.Second).UnixMilli(),
			ToMs:    now.UnixMilli(),
			Limit:   200,
			Keyword: r.pattern,
		}
		if r.level != "" {
			q.Levels = map[string]bool{strings.ToLower(r.level): true}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		res := logService().Search(ctx, q)
		cancel()
		if res.Total >= r.thresh {
			_, _ = s.st.DB.Exec(`UPDATE log_alert_rules SET last_triggered_at=? WHERE id=?`, now.Unix(), r.id)
			title := fmt.Sprintf("[Panel Alert] 日志告警命中: %s", r.name)
			msg := fmt.Sprintf("过去 %ds 内命中关键字 %q 共 %d 次（阈值 %d）", r.win, r.pattern, res.Total, r.thresh)
			s.notifySvc.Broadcast("alert", title, msg)
			s.st.RecordAlertEvent(r.nodeID, "log_alert", "warn", title, msg)
			if s.autoSvc != nil {
				s.autoSvc.Fire(automation.Event{
					Type:    "log_match",
					NodeID:  r.nodeID,
					Summary: msg,
					Meta:    map[string]any{"rule_id": r.id, "count": res.Total, "pattern": r.pattern},
				})
			}
		}
	}
}
