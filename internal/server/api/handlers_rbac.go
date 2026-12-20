package api

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"panel/internal/auth"
)

var reRoleName = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,31}$`)

func (s *Server) registerRBACRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/auth/roles", s.handleListRoles)
	reg("POST /api/v1/auth/roles", s.handleSaveRole)
	reg("PUT /api/v1/auth/roles/{id}", s.handleSaveRole)
	reg("DELETE /api/v1/auth/roles/{id}", s.handleDeleteRole)
}

func (s *Server) seedBuiltinRoles() {
	now := time.Now().Unix()
	for _, r := range auth.BuiltinRoles() {
		permsJSON, _ := json.Marshal(r.Permissions)
		_, _ = s.st.DB.Exec(`INSERT INTO roles(id, name, description, permissions_json, is_builtin, created_at, updated_at)
			VALUES (?, ?, ?, ?, 1, ?, ?)
			ON CONFLICT(id) DO UPDATE SET description=excluded.description, permissions_json=excluded.permissions_json, updated_at=excluded.updated_at WHERE roles.is_builtin=1`,
			r.ID, r.Name, r.Description, string(permsJSON), now, now)
	}
}

type roleDTO struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Permissions map[string][]string `json:"permissions"`
	IsBuiltin   bool                `json:"is_builtin"`
	CreatedAt   int64               `json:"created_at"`
	UpdatedAt   int64               `json:"updated_at"`
}

func (s *Server) roleExists(roleName string) bool {
	var cnt int
	_ = s.st.DB.QueryRow(`SELECT COUNT(1) FROM roles WHERE name=?`, strings.ToLower(strings.TrimSpace(roleName))).Scan(&cnt)
	return cnt > 0
}

func (s *Server) handleListRoles(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	rows, err := s.st.DB.Query(`SELECT id, name, description, permissions_json, is_builtin, created_at, updated_at FROM roles ORDER BY is_builtin DESC, name ASC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]roleDTO, 0)
	for rows.Next() {
		var it roleDTO
		var raw string
		var bi int
		if rows.Scan(&it.ID, &it.Name, &it.Description, &raw, &bi, &it.CreatedAt, &it.UpdatedAt) == nil {
			it.IsBuiltin = bi == 1
			it.Permissions = map[string][]string{}
			_ = json.Unmarshal([]byte(raw), &it.Permissions)
			out = append(out, it)
		}
	}
	auth.WriteJSON(w, 200, 0, map[string]any{
		"roles":   out,
		"modules": auth.AllPermissionModules,
		"actions": []string{"read", "write", "exec"},
	}, "ok")
}

func (s *Server) handleSaveRole(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var req struct {
		ID          string              `json:"id"`
		Name        string              `json:"name"`
		Description string              `json:"description"`
		Permissions map[string][]string `json:"permissions"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		id = strings.TrimSpace(req.ID)
	}
	if id != "" {
		var isBuiltin int
		if err := s.st.DB.QueryRow(`SELECT is_builtin FROM roles WHERE id=?`, id).Scan(&isBuiltin); err == nil && isBuiltin == 1 {
			auth.WriteJSON(w, 400, 40001, nil, "cannot modify built-in role")
			return
		}
	}
	name := strings.ToLower(strings.TrimSpace(req.Name))
	if !reRoleName.MatchString(name) {
		auth.WriteJSON(w, 400, 40001, nil, "role name must be 2-32 chars of lowercase letters, digits, - or _")
		return
	}
	if req.Permissions == nil {
		req.Permissions = map[string][]string{}
	}
	permsJSON, _ := json.Marshal(req.Permissions)
	now := time.Now().Unix()
	if id == "" {
		id = "role_" + name
		_, err := s.st.DB.Exec(`INSERT INTO roles(id, name, description, permissions_json, is_builtin, created_at, updated_at) VALUES (?, ?, ?, ?, 0, ?, ?)`,
			id, name, strings.TrimSpace(req.Description), string(permsJSON), now, now)
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "unique") {
				auth.WriteJSON(w, 409, 40901, nil, "role name already exists")
				return
			}
			auth.WriteJSON(w, 500, 50001, nil, err.Error())
			return
		}
	} else {
		_, err := s.st.DB.Exec(`UPDATE roles SET name=?, description=?, permissions_json=?, updated_at=? WHERE id=? AND is_builtin=0`,
			name, strings.TrimSpace(req.Description), string(permsJSON), now, id)
		if err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
	}
	auth.WriteJSON(w, 200, 0, roleDTO{ID: id, Name: name, Description: strings.TrimSpace(req.Description), Permissions: req.Permissions, IsBuiltin: false, UpdatedAt: now}, "ok")
}

func (s *Server) handleDeleteRole(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	var name string
	var isBuiltin int
	if err := s.st.DB.QueryRow(`SELECT name, is_builtin FROM roles WHERE id=?`, id).Scan(&name, &isBuiltin); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "role not found")
		return
	}
	if isBuiltin == 1 {
		auth.WriteJSON(w, 400, 40001, nil, "cannot delete built-in role")
		return
	}
	var usedCnt int
	_ = s.st.DB.QueryRow(`SELECT COUNT(1) FROM users WHERE role=?`, name).Scan(&usedCnt)
	if usedCnt > 0 {
		auth.WriteJSON(w, 409, 40901, nil, "role is still assigned to users; reassign them first")
		return
	}
	_, _ = s.st.DB.Exec(`DELETE FROM roles WHERE id=?`, id)
	auth.WriteJSON(w, 200, 0, nil, "ok")
}
