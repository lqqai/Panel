package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"panel/internal/agentcore/website"
	"panel/internal/auth"
	"panel/internal/server/acme"
	"panel/internal/vault"
)

// ==================== WEBSITES, CERTS & DNS ====================

func (s *Server) handleListWebsites(w http.ResponseWriter, r *http.Request) {
	installed, eng, ver := s.wm.EngineStatus()
	sites, _ := s.wm.List()
	block := s.st.GetSetting("block_unmatched_domains") == "true"
	auth.WriteJSON(w, 200, 0, map[string]any{
		"engine_installed":        installed,
		"engine":                  eng,
		"version":                 ver,
		"block_unmatched_domains": block,
		"items":                   sites,
	}, "ok")
}

func (s *Server) handleInstallWebEngine(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Engine  string `json:"engine"`
		Version string `json:"version"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	tsk := s.taskMgr.StartAsyncStreamContext("local", "install_engine", "安装 Web 引擎 "+req.Engine+" "+req.Version, func(ctx context.Context, appendLog func(string)) error {
		return s.wm.InstallEngineStreamContext(ctx, req.Engine, req.Version, appendLog)
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleUninstallWebEngine(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	tsk := s.taskMgr.StartAsyncStreamContext("local", "install_engine", "卸载 Web 引擎", func(ctx context.Context, appendLog func(string)) error {
		return s.wm.UninstallEngineStreamContext(ctx, appendLog)
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleDefaultBlock(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := s.wm.SetDefaultBlock(req.Enabled); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]bool{"enabled": req.Enabled}, "ok")
}

func (s *Server) handleCreateWebsite(w http.ResponseWriter, r *http.Request) {
	var site website.Site
	if err := decodeBody(r, &site); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	created, err := s.wm.Create(site)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, created, "ok")
}

func (s *Server) handleUpdateWebsite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		website.Site
		ForceOverwrite bool `json:"force_overwrite"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	_, actor := s.actor(r)
	updated, err := s.wm.Update(r.PathValue("id"), req.Site, req.ForceOverwrite, actor)
	if err != nil {
		if errors.Is(err, website.ErrConfCustomized) {
			auth.WriteJSON(w, http.StatusConflict, 40902, map[string]any{"conf_customized": true}, "主配置文件已被手动修改，确认覆盖后请重试（覆盖前会自动留存快照）")
			return
		}
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, updated, "ok")
}

func (s *Server) handleToggleWebsite(w http.ResponseWriter, r *http.Request) {
	if err := s.wm.Toggle(r.PathValue("id")); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleDeleteWebsite(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	_ = s.wm.Delete(r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleNginxTest(w http.ResponseWriter, r *http.Request) {
	out, err := s.wm.Test()
	if err != nil {
		auth.WriteJSON(w, 400, 40001, map[string]string{"output": out}, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}

func (s *Server) handleNginxReload(w http.ResponseWriter, r *http.Request) {
	out, err := s.wm.Reload()
	if err != nil {
		auth.WriteJSON(w, 400, 40001, map[string]string{"output": out}, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}

func (s *Server) handleWebsiteLogStats(w http.ResponseWriter, r *http.Request) {
	st, err := s.wm.AnalyzeAccessLogs(r.PathValue("id"), 2000)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, st, "ok")
}

func (s *Server) handleWebsiteDeployZip(w http.ResponseWriter, r *http.Request) {
	siteID := r.PathValue("id")
	const maxZip = 100 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxZip+1024*1024)
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, "invalid upload: "+err.Error())
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, "file field is required")
		return
	}
	defer file.Close()
	tmp, err := os.CreateTemp("", "panel-site-*.zip")
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := io.Copy(tmp, io.LimitReader(file, maxZip)); err != nil {
		_ = tmp.Close()
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	_ = tmp.Close()
	cleanFirst := r.FormValue("clean") == "1" || r.FormValue("clean") == "true"
	count, err := s.wm.DeployStaticZip(siteID, tmpPath, cleanFirst)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "operation", "local", "websites", "deploy_zip", siteID, s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, fmt.Sprintf("%d files", count))
	auth.WriteJSON(w, 200, 0, map[string]any{"files": count}, "ok")
}

func (s *Server) handleListCerts(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, primary_domain, domains_json, source, challenge_type, COALESCE(NULLIF(issue_node_id,''),'local'), issuer, not_after, auto_renew, renew_status, COALESCE(renew_error,''), COALESCE(sync_nodes_json,'[]') FROM certificates ORDER BY created_at DESC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	var list []map[string]any
	for rows.Next() {
		var id, dom, doms, src, chal, issueNode, iss, rst, rerr, syncJSON string
		var notAfter int64
		var ar int
		if rows.Scan(&id, &dom, &doms, &src, &chal, &issueNode, &iss, &notAfter, &ar, &rst, &rerr, &syncJSON) == nil {
			var syncNodes []string
			_ = json.Unmarshal([]byte(syncJSON), &syncNodes)
			if syncNodes == nil {
				syncNodes = []string{}
			}
			list = append(list, map[string]any{
				"id": id, "primary_domain": dom, "domains_json": doms, "source": src,
				"challenge_type": chal, "issue_node_id": issueNode, "issuer": iss,
				"not_after": notAfter, "auto_renew": ar == 1, "renew_status": rst,
				"renew_error": rerr, "sync_nodes": syncNodes,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleUpdateCertSyncNodes(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if !regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`).MatchString(id) {
		auth.WriteJSON(w, 400, 40001, nil, "invalid certificate id")
		return
	}
	var req struct {
		SyncNodes []string `json:"sync_nodes"`
		SyncNow   bool     `json:"sync_now"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	clean := make([]string, 0, len(req.SyncNodes))
	seen := make(map[string]bool)
	for _, n := range req.SyncNodes {
		n = strings.TrimSpace(n)
		if n == "" || seen[n] {
			continue
		}
		seen[n] = true
		clean = append(clean, n)
	}
	b, _ := json.Marshal(clean)
	res, err := s.st.DB.Exec(`UPDATE certificates SET sync_nodes_json=?, updated_at=? WHERE id=?`, string(b), time.Now().Unix(), id)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	if aff, _ := res.RowsAffected(); aff == 0 {
		auth.WriteJSON(w, 404, 40404, nil, "certificate not found")
		return
	}
	synced := 0
	if req.SyncNow && !s.isAgentMode && len(clean) > 0 {
		synced = s.pushCertToTargets(id, clean)
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"id": id, "sync_nodes": clean, "synced": synced}, "ok")
}

func (s *Server) pushCertToTargets(certID string, targets []string) int {
	if s.isAgentMode || certID == "" || len(targets) == 0 || s.hub == nil {
		return 0
	}
	allowAll := false
	allowMap := make(map[string]bool, len(targets))
	for _, t := range targets {
		if t == "*" {
			allowAll = true
			break
		}
		allowMap[t] = true
	}
	nodes, err := s.hub.ListNodes()
	if err != nil {
		return 0
	}
	count := 0
	for _, n := range nodes {
		if n.IsLocal || n.Status != "online" {
			continue
		}
		if allowAll || allowMap[n.ID] {
			s.pushCertToNode(n.ID, certID)
			count++
		}
	}
	return count
}

func certMatchesDomain(certDomain, targetDomain string) bool {
	cd := strings.ToLower(strings.TrimSpace(certDomain))
	td := strings.ToLower(strings.TrimSpace(targetDomain))
	if cd == "" || td == "" {
		return false
	}
	if cd == td {
		return true
	}
	if strings.HasPrefix(cd, "*.") {
		base := cd[1:] // ".example.com"
		if strings.HasSuffix(td, base) && strings.Count(td[:len(td)-len(base)], ".") == 0 && len(td) > len(base) {
			return true
		}
	}
	return false
}

func (s *Server) findMatchingCertForDomain(domain string) (id, primary string) {
	now := time.Now().Unix()
	rows, err := s.st.DB.Query(`SELECT id, primary_domain, domains_json, not_after FROM certificates WHERE (not_after = 0 OR not_after > ?) ORDER BY not_after DESC`, now)
	if err != nil {
		return "", ""
	}
	defer rows.Close()
	var wildID, wildDom string
	for rows.Next() {
		var cid, pdom, domsJSON string
		var na int64
		if rows.Scan(&cid, &pdom, &domsJSON, &na) != nil {
			continue
		}
		cands := []string{pdom}
		var extras []string
		if json.Unmarshal([]byte(domsJSON), &extras) == nil {
			cands = append(cands, extras...)
		}
		for _, c := range cands {
			if strings.EqualFold(strings.TrimSpace(c), strings.TrimSpace(domain)) {
				return cid, pdom
			}
			if wildID == "" && certMatchesDomain(c, domain) {
				wildID, wildDom = cid, pdom
			}
		}
	}
	return wildID, wildDom
}

func (s *Server) bindCertToSiteOrNode(nodeID, siteID, certID string, httpsEnabled, forceHTTPS bool) error {
	if nodeID != "" && nodeID != "local" {
		body := map[string]any{
			"cert_id":       certID,
			"https_enabled": httpsEnabled,
			"force_https":   forceHTTPS,
		}
		if certID != "" {
			var cPEM, kEnc string
			if err := s.st.DB.QueryRow(`SELECT cert_pem, key_pem_enc FROM certificates WHERE id=?`, certID).Scan(&cPEM, &kEnc); err == nil {
				if kPEM, derr := s.st.Vault.Decrypt(kEnc); derr == nil {
					body["cert_pem"] = cPEM
					body["key_pem"] = kPEM
				}
			}
		}
		payload, _ := json.Marshal(body)
		resp, err := s.hub.ForwardWithOptions(context.Background(), nodeID, http.MethodPost, "/api/v1/websites/"+siteID+"/ssl",
			map[string]string{"Content-Type": "application/json"}, payload, 25*time.Second)
		if err != nil {
			return err
		}
		if resp.Status >= 400 {
			return fmt.Errorf("remote bind failed (%d): %s", resp.Status, string(resp.Body))
		}
		return nil
	}
	return s.wm.BindCert(siteID, certID, httpsEnabled, forceHTTPS)
}

func (s *Server) handleWebsiteQuickHTTPS(w http.ResponseWriter, r *http.Request) {
	siteID := strings.TrimSpace(r.PathValue("id"))
	nodeID := strings.TrimSpace(r.Header.Get("X-Node-ID"))
	if nodeID == "" {
		nodeID = "local"
	}
	var req struct {
		Domain         string `json:"domain"`
		ForceIssue     bool   `json:"force_issue"`
		IssueIfMissing bool   `json:"issue_if_missing"`
		ChallengeType  string `json:"challenge_type"`
		DNSAccountID   string `json:"dns_account_id"`
		Email          string `json:"email"`
	}
	_ = decodeBody(r, &req)
	targetDomain := strings.TrimSpace(req.Domain)
	if targetDomain == "" && nodeID == "local" {
		if sites, err := s.wm.List(); err == nil {
			for _, it := range sites {
				if it.ID == siteID && len(it.Domains) > 0 {
					targetDomain = it.Domains[0]
					break
				}
			}
		}
	}
	if targetDomain == "" {
		auth.WriteJSON(w, 400, 40001, nil, "domain required")
		return
	}
	if !req.ForceIssue {
		if cid, pdom := s.findMatchingCertForDomain(targetDomain); cid != "" {
			if err := s.bindCertToSiteOrNode(nodeID, siteID, cid, true, true); err != nil {
				auth.WriteJSON(w, 400, 40001, nil, err.Error())
				return
			}
			auth.WriteJSON(w, 200, 0, map[string]any{
				"mode":           "bound",
				"cert_id":        cid,
				"primary_domain": pdom,
			}, "ok")
			return
		}
	}
	if !req.IssueIfMissing {
		auth.WriteJSON(w, 200, 0, map[string]any{
			"mode":   "needs_issue",
			"domain": targetDomain,
		}, "ok")
		return
	}
	chal := strings.TrimSpace(req.ChallengeType)
	if chal == "" {
		if strings.TrimSpace(req.DNSAccountID) != "" {
			chal = "dns-01"
		} else {
			chal = "http-01"
		}
	}
	issueNode := "local"
	if strings.EqualFold(chal, "http-01") {
		issueNode = nodeID
	}
	tsk := s.taskMgr.StartAsyncStreamContext(nodeID, "acme_issue", "一键开启 HTTPS: "+targetDomain, func(ctx context.Context, appendLog func(string)) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		res, err := s.acmeSvc.Issue(acme.IssueRequest{
			Domains:       []string{targetDomain},
			ChallengeType: chal,
			NodeID:        issueNode,
			DNSAccountID:  strings.TrimSpace(req.DNSAccountID),
			Email:         strings.TrimSpace(req.Email),
			AutoRenew:     true,
		}, appendLog)
		if err != nil {
			return err
		}
		if res.ID != "" {
			appendLog("[Panel] 证书签发成功，正在自动绑定到站点并重载 Nginx/OpenResty...\n")
			if berr := s.bindCertToSiteOrNode(nodeID, siteID, res.ID, true, true); berr != nil {
				appendLog("[Panel] 自动绑定失败: " + berr.Error() + "\n")
				return berr
			}
			appendLog("[Panel] HTTPS 已启用并强制跳转。\n")
		}
		return nil
	})
	auth.WriteJSON(w, 200, 0, map[string]any{"mode": "issuing", "task": tsk}, "ok")
}

type WebsiteHealthItem struct {
	SiteID         string `json:"site_id"`
	Target         string `json:"target"`
	HostPort       int    `json:"host_port,omitempty"`
	Reachable      bool   `json:"reachable"`
	LatencyMs      int64  `json:"latency_ms"`
	Error          string `json:"error,omitempty"`
	ContainerID    string `json:"container_id,omitempty"`
	ContainerName  string `json:"container_name,omitempty"`
	ContainerState string `json:"container_state,omitempty"`
}

func extractTargetHostPort(raw string) (host string, port int) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", 0
	}
	if strings.HasPrefix(s, ":") {
		s = "http://127.0.0.1" + s
	} else if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", 0
	}
	h := u.Hostname()
	if h == "" {
		h = "127.0.0.1"
	}
	pStr := u.Port()
	if pStr == "" {
		if strings.EqualFold(u.Scheme, "https") {
			pStr = "443"
		} else {
			pStr = "80"
		}
	}
	p, err := strconv.Atoi(pStr)
	if err != nil || p <= 0 || p > 65535 {
		return "", 0
	}
	return h, p
}

var rePublishedPort = regexp.MustCompile(`(?:^|[\s,])(?:[0-9a-fA-F.:[\]-]+:)?(\d+)->(\d+)/(?:tcp|udp)|(?:^|[\s,])(\d+):(\d+)/(?:tcp|udp)`)

func parseContainerHostPorts(portsStr string) []int {
	seen := make(map[int]bool)
	var out []int
	for _, m := range rePublishedPort.FindAllStringSubmatch(portsStr, -1) {
		pStr := m[1]
		if pStr == "" {
			pStr = m[3]
		}
		if p, err := strconv.Atoi(pStr); err == nil && p > 0 && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

func (s *Server) handleWebsitesHealth(w http.ResponseWriter, r *http.Request) {
	sites, err := s.wm.List()
	if err != nil {
		auth.WriteJSON(w, 200, 0, []WebsiteHealthItem{}, "ok")
		return
	}
	portToContainer := make(map[int]struct{ id, name, state string })
	if s.dm != nil && s.dm.Available() {
		if cs, cerr := s.dm.ListContainers(); cerr == nil {
			for _, c := range cs {
				for _, hp := range parseContainerHostPorts(c.Ports) {
					if _, exists := portToContainer[hp]; !exists || strings.EqualFold(c.State, "running") {
						portToContainer[hp] = struct{ id, name, state string }{id: c.ID, name: c.Name, state: c.State}
					}
				}
			}
		}
	}

	items := make([]WebsiteHealthItem, 0)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, site := range sites {
		if !site.Enabled || site.SiteType != "reverse_proxy" || strings.TrimSpace(site.ProxyTarget) == "" {
			continue
		}
		h, p := extractTargetHostPort(site.ProxyTarget)
		if p <= 0 {
			continue
		}
		wg.Add(1)
		go func(st website.Site, host string, port int) {
			defer wg.Done()
			it := WebsiteHealthItem{
				SiteID:   st.ID,
				Target:   st.ProxyTarget,
				HostPort: port,
			}
			if host == "127.0.0.1" || host == "localhost" || host == "::1" || host == "0.0.0.0" {
				if c, ok := portToContainer[port]; ok {
					it.ContainerID = c.id
					it.ContainerName = c.name
					it.ContainerState = c.state
				}
			}
			start := time.Now()
			conn, derr := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 800*time.Millisecond)
			if derr != nil {
				it.Reachable = false
				it.Error = derr.Error()
			} else {
				_ = conn.Close()
				it.Reachable = true
				it.LatencyMs = time.Since(start).Milliseconds()
			}
			mu.Lock()
			items = append(items, it)
			mu.Unlock()
		}(site, h, p)
	}
	wg.Wait()
	auth.WriteJSON(w, 200, 0, items, "ok")
}

func (s *Server) handleDiscoverWebsites(w http.ResponseWriter, r *http.Request) {
	items := s.wm.DiscoverExternalConfigs()
	auth.WriteJSON(w, 200, 0, items, "ok")
}

func (s *Server) handleAdoptWebsite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		VhostPath string `json:"vhost_path"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	site, err := s.wm.AdoptExternalConfig(req.VhostPath)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "operation", "local", "websites", "website_adopt", site.VhostPath, s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "")
	auth.WriteJSON(w, 200, 0, site, "ok")
}

func (s *Server) handleToggleCertAutoRenew(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if !regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`).MatchString(id) {
		auth.WriteJSON(w, 400, 40001, nil, "invalid certificate id")
		return
	}
	var req struct {
		AutoRenew bool `json:"auto_renew"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	arInt := 0
	if req.AutoRenew {
		arInt = 1
	}
	res, err := s.st.DB.Exec(`UPDATE certificates SET auto_renew=?, updated_at=? WHERE id=? AND source='acme'`, arInt, time.Now().Unix(), id)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		auth.WriteJSON(w, 404, 40404, nil, "only ACME certificates support auto-renew")
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"id": id, "auto_renew": req.AutoRenew}, "ok")
}

func (s *Server) handleUploadCert(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID      string `json:"id"`
		Domain  string `json:"primary_domain"`
		CertPEM string `json:"cert_pem"`
		KeyPEM  string `json:"key_pem"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	id := strings.TrimSpace(req.ID)
	isUpdate := id != ""
	if id == "" {
		id = newID("crt")
	} else if !regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`).MatchString(id) {
		auth.WriteJSON(w, 400, 40001, nil, "invalid certificate id")
		return
	}
	certDir := filepath.Join(s.st.DataDir, "certs", id)
	meta, err := vault.WriteCertKeyPair(
		filepath.Join(certDir, "fullchain.pem"),
		filepath.Join(certDir, "privkey.pem"),
		[]byte(strings.TrimSpace(req.CertPEM)+"\n"),
		[]byte(strings.TrimSpace(req.KeyPEM)+"\n"),
	)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	dom := strings.TrimSpace(req.Domain)
	if dom == "" {
		if len(meta.DNSNames) > 0 {
			dom = meta.DNSNames[0]
		} else if len(meta.IPAddresses) > 0 {
			dom = meta.IPAddresses[0]
		}
	}
	issuer := meta.Issuer
	if issuer == "" {
		issuer = "Manual PEM"
	}
	keyEnc, _ := s.st.Vault.Encrypt(req.KeyPEM)
	now := time.Now().Unix()
	if isUpdate {
		res, uerr := s.st.DB.Exec(`UPDATE certificates SET primary_domain=COALESCE(NULLIF(?,''),primary_domain), cert_pem=?, key_pem_enc=?, issuer=?, not_before=?, not_after=?, renew_status='active', renew_error='', updated_at=? WHERE id=?`,
			dom, req.CertPEM, keyEnc, issuer, meta.NotBefore, meta.NotAfter, now, id)
		if uerr != nil {
			auth.WriteJSON(w, 400, 40001, nil, uerr.Error())
			return
		}
		if aff, _ := res.RowsAffected(); aff > 0 {
			s.onCertReplaced(id, "manual_upload")
			auth.WriteJSON(w, 200, 0, map[string]string{"id": id}, "ok")
			return
		}
	}
	_, err = s.st.DB.Exec(`INSERT INTO certificates(id, primary_domain, domains_json, source, challenge_type, cert_pem, key_pem_enc, issuer, not_before, not_after, auto_renew, created_at, updated_at)
		VALUES (?, ?, ?, 'upload', 'manual', ?, ?, ?, ?, ?, 0, ?, ?)`,
		id, dom, fmt.Sprintf("[%q]", dom), req.CertPEM, keyEnc, issuer, meta.NotBefore, meta.NotAfter, now, now)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"id": id}, "ok")
}

func (s *Server) handleDeleteCert(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if !regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`).MatchString(id) {
		auth.WriteJSON(w, 400, 40001, nil, "invalid certificate id")
		return
	}
	_, _ = s.st.DB.Exec(`DELETE FROM certificates WHERE id=?`, id)
	_ = os.RemoveAll(filepath.Join(s.st.DataDir, "certs", id))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleIssueCert(w http.ResponseWriter, r *http.Request) {
	var req acme.IssueRequest
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if len(req.Domains) == 0 {
		auth.WriteJSON(w, 400, 40001, nil, "domains required")
		return
	}
	if strings.TrimSpace(req.NodeID) == "" && strings.EqualFold(strings.TrimSpace(req.ChallengeType), "http-01") {
		if xnid := strings.TrimSpace(r.Header.Get("X-Node-ID")); xnid != "" {
			req.NodeID = xnid
		}
	}
	taskNode := strings.TrimSpace(req.NodeID)
	if taskNode == "" {
		taskNode = "local"
	}
	tsk := s.taskMgr.StartAsyncStreamContext(taskNode, "acme_issue", "ACME 申请证书 "+req.Domains[0], func(ctx context.Context, appendLog func(string)) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		res, err := s.acmeSvc.Issue(req, appendLog)
		if err == nil && res.ID != "" && taskNode != "local" {
			s.pushCertToNode(taskNode, res.ID)
		}
		return err
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) pushCertToNode(nodeID, certID string) {
	if s.isAgentMode || nodeID == "" || nodeID == "local" || certID == "" {
		return
	}
	var cPEM, kEnc string
	if s.st.DB.QueryRow(`SELECT cert_pem, key_pem_enc FROM certificates WHERE id=?`, certID).Scan(&cPEM, &kEnc) != nil {
		return
	}
	kPEM, err := s.st.Vault.Decrypt(kEnc)
	if err != nil || cPEM == "" || kPEM == "" {
		return
	}
	payload, _ := json.Marshal(map[string]string{
		"cert_id":  certID,
		"cert_pem": cPEM,
		"key_pem":  kPEM,
	})
	_, _ = s.hub.ForwardWithOptions(context.Background(), nodeID, http.MethodPost, "/api/v1/agent/cert-sync",
		map[string]string{"Content-Type": "application/json"}, payload, 15*time.Second)
}

func (s *Server) handleRenewCert(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tsk := s.taskMgr.StartAsyncStreamContext("local", "acme_renew", "ACME 续签证书 "+id, func(ctx context.Context, appendLog func(string)) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := s.acmeSvc.RenewByID(id, appendLog)
		if err == nil {
			s.onCertReplaced(id, "manual_renew")
		}
		return err
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleWebsiteSSL(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CertID       string `json:"cert_id"`
		HTTPSEnabled bool   `json:"https_enabled"`
		ForceHTTPS   bool   `json:"force_https"`
		HTTP3Enabled *bool  `json:"http3_enabled,omitempty"`
		CertPEM      string `json:"cert_pem,omitempty"`
		KeyPEM       string `json:"key_pem,omitempty"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	nodeID := strings.TrimSpace(r.Header.Get("X-Node-ID"))
	if nodeID != "" && nodeID != "local" {
		if req.CertID != "" {
			var cPEM, kEnc string
			if err := s.st.DB.QueryRow(`SELECT cert_pem, key_pem_enc FROM certificates WHERE id=?`, req.CertID).Scan(&cPEM, &kEnc); err == nil {
				if kPEM, derr := s.st.Vault.Decrypt(kEnc); derr == nil {
					req.CertPEM = cPEM
					req.KeyPEM = kPEM
				}
			}
		}
		payload, _ := json.Marshal(req)
		resp, err := s.hub.ForwardWithOptions(r.Context(), nodeID, http.MethodPost, r.URL.RequestURI(),
			map[string]string{"Content-Type": "application/json"}, payload, 25*time.Second)
		if err != nil {
			auth.WriteJSON(w, http.StatusBadGateway, 50201, nil, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(resp.Status)
		_, _ = w.Write(resp.Body)
		return
	}
	if req.CertID != "" && req.CertPEM != "" && req.KeyPEM != "" && regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`).MatchString(req.CertID) {
		certDir := filepath.Join(s.st.DataDir, "certs", req.CertID)
		if _, err := vault.WriteCertKeyPair(filepath.Join(certDir, "fullchain.pem"), filepath.Join(certDir, "privkey.pem"), []byte(strings.TrimSpace(req.CertPEM)+"\n"), []byte(strings.TrimSpace(req.KeyPEM)+"\n")); err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
	}
	var h3Opts []bool
	if req.HTTP3Enabled != nil {
		h3Opts = []bool{*req.HTTP3Enabled}
	}
	if err := s.wm.BindCert(r.PathValue("id"), req.CertID, req.HTTPSEnabled, req.ForceHTTPS, h3Opts...); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleWebsitePreviewConf(w http.ResponseWriter, r *http.Request) {
	var site website.Site
	if err := decodeBody(r, &site); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	prev, err := s.wm.Preview(site)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, prev, "ok")
}

func (s *Server) handleWebsiteGetConf(w http.ResponseWriter, r *http.Request) {
	siteID := r.PathValue("id")
	vp, conf, ep, ec, inc, err := s.wm.GetConfDetail(siteID)
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, err.Error())
		return
	}
	customized := false
	if sites, lerr := s.wm.List(); lerr == nil {
		for _, it := range sites {
			if it.ID == siteID {
				customized = it.ConfCustomized
				break
			}
		}
	}
	auth.WriteJSON(w, 200, 0, map[string]any{
		"path":              vp,
		"content":           conf,
		"extra_path":        ep,
		"extra_content":     ec,
		"include_directive": inc,
		"conf_customized":   customized,
	}, "ok")
}

func (s *Server) handleWebsiteSaveConf(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Content      string  `json:"content"`
		ExtraContent *string `json:"extra_content"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	p, _ := auth.GetPrincipal(r)
	actor := "admin"
	if p != nil {
		actor = p.Username
	}
	if err := s.wm.SaveConfWithExtra(r.PathValue("id"), req.Content, req.ExtraContent, actor); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleListDNSAccounts(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, name, provider, created_at FROM dns_accounts ORDER BY created_at DESC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	var list []map[string]any
	for rows.Next() {
		var id, nm, pr string
		var ca int64
		if rows.Scan(&id, &nm, &pr, &ca) == nil {
			list = append(list, map[string]any{"id": id, "name": nm, "provider": pr, "created_at": ca})
		}
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleCreateDNSAccount(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		Provider    string `json:"provider"`
		Credentials string `json:"credentials"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	enc, _ := s.st.Vault.Encrypt(req.Credentials)
	now := time.Now().Unix()
	id := newID("dns")
	_, err := s.st.DB.Exec(`INSERT INTO dns_accounts(id, name, provider, credentials_enc, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		id, req.Name, req.Provider, enc, now, now)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"id": id}, "ok")
}

func (s *Server) handleDeleteDNSAccount(w http.ResponseWriter, r *http.Request) {
	_, _ = s.st.DB.Exec(`DELETE FROM dns_accounts WHERE id=?`, r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

