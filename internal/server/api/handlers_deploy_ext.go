package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"panel/internal/auth"
)

func (s *Server) registerDeployExtRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/deploys/env-groups", s.handleListEnvGroups)
	reg("POST /api/v1/deploys/env-groups", s.handleSaveEnvGroup)
	reg("PUT /api/v1/deploys/env-groups/{id}", s.handleSaveEnvGroup)
	reg("DELETE /api/v1/deploys/env-groups/{id}", s.handleDeleteEnvGroup)
}

func (s *Server) handleListEnvGroups(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, name, description, vars_enc, created_at, updated_at FROM env_groups ORDER BY name ASC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, desc, enc string
		var ca, ua int64
		if rows.Scan(&id, &name, &desc, &enc, &ca, &ua) == nil {
			keys := []string{}
			if dec, derr := s.st.Vault.Decrypt(enc); derr == nil && dec != "" {
				var m map[string]string
				if json.Unmarshal([]byte(dec), &m) == nil {
					for k := range m {
						keys = append(keys, k)
					}
				}
			}
			out = append(out, map[string]any{
				"id": id, "name": name, "description": desc,
				"var_keys": keys, "has_vars": len(keys) > 0,
				"created_at": ca, "updated_at": ua,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleSaveEnvGroup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID          string            `json:"id"`
		Name        string            `json:"name"`
		Description string            `json:"description"`
		Vars        map[string]string `json:"vars"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if pid := strings.TrimSpace(r.PathValue("id")); pid != "" {
		req.ID = pid
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		auth.WriteJSON(w, 400, 40001, nil, "name is required")
		return
	}
	b, _ := json.Marshal(req.Vars)
	enc, err := s.st.Vault.Encrypt(string(b))
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	now := time.Now().Unix()
	if req.ID != "" {
		_, err = s.st.DB.Exec(`UPDATE env_groups SET name=?, description=?, vars_enc=CASE WHEN ?='' THEN vars_enc ELSE ? END, updated_at=? WHERE id=?`,
			req.Name, req.Description, func() string {
				if req.Vars == nil {
					return ""
				}
				return enc
			}(), enc, now, req.ID)
		if err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
		auth.WriteJSON(w, 200, 0, map[string]string{"id": req.ID}, "ok")
		return
	}
	id := newID("envg")
	_, err = s.st.DB.Exec(`INSERT INTO env_groups(id, name, description, vars_enc, created_at, updated_at) VALUES (?,?,?,?,?,?)`,
		id, req.Name, req.Description, enc, now, now)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"id": id}, "ok")
}

func (s *Server) handleDeleteEnvGroup(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	_, _ = s.st.DB.Exec(`DELETE FROM env_groups WHERE id=?`, r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}
