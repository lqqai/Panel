package api

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
	"panel/internal/auth"
	"panel/internal/store"
	"panel/internal/vault"
)

// ==================== AUTH, ENTRANCE & SESSIONS ====================

func (s *Server) setEntranceCookie(w http.ResponseWriter, r *http.Request, code string) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.EntranceCookieName,
		Value:    code,
		Path:     "/",
		MaxAge:   86400 * 30,
		HttpOnly: true,
		Secure:   s.isHTTPSRequest(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) handleEntrance(w http.ResponseWriter, r *http.Request) {
	if banned, _ := s.authSvc.CheckIPBlacklist(r); banned {
		auth.WriteJSON(w, 403, 40302, nil, "IP blacklisted for 24 hours due to repeated failed logins")
		return
	}
	if !s.authSvc.CheckIPWhitelist(r) {
		auth.WriteJSON(w, 403, 40301, nil, "IP not in whitelist")
		return
	}
	code := strings.Trim(strings.TrimSpace(r.PathValue("code")), "/")
	expected := strings.Trim(strings.TrimSpace(s.st.GetSetting("entrance_code")), "/")
	if expected != "" && subtle.ConstantTimeCompare([]byte(code), []byte(expected)) != 1 {
		s.authSvc.RecordEntranceFail(s.authSvc.ClientIP(r), r.UserAgent())
		w.WriteHeader(http.StatusNotFound)
		return
	}
	s.setEntranceCookie(w, r, code)
	http.Redirect(w, r, "/", http.StatusFound)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.authSvc.CheckCSRF(r) {
		auth.WriteJSON(w, 403, 40305, nil, "CSRF validation failed: cross-origin request blocked")
		return
	}
	if banned, _ := s.authSvc.CheckIPBlacklist(r); banned {
		auth.WriteJSON(w, 403, 40302, nil, "该 IP 累计登录失败 5 次，已被拉黑限制 24 小时")
		return
	}
	if !s.authSvc.CheckIPWhitelist(r) {
		auth.WriteJSON(w, 403, 40301, nil, "IP not in whitelist")
		return
	}
	if !s.authSvc.CheckEntrance(r) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if isDemoMode() && !strings.EqualFold(strings.TrimSpace(req.Username), "demo") {
		auth.WriteJSON(w, http.StatusForbidden, 40309, nil, "公开演示模式仅允许使用 demo 只读账号登录")
		return
	}
	res, err := s.authSvc.Login(req.Username, req.Password, s.authSvc.ClientIP(r), r.UserAgent())
	if err != nil {
		if errors.Is(err, auth.ErrIPBanned) {
			go s.notifyLoginEvent(req.Username, s.authSvc.ClientIP(r), r.UserAgent(), "", true)
			auth.WriteJSON(w, 403, 40302, nil, err.Error())
			return
		}
		auth.WriteJSON(w, 401, 40101, nil, err.Error())
		return
	}
	if !res.Require2FA && res.Token != "" {
		http.SetCookie(w, &http.Cookie{
			Name:     auth.SessionCookieName,
			Value:    res.Token,
			Path:     "/",
			HttpOnly: true,
			Secure:   s.isHTTPSRequest(r),
			SameSite: http.SameSiteStrictMode,
			MaxAge:   int(auth.SessionTTL.Seconds()),
		})
		go s.notifyLoginSuccess(req.Username, s.authSvc.ClientIP(r), r.UserAgent())
		if strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Panel-Client")), "mobile-app") {
			auth.WriteJSON(w, 200, 0, map[string]any{
				"require_2fa":   false,
				"username":      res.Username,
				"session_token": res.Token,
			}, "ok")
			return
		}
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handleVerify2FA(w http.ResponseWriter, r *http.Request) {
	if !s.authSvc.CheckCSRF(r) {
		auth.WriteJSON(w, 403, 40305, nil, "CSRF validation failed: cross-origin request blocked")
		return
	}
	if banned, _ := s.authSvc.CheckIPBlacklist(r); banned {
		auth.WriteJSON(w, 403, 40302, nil, "该 IP 累计登录失败 5 次，已被拉黑限制 24 小时")
		return
	}
	if !s.authSvc.CheckIPWhitelist(r) {
		auth.WriteJSON(w, 403, 40301, nil, "IP not in whitelist")
		return
	}
	if !s.authSvc.CheckEntrance(r) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	var req struct {
		MFATicket string `json:"mfa_ticket"`
		Code      string `json:"code"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	res, err := s.authSvc.Verify2FALogin(req.MFATicket, req.Code, s.authSvc.ClientIP(r), r.UserAgent())
	if err != nil {
		if errors.Is(err, auth.ErrIPBanned) {
			go s.notifyLoginEvent("", s.authSvc.ClientIP(r), r.UserAgent(), "", true)
			auth.WriteJSON(w, 403, 40302, nil, err.Error())
			return
		}
		auth.WriteJSON(w, 401, 40102, nil, err.Error())
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     auth.SessionCookieName,
		Value:    res.Token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.isHTTPSRequest(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(auth.SessionTTL.Seconds()),
	})
	go s.notifyLoginSuccess(res.Username, s.authSvc.ClientIP(r), r.UserAgent())
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Panel-Client")), "mobile-app") {
		auth.WriteJSON(w, 200, 0, map[string]any{
			"require_2fa":   false,
			"username":      res.Username,
			"session_token": res.Token,
		}, "ok")
		return
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if !s.authSvc.CheckCSRF(r) {
		auth.WriteJSON(w, 403, 40305, nil, "CSRF validation failed: cross-origin request blocked")
		return
	}
	s.authSvc.Logout(r)
	http.SetCookie(w, &http.Cookie{
		Name:     auth.SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.isHTTPSRequest(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.GetPrincipal(r)
	var totpEnabled int
	_ = s.st.DB.QueryRow(`SELECT totp_enabled FROM users WHERE id=?`, p.UserID).Scan(&totpEnabled)
	role := auth.NormalizeRoleKey(p.Role)
	var settings map[string]string
	if role == "viewer" {
		settings = map[string]string{
			"panel_name":     s.st.GetSetting("panel_name"),
			"theme":          s.st.GetSetting("theme"),
			"network_region": s.st.GetSetting("network_region"),
			"panel_lang":     s.st.GetSetting("panel_lang"),
		}
	} else {
		settings, _ = s.st.GetAllSettings()
	}
	perms := p.Permissions
	if p.IsAdmin() {
		perms = map[string][]string{"*": {"read", "write", "exec"}}
	} else if len(perms) == 0 && p.IsViewer() {
		perms = map[string][]string{"*": {"read"}}
	}
	nodeGrants := p.NodeGrants
	if len(nodeGrants) == 0 {
		nodeGrants = []string{"*"}
	}
	auth.WriteJSON(w, 200, 0, map[string]any{
		"user_id":          p.UserID,
		"username":         p.Username,
		"role":             role,
		"is_admin":         p.IsAdmin(),
		"permissions":      perms,
		"node_grants":      nodeGrants,
		"container_grants": p.ContainerGrants,
		"totp_enabled":     totpEnabled == 1,
		"settings":         settings,
	}, "ok")
}

func (s *Server) handle2FASetup(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.GetPrincipal(r)
	var enabled int
	_ = s.st.DB.QueryRow(`SELECT totp_enabled FROM users WHERE id=?`, p.UserID).Scan(&enabled)
	if enabled == 1 {
		auth.WriteJSON(w, 400, 40001, nil, "disable existing 2FA before setting up a new secret")
		return
	}
	sec, err := auth.GenerateTOTPSecret()
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	enc, _ := s.st.Vault.Encrypt(sec)
	_, _ = s.st.DB.Exec(`UPDATE users SET totp_pending_secret_enc=? WHERE id=?`, enc, p.UserID)
	uri := auth.TOTPUri("Panel", p.Username, sec)
	qr, _ := vault.QRMatrix(uri)
	auth.WriteJSON(w, 200, 0, map[string]any{
		"secret":    sec,
		"uri":       uri,
		"qr_matrix": qr,
	}, "ok")
}

func (s *Server) handle2FAEnable(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.GetPrincipal(r)
	var req struct {
		Code string `json:"code"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	var pendEnc, curEnc string
	_ = s.st.DB.QueryRow(`SELECT COALESCE(totp_pending_secret_enc,''), COALESCE(totp_secret_enc,'') FROM users WHERE id=?`, p.UserID).Scan(&pendEnc, &curEnc)
	targetEnc := pendEnc
	if targetEnc == "" {
		targetEnc = curEnc
	}
	sec, _ := s.st.Vault.Decrypt(targetEnc)
	okStep, step := auth.VerifyTOTPStep(sec, req.Code, time.Now())
	if !okStep {
		auth.WriteJSON(w, 400, 40001, nil, "invalid 6-digit TOTP code")
		return
	}
	codes := make([]string, 0, 8)
	hashes := make([]string, 0, 8)
	for i := 0; i < 8; i++ {
		rc := strings.ToUpper(vault.RandomHex(4))
		codes = append(codes, rc[:4]+"-"+rc[4:])
		hashes = append(hashes, vault.SHA256Hex(rc[:4]+"-"+rc[4:]))
	}
	hashesJSON, _ := json.Marshal(hashes)
	_, _ = s.st.DB.Exec(`UPDATE users SET totp_enabled=1, totp_secret_enc=?, totp_pending_secret_enc='', totp_recovery_codes_json=?, totp_last_step=? WHERE id=?`,
		targetEnc, string(hashesJSON), step, p.UserID)
	auth.WriteJSON(w, 200, 0, map[string]any{"recovery_codes": codes}, "ok")
}

func (s *Server) handle2FADisable(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.GetPrincipal(r)
	if p.ViaAPITok {
		auth.WriteJSON(w, 403, 40303, nil, "cannot disable 2FA via API token")
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		Code            string `json:"code"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	var pwHash, totpEnc, recoveryJSON string
	var totpEnabled int
	if err := s.st.DB.QueryRow(`SELECT password_hash, COALESCE(totp_secret_enc,''), COALESCE(totp_recovery_codes_json,'[]'), totp_enabled FROM users WHERE id=?`, p.UserID).
		Scan(&pwHash, &totpEnc, &recoveryJSON, &totpEnabled); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "user not found")
		return
	}
	if !store.VerifyPassword(req.CurrentPassword, pwHash) {
		auth.WriteJSON(w, 401, 40101, nil, "current password is incorrect")
		return
	}
	if totpEnabled == 1 && totpEnc != "" {
		sec, _ := s.st.Vault.Decrypt(totpEnc)
		cleanCode := strings.TrimSpace(req.Code)
		okCode, _ := auth.VerifyTOTPStep(sec, cleanCode, time.Now())
		if !okCode && cleanCode != "" {
			var hashes []string
			if json.Unmarshal([]byte(recoveryJSON), &hashes) == nil {
				h := vault.SHA256Hex(strings.ToUpper(cleanCode))
				for _, item := range hashes {
					if subtle.ConstantTimeCompare([]byte(item), []byte(h)) == 1 {
						okCode = true
						break
					}
				}
			}
		}
		if !okCode {
			auth.WriteJSON(w, 400, 40001, nil, "valid 2FA code or recovery code is required")
			return
		}
	}
	_, _ = s.st.DB.Exec(`UPDATE users SET totp_enabled=0, totp_secret_enc='', totp_pending_secret_enc='', totp_recovery_codes_json='[]', totp_last_step=0 WHERE id=?`, p.UserID)
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.GetPrincipal(r)
	now := time.Now().Unix()
	rows, err := s.st.DB.Query(`SELECT id, ip, user_agent, last_seen_at, created_at FROM sessions WHERE user_id=? AND expires_at > ? ORDER BY last_seen_at DESC`, p.UserID, now)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	list := make([]map[string]any, 0)
	for rows.Next() {
		var id, ip, ua string
		var ls, ca int64
		if rows.Scan(&id, &ip, &ua, &ls, &ca) == nil {
			list = append(list, map[string]any{"id": id, "ip": ip, "user_agent": ua, "last_seen_at": ls, "created_at": ca, "current": id == p.SessionID})
		}
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleRevokeSession(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.GetPrincipal(r)
	_, _ = s.st.DB.Exec(`DELETE FROM sessions WHERE id=? AND user_id=?`, r.PathValue("id"), p.UserID)
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleListAPIKeys(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.GetPrincipal(r)
	rows, err := s.st.DB.Query(`SELECT id, user_id, name, token_prefix, scopes_json, allowed_ips_json, expires_at, last_used_at, created_at FROM api_tokens WHERE user_id=? ORDER BY created_at DESC`, p.UserID)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	list := make([]map[string]any, 0)
	for rows.Next() {
		var id, uid, nm, pf, sc, ips string
		var exp, lu, ca int64
		if rows.Scan(&id, &uid, &nm, &pf, &sc, &ips, &exp, &lu, &ca) == nil {
			list = append(list, map[string]any{"id": id, "user_id": uid, "name": nm, "token_prefix": pf, "scopes_json": sc, "allowed_ips_json": ips, "expires_at": exp, "last_used_at": lu, "created_at": ca})
		}
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.GetPrincipal(r)
	if p.ViaAPITok {
		var callerScopes []string
		hasWildcard := json.Unmarshal([]byte(p.TokenScope), &callerScopes) == nil && func() bool {
			for _, sc := range callerScopes {
				if strings.TrimSpace(sc) == "*" {
					return true
				}
			}
			return false
		}()
		if !hasWildcard {
			auth.WriteJSON(w, 403, 40303, nil, "cannot create API keys from a scoped API token")
			return
		}
	}
	var req struct {
		Name          string `json:"name"`
		Scopes        string `json:"scopes"`
		AllowedIPs    string `json:"allowed_ips"`
		ExpiresAt     int64  `json:"expires_at"`
		ExpiresInDays int    `json:"expires_in_days"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		req.Name = "ci-token"
	}
	scopesStr := strings.TrimSpace(req.Scopes)
	if scopesStr == "" {
		scopesStr = `["*"]`
	}
	var parsedScopes []string
	if err := json.Unmarshal([]byte(scopesStr), &parsedScopes); err != nil || len(parsedScopes) == 0 {
		auth.WriteJSON(w, 400, 40001, nil, "scopes must be a non-empty JSON string array")
		return
	}
	for _, sc := range parsedScopes {
		clean := strings.ToLower(strings.TrimSpace(sc))
		if !reAPIScope.MatchString(clean) {
			auth.WriteJSON(w, 400, 40001, nil, "invalid scope entry: "+sc)
			return
		}
	}
	ipsStr := strings.TrimSpace(req.AllowedIPs)
	if ipsStr == "" {
		ipsStr = `[]`
	}
	var parsedIPs []string
	if err := json.Unmarshal([]byte(ipsStr), &parsedIPs); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, "allowed_ips must be a JSON string array")
		return
	}
	for _, entry := range parsedIPs {
		e := strings.TrimSpace(entry)
		if e == "" {
			continue
		}
		if strings.Contains(e, "/") {
			if _, _, err := net.ParseCIDR(e); err != nil {
				auth.WriteJSON(w, 400, 40001, nil, "invalid CIDR in allowed_ips: "+entry)
				return
			}
		} else if net.ParseIP(e) == nil {
			auth.WriteJSON(w, 400, 40001, nil, "invalid IP in allowed_ips: "+entry)
			return
		}
	}
	now := time.Now().Unix()
	expAt := req.ExpiresAt
	if expAt == 0 && req.ExpiresInDays > 0 {
		expAt = now + int64(req.ExpiresInDays)*86400
	}

	raw := "pnl_live_" + vault.RandomHex(16)
	prefix := raw[:16] + "..."
	id := newID("ak")
	_, err := s.st.DB.Exec(`INSERT INTO api_tokens(id, user_id, name, token_prefix, token_hash, scopes_json, allowed_ips_json, expires_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, p.UserID, req.Name, prefix, vault.SHA256Hex(raw), scopesStr, ipsStr, expAt, now)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"id": id, "token": raw, "prefix": prefix, "expires_at": expAt}, "ok")
}

func (s *Server) notifyLoginSuccess(username, ip, ua string) {
	if username == "" {
		return
	}
	var prevIP string
	_ = s.st.DB.QueryRow(`SELECT ip FROM sessions WHERE user_id=(SELECT id FROM users WHERE username=? LIMIT 1) AND ip != ? ORDER BY created_at DESC LIMIT 1`, username, ip).Scan(&prevIP)
	s.notifyLoginEvent(username, ip, ua, prevIP, false)
}

func (s *Server) notifyLoginEvent(username, ip, ua, prevIP string, banned bool) {
	if s.st == nil || s.notifySvc == nil {
		return
	}
	if strings.EqualFold(strings.TrimSpace(s.st.GetSetting("login_notify_enabled")), "false") {
		return
	}
	if !banned {
		// Notify only when logging in from a different IP than previous session, or non-loopback IP if no prior record
		if prevIP == "" {
			if parsed := net.ParseIP(strings.TrimSpace(ip)); parsed == nil || parsed.IsLoopback() || parsed.IsPrivate() {
				return
			}
		} else if prevIP == ip {
			return
		}
	}
	geo := ""
	if code, name := s.lookupNodeGeo(ip); name != "" || code != "" {
		if name != "" {
			geo = " (" + name + ")"
		} else {
			geo = " (" + code + ")"
		}
	}
	ts := time.Now().Format("2006-01-02 15:04:05")
	if banned {
		title := "[Panel 安全] 登录爆破 IP 已被封禁"
		body := fmt.Sprintf("IP: %s%s\n时间: %s\nUA: %s\n说明: 连续失败达到阈值，已自动拉黑 24 小时。", ip, geo, ts, ua)
		s.notifySvc.Broadcast("security", title, body)
		s.st.RecordAlertEvent("local", "security", "critical", title, body)
		return
	}
	title := "[Panel 安全] 新 IP 登录提醒: " + username
	body := fmt.Sprintf("账号: %s\nIP: %s%s\n时间: %s\nUA: %s", username, ip, geo, ts, ua)
	if prevIP != "" {
		body += "\n上次 IP: " + prevIP
	}
	s.notifySvc.Broadcast("security", title, body)
	s.st.RecordAlertEvent("local", "security", "warn", title, body)
}

func (s *Server) handleDeleteAPIKey(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.GetPrincipal(r)
	_, _ = s.st.DB.Exec(`DELETE FROM api_tokens WHERE id=? AND user_id=?`, r.PathValue("id"), p.UserID)
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

