package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"panel/internal/agentcore/website"
	"panel/internal/auth"
)

func (s *Server) registerStreamRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/streams", s.handleListStreamProxies)
	reg("POST /api/v1/streams", s.handleSaveStreamProxy)
	reg("PUT /api/v1/streams/{id}", s.handleSaveStreamProxy)
	reg("POST /api/v1/streams/{id}/toggle", s.handleToggleStreamProxy)
	reg("DELETE /api/v1/streams/{id}", s.handleDeleteStreamProxy)
}

func (s *Server) handleListStreamProxies(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, node_id, name, listen_port, protocol, sni_host, upstreams_json, lb_method, proxy_protocol, enabled, conf_path, created_at, updated_at FROM stream_proxies WHERE node_id='local' ORDER BY listen_port ASC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]website.StreamProxy, 0)
	for rows.Next() {
		var sp website.StreamProxy
		var upJSON string
		var pp, en int
		if rows.Scan(&sp.ID, &sp.NodeID, &sp.Name, &sp.ListenPort, &sp.Protocol, &sp.SNIHost, &upJSON, &sp.LBMethod, &pp, &en, &sp.ConfPath, &sp.CreatedAt, &sp.UpdatedAt) == nil {
			_ = json.Unmarshal([]byte(upJSON), &sp.Upstreams)
			sp.ProxyProtocol = pp == 1
			sp.Enabled = en == 1
			out = append(out, sp)
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleSaveStreamProxy(w http.ResponseWriter, r *http.Request) {
	var sp website.StreamProxy
	if err := decodeBody(r, &sp); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if pid := strings.TrimSpace(r.PathValue("id")); pid != "" {
		sp.ID = pid
	}
	if err := website.ValidateStreamProxy(sp); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if sp.ID == "" {
		sp.ID = newID("str")
	}
	sp.NodeID = "local"
	if sp.LBMethod == "" {
		sp.LBMethod = "round_robin"
	}
	cp, err := s.wm.WriteStreamConfig(sp)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	sp.ConfPath = cp
	upB, _ := json.Marshal(sp.Upstreams)
	ppInt, enInt := 0, 0
	if sp.ProxyProtocol {
		ppInt = 1
	}
	if sp.Enabled {
		enInt = 1
	}
	now := time.Now().Unix()
	_, err = s.st.DB.Exec(`INSERT INTO stream_proxies(id, node_id, name, listen_port, protocol, sni_host, upstreams_json, lb_method, proxy_protocol, enabled, conf_path, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name, listen_port=excluded.listen_port, protocol=excluded.protocol, sni_host=excluded.sni_host, upstreams_json=excluded.upstreams_json, lb_method=excluded.lb_method, proxy_protocol=excluded.proxy_protocol, enabled=excluded.enabled, conf_path=excluded.conf_path, updated_at=excluded.updated_at`,
		sp.ID, sp.NodeID, sp.Name, sp.ListenPort, sp.Protocol, sp.SNIHost, string(upB), sp.LBMethod, ppInt, enInt, sp.ConfPath, now, now)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, sp, "ok")
}

func (s *Server) handleToggleStreamProxy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var sp website.StreamProxy
	var upJSON string
	var pp, en int
	if err := s.st.DB.QueryRow(`SELECT id, node_id, name, listen_port, protocol, sni_host, upstreams_json, lb_method, proxy_protocol, enabled, conf_path FROM stream_proxies WHERE id=?`, id).
		Scan(&sp.ID, &sp.NodeID, &sp.Name, &sp.ListenPort, &sp.Protocol, &sp.SNIHost, &upJSON, &sp.LBMethod, &pp, &en, &sp.ConfPath); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "stream proxy not found")
		return
	}
	_ = json.Unmarshal([]byte(upJSON), &sp.Upstreams)
	sp.ProxyProtocol = pp == 1
	sp.Enabled = en != 1
	if _, err := s.wm.WriteStreamConfig(sp); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	nextInt := 0
	if sp.Enabled {
		nextInt = 1
	}
	_, _ = s.st.DB.Exec(`UPDATE stream_proxies SET enabled=?, updated_at=? WHERE id=?`, nextInt, time.Now().Unix(), id)
	auth.WriteJSON(w, 200, 0, map[string]bool{"enabled": sp.Enabled}, "ok")
}

func (s *Server) handleDeleteStreamProxy(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := r.PathValue("id")
	_, _ = s.wm.WriteStreamConfig(website.StreamProxy{ID: id, Enabled: false})
	_, _ = s.st.DB.Exec(`DELETE FROM stream_proxies WHERE id=?`, id)
	auth.WriteJSON(w, 200, 0, nil, "ok")
}
