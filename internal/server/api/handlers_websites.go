package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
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

func (s *Server) handleListCerts(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, primary_domain, domains_json, source, challenge_type, COALESCE(NULLIF(issue_node_id,''),'local'), issuer, not_after, auto_renew, renew_status FROM certificates ORDER BY created_at DESC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	var list []map[string]any
	for rows.Next() {
		var id, dom, doms, src, chal, issueNode, iss, rst string
		var notAfter int64
		var ar int
		if rows.Scan(&id, &dom, &doms, &src, &chal, &issueNode, &iss, &notAfter, &ar, &rst) == nil {
			list = append(list, map[string]any{"id": id, "primary_domain": dom, "domains_json": doms, "source": src, "challenge_type": chal, "issue_node_id": issueNode, "issuer": iss, "not_after": notAfter, "auto_renew": ar == 1, "renew_status": rst})
		}
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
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
	if err := s.wm.BindCert(r.PathValue("id"), req.CertID, req.HTTPSEnabled, req.ForceHTTPS); err != nil {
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

