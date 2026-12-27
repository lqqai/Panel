package api

import (
	"net/http"
	"strings"
	"time"

	"panel/internal/auth"
)

func (s *Server) registerMobileRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/mobile/push-tokens", s.handleListMobilePushTokens)
	reg("POST /api/v1/mobile/push-tokens", s.handleSaveMobilePushToken)
	reg("DELETE /api/v1/mobile/push-tokens/{id}", s.handleDeleteMobilePushToken)
}

func (s *Server) handleListMobilePushTokens(w http.ResponseWriter, r *http.Request) {
	uid, _ := s.actor(r)
	rows, err := s.st.DB.Query(`SELECT id, platform, device_name, endpoint_url, enabled, created_at FROM mobile_push_tokens WHERE user_id=? ORDER BY created_at DESC`, uid)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, plat, dev, ep string
		var en int
		var ca int64
		if rows.Scan(&id, &plat, &dev, &ep, &en, &ca) == nil {
			out = append(out, map[string]any{"id": id, "platform": plat, "device_name": dev, "endpoint_url": ep, "enabled": en == 1, "created_at": ca})
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleSaveMobilePushToken(w http.ResponseWriter, r *http.Request) {
	uid, _ := s.actor(r)
	var req struct {
		Platform    string `json:"platform"` // ios | android
		DeviceName  string `json:"device_name"`
		Token       string `json:"token"`
		EndpointURL string `json:"endpoint_url"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	req.Platform = strings.ToLower(strings.TrimSpace(req.Platform))
	req.Token = strings.TrimSpace(req.Token)
	if (req.Platform != "ios" && req.Platform != "android") || req.Token == "" {
		auth.WriteJSON(w, 400, 40001, nil, "platform (ios|android) and token are required")
		return
	}
	now := time.Now().Unix()
	id := newID("mpt")
	_, err := s.st.DB.Exec(`INSERT INTO mobile_push_tokens(id, user_id, platform, device_name, token, endpoint_url, enabled, created_at, updated_at) VALUES (?,?,?,?,?,?,1,?,?)`,
		id, uid, req.Platform, strings.TrimSpace(req.DeviceName), req.Token, strings.TrimSpace(req.EndpointURL), now, now)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"id": id}, "ok")
}

func (s *Server) handleDeleteMobilePushToken(w http.ResponseWriter, r *http.Request) {
	uid, _ := s.actor(r)
	_, _ = s.st.DB.Exec(`DELETE FROM mobile_push_tokens WHERE id=? AND user_id=?`, r.PathValue("id"), uid)
	auth.WriteJSON(w, 200, 0, nil, "ok")
}
