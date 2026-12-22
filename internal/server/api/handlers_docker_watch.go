package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"panel/internal/agentcore/docker"
	"panel/internal/auth"
)

// ContainerWatchPolicy stores per-container auto-update watch configuration and rollback target.
type ContainerWatchPolicy struct {
	ID            string `json:"id"`
	NodeID        string `json:"node_id"`
	ContainerName string `json:"container_name"`
	Mode          string `json:"mode"` // off | notify | auto
	LastCheckedAt int64  `json:"last_checked_at"`
	LastStatus    string `json:"last_status"`
	LastMessage   string `json:"last_message"`
	RollbackImage string `json:"rollback_image"`
	UpdatedAt     int64  `json:"updated_at"`
}

func (s *Server) saveContainerRollbackImage(nodeID, containerName, img string) {
	if s.st == nil || strings.TrimSpace(containerName) == "" || strings.TrimSpace(img) == "" {
		return
	}
	if nodeID == "" {
		nodeID = "local"
	}
	now := time.Now().Unix()
	id := newID("cwp")
	_, _ = s.st.DB.Exec(`INSERT INTO container_watch_policies(id, node_id, container_name, mode, last_checked_at, last_status, last_message, rollback_image, updated_at)
		VALUES (?, ?, ?, 'off', 0, '', '', ?, ?)
		ON CONFLICT(node_id, container_name) DO UPDATE SET rollback_image=excluded.rollback_image, updated_at=excluded.updated_at`,
		id, nodeID, strings.TrimSpace(containerName), strings.TrimSpace(img), now)
}

func (s *Server) handleListContainerWatchPolicies(w http.ResponseWriter, r *http.Request) {
	nodeID := strings.TrimSpace(r.Header.Get("X-Node-ID"))
	if nodeID == "" {
		nodeID = strings.TrimSpace(r.URL.Query().Get("node_id"))
	}
	if nodeID == "" {
		nodeID = "local"
	}
	rows, err := s.st.DB.Query(`SELECT id, node_id, container_name, mode, last_checked_at, COALESCE(last_status,''), COALESCE(last_message,''), COALESCE(rollback_image,''), updated_at
		FROM container_watch_policies WHERE node_id=? ORDER BY container_name ASC`, nodeID)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	items := make([]ContainerWatchPolicy, 0)
	for rows.Next() {
		var p ContainerWatchPolicy
		if rows.Scan(&p.ID, &p.NodeID, &p.ContainerName, &p.Mode, &p.LastCheckedAt, &p.LastStatus, &p.LastMessage, &p.RollbackImage, &p.UpdatedAt) == nil {
			items = append(items, p)
		}
	}
	intervalHrs := 24
	if raw := strings.TrimSpace(s.st.GetSetting("docker_watch_interval_hours")); raw != "" {
		if v, verr := strconv.Atoi(raw); verr == nil && v >= 1 && v <= 168 {
			intervalHrs = v
		}
	}
	auth.WriteJSON(w, 200, 0, map[string]any{
		"items":          items,
		"interval_hours": intervalHrs,
	}, "ok")
}

func (s *Server) handleSaveContainerWatchPolicy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		NodeID        string `json:"node_id"`
		ContainerName string `json:"container_name"`
		Mode          string `json:"mode"`
		IntervalHours *int   `json:"interval_hours"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if req.IntervalHours != nil {
		hrs := *req.IntervalHours
		if hrs < 1 {
			hrs = 1
		}
		if hrs > 168 {
			hrs = 168
		}
		_ = s.st.SetSetting("docker_watch_interval_hours", strconv.Itoa(hrs), false)
	}
	cname := strings.TrimSpace(req.ContainerName)
	if cname == "" {
		auth.WriteJSON(w, 200, 0, map[string]any{"ok": true}, "ok")
		return
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	switch mode {
	case "off", "notify", "auto":
	default:
		auth.WriteJSON(w, 400, 40001, nil, "invalid mode (off|notify|auto)")
		return
	}
	nid := strings.TrimSpace(req.NodeID)
	if nid == "" {
		nid = strings.TrimSpace(r.Header.Get("X-Node-ID"))
	}
	if nid == "" {
		nid = "local"
	}
	now := time.Now().Unix()
	id := newID("cwp")
	_, err := s.st.DB.Exec(`INSERT INTO container_watch_policies(id, node_id, container_name, mode, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(node_id, container_name) DO UPDATE SET mode=excluded.mode, updated_at=excluded.updated_at`,
		id, nid, cname, mode, now)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{
		"node_id":        nid,
		"container_name": cname,
		"mode":           mode,
	}, "ok")
}

func (s *Server) handleRollbackContainer(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := r.PathValue("id")
	if scope := requestAllowedContainers(r); len(scope) > 0 && !containerAllowedByScope(scope, id) {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "container not permitted by grant scope")
		return
	}
	var req struct {
		RollbackImage string `json:"rollback_image"`
	}
	_ = decodeBody(r, &req)
	info, err := s.dm.InspectContainer(id)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	rbImg := strings.TrimSpace(req.RollbackImage)
	if rbImg == "" {
		_ = s.st.DB.QueryRow(`SELECT COALESCE(rollback_image,'') FROM container_watch_policies WHERE node_id='local' AND container_name=? LIMIT 1`, info.Name).Scan(&rbImg)
	}
	if rbImg == "" {
		auth.WriteJSON(w, 400, 40001, nil, "no rollback image recorded for this container")
		return
	}
	newID, err := s.dm.RollbackContainer(id, rbImg)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "operation", "local", "docker", "container_rollback", info.Name+" -> "+rbImg, s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "")
	auth.WriteJSON(w, 200, 0, map[string]string{"id": newID, "image": rbImg}, "ok")
}

func (s *Server) runContainerWatchCycle() {
	if s.isAgentMode || s.st == nil {
		return
	}
	rows, err := s.st.DB.Query(`SELECT id, node_id, container_name, mode, COALESCE(last_message,'') FROM container_watch_policies WHERE mode IN ('notify','auto')`)
	if err != nil {
		return
	}
	byNode := make(map[string][]ContainerWatchPolicy)
	for rows.Next() {
		var p ContainerWatchPolicy
		if rows.Scan(&p.ID, &p.NodeID, &p.ContainerName, &p.Mode, &p.LastMessage) == nil {
			byNode[p.NodeID] = append(byNode[p.NodeID], p)
		}
	}
	_ = rows.Close()
	if len(byNode) == 0 {
		return
	}

	now := time.Now().Unix()
	for nid, policies := range byNode {
		policyMap := make(map[string]ContainerWatchPolicy, len(policies))
		for _, p := range policies {
			policyMap[p.ContainerName] = p
		}
		if nid == "local" {
			if !s.dm.Available() {
				continue
			}
			list, lerr := s.dm.ListContainers()
			if lerr != nil {
				continue
			}
			var targets []docker.ContainerSummary
			for _, c := range list {
				if _, ok := policyMap[c.Name]; ok {
					targets = append(targets, c)
				}
			}
			if len(targets) == 0 {
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			updates := s.dm.CheckContainerImageUpdates(ctx, targets)
			cancel()
			for _, u := range updates {
				p, ok := policyMap[u.ContainerName]
				if !ok {
					continue
				}
				if !u.UpdateAvailable {
					_, _ = s.st.DB.Exec(`UPDATE container_watch_policies SET last_checked_at=?, last_status='up_to_date', updated_at=? WHERE id=?`, now, now, p.ID)
					continue
				}
				if p.Mode == "notify" {
					msg := "发现新镜像: " + u.RemoteDigest
					if u.RemoteDigest != "" && p.LastMessage != msg && s.notifySvc != nil {
						s.notifySvc.Broadcast("alert", "[Panel 更新] 容器有新版本: "+u.ContainerName, fmt.Sprintf("本地容器 %s (%s) 检测到新镜像 %s", u.ContainerName, u.Image, u.RemoteDigest))
					}
					_, _ = s.st.DB.Exec(`UPDATE container_watch_policies SET last_checked_at=?, last_status='update_available', last_message=?, updated_at=? WHERE id=?`, now, msg, now, p.ID)
					continue
				}
				res, uerr := s.dm.UpgradeContainerWithRollback(u.ContainerID)
				if uerr != nil {
					_, _ = s.st.DB.Exec(`UPDATE container_watch_policies SET last_checked_at=?, last_status='failed', last_message=?, updated_at=? WHERE id=?`, now, uerr.Error(), now, p.ID)
					if s.notifySvc != nil {
						s.notifySvc.Broadcast("alert", "[Panel 更新失败] 容器升级失败: "+u.ContainerName, uerr.Error())
					}
					continue
				}
				if res.RolledBack {
					_, _ = s.st.DB.Exec(`UPDATE container_watch_policies SET last_checked_at=?, last_status='rolled_back', last_message=?, updated_at=? WHERE id=?`, now, res.Reason, now, p.ID)
					if s.notifySvc != nil {
						s.notifySvc.Broadcast("alert", "[Panel 回滚] 容器升级异常已自动回滚: "+u.ContainerName, res.Reason)
					}
				} else {
					_, _ = s.st.DB.Exec(`UPDATE container_watch_policies SET last_checked_at=?, last_status='upgraded', last_message=?, rollback_image=?, updated_at=? WHERE id=?`, now, "已升级到最新镜像", res.RollbackImage, now, p.ID)
					if s.notifySvc != nil {
						s.notifySvc.Broadcast("alert", "[Panel 更新] 容器已自动升级: "+u.ContainerName, fmt.Sprintf("容器 %s (%s) 已升级成功并保留回滚镜像。", u.ContainerName, u.Image))
					}
				}
			}
			continue
		}

		// Remote node: call existing check-updates endpoint
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		resp, ferr := s.hub.ForwardWithOptions(ctx, nid, http.MethodPost, "/api/v1/docker/containers/check-updates", map[string]string{"X-Panel-Role": "admin"}, nil, 45*time.Second)
		cancel()
		if ferr != nil || resp.Status >= 400 {
			continue
		}
		var env struct {
			Data struct {
				Items []docker.ContainerImageUpdate `json:"items"`
			} `json:"data"`
		}
		if json.Unmarshal(resp.Body, &env) != nil {
			continue
		}
		for _, u := range env.Data.Items {
			p, ok := policyMap[u.ContainerName]
			if !ok {
				continue
			}
			if !u.UpdateAvailable {
				_, _ = s.st.DB.Exec(`UPDATE container_watch_policies SET last_checked_at=?, last_status='up_to_date', updated_at=? WHERE id=?`, now, now, p.ID)
				continue
			}
			if p.Mode == "notify" {
				msg := "发现新镜像: " + u.RemoteDigest
				if u.RemoteDigest != "" && p.LastMessage != msg && s.notifySvc != nil {
					s.notifySvc.Broadcast("alert", "[Panel 更新] 节点容器有新版本: "+u.ContainerName, fmt.Sprintf("节点 %s 容器 %s (%s) 检测到新镜像 %s", nid, u.ContainerName, u.Image, u.RemoteDigest))
				}
				_, _ = s.st.DB.Exec(`UPDATE container_watch_policies SET last_checked_at=?, last_status='update_available', last_message=?, updated_at=? WHERE id=?`, now, msg, now, p.ID)
				continue
			}
			upCtx, upCancel := context.WithTimeout(context.Background(), 90*time.Second)
			upResp, upErr := s.hub.ForwardWithOptions(upCtx, nid, http.MethodPost, "/api/v1/docker/containers/"+u.ContainerID+"/upgrade",
				map[string]string{"X-Panel-Role": "admin", "X-Confirm-Action": "true"}, nil, 90*time.Second)
			upCancel()
			if upErr != nil || upResp.Status >= 400 {
				msg := "remote upgrade failed"
				if upErr != nil {
					msg = upErr.Error()
				}
				_, _ = s.st.DB.Exec(`UPDATE container_watch_policies SET last_checked_at=?, last_status='failed', last_message=?, updated_at=? WHERE id=?`, now, msg, now, p.ID)
				continue
			}
			_, _ = s.st.DB.Exec(`UPDATE container_watch_policies SET last_checked_at=?, last_status='upgraded', last_message='已自动升级', updated_at=? WHERE id=?`, now, now, p.ID)
		}
	}
}

func (s *Server) startContainerWatchScheduler() {
	if s.isAgentMode {
		return
	}
	go func() {
		lastRun := time.Time{}
		ticker := time.NewTicker(10 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-s.pruneStop:
				return
			case <-ticker.C:
				hrs := 24
				if raw := strings.TrimSpace(s.st.GetSetting("docker_watch_interval_hours")); raw != "" {
					if v, verr := strconv.Atoi(raw); verr == nil && v >= 1 && v <= 168 {
						hrs = v
					}
				}
				if lastRun.IsZero() || time.Since(lastRun) >= time.Duration(hrs)*time.Hour {
					lastRun = time.Now()
					s.runContainerWatchCycle()
				}
			}
		}
	}()
}
