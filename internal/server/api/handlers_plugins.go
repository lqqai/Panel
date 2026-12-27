package api

import (
	"encoding/json"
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
	reg("POST /api/v1/plugins/external/{id}/ping", s.handlePingExternalPlugin)
	reg("POST /api/v1/plugins/external/{id}/test-event", s.handleTestExternalPluginEvent)
	reg("GET /api/v1/plugins/external/{id}/proxy/{path...}", s.handleProxyExternalPlugin)
	reg("POST /api/v1/plugins/external/{id}/proxy/{path...}", s.handleProxyExternalPlugin)
	reg("GET /api/v1/plugins/market", s.handleListPluginMarket)
	reg("GET /api/v1/plugins/market/sources", s.handleGetPluginMarketSources)
	reg("PUT /api/v1/plugins/market/sources", s.handlePutPluginMarketSources)
	reg("POST /api/v1/plugins/market/sync", s.handleSyncPluginMarket)
	reg("POST /api/v1/plugins/market/{id}/install", s.handleInstallPluginMarketItem)
	reg("POST /api/v1/plugins/market/{id}/action", s.handleActionPluginMarketItem)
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
		ID            string   `json:"id"`
		Name          string   `json:"name"`
		Category      string   `json:"category"`
		Description   string   `json:"description"`
		EndpointURL   string   `json:"endpoint_url"`
		Token         string   `json:"token"`
		WebhookEvents []string `json:"webhook_events"`
		UIMount       string   `json:"ui_mount"`
		Enabled       *bool    `json:"enabled"`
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
	if err := plugins.SaveExternalWithMeta(s.st, id, req.Name, cat, req.Description, req.EndpointURL, req.Token, req.WebhookEvents, req.UIMount, en); err != nil {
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

func (s *Server) handlePingExternalPlugin(w http.ResponseWriter, r *http.Request) {
	res, err := plugins.PingExternal(s.st, r.PathValue("id"))
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handleTestExternalPluginEvent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	code, err := plugins.SendEventToPlugin(s.st, id, "plugin.test", map[string]any{"source": "panel-ui"})
	if err != nil {
		auth.WriteJSON(w, 502, 50201, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"id": id, "http_status": code}, "ok")
}

func (s *Server) handleProxyExternalPlugin(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.GetPrincipal(r)
	if !ok || p.IsViewer() {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "admin permission required")
		return
	}
	code, ct, body, err := plugins.ProxyExternal(s.st, r.PathValue("id"), r.Method, r.PathValue("path"), r.Body, p.Username, p.Role)
	if err != nil {
		auth.WriteJSON(w, code, code*100+1, nil, err.Error())
		return
	}
	w.Header().Set("Content-Type", ct)
	w.WriteHeader(code)
	_, _ = w.Write(body)
}

func (s *Server) handleListPluginMarket(w http.ResponseWriter, _ *http.Request) {
	auth.WriteJSON(w, 200, 0, map[string]any{
		"items":   plugins.ListMarket(s.st),
		"sources": plugins.GetMarketSources(s.st),
	}, "ok")
}

func (s *Server) handleGetPluginMarketSources(w http.ResponseWriter, _ *http.Request) {
	auth.WriteJSON(w, 200, 0, map[string]any{"sources": plugins.GetMarketSources(s.st)}, "ok")
}

func (s *Server) handlePutPluginMarketSources(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Sources []string `json:"sources"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	saved, err := plugins.SetMarketSources(s.st, req.Sources)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"sources": saved}, "ok")
}

func (s *Server) handleSyncPluginMarket(w http.ResponseWriter, r *http.Request) {
	items, synced, err := plugins.SyncMarket(r.Context(), s.st)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"items": items, "synced": synced}, "ok")
}

func (s *Server) handleInstallPluginMarketItem(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	var req struct {
		Config map[string]any `json:"config"`
	}
	_ = decodeBody(r, &req)
	cfgBytes := []byte("{}")
	if req.Config != nil {
		if b, err := json.Marshal(req.Config); err == nil {
			cfgBytes = b
		}
	}
	item, err := plugins.InstallMarketItem(s.st, id, string(cfgBytes))
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "operation", "local", "plugins", "install_toolpack", id, s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "")
	auth.WriteJSON(w, 200, 0, item, "ok")
}

func (s *Server) handleActionPluginMarketItem(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	var req struct {
		Action string `json:"action"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	status, err := plugins.ActionMarketItem(s.st, id, req.Action)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "operation", "local", "plugins", "toolpack_"+req.Action, id, s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "")
	auth.WriteJSON(w, 200, 0, map[string]any{"id": id, "status": status}, "ok")
}
