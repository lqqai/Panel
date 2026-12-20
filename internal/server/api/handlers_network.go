package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"panel/internal/agentcore/forward"
	sshmgr "panel/internal/agentcore/ssh"
	"panel/internal/auth"
	"panel/internal/provider"
	"panel/internal/vault"
)

// ==================== WIREGUARD, FORWARDS, FIREWALL & NODES ====================

func (s *Server) handleWGTopology(w http.ResponseWriter, r *http.Request) {
	_, _ = s.wg.EnsureLocalHubPeer()
	cfg, peers, err := s.wg.Topology()
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"config": cfg, "peers": peers}, "ok")
}

func (s *Server) handleWGDeploySSH(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Host       string `json:"host"`
		Port       string `json:"port"`
		Username   string `json:"username"`
		AuthType   string `json:"auth_type"` // password | key | both
		Password   string `json:"password"`
		SSHKeyID   string `json:"ssh_key_id"`
		PrivateKey string `json:"private_key"`
		Passphrase  string `json:"passphrase"`
		MasterIP    string `json:"master_ip"`
		EnableWebUI *bool  `json:"enable_webui"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	req.Host = strings.TrimSpace(req.Host)
	mode := strings.ToLower(strings.TrimSpace(req.AuthType))
	if mode == "" {
		mode = "password"
	}
	if req.Host == "" {
		auth.WriteJSON(w, 400, 40001, nil, "host is required")
		return
	}
	if (mode == "password" || mode == "both") && req.Password == "" {
		auth.WriteJSON(w, 400, 40001, nil, "password is required for password / both auth")
		return
	}
	if (mode == "key" || mode == "both") && strings.TrimSpace(req.SSHKeyID) == "" && strings.TrimSpace(req.PrivateKey) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "ssh_key_id or private_key is required for key / both auth")
		return
	}
	sshPort, _ := strconv.Atoi(strings.TrimSpace(req.Port))
	if sshPort <= 0 {
		sshPort = 22
	}
	masterHost := strings.TrimSpace(req.MasterIP)
	if masterHost == "" {
		masterHost = extractHost(r.Host)
	}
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
	if req.EnableWebUI != nil && !*req.EnableWebUI {
		wpSuffix = "&web_port=0"
	}
	tsk := s.taskMgr.StartAsync("local", "wg_deploy", "SSH 一键部署节点 & WireGuard ("+req.Host+")", func() (string, error) {
		nodeID, enrollTok, err := s.hub.CreatePendingNode("node-"+req.Host, req.Host)
		if err != nil {
			return "", err
		}
		cmd := fmt.Sprintf("curl %s '%s://%s/api/v1/agent/install.sh?token=%s&node_id=%s%s' | sudo bash", curlFlag, scheme, formatHostPortURL(masterHost, webPort), enrollTok, nodeID, wpSuffix)
		return s.sshm.RunOneShotWithOpts(sshmgr.CustomDialOpts{
			Host:       req.Host,
			Port:       sshPort,
			Username:   req.Username,
			AuthType:   mode,
			Password:   req.Password,
			SSHKeyID:   req.SSHKeyID,
			PrivateKey: req.PrivateKey,
			Passphrase: req.Passphrase,
		}, cmd)
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleWGReconcile(w http.ResponseWriter, r *http.Request) {
	_, _ = s.st.DB.Exec(`UPDATE wg_networks SET enabled=1`)
	_, _ = s.wg.EnsureLocalHubPeer()
	if err := s.wg.ReconcileLocal(); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleWGSyncNodes(w http.ResponseWriter, r *http.Request) {
	_, _ = s.wg.EnsureLocalHubPeer()
	hubHost := extractHost(r.Host)
	nodes, err := s.hub.ListNodes()
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	cfg, _, err := s.wg.Topology()
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	results := make([]map[string]any, 0)
	for _, n := range nodes {
		if n.IsLocal {
			continue
		}
		if _, perr := s.wg.EnsureNodePeer(n.ID, n.Name, n.PublicIP); perr != nil {
			results = append(results, map[string]any{"node_id": n.ID, "ok": false, "error": perr.Error()})
			continue
		}
		if n.Status != "online" {
			results = append(results, map[string]any{"node_id": n.ID, "ok": false, "error": "node offline"})
			continue
		}
		iface, rawConf, berr := s.wg.BuildNodeConfig(n.ID, hubHost)
		if berr != nil {
			results = append(results, map[string]any{"node_id": n.ID, "ok": false, "error": berr.Error()})
			continue
		}
		payload, _ := json.Marshal(map[string]any{
			"interface":     iface,
			"config":        rawConf,
			"listen_port":   cfg.ListenPort,
			"auto_firewall": cfg.AutoFirewall,
		})
		resp, ferr := s.hub.ForwardWithOptions(r.Context(), n.ID, http.MethodPost, "/api/v1/agent/wg-apply",
			map[string]string{"Content-Type": "application/json"}, payload, 30*time.Second)
		if ferr != nil || resp.Status >= 400 {
			errMsg := string(resp.Body)
			if ferr != nil {
				errMsg = ferr.Error()
			}
			results = append(results, map[string]any{"node_id": n.ID, "ok": false, "error": errMsg})
			continue
		}
		results = append(results, map[string]any{"node_id": n.ID, "ok": true})
	}
	_ = s.wg.ReconcileLocal()
	auth.WriteJSON(w, 200, 0, results, "ok")
}

func (s *Server) handleAgentWGApply(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Interface    string `json:"interface"`
		Config       string `json:"config"`
		ListenPort   int    `json:"listen_port"`
		AutoFirewall bool   `json:"auto_firewall"`
	}
	if err := decodeBody(r, &req); err != nil || req.Interface == "" || req.Config == "" {
		auth.WriteJSON(w, 400, 40001, nil, "interface and config required")
		return
	}
	if err := s.wg.ApplyRawConfig(req.Interface, req.Config, req.ListenPort, req.AutoFirewall); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleWGAddClient(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	_ = decodeBody(r, &req)
	_, _ = s.st.DB.Exec(`UPDATE wg_networks SET enabled=1`)
	p, err := s.wg.AddClient(req.Name)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, p, "ok")
}

func (s *Server) handleWGExportClient(w http.ResponseWriter, r *http.Request) {
	host := extractHost(r.Host)
	conf, err := s.wg.ExportClientConf(r.PathValue("id"), host)
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, err.Error())
		return
	}
	qr, _ := vault.QRMatrix(conf)
	auth.WriteJSON(w, 200, 0, map[string]any{"conf": conf, "qr_matrix": qr}, "ok")
}

func (s *Server) handleWGDeletePeer(w http.ResponseWriter, r *http.Request) {
	_, _ = s.st.DB.Exec(`DELETE FROM wg_peers WHERE id=?`, r.PathValue("id"))
	_ = s.wg.ReconcileLocal()
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleListForwards(w http.ResponseWriter, r *http.Request) {
	s.refreshAllForwardStats()
	list, err := s.fw.List()
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleCreateForward(w http.ResponseWriter, r *http.Request) {
	var rule forward.Rule
	if err := decodeBody(r, &rule); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if rule.EntryNodeID == "" {
		if xnid := strings.TrimSpace(r.Header.Get("X-Node-ID")); xnid != "" {
			rule.EntryNodeID = xnid
		} else {
			rule.EntryNodeID = "local"
		}
	}
	if rule.Protocol == "" {
		rule.Protocol = "TCP+UDP"
	}
	created, err := s.fw.Create(rule)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	s.syncAllForwards()
	auth.WriteJSON(w, 200, 0, created, "ok")
}

func (s *Server) handleToggleForward(w http.ResponseWriter, r *http.Request) {
	if err := s.fw.Toggle(r.PathValue("id")); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	s.syncAllForwards()
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleDeleteForward(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	if err := s.fw.Delete(r.PathValue("id")); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	s.syncAllForwards()
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleFirewallStatus(w http.ResponseWriter, r *http.Request) {
	drv, on, rules, err := s.prov.FirewallStatus()
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	s.fwMu.Lock()
	pending := s.fwPending
	s.fwMu.Unlock()
	auth.WriteJSON(w, 200, 0, map[string]any{
		"driver":          drv,
		"enabled":         on,
		"rules":           rules,
		"pending_confirm": pending,
	}, "ok")
}

func (s *Server) armFirewallRollback(rollback func()) {
	if s.st.GetSetting("fw_protect_15s") != "true" {
		return
	}
	s.fwMu.Lock()
	defer s.fwMu.Unlock()
	if s.fwTimer != nil {
		s.fwTimer.Stop()
	}
	s.fwPending = true
	s.fwRollbackFn = rollback
	s.fwTimer = time.AfterFunc(15*time.Second, func() {
		s.fwMu.Lock()
		pending := s.fwPending
		fn := s.fwRollbackFn
		s.fwPending = false
		s.fwMu.Unlock()
		if pending && fn != nil {
			fn()
		}
	})
}

func (s *Server) handleFirewallToggle(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	_, prevOn, _, _ := s.prov.FirewallStatus()
	if err := s.prov.FirewallSetEnabled(req.Enabled); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if req.Enabled {
		s.armFirewallRollback(func() { _ = s.prov.FirewallSetEnabled(prevOn) })
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleFirewallAddRule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"`
		Proto  string `json:"proto"`
		Port   string `json:"port"`
		Source string `json:"source"`
		Note   string `json:"note"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if req.Action == "" {
		req.Action = "ACCEPT"
	}
	if req.Proto == "" {
		req.Proto = "TCP"
	}
	_, _, prevRules, _ := s.prov.FirewallStatus()
	prevIDs := make(map[string]bool, len(prevRules))
	for _, rl := range prevRules {
		prevIDs[rl.ID] = true
	}
	if err := s.prov.FirewallAddRule(req.Action, req.Proto, req.Port, req.Source, req.Note); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	_, _, newRules, _ := s.prov.FirewallStatus()
	var addedIDs []string
	for _, rl := range newRules {
		if !prevIDs[rl.ID] {
			addedIDs = append(addedIDs, rl.ID)
		}
	}
	if len(addedIDs) > 0 {
		s.armFirewallRollback(func() {
			for _, id := range addedIDs {
				_ = s.prov.FirewallDeleteRule(id)
			}
		})
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleFirewallDeleteRule(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	var deletedRule *provider.FirewallRule
	if _, _, rules, err := s.prov.FirewallStatus(); err == nil {
		for _, rl := range rules {
			if rl.ID == id {
				cp := rl
				deletedRule = &cp
				break
			}
		}
	}
	if err := s.prov.FirewallDeleteRule(id); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if deletedRule != nil {
		rl := *deletedRule
		s.armFirewallRollback(func() {
			_ = s.prov.FirewallAddRule(rl.Action, rl.Proto, rl.Port, rl.Source, rl.Note)
		})
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleFirewallConfirm(w http.ResponseWriter, r *http.Request) {
	s.fwMu.Lock()
	if s.fwTimer != nil {
		s.fwTimer.Stop()
	}
	s.fwPending = false
	s.fwRollbackFn = nil
	s.fwMu.Unlock()
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleFirewallRollback(w http.ResponseWriter, r *http.Request) {
	s.fwMu.Lock()
	if s.fwTimer != nil {
		s.fwTimer.Stop()
	}
	fn := s.fwRollbackFn
	s.fwPending = false
	s.fwRollbackFn = nil
	s.fwMu.Unlock()
	if fn != nil {
		fn()
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleListeningPorts(w http.ResponseWriter, r *http.Request) {
	ports, _ := s.prov.ListeningPorts()
	auth.WriteJSON(w, 200, 0, ports, "ok")
}

