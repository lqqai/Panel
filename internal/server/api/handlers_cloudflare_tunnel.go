package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"panel/internal/agentcore/docker"
	"panel/internal/auth"
	"panel/internal/server/cloudflare"
)

// cfTunnelView is a Cloudflare tunnel plus the nodes where the panel deployed cloudflared for it.
type cfTunnelView struct {
	cloudflare.Tunnel
	Connectors []cloudflare.Connector `json:"connectors"`
}

func (s *Server) handleCFListTunnels(w http.ResponseWriter, r *http.Request) {
	cl, acc, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	ctx, cancel := cfCtx(r)
	defer cancel()
	tunnels, err := cl.ListTunnels(ctx)
	if err != nil {
		cfFail(w, err)
		return
	}
	cons, _ := cloudflare.ListConnectors(s.st, acc.ID, "")
	out := make([]cfTunnelView, 0, len(tunnels))
	for _, t := range tunnels {
		if t.Connections == nil {
			t.Connections = []cloudflare.Connection{}
		}
		v := cfTunnelView{Tunnel: t, Connectors: []cloudflare.Connector{}}
		for _, c := range cons {
			if c.TunnelID == t.ID {
				v.Connectors = append(v.Connectors, c)
			}
		}
		out = append(out, v)
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleCFCreateTunnel(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	cl, acc, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	ctx, cancel := cfCtx(r)
	defer cancel()
	t, _, err := cl.CreateTunnel(ctx, req.Name)
	if err != nil {
		cfFail(w, err)
		return
	}
	cfAudit(r, map[string]any{"account": acc.ID, "tunnel": t.ID, "name": t.Name})
	auth.WriteJSON(w, 200, 0, t, "ok") // the run token is never returned to the browser
}

func (s *Server) handleCFDeleteTunnel(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	cl, acc, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	tid := r.PathValue("tid")
	ctx, cancel := cfCtx(r)
	defer cancel()
	removedDNS := 0
	if r.URL.Query().Get("purge_dns") == "1" {
		removedDNS = s.cfPurgeTunnelDNS(ctx, cl, tid)
	}
	cleanup := r.URL.Query().Get("cleanup") != "0"
	if err := cl.DeleteTunnel(ctx, tid, cleanup); err != nil {
		cfFail(w, err)
		return
	}
	cons, _ := cloudflare.ListConnectors(s.st, acc.ID, tid)
	cloudflare.DeleteConnectors(s.st, tid)
	cfAudit(r, map[string]any{"account": acc.ID, "tunnel": tid, "dns_removed": removedDNS})
	auth.WriteJSON(w, 200, 0, map[string]any{"dns_removed": removedDNS, "orphan_connectors": cons}, "ok")
}

// cfPurgeTunnelDNS deletes the proxied CNAMEs that point at the tunnel (hostnames from its ingress config).
func (s *Server) cfPurgeTunnelDNS(ctx context.Context, cl *cloudflare.Client, tid string) int {
	cfg, err := cl.GetTunnelConfig(ctx, tid)
	if err != nil {
		return 0
	}
	zones, err := cl.ListZones(ctx)
	if err != nil {
		return 0
	}
	target := cloudflare.TunnelCNAMETarget(tid)
	n := 0
	for _, rule := range cfg.Ingress {
		if rule.Hostname == "" {
			continue
		}
		z, found := cloudflare.ZoneForHostname(zones, rule.Hostname)
		if !found {
			continue
		}
		recs, err := cl.ListDNSRecords(ctx, z.ID, cloudflare.DNSFilter{Type: "CNAME", Name: rule.Hostname})
		if err != nil {
			continue
		}
		for _, rec := range recs {
			if strings.EqualFold(rec.Content, target) && cl.DeleteDNSRecord(ctx, z.ID, rec.ID) == nil {
				n++
			}
		}
	}
	return n
}

func (s *Server) handleCFGetTunnelConfig(w http.ResponseWriter, r *http.Request) {
	cl, _, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	ctx, cancel := cfCtx(r)
	defer cancel()
	cfg, err := cl.GetTunnelConfig(ctx, r.PathValue("tid"))
	if err != nil {
		cfFail(w, err)
		return
	}
	if cfg.Ingress == nil {
		cfg.Ingress = []cloudflare.IngressRule{}
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"ingress": cfg.Ingress}, "ok")
}

// handleCFPutTunnelConfig replaces the ingress list (other config keys are preserved).
func (s *Server) handleCFPutTunnelConfig(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	cl, acc, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	var req struct {
		Ingress []cloudflare.IngressRule `json:"ingress"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	ctx, cancel := cfCtx(r)
	defer cancel()
	cfg, err := cl.GetTunnelConfig(ctx, r.PathValue("tid"))
	if err != nil {
		cfFail(w, err)
		return
	}
	cfg.Ingress = req.Ingress
	if err := cl.PutTunnelConfig(ctx, r.PathValue("tid"), cfg); err != nil {
		cfFail(w, err)
		return
	}
	cfAudit(r, map[string]any{"account": acc.ID, "tunnel": r.PathValue("tid"), "rules": len(req.Ingress)})
	auth.WriteJSON(w, 200, 0, map[string]any{"ingress": cloudflare.NormalizeIngress(req.Ingress)}, "ok")
}

type cfHostnameReq struct {
	Hostname         string `json:"hostname"`
	Service          string `json:"service"`
	Path             string `json:"path"`
	ZoneID           string `json:"zone_id"`
	HTTPHostHeader   string `json:"http_host_header"`
	OriginServerName string `json:"origin_server_name"`
	NoTLSVerify      bool   `json:"no_tls_verify"`
	CreateDNS        *bool  `json:"create_dns"`
	OverwriteDNS     bool   `json:"overwrite_dns"`
}

type cfHostnameResult struct {
	Ingress     []cloudflare.IngressRule `json:"ingress"`
	DNS         *cloudflare.EnsureResult `json:"dns,omitempty"`
	DNSError    string                   `json:"dns_error,omitempty"`
	DNSConflict bool                     `json:"dns_conflict,omitempty"`
}

// cfAddHostname upserts the ingress rule and (unless disabled) the proxied CNAME to <tunnel-id>.cfargotunnel.com.
func (s *Server) cfAddHostname(ctx context.Context, cl *cloudflare.Client, tid string, req cfHostnameReq) (cfHostnameResult, error) {
	var res cfHostnameResult
	req.Hostname = strings.ToLower(strings.TrimSpace(req.Hostname))
	req.Service = strings.TrimSpace(req.Service)
	if err := cloudflare.ValidateHostname(req.Hostname); err != nil {
		return res, err
	}
	rule := cloudflare.IngressRule{Hostname: req.Hostname, Path: strings.TrimSpace(req.Path), Service: req.Service}
	if err := cloudflare.ValidateIngressRule(rule); err != nil {
		return res, err
	}
	origin := map[string]any{}
	if h := strings.TrimSpace(req.HTTPHostHeader); h != "" {
		origin["httpHostHeader"] = h
	}
	if h := strings.TrimSpace(req.OriginServerName); h != "" {
		origin["originServerName"] = h
	}
	if req.NoTLSVerify {
		origin["noTLSVerify"] = true
	}
	if len(origin) > 0 {
		rule.OriginRequest = origin
	}
	cfg, err := cl.GetTunnelConfig(ctx, tid)
	if err != nil {
		return res, err
	}
	cfg.Ingress = cloudflare.UpsertIngress(cfg.Ingress, rule)
	if err := cl.PutTunnelConfig(ctx, tid, cfg); err != nil {
		return res, err
	}
	res.Ingress = cfg.Ingress

	if req.CreateDNS != nil && !*req.CreateDNS {
		return res, nil
	}
	zoneID := strings.TrimSpace(req.ZoneID)
	if zoneID == "" {
		zones, err := cl.ListZones(ctx)
		if err != nil {
			res.DNSError = err.Error()
			return res, nil
		}
		z, found := cloudflare.ZoneForHostname(zones, req.Hostname)
		if !found {
			res.DNSError = "no Cloudflare zone matches " + req.Hostname + "; add the CNAME manually"
			return res, nil
		}
		zoneID = z.ID
	}
	ens, err := cl.EnsureTunnelCNAME(ctx, zoneID, req.Hostname, tid, req.OverwriteDNS)
	if err != nil {
		res.DNSError = err.Error()
		res.DNSConflict = errors.Is(err, cloudflare.ErrDNSConflict)
		return res, nil
	}
	res.DNS = &ens
	return res, nil
}

func (s *Server) handleCFAddHostname(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	cl, acc, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	var req cfHostnameReq
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	ctx, cancel := cfCtx(r)
	defer cancel()
	res, err := s.cfAddHostname(ctx, cl, r.PathValue("tid"), req)
	if err != nil {
		cfFail(w, err)
		return
	}
	cfAudit(r, map[string]any{"account": acc.ID, "tunnel": r.PathValue("tid"), "hostname": req.Hostname, "service": req.Service, "dns_error": res.DNSError})
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handleCFRemoveHostname(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	cl, acc, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	host := strings.ToLower(strings.TrimSpace(q.Get("hostname")))
	if err := cloudflare.ValidateHostname(host); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	tid := r.PathValue("tid")
	ctx, cancel := cfCtx(r)
	defer cancel()
	cfg, err := cl.GetTunnelConfig(ctx, tid)
	if err != nil {
		cfFail(w, err)
		return
	}
	next, removed := cloudflare.RemoveIngress(cfg.Ingress, host, q.Get("path"))
	if !removed {
		auth.WriteJSON(w, 404, 40404, nil, "hostname is not configured on this tunnel")
		return
	}
	cfg.Ingress = next
	if err := cl.PutTunnelConfig(ctx, tid, cfg); err != nil {
		cfFail(w, err)
		return
	}
	dnsRemoved := 0
	if q.Get("delete_dns") == "1" {
		zoneID := strings.TrimSpace(q.Get("zone_id"))
		if zoneID == "" {
			if zones, zerr := cl.ListZones(ctx); zerr == nil {
				if z, found := cloudflare.ZoneForHostname(zones, host); found {
					zoneID = z.ID
				}
			}
		}
		if zoneID != "" {
			if recs, lerr := cl.ListDNSRecords(ctx, zoneID, cloudflare.DNSFilter{Type: "CNAME", Name: host}); lerr == nil {
				for _, rec := range recs {
					if strings.EqualFold(rec.Content, cloudflare.TunnelCNAMETarget(tid)) && cl.DeleteDNSRecord(ctx, zoneID, rec.ID) == nil {
						dnsRemoved++
					}
				}
			}
		}
	}
	cfAudit(r, map[string]any{"account": acc.ID, "tunnel": tid, "hostname": host, "dns_removed": dnsRemoved})
	auth.WriteJSON(w, 200, 0, map[string]any{"ingress": next, "dns_removed": dnsRemoved}, "ok")
}

// ---- cloudflared deployment on nodes ----

func cfConnectorContainerName(tunnelID string) string {
	id := strings.ReplaceAll(tunnelID, "-", "")
	if len(id) > 12 {
		id = id[:12]
	}
	return "panel-cloudflared-" + id
}

// cfCloudflaredSpec is the Docker spec of a cloudflared connector. The token travels as an env var (not argv)
// so it does not show up in `ps` output.
func cfCloudflaredSpec(name, tunnelID, token string) docker.ContainerCreateSpec {
	return docker.ContainerCreateSpec{
		Name:          name,
		Image:         "cloudflare/cloudflared:latest",
		ForcePull:     true,
		Networks:      []docker.NetworkSpec{{Network: "host"}},
		Command:       []string{"tunnel", "--no-autoupdate", "run"},
		Env:           []string{"TUNNEL_TOKEN=" + token},
		RestartPolicy: docker.RestartPolicySpec{Name: "unless-stopped"},
		Labels:        map[string]string{"panel.managed": "cloudflared", "panel.cloudflare.tunnel": tunnelID},
	}
}

type cfDeployInfo struct {
	NodeID        string `json:"node_id"`
	Method        string `json:"method"`
	ContainerName string `json:"container_name,omitempty"`
	Task          any    `json:"task,omitempty"`
}

// cfDeployConnector installs cloudflared for a tunnel on a node. The systemd method reuses the existing
// cloudflared tunnel tool (one connector per node), the docker method runs one container per tunnel.
func (s *Server) cfDeployConnector(ctx context.Context, tunnel cloudflare.Tunnel, token, nodeID, method string) (cfDeployInfo, error) {
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		nodeID = "local"
	}
	method = strings.ToLower(strings.TrimSpace(method))
	if method == "" {
		method = "systemd"
	}
	if method != "systemd" && method != "docker" {
		return cfDeployInfo{}, errors.New("method must be systemd or docker")
	}
	info := cfDeployInfo{NodeID: nodeID, Method: method}
	title := "部署 cloudflared · " + tunnel.Name
	name := cfConnectorContainerName(tunnel.ID)
	if method == "docker" {
		info.ContainerName = name
	}

	if nodeID == "local" {
		var tsk any
		switch method {
		case "systemd":
			tsk = s.taskMgr.StartAsyncStreamContext("local", "install_engine", title, func(ctx context.Context, appendLog func(string)) error {
				if err := ctx.Err(); err != nil {
					return err
				}
				return s.tm.InstallTunnel("cloudflared", "TUNNEL_TOKEN="+token+"\n", "", appendLog)
			})
		case "docker":
			tsk = s.taskMgr.StartAsyncStreamContext("local", "install_engine", title, func(ctx context.Context, appendLog func(string)) error {
				_ = s.dm.RemoveContainer(name, true, false)
				appendLog("[cloudflared] starting container " + name + "\n")
				id, err := s.dm.CreateContainer(cfCloudflaredSpec(name, tunnel.ID, token))
				if err != nil {
					return err
				}
				appendLog("[cloudflared] container started: " + id + "\n")
				return nil
			})
		}
		info.Task = tsk
		return info, nil
	}

	node, err := s.hub.GetNode(nodeID)
	if err != nil {
		return info, fmt.Errorf("node %s not found", nodeID)
	}
	if node.Status != "online" {
		return info, fmt.Errorf("node %s is offline", node.Name)
	}
	hdr := map[string]string{"Content-Type": "application/json", "X-Confirm-Action": "true"}
	switch method {
	case "systemd":
		payload, _ := json.Marshal(map[string]string{"config_text": "TUNNEL_TOKEN=" + token + "\n"})
		resp, ferr := s.hub.ForwardWithOptions(ctx, nodeID, http.MethodPost, "/api/v1/tools/tunnels/cloudflared/install", hdr, payload, 30*time.Second)
		if ferr != nil {
			return info, ferr
		}
		if resp.Status >= 400 {
			return info, fmt.Errorf("node rejected the install request (HTTP %d): %s", resp.Status, cfRemoteMessage(resp.Body))
		}
		info.Task = cfRemoteData(resp.Body, nodeID)
	case "docker":
		_, _ = s.hub.ForwardWithOptions(ctx, nodeID, http.MethodDelete, "/api/v1/docker/containers/"+url.PathEscape(name)+"?force=1", hdr, nil, 30*time.Second)
		payload, _ := json.Marshal(cfCloudflaredSpec(name, tunnel.ID, token))
		resp, ferr := s.hub.ForwardWithOptions(ctx, nodeID, http.MethodPost, "/api/v1/docker/containers", hdr, payload, 180*time.Second)
		if ferr != nil {
			return info, ferr
		}
		if resp.Status >= 400 {
			return info, fmt.Errorf("node failed to start the container (HTTP %d): %s", resp.Status, cfRemoteMessage(resp.Body))
		}
		info.Task = cfRemoteData(resp.Body, nodeID)
	}
	return info, nil
}

func cfRemoteMessage(body []byte) string {
	var env struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &env) == nil && env.Message != "" {
		return env.Message
	}
	return strings.TrimSpace(string(body))
}

// cfRemoteData extracts the `data` of a node envelope and stamps task objects with their node id.
func cfRemoteData(body []byte, nodeID string) any {
	var env struct {
		Data map[string]any `json:"data"`
	}
	if json.Unmarshal(body, &env) != nil || env.Data == nil {
		return nil
	}
	if id, _ := env.Data["id"].(string); strings.HasPrefix(id, "tsk_") {
		env.Data["node_id"] = nodeID
	}
	return env.Data
}

func (s *Server) handleCFDeployTunnel(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	cl, acc, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	var req struct {
		NodeID string `json:"node_id"`
		Method string `json:"method"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	tid := r.PathValue("tid")
	ctx, cancel := cfCtx(r)
	defer cancel()
	tunnel, err := cl.GetTunnel(ctx, tid)
	if err != nil {
		cfFail(w, err)
		return
	}
	token, err := cl.TunnelToken(ctx, tid)
	if err != nil {
		cfFail(w, err)
		return
	}
	info, err := s.cfDeployConnector(ctx, tunnel, token, req.NodeID, req.Method)
	if err != nil {
		cfFail(w, err)
		return
	}
	_ = cloudflare.SaveConnector(s.st, cloudflare.Connector{AccountRef: acc.ID, TunnelID: tid, TunnelName: tunnel.Name, NodeID: info.NodeID, Method: info.Method, ContainerName: info.ContainerName})
	cfAudit(r, map[string]any{"account": acc.ID, "tunnel": tid, "node": info.NodeID, "method": info.Method})
	auth.WriteJSON(w, 200, 0, info, "ok")
}

// handleCFExpose is the one-click "expose through Tunnel" flow used from the Websites page:
// (create tunnel) → ingress rule → proxied CNAME → (deploy cloudflared on the node).
func (s *Server) handleCFExpose(w http.ResponseWriter, r *http.Request) {
	if !cfWrite(w, r) {
		return
	}
	cl, acc, ok := s.cfLoad(w, r)
	if !ok {
		return
	}
	var req struct {
		cfHostnameReq
		TunnelID    string `json:"tunnel_id"`
		TunnelName  string `json:"tunnel_name"`
		NodeID      string `json:"node_id"`
		Deploy      bool   `json:"deploy"`
		Method      string `json:"method"`
		ForceDeploy bool   `json:"force_deploy"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	ctx, cancel := cfCtx(r)
	defer cancel()

	var tunnel cloudflare.Tunnel
	var token string
	var err error
	steps := []string{}
	switch {
	case strings.TrimSpace(req.TunnelID) != "":
		if tunnel, err = cl.GetTunnel(ctx, req.TunnelID); err != nil {
			cfFail(w, err)
			return
		}
	case strings.TrimSpace(req.TunnelName) != "":
		if tunnel, token, err = cl.CreateTunnel(ctx, req.TunnelName); err != nil {
			cfFail(w, err)
			return
		}
		steps = append(steps, "tunnel_created")
	default:
		auth.WriteJSON(w, 400, 40001, nil, "tunnel_id or tunnel_name is required")
		return
	}

	hostRes, err := s.cfAddHostname(ctx, cl, tunnel.ID, req.cfHostnameReq)
	if err != nil {
		msg := err.Error()
		var ae *cloudflare.APIError
		if errors.As(err, &ae) {
			msg = "Cloudflare: " + ae.Message()
		}
		prefix := ""
		if len(steps) > 0 {
			prefix = "tunnel " + tunnel.ID + " was created, but "
		}
		auth.WriteJSON(w, 400, 40001, nil, prefix+"configuring the hostname failed: "+msg)
		return
	}
	steps = append(steps, "ingress_configured")
	if hostRes.DNS != nil {
		steps = append(steps, "dns_"+hostRes.DNS.Action)
	}

	var deploy *cfDeployInfo
	if req.Deploy {
		nodeID := strings.TrimSpace(req.NodeID)
		if nodeID == "" {
			nodeID = "local"
		}
		existing, _ := cloudflare.ListConnectors(s.st, acc.ID, tunnel.ID)
		already := false
		for _, c := range existing {
			if c.NodeID == nodeID {
				already = true
			}
		}
		if !already || req.ForceDeploy {
			if token == "" {
				if token, err = cl.TunnelToken(ctx, tunnel.ID); err != nil {
					cfFail(w, err)
					return
				}
			}
			info, derr := s.cfDeployConnector(ctx, tunnel, token, nodeID, req.Method)
			if derr != nil {
				auth.WriteJSON(w, 400, 40001, nil, "ingress and DNS are configured, but deploying cloudflared failed: "+derr.Error())
				return
			}
			_ = cloudflare.SaveConnector(s.st, cloudflare.Connector{AccountRef: acc.ID, TunnelID: tunnel.ID, TunnelName: tunnel.Name, NodeID: info.NodeID, Method: info.Method, ContainerName: info.ContainerName})
			deploy = &info
			steps = append(steps, "cloudflared_deployed")
		} else {
			steps = append(steps, "cloudflared_already_deployed")
		}
	}
	cfAudit(r, map[string]any{"account": acc.ID, "tunnel": tunnel.ID, "hostname": req.Hostname, "service": req.Service, "steps": strings.Join(steps, ",")})
	auth.WriteJSON(w, 200, 0, map[string]any{
		"tunnel":   tunnel,
		"hostname": hostRes,
		"deploy":   deploy,
		"steps":    steps,
		"url":      "https://" + strings.ToLower(strings.TrimSpace(req.Hostname)),
	}, "ok")
}
