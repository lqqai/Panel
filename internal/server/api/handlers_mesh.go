package api

import (
	"context"
	"net"
	"net/http"
	"strings"
	"time"

	"panel/internal/agentcore/mesh"
	"panel/internal/auth"
)

func (s *Server) registerMeshRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/network/mesh/status", s.handleMeshStatus)
	reg("POST /api/v1/network/mesh/{engine}/up", s.handleMeshUp)
	reg("POST /api/v1/network/mesh/{engine}/down", s.handleMeshDown)
	reg("GET /api/v1/wg/traffic", s.handleWGTraffic)
	reg("PUT /api/v1/wg/config", s.handleWGUpdateConfig)
}

func (s *Server) handleWGUpdateConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CIDRv6 string `json:"cidr_v6"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	c6 := strings.TrimSpace(req.CIDRv6)
	if c6 != "" {
		ip, _, err := net.ParseCIDR(c6)
		if err != nil || ip == nil || ip.To4() != nil || !strings.Contains(c6, ":") {
			auth.WriteJSON(w, 400, 40001, nil, "invalid IPv6 CIDR (e.g. fd66::/64)")
			return
		}
	}
	_, err := s.st.DB.Exec(`UPDATE wg_networks SET cidr_v6=?, updated_at=?`, c6, time.Now().Unix())
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"cidr_v6": c6}, "ok")
}

func (s *Server) handleMeshStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	auth.WriteJSON(w, 200, 0, mesh.Status(ctx), "ok")
}

func (s *Server) handleMeshUp(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	var req mesh.UpRequest
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	out, err := mesh.Up(ctx, r.PathValue("engine"), req)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, map[string]string{"output": out}, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}

func (s *Server) handleMeshDown(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	out, err := mesh.Down(ctx, r.PathValue("engine"))
	if err != nil {
		auth.WriteJSON(w, 400, 40001, map[string]string{"output": out}, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}

func (s *Server) handleWGTraffic(w http.ResponseWriter, r *http.Request) {
	since := time.Now().Add(-24 * time.Hour).Unix()
	rows, err := s.st.DB.Query(`SELECT peer_id, rx_bytes, tx_bytes, rx_bps, tx_bps, ts FROM wg_traffic_points WHERE ts >= ? ORDER BY ts ASC LIMIT 2000`, since)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var pid string
		var rx, tx, rxb, txb, ts int64
		if rows.Scan(&pid, &rx, &tx, &rxb, &txb, &ts) == nil {
			out = append(out, map[string]any{"peer_id": pid, "rx_bytes": rx, "tx_bytes": tx, "rx_bps": rxb, "tx_bps": txb, "ts": ts})
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}
