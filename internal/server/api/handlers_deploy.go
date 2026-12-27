package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"panel/internal/agentcore/deploy"
	"panel/internal/agentcore/website"
	"panel/internal/auth"
	"panel/internal/vault"
)

func (s *Server) registerDeployRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/deploys/projects", s.handleListDeployProjects)
	reg("POST /api/v1/deploys/projects", s.handleSaveDeployProject)
	reg("PUT /api/v1/deploys/projects/{id}", s.handleSaveDeployProject)
	reg("DELETE /api/v1/deploys/projects/{id}", s.handleDeleteDeployProject)
	reg("POST /api/v1/deploys/projects/{id}/deploy", s.handleTriggerDeploy)
	reg("GET /api/v1/deploys/projects/{id}/releases", s.handleListDeployReleases)
	reg("POST /api/v1/deploys/projects/{id}/rollback", s.handleRollbackDeploy)
	reg("POST /api/v1/deploys/projects/{id}/website", s.handleBindDeployWebsite)
	reg("POST /api/v1/deploys/projects/{id}/rotate-webhook", s.handleRotateDeployWebhook)
	reg("POST /api/v1/deploys/projects/{id}/rotate-key", s.handleRotateDeployKey)
}

func (s *Server) registerDeployAgentRoutes(reg func(string, http.HandlerFunc)) {
	reg("POST /api/v1/deploys/agent-run", s.handleAgentDeployRun)
}

func (s *Server) loadDeployProject(id string) (deploy.Project, string, error) {
	var p deploy.Project
	var tokEnc, keyEnc, envEnc, whEnc, envGroupID, dockerfilePath, composeFile string
	err := s.st.DB.QueryRow(`SELECT id, node_id, name, repo_url, branch, auth_type, token_enc, deploy_key_enc, deploy_pub_key,
		runtime, runtime_version, root_dir, install_cmd, build_cmd, start_cmd, env_enc, listen_port, health_path, keep_releases, webhook_secret_enc,
		COALESCE(env_group_id,''), COALESCE(dockerfile_path,'Dockerfile'), COALESCE(compose_file,'docker-compose.yml')
		FROM deploy_projects WHERE id=?`, id).
		Scan(&p.ID, &p.NodeID, &p.Name, &p.RepoURL, &p.Branch, &p.AuthType, &tokEnc, &keyEnc, &p.DeployPubKey,
			&p.Runtime, &p.RuntimeVersion, &p.RootDir, &p.InstallCmd, &p.BuildCmd, &p.StartCmd, &envEnc, &p.ListenPort, &p.HealthPath, &p.KeepReleases, &whEnc,
			&envGroupID, &dockerfilePath, &composeFile)
	if err != nil {
		return p, "", err
	}
	p.EnvGroupID = envGroupID
	p.DockerfilePath = dockerfilePath
	p.ComposeFile = composeFile
	if tokEnc != "" {
		p.Token, _ = s.st.Vault.Decrypt(tokEnc)
	}
	if keyEnc != "" {
		p.DeployKeyPriv, _ = s.st.Vault.Decrypt(keyEnc)
	}
	var mergedEnv strings.Builder
	if strings.TrimSpace(envGroupID) != "" {
		var gEnc string
		if s.st.DB.QueryRow(`SELECT vars_enc FROM env_groups WHERE id=?`, envGroupID).Scan(&gEnc) == nil && gEnc != "" {
			if gDec, derr := s.st.Vault.Decrypt(gEnc); derr == nil {
				var gm map[string]string
				if json.Unmarshal([]byte(gDec), &gm) == nil {
					for k, v := range gm {
						fmt.Fprintf(&mergedEnv, "%s=%s\n", k, v)
					}
				}
			}
		}
	}
	if envEnc != "" {
		if ownEnv, _ := s.st.Vault.Decrypt(envEnc); ownEnv != "" {
			mergedEnv.WriteString(ownEnv)
			if !strings.HasSuffix(ownEnv, "\n") {
				mergedEnv.WriteByte('\n')
			}
		}
	}
	p.EnvText = mergedEnv.String()
	wh := ""
	if whEnc != "" {
		wh, _ = s.st.Vault.Decrypt(whEnc)
	}
	return p, wh, nil
}

func (s *Server) handleListDeployProjects(w http.ResponseWriter, r *http.Request) {
	isViewer := false
	if p, ok := auth.GetPrincipal(r); ok && p.IsViewer() {
		isViewer = true
	}
	rows, err := s.st.DB.Query(`SELECT id, node_id, name, repo_url, branch, auth_type, deploy_pub_key, runtime, runtime_version,
		root_dir, install_cmd, build_cmd, start_cmd, listen_port, health_path, keep_releases, website_id, current_release_id,
		status, last_deploy_at, last_error, webhook_secret_enc, env_enc, created_at, updated_at
		FROM deploy_projects ORDER BY updated_at DESC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	p, _ := auth.GetPrincipal(r)
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, nid, nm, repo, br, at, pub, rt, rv, rd, ic, bc, sc, hp, wid, curRel, st, lerr, whEnc, envEnc string
		var lp, kr int
		var lda, ca, ua int64
		if rows.Scan(&id, &nid, &nm, &repo, &br, &at, &pub, &rt, &rv, &rd, &ic, &bc, &sc, &lp, &hp, &kr, &wid, &curRel, &st, &lda, &lerr, &whEnc, &envEnc, &ca, &ua) == nil {
			if p != nil && !p.AllowsNode(nid) {
				continue
			}
			whSecret := ""
			envText := ""
			if !isViewer {
				whSecret, _ = s.st.Vault.Decrypt(whEnc)
				envText, _ = s.st.Vault.Decrypt(envEnc)
			}
			out = append(out, map[string]any{
				"id": id, "node_id": nid, "name": nm, "repo_url": repo, "branch": br,
				"auth_type": at, "deploy_pub_key": pub, "runtime": rt, "runtime_version": rv,
				"root_dir": rd, "install_cmd": ic, "build_cmd": bc, "start_cmd": sc,
				"listen_port": lp, "health_path": hp, "keep_releases": kr, "website_id": wid,
				"current_release_id": curRel, "status": st, "last_deploy_at": lda, "last_error": lerr,
				"webhook_url": "/api/v1/public/deploy-webhook/" + id, "webhook_secret": whSecret,
				"env": envText, "created_at": ca, "updated_at": ua,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleSaveDeployProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID             string `json:"id"`
		NodeID         string `json:"node_id"`
		Name           string `json:"name"`
		RepoURL        string `json:"repo_url"`
		Branch         string `json:"branch"`
		AuthType       string `json:"auth_type"`
		Token          string `json:"token"`
		Runtime        string `json:"runtime"`
		RuntimeVersion string `json:"runtime_version"`
		RootDir        string `json:"root_dir"`
		InstallCmd     string `json:"install_cmd"`
		BuildCmd       string `json:"build_cmd"`
		StartCmd       string `json:"start_cmd"`
		Env            string `json:"env"`
		ListenPort     int    `json:"listen_port"`
		HealthPath     string `json:"health_path"`
		KeepReleases   int    `json:"keep_releases"`
		EnvGroupID     string `json:"env_group_id"`
		DockerfilePath string `json:"dockerfile_path"`
		ComposeFile    string `json:"compose_file"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		id = strings.TrimSpace(req.ID)
	}
	nid := strings.TrimSpace(req.NodeID)
	if nid == "" {
		nid = strings.TrimSpace(r.Header.Get("X-Node-ID"))
	}
	if nid == "" {
		nid = "local"
	}
	br := strings.TrimSpace(req.Branch)
	if br == "" {
		br = "main"
	}
	at := strings.ToLower(strings.TrimSpace(req.AuthType))
	if at == "" {
		at = "none"
	}
	rt := strings.ToLower(strings.TrimSpace(req.Runtime))
	if rt == "" {
		rt = "node"
	}
	di, db, ds := deploy.DefaultCommands(rt)
	ic, bc, sc := req.InstallCmd, req.BuildCmd, req.StartCmd
	if strings.TrimSpace(ic) == "" && strings.TrimSpace(bc) == "" && strings.TrimSpace(sc) == "" {
		ic, bc, sc = di, db, ds
	}
	keep := req.KeepReleases
	if keep <= 0 {
		keep = 5
	}
	proj := deploy.Project{
		ID: id, NodeID: nid, Name: strings.TrimSpace(req.Name), RepoURL: strings.TrimSpace(req.RepoURL),
		Branch: br, AuthType: at, Runtime: rt, RuntimeVersion: strings.TrimSpace(req.RuntimeVersion),
		RootDir: strings.TrimSpace(req.RootDir), InstallCmd: ic, BuildCmd: bc, StartCmd: sc,
		ListenPort: req.ListenPort, HealthPath: strings.TrimSpace(req.HealthPath), KeepReleases: keep,
	}
	if err := deploy.ValidateProject(proj); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	now := time.Now().Unix()
	if id == "" {
		id = newID("dep")
		whEnc, _ := s.st.Vault.Encrypt("whsec_" + vault.RandomHex(16))
		tokEnc := ""
		if req.Token != "" {
			tokEnc, _ = s.st.Vault.Encrypt(req.Token)
		}
		envEnc := ""
		if req.Env != "" {
			envEnc, _ = s.st.Vault.Encrypt(req.Env)
		}
		keyEnc, pubKey := "", ""
		if at == "deploy_key" {
			priv, pub, kerr := deploy.GenerateDeployKey("panel-" + proj.Name)
			if kerr != nil {
				auth.WriteJSON(w, 500, 50001, nil, kerr.Error())
				return
			}
			keyEnc, _ = s.st.Vault.Encrypt(priv)
			pubKey = pub
		}
		_, err := s.st.DB.Exec(`INSERT INTO deploy_projects(id, node_id, name, repo_url, branch, auth_type, token_enc, deploy_key_enc, deploy_pub_key,
			runtime, runtime_version, root_dir, install_cmd, build_cmd, start_cmd, env_enc, listen_port, health_path, keep_releases, webhook_secret_enc,
			env_group_id, dockerfile_path, compose_file, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, proj.NodeID, proj.Name, proj.RepoURL, proj.Branch, proj.AuthType, tokEnc, keyEnc, pubKey,
			proj.Runtime, proj.RuntimeVersion, proj.RootDir, proj.InstallCmd, proj.BuildCmd, proj.StartCmd, envEnc, proj.ListenPort, proj.HealthPath, proj.KeepReleases, whEnc,
			strings.TrimSpace(req.EnvGroupID), strings.TrimSpace(req.DockerfilePath), strings.TrimSpace(req.ComposeFile), now, now)
		if err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
		auth.WriteJSON(w, 200, 0, map[string]any{"id": id, "deploy_pub_key": pubKey, "webhook_url": "/api/v1/public/deploy-webhook/" + id}, "ok")
		return
	}
	// Update existing project
	if req.Token != "" && !strings.HasPrefix(req.Token, "••") {
		tokEnc, _ := s.st.Vault.Encrypt(req.Token)
		_, _ = s.st.DB.Exec(`UPDATE deploy_projects SET token_enc=? WHERE id=?`, tokEnc, id)
	}
	if req.Env != "" {
		envEnc, _ := s.st.Vault.Encrypt(req.Env)
		_, _ = s.st.DB.Exec(`UPDATE deploy_projects SET env_enc=? WHERE id=?`, envEnc, id)
	}
	if at == "deploy_key" {
		var curPub string
		_ = s.st.DB.QueryRow(`SELECT deploy_pub_key FROM deploy_projects WHERE id=?`, id).Scan(&curPub)
		if curPub == "" {
			if priv, pub, kerr := deploy.GenerateDeployKey("panel-" + proj.Name); kerr == nil {
				keyEnc, _ := s.st.Vault.Encrypt(priv)
				_, _ = s.st.DB.Exec(`UPDATE deploy_projects SET deploy_key_enc=?, deploy_pub_key=? WHERE id=?`, keyEnc, pub, id)
			}
		}
	}
	_, err := s.st.DB.Exec(`UPDATE deploy_projects SET node_id=?, name=?, repo_url=?, branch=?, auth_type=?, runtime=?, runtime_version=?,
		root_dir=?, install_cmd=?, build_cmd=?, start_cmd=?, listen_port=?, health_path=?, keep_releases=?,
		env_group_id=?, dockerfile_path=?, compose_file=?, updated_at=? WHERE id=?`,
		proj.NodeID, proj.Name, proj.RepoURL, proj.Branch, proj.AuthType, proj.Runtime, proj.RuntimeVersion,
		proj.RootDir, proj.InstallCmd, proj.BuildCmd, proj.StartCmd, proj.ListenPort, proj.HealthPath, proj.KeepReleases,
		strings.TrimSpace(req.EnvGroupID), strings.TrimSpace(req.DockerfilePath), strings.TrimSpace(req.ComposeFile), now, id)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"id": id}, "ok")
}

func (s *Server) handleDeleteDeployProject(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := r.PathValue("id")
	var nid string
	if err := s.st.DB.QueryRow(`SELECT node_id FROM deploy_projects WHERE id=?`, id).Scan(&nid); err == nil {
		if p, ok := auth.GetPrincipal(r); ok && !p.AllowsNode(nid) {
			auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "node not authorized")
			return
		}
	}
	_, _ = s.st.DB.Exec(`DELETE FROM deploy_projects WHERE id=?`, id)
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) startDeployTask(projID string) (any, error) {
	p, _, err := s.loadDeployProject(projID)
	if err != nil {
		return nil, err
	}
	relID := newID("rel")
	ver := time.Now().Format("20060102-150405")
	now := time.Now().Unix()
	_, _ = s.st.DB.Exec(`INSERT INTO deploy_releases(id, project_id, version, status, started_at) VALUES (?, ?, ?, 'running', ?)`, relID, p.ID, ver, now)
	_, _ = s.st.DB.Exec(`UPDATE deploy_projects SET status='deploying', updated_at=? WHERE id=?`, now, p.ID)

	tsk := s.taskMgr.StartAsyncStreamContext(p.NodeID, "git_deploy", "Git 部署 "+p.Name, func(ctx context.Context, appendLog func(string)) error {
		var res deploy.ReleaseResult
		if p.NodeID == "local" {
			res = deploy.RunRelease(ctx, s.st.DataDir, s.prov, p, appendLog)
		} else {
			payload, _ := json.Marshal(map[string]any{
				"project":         p,
				"token":           p.Token,
				"deploy_key_priv": p.DeployKeyPriv,
				"env_text":        p.EnvText,
			})
			resp, ferr := s.hub.ForwardWithOptions(ctx, p.NodeID, http.MethodPost, "/api/v1/deploys/agent-run",
				map[string]string{"Content-Type": "application/json"}, payload, 300*time.Second)
			if ferr != nil || resp.Status >= 400 {
				res = deploy.ReleaseResult{Status: "failed", LogText: fmt.Sprintf("remote deploy failed: %v %s", ferr, string(resp.Body))}
				appendLog(res.LogText + "\n")
			} else {
				var env struct {
					Data deploy.ReleaseResult `json:"data"`
				}
				if json.Unmarshal(resp.Body, &env) == nil {
					res = env.Data
					appendLog(res.LogText)
				}
			}
		}
		fin := time.Now().Unix()
		_, _ = s.st.DB.Exec(`UPDATE deploy_releases SET commit_sha=?, commit_msg=?, status=?, log_text=?, release_dir=?, finished_at=? WHERE id=?`,
			res.CommitSHA, res.CommitMsg, res.Status, res.LogText, res.ReleaseDir, fin, relID)
		if res.Status == "success" {
			s.cloudflareAfterDeploy(p.ID, appendLog)
			_, _ = s.st.DB.Exec(`UPDATE deploy_projects SET status='running', current_release_id=?, last_deploy_at=?, last_error='', updated_at=? WHERE id=?`,
				relID, fin, fin, p.ID)
			return nil
		}
		_, _ = s.st.DB.Exec(`UPDATE deploy_projects SET status=?, last_deploy_at=?, last_error=?, updated_at=? WHERE id=?`,
			res.Status, fin, res.Status, fin, p.ID)
		return fmt.Errorf("deploy %s", res.Status)
	})
	return map[string]any{"task": tsk, "release_id": relID, "id": tsk.ID}, nil
}

func (s *Server) handleAgentDeployRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Project       deploy.Project `json:"project"`
		Token         string         `json:"token"`
		DeployKeyPriv string         `json:"deploy_key_priv"`
		EnvText       string         `json:"env_text"`
		RollbackDir   string         `json:"rollback_dir"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if strings.TrimSpace(req.RollbackDir) != "" {
		if err := deploy.RollbackTo(r.Context(), s.st.DataDir, req.Project, req.RollbackDir, nil); err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
		auth.WriteJSON(w, 200, 0, map[string]string{"status": "rolled_back"}, "ok")
		return
	}
	req.Project.Token = req.Token
	req.Project.DeployKeyPriv = req.DeployKeyPriv
	req.Project.EnvText = req.EnvText
	res := deploy.RunRelease(r.Context(), s.st.DataDir, s.prov, req.Project, nil)
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handleTriggerDeploy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var nid string
	if err := s.st.DB.QueryRow(`SELECT node_id FROM deploy_projects WHERE id=?`, id).Scan(&nid); err == nil {
		if p, ok := auth.GetPrincipal(r); ok && !p.AllowsNode(nid) {
			auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "node not authorized")
			return
		}
	}
	res, err := s.startDeployTask(id)
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handleListDeployReleases(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, project_id, version, commit_sha, commit_msg, status, log_text, release_dir, started_at, finished_at FROM deploy_releases WHERE project_id=? ORDER BY started_at DESC LIMIT 30`, r.PathValue("id"))
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, pid, ver, sha, msg, st, logTxt, rd string
		var sa, fa int64
		if rows.Scan(&id, &pid, &ver, &sha, &msg, &st, &logTxt, &rd, &sa, &fa) == nil {
			out = append(out, map[string]any{
				"id": id, "project_id": pid, "version": ver, "commit_sha": sha,
				"commit_msg": msg, "status": st, "log_text": logTxt, "release_dir": rd,
				"started_at": sa, "finished_at": fa,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleRollbackDeploy(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	var req struct {
		ReleaseID string `json:"release_id"`
	}
	if err := decodeBody(r, &req); err != nil || req.ReleaseID == "" {
		auth.WriteJSON(w, 400, 40001, nil, "release_id is required")
		return
	}
	p, _, err := s.loadDeployProject(r.PathValue("id"))
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "project not found")
		return
	}
	if pr, ok := auth.GetPrincipal(r); ok && !pr.AllowsNode(p.NodeID) {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "node not authorized")
		return
	}
	var relDir string
	if err := s.st.DB.QueryRow(`SELECT release_dir FROM deploy_releases WHERE id=? AND project_id=?`, req.ReleaseID, p.ID).Scan(&relDir); err != nil || relDir == "" {
		auth.WriteJSON(w, 404, 40404, nil, "release not found")
		return
	}
	if p.NodeID != "local" {
		payload, _ := json.Marshal(map[string]any{"project": p, "rollback_dir": relDir})
		resp, ferr := s.hub.ForwardWithOptions(r.Context(), p.NodeID, http.MethodPost, "/api/v1/deploys/agent-run", map[string]string{"Content-Type": "application/json"}, payload, 60*time.Second)
		if ferr != nil || resp.Status >= 400 {
			var msg string
			if ferr != nil {
				msg = ferr.Error()
			} else {
				msg = string(resp.Body)
			}
			auth.WriteJSON(w, 400, 40001, nil, msg)
			return
		}
	} else if err := deploy.RollbackTo(r.Context(), s.st.DataDir, p, relDir, nil); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	_, _ = s.st.DB.Exec(`UPDATE deploy_projects SET current_release_id=?, status='running', updated_at=? WHERE id=?`, req.ReleaseID, time.Now().Unix(), p.ID)
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleBindDeployWebsite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Domain string `json:"domain"`
	}
	if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.Domain) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "domain is required")
		return
	}
	p, _, err := s.loadDeployProject(r.PathValue("id"))
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "project not found")
		return
	}
	siteType := "proxy"
	rootDir := ""
	proxyTarget := fmt.Sprintf("http://127.0.0.1:%d", p.ListenPort)
	if p.Runtime == "static" {
		siteType = "static"
		rootDir = filepath.Join(s.st.DataDir, "deploys", p.Name, "current")
		proxyTarget = ""
	}
	siteSpec := website.Site{
		Name:             p.Name,
		Domains:          []string{strings.TrimSpace(req.Domain)},
		SiteType:         siteType,
		RootDir:          rootDir,
		ProxyTarget:      proxyTarget,
		WebsocketEnabled: true,
	}
	if p.NodeID != "local" {
		payload, _ := json.Marshal(siteSpec)
		resp, ferr := s.hub.ForwardWithOptions(r.Context(), p.NodeID, http.MethodPost, "/api/v1/websites", map[string]string{"Content-Type": "application/json"}, payload, 30*time.Second)
		if ferr != nil || resp.Status >= 400 {
			var msg string
			if ferr != nil {
				msg = ferr.Error()
			} else {
				msg = string(resp.Body)
			}
			auth.WriteJSON(w, 400, 40001, nil, msg)
			return
		}
		var env struct {
			Data website.Site `json:"data"`
		}
		_ = json.Unmarshal(resp.Body, &env)
		_, _ = s.st.DB.Exec(`UPDATE deploy_projects SET website_id=?, updated_at=? WHERE id=?`, env.Data.ID, time.Now().Unix(), p.ID)
		auth.WriteJSON(w, 200, 0, env.Data, "ok")
		return
	}
	site, err := s.wm.Create(siteSpec)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	_, _ = s.st.DB.Exec(`UPDATE deploy_projects SET website_id=?, updated_at=? WHERE id=?`, site.ID, time.Now().Unix(), p.ID)
	auth.WriteJSON(w, 200, 0, site, "ok")
}

func (s *Server) handleRotateDeployWebhook(w http.ResponseWriter, r *http.Request) {
	sec := "whsec_" + vault.RandomHex(16)
	enc, _ := s.st.Vault.Encrypt(sec)
	_, _ = s.st.DB.Exec(`UPDATE deploy_projects SET webhook_secret_enc=?, updated_at=? WHERE id=?`, enc, time.Now().Unix(), r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, map[string]string{"webhook_secret": sec}, "ok")
}

func (s *Server) handleRotateDeployKey(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var name string
	if err := s.st.DB.QueryRow(`SELECT name FROM deploy_projects WHERE id=?`, id).Scan(&name); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "project not found")
		return
	}
	priv, pub, err := deploy.GenerateDeployKey("panel-" + name)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	enc, _ := s.st.Vault.Encrypt(priv)
	_, _ = s.st.DB.Exec(`UPDATE deploy_projects SET deploy_key_enc=?, deploy_pub_key=?, updated_at=? WHERE id=?`, enc, pub, time.Now().Unix(), id)
	auth.WriteJSON(w, 200, 0, map[string]string{"deploy_pub_key": pub}, "ok")
}

// handleDeployWebhook is a public, signature-verified, rate-limited Git push webhook trigger.
func (s *Server) handleDeployWebhook(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, "failed to read body")
		return
	}
	p, secret, err := s.loadDeployProject(id)
	if err != nil || secret == "" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if !deploy.VerifyWebhook(r, body, secret) {
		s.st.WriteAudit("webhook", "git-webhook", "security", p.NodeID, "deploys", "webhook_bad_sig", p.Name, s.authSvc.ClientIP(r), r.UserAgent(), http.StatusUnauthorized, 0, `{}`)
		auth.WriteJSON(w, http.StatusUnauthorized, 40101, nil, "invalid webhook signature")
		return
	}
	br := deploy.ExtractWebhookBranch(body)
	if br != "" && br != p.Branch {
		auth.WriteJSON(w, 200, 0, map[string]any{"skipped": true, "reason": "branch mismatch", "branch": br}, "ignored")
		return
	}
	res, err := s.startDeployTask(id)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}
