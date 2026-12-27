package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"panel/internal/agentcore/pve"
	"panel/internal/auth"
)

func (s *Server) registerPVERoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/pve/clusters", s.handlePVEListClusters)
	reg("POST /api/v1/pve/clusters", s.handlePVESaveCluster)
	reg("DELETE /api/v1/pve/clusters/{id}", s.handlePVEDeleteCluster)
	reg("GET /api/v1/pve/clusters/{id}/guests", s.handlePVEListGuests)
	reg("POST /api/v1/pve/clusters/{id}/guests/{vmid}/{action}", s.handlePVEGuestAction)
}

func (s *Server) loadPVECluster(id string) (pve.Cluster, error) {
	var c pve.Cluster
	var secEnc string
	var ins, en int
	err := s.st.DB.QueryRow(`SELECT id, name, api_url, token_id, token_secret_enc, insecure_tls, enabled FROM pve_clusters WHERE id=?`, id).
		Scan(&c.ID, &c.Name, &c.APIURL, &c.TokenID, &secEnc, &ins, &en)
	if err != nil {
		return c, err
	}
	c.InsecureTLS = ins == 1
	c.Enabled = en == 1
	if secEnc != "" {
		c.TokenSecret, _ = s.st.Vault.Decrypt(secEnc)
	}
	return c, nil
}

func (s *Server) handlePVEListClusters(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, name, api_url, token_id, insecure_tls, enabled, created_at FROM pve_clusters ORDER BY created_at DESC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, url, tid string
		var ins, en int
		var ca int64
		if rows.Scan(&id, &name, &url, &tid, &ins, &en, &ca) == nil {
			out = append(out, map[string]any{
				"id": id, "name": name, "api_url": url, "token_id": tid,
				"insecure_tls": ins == 1, "enabled": en == 1, "created_at": ca,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handlePVESaveCluster(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		APIURL      string `json:"api_url"`
		TokenID     string `json:"token_id"`
		TokenSecret string `json:"token_secret"`
		InsecureTLS bool   `json:"insecure_tls"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.APIURL) == "" || strings.TrimSpace(req.TokenID) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "name, api_url, and token_id are required")
		return
	}
	secEnc := ""
	if req.TokenSecret != "" && !strings.HasPrefix(req.TokenSecret, "••") {
		secEnc, _ = s.st.Vault.Encrypt(req.TokenSecret)
	}
	insInt := 0
	if req.InsecureTLS {
		insInt = 1
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = newID("pve")
	}
	now := time.Now().Unix()
	_, err := s.st.DB.Exec(`INSERT INTO pve_clusters(id, name, api_url, token_id, token_secret_enc, insecure_tls, enabled, created_at, updated_at)
		VALUES (?,?,?,?,?,?,1,?,?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name, api_url=excluded.api_url, token_id=excluded.token_id, token_secret_enc=COALESCE(NULLIF(excluded.token_secret_enc,''),pve_clusters.token_secret_enc), insecure_tls=excluded.insecure_tls, updated_at=excluded.updated_at`,
		id, strings.TrimSpace(req.Name), strings.TrimSpace(req.APIURL), strings.TrimSpace(req.TokenID), secEnc, insInt, now, now)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"id": id}, "ok")
}

func (s *Server) handlePVEDeleteCluster(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	_, _ = s.st.DB.Exec(`DELETE FROM pve_clusters WHERE id=?`, r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handlePVEListGuests(w http.ResponseWriter, r *http.Request) {
	cl, err := s.loadPVECluster(r.PathValue("id"))
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "cluster not found")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	guests, err := pve.ListGuests(ctx, cl)
	if err != nil {
		auth.WriteJSON(w, 502, 50201, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, guests, "ok")
}

func (s *Server) handlePVEGuestAction(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	cl, err := s.loadPVECluster(r.PathValue("id"))
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "cluster not found")
		return
	}
	vmid, _ := strconv.Atoi(r.PathValue("vmid"))
	var req struct {
		Node string `json:"node"`
		Type string `json:"type"`
	}
	_ = decodeBody(r, &req)
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := pve.GuestAction(ctx, cl, req.Node, req.Type, vmid, r.PathValue("action")); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]bool{"ok": true}, "ok")
}
