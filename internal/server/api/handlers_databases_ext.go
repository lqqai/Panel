package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"panel/internal/agentcore/dbclient"
	"panel/internal/auth"
)

func (s *Server) registerDatabaseExtRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/databases/servers/{id}/dbs/{name}/tables", s.handleDBListTables)
	reg("GET /api/v1/databases/servers/{id}/dbs/{name}/tables/{table}/schema", s.handleDBTableSchema)
	reg("GET /api/v1/databases/servers/{id}/dbs/{name}/tables/{table}/rows", s.handleDBTableRows)
	reg("GET /api/v1/databases/servers/{id}/slow-queries", s.handleDBSlowQueries)
	reg("POST /api/v1/databases/servers/{id}/users", s.handleDBCreateUser)
	reg("PUT /api/v1/databases/servers/{id}/users/{username}/grants", s.handleDBGrantUser)
}

func (s *Server) handleDBListTables(w http.ResponseWriter, r *http.Request) {
	list, err := s.dbm.ListTables(r.PathValue("id"), r.PathValue("name"))
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleDBTableSchema(w http.ResponseWriter, r *http.Request) {
	cols, err := s.dbm.GetTableSchema(r.PathValue("id"), r.PathValue("name"), r.PathValue("table"))
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, cols, "ok")
}

func (s *Server) handleDBTableRows(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	pageSize, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	raw, err := s.dbm.ListTableRows(r.PathValue("id"), r.PathValue("name"), r.PathValue("table"), page, pageSize)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"output": raw, "page": page, "page_size": pageSize}, "ok")
}

func (s *Server) handleDBSlowQueries(w http.ResponseWriter, r *http.Request) {
	list, err := s.dbm.ListSlowQueries(r.PathValue("id"))
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleDBCreateUser(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Database string `json:"database"`
		Level    string `json:"level"` // READONLY | READWRITE | ALL
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := dbclient.ValidateSQLIdent(req.Username); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if req.Database != "" {
		if err := dbclient.ValidateSQLIdent(req.Database); err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
	}
	safePw := strings.ReplaceAll(req.Password, "'", "''")
	var sqlStmt string
	level := strings.ToUpper(strings.TrimSpace(req.Level))
	if level == "" {
		level = "READONLY"
	}
	if req.Database != "" {
		sqlStmt = fmt.Sprintf("CREATE USER IF NOT EXISTS '%s'@'%%' IDENTIFIED BY '%s'; GRANT %s ON `%s`.* TO '%s'@'%%'; FLUSH PRIVILEGES;", req.Username, safePw, sqlPrivilege(level), req.Database, req.Username)
	} else {
		sqlStmt = fmt.Sprintf("CREATE USER IF NOT EXISTS '%s'@'%%' IDENTIFIED BY '%s';", req.Username, safePw)
	}
	out, _, err := s.dbm.ExecSQL(r.PathValue("id"), "", sqlStmt)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, map[string]string{"output": out}, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"username": req.Username, "level": level}, "ok")
}

func (s *Server) handleDBGrantUser(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	user := r.PathValue("username")
	if err := dbclient.ValidateSQLIdent(user); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	var req struct {
		Database string `json:"database"`
		Level    string `json:"level"` // READONLY | READWRITE | ALL
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := dbclient.ValidateSQLIdent(req.Database); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	sqlStmt := fmt.Sprintf("GRANT %s ON `%s`.* TO '%s'@'%%'; FLUSH PRIVILEGES;", sqlPrivilege(req.Level), req.Database, user)
	out, _, err := s.dbm.ExecSQL(r.PathValue("id"), "", sqlStmt)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, map[string]string{"output": out}, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"username": user, "database": req.Database}, "ok")
}

func sqlPrivilege(level string) string {
	switch strings.ToUpper(strings.TrimSpace(level)) {
	case "ALL":
		return "ALL PRIVILEGES"
	case "READWRITE":
		return "SELECT, INSERT, UPDATE, DELETE"
	default:
		return "SELECT"
	}
}
