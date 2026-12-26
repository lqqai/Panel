package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"runtime"
	"strings"
	"time"
	"panel/internal/agentcore/docker"
	"panel/internal/auth"
	"panel/internal/server/tasks"
)

// ==================== CONTAINERS & DOCKER ====================

func requestAllowedContainers(r *http.Request) []string {
	if raw := strings.TrimSpace(r.Header.Get("X-Panel-Container-Scope")); raw != "" {
		parts := strings.Split(raw, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	if p, ok := auth.GetPrincipal(r); ok && p != nil {
		nid := strings.TrimSpace(r.Header.Get("X-Node-ID"))
		if nid == "" {
			nid = "local"
		}
		return p.AllowedContainersForNode(nid)
	}
	return nil
}

func containerAllowedByScope(scope []string, idOrName string) bool {
	if len(scope) == 0 {
		return true
	}
	clean := strings.TrimPrefix(strings.TrimSpace(idOrName), "/")
	for _, s := range scope {
		if s == "*" || strings.EqualFold(s, clean) {
			return true
		}
	}
	return false
}

func (s *Server) handleListContainers(w http.ResponseWriter, r *http.Request) {
	installed := s.dm.Available()
	var list []docker.ContainerSummary
	if installed {
		list, _ = s.dm.ListContainers()
		if scope := requestAllowedContainers(r); len(scope) > 0 {
			filtered := make([]docker.ContainerSummary, 0, len(list))
			for _, c := range list {
				if containerAllowedByScope(scope, c.Name) || containerAllowedByScope(scope, c.ID) {
					filtered = append(filtered, c)
				}
			}
			list = filtered
		}
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"installed": installed, "items": list}, "ok")
}

func (s *Server) handleCreateContainer(w http.ResponseWriter, r *http.Request) {
	var spec docker.ContainerCreateSpec
	if err := decodeBody(r, &spec); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	id, err := s.dm.CreateContainer(spec)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"id": id}, "ok")
}

func (s *Server) handleInspectContainer(w http.ResponseWriter, r *http.Request) {
	if scope := requestAllowedContainers(r); len(scope) > 0 && !containerAllowedByScope(scope, r.PathValue("id")) {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "container not permitted by grant scope")
		return
	}
	info, err := s.dm.InspectContainer(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, docker.ErrContainerNotFound) {
			auth.WriteJSON(w, 404, 40404, nil, err.Error())
			return
		}
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if p, ok := auth.GetPrincipal(r); (ok && p.IsViewer()) || strings.EqualFold(r.Header.Get("X-Panel-Role"), "viewer") {
		masked := make([]string, 0, len(info.Spec.Env))
		for _, kv := range info.Spec.Env {
			if idx := strings.IndexByte(kv, '='); idx >= 0 {
				masked = append(masked, kv[:idx+1]+"••••••••")
			} else {
				masked = append(masked, "••••••••")
			}
		}
		info.Spec.Env = masked
	}
	auth.WriteJSON(w, 200, 0, info, "ok")
}

func (s *Server) handleUpdateContainer(w http.ResponseWriter, r *http.Request) {
	if scope := requestAllowedContainers(r); len(scope) > 0 && !containerAllowedByScope(scope, r.PathValue("id")) {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "container not permitted by grant scope")
		return
	}
	if !auth.RequireConfirm(w, r) {
		return
	}
	var spec docker.ContainerCreateSpec
	if err := decodeBody(r, &spec); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	newID, err := s.dm.RecreateContainer(r.PathValue("id"), spec)
	if err != nil {
		if errors.Is(err, docker.ErrContainerNotFound) {
			auth.WriteJSON(w, 404, 40404, nil, err.Error())
			return
		}
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "operation", "local", "docker", "container_recreate", spec.Name, s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "")
	auth.WriteJSON(w, 200, 0, map[string]string{"id": newID}, "ok")
}

func (s *Server) handleCheckContainerUpdates(w http.ResponseWriter, r *http.Request) {
	if !s.dm.Available() {
		auth.WriteJSON(w, 200, 0, map[string]any{"items": []docker.ContainerImageUpdate{}, "checked_at": time.Now().Unix()}, "ok")
		return
	}
	list, err := s.dm.ListContainers()
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if scope := requestAllowedContainers(r); len(scope) > 0 {
		filtered := make([]docker.ContainerSummary, 0, len(list))
		for _, c := range list {
			if containerAllowedByScope(scope, c.Name) || containerAllowedByScope(scope, c.ID) {
				filtered = append(filtered, c)
			}
		}
		list = filtered
	}
	items := s.dm.CheckContainerImageUpdates(r.Context(), list)
	auth.WriteJSON(w, 200, 0, map[string]any{"items": items, "checked_at": time.Now().Unix()}, "ok")
}

func (s *Server) handleUpgradeContainer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if scope := requestAllowedContainers(r); len(scope) > 0 && !containerAllowedByScope(scope, id) {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "container not permitted by grant scope")
		return
	}
	if !auth.RequireConfirm(w, r) {
		return
	}
	info, err := s.dm.InspectContainer(id)
	if err != nil {
		if errors.Is(err, docker.ErrContainerNotFound) {
			auth.WriteJSON(w, 404, 40404, nil, err.Error())
			return
		}
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	res, err := s.dm.UpgradeContainerWithRollback(id)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if res.RollbackImage != "" && !res.RolledBack {
		s.saveContainerRollbackImage("local", info.Name, res.RollbackImage)
	}
	uid, uname := s.actor(r)
	act := "container_upgrade"
	if res.RolledBack {
		act = "container_upgrade_rollback"
	}
	s.st.WriteAudit(uid, uname, "operation", "local", "docker", act, info.Spec.Name+":"+info.Spec.Image, s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "")
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handleContainerAction(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	action := r.PathValue("action")
	if scope := requestAllowedContainers(r); len(scope) > 0 && !containerAllowedByScope(scope, id) {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "container not permitted by grant scope")
		return
	}
	if err := s.dm.ContainerAction(id, action); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleDeleteContainer(w http.ResponseWriter, r *http.Request) {
	if scope := requestAllowedContainers(r); len(scope) > 0 && !containerAllowedByScope(scope, r.PathValue("id")) {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "container not permitted by grant scope")
		return
	}
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := r.PathValue("id")
	force := r.URL.Query().Get("force") == "1"
	vol := r.URL.Query().Get("remove_volumes") == "1"
	if err := s.dm.RemoveContainer(id, force, vol); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleBatchContainers(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs    []string `json:"ids"`
		Action string   `json:"action"`
		Force  bool     `json:"force"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action != "start" && action != "stop" && action != "restart" && action != "remove" {
		auth.WriteJSON(w, 400, 40001, nil, "invalid action (expected start|stop|restart|remove)")
		return
	}
	if action == "remove" && !auth.RequireConfirm(w, r) {
		return
	}
	if len(req.IDs) == 0 || len(req.IDs) > 100 {
		auth.WriteJSON(w, 400, 40001, nil, "ids must contain 1..100 items")
		return
	}
	scope := requestAllowedContainers(r)
	okCount := 0
	var errs []string
	for _, rawID := range req.IDs {
		id := strings.TrimSpace(rawID)
		if id == "" {
			continue
		}
		if len(scope) > 0 && !containerAllowedByScope(scope, id) {
			errs = append(errs, id+": forbidden")
			continue
		}
		var err error
		if action == "remove" {
			err = s.dm.RemoveContainer(id, req.Force, false)
		} else {
			err = s.dm.ContainerAction(id, action)
		}
		if err != nil {
			errs = append(errs, id+": "+err.Error())
		} else {
			okCount++
		}
	}
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "operation", "local", "docker", "container_batch_"+action, strings.Join(req.IDs, ","), s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "")
	auth.WriteJSON(w, 200, 0, map[string]any{"ok_count": okCount, "errors": errs}, "ok")
}

func (s *Server) handleUpdateContainerResources(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if scope := requestAllowedContainers(r); len(scope) > 0 && !containerAllowedByScope(scope, id) {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "container not permitted by grant scope")
		return
	}
	var req struct {
		CPUs     float64 `json:"cpus"`
		MemoryMB int64   `json:"memory_mb"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if req.CPUs < 0 || req.CPUs > 256 || req.MemoryMB < 0 || req.MemoryMB > 1024*1024 {
		auth.WriteJSON(w, 400, 40001, nil, "resource limits out of range")
		return
	}
	nanoCPUs := int64(req.CPUs * 1e9)
	memBytes := req.MemoryMB * 1024 * 1024
	if err := s.dm.UpdateContainerResources(id, nanoCPUs, memBytes); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "operation", "local", "docker", "container_resources", id, s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "")
	auth.WriteJSON(w, 200, 0, map[string]any{"id": id, "cpus": req.CPUs, "memory_mb": req.MemoryMB}, "ok")
}

func (s *Server) handleListContainerFiles(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if scope := requestAllowedContainers(r); len(scope) > 0 && !containerAllowedByScope(scope, id) {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "container not permitted by grant scope")
		return
	}
	dir := r.URL.Query().Get("path")
	if dir == "" {
		dir = "/"
	}
	cleanDir, err := docker.CleanContainerPath(dir)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	items, err := s.dm.ListContainerFiles(id, cleanDir)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"path": cleanDir, "items": items}, "ok")
}

func (s *Server) handleReadContainerFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if scope := requestAllowedContainers(r); len(scope) > 0 && !containerAllowedByScope(scope, id) {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "container not permitted by grant scope")
		return
	}
	txt, size, truncated, err := s.dm.ReadContainerFile(id, r.URL.Query().Get("path"))
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"content": txt, "size": size, "truncated": truncated}, "ok")
}

func (s *Server) handleWriteContainerFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if scope := requestAllowedContainers(r); len(scope) > 0 && !containerAllowedByScope(scope, id) {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "container not permitted by grant scope")
		return
	}
	var req struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := s.dm.WriteContainerFile(id, req.Path, []byte(req.Content)); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "operation", "local", "docker", "container_file_write", id+":"+req.Path, s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "")
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleDownloadContainerFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if scope := requestAllowedContainers(r); len(scope) > 0 && !containerAllowedByScope(scope, id) {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "container not permitted by grant scope")
		return
	}
	fp := r.URL.Query().Get("path")
	base := path.Base(fp)
	safe := strings.NewReplacer(`"`, "_", "\r", "", "\n", "").Replace(base)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safe))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if _, err := s.dm.DownloadContainerFile(id, fp, w); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
}

func (s *Server) handleUploadContainerFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if scope := requestAllowedContainers(r); len(scope) > 0 && !containerAllowedByScope(scope, id) {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "container not permitted by grant scope")
		return
	}
	const maxUpload = 50 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+1024*1024)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, "invalid upload: "+err.Error())
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, "file field required")
		return
	}
	defer file.Close()
	dir, err := docker.CleanContainerPath(r.FormValue("dir"))
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, maxUpload))
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	target := path.Join(dir, path.Base(strings.ReplaceAll(hdr.Filename, "\\", "/")))
	if err := s.dm.WriteContainerFile(id, target, data); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"path": target, "bytes": len(data)}, "ok")
}

func (s *Server) handleParseDockerRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Command string `json:"command"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, docker.ParseDockerRun(req.Command), "ok")
}

func (s *Server) handleInstallDocker(w http.ResponseWriter, r *http.Request) {
	region := s.st.GetSetting("network_region")
	tsk := s.taskMgr.StartAsyncStreamContext("local", "install_engine", "安装 Docker Engine", func(ctx context.Context, appendLog func(string)) error {
		if runtime.GOOS != "linux" {
			appendLog("[win-mock] Docker ready\n")
			return nil
		}
		cmd := "export DEBIAN_FRONTEND=noninteractive; curl -fsSL https://get.docker.com | sh && systemctl enable --now docker"
		if region == "cn" {
			cmd = "export DEBIAN_FRONTEND=noninteractive; curl -fsSL https://get.docker.com | sh -s docker --mirror Aliyun && systemctl enable --now docker"
		}
		return tasks.RunShellStreamContext(ctx, cmd, appendLog)
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleListImages(w http.ResponseWriter, r *http.Request) {
	imgs, err := s.dm.ListImages()
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, imgs, "ok")
}

func (s *Server) handleDockerPrune(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	out, err := s.dm.Prune()
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, out)
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}

func (s *Server) handleGetDockerMirrors(w http.ResponseWriter, r *http.Request) {
	auth.WriteJSON(w, 200, 0, map[string]any{"mirrors": s.dm.ReadDaemonMirrors()}, "ok")
}

func (s *Server) handleListRegistries(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, name, registry_url, username, is_mirror FROM docker_registries ORDER BY created_at DESC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	var list []map[string]any
	for rows.Next() {
		var id, nm, u, usr string
		var mir int
		if rows.Scan(&id, &nm, &u, &usr, &mir) == nil {
			list = append(list, map[string]any{"id": id, "name": nm, "registry_url": u, "username": usr, "is_mirror": mir == 1})
		}
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleSaveRegistries(w http.ResponseWriter, r *http.Request) {
	idParam := strings.TrimSpace(r.PathValue("id"))
	if r.Method == http.MethodDelete && idParam != "" {
		res, err := s.st.DB.Exec(`DELETE FROM docker_registries WHERE id=?`, idParam)
		if err != nil {
			auth.WriteJSON(w, 500, 50001, nil, err.Error())
			return
		}
		if n, _ := res.RowsAffected(); n == 0 {
			auth.WriteJSON(w, 404, 40404, nil, "registry not found")
			return
		}
		auth.WriteJSON(w, 200, 0, nil, "ok")
		return
	}
	var req struct {
		Mirrors  []string `json:"mirrors"`
		Name     string   `json:"name"`
		URL      string   `json:"registry_url"`
		Username string   `json:"username"`
		Password string   `json:"password"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if req.Mirrors != nil {
		if err := s.dm.WriteDaemonMirrors(req.Mirrors); err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
	}
	if idParam != "" {
		if req.URL == "" {
			auth.WriteJSON(w, 400, 40001, nil, "registry_url is required")
			return
		}
		nm := strings.TrimSpace(req.Name)
		if nm == "" {
			nm = req.URL
		}
		if req.Password != "" && req.Password != "••••••••" {
			pwEnc, err := s.st.Vault.Encrypt(req.Password)
			if err != nil {
				auth.WriteJSON(w, 500, 50001, nil, err.Error())
				return
			}
			_, err = s.st.DB.Exec(`UPDATE docker_registries SET name=?, registry_url=?, username=?, password_enc=? WHERE id=?`,
				nm, req.URL, req.Username, pwEnc, idParam)
			if err != nil {
				auth.WriteJSON(w, 400, 40001, nil, err.Error())
				return
			}
		} else {
			_, err := s.st.DB.Exec(`UPDATE docker_registries SET name=?, registry_url=?, username=? WHERE id=?`,
				nm, req.URL, req.Username, idParam)
			if err != nil {
				auth.WriteJSON(w, 400, 40001, nil, err.Error())
				return
			}
		}
		auth.WriteJSON(w, 200, 0, nil, "ok")
		return
	}
	if req.URL != "" {
		pwEnc, _ := s.st.Vault.Encrypt(req.Password)
		nm := req.Name
		if nm == "" {
			nm = req.URL
		}
		if _, err := s.st.DB.Exec(`INSERT INTO docker_registries(id, name, registry_url, username, password_enc, is_mirror, created_at)
			VALUES (?, ?, ?, ?, ?, 0, ?) ON CONFLICT(name) DO UPDATE SET registry_url=excluded.registry_url, username=excluded.username, password_enc=excluded.password_enc`,
			newID("reg"), nm, req.URL, req.Username, pwEnc, time.Now().Unix()); err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleDeleteStack(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		auth.WriteJSON(w, 400, 40001, nil, "stack id is required")
		return
	}
	if err := s.dm.DeleteStack(id); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleContainerStats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.dm.ContainerStats()
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, stats, "ok")
}

func (s *Server) handleListStacks(w http.ResponseWriter, r *http.Request) {
	isViewer := false
	if p, ok := auth.GetPrincipal(r); ok && p.IsViewer() {
		isViewer = true
	} else if strings.EqualFold(r.Header.Get("X-Panel-Role"), "viewer") {
		isViewer = true
	}
	rows, err := s.st.DB.Query(`SELECT id, name, work_dir, compose_yaml, env_enc, status, updated_at FROM compose_stacks WHERE node_id='local' ORDER BY updated_at DESC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	var list []map[string]any
	for rows.Next() {
		var id, nm, wd, yml, envEnc, st string
		var up int64
		if rows.Scan(&id, &nm, &wd, &yml, &envEnc, &st, &up) == nil {
			envPlain := ""
			composeOut := yml
			if !isViewer {
				envPlain, _ = s.st.Vault.Decrypt(envEnc)
			} else {
				composeOut = ""
			}
			list = append(list, map[string]any{
				"id":               id,
				"name":             nm,
				"work_dir":         wd,
				"compose_yaml":     composeOut,
				"compose_redacted": isViewer && yml != "",
				"env":              envPlain,
				"env_redacted":     isViewer && envEnc != "",
				"status":           st,
				"updated_at":       up,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleSaveStack(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		ComposeYAML string `json:"compose_yaml"`
		Env         string `json:"env"`
		Action      string `json:"action"`
		PurgeData   bool   `json:"purge_data"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if req.PurgeData && !auth.RequireConfirm(w, r) {
		return
	}
	out, err := s.dm.SaveAndRunStackWithOptions(req.Name, req.ComposeYAML, req.Env, req.Action, req.PurgeData)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, map[string]string{"output": out}, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}

func (s *Server) handleStackAction(w http.ResponseWriter, r *http.Request) {
	nm := r.PathValue("name")
	act := r.PathValue("action")
	var yml, envEnc string
	if err := s.st.DB.QueryRow(`SELECT compose_yaml, env_enc FROM compose_stacks WHERE node_id='local' AND name=?`, nm).Scan(&yml, &envEnc); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "stack not found")
		return
	}
	envPlain, _ := s.st.Vault.Decrypt(envEnc)
	out, err := s.dm.SaveAndRunStack(nm, yml, envPlain, act)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, map[string]string{"output": out}, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}

func (s *Server) handleDiscoverStacks(w http.ResponseWriter, r *http.Request) {
	isViewer := false
	if p, ok := auth.GetPrincipal(r); ok && p.IsViewer() {
		isViewer = true
	} else if strings.EqualFold(r.Header.Get("X-Panel-Role"), "viewer") {
		isViewer = true
	}
	list, err := s.dm.DiscoverHostStacks()
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if isViewer {
		for i := range list {
			list[i].WorkDir = ""
			list[i].ConfigFiles = []string{}
		}
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleAdoptStack(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name       string `json:"name"`
		ConfigFile string `json:"config_file"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	cleanName, yamlText, envText, err := s.dm.AdoptExternalStack(req.Name, req.ConfigFile)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "ops", "local", "docker", "stack_adopt", cleanName, s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "")
	auth.WriteJSON(w, 200, 0, map[string]any{
		"name":         cleanName,
		"compose_yaml": yamlText,
		"env":          envText,
	}, "ok")
}

