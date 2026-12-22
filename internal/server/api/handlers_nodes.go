package api

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"panel/internal/auth"
	"panel/internal/server/nodehub"
	"panel/internal/version"
)

func fillLocalNodeIP(r *http.Request, n *nodehub.NodeInfo) {
	if n.IsLocal {
		n.AgentVersion = version.Version
		n.AgentCommit = version.ShortCommit()
		if n.PublicIP == "" || n.PublicIP == "127.0.0.1" {
			reqHost := extractHost(r.Host)
			if reqHost != "" && reqHost != "127.0.0.1" && reqHost != "localhost" {
				n.PublicIP = reqHost
			}
		}
	}
}

func (s *Server) handleListNodes(w http.ResponseWriter, r *http.Request) {
	nodes, err := s.hub.ListNodes()
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	p, _ := auth.GetPrincipal(r)
	filtered := make([]nodehub.NodeInfo, 0, len(nodes))
	for i := range nodes {
		if p != nil && !p.AllowsNode(nodes[i].ID) {
			continue
		}
		fillLocalNodeIP(r, &nodes[i])
		if cc, cn := s.lookupNodeGeo(nodes[i].PublicIP); cc != "" {
			nodes[i].CountryCode = cc
			nodes[i].CountryName = cn
		}
		filtered = append(filtered, nodes[i])
	}
	auth.WriteJSON(w, 200, 0, filtered, "ok")
}

func (s *Server) handleReorderNodes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := s.hub.ReorderNodes(req.IDs); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "ops", "local", "nodes", "nodes_reorder", strings.Join(req.IDs, ","), s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "")
	nodes, err := s.hub.ListNodes()
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	p, _ := auth.GetPrincipal(r)
	filtered := make([]nodehub.NodeInfo, 0, len(nodes))
	for i := range nodes {
		if p != nil && !p.AllowsNode(nodes[i].ID) {
			continue
		}
		fillLocalNodeIP(r, &nodes[i])
		if cc, cn := s.lookupNodeGeo(nodes[i].PublicIP); cc != "" {
			nodes[i].CountryCode = cc
			nodes[i].CountryName = cn
		}
		filtered = append(filtered, nodes[i])
	}
	auth.WriteJSON(w, 200, 0, filtered, "ok")
}

func (s *Server) handleCreateNode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		PublicIP    string `json:"public_ip"`
		EnableWebUI *bool  `json:"enable_webui"`
		WebPort     string `json:"web_port"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	id, tok, err := s.hub.CreatePendingNode(req.Name, req.PublicIP)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	host := extractHost(r.Host)
	tlsEn, tlsSelf, _ := s.tlsInfo()
	scheme := "http"
	curlFlag := "-fsSL"
	if s.isHTTPSRequest(r) || tlsEn {
		scheme = "https"
		if tlsSelf {
			if pin := s.activeCertSPKIPin(); pin != "" {
				curlFlag = "-fsSkL --pinnedpubkey " + pin
			} else {
				curlFlag = "-fsSkL"
			}
		}
	}
	webPort := s.effectiveWebPort()
	wpSuffix := ""
	wpClean := strings.ToLower(strings.TrimSpace(req.WebPort))
	if (req.EnableWebUI != nil && !*req.EnableWebUI) || wpClean == "0" || wpClean == "off" {
		wpSuffix = "&web_port=0"
	} else if wpClean != "" {
		if n, perr := strconv.Atoi(wpClean); perr == nil && n >= 1024 && n <= 65535 {
			wpSuffix = "&web_port=" + strconv.Itoa(n)
		}
	}
	cmd := fmt.Sprintf("curl %s '%s://%s/api/v1/agent/install.sh?token=%s&node_id=%s%s' | sudo bash", curlFlag, scheme, formatHostPortURL(host, webPort), tok, id, wpSuffix)
	auth.WriteJSON(w, 200, 0, map[string]string{"id": id, "enroll_token": tok, "install_cmd": cmd}, "ok")
}

func (s *Server) handleRotateNodeToken(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := r.PathValue("id")
	tok, err := s.hub.RotateNodeToken(id)
	if err != nil {
		if errors.Is(err, nodehub.ErrNodeNotFound) {
			auth.WriteJSON(w, 404, 40404, nil, err.Error())
			return
		}
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	host := extractHost(r.Host)
	tlsEn, tlsSelf, _ := s.tlsInfo()
	scheme := "http"
	curlFlag := "-fsSL"
	if s.isHTTPSRequest(r) || tlsEn {
		scheme = "https"
		if tlsSelf {
			if pin := s.activeCertSPKIPin(); pin != "" {
				curlFlag = "-fsSkL --pinnedpubkey " + pin
			} else {
				curlFlag = "-fsSkL"
			}
		}
	}
	webPort := s.effectiveWebPort()
	cmd := fmt.Sprintf("curl %s '%s://%s/api/v1/agent/install.sh?token=%s&node_id=%s' | sudo bash", curlFlag, scheme, formatHostPortURL(host, webPort), tok, id)
	auth.WriteJSON(w, 200, 0, map[string]string{"id": id, "enroll_token": tok, "install_cmd": cmd}, "ok")
}

func (s *Server) handleUpdateNode(w http.ResponseWriter, r *http.Request) {
	var req nodehub.UpdateNodeReq
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	node, err := s.hub.UpdateNodeMeta(r.PathValue("id"), req)
	if err != nil {
		switch {
		case errors.Is(err, nodehub.ErrNodeNotFound):
			auth.WriteJSON(w, 404, 40404, nil, err.Error())
		case errors.Is(err, nodehub.ErrNodeNameExists):
			auth.WriteJSON(w, 409, 40901, nil, err.Error())
		default:
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
		}
		return
	}
	if req.TrafficLimitGB != nil || req.TrafficResetDay != nil || req.TrafficMode != nil {
		s.syncNodeTrafficQuota(node)
	}
	fillLocalNodeIP(r, &node)
	auth.WriteJSON(w, 200, 0, node, "ok")
}

func (s *Server) handleDeleteNode(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	if err := s.hub.DeleteNode(r.PathValue("id")); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func normalizeAgentArch(arch string) string {
	switch strings.ToLower(strings.TrimSpace(arch)) {
	case "":
		return runtime.GOARCH
	case "amd64", "x86_64":
		return "amd64"
	case "arm64", "aarch64":
		return "arm64"
	default:
		return strings.ToLower(strings.TrimSpace(arch))
	}
}

func findAgentBinary(arch string) (string, bool) {
	a := normalizeAgentArch(arch)
	cands := []string{
		fmt.Sprintf("/opt/panel/panel-agent-linux-%s", a),
		fmt.Sprintf("./release/panel-agent-linux-%s", a),
		fmt.Sprintf("./dist/panel-agent-linux-%s", a),
	}
	if a == runtime.GOARCH {
		cands = append(cands, "/opt/panel/panel-agent", "./panel-agent", "./dist/panel-agent", "./bin/panel-agent")
	}
	for _, p := range cands {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, true
		}
	}
	return "", false
}

func fileSHA256Hex(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func filterNodesForUpgrade(nodes []nodehub.NodeInfo, onlyOutdated bool, nodeIDs []string, masterVer, masterCommit string) (targets []nodehub.NodeInfo, skippedUpToDate []nodehub.NodeInfo) {
	allowSet := map[string]bool{}
	for _, id := range nodeIDs {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			allowSet[trimmed] = true
		}
	}
	for _, n := range nodes {
		if n.IsLocal || n.Status != "online" {
			continue
		}
		if len(allowSet) > 0 && !allowSet[n.ID] {
			continue
		}
		if onlyOutdated && !version.IsOutdated(n.AgentVersion, n.AgentCommit, masterVer, masterCommit) {
			skippedUpToDate = append(skippedUpToDate, n)
			continue
		}
		targets = append(targets, n)
	}
	return targets, skippedUpToDate
}

func (s *Server) handleNodesUpgradeAll(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OnlyOutdated bool     `json:"only_outdated"`
		NodeIDs      []string `json:"node_ids"`
	}
	if r.Body != nil {
		if body, err := io.ReadAll(io.LimitReader(r.Body, 64*1024)); err == nil && len(strings.TrimSpace(string(body))) > 0 {
			_ = json.Unmarshal(body, &req)
		}
	}
	if r.URL.Query().Get("only_outdated") == "1" || strings.EqualFold(r.URL.Query().Get("only_outdated"), "true") {
		req.OnlyOutdated = true
	}

	host := extractHost(r.Host)
	if !reHostSafe.MatchString(host) {
		host = "127.0.0.1"
	}
	webPort := s.effectiveWebPort()
	tlsEn, tlsSelf, tlsFP := s.tlsInfo()
	scheme := "http"
	if s.isHTTPSRequest(r) || tlsEn {
		scheme = "https"
	}
	nodes, _ := s.hub.ListNodes()
	targets, skipped := filterNodesForUpgrade(nodes, req.OnlyOutdated, req.NodeIDs, version.Version, version.ShortCommit())
	taskTitle := "批量升级在线 Agent"
	if len(req.NodeIDs) == 1 {
		taskTitle = "升级远程 Agent"
	} else if req.OnlyOutdated {
		taskTitle = "批量升级落后 Agent"
	}
	dlTicket := s.issueAgentDownloadTicket(10 * time.Minute)
	tsk := s.taskMgr.StartAsyncStreamContext("local", "upgrade_agents", taskTitle, func(ctx context.Context, appendLog func(string)) error {
		for _, n := range skipped {
			appendLog(fmt.Sprintf("[upgrade] skipped %s (%s): already up to date (%s %s)\n", n.Name, n.ID, n.AgentVersion, n.AgentCommit))
		}
		count := 0
		for _, n := range targets {
			if err := ctx.Err(); err != nil {
				return err
			}
			arch := normalizeAgentArch(n.Arch)
			binPath, ok := findAgentBinary(arch)
			if !ok {
				appendLog(fmt.Sprintf("[upgrade] skipped %s (%s): missing panel-agent binary for arch=%s\n", n.Name, n.ID, arch))
				continue
			}
			sum, err := fileSHA256Hex(binPath)
			if err != nil {
				appendLog(fmt.Sprintf("[upgrade] skipped %s (%s): %v\n", n.Name, n.ID, err))
				continue
			}
			dlURL := fmt.Sprintf("%s://%s/api/v1/agent/binary?arch=%s&dl_ticket=%s", scheme, formatHostPortURL(host, webPort), url.QueryEscape(arch), url.QueryEscape(dlTicket))
			reqMap := map[string]string{
				"url":    dlURL,
				"sha256": sum,
			}
			if tlsFP != "" && (tlsSelf || net.ParseIP(host) != nil) {
				reqMap["tls_sha256"] = tlsFP
			}
			payload, _ := json.Marshal(reqMap)
			appendLog(fmt.Sprintf("[upgrade] pushing arch=%s to %s (%s)...\n", arch, n.Name, n.ID))
			resp, ferr := s.hub.ForwardWithOptions(ctx, n.ID, "POST", "/api/v1/agent/self-upgrade", map[string]string{"Content-Type": "application/json"}, payload, 150*time.Second)
			if ferr != nil || resp.Status >= 400 {
				appendLog(fmt.Sprintf("[upgrade] %s failed: %v %s\n", n.Name, ferr, string(resp.Body)))
			} else {
				appendLog(fmt.Sprintf("[upgrade] %s upgraded (arch=%s, sha256=%s)\n", n.Name, arch, sum[:12]))
				count++
			}
		}
		if count == 0 {
			appendLog("[upgrade] no online remote agents upgraded\n")
		}
		return nil
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleAgentBinary(w http.ResponseWriter, r *http.Request) {
	if banned, _ := s.authSvc.CheckIPBlacklist(r); banned {
		http.NotFound(w, r)
		return
	}
	if !s.authSvc.CheckIPWhitelist(r) {
		http.NotFound(w, r)
		return
	}
	authorized := s.validAgentDownloadTicket(r.URL.Query().Get("dl_ticket"))
	if !authorized {
		_, authorized = s.hub.VerifyNodeToken(r.URL.Query().Get("node_id"), r.URL.Query().Get("token"))
	}
	if !authorized {
		if tok := strings.TrimSpace(r.Header.Get("X-Enroll-Token")); tok != "" {
			_, authorized = s.hub.VerifyNodeToken(r.URL.Query().Get("node_id"), tok)
		}
	}
	if !authorized {
		if p, ok := s.authSvc.AuthenticateRequest(r); ok && p != nil && p.IsAdmin() {
			authorized = true
		}
	}
	if !authorized {
		http.NotFound(w, r)
		return
	}
	arch := normalizeAgentArch(r.URL.Query().Get("arch"))
	if arch != "amd64" && arch != "arm64" {
		http.NotFound(w, r)
		return
	}
	if p, ok := findAgentBinary(arch); ok {
		serveSafeAttachment(w, r, p, "panel-agent")
		return
	}
	http.NotFound(w, r)
}

func (s *Server) activeCertSPKIPin() string {
	if s == nil || s.st == nil {
		return ""
	}
	for _, fn := range []string{"panel-acme.crt", "panel-tls.crt"} {
		pemData, err := os.ReadFile(filepath.Join(s.st.DataDir, fn))
		if err != nil {
			continue
		}
		for len(pemData) > 0 {
			var block *pem.Block
			block, pemData = pem.Decode(pemData)
			if block == nil {
				break
			}
			if block.Type != "CERTIFICATE" {
				continue
			}
			cert, perr := x509.ParseCertificate(block.Bytes)
			if perr != nil || len(cert.RawSubjectPublicKeyInfo) == 0 {
				continue
			}
			sum := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
			return "sha256//" + base64.StdEncoding.EncodeToString(sum[:])
		}
	}
	return ""
}

func (s *Server) handleAgentInstallScript(w http.ResponseWriter, r *http.Request) {
	tok := strings.TrimSpace(r.URL.Query().Get("token"))
	nid := strings.TrimSpace(r.URL.Query().Get("node_id"))
	if !reAgentToken.MatchString(tok) || !reAgentNID.MatchString(nid) {
		http.NotFound(w, r)
		return
	}
	if _, ok := s.hub.VerifyNodeToken(nid, tok); !ok {
		http.NotFound(w, r)
		return
	}
	host := extractHost(r.Host)
	if !reHostSafe.MatchString(host) {
		http.Error(w, "invalid host header", http.StatusBadRequest)
		return
	}
	webPort := s.effectiveWebPort()
	agentWebPort := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("web_port")))
	if agentWebPort == "off" {
		agentWebPort = "0"
	}
	if agentWebPort != "0" {
		if n, err := strconv.Atoi(agentWebPort); err != nil || n < 1024 || n > 65535 {
			agentWebPort = webPort
		}
	}
	apiPort := s.effectiveAPIPort()
	tlsEn, tlsSelf, tlsFP := s.tlsInfo()
	httpScheme := "http"
	wsScheme := "ws"
	curlFlag := "-fsSL"
	tlsFlag := ""
	if s.isHTTPSRequest(r) || tlsEn {
		httpScheme = "https"
		wsScheme = "wss"
		isIPHost := net.ParseIP(host) != nil
		if tlsSelf || isIPHost {
			if pin := s.activeCertSPKIPin(); pin != "" {
				curlFlag = "-fsSkL --pinnedpubkey " + pin
			} else {
				curlFlag = "-fsSkL"
			}
		}
		if isIPHost {
			if selfFP := s.selfSignedFingerprint(); selfFP != "" {
				tlsFlag = " --tls-sha256 " + selfFP
			}
		} else if tlsSelf && tlsFP != "" {
			tlsFlag = " --tls-sha256 " + tlsFP
		}
	}
	var shaAMD64, shaARM64 string
	if p, ok := findAgentBinary("amd64"); ok {
		shaAMD64, _ = fileSHA256Hex(p)
	}
	if p, ok := findAgentBinary("arm64"); ok {
		shaARM64, _ = fileSHA256Hex(p)
	}
	script := fmt.Sprintf(`#!/usr/bin/env bash
set -euo pipefail
ARCH=$(uname -m)
case "$ARCH" in
  x86_64|amd64) GOARCH="amd64"; EXPECTED_SHA="%s" ;;
  aarch64|arm64) GOARCH="arm64"; EXPECTED_SHA="%s" ;;
  *) echo "[Panel] Unsupported arch: $ARCH"; exit 1 ;;
esac
mkdir -p /opt/panel/agent-data /etc/panel-agent
chmod 0700 /etc/panel-agent /opt/panel/agent-data
rm -f /opt/panel/panel-agent.new
curl %s -H "X-Enroll-Token: %s" "%s://%s/api/v1/agent/binary?arch=${GOARCH}&node_id=%s" -o /opt/panel/panel-agent.new
if [ -n "$EXPECTED_SHA" ]; then
  GOT_SHA=$(sha256sum /opt/panel/panel-agent.new | awk '{print $1}')
  if [ "$GOT_SHA" != "$EXPECTED_SHA" ]; then
    echo "[Panel] Agent binary SHA-256 mismatch: expected=$EXPECTED_SHA got=$GOT_SHA" >&2
    rm -f /opt/panel/panel-agent.new
    exit 1
  fi
fi
chmod 0755 /opt/panel/panel-agent.new
mv -f /opt/panel/panel-agent.new /opt/panel/panel-agent
if [ ! -e /opt/panel/panel-server ]; then
  ln -sf /opt/panel/panel-agent /usr/local/bin/panel
fi
umask 077
cat >/etc/panel-agent/env <<'EOF'
PANEL_ENROLL_TOKEN=%s
PANEL_WEB_PORT=%s
EOF
chmod 0600 /etc/panel-agent/env
cat >/etc/systemd/system/panel-agent.service <<'EOF'
[Unit]
Description=Panel Node Agent
After=network-online.target
Wants=network-online.target
[Service]
Environment=HOME=/root
EnvironmentFile=/etc/panel-agent/env
ExecStart=/opt/panel/panel-agent --master %s://%s/ws/agent --node-id %s --data /opt/panel/agent-data%s
ExecStopPost=/bin/sh -c 'if [ "${SERVICE_RESULT:-}" != "success" ] && [ -f /opt/panel/agent-data/upgrade.pending ] && [ -x /opt/panel/panel-agent.bak ]; then mv -f /opt/panel/panel-agent.bak /opt/panel/panel-agent && rm -f /opt/panel/agent-data/upgrade.pending; fi'
Restart=always
RestartSec=3
[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable panel-agent
systemctl restart panel-agent
if [ "%s" != "0" ]; then
  if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "Status: active"; then
    ufw allow "%s/tcp" >/dev/null 2>&1 || true
  elif command -v firewall-cmd >/dev/null 2>&1 && firewall-cmd --state >/dev/null 2>&1; then
    firewall-cmd --permanent --add-port="%s/tcp" >/dev/null 2>&1 || true
    firewall-cmd --reload >/dev/null 2>&1 || true
  fi
  echo "[Panel] Standalone Panel Web UI: https://<this-host-ip>:%s (synced with Master admin account & entrance)"
fi
echo "[Panel] Agent started for node=%s -> master=%s (%s)"
`, shaAMD64, shaARM64, curlFlag, tok, httpScheme, formatHostPortURL(host, webPort), url.QueryEscape(nid), tok, agentWebPort, wsScheme, formatHostPortURL(host, apiPort), nid, tlsFlag, agentWebPort, agentWebPort, agentWebPort, agentWebPort, nid, formatHostPortURL(host, apiPort), wsScheme)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(script))
}

