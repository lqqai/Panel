package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"github.com/gorilla/websocket"
	cryptossh "golang.org/x/crypto/ssh"
	"panel/internal/agentcore/disk"
	"panel/internal/agentcore/docker"
	"panel/internal/agentcore/process"
	sshmgr "panel/internal/agentcore/ssh"
	"panel/internal/auth"
	"panel/internal/provider"
	"panel/internal/server/nodehub"
)

// ==================== PROCESSES, SERVICES, DISKS & SWAP ====================

func (s *Server) handleListProcesses(w http.ResponseWriter, r *http.Request) {
	list, err := process.List(r.URL.Query().Get("q"))
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	if p, ok := auth.GetPrincipal(r); ok && p.IsViewer() || strings.EqualFold(r.Header.Get("X-Panel-Role"), "viewer") {
		for i := range list {
			list[i].Cmdline = redactCmdline(list[i].Cmdline)
		}
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleKillProcess(w http.ResponseWriter, r *http.Request) {
	pid, err := strconv.Atoi(r.PathValue("pid"))
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, "invalid pid")
		return
	}
	force := r.URL.Query().Get("force") == "1"
	if force && !auth.RequireConfirm(w, r) {
		return
	}
	if err := process.Kill(int32(pid), force); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleListServices(w http.ResponseWriter, r *http.Request) {
	showAll := r.URL.Query().Get("all") == "1" || strings.EqualFold(r.URL.Query().Get("all"), "true")
	q := r.URL.Query().Get("q")
	state := r.URL.Query().Get("state")
	list, err := process.ListSystemdUnits(showAll, q, state)
	if err != nil {
		// Fallback to OSProvider basic list if systemctl filtered call failed
		fallback, _ := s.prov.ListServices()
		auth.WriteJSON(w, 200, 0, fallback, "ok")
		return
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleServiceDaemonReload(w http.ResponseWriter, r *http.Request) {
	if err := process.RunServiceAction("", "daemon-reload"); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleServiceAction(w http.ResponseWriter, r *http.Request) {
	if err := process.RunServiceAction(r.PathValue("name"), r.PathValue("action")); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleGetServiceUnit(w http.ResponseWriter, r *http.Request) {
	txt, err := process.GetUnitFile(r.PathValue("name"))
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"content": txt}, "ok")
}

func (s *Server) handleServiceLogs(w http.ResponseWriter, r *http.Request) {
	unit := r.PathValue("name")
	isViewer := false
	if p, ok := auth.GetPrincipal(r); ok && p.IsViewer() {
		isViewer = true
	} else if strings.EqualFold(r.Header.Get("X-Panel-Role"), "viewer") {
		isViewer = true
	}
	if isViewer && (strings.HasPrefix(strings.ToLower(unit), "panel-server") || strings.HasPrefix(strings.ToLower(unit), "panel-agent")) {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "read-only role does not permit panel service logs")
		return
	}
	lines, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	if lines <= 0 {
		lines = 120
	}
	txt, _ := process.QueryJournal(process.JournalQuery{
		Unit:  unit,
		Lines: lines,
	})
	if isViewer {
		txt = redactLogSecrets(txt)
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"logs": txt}, "ok")
}

func (s *Server) handleQueryJournal(w http.ResponseWriter, r *http.Request) {
	unit := r.URL.Query().Get("unit")
	isViewer := false
	if p, ok := auth.GetPrincipal(r); ok && p.IsViewer() {
		isViewer = true
	} else if strings.EqualFold(r.Header.Get("X-Panel-Role"), "viewer") {
		isViewer = true
	}
	if isViewer && (strings.HasPrefix(strings.ToLower(unit), "panel-server") || strings.HasPrefix(strings.ToLower(unit), "panel-agent")) {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "read-only role does not permit panel service logs")
		return
	}
	lines, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	txt, err := process.QueryJournal(process.JournalQuery{
		Unit:     unit,
		Priority: r.URL.Query().Get("priority"),
		Since:    r.URL.Query().Get("since"),
		Lines:    lines,
		Grep:     r.URL.Query().Get("grep"),
		Reverse:  r.URL.Query().Get("reverse") == "1" || strings.EqualFold(r.URL.Query().Get("reverse"), "true"),
	})
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if isViewer {
		txt = redactLogSecrets(txt)
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"logs": txt}, "ok")
}

func (s *Server) handleCreateCustomService(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name      string `json:"name"`
		WorkDir   string `json:"work_dir"`
		ExecStart string `json:"exec_start"`
		User      string `json:"user"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := s.prov.CreateCustomService(req.Name, req.WorkDir, req.ExecStart, req.User); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleDeleteCustomService(w http.ResponseWriter, r *http.Request) {
	if err := s.prov.DeleteCustomService(r.PathValue("name")); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleDiskMounts(w http.ResponseWriter, r *http.Request) {
	mounts, _ := disk.Mounts(s.prov)
	swapOn, swapTotal, swapLabel := s.prov.SwapStatus()
	auth.WriteJSON(w, 200, 0, map[string]any{
		"mounts":      mounts,
		"swap_active": swapOn,
		"swap_bytes":  swapTotal,
		"swap_label":  swapLabel,
	}, "ok")
}

func (s *Server) handleDiskAnalyze(w http.ResponseWriter, r *http.Request) {
	items, err := disk.Analyze(r.URL.Query().Get("path"))
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, items, "ok")
}

func (s *Server) handleDiskSwap(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"` // create | remove
		SizeGB int    `json:"size_gb"`
	}
	_ = decodeBody(r, &req)
	var out string
	var err error
	if req.Action == "remove" {
		out, err = s.prov.SwapRemove()
	} else {
		out, err = s.prov.SwapCreate(req.SizeGB)
	}
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"message": out}, "ok")
}

func (s *Server) handleDiskCleanScan(w http.ResponseWriter, r *http.Request) {
	auth.WriteJSON(w, 200, 0, disk.ScanGarbage(s.st.DataDir), "ok")
}

func (s *Server) handleDiskCleanExec(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []string `json:"ids"`
	}
	_ = decodeBody(r, &req)
	freed := disk.ExecuteCleanWithStore(s.st, s.st.DataDir, req.IDs)
	auth.WriteJSON(w, 200, 0, map[string]int64{"freed_bytes": freed}, "ok")
}

// ==================== SSH & WEBSOCKET TERMINALS ====================

func (s *Server) handleListSSHKeys(w http.ResponseWriter, r *http.Request) {
	list, _ := s.sshm.ListKeys()
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleGenSSHKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name       string `json:"name"`
		Algo       string `json:"algorithm"`
		PrivateKey string `json:"private_key"`
		Passphrase string `json:"passphrase"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	var k sshmgr.KeyItem
	var err error
	if strings.TrimSpace(req.PrivateKey) != "" {
		k, err = s.sshm.ImportKey(req.Name, req.PrivateKey, req.Passphrase)
	} else {
		k, err = s.sshm.GenerateKey(req.Name, req.Algo)
	}
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, k, "ok")
}

func (s *Server) handleAuthorizeSSHKey(w http.ResponseWriter, r *http.Request) {
	pub, err := s.sshm.GetPublicKey(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, sshmgr.ErrKeyNotFound) {
			auth.WriteJSON(w, http.StatusNotFound, 40404, nil, err.Error())
			return
		}
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	nodeID := strings.TrimSpace(r.Header.Get("X-Node-ID"))
	if nodeID != "" && nodeID != "local" && !s.isAgentMode {
		payload, _ := json.Marshal(map[string]string{"public_key": pub})
		resp, ferr := s.hub.ForwardWithOptions(r.Context(), nodeID, http.MethodPost, "/api/v1/ssh/authorize-pubkey", map[string]string{"Content-Type": "application/json"}, payload, 15*time.Second)
		if ferr != nil {
			auth.WriteJSON(w, http.StatusBadGateway, 50201, nil, ferr.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		status := resp.Status
		if status == 0 {
			status = http.StatusOK
		}
		w.WriteHeader(status)
		_, _ = w.Write(resp.Body)
		return
	}
	akPath, err := s.sshm.AuthorizePublicKey(pub)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"path": akPath}, "ok")
}

func (s *Server) handleAuthorizeSSHPublicKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PublicKey string `json:"public_key"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	akPath, err := s.sshm.AuthorizePublicKey(req.PublicKey)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"path": akPath}, "ok")
}

func (s *Server) handleRevealSSHPrivateKey(w http.ResponseWriter, r *http.Request) {
	if p, ok := auth.GetPrincipal(r); !ok || !p.IsAdmin() || strings.EqualFold(r.Header.Get("X-Panel-Role"), "viewer") {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "admin role required to reveal SSH private key")
		return
	}
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := r.PathValue("id")
	name, priv, pass, err := s.sshm.RevealPrivateKey(id)
	if err != nil {
		if errors.Is(err, sshmgr.ErrKeyNotFound) {
			auth.WriteJSON(w, http.StatusNotFound, 40404, nil, err.Error())
			return
		}
		auth.WriteJSON(w, http.StatusInternalServerError, 50001, nil, err.Error())
		return
	}
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "security", "local", "ssh", "ssh_key_reveal_private", fmt.Sprintf("%s (%s)", name, id), s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "")
	w.Header().Set("Cache-Control", "no-store")
	auth.WriteJSON(w, 200, 0, map[string]any{
		"id":             id,
		"name":           name,
		"private_key":    priv,
		"has_passphrase": pass != "",
	}, "ok")
}

func (s *Server) handleDeleteSSHKey(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	_ = s.sshm.DeleteKey(r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleListSSHHosts(w http.ResponseWriter, r *http.Request) {
	list, _ := s.sshm.ListHosts()
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleSaveSSHHost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		sshmgr.HostItem
		Password string `json:"password"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if id := strings.TrimSpace(r.PathValue("id")); id != "" {
		req.HostItem.ID = id
	}
	h, err := s.sshm.SaveHost(req.HostItem, req.Password)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, h, "ok")
}

func (s *Server) handleDeleteSSHHost(w http.ResponseWriter, r *http.Request) {
	_ = s.sshm.DeleteHost(r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleListSSHKnownHosts(w http.ResponseWriter, r *http.Request) {
	list, err := s.sshm.ListKnownHosts()
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleDeleteSSHKnownHost(w http.ResponseWriter, r *http.Request) {
	hp, _ := url.PathUnescape(r.PathValue("host"))
	if err := s.sshm.ResetKnownHost(hp); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleGetSSHDConfig(w http.ResponseWriter, r *http.Request) {
	cfg, _ := s.prov.ReadSSHDConfig()
	auth.WriteJSON(w, 200, 0, cfg, "ok")
}

func (s *Server) handlePutSSHDConfig(w http.ResponseWriter, r *http.Request) {
	var cfg provider.SSHDConfig
	if err := decodeBody(r, &cfg); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := s.prov.WriteSSHDConfig(cfg); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func bridgeAgentStreamWS(conn *websocket.Conn, st *nodehub.AgentStream, binary bool, rec ...*sshRecorder) {
	var r *sshRecorder
	if len(rec) > 0 {
		r = rec[0]
	}
	defer st.Close()
	go func() {
		mt := websocket.TextMessage
		if binary {
			mt = websocket.BinaryMessage
		}
		for chunk := range st.Recv() {
			if r != nil {
				r.RecordOutput(chunk)
			}
			if conn.WriteMessage(mt, chunk) != nil {
				_ = st.Close()
				return
			}
		}
		_ = conn.Close()
	}()

	for {
		mt, msg, rerr := conn.ReadMessage()
		if rerr != nil {
			return
		}
		if binary && mt == websocket.TextMessage && strings.HasPrefix(string(msg), "{") {
			var ctrl struct {
				Type string `json:"type"`
				Cols int    `json:"cols"`
				Rows int    `json:"rows"`
			}
			if json.Unmarshal(msg, &ctrl) == nil && ctrl.Type == "resize" && ctrl.Rows > 0 && ctrl.Cols > 0 {
				if r != nil {
					r.RecordResize(ctrl.Cols, ctrl.Rows)
				}
				_ = st.Resize(ctrl.Cols, ctrl.Rows)
				continue
			}
		}
		if binary {
			if r != nil {
				r.RecordInput(msg)
			}
			_ = st.Send(msg)
		}
	}
}

func (s *Server) handleSSHTerminalWS(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgradeWS(w, r)
	if err != nil {
		return
	}
	defer conn.Close()

	_, uname := s.actor(r)
	clientIP := s.authSvc.ClientIP(r)

	if hostID := strings.TrimSpace(r.URL.Query().Get("host_id")); hostID != "" {
		rec := s.newSSHRecorder("local", uname, "ssh:"+hostID, clientIP)
		defer rec.Close()
		client, derr := s.sshm.DialHost(hostID)
		if derr != nil {
			_ = conn.WriteMessage(websocket.TextMessage, []byte("SSH dial error: "+derr.Error()+"\r\n"))
			return
		}
		defer client.Close()
		sess, serr := client.NewSession()
		if serr != nil {
			_ = conn.WriteMessage(websocket.TextMessage, []byte("SSH session error: "+serr.Error()+"\r\n"))
			return
		}
		defer sess.Close()
		modes := cryptossh.TerminalModes{cryptossh.ECHO: 1, cryptossh.TTY_OP_ISPEED: 14400, cryptossh.TTY_OP_OSPEED: 14400}
		_ = sess.RequestPty("xterm-256color", 24, 80, modes)
		stdin, _ := sess.StdinPipe()
		stdout, _ := sess.StdoutPipe()
		sess.Stderr = sess.Stdout
		if err := sess.Shell(); err != nil {
			_ = conn.WriteMessage(websocket.TextMessage, []byte("SSH shell error: "+err.Error()+"\r\n"))
			return
		}
		go func() {
			buf := make([]byte, 4096)
			for {
				n, rerr := stdout.Read(buf)
				if n > 0 {
					rec.RecordOutput(buf[:n])
					_ = conn.WriteMessage(websocket.BinaryMessage, buf[:n])
				}
				if rerr != nil {
					_ = conn.Close()
					return
				}
			}
		}()
		for {
			mt, msg, rerr := conn.ReadMessage()
			if rerr != nil {
				return
			}
			if mt == websocket.TextMessage && strings.HasPrefix(string(msg), "{") {
				var ctrl struct {
					Type string `json:"type"`
					Cols int    `json:"cols"`
					Rows int    `json:"rows"`
				}
				if json.Unmarshal(msg, &ctrl) == nil && ctrl.Type == "resize" && ctrl.Rows > 0 && ctrl.Cols > 0 {
					rec.RecordResize(ctrl.Cols, ctrl.Rows)
					_ = sess.WindowChange(ctrl.Rows, ctrl.Cols)
					continue
				}
			}
			rec.RecordInput(msg)
			_, _ = stdin.Write(msg)
		}
	}

	if nodeID := strings.TrimSpace(r.URL.Query().Get("node_id")); nodeID != "" && nodeID != "local" {
		rec := s.newSSHRecorder(nodeID, uname, "node:"+nodeID, clientIP)
		defer rec.Close()
		st, oerr := s.hub.OpenStream(nodeID, "pty", r.URL.Query().Get("cwd"))
		if oerr != nil {
			_ = conn.WriteMessage(websocket.TextMessage, []byte("remote PTY error: "+oerr.Error()+"\r\n"))
			return
		}
		bridgeAgentStreamWS(conn, st, true, rec)
		return
	}

	rec := s.newSSHRecorder("local", uname, "local-pty", clientIP)
	defer rec.Close()
	ptySess, err := s.prov.SpawnPTYInDir(r.URL.Query().Get("cwd"))
	if err != nil {
		_ = conn.WriteMessage(websocket.TextMessage, []byte("PTY error: "+err.Error()+"\r\n"))
		return
	}
	defer ptySess.Close()
	bridgePTYWS(conn, ptySess, rec)
}

func bridgePTYWS(conn *websocket.Conn, ptySess provider.PTYSession, rec ...*sshRecorder) {
	var r *sshRecorder
	if len(rec) > 0 {
		r = rec[0]
	}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, rerr := ptySess.Read(buf)
			if n > 0 {
				if r != nil {
					r.RecordOutput(buf[:n])
				}
				_ = conn.WriteMessage(websocket.BinaryMessage, buf[:n])
			}
			if rerr != nil {
				_ = conn.Close()
				return
			}
		}
	}()

	for {
		mt, msg, rerr := conn.ReadMessage()
		if rerr != nil {
			return
		}
		if mt == websocket.TextMessage && strings.HasPrefix(string(msg), "{") {
			var ctrl struct {
				Type string `json:"type"`
				Cols uint16 `json:"cols"`
				Rows uint16 `json:"rows"`
			}
			if json.Unmarshal(msg, &ctrl) == nil && ctrl.Type == "resize" {
				if r != nil {
					r.RecordResize(int(ctrl.Cols), int(ctrl.Rows))
				}
				_ = ptySess.Resize(ctrl.Cols, ctrl.Rows)
				continue
			}
		}
		if r != nil {
			r.RecordInput(msg)
		}
		_, _ = ptySess.Write(msg)
	}
}

func (s *Server) handleDockerLogsWS(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgradeWS(w, r)
	if err != nil {
		return
	}
	defer conn.Close()
	id, verr := docker.ValidateContainerRef(r.PathValue("id"))
	if verr != nil {
		_ = conn.WriteMessage(websocket.TextMessage, []byte("invalid container id"))
		return
	}
	if nodeID := strings.TrimSpace(r.URL.Query().Get("node_id")); nodeID != "" && nodeID != "local" {
		st, oerr := s.hub.OpenStream(nodeID, "docker_logs", id)
		if oerr != nil {
			_ = conn.WriteMessage(websocket.TextMessage, []byte("remote logs error: "+oerr.Error()))
			return
		}
		bridgeAgentStreamWS(conn, st, false)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	go func() {
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				cancel()
				return
			}
		}
	}()

	cmd := exec.CommandContext(ctx, "docker", "logs", "-f", "--tail", "200", id)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		logs, _ := s.dm.ContainerLogs(id, 200)
		_ = conn.WriteMessage(websocket.TextMessage, []byte(logs))
		return
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		_ = conn.WriteMessage(websocket.TextMessage, []byte("logs error: "+err.Error()))
		return
	}
	buf := make([]byte, 4096)
	for {
		n, rerr := stdout.Read(buf)
		if n > 0 {
			safe := strings.ToValidUTF8(string(buf[:n]), "\ufffd")
			if conn.WriteMessage(websocket.TextMessage, []byte(safe)) != nil {
				cancel()
				break
			}
		}
		if rerr != nil {
			break
		}
	}
	_ = cmd.Wait()
}

func (s *Server) handleDockerExecWS(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgradeWS(w, r)
	if err != nil {
		return
	}
	defer conn.Close()
	id, verr := docker.ValidateContainerRef(r.PathValue("id"))
	if verr != nil {
		_ = conn.WriteMessage(websocket.TextMessage, []byte("invalid container id\r\n"))
		return
	}
	if nodeID := strings.TrimSpace(r.URL.Query().Get("node_id")); nodeID != "" && nodeID != "local" {
		st, oerr := s.hub.OpenStream(nodeID, "docker_exec", id)
		if oerr != nil {
			_ = conn.WriteMessage(websocket.TextMessage, []byte("remote docker exec error: "+oerr.Error()+"\r\n"))
			return
		}
		bridgeAgentStreamWS(conn, st, true)
		return
	}
	ptySess, err := s.prov.SpawnExecPTY("docker", "exec", "-it", id, "/bin/sh", "-c", "command -v bash >/dev/null 2>&1 && exec bash || exec sh")
	if err != nil {
		_ = conn.WriteMessage(websocket.TextMessage, []byte("docker exec error: "+err.Error()+"\r\n"))
		return
	}
	defer ptySess.Close()
	bridgePTYWS(conn, ptySess)
}

func (s *Server) handleDockerStackLogsWS(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgradeWS(w, r)
	if err != nil {
		return
	}
	defer conn.Close()
	stackRef := strings.TrimSpace(r.PathValue("id"))
	if stackRef == "" {
		_ = conn.WriteMessage(websocket.TextMessage, []byte("invalid stack id"))
		return
	}
	if nodeID := strings.TrimSpace(r.URL.Query().Get("node_id")); nodeID != "" && nodeID != "local" {
		st, oerr := s.hub.OpenStream(nodeID, "docker_stack_logs", stackRef)
		if oerr != nil {
			_ = conn.WriteMessage(websocket.TextMessage, []byte("remote stack logs error: "+oerr.Error()))
			return
		}
		bridgeAgentStreamWS(conn, st, false)
		return
	}
	composeFile, cerr := s.dm.StackComposeFile(stackRef)
	if cerr != nil {
		_ = conn.WriteMessage(websocket.TextMessage, []byte("compose stack error: "+cerr.Error()))
		return
	}
	if !s.dm.Available() {
		_ = conn.WriteMessage(websocket.TextMessage, []byte("[panel] docker is not available on this host\n"))
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go func() {
		for {
			if _, _, rerr := conn.ReadMessage(); rerr != nil {
				cancel()
				return
			}
		}
	}()
	cmd := exec.CommandContext(ctx, "docker", "compose", "-f", composeFile, "logs", "-f", "--tail", "200", "--no-color")
	stdout, perr := cmd.StdoutPipe()
	if perr != nil {
		_ = conn.WriteMessage(websocket.TextMessage, []byte("compose logs error: "+perr.Error()))
		return
	}
	cmd.Stderr = cmd.Stdout
	if serr := cmd.Start(); serr != nil {
		_ = conn.WriteMessage(websocket.TextMessage, []byte("compose logs error: "+serr.Error()))
		return
	}
	buf := make([]byte, 4096)
	for {
		n, rerr := stdout.Read(buf)
		if n > 0 {
			safe := strings.ToValidUTF8(string(buf[:n]), "\ufffd")
			if conn.WriteMessage(websocket.TextMessage, []byte(safe)) != nil {
				cancel()
				break
			}
		}
		if rerr != nil {
			break
		}
	}
	_ = cmd.Wait()
}

