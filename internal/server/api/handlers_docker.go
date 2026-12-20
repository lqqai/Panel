package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"runtime"
	"sort"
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

func (s *Server) handleListAppTemplates(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, slug, name, category, version, compose_yaml, COALESCE(env_schema_json,'[]'), COALESCE(source_url,''), is_builtin FROM app_templates ORDER BY is_builtin DESC, name ASC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id, slug, nm, cat, ver, yml, envSchema, srcURL string
		var builtin int
		if rows.Scan(&id, &slug, &nm, &cat, &ver, &yml, &envSchema, &srcURL, &builtin) == nil {
			out = append(out, map[string]any{
				"id":              id,
				"slug":            slug,
				"name":            nm,
				"category":        cat,
				"version":         ver,
				"compose_yaml":    yml,
				"env_schema_json": envSchema,
				"source_url":      srcURL,
				"is_builtin":      builtin == 1,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

var reEnvKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func (s *Server) handleInstallApp(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slug      string          `json:"slug"`
		Name      string          `json:"name"`
		NodeID    string          `json:"node_id"`
		Env       json.RawMessage `json:"env"`
		PurgeData bool            `json:"purge_data"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if req.PurgeData && !auth.RequireConfirm(w, r) {
		return
	}
	var yml, envSchema string
	if err := s.st.DB.QueryRow(`SELECT compose_yaml, env_schema_json FROM app_templates WHERE slug=?`, req.Slug).Scan(&yml, &envSchema); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "template not found")
		return
	}
	stackName := strings.TrimSpace(req.Name)
	if stackName == "" {
		stackName = req.Slug + "-1"
	}
	envMap := map[string]string{"TZ": "Asia/Shanghai"}
	var schemaItems []struct {
		Key     string `json:"key"`
		Default string `json:"default"`
	}
	if json.Unmarshal([]byte(envSchema), &schemaItems) == nil {
		for _, item := range schemaItems {
			if reEnvKey.MatchString(item.Key) && item.Default != "" {
				envMap[item.Key] = item.Default
			}
		}
	}
	if len(req.Env) > 0 && string(req.Env) != "null" {
		var rawMap map[string]string
		var rawStr string
		if json.Unmarshal(req.Env, &rawMap) == nil {
			for k, v := range rawMap {
				if reEnvKey.MatchString(k) {
					v = strings.ReplaceAll(strings.ReplaceAll(v, "\r", ""), "\n", "")
					envMap[k] = v
				}
			}
		} else if json.Unmarshal(req.Env, &rawStr) == nil {
			for _, ln := range strings.Split(rawStr, "\n") {
				ln = strings.TrimSpace(ln)
				if ln == "" || strings.HasPrefix(ln, "#") {
					continue
				}
				if eq := strings.IndexByte(ln, '='); eq > 0 {
					k := strings.TrimSpace(ln[:eq])
					if reEnvKey.MatchString(k) {
						envMap[k] = strings.TrimSpace(strings.ReplaceAll(ln[eq+1:], "\r", ""))
					}
				}
			}
		}
	}
	keys := make([]string, 0, len(envMap))
	for k := range envMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var envBuf strings.Builder
	for _, k := range keys {
		envBuf.WriteString(k)
		envBuf.WriteByte('=')
		envBuf.WriteString(envMap[k])
		envBuf.WriteByte('\n')
	}
	envText := envBuf.String()
	targetNode := strings.TrimSpace(req.NodeID)
	if targetNode == "" {
		targetNode = strings.TrimSpace(r.Header.Get("X-Node-ID"))
	}
	if targetNode != "" && targetNode != "local" {
		payload, _ := json.Marshal(map[string]any{
			"name":         stackName,
			"compose_yaml": yml,
			"env":          envText,
			"action":       "up",
			"purge_data":   req.PurgeData,
		})
		fwdHeaders := map[string]string{"Content-Type": "application/json"}
		if req.PurgeData {
			fwdHeaders["X-Confirm-Action"] = "true"
		}
		tsk := s.taskMgr.StartAsyncStreamContext(targetNode, "install_app", "远程部署应用 "+stackName, func(ctx context.Context, appendLog func(string)) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			appendLog(fmt.Sprintf("正在向节点 %s 下发应用 %s ...\n", targetNode, stackName))
			resp, err := s.hub.ForwardWithOptions(ctx, targetNode, http.MethodPost, "/api/v1/docker/stacks", fwdHeaders, payload, 180*time.Second)
			if err != nil {
				return err
			}
			if resp.Error != "" {
				return errors.New(resp.Error)
			}
			appendLog(string(resp.Body) + "\n")
			if resp.Status >= 400 {
				return fmt.Errorf("remote deploy failed (%d)", resp.Status)
			}
			return nil
		})
		auth.WriteJSON(w, 200, 0, tsk, "ok")
		return
	}
	tsk := s.taskMgr.StartAsyncStreamContext("local", "install_app", "部署应用 "+stackName, func(ctx context.Context, appendLog func(string)) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return s.dm.SaveAndRunStackStreamWithOptions(stackName, yml, envText, "up", req.PurgeData, appendLog)
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

