package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"panel/internal/agentcore/docker"
	"panel/internal/auth"
	"panel/internal/server/plugins"
	"panel/internal/vault"
)

func (s *Server) registerRegistryWebhookRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/docker/webhooks", s.handleListContainerWebhooks)
	reg("POST /api/v1/docker/webhooks", s.handleSaveContainerWebhook)
	reg("DELETE /api/v1/docker/webhooks/{id}", s.handleDeleteContainerWebhook)
	reg("POST /api/v1/docker/webhooks/{id}/trigger", s.handleTriggerContainerWebhook)
}

func (s *Server) registerRegistryWebhookPublicRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/public/registry-webhook/{token}", s.authSvc.RateLimit(true, s.handlePublicRegistryWebhook))
}

type containerWebhookItem struct {
	ID              string `json:"id"`
	NodeID          string `json:"node_id"`
	Name            string `json:"name"`
	ContainerName   string `json:"container_name"`
	ImageMatch      string `json:"image_match"`
	Token           string `json:"token"`
	HasSecret       bool   `json:"has_secret"`
	Strategy        string `json:"strategy"`
	HealthURL       string `json:"health_url"`
	HealthTimeout   int    `json:"health_timeout"`
	AutoRollback    bool   `json:"auto_rollback"`
	Enabled         bool   `json:"enabled"`
	LastTriggeredAt int64  `json:"last_triggered_at"`
	LastStatus      string `json:"last_status"`
	LastMessage     string `json:"last_message"`
	PrevDigest      string `json:"prev_digest"`
	WebhookURL      string `json:"webhook_url"`
	CreatedAt       int64  `json:"created_at"`
}

func (s *Server) handleListContainerWebhooks(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, node_id, name, container_name, image_match, token, COALESCE(secret_enc,''), strategy, COALESCE(health_url,''), health_timeout, auto_rollback, enabled, last_triggered_at, COALESCE(last_status,''), COALESCE(last_message,''), COALESCE(prev_digest,''), created_at
		FROM container_webhooks ORDER BY created_at DESC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]containerWebhookItem, 0)
	for rows.Next() {
		var it containerWebhookItem
		var secEnc string
		var ar, en int
		if rows.Scan(&it.ID, &it.NodeID, &it.Name, &it.ContainerName, &it.ImageMatch, &it.Token, &secEnc, &it.Strategy, &it.HealthURL, &it.HealthTimeout, &ar, &en, &it.LastTriggeredAt, &it.LastStatus, &it.LastMessage, &it.PrevDigest, &it.CreatedAt) == nil {
			it.HasSecret = secEnc != ""
			it.AutoRollback = ar == 1
			it.Enabled = en == 1
			it.WebhookURL = "/api/v1/public/registry-webhook/" + it.Token
			out = append(out, it)
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleSaveContainerWebhook(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID            string `json:"id"`
		NodeID        string `json:"node_id"`
		Name          string `json:"name"`
		ContainerName string `json:"container_name"`
		ImageMatch    string `json:"image_match"`
		Secret        string `json:"secret"`
		Strategy      string `json:"strategy"`
		HealthURL     string `json:"health_url"`
		HealthTimeout int    `json:"health_timeout"`
		AutoRollback  *bool  `json:"auto_rollback"`
		Enabled       *bool  `json:"enabled"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.ContainerName = strings.TrimSpace(req.ContainerName)
	if req.Name == "" || req.ContainerName == "" {
		auth.WriteJSON(w, 400, 40001, nil, "name and container_name are required")
		return
	}
	nid := strings.TrimSpace(req.NodeID)
	if nid == "" {
		nid = strings.TrimSpace(r.Header.Get("X-Node-ID"))
	}
	if nid == "" {
		nid = "local"
	}
	strategy := strings.ToLower(strings.TrimSpace(req.Strategy))
	if strategy != "blue_green" {
		strategy = "rolling"
	}
	hto := req.HealthTimeout
	if hto <= 0 || hto > 180 {
		hto = 30
	}
	ar := 1
	if req.AutoRollback != nil && !*req.AutoRollback {
		ar = 0
	}
	en := 1
	if req.Enabled != nil && !*req.Enabled {
		en = 0
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = newID("cwh")
	}
	tok := vault.RandomHex(18)
	secEnc := ""
	if strings.TrimSpace(req.Secret) != "" {
		secEnc, _ = s.st.Vault.Encrypt(strings.TrimSpace(req.Secret))
	}
	now := time.Now().Unix()
	_, err := s.st.DB.Exec(`INSERT INTO container_webhooks(id, node_id, name, container_name, image_match, token, secret_enc, strategy, health_url, health_timeout, auto_rollback, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET node_id=excluded.node_id, name=excluded.name, container_name=excluded.container_name, image_match=excluded.image_match,
			secret_enc=COALESCE(NULLIF(excluded.secret_enc,''), container_webhooks.secret_enc),
			strategy=excluded.strategy, health_url=excluded.health_url, health_timeout=excluded.health_timeout,
			auto_rollback=excluded.auto_rollback, enabled=excluded.enabled, updated_at=excluded.updated_at`,
		id, nid, req.Name, req.ContainerName, strings.TrimSpace(req.ImageMatch), tok, secEnc, strategy, strings.TrimSpace(req.HealthURL), hto, ar, en, now, now)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	var actualTok string
	_ = s.st.DB.QueryRow(`SELECT token FROM container_webhooks WHERE id=?`, id).Scan(&actualTok)
	auth.WriteJSON(w, 200, 0, map[string]any{
		"id":          id,
		"token":       actualTok,
		"webhook_url": "/api/v1/public/registry-webhook/" + actualTok,
	}, "ok")
}

func (s *Server) handleDeleteContainerWebhook(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	_, _ = s.st.DB.Exec(`DELETE FROM container_webhooks WHERE id=?`, r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleTriggerContainerWebhook(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := r.PathValue("id")
	var nid, cname, strategy, hurl string
	var hto, ar int
	err := s.st.DB.QueryRow(`SELECT node_id, container_name, strategy, COALESCE(health_url,''), health_timeout, auto_rollback FROM container_webhooks WHERE id=?`, id).
		Scan(&nid, &cname, &strategy, &hurl, &hto, &ar)
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "webhook not found")
		return
	}
	go s.executeContainerWebhookUpgrade(id, nid, cname, strategy, hurl, hto, ar == 1, "manual trigger")
	auth.WriteJSON(w, 200, 0, map[string]any{"status": "triggered", "id": id}, "ok")
}

func verifyWebhookHMAC(secret, sigHeader string, body []byte) bool {
	sig := strings.TrimSpace(sigHeader)
	sig = strings.TrimPrefix(sig, "sha256=")
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(strings.ToLower(sig)), []byte(expected))
}

func extractRegistryImageFromPayload(body []byte) string {
	var raw struct {
		// Generic
		Image string `json:"image"`
		Tag   string `json:"tag"`
		// DockerHub
		Repository struct {
			RepoName string `json:"repo_name"`
		} `json:"repository"`
		PushData struct {
			Tag string `json:"tag"`
		} `json:"push_data"`
		// GHCR / GitHub Packages
		Package struct {
			Name           string `json:"name"`
			Namespace      string `json:"namespace"`
			PackageVersion struct {
				ContainerMetadata struct {
					Tag struct {
						Name string `json:"name"`
					} `json:"tag"`
				} `json:"container_metadata"`
			} `json:"package_version"`
		} `json:"package"`
	}
	if json.Unmarshal(body, &raw) != nil {
		return ""
	}
	if raw.Image != "" {
		if raw.Tag != "" && !strings.Contains(raw.Image, ":") {
			return raw.Image + ":" + raw.Tag
		}
		return raw.Image
	}
	if raw.Repository.RepoName != "" {
		if raw.PushData.Tag != "" {
			return raw.Repository.RepoName + ":" + raw.PushData.Tag
		}
		return raw.Repository.RepoName
	}
	if raw.Package.Name != "" {
		name := raw.Package.Name
		if raw.Package.Namespace != "" && !strings.Contains(name, "/") {
			name = "ghcr.io/" + raw.Package.Namespace + "/" + name
		}
		if t := raw.Package.PackageVersion.ContainerMetadata.Tag.Name; t != "" {
			return name + ":" + t
		}
		return name
	}
	return ""
}

func (s *Server) handlePublicRegistryWebhook(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.PathValue("token"))
	if token == "" {
		auth.WriteJSON(w, 404, 40404, nil, "webhook not found")
		return
	}
	var id, nid, cname, imgMatch, secEnc, strategy, hurl string
	var hto, ar, en int
	err := s.st.DB.QueryRow(`SELECT id, node_id, container_name, COALESCE(image_match,''), COALESCE(secret_enc,''), strategy, COALESCE(health_url,''), health_timeout, auto_rollback, enabled
		FROM container_webhooks WHERE token=?`, token).
		Scan(&id, &nid, &cname, &imgMatch, &secEnc, &strategy, &hurl, &hto, &ar, &en)
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "webhook not found")
		return
	}
	if en != 1 {
		auth.WriteJSON(w, 403, 40304, nil, "webhook is disabled")
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if secEnc != "" {
		secret, derr := s.st.Vault.Decrypt(secEnc)
		if derr == nil && secret != "" {
			sig := r.Header.Get("X-Hub-Signature-256")
			if sig == "" {
				sig = r.Header.Get("X-Panel-Signature")
			}
			plainTok := r.Header.Get("X-Webhook-Secret")
			if sig != "" {
				if !verifyWebhookHMAC(secret, sig, body) {
					auth.WriteJSON(w, 401, 40101, nil, "invalid webhook signature")
					return
				}
			} else if plainTok == "" || !hmac.Equal([]byte(plainTok), []byte(secret)) {
				auth.WriteJSON(w, 401, 40101, nil, "missing or invalid webhook secret")
				return
			}
		}
	}
	incomingImg := extractRegistryImageFromPayload(body)
	if imgMatch != "" && incomingImg != "" && !strings.Contains(strings.ToLower(incomingImg), strings.ToLower(imgMatch)) {
		now := time.Now().Unix()
		_, _ = s.st.DB.Exec(`UPDATE container_webhooks SET last_triggered_at=?, last_status='skipped', last_message=?, updated_at=? WHERE id=?`,
			now, "image mismatch: "+incomingImg, now, id)
		auth.WriteJSON(w, 200, 0, map[string]any{"status": "skipped", "image": incomingImg}, "ok")
		return
	}

	reason := "registry webhook"
	if incomingImg != "" {
		reason = "registry webhook: " + incomingImg
	}
	go s.executeContainerWebhookUpgrade(id, nid, cname, strategy, hurl, hto, ar == 1, reason)
	auth.WriteJSON(w, 202, 0, map[string]any{"status": "accepted", "container": cname, "strategy": strategy}, "accepted")
}

func (s *Server) executeContainerWebhookUpgrade(webhookID, nodeID, containerName, strategy, healthURL string, healthTimeout int, autoRollback bool, reason string) {
	now := time.Now().Unix()
	if nodeID == "" {
		nodeID = "local"
	}
	if nodeID != "local" {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		resp, err := s.hub.ForwardWithOptions(ctx, nodeID, http.MethodPost, "/api/v1/docker/containers/"+containerName+"/upgrade",
			map[string]string{"X-Panel-Role": "admin", "X-Confirm-Action": "true"}, nil, 90*time.Second)
		cancel()
		if err != nil || resp.Status >= 400 {
			msg := "remote upgrade failed"
			if err != nil {
				msg = err.Error()
			}
			_, _ = s.st.DB.Exec(`UPDATE container_webhooks SET last_triggered_at=?, last_status='failed', last_message=?, updated_at=? WHERE id=?`, now, msg, now, webhookID)
			return
		}
		_, _ = s.st.DB.Exec(`UPDATE container_webhooks SET last_triggered_at=?, last_status='upgraded', last_message=?, updated_at=? WHERE id=?`, now, reason, now, webhookID)
		return
	}

	if !s.dm.Available() {
		_, _ = s.st.DB.Exec(`UPDATE container_webhooks SET last_triggered_at=?, last_status='failed', last_message='docker unavailable', updated_at=? WHERE id=?`, now, now, webhookID)
		return
	}
	res, err := s.dm.UpgradeContainerAdvanced(containerName, docker.ContainerUpgradeOpts{
		Strategy:         strategy,
		HealthURL:        healthURL,
		HealthTimeoutSec: healthTimeout,
		AutoRollback:     autoRollback,
	})
	if err != nil {
		_, _ = s.st.DB.Exec(`UPDATE container_webhooks SET last_triggered_at=?, last_status='failed', last_message=?, prev_digest=?, updated_at=? WHERE id=?`,
			now, err.Error(), res.PrevDigest, now, webhookID)
		if s.notifySvc != nil {
			s.notifySvc.Broadcast("alert", "[Panel Webhook] 容器更新失败: "+containerName, err.Error())
		}
		return
	}
	status := "upgraded"
	msg := reason + " (" + res.Strategy + ", health=" + res.HealthStatus + ")"
	if res.RolledBack {
		status = "rolled_back"
		msg = "auto-rolled back: " + res.Reason
		if s.notifySvc != nil {
			s.notifySvc.Broadcast("alert", "[Panel Webhook] 容器异常已自动回滚: "+containerName, res.Reason)
		}
	} else if s.notifySvc != nil {
		s.notifySvc.Broadcast("alert", "[Panel Webhook] 容器已更新: "+containerName, msg)
	}
	_, _ = s.st.DB.Exec(`UPDATE container_webhooks SET last_triggered_at=?, last_status=?, last_message=?, prev_digest=?, updated_at=? WHERE id=?`,
		now, status, msg, res.PrevDigest, now, webhookID)
	s.st.WriteAudit("webhook", "webhook", "operation", nodeID, "docker", "webhook_upgrade", containerName, "127.0.0.1", "registry-webhook", 200, 0, msg)
	go plugins.DispatchEvent(s.st, "container.upgraded", map[string]any{
		"node_id": nodeID, "container": containerName, "status": status, "prev_digest": res.PrevDigest, "new_digest": res.NewDigest,
	})
}
