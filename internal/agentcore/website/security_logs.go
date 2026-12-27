package website

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"panel/internal/agentcore/waf"
	"panel/internal/store"
)

type SiteSecurityConfig struct {
	BasicAuthEnabled bool     `json:"basic_auth_enabled"`
	BasicAuthUser    string   `json:"basic_auth_user"`
	BasicAuthPass    string   `json:"basic_auth_pass,omitempty"`
	BasicAuthHasPass bool     `json:"basic_auth_has_pass,omitempty"`
	IPMode           string   `json:"ip_mode"` // off | allow | deny
	IPList           []string `json:"ip_list"`
	RedirectEnabled  bool     `json:"redirect_enabled"`
	RedirectTarget   string   `json:"redirect_target"`
	RedirectCode     int      `json:"redirect_code"` // 301 | 302
	RedirectKeepURI  bool     `json:"redirect_keep_uri"`
	HotlinkEnabled   bool     `json:"hotlink_enabled"`
	HotlinkDomains   []string `json:"hotlink_domains"`
	CacheEnabled     bool     `json:"cache_enabled"`
	ZeroTrustEnabled bool     `json:"zero_trust_enabled,omitempty"`
	// WAF carries rate limiting / geo rules (see internal/agentcore/waf). nil on input means "keep the stored value".
	WAF *waf.SiteConfig `json:"waf,omitempty"`
}

func safeNginxToken(s string) bool {
	return !strings.ContainsAny(s, ";{}\r\n\"'")
}

func ValidateSecurityConfig(cfg *SiteSecurityConfig) error {
	if cfg.IPMode == "" {
		cfg.IPMode = "off"
	}
	switch cfg.IPMode {
	case "off", "allow", "deny":
	default:
		return errors.New("invalid ip_mode (expected off|allow|deny)")
	}
	var cleanIPs []string
	for _, raw := range cfg.IPList {
		ip := strings.TrimSpace(raw)
		if ip == "" {
			continue
		}
		norm, nerr := waf.NormalizeEntry(ip)
		if nerr != nil {
			return nerr
		}
		cleanIPs = append(cleanIPs, norm)
	}
	cfg.IPList = cleanIPs
	if cfg.WAF != nil {
		if err := cfg.WAF.Validate(); err != nil {
			return err
		}
	}

	if cfg.BasicAuthEnabled {
		cfg.BasicAuthUser = strings.TrimSpace(cfg.BasicAuthUser)
		if cfg.BasicAuthUser == "" || !safeNginxToken(cfg.BasicAuthUser) || strings.ContainsAny(cfg.BasicAuthUser, ": \t") {
			return errors.New("invalid basic_auth_user")
		}
	}

	if cfg.RedirectEnabled {
		cfg.RedirectTarget = strings.TrimSpace(cfg.RedirectTarget)
		if cfg.RedirectTarget == "" || !safeNginxToken(cfg.RedirectTarget) || (!strings.HasPrefix(cfg.RedirectTarget, "http://") && !strings.HasPrefix(cfg.RedirectTarget, "https://")) {
			return errors.New("redirect_target must start with http:// or https://")
		}
		if cfg.RedirectCode != 301 && cfg.RedirectCode != 302 {
			cfg.RedirectCode = 301
		}
	}

	var cleanHot []string
	for _, raw := range cfg.HotlinkDomains {
		d := strings.TrimSpace(raw)
		if d == "" {
			continue
		}
		if !safeNginxToken(d) || strings.ContainsAny(d, " \t") {
			return fmt.Errorf("invalid hotlink domain %q", d)
		}
		cleanHot = append(cleanHot, d)
	}
	cfg.HotlinkDomains = cleanHot
	return nil
}

func decodeSiteSecurity(st *store.Store, raw string, maskPass bool) SiteSecurityConfig {
	defWAF := waf.DefaultSiteConfig()
	cfg := SiteSecurityConfig{IPMode: "off", RedirectCode: 301, RedirectKeepURI: true, WAF: &defWAF}
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	if cfg.IPMode == "" {
		cfg.IPMode = "off"
	}
	if cfg.IPList == nil {
		cfg.IPList = []string{}
	}
	if cfg.HotlinkDomains == nil {
		cfg.HotlinkDomains = []string{}
	}
	if cfg.BasicAuthPass != "" {
		cfg.BasicAuthHasPass = true
		if maskPass {
			cfg.BasicAuthPass = ""
		} else if st != nil && strings.HasPrefix(cfg.BasicAuthPass, "enc:") {
			if dec, err := st.Vault.Decrypt(cfg.BasicAuthPass); err == nil {
				cfg.BasicAuthPass = dec
			}
		}
	}
	return cfg
}

func (m *Manager) LoadSiteSecurity(siteID string) SiteSecurityConfig {
	var raw string
	_ = m.st.DB.QueryRow(`SELECT COALESCE(security_json,'{}') FROM websites WHERE id=?`, siteID).Scan(&raw)
	return decodeSiteSecurity(m.st, raw, false)
}

func (m *Manager) htpasswdFilePath(siteID string) string {
	if !isMockWebMode() {
		return filepath.Join("/etc/nginx/panel-htpasswd", siteID)
	}
	return filepath.Join(m.st.DataDir, "nginx", "htpasswd", siteID)
}

func (m *Manager) SaveSiteSecurity(siteID string, cfg SiteSecurityConfig) (SiteSecurityConfig, error) {
	if err := ValidateSecurityConfig(&cfg); err != nil {
		return cfg, err
	}
	prev := m.LoadSiteSecurity(siteID)
	if cfg.WAF == nil {
		cfg.WAF = prev.WAF
	}
	if cfg.BasicAuthEnabled && strings.TrimSpace(cfg.BasicAuthPass) == "" {
		if prev.BasicAuthPass != "" {
			cfg.BasicAuthPass = prev.BasicAuthPass
		} else {
			return cfg, errors.New("basic_auth_pass required when enabling Basic Auth")
		}
	}

	var s Site
	var domJSON, vp, optJSON string
	var ws, https, fhttps, h3, en int
	err := m.st.DB.QueryRow(`SELECT id, node_id, name, domains_json, engine, site_type, root_dir, proxy_target, websocket_enabled, COALESCE(cert_id,''), https_enabled, force_https, COALESCE(http3_enabled,0), vhost_path, COALESCE(extra_conf,''), COALESCE(extra_conf_path,''), COALESCE(options_json,'{}'), enabled FROM websites WHERE id=?`, siteID).
		Scan(&s.ID, &s.NodeID, &s.Name, &domJSON, &s.Engine, &s.SiteType, &s.RootDir, &s.ProxyTarget, &ws, &s.CertID, &https, &fhttps, &h3, &vp, &s.ExtraConf, &s.ExtraConfPath, &optJSON, &en)
	if err != nil {
		return cfg, err
	}
	_ = json.Unmarshal([]byte(domJSON), &s.Domains)
	s.WebsocketEnabled = ws == 1
	s.HTTPSEnabled = https == 1
	s.ForceHTTPS = fhttps == 1
	s.HTTP3Enabled = h3 == 1
	s.Enabled = en == 1
	s.Security = cfg
	s.Options = decodeSiteOptions(optJSON)

	// Write htpasswd if Basic Auth enabled (bcrypt $2y$ / $2a$ readable by nginx workers)
	if cfg.BasicAuthEnabled {
		htPath := m.htpasswdFilePath(siteID)
		_ = os.MkdirAll(filepath.Dir(htPath), 0o755)
		hash, herr := bcrypt.GenerateFromPassword([]byte(cfg.BasicAuthPass), bcrypt.DefaultCost)
		if herr != nil {
			return cfg, herr
		}
		line := fmt.Sprintf("%s:%s\n", cfg.BasicAuthUser, string(hash))
		if err := os.WriteFile(htPath, []byte(line), 0o644); err != nil {
			return cfg, err
		}
	}

	// Encrypt password before storing
	toStore := cfg
	if toStore.BasicAuthPass != "" && m.st != nil {
		if enc, eerr := m.st.Vault.Encrypt(toStore.BasicAuthPass); eerr == nil {
			toStore.BasicAuthPass = enc
		}
	}
	secBytes, _ := json.Marshal(toStore)

	cp, kp := m.CertPaths(s.CertID)
	activeExtraPath := ""
	if strings.TrimSpace(s.ExtraConf) != "" && s.ExtraConfPath != "" {
		activeExtraPath = s.ExtraConfPath
	}
	conf := m.renderVhostWithSecurity(s, cp, kp, activeExtraPath)
	targetVP := vp
	if !s.Enabled {
		targetVP = vp + ".disabled"
	}
	restoreWAF, werr := m.PrepareSiteWAF(siteID, cfg.WAFConfig())
	if werr != nil {
		return cfg, werr
	}
	prevConf, _ := os.ReadFile(targetVP)
	if len(prevConf) > 0 {
		m.snapshotConfigFile(targetVP, string(prevConf), "admin")
	}
	if err := os.WriteFile(targetVP, []byte(conf), 0o644); err != nil {
		restoreWAF()
		return cfg, err
	}
	if s.Enabled {
		if out, err := m.Test(); err != nil {
			_ = os.WriteFile(targetVP, prevConf, 0o644)
			restoreWAF()
			return cfg, fmt.Errorf("nginx -t failed: %s (%w)", out, err)
		}
	}
	_, _ = m.st.DB.Exec(`UPDATE websites SET security_json=?, custom_conf=?, updated_at=? WHERE id=?`,
		string(secBytes), conf, time.Now().Unix(), siteID)
	if s.Enabled {
		_, _ = m.Reload()
	}

	cfg.BasicAuthHasPass = cfg.BasicAuthPass != ""
	cfg.BasicAuthPass = ""
	return cfg, nil
}

func (m *Manager) siteLogPaths(siteName string) (accessPath, errorPath string) {
	safe := strings.NewReplacer("/", "_", "\\", "_", "..", "_").Replace(strings.TrimSpace(siteName))
	if safe == "" {
		safe = "default"
	}
	var logDir string
	if !isMockWebMode() {
		logDir = "/var/log/panel-sites"
	} else {
		logDir = filepath.Join(m.st.DataDir, "nginx", "logs")
	}
	_ = os.MkdirAll(logDir, 0o755)
	return filepath.Join(logDir, safe+".access.log"), filepath.Join(logDir, safe+".error.log")
}

func (m *Manager) renderVhostWithSecurity(s Site, certPath, keyPath, extraPath string) string {
	_ = normalizeOptions(&s.Options)
	listenPort := s.Options.ListenPort
	enableIPv6 := boolOrDefault(s.Options.EnableIPv6, true)
	enableGzip := boolOrDefault(s.Options.EnableGzip, true)
	secHeaders := boolOrDefault(s.Options.SecurityHeaders, true)
	timeoutSec := s.Options.ProxyTimeoutSec
	bodySize := s.Options.ClientMaxBodySize

	serverNames := strings.Join(s.Domains, " ")
	accLog, errLog := m.siteLogPaths(s.Name)
	logLines := fmt.Sprintf("    access_log %s;\n    error_log %s;\n", filepath.ToSlash(accLog), filepath.ToSlash(errLog))

	var baseDirectives strings.Builder
	baseDirectives.WriteString("    server_tokens off;\n")
	baseDirectives.WriteString(fmt.Sprintf("    client_max_body_size %s;\n", bodySize))
	if secHeaders {
		baseDirectives.WriteString("    add_header X-Content-Type-Options \"nosniff\" always;\n")
		baseDirectives.WriteString("    add_header X-Frame-Options \"SAMEORIGIN\" always;\n")
		baseDirectives.WriteString("    add_header Referrer-Policy \"strict-origin-when-cross-origin\" always;\n")
	}
	if enableGzip {
		baseDirectives.WriteString("    gzip on;\n")
		baseDirectives.WriteString("    gzip_vary on;\n")
		baseDirectives.WriteString("    gzip_min_length 1024;\n")
		baseDirectives.WriteString("    gzip_types text/plain text/css application/json application/javascript text/xml application/xml application/xml+rss text/javascript image/svg+xml;\n")
	}

	var secLines strings.Builder
	sec := s.Security
	secLines.WriteString(waf.RenderServer(s.ID, sec.WAFConfig(), waf.RenderedGlobal(m.st)))
	if sec.IPMode == "allow" && len(sec.IPList) > 0 {
		for _, ip := range sec.IPList {
			secLines.WriteString("    allow " + ip + ";\n")
		}
		secLines.WriteString("    deny all;\n")
	} else if sec.IPMode == "deny" && len(sec.IPList) > 0 {
		for _, ip := range sec.IPList {
			secLines.WriteString("    deny " + ip + ";\n")
		}
	}
	if sec.BasicAuthEnabled {
		htPath := filepath.ToSlash(m.htpasswdFilePath(s.ID))
		secLines.WriteString(fmt.Sprintf("    auth_basic \"Restricted\";\n    auth_basic_user_file %s;\n", htPath))
	}
	if sec.ZeroTrustEnabled {
		secLines.WriteString("    # Panel Zero-Trust Forward Auth\n")
		secLines.WriteString("    auth_request /_panel_zt_verify;\n")
		secLines.WriteString("    location = /_panel_zt_verify {\n        internal;\n        proxy_pass http://127.0.0.1:18888/api/v1/zerotrust/verify;\n        proxy_pass_request_body off;\n        proxy_set_header Content-Length \"\";\n        proxy_set_header X-Forwarded-Host $host;\n        proxy_set_header X-Real-IP $remote_addr;\n        proxy_set_header Cookie $http_cookie;\n    }\n")
	}
	var upstreamBlock string
	effectiveProxyTarget := s.ProxyTarget
	if s.SiteType != "static" && len(s.Options.Upstreams) > 0 {
		upName := "panel_up_" + safeConfBaseName(s.ID)
		var ub strings.Builder
		fmt.Fprintf(&ub, "upstream %s {\n", upName)
		switch strings.ToLower(strings.TrimSpace(s.Options.LBMethod)) {
		case "least_conn":
			ub.WriteString("    least_conn;\n")
		case "ip_hash":
			ub.WriteString("    ip_hash;\n")
		}
		validCount := 0
		for _, u := range s.Options.Upstreams {
			addr := strings.TrimSpace(u.Addr)
			if addr == "" || !safeNginxToken(addr) {
				continue
			}
			line := "    server " + addr
			if u.Weight > 0 {
				line += fmt.Sprintf(" weight=%d", u.Weight)
			}
			if u.MaxFails > 0 {
				line += fmt.Sprintf(" max_fails=%d", u.MaxFails)
			}
			if u.FailTimeout > 0 {
				line += fmt.Sprintf(" fail_timeout=%ds", u.FailTimeout)
			}
			if u.Backup {
				line += " backup"
			}
			ub.WriteString(line + ";\n")
			validCount++
		}
		ub.WriteString("}\n\n")
		if validCount > 0 {
			upstreamBlock = ub.String()
			effectiveProxyTarget = "http://" + upName
		}
	}

	proxyDirectives := ""
	if s.SiteType != "static" && effectiveProxyTarget != "" {
		proxyDirectives = fmt.Sprintf("        proxy_pass %s;\n        proxy_set_header Host $host;\n        proxy_set_header X-Real-IP $remote_addr;\n        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n        proxy_set_header X-Forwarded-Proto $scheme;\n        proxy_http_version 1.1;\n", effectiveProxyTarget)
	}
	if sec.HotlinkEnabled {
		refs := strings.Join(sec.HotlinkDomains, " ")
		if refs != "" {
			refs = " " + refs
		}
		secLines.WriteString(fmt.Sprintf("    location ~* \\.(gif|jpg|jpeg|png|webp|svg|woff2|mp4)$ {\n        valid_referers none blocked server_names%s;\n        if ($invalid_referer) { return 403; }\n%s    }\n", refs, proxyDirectives))
	}
	if sec.CacheEnabled {
		secLines.WriteString(fmt.Sprintf("    location ~* \\.(css|js|jpg|jpeg|png|gif|ico|svg|woff2)$ {\n        expires 7d;\n        add_header Cache-Control \"public, no-transform\";\n%s    }\n", proxyDirectives))
	}

	var loc string
	if sec.RedirectEnabled && sec.RedirectTarget != "" {
		code := sec.RedirectCode
		if code != 301 && code != 302 {
			code = 301
		}
		target := strings.TrimRight(sec.RedirectTarget, "/")
		if sec.RedirectKeepURI {
			loc = fmt.Sprintf("    location / {\n        return %d %s$request_uri;\n    }\n", code, target)
		} else {
			loc = fmt.Sprintf("    location / {\n        return %d %s;\n    }\n", code, target)
		}
	} else if s.SiteType == "static" {
		loc = fmt.Sprintf("    root %s;\n    index index.html index.htm;\n    location / {\n        try_files $uri $uri/ /index.html;\n    }\n", s.RootDir)
	} else {
		var pBuf strings.Builder
		pBuf.WriteString("    location / {\n")
		pBuf.WriteString(fmt.Sprintf("        proxy_pass %s;\n", effectiveProxyTarget))
		pBuf.WriteString("        proxy_set_header Host $host;\n")
		pBuf.WriteString("        proxy_set_header X-Real-IP $remote_addr;\n")
		pBuf.WriteString("        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n")
		pBuf.WriteString("        proxy_set_header X-Forwarded-Proto $scheme;\n")
		pBuf.WriteString("        proxy_set_header X-Forwarded-Host $host;\n")
		pBuf.WriteString("        proxy_http_version 1.1;\n")
		pBuf.WriteString(fmt.Sprintf("        proxy_connect_timeout %ds;\n", timeoutSec))
		pBuf.WriteString(fmt.Sprintf("        proxy_send_timeout %ds;\n", timeoutSec))
		pBuf.WriteString(fmt.Sprintf("        proxy_read_timeout %ds;\n", timeoutSec))
		if s.WebsocketEnabled {
			pBuf.WriteString("        proxy_set_header Upgrade $http_upgrade;\n")
			pBuf.WriteString("        proxy_set_header Connection \"upgrade\";\n")
		}
		if s.Options.ProxyCache != nil && s.Options.ProxyCache.Enabled {
			ttl := strings.TrimSpace(s.Options.ProxyCache.TTL)
			if ttl == "" || !safeNginxToken(ttl) {
				ttl = "10m"
			}
			pBuf.WriteString(fmt.Sprintf("        proxy_cache_valid 200 302 %s;\n", ttl))
			if bc := strings.TrimSpace(s.Options.ProxyCache.BypassCookie); bc != "" && safeNginxToken(bc) {
				pBuf.WriteString(fmt.Sprintf("        proxy_cache_bypass $cookie_%s;\n", bc))
				pBuf.WriteString(fmt.Sprintf("        proxy_no_cache $cookie_%s;\n", bc))
			}
		}
		if strings.HasPrefix(strings.ToLower(effectiveProxyTarget), "https://") {
			pBuf.WriteString("        proxy_ssl_server_name on;\n")
		}
		pBuf.WriteString("    }\n")
		loc = pBuf.String()
	}

	var errPageLines strings.Builder
	if len(s.Options.ErrorPages) > 0 {
		codes := make([]string, 0, len(s.Options.ErrorPages))
		for c := range s.Options.ErrorPages {
			codes = append(codes, c)
		}
		// deterministic ordering
		for i := 0; i < len(codes); i++ {
			for j := i + 1; j < len(codes); j++ {
				if codes[j] < codes[i] {
					codes[i], codes[j] = codes[j], codes[i]
				}
			}
		}
		for _, c := range codes {
			tgt := strings.TrimSpace(s.Options.ErrorPages[c])
			if tgt == "" || !safeNginxToken(c) || !safeNginxToken(tgt) {
				continue
			}
			fmt.Fprintf(&errPageLines, "    error_page %s %s;\n", c, tgt)
		}
	}

	extraLine := ""
	if strings.TrimSpace(extraPath) != "" {
		extraLine = fmt.Sprintf("    include %s;\n", filepath.ToSlash(extraPath))
	}

	listenHTTP := fmt.Sprintf("    listen %d;\n", listenPort)
	listenHTTPS := "    listen 443 ssl;\n"
	if enableIPv6 {
		listenHTTP += fmt.Sprintf("    listen [::]:%d;\n", listenPort)
		listenHTTPS += "    listen [::]:443 ssl;\n"
	}
	http3Directives := ""
	if s.HTTPSEnabled && certPath != "" && keyPath != "" && s.HTTP3Enabled {
		listenHTTPS += "    listen 443 quic;\n"
		if enableIPv6 {
			listenHTTPS += "    listen [::]:443 quic;\n"
		}
		http3Directives = "    http3 on;\n    add_header Alt-Svc 'h3=\":443\"; ma=86400' always;\n"
	}

	headerComment := fmt.Sprintf("# Managed by Panel | Site: %s | Sub-config\n", s.Name) + upstreamBlock
	body := baseDirectives.String() + logLines + secLines.String() + errPageLines.String() + extraLine + loc
	acmeLoc := "    location ^~ /.well-known/acme-challenge/ {\n        root /var/www/panel-acme;\n        default_type text/plain;\n    }\n"
	if s.HTTPSEnabled && certPath != "" && keyPath != "" {
		httpBody := acmeLoc + body
		if s.ForceHTTPS {
			httpBody = logLines + acmeLoc + "    location / {\n        return 301 https://$host$request_uri;\n    }\n"
		}
		return fmt.Sprintf("%sserver {\n%s    server_name %s;\n%s}\n\nserver {\n%s    http2 on;\n%s    server_name %s;\n    ssl_certificate %s;\n    ssl_certificate_key %s;\n    ssl_protocols TLSv1.2 TLSv1.3;\n    ssl_session_cache shared:SSL:10m;\n    ssl_session_timeout 1d;\n%s}\n",
			headerComment, listenHTTP, serverNames, httpBody, listenHTTPS, http3Directives, serverNames, filepath.ToSlash(certPath), filepath.ToSlash(keyPath), body)
	}
	return fmt.Sprintf("%sserver {\n%s    server_name %s;\n%s%s}\n", headerComment, listenHTTP, serverNames, acmeLoc, body)
}

func readTailBytes(path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err == nil && fi.Size() > maxBytes {
		_, _ = f.Seek(-maxBytes, io.SeekEnd)
	}
	return io.ReadAll(io.LimitReader(f, maxBytes))
}

func (m *Manager) ReadSiteLogs(siteID, kind string, lines int, grep string) (string, string, error) {
	var name string
	if err := m.st.DB.QueryRow(`SELECT name FROM websites WHERE id=?`, siteID).Scan(&name); err != nil {
		return "", "", err
	}
	if lines <= 0 || lines > 2000 {
		lines = 200
	}
	cleanKind := "access"
	if strings.EqualFold(strings.TrimSpace(kind), "error") {
		cleanKind = "error"
	}
	acc, errP := m.siteLogPaths(name)
	target := acc
	if cleanKind == "error" {
		target = errP
	}
	const maxLogTail = 2 << 20
	b, rerr := readTailBytes(target, maxLogTail)
	if rerr != nil {
		if !isMockWebMode() {
			fallbacks := []string{"/var/log/nginx/" + cleanKind + ".log", "/usr/local/openresty/nginx/logs/" + cleanKind + ".log"}
			for _, fb := range fallbacks {
				if fbBytes, ferr := readTailBytes(fb, maxLogTail); ferr == nil {
					b = fbBytes
					target = fb
					rerr = nil
					break
				}
			}
		}
		if rerr != nil {
			return target, "", nil
		}
	}
	allLines := strings.Split(strings.TrimRight(string(b), "\r\n"), "\n")
	if grep != "" {
		low := strings.ToLower(grep)
		var matched []string
		for _, ln := range allLines {
			if strings.Contains(strings.ToLower(ln), low) {
				matched = append(matched, ln)
			}
		}
		allLines = matched
	}
	if len(allLines) > lines {
		allLines = allLines[len(allLines)-lines:]
	}
	return target, strings.Join(allLines, "\n"), nil
}

func (m *Manager) ClearSiteLogs(siteID, kind string) error {
	var name string
	if err := m.st.DB.QueryRow(`SELECT name FROM websites WHERE id=?`, siteID).Scan(&name); err != nil {
		return err
	}
	acc, errP := m.siteLogPaths(name)
	target := acc
	if strings.EqualFold(kind, "error") {
		target = errP
	}
	return os.WriteFile(target, []byte{}, 0o644)
}
