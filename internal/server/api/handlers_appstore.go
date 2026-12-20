package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"panel/internal/agentcore/website"
	"panel/internal/auth"
	"panel/internal/server/acme"
	"panel/internal/server/appstore"
)

var reAppInstanceName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,47}$`)

func (s *Server) registerAppStoreRoutes(reg func(string, http.HandlerFunc)) {
	reg("GET /api/v1/apps/templates", s.handleAppStoreListTemplates)
	reg("POST /api/v1/apps/templates", s.handleSaveAppTemplate)
	reg("POST /api/v1/apps/templates/sync", s.handleAppStoreSync)
	reg("POST /api/v1/apps/templates/import-compose", s.handleAppStoreImportCompose)
	reg("DELETE /api/v1/apps/templates/{id}", s.handleDeleteAppTemplate)
	reg("GET /api/v1/apps/sources", s.handleAppStoreGetSources)
	reg("PUT /api/v1/apps/sources", s.handleAppStorePutSources)
	reg("POST /api/v1/apps/install", s.handleAppStoreInstall)
	reg("GET /api/v1/apps/installed", s.handleAppStoreListInstalled)
	reg("POST /api/v1/apps/installed/{id}/upgrade", s.handleAppStoreUpgrade)
	reg("POST /api/v1/apps/installed/{id}/backup", s.handleAppStoreBackup)
	reg("POST /api/v1/apps/installed/{id}/{action}", s.handleAppStoreAction)
	reg("DELETE /api/v1/apps/installed/{id}", s.handleAppStoreUninstall)
}

func (s *Server) handleAppStoreListTemplates(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, slug, name, category, version, compose_yaml, COALESCE(env_schema_json,'[]'),
		COALESCE(description,''), COALESCE(icon,''), COALESCE(homepage,''), COALESCE(tags_json,'[]'),
		COALESCE(post_install,''), COALESCE(backup_paths_json,'[]'), COALESCE(upgrade_strategy,'recreate'),
		COALESCE(source_url,''), is_builtin
		FROM app_templates ORDER BY is_builtin DESC, category ASC, name ASC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, slug, nm, cat, ver, yml, envSchema, desc, icon, hp, tagsRaw, postInst, bakRaw, strat, srcURL string
		var builtin int
		if rows.Scan(&id, &slug, &nm, &cat, &ver, &yml, &envSchema, &desc, &icon, &hp, &tagsRaw, &postInst, &bakRaw, &strat, &srcURL, &builtin) == nil {
			var fields []appstore.Field
			_ = json.Unmarshal([]byte(envSchema), &fields)
			if fields == nil {
				fields = []appstore.Field{}
			}
			var tags, bakPaths []string
			_ = json.Unmarshal([]byte(tagsRaw), &tags)
			_ = json.Unmarshal([]byte(bakRaw), &bakPaths)
			out = append(out, map[string]any{
				"id":               id,
				"slug":             slug,
				"name":             nm,
				"category":         cat,
				"version":          ver,
				"compose_yaml":     yml,
				"env_schema_json":  envSchema,
				"fields":           fields,
				"description":      desc,
				"icon":             icon,
				"homepage":         hp,
				"tags":             tags,
				"post_install":     postInst,
				"backup_paths":     bakPaths,
				"upgrade_strategy": strat,
				"source_url":       srcURL,
				"is_builtin":       builtin == 1,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleAppStoreGetSources(w http.ResponseWriter, r *http.Request) {
	auth.WriteJSON(w, 200, 0, map[string]any{"sources": s.appStoreSvc.Sources()}, "ok")
}

func (s *Server) handleAppStorePutSources(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Sources []string `json:"sources"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	saved, err := s.appStoreSvc.SetSources(req.Sources)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"sources": saved}, "ok")
}

func (s *Server) handleAppStoreSync(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	_ = decodeBody(r, &req)
	if strings.TrimSpace(req.URL) != "" {
		res, err := s.appStoreSvc.SyncURL(r.Context(), req.URL)
		if err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
		auth.WriteJSON(w, 200, 0, res, "ok")
		return
	}
	res := s.appStoreSvc.SyncAll(r.Context())
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handleAppStoreImportCompose(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		Slug        string `json:"slug"`
		Category    string `json:"category"`
		ComposeYAML string `json:"compose_yaml"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	tpl, err := appstore.ParseComposeToTemplate(req.ComposeYAML, req.Name, req.Slug, req.Category)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	fieldsJSON, _ := json.Marshal(tpl.Fields)
	tagsJSON, _ := json.Marshal(tpl.Tags)
	now := time.Now().Unix()
	id := "tpl_" + tpl.Slug
	_, err = s.st.DB.Exec(`INSERT INTO app_templates(id, slug, name, category, version, compose_yaml, env_schema_json, description, icon, tags_json, is_builtin, source_url, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 'custom', ?, ?)
		ON CONFLICT(slug) DO UPDATE SET name=excluded.name, category=excluded.category, version=excluded.version, compose_yaml=excluded.compose_yaml, env_schema_json=excluded.env_schema_json, source_url='custom', updated_at=excluded.updated_at WHERE app_templates.is_builtin=0`,
		id, tpl.Slug, tpl.Name, tpl.Category, tpl.Version, tpl.ComposeYAML, string(fieldsJSON), tpl.Description, tpl.Icon, string(tagsJSON), now, now)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, tpl, "ok")
}

// attachAppProxyAndSSL optionally creates a reverse proxy website and attempts HTTP-01 ACME issuance.
func (s *Server) attachAppProxyAndSSL(ctx context.Context, targetNode, appName, domain string, port int, autoSSL bool, appendLog func(string)) {
	domain = strings.TrimSpace(domain)
	if domain == "" || port <= 0 {
		return
	}
	appendLog(fmt.Sprintf("[proxy] creating reverse proxy %s -> 127.0.0.1:%d ...\n", domain, port))
	spec := website.Site{
		Name:             appName,
		Domains:          []string{domain},
		SiteType:         "proxy",
		ProxyTarget:      fmt.Sprintf("http://127.0.0.1:%d", port),
		WebsocketEnabled: true,
	}
	var siteID string
	if targetNode == "local" {
		site, err := s.wm.Create(spec)
		if err != nil {
			appendLog(fmt.Sprintf("[proxy] warning: create site failed: %v\n", err))
			return
		}
		siteID = site.ID
	} else {
		payload, _ := json.Marshal(spec)
		resp, err := s.hub.ForwardWithOptions(ctx, targetNode, http.MethodPost, "/api/v1/websites", map[string]string{"Content-Type": "application/json"}, payload, 30*time.Second)
		if err != nil || resp.Status >= 400 {
			appendLog(fmt.Sprintf("[proxy] warning: remote create site failed: %v %s\n", err, string(resp.Body)))
			return
		}
		var env struct {
			Data website.Site `json:"data"`
		}
		_ = json.Unmarshal(resp.Body, &env)
		siteID = env.Data.ID
	}
	appendLog(fmt.Sprintf("[proxy] website %s bound to %s\n", siteID, domain))
	if !autoSSL || siteID == "" {
		return
	}
	appendLog(fmt.Sprintf("[ssl] requesting HTTP-01 ACME certificate for %s ...\n", domain))
	cert, err := s.acmeSvc.Issue(acme.IssueRequest{
		NodeID:        targetNode,
		Domains:       []string{domain},
		ChallengeType: "http-01",
		CAProvider:    "letsencrypt",
		AutoRenew:     true,
	}, appendLog)
	if err != nil {
		appendLog(fmt.Sprintf("[ssl] warning: certificate issuance skipped/failed: %v\n", err))
		return
	}
	if targetNode == "local" {
		_ = s.wm.BindCert(siteID, cert.ID, true, true)
	} else {
		sslPayload, _ := json.Marshal(map[string]any{"cert_id": cert.ID, "force_https": true})
		_, _ = s.hub.ForwardWithOptions(ctx, targetNode, http.MethodPost, "/api/v1/websites/"+siteID+"/ssl", map[string]string{"Content-Type": "application/json"}, sslPayload, 20*time.Second)
	}
	appendLog(fmt.Sprintf("[ssl] HTTPS enabled on %s (cert %s)\n", domain, cert.ID))
}

func checkLocalPortAvailable(port int) bool {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

func mapToSortedEnvText(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(strings.ReplaceAll(strings.ReplaceAll(m[k], "\r", ""), "\n", ""))
		b.WriteByte('\n')
	}
	return b.String()
}

func (s *Server) handleAppStoreInstall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slug        string            `json:"slug"`
		Name        string            `json:"name"`
		NodeID      string            `json:"node_id"`
		Values      map[string]string `json:"values"`
		Env         json.RawMessage   `json:"env"`
		ComposeYAML string            `json:"compose_yaml"`
		PurgeData   bool              `json:"purge_data"`
		Domain      string            `json:"domain"`
		AutoSSL     bool              `json:"auto_ssl"`
		ProxyPort   int               `json:"proxy_port"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if req.PurgeData && !auth.RequireConfirm(w, r) {
		return
	}
	tpl, err := s.appStoreSvc.GetTemplate(strings.TrimSpace(req.Slug))
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "template not found")
		return
	}
	stackName := strings.TrimSpace(req.Name)
	if stackName == "" {
		stackName = tpl.Slug + "-1"
	}
	if !reAppInstanceName.MatchString(stackName) {
		auth.WriteJSON(w, 400, 40001, nil, "invalid instance name (letters, digits, - and _ only)")
		return
	}
	// Merge legacy env payload if supplied.
	merged := make(map[string]string, len(req.Values))
	for k, v := range req.Values {
		merged[k] = v
	}
	if len(req.Env) > 0 && string(req.Env) != "null" {
		var rawMap map[string]string
		var rawStr string
		if json.Unmarshal(req.Env, &rawMap) == nil {
			for k, v := range rawMap {
				if _, ok := merged[k]; !ok {
					merged[k] = v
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
					if _, ok := merged[k]; !ok {
						merged[k] = strings.TrimSpace(ln[eq+1:])
					}
				}
			}
		}
	}
	rendered, err := appstore.RenderInstall(tpl, merged)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	targetNode := strings.TrimSpace(req.NodeID)
	if targetNode == "" {
		targetNode = strings.TrimSpace(r.Header.Get("X-Node-ID"))
	}
	if targetNode == "" {
		targetNode = "local"
	}
	// Best-effort port conflict check on local node before spawning task.
	if targetNode == "local" && !req.PurgeData {
		for _, p := range rendered.HostPorts {
			if !checkLocalPortAvailable(p) {
				auth.WriteJSON(w, 409, 40901, nil, fmt.Sprintf("端口 %d 已被占用，请更换端口后重试", p))
				return
			}
		}
	}
	composeYAML := tpl.ComposeYAML
	if strings.TrimSpace(req.ComposeYAML) != "" {
		composeYAML = req.ComposeYAML
	}
	valsBytes, _ := json.Marshal(rendered.Values)
	valsEnc, _ := s.st.Vault.Encrypt(string(valsBytes))
	workDir := filepath.Join(s.st.DataDir, "stacks", stackName)
	now := time.Now().Unix()
	appID := newID("app")
	_, err = s.st.DB.Exec(`INSERT INTO installed_apps(id, node_id, name, template_slug, template_version, work_dir, values_enc, compose_yaml, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'deploying', ?, ?)
		ON CONFLICT(node_id, name) DO UPDATE SET template_version=excluded.template_version, values_enc=excluded.values_enc, compose_yaml=excluded.compose_yaml, status='deploying', updated_at=excluded.updated_at`,
		appID, targetNode, stackName, tpl.Slug, tpl.Version, workDir, valsEnc, composeYAML, now, now)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	// Read back canonical id in case of conflict update.
	_ = s.st.DB.QueryRow(`SELECT id FROM installed_apps WHERE node_id=? AND name=?`, targetNode, stackName).Scan(&appID)

	genSecrets := make(map[string]string, len(rendered.GeneratedKeys))
	for _, k := range rendered.GeneratedKeys {
		genSecrets[k] = rendered.Values[k]
	}
	proxyPort := req.ProxyPort
	if proxyPort <= 0 && len(rendered.HostPorts) > 0 {
		proxyPort = rendered.HostPorts[0]
	}
	cleanDomain := strings.TrimSpace(req.Domain)

	if targetNode != "local" {
		payload, _ := json.Marshal(map[string]any{
			"name":         stackName,
			"compose_yaml": composeYAML,
			"env":          rendered.EnvText,
			"action":       "up",
			"purge_data":   req.PurgeData,
		})
		fwdHeaders := map[string]string{"Content-Type": "application/json"}
		if req.PurgeData {
			fwdHeaders["X-Confirm-Action"] = "true"
		}
		tsk := s.taskMgr.StartAsyncStreamContext(targetNode, "install_app", "远程部署应用 "+stackName, func(ctx context.Context, appendLog func(string)) error {
			appendLog(fmt.Sprintf("正在向节点 %s 下发应用 %s (%s)...\n", targetNode, stackName, tpl.Version))
			resp, err := s.hub.ForwardWithOptions(ctx, targetNode, http.MethodPost, "/api/v1/docker/stacks", fwdHeaders, payload, 180*time.Second)
			if err != nil || resp.Error != "" || resp.Status >= 400 {
				_, _ = s.st.DB.Exec(`UPDATE installed_apps SET status='failed', updated_at=? WHERE id=?`, time.Now().Unix(), appID)
				if err != nil {
					return err
				}
				if resp.Error != "" {
					return errors.New(resp.Error)
				}
				return fmt.Errorf("remote deploy failed (%d): %s", resp.Status, string(resp.Body))
			}
			_, _ = s.st.DB.Exec(`UPDATE installed_apps SET status='running', updated_at=? WHERE id=?`, time.Now().Unix(), appID)
			appendLog(string(resp.Body) + "\n")
			if cleanDomain != "" {
				s.attachAppProxyAndSSL(ctx, targetNode, stackName, cleanDomain, proxyPort, req.AutoSSL, appendLog)
			}
			return nil
		})
		auth.WriteJSON(w, 200, 0, map[string]any{
			"id":                tsk.ID,
			"task":              tsk,
			"app_id":            appID,
			"generated_secrets": genSecrets,
			"post_install":      tpl.PostInstall,
		}, "ok")
		return
	}

	tsk := s.taskMgr.StartAsyncStreamContext("local", "install_app", "部署应用 "+stackName, func(ctx context.Context, appendLog func(string)) error {
		err := s.dm.SaveAndRunStackStreamWithOptions(stackName, composeYAML, rendered.EnvText, "up", req.PurgeData, appendLog)
		st := "running"
		if err != nil {
			st = "failed"
		}
		_, _ = s.st.DB.Exec(`UPDATE installed_apps SET status=?, updated_at=? WHERE id=?`, st, time.Now().Unix(), appID)
		if err == nil && cleanDomain != "" {
			s.attachAppProxyAndSSL(ctx, "local", stackName, cleanDomain, proxyPort, req.AutoSSL, appendLog)
		}
		return err
	})
	auth.WriteJSON(w, 200, 0, map[string]any{
		"id":                tsk.ID,
		"task":              tsk,
		"app_id":            appID,
		"generated_secrets": genSecrets,
		"post_install":      tpl.PostInstall,
	}, "ok")
}

func (s *Server) handleAppStoreListInstalled(w http.ResponseWriter, r *http.Request) {
	isViewer := false
	if p, ok := auth.GetPrincipal(r); ok && p.IsViewer() {
		isViewer = true
	}
	nodeFilter := strings.TrimSpace(r.URL.Query().Get("node_id"))
	query := `SELECT a.id, a.node_id, a.name, a.template_slug, a.template_version, a.work_dir, a.values_enc, a.status, a.created_at, a.updated_at,
		COALESCE(t.version,''), COALESCE(t.name, a.template_slug), COALESCE(t.icon,''), COALESCE(t.post_install,''), COALESCE(t.env_schema_json,'[]')
		FROM installed_apps a LEFT JOIN app_templates t ON t.slug = a.template_slug`
	var args []any
	if nodeFilter != "" && nodeFilter != "all" {
		query += ` WHERE a.node_id = ?`
		args = append(args, nodeFilter)
	}
	query += ` ORDER BY a.updated_at DESC`
	rows, err := s.st.DB.Query(query, args...)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, nid, nm, slug, ver, wd, valsEnc, st, latestVer, tplName, icon, postInst, schemaRaw string
		var ca, ua int64
		if rows.Scan(&id, &nid, &nm, &slug, &ver, &wd, &valsEnc, &st, &ca, &ua, &latestVer, &tplName, &icon, &postInst, &schemaRaw) == nil {
			vals := map[string]string{}
			if !isViewer && valsEnc != "" {
				if dec, err := s.st.Vault.Decrypt(valsEnc); err == nil {
					_ = json.Unmarshal([]byte(dec), &vals)
				}
				var fields []appstore.Field
				_ = json.Unmarshal([]byte(schemaRaw), &fields)
				for _, f := range fields {
					if f.Type == "password" && vals[f.Key] != "" {
						vals[f.Key] = "••••••••"
					}
				}
			}
			out = append(out, map[string]any{
				"id":               id,
				"node_id":          nid,
				"name":             nm,
				"template_slug":    slug,
				"template_name":    tplName,
				"icon":             icon,
				"version":          ver,
				"latest_version":   latestVer,
				"update_available": latestVer != "" && latestVer != ver,
				"work_dir":         wd,
				"values":           vals,
				"post_install":     postInst,
				"status":           st,
				"created_at":       ca,
				"updated_at":       ua,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleAppStoreAction(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	action := strings.ToLower(strings.TrimSpace(r.PathValue("action")))
	switch action {
	case "start":
		action = "up"
	case "stop":
		action = "down"
	case "restart", "pull", "up", "down":
	default:
		auth.WriteJSON(w, 400, 40001, nil, "unsupported app action")
		return
	}
	var nid, nm, yml, valsEnc string
	if err := s.st.DB.QueryRow(`SELECT node_id, name, compose_yaml, values_enc FROM installed_apps WHERE id=?`, id).Scan(&nid, &nm, &yml, &valsEnc); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "installed app not found")
		return
	}
	vals := map[string]string{}
	if dec, err := s.st.Vault.Decrypt(valsEnc); err == nil {
		_ = json.Unmarshal([]byte(dec), &vals)
	}
	envText := mapToSortedEnvText(vals)
	if nid == "local" {
		if _, err := s.dm.SaveAndRunStack(nm, yml, envText, action); err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
	} else {
		payload, _ := json.Marshal(map[string]any{"name": nm, "compose_yaml": yml, "env": envText, "action": action})
		resp, err := s.hub.ForwardWithOptions(r.Context(), nid, http.MethodPost, "/api/v1/docker/stacks", map[string]string{"Content-Type": "application/json"}, payload, 120*time.Second)
		if err != nil || resp.Status >= 400 {
			msg := "remote action failed"
			if err != nil {
				msg = err.Error()
			} else {
				msg = string(resp.Body)
			}
			auth.WriteJSON(w, 400, 40001, nil, msg)
			return
		}
	}
	if action != "pull" {
		newSt := "running"
		if action == "down" {
			newSt = "stopped"
		}
		_, _ = s.st.DB.Exec(`UPDATE installed_apps SET status=?, updated_at=? WHERE id=?`, newSt, time.Now().Unix(), id)
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleAppStoreUpgrade(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := r.PathValue("id")
	var nid, nm, slug, oldVer, oldYAML, valsEnc, workDir string
	if err := s.st.DB.QueryRow(`SELECT node_id, name, template_slug, template_version, compose_yaml, values_enc, work_dir FROM installed_apps WHERE id=?`, id).
		Scan(&nid, &nm, &slug, &oldVer, &oldYAML, &valsEnc, &workDir); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "installed app not found")
		return
	}
	tpl, err := s.appStoreSvc.GetTemplate(slug)
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "template not found: "+slug)
		return
	}
	vals := map[string]string{}
	if dec, err := s.st.Vault.Decrypt(valsEnc); err == nil {
		_ = json.Unmarshal([]byte(dec), &vals)
	}
	rendered, err := appstore.RenderInstall(tpl, vals)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	tsk := s.taskMgr.StartAsyncStreamContext(nid, "upgrade_app", fmt.Sprintf("升级应用 %s (%s → %s)", nm, oldVer, tpl.Version), func(ctx context.Context, appendLog func(string)) error {
		appendLog(fmt.Sprintf("[upgrade] Step 1/3: creating pre-upgrade backup of %s ...\n", workDir))
		if berr := s.executeBackup(backupRunReq{
			NodeID:     nid,
			Category:   "directory",
			Source:     "app-" + nm + "-pre-" + oldVer,
			SourcePath: workDir,
			Retention:  5,
		}, appendLog); berr != nil {
			appendLog(fmt.Sprintf("[upgrade] warning: pre-upgrade backup failed: %v\n", berr))
		}
		appendLog(fmt.Sprintf("[upgrade] Step 2/3: deploying version %s ...\n", tpl.Version))
		var uerr error
		if nid == "local" {
			uerr = s.dm.SaveAndRunStackStreamWithOptions(nm, tpl.ComposeYAML, rendered.EnvText, "pull", false, appendLog)
			if uerr == nil {
				uerr = s.dm.SaveAndRunStackStreamWithOptions(nm, tpl.ComposeYAML, rendered.EnvText, "up", false, appendLog)
			}
		} else {
			for _, act := range []string{"pull", "up"} {
				payload, _ := json.Marshal(map[string]any{"name": nm, "compose_yaml": tpl.ComposeYAML, "env": rendered.EnvText, "action": act})
				resp, ferr := s.hub.ForwardWithOptions(ctx, nid, http.MethodPost, "/api/v1/docker/stacks", map[string]string{"Content-Type": "application/json"}, payload, 180*time.Second)
				if ferr != nil || resp.Status >= 400 {
					uerr = fmt.Errorf("remote %s failed: %v %s", act, ferr, string(resp.Body))
					break
				}
			}
		}
		if uerr != nil {
			appendLog(fmt.Sprintf("[upgrade] FAILED: %v — rolling back to %s ...\n", uerr, oldVer))
			oldEnv := mapToSortedEnvText(vals)
			if nid == "local" {
				_ = s.dm.SaveAndRunStackStreamWithOptions(nm, oldYAML, oldEnv, "up", false, appendLog)
			} else {
				payload, _ := json.Marshal(map[string]any{"name": nm, "compose_yaml": oldYAML, "env": oldEnv, "action": "up"})
				_, _ = s.hub.ForwardWithOptions(ctx, nid, http.MethodPost, "/api/v1/docker/stacks", map[string]string{"Content-Type": "application/json"}, payload, 120*time.Second)
			}
			return uerr
		}
		newValsBytes, _ := json.Marshal(rendered.Values)
		newValsEnc, _ := s.st.Vault.Encrypt(string(newValsBytes))
		_, _ = s.st.DB.Exec(`UPDATE installed_apps SET template_version=?, compose_yaml=?, values_enc=?, status='running', updated_at=? WHERE id=?`,
			tpl.Version, tpl.ComposeYAML, newValsEnc, time.Now().Unix(), id)
		appendLog(fmt.Sprintf("[upgrade] Step 3/3: upgraded %s to %s\n", nm, tpl.Version))
		return nil
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleAppStoreBackup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		StorageID string `json:"storage_id"`
		Encrypt   bool   `json:"encrypt"`
	}
	_ = decodeBody(r, &req)
	var nid, nm, workDir string
	if err := s.st.DB.QueryRow(`SELECT node_id, name, work_dir FROM installed_apps WHERE id=?`, id).Scan(&nid, &nm, &workDir); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "installed app not found")
		return
	}
	tsk := s.taskMgr.StartAsyncStreamContext(nid, "backup", "备份应用 "+nm, func(ctx context.Context, appendLog func(string)) error {
		return s.executeBackup(backupRunReq{
			NodeID:     nid,
			Category:   "directory",
			Source:     "app-" + nm,
			SourcePath: workDir,
			StorageID:  req.StorageID,
			Retention:  7,
			Encrypt:    req.Encrypt,
		}, appendLog)
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleAppStoreUninstall(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := r.PathValue("id")
	keepData := r.URL.Query().Get("keep_data") == "1"
	var nid, nm, yml, workDir string
	if err := s.st.DB.QueryRow(`SELECT node_id, name, compose_yaml, work_dir FROM installed_apps WHERE id=?`, id).Scan(&nid, &nm, &yml, &workDir); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "installed app not found")
		return
	}
	if nid == "local" {
		if keepData {
			_, _ = s.dm.SaveAndRunStack(nm, yml, "", "down")
		} else {
			_ = s.dm.DeleteStack(nm)
			if workDir != "" && strings.HasPrefix(filepath.Clean(workDir), filepath.Clean(filepath.Join(s.st.DataDir, "stacks"))+string(os.PathSeparator)) {
				_ = os.RemoveAll(workDir)
			}
		}
	} else {
		payload, _ := json.Marshal(map[string]any{"name": nm, "compose_yaml": yml, "env": "", "action": "down"})
		_, _ = s.hub.ForwardWithOptions(r.Context(), nid, http.MethodPost, "/api/v1/docker/stacks", map[string]string{"Content-Type": "application/json"}, payload, 60*time.Second)
		if !keepData {
			_, _ = s.hub.ForwardWithOptions(r.Context(), nid, http.MethodDelete, "/api/v1/docker/stacks/"+nm, map[string]string{"X-Confirm-Action": "true"}, nil, 60*time.Second)
		}
	}
	_, _ = s.st.DB.Exec(`DELETE FROM installed_apps WHERE id=?`, id)
	auth.WriteJSON(w, 200, 0, nil, "ok")
}
