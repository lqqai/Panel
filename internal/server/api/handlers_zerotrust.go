package api

import (
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"time"

	"panel/internal/agentcore/waf"
	"panel/internal/auth"
	"panel/internal/vault"
)

func (s *Server) registerZeroTrustRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/zerotrust/policies", s.handleZTListPolicies)
	reg("POST /api/v1/zerotrust/policies", s.handleZTSavePolicy)
	reg("PUT /api/v1/zerotrust/policies/{id}", s.handleZTSavePolicy)
	reg("DELETE /api/v1/zerotrust/policies/{id}", s.handleZTDeletePolicy)
	reg("GET /api/v1/zerotrust/tunnels", s.handleZTListTunnels)
	reg("POST /api/v1/zerotrust/tunnels", s.handleZTCreateTunnel)
	reg("DELETE /api/v1/zerotrust/tunnels/{id}", s.handleZTDeleteTunnel)
	reg("POST /api/v1/waf/l7/test", s.handleWAFL7Test)
}

func (s *Server) handleWAFL7Test(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Config    waf.L7Config `json:"config"`
		URI       string       `json:"uri"`
		Query     string       `json:"query"`
		UserAgent string       `json:"user_agent"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, waf.EvaluateL7(req.Config, req.URI, req.Query, req.UserAgent), "ok")
}

func (s *Server) registerZeroTrustPublicRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/zerotrust/verify", s.handleZTVerify)
	mux.HandleFunc("GET /ws/v1/zerotrust/tunnel", s.handleZTTunnelWS)
}

// handleZTVerify handles Nginx auth_request subrequests for Zero-Trust Forward Auth.
func (s *Server) handleZTVerify(w http.ResponseWriter, r *http.Request) {
	host := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Forwarded-Host")))
	if host == "" {
		host = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("host")))
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if host == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var enabled, req2FA int
	var rolesJSON, usersJSON, cidrsJSON string
	err := s.st.DB.QueryRow(`SELECT enabled, allowed_roles_json, allowed_users_json, bypass_cidrs_json, require_2fa FROM zerotrust_policies WHERE domain=? LIMIT 1`, host).
		Scan(&enabled, &rolesJSON, &usersJSON, &cidrsJSON, &req2FA)
	if err != nil || enabled == 0 {
		w.WriteHeader(http.StatusOK)
		return
	}
	// Bypass CIDR check
	clientIPStr := strings.TrimSpace(r.Header.Get("X-Real-IP"))
	if clientIPStr == "" {
		clientIPStr = s.authSvc.ClientIP(r)
	}
	var cidrs []string
	_ = json.Unmarshal([]byte(cidrsJSON), &cidrs)
	if ip := net.ParseIP(clientIPStr); ip != nil {
		for _, c := range cidrs {
			if _, netw, perr := net.ParseCIDR(strings.TrimSpace(c)); perr == nil && netw.Contains(ip) {
				w.Header().Set("X-Panel-ZT-Bypass", "cidr")
				w.WriteHeader(http.StatusOK)
				return
			}
		}
	}
	p, ok := s.authSvc.AuthenticateRequest(r)
	if !ok || p == nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if req2FA == 1 {
		var totpOn int
		_ = s.st.DB.QueryRow(`SELECT totp_enabled FROM users WHERE id=?`, p.UserID).Scan(&totpOn)
		if totpOn == 0 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
	}
	var roles, users []string
	_ = json.Unmarshal([]byte(rolesJSON), &roles)
	_ = json.Unmarshal([]byte(usersJSON), &users)
	if len(users) > 0 {
		hit := false
		for _, u := range users {
			if u == "*" || strings.EqualFold(u, p.Username) {
				hit = true
				break
			}
		}
		if !hit {
			w.WriteHeader(http.StatusForbidden)
			return
		}
	}
	if len(roles) > 0 {
		hit := false
		for _, rl := range roles {
			if rl == "*" || strings.EqualFold(rl, p.Role) {
				hit = true
				break
			}
		}
		if !hit {
			w.WriteHeader(http.StatusForbidden)
			return
		}
	}
	w.Header().Set("X-Panel-User", p.Username)
	w.Header().Set("X-Panel-Role", p.Role)
	w.WriteHeader(http.StatusOK)
}

func (s *Server) handleZTListPolicies(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, site_id, domain, enabled, allowed_roles_json, allowed_users_json, bypass_cidrs_json, require_2fa, session_ttl_sec, created_at FROM zerotrust_policies ORDER BY domain ASC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, sid, dom, rj, uj, cj string
		var en, r2, ttl int
		var ca int64
		if rows.Scan(&id, &sid, &dom, &en, &rj, &uj, &cj, &r2, &ttl, &ca) == nil {
			var roles, users, cidrs []string
			_ = json.Unmarshal([]byte(rj), &roles)
			_ = json.Unmarshal([]byte(uj), &users)
			_ = json.Unmarshal([]byte(cj), &cidrs)
			out = append(out, map[string]any{
				"id": id, "site_id": sid, "domain": dom, "enabled": en == 1,
				"allowed_roles": roles, "allowed_users": users, "bypass_cidrs": cidrs,
				"require_2fa": r2 == 1, "session_ttl_sec": ttl, "created_at": ca,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleZTSavePolicy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID           string   `json:"id"`
		SiteID       string   `json:"site_id"`
		Domain       string   `json:"domain"`
		Enabled      *bool    `json:"enabled"`
		AllowedRoles []string `json:"allowed_roles"`
		AllowedUsers []string `json:"allowed_users"`
		BypassCIDRs  []string `json:"bypass_cidrs"`
		Require2FA   bool     `json:"require_2fa"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if pid := strings.TrimSpace(r.PathValue("id")); pid != "" {
		req.ID = pid
	}
	dom := strings.ToLower(strings.TrimSpace(req.Domain))
	if dom == "" {
		auth.WriteJSON(w, 400, 40001, nil, "domain is required")
		return
	}
	if len(req.AllowedRoles) == 0 {
		req.AllowedRoles = []string{"admin", "operator", "viewer"}
	}
	enInt, r2Int := 1, 0
	if req.Enabled != nil && !*req.Enabled {
		enInt = 0
	}
	if req.Require2FA {
		r2Int = 1
	}
	rj, _ := json.Marshal(req.AllowedRoles)
	uj, _ := json.Marshal(req.AllowedUsers)
	cj, _ := json.Marshal(req.BypassCIDRs)
	now := time.Now().Unix()
	id := req.ID
	if id == "" {
		id = newID("ztp")
	}
	_, err := s.st.DB.Exec(`INSERT INTO zerotrust_policies(id, site_id, domain, enabled, allowed_roles_json, allowed_users_json, bypass_cidrs_json, require_2fa, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(domain) DO UPDATE SET site_id=excluded.site_id, enabled=excluded.enabled, allowed_roles_json=excluded.allowed_roles_json, allowed_users_json=excluded.allowed_users_json, bypass_cidrs_json=excluded.bypass_cidrs_json, require_2fa=excluded.require_2fa, updated_at=excluded.updated_at`,
		id, req.SiteID, dom, enInt, string(rj), string(uj), string(cj), r2Int, now, now)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"id": id, "domain": dom}, "ok")
}

func (s *Server) handleZTDeletePolicy(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	_, _ = s.st.DB.Exec(`DELETE FROM zerotrust_policies WHERE id=?`, r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleZTListTunnels(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, name, local_port, target_addr, status, last_seen_at, created_at FROM zerotrust_tunnels ORDER BY created_at DESC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, target, st string
		var port int
		var ls, ca int64
		if rows.Scan(&id, &name, &port, &target, &st, &ls, &ca) == nil {
			if s.ztHub != nil && s.ztHub.IsOnline(id) {
				st = "online"
			} else {
				st = "offline"
			}
			out = append(out, map[string]any{
				"id": id, "name": name, "local_port": port, "target_addr": target,
				"status": st, "last_seen_at": ls, "created_at": ca,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleZTCreateTunnel(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name       string `json:"name"`
		LocalPort  int    `json:"local_port"`
		TargetAddr string `json:"target_addr"`
	}
	if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "name is required")
		return
	}
	port := req.LocalPort
	if port <= 0 || port > 65535 {
		var maxPort int
		_ = s.st.DB.QueryRow(`SELECT COALESCE(MAX(local_port), 31000) FROM zerotrust_tunnels`).Scan(&maxPort)
		port = maxPort + 1
	}
	rawTok := "ztt_" + vault.RandomHex(24)
	id := newID("zt")
	_, err := s.st.DB.Exec(`INSERT INTO zerotrust_tunnels(id, name, token_hash, local_port, target_addr, status, created_at) VALUES (?,?,?,?,?, 'offline', ?)`,
		id, strings.TrimSpace(req.Name), vault.SHA256Hex(rawTok), port, strings.TrimSpace(req.TargetAddr), time.Now().Unix())
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"id": id, "name": req.Name, "local_port": port, "token": rawTok}, "ok")
}

func (s *Server) handleZTDeleteTunnel(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	_, _ = s.st.DB.Exec(`DELETE FROM zerotrust_tunnels WHERE id=?`, r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleZTTunnelWS(w http.ResponseWriter, r *http.Request) {
	tok := strings.TrimSpace(r.URL.Query().Get("token"))
	if tok == "" {
		auth.WriteJSON(w, http.StatusUnauthorized, 40101, nil, "missing tunnel token")
		return
	}
	var id string
	var port int
	if err := s.st.DB.QueryRow(`SELECT id, local_port FROM zerotrust_tunnels WHERE token_hash=? LIMIT 1`, vault.SHA256Hex(tok)).Scan(&id, &port); err != nil {
		auth.WriteJSON(w, http.StatusUnauthorized, 40101, nil, "invalid tunnel token")
		return
	}
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	now := time.Now().Unix()
	_, _ = s.st.DB.Exec(`UPDATE zerotrust_tunnels SET status='online', last_seen_at=? WHERE id=?`, now, id)
	defer func() {
		_, _ = s.st.DB.Exec(`UPDATE zerotrust_tunnels SET status='offline', last_seen_at=? WHERE id=?`, time.Now().Unix(), id)
	}()
	_ = s.ztHub.ServeTunnel(id, port, conn)
}
