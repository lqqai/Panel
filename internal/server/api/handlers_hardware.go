package api

import (
	"net/http"
	"strconv"
	"strings"

	"panel/internal/agentcore/metrics"
	"panel/internal/auth"
)

func (s *Server) handleMetricsHardware(w http.ResponseWriter, r *http.Request) {
	if s.mc != nil {
		ov := s.mc.Overview()
		auth.WriteJSON(w, 200, 0, ov.Hardware, "ok")
		return
	}
	auth.WriteJSON(w, 200, 0, metrics.CollectHardwareSnapshot(), "ok")
}

func (s *Server) handleContainerMetricsHistory(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		auth.WriteJSON(w, 400, 40001, nil, "container id is required")
		return
	}
	hours, _ := strconv.Atoi(r.URL.Query().Get("hours"))
	if hours <= 0 || hours > 168 {
		hours = 24
	}
	pts, err := s.dm.QueryContainerMetrics("local", id, hours)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"items": pts, "hours": hours}, "ok")
}
