package api

import (
	"net/http"
	"strings"

	"panel/internal/auth"
)

func (s *Server) requestOriginAndRPID(r *http.Request) (origin, rpID string) {
	origin = strings.TrimSpace(r.Header.Get("Origin"))
	if origin != "" {
		rpID = auth.ExtractRPID(origin)
	}
	if rpID == "" {
		rpID = auth.ExtractRPID(r.Host)
	}
	return origin, rpID
}

func (s *Server) handleListPasskeys(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.GetPrincipal(r)
	list, err := s.authSvc.ListPasskeys(p.UserID)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handlePasskeyRegisterBegin(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.GetPrincipal(r)
	_, rpID := s.requestOriginAndRPID(r)
	opts, err := s.authSvc.BeginPasskeyRegistration(p.UserID, p.Username, rpID)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, opts, "ok")
}

func (s *Server) handlePasskeyRegisterFinish(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.GetPrincipal(r)
	origin, _ := s.requestOriginAndRPID(r)
	var req struct {
		Name        string   `json:"name"`
		ClientData  string   `json:"clientDataJSON"`
		Attestation string   `json:"attestationObject"`
		Transports  []string `json:"transports"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	cred, err := s.authSvc.FinishPasskeyRegistration(p.UserID, req.Name, origin, req.ClientData, req.Attestation, req.Transports)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	s.st.WriteAudit(p.UserID, p.Username, "security", "local", "auth", "passkey_register", cred.Name, s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "")
	auth.WriteJSON(w, 200, 0, cred, "ok")
}

func (s *Server) handleDeletePasskey(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.GetPrincipal(r)
	if err := s.authSvc.DeletePasskey(p.UserID, r.PathValue("id")); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handlePasskeyLoginBegin(w http.ResponseWriter, r *http.Request) {
	if !s.authSvc.CheckCSRF(r) {
		auth.WriteJSON(w, 403, 40305, nil, "CSRF validation failed")
		return
	}
	if banned, _ := s.authSvc.CheckIPBlacklist(r); banned {
		auth.WriteJSON(w, 403, 40302, nil, "IP blacklisted")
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
	if isDemoMode() {
		auth.WriteJSON(w, http.StatusForbidden, 40309, nil, "公开演示模式仅允许使用 demo 只读账号登录")
		return
	}
	var req struct {
		Username string `json:"username"`
	}
	_ = decodeBody(r, &req)
	_, rpID := s.requestOriginAndRPID(r)
	opts, err := s.authSvc.BeginPasskeyLogin(req.Username, rpID)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, opts, "ok")
}

func (s *Server) handlePasskeyLoginFinish(w http.ResponseWriter, r *http.Request) {
	if !s.authSvc.CheckCSRF(r) {
		auth.WriteJSON(w, 403, 40305, nil, "CSRF validation failed")
		return
	}
	if banned, _ := s.authSvc.CheckIPBlacklist(r); banned {
		auth.WriteJSON(w, 403, 40302, nil, "IP blacklisted")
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
	if isDemoMode() {
		auth.WriteJSON(w, http.StatusForbidden, 40309, nil, "公开演示模式仅允许使用 demo 只读账号登录")
		return
	}
	origin, _ := s.requestOriginAndRPID(r)
	var req struct {
		CredentialID string `json:"id"`
		ClientData   string `json:"clientDataJSON"`
		AuthData     string `json:"authenticatorData"`
		Signature    string `json:"signature"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	res, err := s.authSvc.FinishPasskeyLogin(origin, req.CredentialID, req.ClientData, req.AuthData, req.Signature, s.authSvc.ClientIP(r), r.UserAgent())
	if err != nil {
		auth.WriteJSON(w, 401, 40101, nil, err.Error())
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
