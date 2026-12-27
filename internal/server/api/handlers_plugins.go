package api

import (
	"net/http"
	"strings"

	"panel/internal/auth"
	"panel/internal/server/plugins"
)

func (s *Server) registerPluginRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/plugins", s.handleListPlugins)
	reg("PUT /api/v1/plugins/{id}/toggle", s.handleTogglePlugin)
	reg("POST /api/v1/plugins/external", s.handleSaveExternalPlugin)
	reg("DELETE /api/v1/plugins/external/{id}", s.handleDeleteExternalPlugin)
}

func (s *Server) handleListPlugins(w http.ResponseWriter, r *http.Request) {
	ext, err := plugins.ListExternal(s.st)
	if err != nil {
		ext = []plugins.ExternalPlugin{}
	}
	auth.WriteJSON(w, 200, 0, map[string]any{
		"builtin":  plugins.ListBuiltin(s.st),
		"external": ext,
		"state":    plugins.LoadState(s.st),
	}, "ok")
}

func (s *Server) handleTogglePlugin(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	ok, err := plugins.Toggle(s.st, id, req.Enabled)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	if !ok {
		auth.WriteJSON(w, 404, 40404, nil, "plugin not found")
		return
	}
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "operation", "local", "plugins", "toggle_plugin", id, s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "")
	auth.WriteJSON(w, 200, 0, map[string]any{"id": id, "enabled": req.Enabled, "state": plugins.LoadState(s.st)}, "ok")
}

func (s *Server) handleSaveExternalPlugin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Category    string `json:"category"`
		Description string `json:"description"`
		EndpointURL string `json:"endpoint_url"`
		Token       string `json:"token"`
		Enabled     *bool  `json:"enabled"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.EndpointURL = strings.TrimSpace(req.EndpointURL)
	if req.Name == "" || (!strings.HasPrefix(req.EndpointURL, "https://") && !strings.HasPrefix(req.EndpointURL, "http://")) {
		auth.WriteJSON(w, 400, 40001, nil, "name and valid http(s) endpoint_url are required")
		return
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = newID("plg")
	}
	cat := strings.TrimSpace(req.Category)
	if cat == "" {
		cat = "general"
	}
	en := true
	if req.Enabled != nil {
		en = *req.Enabled
	}
	if err := plugins.SaveExternal(s.st, id, req.Name, cat, req.Description, req.EndpointURL, req.Token, en); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"id": id}, "ok")
}

func (s *Server) handleDeleteExternalPlugin(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	_, _ = s.st.DB.Exec(`DELETE FROM external_plugins WHERE id=?`, r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}
