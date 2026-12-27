package api

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"

	"panel/internal/agentcore/dbclient"
	"panel/internal/auth"
)

func stripSQLCommentsAndStrings(q string) (string, bool) {
	var b strings.Builder
	b.Grow(len(q))
	n := len(q)
	for i := 0; i < n; {
		c := q[i]
		if c == '-' && i+1 < n && q[i+1] == '-' {
			i += 2
			for i < n && q[i] != '\n' {
				i++
			}
			b.WriteByte(' ')
			continue
		}
		if c == '#' {
			i++
			for i < n && q[i] != '\n' {
				i++
			}
			b.WriteByte(' ')
			continue
		}
		if c == '/' && i+1 < n && q[i+1] == '*' {
			i += 2
			closed := false
			for i+1 < n {
				if q[i] == '*' && q[i+1] == '/' {
					i += 2
					closed = true
					break
				}
				i++
			}
			if !closed {
				return "", false
			}
			b.WriteByte(' ')
			continue
		}
		if c == '\'' || c == '"' || c == '`' {
			quote := c
			i++
			closed := false
			for i < n {
				if q[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				if q[i] == quote {
					if i+1 < n && q[i+1] == quote {
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				i++
			}
			if !closed {
				return "", false
			}
			b.WriteByte(' ')
			continue
		}
		b.WriteByte(c)
		i++
	}
	return strings.TrimSpace(b.String()), true
}

func isReadOnlySQL(q string) bool {
	clean, ok := stripSQLCommentsAndStrings(q)
	if !ok {
		return false
	}
	clean = strings.TrimSpace(strings.TrimSuffix(clean, ";"))
	if clean == "" {
		return true
	}
	// Reject stacked/multi-statement queries such as `SELECT 1; DROP TABLE users`
	if strings.ContainsRune(clean, ';') {
		return false
	}
	fields := strings.Fields(strings.ToUpper(clean))
	if len(fields) == 0 {
		return true
	}
	switch fields[0] {
	case "SELECT", "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "PRAGMA":
		return true
	case "WITH":
		for _, tok := range fields[1:] {
			switch strings.Trim(tok, "(),") {
			case "INSERT", "UPDATE", "DELETE", "DROP", "ALTER", "CREATE", "TRUNCATE", "GRANT", "REVOKE", "COPY", "CALL", "DO", "REPLACE", "MERGE":
				return false
			}
		}
		return true
	default:
		return false
	}
}

func (s *Server) handleDBExecSQL(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Database string `json:"database"`
		Query    string `json:"query"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if !isReadOnlySQL(req.Query) {
		if !auth.RequireConfirm(w, r) {
			return
		}
	}
	out, dur, err := s.dbm.ExecSQL(r.PathValue("id"), req.Database, req.Query)
	if err != nil && out == "" {
		status := 400
		if err == sql.ErrNoRows {
			status = 404
		}
		auth.WriteJSON(w, status, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{
		"output":      out,
		"duration_ms": dur,
		"error":       errorString(err),
	}, "ok")
}

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (s *Server) handleSQLiteInspect(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(strings.TrimSpace(q.Get("limit")))
	res, err := s.dbm.SQLiteInspect(q.Get("path"), q.Get("table"), limit)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handleSQLiteQuery(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path     string `json:"path"`
		Query    string `json:"query"`
		ReadOnly bool   `json:"read_only"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if !req.ReadOnly {
		if !auth.RequireConfirm(w, r) {
			return
		}
	}
	res, err := s.dbm.SQLiteQuery(req.Path, req.Query, req.ReadOnly)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handleDBGetConfig(w http.ResponseWriter, r *http.Request) {
	res, err := s.dbm.GetServerConfig(r.PathValue("id"))
	if err != nil {
		status := 400
		if err == sql.ErrNoRows {
			status = 404
		}
		auth.WriteJSON(w, status, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handleDBUpdateConfig(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	var req dbclient.DBConfigUpdateReq
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	res, err := s.dbm.UpdateServerConfig(r.PathValue("id"), req)
	if err != nil {
		status := 400
		if err == sql.ErrNoRows {
			status = 404
		}
		auth.WriteJSON(w, status, 40001, nil, err.Error())
		return
	}
	if req.AutoFirewall && res.Server.Port > 0 {
		if _, fwOn, rules, ferr := s.prov.FirewallStatus(); ferr == nil && fwOn {
			note := "panel-db-" + res.Server.Engine
			portStr := strconv.Itoa(res.Server.Port)
			if res.Config.BindAddr == "0.0.0.0" {
				_ = s.prov.FirewallAddRule("ACCEPT", "TCP", portStr, "0.0.0.0/0", note)
			} else if res.Config.BindAddr == "127.0.0.1" {
				for _, rl := range rules {
					if rl.Port == portStr && rl.Note == note {
						_ = s.prov.FirewallDeleteRule(rl.ID)
					}
				}
			}
		}
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handleDBEnv(w http.ResponseWriter, r *http.Request) {
	auth.WriteJSON(w, 200, 0, dbclient.DetectHostOS(), "ok")
}
