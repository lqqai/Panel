package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"panel/internal/auth"
	"panel/internal/server/nodehub"
	"panel/internal/vault"
)

func (s *Server) syncNodeConfig(nid string) {
	if nid == "" || nid == "local" {
		return
	}
	region := s.st.GetSetting("network_region")
	pubIP := ""
	if n, err := s.hub.GetNode(nid); err == nil {
		if n.RegionMode == "global" || n.RegionMode == "cn" {
			region = n.RegionMode
		}
		pubIP = strings.TrimSpace(n.PublicIP)
	}
	proxyURL := s.st.GetSetting("outbound_proxy")
	var adminHash string
	_ = s.st.DB.QueryRow(`SELECT password_hash FROM users WHERE username='admin' LIMIT 1`).Scan(&adminHash)
	entCode := strings.Trim(strings.TrimSpace(s.st.GetSetting("entrance_code")), "/")
	payload, _ := json.Marshal(map[string]any{
		"network_region":      region,
		"outbound_proxy":      proxyURL,
		"admin_password_hash": adminHash,
		"entrance_code":       entCode,
		"public_ip":           pubIP,
	})
	_, _ = s.hub.ForwardWithOptions(context.Background(), nid, http.MethodPost, "/api/v1/agent/config-sync", map[string]string{"Content-Type": "application/json"}, payload, 10*time.Second)
}

func (s *Server) syncAllOnlineNodesConfig() {
	if s.isAgentMode {
		return
	}
	if nodes, nerr := s.hub.ListNodes(); nerr == nil {
		for _, n := range nodes {
			if !n.IsLocal && n.Status == "online" {
				go s.syncNodeConfig(n.ID)
			}
		}
	}
}

func isNodeProxyBypass(path string) bool {
	if path == "/api/v1/security/baseline" {
		return true
	}
	if strings.HasPrefix(path, "/api/v1/websites/") && (strings.HasSuffix(path, "/ssl") || strings.HasSuffix(path, "/quick-https")) {
		return true
	}
	prefixes := []string{
		"/api/v1/nodes",
		"/api/v1/fleet",
		"/api/v1/auth",
		"/api/v1/settings",
		"/api/v1/wg",
		"/api/v1/forwards",
		"/api/v1/ai",
		"/api/v1/tools/nodequality",
		"/api/v1/tools/iperf3",
		"/api/v1/system",
		"/api/v1/audits",
		"/api/v1/notifications",
		"/api/v1/monitors",
		"/api/v1/ssh/known-hosts",
		"/api/v1/ddns",
		"/api/v1/snippets",
		"/api/v1/security/ip-blacklist",
		"/api/v1/certs",
		"/api/v1/dns",
		"/api/v1/cloudflare",
		"/api/v1/storages",
		"/api/v1/backups",
		"/api/v1/apps",
		"/api/v1/deploys",
		"/api/v1/ssh/keys",
		"/api/v1/ssh/hosts",
		"/api/v1/files/transfer-node",
		"/api/v1/files/shares",
		"/api/v1/security/ssh-recordings",
		"/api/v1/mobile/",
		"/api/v1/tasks",
		"/api/v1/crons",
		"/api/v1/metrics/prometheus",
	}
	for _, pre := range prefixes {
		if strings.HasPrefix(path, pre) {
			return true
		}
	}
	return false
}

func isStreamProxyPath(path string) bool {
	if path == "/api/v1/files/upload" ||
		path == "/api/v1/files/download" ||
		path == "/api/v1/docker/images/import" ||
		path == "/api/v1/docker/images/export" {
		return true
	}
	if strings.HasPrefix(path, "/api/v1/databases/servers/") && (strings.HasSuffix(path, "/export") || strings.HasSuffix(path, "/import")) {
		return true
	}
	if strings.HasPrefix(path, "/api/v1/websites/") && strings.HasSuffix(path, "/deploy-zip") {
		return true
	}
	if strings.HasPrefix(path, "/api/v1/docker/containers/") && (strings.HasSuffix(path, "/files/download") || strings.HasSuffix(path, "/files/upload")) {
		return true
	}
	return false
}

func rpcTimeoutForPath(path string) time.Duration {
	switch {
	case strings.HasPrefix(path, "/api/v1/crons/") && strings.HasSuffix(path, "/run"):
		return 310 * time.Second
	case strings.HasPrefix(path, "/api/v1/host/exec") || strings.HasPrefix(path, "/api/v1/agent/self-upgrade"):
		return 150 * time.Second
	case path == "/api/v1/waf/geo/refresh":
		return 150 * time.Second
	case strings.HasPrefix(path, "/api/v1/swarm/stacks") || path == "/api/v1/k3s/apply":
		return 90 * time.Second
	case strings.HasPrefix(path, "/api/v1/security/cve"):
		return 120 * time.Second
	case strings.HasPrefix(path, "/api/v1/host/packages") || path == "/api/v1/tools/diag":
		return 90 * time.Second
	default:
		return 25 * time.Second
	}
}

func (s *Server) withNodeProxy(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		nodeID := strings.TrimSpace(r.Header.Get("X-Node-ID"))
		if nodeID == "" && r.Method == http.MethodGet {
			if qn := strings.TrimSpace(r.URL.Query().Get("node_id")); qn != "" {
				nodeID = qn
			}
		}
		if nodeID == "" || nodeID == "local" || isNodeProxyBypass(r.URL.Path) {
			next(w, r)
			return
		}

		fwdHeaders := make(map[string]string)
		for _, hk := range []string{"Content-Type", "X-Confirm-Action", "Accept", "Range"} {
			if hv := r.Header.Get(hk); hv != "" {
				fwdHeaders[hk] = hv
			}
		}
		if p, ok := auth.GetPrincipal(r); ok && p != nil {
			fwdHeaders["X-Panel-Role"] = auth.NormalizeRole(p.Role)
			fwdHeaders["X-Panel-Client-IP"] = s.authSvc.ClientIP(r)
			if allow := p.AllowedContainersForNode(nodeID); len(allow) > 0 {
				fwdHeaders["X-Panel-Container-Scope"] = strings.Join(allow, ",")
			}
		}

		if isStreamProxyPath(r.URL.Path) {
			s.proxyHTTPStream(w, r, nodeID, fwdHeaders)
			return
		}

		const maxRPCReq = 16 << 20
		var body []byte
		if r.Body != nil {
			var rerr error
			body, rerr = io.ReadAll(io.LimitReader(r.Body, maxRPCReq+1))
			if rerr != nil {
				auth.WriteJSON(w, 400, 40001, nil, rerr.Error())
				return
			}
			if len(body) > maxRPCReq {
				auth.WriteJSON(w, http.StatusRequestEntityTooLarge, 41301, nil, "request body too large (max 16 MiB)")
				return
			}
		}
		resp, err := s.hub.ForwardWithOptions(r.Context(), nodeID, r.Method, r.URL.RequestURI(), fwdHeaders, body, rpcTimeoutForPath(r.URL.Path))
		if err != nil {
			auth.WriteJSON(w, http.StatusBadGateway, 50201, nil, err.Error())
			return
		}
		for _, hk := range []string{"Content-Type", "Content-Disposition", "Content-Length", "Content-Security-Policy", "X-Content-Type-Options"} {
			if hv := resp.Headers[hk]; hv != "" {
				w.Header().Set(hk, hv)
			}
		}
		if w.Header().Get("Content-Type") == "" {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
		}
		status := resp.Status
		if status == 0 {
			status = http.StatusOK
		}
		outBody := resp.Body
		if status == http.StatusOK && len(outBody) > 0 && strings.Contains(string(outBody), `"tsk_"`) {
			var env map[string]any
			if json.Unmarshal(outBody, &env) == nil {
				if dm, ok := env["data"].(map[string]any); ok {
					if tid, _ := dm["id"].(string); strings.HasPrefix(tid, "tsk_") {
						if curNode, _ := dm["node_id"].(string); curNode == "" || curNode == "local" {
							dm["node_id"] = nodeID
							if patched, merr := json.Marshal(env); merr == nil {
								outBody = patched
								w.Header().Del("Content-Length")
							}
						}
					}
				}
			}
		}
		w.WriteHeader(status)
		_, _ = w.Write(outBody)
	}
}

func (s *Server) proxyHTTPStream(w http.ResponseWriter, r *http.Request, nodeID string, fwdHeaders map[string]string) {
	st, err := s.hub.OpenHTTPStream(nodeID, r.Method, r.URL.RequestURI(), fwdHeaders)
	if err != nil {
		auth.WriteJSON(w, http.StatusBadGateway, 50201, nil, err.Error())
		return
	}
	defer st.Close()

	// Pipe request body to remote agent in 256 KiB chunks
	go func() {
		if r.Body != nil {
			buf := make([]byte, 256*1024)
			for {
				n, rerr := r.Body.Read(buf)
				if n > 0 {
					if serr := st.Send(buf[:n]); serr != nil {
						return
					}
				}
				if rerr != nil {
					break
				}
			}
		}
		_ = st.SendEOF()
	}()

	var head nodehub.RPCResponse
	select {
	case h, ok := <-st.Head():
		if !ok {
			auth.WriteJSON(w, http.StatusBadGateway, 50201, nil, "agent stream closed before response")
			return
		}
		head = h
	case <-r.Context().Done():
		return
	case <-time.After(10 * time.Minute):
		auth.WriteJSON(w, http.StatusGatewayTimeout, 50401, nil, "agent stream response timeout")
		return
	}
	if head.Error != "" && head.Status == 0 {
		auth.WriteJSON(w, http.StatusBadGateway, 50201, nil, head.Error)
		return
	}
	for _, hk := range []string{"Content-Type", "Content-Disposition", "Content-Length", "Content-Security-Policy", "X-Content-Type-Options"} {
		if hv := head.Headers[hk]; hv != "" {
			w.Header().Set(hk, hv)
		}
	}
	status := head.Status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	fl, _ := w.(http.Flusher)
	for {
		select {
		case chunk, ok := <-st.Recv():
			if !ok {
				return
			}
			if _, werr := w.Write(chunk); werr != nil {
				return
			}
			if fl != nil {
				fl.Flush()
			}
		case <-r.Context().Done():
			return
		}
	}
}

func decodeBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	if ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type"))); ct != "" && !strings.HasPrefix(ct, "application/json") {
		return errors.New("Content-Type must be application/json")
	}
	const maxJSONBody = 8 << 20
	dec := json.NewDecoder(io.LimitReader(r.Body, maxJSONBody+1))
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra [1]byte
	_, _ = dec.Buffered().Read(extra[:])
	if n, _ := r.Body.Read(extra[:]); n > 0 {
		return errors.New("request body too large (max 8 MiB)")
	}
	return nil
}

func serveSafeAttachment(w http.ResponseWriter, r *http.Request, filePath, downloadName string) {
	filePath = strings.TrimSpace(filePath)
	if filePath == "" {
		auth.WriteJSON(w, 400, 40001, nil, "path is required")
		return
	}
	f, err := os.Open(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			auth.WriteJSON(w, 404, 40404, nil, "file not found")
			return
		}
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if fi.IsDir() {
		auth.WriteJSON(w, 400, 40001, nil, "cannot download directory")
		return
	}
	name := strings.TrimSpace(downloadName)
	if name == "" {
		name = filepath.Base(filePath)
	}
	name = strings.NewReplacer("\r", "", "\n", "", `"`, "", `\`, "_", "/", "_").Replace(filepath.Base(name))
	if name == "" || name == "." || name == ".." {
		name = "download.bin"
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s", name, url.PathEscape(name)))
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "", fi.ModTime(), f)
}

func newID(prefix string) string {
	return prefix + "_" + vault.RandomHex(6)
}
