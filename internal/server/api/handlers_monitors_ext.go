package api

import (
	"net/http"
	"strings"
	"time"

	"panel/internal/auth"
)

// AlertSilence represents a temporary maintenance window suppressing push notifications for a node (or "*").
type AlertSilence struct {
	ID        string `json:"id"`
	NodeID    string `json:"node_id"`
	Reason    string `json:"reason"`
	ExpiresAt int64  `json:"expires_at"`
	CreatedAt int64  `json:"created_at"`
}

func (s *Server) handleApplyAlertPreset(w http.ResponseWriter, r *http.Request) {
	presets := map[string]string{
		"alert_enabled":         "true",
		"alert_cpu_threshold":   "90",
		"alert_mem_threshold":   "90",
		"alert_disk_threshold":  "90",
		"alert_consec_count":    "3",
		"alert_notify_recovery": "true",
		"alert_container_exit":  "true",
		"alert_cert_days":       "3",
		"alert_panel_cert_days": "2",
		"alert_node_expire_days": "7",
	}
	for k, v := range presets {
		_ = s.st.SetSetting(k, v, false)
	}
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "operation", "local", "monitors", "alert_preset_apply", "recommended", s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "")
	auth.WriteJSON(w, 200, 0, presets, "ok")
}

func (s *Server) handleListAlertSilences(w http.ResponseWriter, r *http.Request) {
	now := time.Now().Unix()
	_, _ = s.st.DB.Exec(`DELETE FROM alert_silences WHERE expires_at <= ?`, now)
	rows, err := s.st.DB.Query(`SELECT id, node_id, COALESCE(reason,''), expires_at, created_at FROM alert_silences WHERE expires_at > ? ORDER BY expires_at ASC`, now)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	list := make([]AlertSilence, 0)
	for rows.Next() {
		var it AlertSilence
		if rows.Scan(&it.ID, &it.NodeID, &it.Reason, &it.ExpiresAt, &it.CreatedAt) == nil {
			list = append(list, it)
		}
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleCreateAlertSilence(w http.ResponseWriter, r *http.Request) {
	var req struct {
		NodeID          string `json:"node_id"`
		DurationMinutes int    `json:"duration_minutes"`
		Reason          string `json:"reason"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	nid := strings.TrimSpace(req.NodeID)
	if nid == "" {
		nid = "*"
	}
	dur := req.DurationMinutes
	if dur <= 0 {
		dur = 60
	}
	if dur > 7*24*60 {
		dur = 7 * 24 * 60
	}
	now := time.Now().Unix()
	it := AlertSilence{
		ID:        newID("sil"),
		NodeID:    nid,
		Reason:    strings.TrimSpace(req.Reason),
		ExpiresAt: now + int64(dur*60),
		CreatedAt: now,
	}
	if _, err := s.st.DB.Exec(`INSERT INTO alert_silences(id, node_id, reason, expires_at, created_at) VALUES (?, ?, ?, ?, ?)`,
		it.ID, it.NodeID, it.Reason, it.ExpiresAt, it.CreatedAt); err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, it, "ok")
}

func (s *Server) handleDeleteAlertSilence(w http.ResponseWriter, r *http.Request) {
	_, _ = s.st.DB.Exec(`DELETE FROM alert_silences WHERE id=?`, strings.TrimSpace(r.PathValue("id")))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}
