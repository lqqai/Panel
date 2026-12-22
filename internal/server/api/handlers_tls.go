package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"panel/internal/auth"
	"panel/internal/server/monitors"
	"panel/internal/store"
	"panel/internal/vault"
)

var reTLSDomain = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9.-]{0,251}[a-zA-Z0-9])?$`)

func validateTLSTarget(raw string) (string, bool, error) {
	t := strings.TrimSpace(raw)
	if t == "" {
		return "", false, fmt.Errorf("domain or IP is required")
	}
	if strings.HasPrefix(t, "-") || strings.ContainsAny(t, " \t\r\n;|&$`<>\"'\\/") {
		return "", false, fmt.Errorf("invalid target: %q", raw)
	}
	if ip := net.ParseIP(t); ip != nil {
		return ip.String(), true, nil
	}
	if !reTLSDomain.MatchString(t) || !strings.Contains(t, ".") {
		return "", false, fmt.Errorf("invalid domain or IP: %q", raw)
	}
	return strings.ToLower(t), false, nil
}

func (s *Server) currentPanelTLSStatus() map[string]any {
	en, self, fp := s.tlsInfo()
	var meta vault.CertMeta
	if statusFn := s.tlsStatusFunc(); statusFn != nil {
		meta = statusFn()
	} else {
		meta = vault.CertMeta{
			Source:      "disabled",
			SelfSigned:  self,
			Fingerprint: fp,
			DNSNames:    []string{},
			IPAddresses: []string{},
		}
		if en {
			acmeCrt := filepath.Join(s.st.DataDir, "panel-acme.crt")
			tlsCrt := filepath.Join(s.st.DataDir, "panel-tls.crt")
			if m, err := vault.InspectCertFile(acmeCrt); err == nil {
				meta = m
				meta.Source = "acme"
				meta.SelfSigned = false
			} else if m, err := vault.InspectCertFile(tlsCrt); err == nil {
				meta = m
				meta.Source = "self_signed"
				meta.SelfSigned = true
			}
		}
	}

	acmeCrt := filepath.Join(s.st.DataDir, "panel-acme.crt")
	acmeKey := filepath.Join(s.st.DataDir, "panel-acme.key")
	_, cErr := os.Stat(acmeCrt)
	_, kErr := os.Stat(acmeKey)
	hasACMEFile := cErr == nil && kErr == nil

	timerActive := false
	if runtime.GOOS == "linux" {
		if err := exec.Command("systemctl", "is-active", "--quiet", "panel-acme-renew.timer").Run(); err == nil {
			timerActive = true
		}
	}

	boundID := strings.TrimSpace(s.st.GetSetting("panel_https_cert_id"))
	boundAutoRenew := false
	if boundID != "" {
		var ar int
		if s.st.DB.QueryRow(`SELECT auto_renew FROM certificates WHERE id=?`, boundID).Scan(&ar) == nil && ar == 1 {
			boundAutoRenew = true
		}
	}

	source := meta.Source
	if boundID != "" && source == "acme" {
		source = "custom_db"
	}

	return map[string]any{
		"tls_enabled":             en,
		"source":                  source,
		"self_signed":             meta.SelfSigned,
		"fingerprint":             meta.Fingerprint,
		"subject":                 meta.Subject,
		"issuer":                  meta.Issuer,
		"dns_names":               meta.DNSNames,
		"ip_addresses":            meta.IPAddresses,
		"not_before":              meta.NotBefore,
		"not_after":               meta.NotAfter,
		"days_left":               meta.DaysLeft,
		"has_acme_file":           hasACMEFile,
		"acme_renew_timer_active": timerActive,
		"auto_renew_enabled":      timerActive || boundAutoRenew,
		"panel_https_cert_id":     boundID,
	}
}

// SyncPanelCertFromDB writes a stored DB certificate/key pair into DataDir/panel-acme.{crt,key} for HotReloadCert.
func SyncPanelCertFromDB(st *store.Store, certID string) error {
	id := strings.TrimSpace(certID)
	if id == "" || st == nil {
		return nil
	}
	var cPEM, kEnc string
	if err := st.DB.QueryRow(`SELECT cert_pem, key_pem_enc FROM certificates WHERE id=?`, id).Scan(&cPEM, &kEnc); err != nil {
		return fmt.Errorf("certificate %s not found: %w", id, err)
	}
	kPEM, err := st.Vault.Decrypt(kEnc)
	if err != nil {
		return fmt.Errorf("decrypt certificate key: %w", err)
	}
	acmeCrt := filepath.Join(st.DataDir, "panel-acme.crt")
	acmeKey := filepath.Join(st.DataDir, "panel-acme.key")
	_, err = vault.WriteCertKeyPair(acmeCrt, acmeKey, []byte(strings.TrimSpace(cPEM)+"\n"), []byte(strings.TrimSpace(kPEM)+"\n"))
	return err
}

func (s *Server) onCertReplaced(certID, reason string) {
	dom := certID
	if certID != "" {
		var d string
		if s.st.DB.QueryRow(`SELECT primary_domain FROM certificates WHERE id=?`, certID).Scan(&d) == nil && d != "" {
			dom = d
		}
	}
	_, _ = s.wm.Reload()
	if certID != "" && certID == strings.TrimSpace(s.st.GetSetting("panel_https_cert_id")) {
		if err := SyncPanelCertFromDB(s.st, certID); err == nil {
			s.reloadTLS()
		}
	}
	// Push updated cert PEM/key to bound/configured sync target online remote nodes
	if certID != "" {
		var cPEM, kEnc, syncJSON string
		if s.st.DB.QueryRow(`SELECT cert_pem, key_pem_enc, COALESCE(sync_nodes_json,'[]') FROM certificates WHERE id=?`, certID).Scan(&cPEM, &kEnc, &syncJSON) == nil {
			if kPEM, derr := s.st.Vault.Decrypt(kEnc); derr == nil && cPEM != "" && kPEM != "" {
				var syncTargets []string
				_ = json.Unmarshal([]byte(syncJSON), &syncTargets)
				allowAll := len(syncTargets) == 0 // preserve existing behavior for certs without explicit filter
				allowMap := make(map[string]bool, len(syncTargets))
				for _, t := range syncTargets {
					if t == "*" {
						allowAll = true
						break
					}
					allowMap[t] = true
				}
				if nodes, nerr := s.hub.ListNodes(); nerr == nil {
					payload, _ := json.Marshal(map[string]string{
						"cert_id":  certID,
						"cert_pem": cPEM,
						"key_pem":  kPEM,
					})
					for _, n := range nodes {
						if !n.IsLocal && n.Status == "online" && (allowAll || allowMap[n.ID]) {
							_, _ = s.hub.ForwardWithOptions(context.Background(), n.ID, http.MethodPost, "/api/v1/agent/cert-sync",
								map[string]string{"Content-Type": "application/json"}, payload, 15*time.Second)
						}
					}
				}
			}
		}
	}
	s.notifySvc.Broadcast("cert", "[Panel] 证书已自动续期替换: "+dom, fmt.Sprintf("证书 %s (%s) 已更新替换并重新加载生效（原因: %s）。", dom, certID, reason))
	s.st.WriteAudit("system", "acme", "operation", "local", "certs", "cert_replaced", dom, "127.0.0.1", "acme", 200, 0, fmt.Sprintf(`{"cert_id":%q,"reason":%q}`, certID, reason))
}

// NotifyTLSReplaced records and broadcasts when HotReloadCert switches the active panel TLS leaf certificate.
func (s *Server) NotifyTLSReplaced(fp string, selfSigned bool) {
	shortFP := fp
	if len(shortFP) > 16 {
		shortFP = shortFP[:16]
	}
	kind := "ACME/自定义证书"
	if selfSigned {
		kind = "自签名兜底证书"
	}
	s.notifySvc.Broadcast("cert", "[Panel] 面板 HTTPS 证书已热替换", fmt.Sprintf("面板 :18888/:19999 已自动热加载 %s (SHA-256: %s...)", kind, shortFP))
	s.st.WriteAudit("system", "tls", "security", "local", "settings", "tls_hot_reload", shortFP, "127.0.0.1", "hot-reload", 200, 0, fmt.Sprintf(`{"self_signed":%v,"fingerprint":%q}`, selfSigned, fp))
}

func (s *Server) handleAgentCertSync(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CertID  string `json:"cert_id"`
		CertPEM string `json:"cert_pem"`
		KeyPEM  string `json:"key_pem"`
	}
	if err := decodeBody(r, &req); err != nil || !regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`).MatchString(req.CertID) {
		auth.WriteJSON(w, 400, 40001, nil, "invalid cert_id")
		return
	}
	certDir := filepath.Join(s.st.DataDir, "certs", req.CertID)
	crtPath := filepath.Join(certDir, "fullchain.pem")
	keyPath := filepath.Join(certDir, "privkey.pem")
	wantCrt := strings.TrimSpace(req.CertPEM) + "\n"
	wantKey := strings.TrimSpace(req.KeyPEM) + "\n"
	if curCrt, e1 := os.ReadFile(crtPath); e1 == nil {
		if curKey, e2 := os.ReadFile(keyPath); e2 == nil {
			if string(curCrt) == wantCrt && string(curKey) == wantKey {
				auth.WriteJSON(w, 200, 0, map[string]bool{"changed": false}, "ok")
				return
			}
		}
	}
	if _, err := vault.WriteCertKeyPair(crtPath, keyPath, []byte(wantCrt), []byte(wantKey)); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	_, _ = s.wm.Reload()
	auth.WriteJSON(w, 200, 0, map[string]bool{"changed": true}, "ok")
}

// syncNodeCerts pushes all certificates bound by websites on a reconnecting remote node.
func (s *Server) syncNodeCerts(nodeID string) {
	if s.isAgentMode || nodeID == "" || nodeID == "local" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	resp, err := s.hub.ForwardWithOptions(ctx, nodeID, http.MethodGet, "/api/v1/websites", nil, nil, 15*time.Second)
	if err != nil || resp.Status >= 400 {
		return
	}
	var env struct {
		Data struct {
			Items []struct {
				CertID string `json:"cert_id"`
			} `json:"items"`
		} `json:"data"`
	}
	if json.Unmarshal(resp.Body, &env) != nil {
		return
	}
	seen := make(map[string]bool)
	var certIDs []string
	for _, it := range env.Data.Items {
		cid := strings.TrimSpace(it.CertID)
		if cid != "" && !seen[cid] {
			seen[cid] = true
			certIDs = append(certIDs, cid)
		}
	}
	// Also include certs explicitly configured to sync to this node or "*"
	if crows, cerr := s.st.DB.Query(`SELECT id, COALESCE(sync_nodes_json,'[]') FROM certificates`); cerr == nil {
		for crows.Next() {
			var cid, sj string
			if crows.Scan(&cid, &sj) == nil && cid != "" && !seen[cid] {
				var targets []string
				if json.Unmarshal([]byte(sj), &targets) == nil {
					for _, t := range targets {
						if t == "*" || t == nodeID {
							seen[cid] = true
							certIDs = append(certIDs, cid)
							break
						}
					}
				}
			}
		}
		_ = crows.Close()
	}
	if len(certIDs) == 0 {
		return
	}
	type certPair struct{ id, crt, keyEnc string }
	var pairs []certPair
	for _, cid := range certIDs {
		var cp certPair
		cp.id = cid
		if s.st.DB.QueryRow(`SELECT cert_pem, key_pem_enc FROM certificates WHERE id=?`, cid).Scan(&cp.crt, &cp.keyEnc) == nil && cp.crt != "" {
			pairs = append(pairs, cp)
		}
	}
	for _, cp := range pairs {
		kPEM, derr := s.st.Vault.Decrypt(cp.keyEnc)
		if derr != nil || kPEM == "" {
			continue
		}
		payload, _ := json.Marshal(map[string]string{
			"cert_id":  cp.id,
			"cert_pem": cp.crt,
			"key_pem":  kPEM,
		})
		_, _ = s.hub.ForwardWithOptions(context.Background(), nodeID, http.MethodPost, "/api/v1/agent/cert-sync",
			map[string]string{"Content-Type": "application/json"}, payload, 15*time.Second)
	}
}

var reACMEToken = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

func (s *Server) handleAgentACMEChallengeWrite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token   string `json:"token"`
		Content string `json:"content"`
	}
	if err := decodeBody(r, &req); err != nil || !reACMEToken.MatchString(req.Token) || strings.TrimSpace(req.Content) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "invalid acme challenge token or content")
		return
	}
	dir := filepath.Join(s.acmeSvc.WebrootDir(), ".well-known", "acme-challenge")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	if err := os.WriteFile(filepath.Join(dir, req.Token), []byte(req.Content), 0o644); err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"token": req.Token}, "ok")
}

func (s *Server) handleAgentACMEChallengeDelete(w http.ResponseWriter, r *http.Request) {
	tok := strings.TrimSpace(r.PathValue("token"))
	if !reACMEToken.MatchString(tok) {
		auth.WriteJSON(w, 400, 40001, nil, "invalid token")
		return
	}
	_ = os.Remove(filepath.Join(s.acmeSvc.WebrootDir(), ".well-known", "acme-challenge", tok))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleAgentMonitorProbe(w http.ResponseWriter, r *http.Request) {
	var m monitors.UptimeMonitor
	if err := decodeBody(r, &m); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	latMs, statusCode, certDays, perr := monitors.ProbeTarget(s.st, m)
	errMsg := ""
	if perr != nil {
		errMsg = perr.Error()
	}
	auth.WriteJSON(w, 200, 0, map[string]any{
		"latency_ms":  latMs,
		"status_code": statusCode,
		"cert_days":   certDays,
		"error":       errMsg,
	}, "ok")
}

func (s *Server) handleGetPanelTLS(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	auth.WriteJSON(w, 200, 0, s.currentPanelTLSStatus(), "ok")
}

func (s *Server) handleUploadPanelTLS(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var req struct {
		CertPEM string `json:"cert_pem"`
		KeyPEM  string `json:"key_pem"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	certPEM := strings.TrimSpace(req.CertPEM)
	keyPEM := strings.TrimSpace(req.KeyPEM)
	if certPEM == "" || keyPEM == "" {
		auth.WriteJSON(w, 400, 40001, nil, "cert_pem and key_pem are required")
		return
	}
	acmeCrt := filepath.Join(s.st.DataDir, "panel-acme.crt")
	acmeKey := filepath.Join(s.st.DataDir, "panel-acme.key")
	if _, err := vault.WriteCertKeyPair(acmeCrt, acmeKey, []byte(certPEM+"\n"), []byte(keyPEM+"\n")); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	_ = s.st.SetSetting("panel_https_cert_id", "", false)
	s.reloadTLS()
	auth.WriteJSON(w, 200, 0, s.currentPanelTLSStatus(), "ok")
}

func (s *Server) handleDeletePanelTLSCustom(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if !auth.RequireConfirm(w, r) {
		return
	}
	if runtime.GOOS == "linux" {
		_ = exec.Command("systemctl", "disable", "--now", "panel-acme-renew.timer").Run()
	}
	_ = os.Remove(filepath.Join(s.st.DataDir, "panel-acme.crt"))
	_ = os.Remove(filepath.Join(s.st.DataDir, "panel-acme.key"))
	_ = s.st.SetSetting("panel_https_cert_id", "", false)
	s.reloadTLS()
	auth.WriteJSON(w, 200, 0, s.currentPanelTLSStatus(), "ok")
}

func resolveACMEHomeDir() string {
	if h := strings.TrimSpace(os.Getenv("HOME")); h != "" && filepath.IsAbs(h) {
		return filepath.Clean(h)
	}
	if u, err := user.Current(); err == nil {
		if h := strings.TrimSpace(u.HomeDir); h != "" && filepath.IsAbs(h) {
			return filepath.Clean(h)
		}
	}
	if runtime.GOOS == "linux" && os.Geteuid() == 0 {
		return "/root"
	}
	if h, err := os.UserHomeDir(); err == nil {
		if h = strings.TrimSpace(h); h != "" && filepath.IsAbs(h) {
			return filepath.Clean(h)
		}
	}
	return "/root"
}

func buildACMEEnv(base []string, homeDir, acmeHome string) []string {
	out := make([]string, 0, len(base)+3)
	for _, entry := range base {
		if strings.HasPrefix(entry, "HOME=") ||
			strings.HasPrefix(entry, "LE_WORKING_DIR=") ||
			strings.HasPrefix(entry, "LE_CONFIG_HOME=") {
			continue
		}
		out = append(out, entry)
	}
	return append(out, "HOME="+homeDir, "LE_WORKING_DIR="+acmeHome, "LE_CONFIG_HOME="+acmeHome)
}

func newACMECmd(ctx context.Context, homeDir, acmeHome, shellCmd string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", shellCmd)
	cmd.Env = buildACMEEnv(os.Environ(), homeDir, acmeHome)
	return cmd
}

func buildACMEInstallCmd(installerPath, acmeHome, email string) string {
	args := []string{
		"sh", shellQuoteSingle(installerPath),
		"--install-online", "--nocron",
		"--home", shellQuoteSingle(acmeHome),
	}
	if email != "" {
		args = append(args, "--accountemail", shellQuoteSingle(email))
	}
	return fmt.Sprintf(
		"curl -fsSL https://raw.githubusercontent.com/acmesh-official/acme.sh/master/acme.sh -o %s && %s",
		shellQuoteSingle(installerPath),
		strings.Join(args, " "),
	)
}

func buildACMEIssueCmd(acmeBin, acmeHome, target, mode, webroot string, isIP, force bool) string {
	parts := []string{
		shellQuoteSingle(acmeBin),
		"--issue",
		"--home", shellQuoteSingle(acmeHome),
		"--server", "letsencrypt",
		"--keylength", "ec-384",
		"-d", shellQuoteSingle(target),
	}
	if isIP {
		parts = append(parts, "--certificate-profile", "shortlived", "--days", "3")
	}
	if force {
		parts = append(parts, "--force")
	}
	if mode == "standalone" {
		parts = append(parts, "--standalone")
	} else {
		parts = append(parts, "-w", shellQuoteSingle(webroot))
	}
	return strings.Join(parts, " ")
}

func buildACMEInstallCertCmd(acmeBin, acmeHome, target, acmeCrt, acmeKey string) string {
	reloadCmd := "chmod 600 " + shellQuoteSingle(acmeKey)
	return fmt.Sprintf("%s --install-cert --home %s --ecc -d %s --fullchain-file %s --key-file %s --reloadcmd %s",
		shellQuoteSingle(acmeBin), shellQuoteSingle(acmeHome), shellQuoteSingle(target),
		shellQuoteSingle(acmeCrt), shellQuoteSingle(acmeKey), shellQuoteSingle(reloadCmd))
}

func buildACMERenewCmd(acmeBin, acmeHome string, force bool) string {
	forceArg := ""
	if force {
		forceArg = " --force"
	}
	return fmt.Sprintf("%s --cron --home %s%s", shellQuoteSingle(acmeBin), shellQuoteSingle(acmeHome), forceArg)
}

func buildACMERenewServiceUnit(homeDir, acmeBin, acmeHome, acmeKey string) string {
	return fmt.Sprintf(
		"[Unit]\nDescription=Renew Panel ACME TLS Certificate\nAfter=network-online.target\nWants=network-online.target\n\n[Service]\nType=oneshot\nEnvironment=HOME=%s\nEnvironment=LE_WORKING_DIR=%s\nSuccessExitStatus=0 2\nExecStart=%s --cron --home %s\nExecStartPost=-/bin/chmod 600 %s\n",
		homeDir, acmeHome, acmeBin, acmeHome, shellQuoteSingle(acmeKey),
	)
}

func (s *Server) handleIssuePanelTLS(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var req struct {
		Target  string `json:"target"`
		Mode    string `json:"mode"` // webroot | standalone | renew
		Webroot string `json:"webroot"`
		Email   string `json:"email"`
		Force   bool   `json:"force"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "webroot"
	}
	if mode != "webroot" && mode != "standalone" && mode != "renew" {
		auth.WriteJSON(w, 400, 40001, nil, "mode must be webroot, standalone, or renew")
		return
	}

	var target string
	var isIP bool
	if mode != "renew" {
		var verr error
		target, isIP, verr = validateTLSTarget(req.Target)
		if verr != nil {
			auth.WriteJSON(w, 400, 40001, nil, verr.Error())
			return
		}
	}

	webroot := strings.TrimSpace(req.Webroot)
	if webroot == "" {
		webroot = "/usr/share/nginx/html"
	}
	if !strings.HasPrefix(webroot, "/") || strings.ContainsAny(webroot, "\t\r\n;|&$`<>\"'\\") {
		auth.WriteJSON(w, 400, 40001, nil, "invalid webroot path")
		return
	}
	webroot = path.Clean(webroot)

	email := strings.TrimSpace(req.Email)
	if email != "" && (strings.ContainsAny(email, " \t\r\n;|&$`<>\"'\\/") || !strings.Contains(email, "@")) {
		auth.WriteJSON(w, 400, 40001, nil, "invalid email")
		return
	}

	title := "面板 HTTPS 证书续期"
	if mode != "renew" {
		title = "签发面板 HTTPS 证书: " + target
	}
	dataDir := s.st.DataDir
	acmeCrt := filepath.Join(dataDir, "panel-acme.crt")
	acmeKey := filepath.Join(dataDir, "panel-acme.key")

	tsk := s.taskMgr.StartAsyncStreamContext("local", "panel_tls", title, func(ctx context.Context, appendLog func(string)) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if runtime.GOOS != "linux" {
			return fmt.Errorf("ACME issuance via acme.sh requires Linux production host")
		}
		homeDir := resolveACMEHomeDir()
		acmeHome := filepath.Join(homeDir, ".acme.sh")
		acmeBin := filepath.Join(acmeHome, "acme.sh")
		if mode == "renew" {
			if _, statErr := os.Stat(acmeBin); statErr != nil {
				return fmt.Errorf("acme.sh not found at %s (issue a certificate first): %w", acmeBin, statErr)
			}
			appendLog("[tls] Running acme.sh --cron renewal check ...\n")
			cmd := newACMECmd(ctx, homeDir, acmeHome, buildACMERenewCmd(acmeBin, acmeHome, req.Force))
			out, err := cmd.CombinedOutput()
			appendLog(string(out) + "\n")
			if err != nil {
				var ee *exec.ExitError
				if errors.As(err, &ee) && ee.ExitCode() == 2 {
					appendLog("[tls] Certificate not due for renewal yet (exit code 2).\n")
				} else {
					return fmt.Errorf("renew failed: %w", err)
				}
			}
			_ = os.Chmod(acmeKey, 0o600)
			if _, statErr := os.Stat(acmeCrt); statErr == nil {
				_ = s.st.SetSetting("panel_https_cert_id", "", false)
			}
			fp, self := s.reloadTLS()
			appendLog(fmt.Sprintf("[tls] Hot-reloaded TLS cert (self_signed=%v, fp=%s)\n", self, fp))
			return nil
		}

		if _, err := os.Stat(acmeBin); err != nil {
			appendLog("[tls] Installing acme.sh to " + acmeHome + " ...\n")
			tmpDir, terr := os.MkdirTemp("", "panel-acme-install-*")
			if terr != nil {
				return fmt.Errorf("create temp dir for acme.sh install: %w", terr)
			}
			defer os.RemoveAll(tmpDir)
			installerPath := filepath.Join(tmpDir, "acme.sh")
			instCmd := newACMECmd(ctx, homeDir, acmeHome, buildACMEInstallCmd(installerPath, acmeHome, email))
			instCmd.Dir = tmpDir
			out, ierr := instCmd.CombinedOutput()
			appendLog(string(out) + "\n")
			if ierr != nil {
				return fmt.Errorf("install acme.sh: %w", ierr)
			}
			if _, serr := os.Stat(acmeBin); serr != nil {
				return fmt.Errorf("acme.sh installed but binary not found at %s: %w", acmeBin, serr)
			}
		}

		if mode != "standalone" {
			if err := os.MkdirAll(webroot, 0o755); err != nil {
				return err
			}
		}
		appendLog("[tls] Requesting Let's Encrypt certificate...\n")
		out, err := newACMECmd(ctx, homeDir, acmeHome, buildACMEIssueCmd(acmeBin, acmeHome, target, mode, webroot, isIP, req.Force)).CombinedOutput()
		appendLog(string(out) + "\n")
		if err != nil {
			return fmt.Errorf("acme.sh --issue failed: %w", err)
		}

		appendLog("[tls] Installing cert to " + acmeCrt + " ...\n")
		iout, ierr := newACMECmd(ctx, homeDir, acmeHome, buildACMEInstallCertCmd(acmeBin, acmeHome, target, acmeCrt, acmeKey)).CombinedOutput()
		appendLog(string(iout) + "\n")
		if ierr != nil {
			return fmt.Errorf("acme.sh --install-cert failed: %w", ierr)
		}
		_ = os.Chmod(acmeKey, 0o600)

		svcContent := buildACMERenewServiceUnit(homeDir, acmeBin, acmeHome, acmeKey)
		timerContent := "[Unit]\nDescription=Periodic Panel ACME Certificate Renewal\n\n[Timer]\nOnBootSec=10min\nOnUnitActiveSec=12h\nPersistent=true\n\n[Install]\nWantedBy=timers.target\n"
		_ = os.WriteFile("/etc/systemd/system/panel-acme-renew.service", []byte(svcContent), 0o644)
		_ = os.WriteFile("/etc/systemd/system/panel-acme-renew.timer", []byte(timerContent), 0o644)
		_ = exec.Command("systemctl", "daemon-reload").Run()
		_ = exec.Command("systemctl", "enable", "--now", "panel-acme-renew.timer").Run()

		_ = s.st.SetSetting("panel_https_cert_id", "", false)
		fp, self := s.reloadTLS()
		appendLog(fmt.Sprintf("[tls] Active TLS hot-reloaded (self_signed=%v, sha256=%s)\n", self, fp))
		return nil
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}
