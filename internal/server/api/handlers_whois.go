package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"panel/internal/auth"
	"panel/internal/server/monitors"
)

func (s *Server) registerWhoisRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/monitors/domains", s.handleListDomainMonitors)
	reg("POST /api/v1/monitors/domains", s.handleSaveDomainMonitor)
	reg("DELETE /api/v1/monitors/domains/{id}", s.handleDeleteDomainMonitor)
	reg("POST /api/v1/monitors/domains/{id}/check", s.handleCheckDomainMonitor)
}

func (s *Server) handleListDomainMonitors(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, domain, registrar, expires_at, days_left, warn_days, last_checked_at, last_error, enabled, created_at FROM domain_monitors ORDER BY days_left ASC, domain ASC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, dom, regName, lerr string
		var expAt, lck, ca int64
		var dl, wd, en int
		if rows.Scan(&id, &dom, &regName, &expAt, &dl, &wd, &lck, &lerr, &en, &ca) == nil {
			out = append(out, map[string]any{
				"id": id, "domain": dom, "registrar": regName, "expires_at": expAt,
				"days_left": dl, "warn_days": wd, "last_checked_at": lck,
				"last_error": lerr, "enabled": en == 1, "created_at": ca,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleSaveDomainMonitor(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Domain   string `json:"domain"`
		WarnDays int    `json:"warn_days"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	dom := strings.ToLower(strings.TrimSpace(req.Domain))
	if dom == "" {
		auth.WriteJSON(w, 400, 40001, nil, "domain is required")
		return
	}
	if req.WarnDays <= 0 {
		req.WarnDays = 30
	}
	now := time.Now().Unix()
	id := newID("dom")
	_, err := s.st.DB.Exec(`INSERT INTO domain_monitors(id, domain, warn_days, enabled, created_at, updated_at) VALUES (?,?,?,1,?,?)
		ON CONFLICT(domain) DO UPDATE SET warn_days=excluded.warn_days, updated_at=excluded.updated_at`,
		id, dom, req.WarnDays, now, now)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"id": id, "domain": dom}, "ok")
}

func (s *Server) handleDeleteDomainMonitor(w http.ResponseWriter, r *http.Request) {
	_, _ = s.st.DB.Exec(`DELETE FROM domain_monitors WHERE id=?`, r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleCheckDomainMonitor(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var dom string
	var warnDays int
	if err := s.st.DB.QueryRow(`SELECT domain, warn_days FROM domain_monitors WHERE id=?`, id).Scan(&dom, &warnDays); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "domain monitor not found")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	now := time.Now().Unix()
	res, err := monitors.CheckDomainWHOIS(ctx, s.st, dom)
	if err != nil {
		_, _ = s.st.DB.Exec(`UPDATE domain_monitors SET last_checked_at=?, last_error=?, updated_at=? WHERE id=?`, now, err.Error(), now, id)
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	_, _ = s.st.DB.Exec(`UPDATE domain_monitors SET registrar=?, expires_at=?, days_left=?, last_checked_at=?, last_error='', updated_at=? WHERE id=?`,
		res.Registrar, res.ExpiresAt, res.DaysLeft, now, now, id)
	auth.WriteJSON(w, 200, 0, res, "ok")
}
