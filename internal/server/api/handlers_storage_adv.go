package api

import (
	"context"
	"net/http"
	"time"

	"panel/internal/agentcore/disk"
	"panel/internal/auth"
)

func (s *Server) registerStorageAdvRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/disks/pools", s.handleDiskListPools)
	reg("POST /api/v1/disks/pools/snapshots", s.handleDiskCreatePoolSnap)
}

func (s *Server) handleDiskListPools(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	pools, snaps := disk.ListPoolsAndSnapshots(ctx)
	auth.WriteJSON(w, 200, 0, map[string]any{"pools": pools, "snapshots": snaps}, "ok")
}

func (s *Server) handleDiskCreatePoolSnap(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	var req struct {
		Type    string `json:"type"`
		Dataset string `json:"dataset"`
		Name    string `json:"name"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	out, err := disk.CreatePoolSnapshot(ctx, req.Type, req.Dataset, req.Name)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, map[string]string{"output": out}, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}
