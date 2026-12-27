package api

import (
	"net/http"

	"panel/internal/auth"
	"panel/internal/server/iac"
)

func (s *Server) registerIaCRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/iac/export", s.handleIaCExport)
	reg("POST /api/v1/iac/apply", s.handleIaCApply)
}

func (s *Server) handleIaCExport(w http.ResponseWriter, r *http.Request) {
	b, err := iac.Export(s.st)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, b, "ok")
}

func (s *Server) handleIaCApply(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DryRun bool       `json:"dry_run"`
		Bundle iac.Bundle `json:"bundle"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if !req.DryRun && !auth.RequireConfirm(w, r) {
		return
	}
	diffs, err := iac.Apply(s.st, req.Bundle, req.DryRun)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if !req.DryRun {
		uid, uname := s.actor(r)
		s.st.WriteAudit(uid, uname, "operation", "local", "iac", "iac_apply", "bundle", s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "applied")
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"dry_run": req.DryRun, "diffs": diffs}, "ok")
}
