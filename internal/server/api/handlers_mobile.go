package api

import (
	"net/http"
	"strings"
	"time"

	"panel/internal/auth"
	"panel/internal/version"
)

func (s *Server) mobileCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" {
			allowed := strings.EqualFold(origin, "capacitor://localhost") || strings.EqualFold(origin, "ionic://localhost")
			if !allowed {
				if extra := strings.TrimSpace(s.st.GetSetting("mobile_cors_origins")); extra != "" {
					for _, item := range strings.Split(extra, ",") {
						if strings.EqualFold(strings.TrimSpace(item), origin) {
							allowed = true
							break
						}
					}
				}
			}
			if allowed {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Node-ID, X-Requested-With, X-Confirm-Action, X-Panel-Client, X-Entrance-Code, X-Share-Password")
				if r.Method == http.MethodOptions {
					w.WriteHeader(http.StatusNoContent)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// handleMobileWidgetSummary returns a compact JSON payload suitable for iOS WidgetKit / Shortcuts.
func (s *Server) handleMobileWidgetSummary(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	total, online := 0, 0
	if nodes, err := s.hub.ListNodes(); err == nil {
		total = len(nodes)
		for _, n := range nodes {
			if n.IsLocal || n.Status == "online" {
				online++
			}
		}
	}
	var cpuPct, memPct, diskPct float64
	if s.mc != nil {
		ov := s.mc.Overview()
		cpuPct = ov.Latest.CPUPct
		memPct = ov.Latest.MemPct
		diskPct = ov.DiskPct
	}
	var alerts24h, expCerts int
	_ = s.st.DB.QueryRow(`SELECT COUNT(1) FROM alert_events WHERE created_at >= ? AND level IN ('warn','critical')`, now.Add(-24*time.Hour).Unix()).Scan(&alerts24h)
	_ = s.st.DB.QueryRow(`SELECT COUNT(1) FROM certificates WHERE not_after > 0 AND not_after <= ?`, now.Add(14*24*time.Hour).Unix()).Scan(&expCerts)

	auth.WriteJSON(w, 200, 0, map[string]any{
		"nodes_total":    total,
		"nodes_online":   online,
		"local_cpu_pct":  cpuPct,
		"local_mem_pct":  memPct,
		"local_disk_pct": diskPct,
		"alerts_24h":     alerts24h,
		"expiring_certs": expCerts,
		"version":        version.Version,
		"updated_at":     now.Unix(),
	}, "ok")
}
