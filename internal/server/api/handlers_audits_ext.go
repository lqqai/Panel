package api

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"panel/internal/auth"
	"panel/internal/server/notify"
)

func (s *Server) registerAuditExtRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/audits/export", s.handleExportAudits)
	reg("POST /api/v1/audits/siem/test", s.handleTestSIEM)
}

func (s *Server) handleExportAudits(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var conds []string
	var args []any
	if cat := strings.TrimSpace(q.Get("category")); cat != "" {
		conds = append(conds, "category=?")
		args = append(args, cat)
	}
	if mod := strings.TrimSpace(q.Get("module")); mod != "" {
		conds = append(conds, "module=?")
		args = append(args, mod)
	}
	if kw := strings.TrimSpace(q.Get("q")); kw != "" {
		conds = append(conds, "(username LIKE ? OR action LIKE ? OR target LIKE ? OR ip LIKE ?)")
		lk := "%" + kw + "%"
		args = append(args, lk, lk, lk, lk)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	rows, err := s.st.DB.Query(`SELECT user_id, username, category, node_id, module, action, target, ip, status_code, detail_json, created_at FROM audit_logs `+where+` ORDER BY id DESC LIMIT 5000`, args...)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	list := make([]notify.AuditEvent, 0)
	for rows.Next() {
		var ev notify.AuditEvent
		if rows.Scan(&ev.UserID, &ev.Username, &ev.Category, &ev.NodeID, &ev.Module, &ev.Action, &ev.Target, &ev.IP, &ev.StatusCode, &ev.Detail, &ev.CreatedAt) == nil {
			list = append(list, ev)
		}
	}
	format := strings.ToLower(strings.TrimSpace(q.Get("format")))
	if format == "json" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="panel-audits.json"`)
		_ = json.NewEncoder(w).Encode(list)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="panel-audits.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"time", "username", "category", "node_id", "module", "action", "target", "ip", "status_code", "detail"})
	for _, ev := range list {
		_ = cw.Write([]string{
			time.Unix(ev.CreatedAt, 0).Format(time.RFC3339),
			ev.Username, ev.Category, ev.NodeID, ev.Module, ev.Action, ev.Target, ev.IP,
			strconv.Itoa(ev.StatusCode), ev.Detail,
		})
	}
	cw.Flush()
}

func (s *Server) handleTestSIEM(w http.ResponseWriter, r *http.Request) {
	_, uname := s.actor(r)
	ev := notify.AuditEvent{
		Username:   uname,
		Category:   "security",
		NodeID:     "local",
		Module:     "audits",
		Action:     "siem_test",
		Target:     "test",
		IP:         s.authSvc.ClientIP(r),
		StatusCode: 200,
		Detail:     "Panel SIEM connectivity test",
		CreatedAt:  time.Now().Unix(),
	}
	if err := notify.ForwardSIEM(s.st, ev); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]bool{"ok": true}, "ok")
}
