package api

import (
	"net/http"
	"strconv"

	"panel/internal/agentcore/disk"
	"panel/internal/agentcore/hostsys"
	"panel/internal/auth"
)

func (s *Server) handleNetworkTables(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	res := hostsys.NetworkTables(q.Get("proto"), q.Get("state"), q.Get("q"))
	auth.WriteJSON(w, 200, 0, res, "ok")
}

// ==================== DISK FSTAB ====================

func (s *Server) handleDiskListFstab(w http.ResponseWriter, r *http.Request) {
	ov, err := disk.ListFstab(s.st)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, ov, "ok")
}

func (s *Server) handleDiskAddFstab(w http.ResponseWriter, r *http.Request) {
	var entry disk.FstabEntry
	if err := decodeBody(r, &entry); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	_, actorName := s.actor(r)
	if err := disk.AddFstabEntry(s.st, entry, actorName); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleDiskDeleteFstab(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	lineNo, err := strconv.Atoi(r.PathValue("lineNo"))
	if err != nil || lineNo <= 0 {
		auth.WriteJSON(w, 400, 40001, nil, "invalid line number")
		return
	}
	_, actorName := s.actor(r)
	if err := disk.DeleteFstabEntry(s.st, lineNo, actorName); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleDiskVerifyFstab(w http.ResponseWriter, r *http.Request) {
	out, err := disk.VerifyFstab(s.st)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}

func (s *Server) handleDiskMountAllFstab(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	out, err := disk.MountAll(s.st)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}

// ==================== DATABASE SQL CONSOLE & SQLITE ====================

