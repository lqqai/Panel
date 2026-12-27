package api

import (
	"net/http"
	"strconv"

	"panel/internal/agentcore/disk"
	"panel/internal/agentcore/tools"
	"panel/internal/auth"
)

func (s *Server) handleToolsDNSPropagation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Domain     string `json:"domain"`
		RecordType string `json:"record_type"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	res, err := tools.CheckDNSPropagation(r.Context(), req.Domain, req.RecordType)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handleDiskAnalyzeTree(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	limit := 40
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 100 {
			limit = n
		}
	}
	res, err := disk.AnalyzePath(r.Context(), p, limit)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}
