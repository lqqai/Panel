package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"panel/internal/auth"
	"panel/internal/server/proxyhttp"
)

func (s *Server) registerSSORoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/settings/sso/providers", s.handleAdminListSSO)
	reg("POST /api/v1/settings/sso/providers", s.handleAdminSaveSSO)
	reg("PUT /api/v1/settings/sso/providers/{id}", s.handleAdminSaveSSO)
	reg("DELETE /api/v1/settings/sso/providers/{id}", s.handleAdminDeleteSSO)
}

func (s *Server) registerSSOPublicRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/auth/sso/providers", s.handlePublicListSSO)
	mux.HandleFunc("GET /api/v1/auth/sso/{id}/login", s.authSvc.RateLimit(true, s.handleSSOLoginRedirect))
	mux.HandleFunc("GET /api/v1/auth/sso/{id}/callback", s.authSvc.RateLimit(true, s.handleSSOCallback))
	mux.HandleFunc("POST /api/v1/auth/sso/{id}/ldap-login", s.authSvc.RateLimit(true, s.handleSSOLDAPLogin))
}

func (s *Server) handlePublicListSSO(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, name, protocol FROM sso_providers WHERE enabled=1 ORDER BY name ASC`)
	if err != nil {
		auth.WriteJSON(w, 200, 0, []any{}, "ok")
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, proto string
		if rows.Scan(&id, &name, &proto) == nil {
			out = append(out, map[string]any{"id": id, "name": name, "protocol": proto})
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleAdminListSSO(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, name, protocol, issuer_url, client_id, scopes, ldap_url, ldap_bind_dn, ldap_base_dn, ldap_user_filter, default_role, auto_create, enabled, created_at FROM sso_providers ORDER BY created_at DESC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, proto, iss, cid, scopes, lurl, lbdn, lbase, lflt, role string
		var ac, en int
		var ca int64
		if rows.Scan(&id, &name, &proto, &iss, &cid, &scopes, &lurl, &lbdn, &lbase, &lflt, &role, &ac, &en, &ca) == nil {
			out = append(out, map[string]any{
				"id": id, "name": name, "protocol": proto, "issuer_url": iss,
				"client_id": cid, "scopes": scopes, "ldap_url": lurl, "ldap_bind_dn": lbdn,
				"ldap_base_dn": lbase, "ldap_user_filter": lflt, "default_role": role,
				"auto_create": ac == 1, "enabled": en == 1, "created_at": ca,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleAdminSaveSSO(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID             string `json:"id"`
		Name           string `json:"name"`
		Protocol       string `json:"protocol"` // oidc | ldap
		IssuerURL      string `json:"issuer_url"`
		ClientID       string `json:"client_id"`
		ClientSecret   string `json:"client_secret"`
		Scopes         string `json:"scopes"`
		LDAPURL        string `json:"ldap_url"`
		LDAPBindDN     string `json:"ldap_bind_dn"`
		LDAPBindPass   string `json:"ldap_bind_pass"`
		LDAPBaseDN     string `json:"ldap_base_dn"`
		LDAPUserFilter string `json:"ldap_user_filter"`
		DefaultRole    string `json:"default_role"`
		AutoCreate     *bool  `json:"auto_create"`
		Enabled        *bool  `json:"enabled"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if pid := strings.TrimSpace(r.PathValue("id")); pid != "" {
		req.ID = pid
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Protocol = strings.ToLower(strings.TrimSpace(req.Protocol))
	if req.Name == "" || (req.Protocol != "oidc" && req.Protocol != "ldap") {
		auth.WriteJSON(w, 400, 40001, nil, "name and protocol (oidc|ldap) are required")
		return
	}
	if req.Scopes == "" {
		req.Scopes = "openid profile email"
	}
	if req.LDAPUserFilter == "" {
		req.LDAPUserFilter = "(uid=%s)"
	}
	if req.DefaultRole == "" {
		req.DefaultRole = "viewer"
	}
	var secEnc, ldapPassEnc string
	if req.ClientSecret != "" && !strings.HasPrefix(req.ClientSecret, "••") {
		secEnc, _ = s.st.Vault.Encrypt(req.ClientSecret)
	}
	if req.LDAPBindPass != "" && !strings.HasPrefix(req.LDAPBindPass, "••") {
		ldapPassEnc, _ = s.st.Vault.Encrypt(req.LDAPBindPass)
	}
	acInt, enInt := 1, 1
	if req.AutoCreate != nil && !*req.AutoCreate {
		acInt = 0
	}
	if req.Enabled != nil && !*req.Enabled {
		enInt = 0
	}
	now := time.Now().Unix()
	if req.ID != "" {
		_, err := s.st.DB.Exec(`UPDATE sso_providers SET name=?, protocol=?, issuer_url=?, client_id=?, client_secret_enc=COALESCE(NULLIF(?,''),client_secret_enc), scopes=?, ldap_url=?, ldap_bind_dn=?, ldap_bind_pass_enc=COALESCE(NULLIF(?,''),ldap_bind_pass_enc), ldap_base_dn=?, ldap_user_filter=?, default_role=?, auto_create=?, enabled=?, updated_at=? WHERE id=?`,
			req.Name, req.Protocol, req.IssuerURL, req.ClientID, secEnc, req.Scopes, req.LDAPURL, req.LDAPBindDN, ldapPassEnc, req.LDAPBaseDN, req.LDAPUserFilter, req.DefaultRole, acInt, enInt, now, req.ID)
		if err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
		auth.WriteJSON(w, 200, 0, map[string]string{"id": req.ID}, "ok")
		return
	}
	id := newID("sso")
	_, err := s.st.DB.Exec(`INSERT INTO sso_providers(id, name, protocol, issuer_url, client_id, client_secret_enc, scopes, ldap_url, ldap_bind_dn, ldap_bind_pass_enc, ldap_base_dn, ldap_user_filter, default_role, auto_create, enabled, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, req.Name, req.Protocol, req.IssuerURL, req.ClientID, secEnc, req.Scopes, req.LDAPURL, req.LDAPBindDN, ldapPassEnc, req.LDAPBaseDN, req.LDAPUserFilter, req.DefaultRole, acInt, enInt, now, now)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"id": id}, "ok")
}

func (s *Server) handleAdminDeleteSSO(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	_, _ = s.st.DB.Exec(`DELETE FROM sso_providers WHERE id=?`, r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleSSOLoginRedirect(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var iss, cid, scopes string
	if err := s.st.DB.QueryRow(`SELECT issuer_url, client_id, scopes FROM sso_providers WHERE id=? AND protocol='oidc' AND enabled=1`, id).Scan(&iss, &cid, &scopes); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "OIDC provider not found")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	disc, err := auth.DiscoverOIDC(ctx, proxyhttp.SafeClient(s.st, 10*time.Second), iss)
	if err != nil {
		auth.WriteJSON(w, 502, 50201, nil, err.Error())
		return
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	redirectURI := fmt.Sprintf("%s://%s/api/v1/auth/sso/%s/callback", scheme, r.Host, id)
	state, nonce, challenge, err := s.oidcStates.Create(id, redirectURI)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	authURL, err := auth.BuildOIDCAuthURL(disc, cid, redirectURI, scopes, state, nonce, challenge)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (s *Server) handleSSOCallback(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")
	st, ok := s.oidcStates.Consume(state)
	if !ok || code == "" {
		http.Error(w, "Invalid or expired OIDC state", http.StatusBadRequest)
		return
	}
	var iss, cid, secEnc, defRole string
	var autoCreate int
	if err := s.st.DB.QueryRow(`SELECT issuer_url, client_id, client_secret_enc, default_role, auto_create FROM sso_providers WHERE id=? AND enabled=1`, st.ProviderID).
		Scan(&iss, &cid, &secEnc, &defRole, &autoCreate); err != nil {
		http.Error(w, "SSO provider disabled", http.StatusForbidden)
		return
	}
	secret, _ := s.st.Vault.Decrypt(secEnc)
	client := proxyhttp.SafeClient(s.st, 10*time.Second)
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	disc, err := auth.DiscoverOIDC(ctx, client, iss)
	if err != nil {
		http.Error(w, "OIDC discovery failed", http.StatusBadGateway)
		return
	}
	ui, err := auth.ExchangeOIDCCode(ctx, client, disc, cid, secret, code, st.RedirectURI, st.CodeVerifier)
	if err != nil {
		http.Error(w, "OIDC login failed: "+err.Error(), http.StatusUnauthorized)
		return
	}
	uname := ui.PreferredUsername
	if uname == "" {
		uname = ui.Email
	}
	if uname == "" {
		uname = "sso_" + ui.Sub
	}
	uid, err := s.resolveOrCreateSSOUser(st.ProviderID, ui.Sub, ui.Email, uname, defRole, autoCreate == 1)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	tok, err := s.authSvc.CreateSessionForUser(uid, s.authSvc.ClientIP(r), r.UserAgent())
	if err != nil {
		http.Error(w, "Session creation failed", http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     auth.SessionCookieName,
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.isHTTPSRequest(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(auth.SessionTTL.Seconds()),
	})
	s.st.WriteAudit(uid, uname, "auth", "local", "auth", "sso_login_oidc", st.ProviderID, s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, ui.Email)
	http.Redirect(w, r, "/", http.StatusFound)
}

func (s *Server) handleSSOLDAPLogin(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.Username) == "" || req.Password == "" {
		auth.WriteJSON(w, 400, 40001, nil, "username and password are required")
		return
	}
	var lurl, baseDN, filter, defRole string
	var autoCreate int
	if err := s.st.DB.QueryRow(`SELECT ldap_url, ldap_base_dn, ldap_user_filter, default_role, auto_create FROM sso_providers WHERE id=? AND protocol='ldap' AND enabled=1`, id).
		Scan(&lurl, &baseDN, &filter, &defRole, &autoCreate); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "LDAP provider not found")
		return
	}
	user := strings.TrimSpace(req.Username)
	dn := strings.ReplaceAll(strings.Trim(filter, "()"), "%s", user)
	if baseDN != "" {
		dn = dn + "," + baseDN
	}
	if err := auth.LDAPSimpleBind(lurl, dn, req.Password); err != nil {
		s.st.WriteAudit("", user, "auth", "local", "auth", "sso_login_ldap_fail", id, s.authSvc.ClientIP(r), r.UserAgent(), 401, 0, err.Error())
		auth.WriteJSON(w, http.StatusUnauthorized, 40101, nil, "LDAP authentication failed: "+err.Error())
		return
	}
	uid, err := s.resolveOrCreateSSOUser(id, user, "", user, defRole, autoCreate == 1)
	if err != nil {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, err.Error())
		return
	}
	tok, err := s.authSvc.CreateSessionForUser(uid, s.authSvc.ClientIP(r), r.UserAgent())
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     auth.SessionCookieName,
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.isHTTPSRequest(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(auth.SessionTTL.Seconds()),
	})
	s.st.WriteAudit(uid, user, "auth", "local", "auth", "sso_login_ldap", id, s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "ok")
	resp := map[string]any{"username": user, "role": defRole}
	if strings.EqualFold(r.Header.Get("X-Panel-Client"), "mobile-app") {
		resp["session_token"] = tok
	}
	auth.WriteJSON(w, 200, 0, resp, "ok")
}

func (s *Server) resolveOrCreateSSOUser(providerID, subject, email, preferredName, defaultRole string, autoCreate bool) (string, error) {
	var uid string
	if err := s.st.DB.QueryRow(`SELECT user_id FROM user_identities WHERE provider_id=? AND subject=?`, providerID, subject).Scan(&uid); err == nil && uid != "" {
		return uid, nil
	}
	if !autoCreate {
		return "", fmt.Errorf("SSO user %q is not bound to any local account", preferredName)
	}
	now := time.Now().Unix()
	uid = newID("usr")
	uname := strings.ToLower(strings.TrimSpace(preferredName))
	if uname == "" {
		uname = "sso_" + subject
	}
	// Ensure uniqueness
	var exists int
	_ = s.st.DB.QueryRow(`SELECT COUNT(1) FROM users WHERE username=?`, uname).Scan(&exists)
	if exists > 0 {
		uname = uname + "_" + newID("")[1:5]
	}
	_, err := s.st.DB.Exec(`INSERT INTO users(id, username, password_hash, role, created_at, updated_at) VALUES (?,?,?, ?, ?, ?)`,
		uid, uname, "!sso-disabled!", defaultRole, now, now)
	if err != nil {
		return "", err
	}
	_, _ = s.st.DB.Exec(`INSERT OR IGNORE INTO user_identities(id, user_id, provider_id, subject, email, created_at) VALUES (?,?,?,?,?,?)`,
		newID("uidn"), uid, providerID, subject, email, now)
	return uid, nil
}
