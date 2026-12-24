package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"panel/internal/agentcore/disk"
	"panel/internal/agentcore/forward"
	"panel/internal/agentcore/hostsys"
	"panel/internal/agentcore/traffic"
	"panel/internal/auth"
	"panel/internal/server/monitors"
	"panel/internal/vault"
)

// ==================== HOST SYSTEM, NETWORK INTERFACES, TRAFFIC & FORWARDS ====================

func (s *Server) handleUpdateForward(w http.ResponseWriter, r *http.Request) {
	var rule forward.Rule
	if err := decodeBody(r, &rule); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	updated, err := s.fw.Update(r.PathValue("id"), rule)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	s.syncAllForwards()
	auth.WriteJSON(w, 200, 0, updated, "ok")
}

func (s *Server) handleNetworkInterfaces(w http.ResponseWriter, r *http.Request) {
	auth.WriteJSON(w, 200, 0, hostsys.NetworkInfo(), "ok")
}

func (s *Server) handleTrafficSummary(w http.ResponseWriter, r *http.Request) {
	auth.WriteJSON(w, 200, 0, s.trf.Summary(), "ok")
}

func (s *Server) handleTrafficSaveConfig(w http.ResponseWriter, r *http.Request) {
	var cfg traffic.Config
	if err := decodeBody(r, &cfg); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	saved, err := s.trf.SaveConfig(cfg)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	limitGB := 0.0
	if saved.Enabled && saved.LimitGB > 0 {
		limitGB = saved.LimitGB
	}
	_, _ = s.st.DB.Exec(`UPDATE nodes SET traffic_limit_gb=?, traffic_reset_day=?, traffic_mode=? WHERE id='local'`,
		limitGB, saved.ResetDay, saved.Mode)
	auth.WriteJSON(w, 200, 0, saved, "ok")
}

func (s *Server) handleTrafficReset(w http.ResponseWriter, r *http.Request) {
	if err := s.trf.ResetCurrentCycle(); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, s.trf.Summary(), "ok")
}

func (s *Server) handleGetHostSystem(w http.ResponseWriter, r *http.Request) {
	auth.WriteJSON(w, 200, 0, hostsys.GetSystemInfo(s.st), "ok")
}

func (s *Server) handlePutHostSystem(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Hostname string `json:"hostname"`
		Timezone string `json:"timezone"`
		NTP      *bool  `json:"ntp_enabled"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := hostsys.UpdateSystemInfo(s.st, req.Hostname, req.Timezone, req.NTP); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, hostsys.GetSystemInfo(s.st), "ok")
}

func (s *Server) handleGetNetworkFiles(w http.ResponseWriter, r *http.Request) {
	res, err := hostsys.ReadNetworkFiles(s.st)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handlePutNetworkFiles(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind    string `json:"kind"` // resolv | hosts
		Content string `json:"content"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	_, actor := s.actor(r)
	p, err := hostsys.WriteNetworkFile(s.st, req.Kind, req.Content, actor)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"path": p}, "ok")
}

func (s *Server) handleHostPower(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	var req struct {
		Action string `json:"action"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	msg, err := hostsys.PowerAction(req.Action)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"message": msg}, "ok")
}

// ==================== DISKS SMART & REMOTE MOUNTS ====================

func (s *Server) handleDiskSmart(w http.ResponseWriter, r *http.Request) {
	items, hasTool := disk.ScanSMART()
	auth.WriteJSON(w, 200, 0, map[string]any{"smartctl_installed": hasTool, "items": items}, "ok")
}

func (s *Server) handleDiskSmartInstall(w http.ResponseWriter, r *http.Request) {
	tsk := s.taskMgr.StartAsyncStreamContext("local", "install_tool", "安装 smartmontools", func(ctx context.Context, appendLog func(string)) error {
		return disk.InstallSmartmontoolsContext(ctx, appendLog)
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleDiskBench(w http.ResponseWriter, r *http.Request) {
	var req disk.BenchRequest
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if req.SizeMB <= 0 {
		req.SizeMB = 256
	}
	if req.SizeMB < 64 {
		req.SizeMB = 64
	}
	if req.SizeMB > 1024 {
		req.SizeMB = 1024
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	res, err := disk.RunBenchmark(ctx, req)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "operation", "local", "disks", "bench", fmt.Sprintf("%s (%dMB): W=%.1fMB/s R=%.1fMB/s 4K=%.0f/%.0f IOPS", res.Path, res.SizeMB, res.SeqWriteMBs, res.SeqReadMBs, res.Rand4kReadIOPS, res.Rand4kWriteIOPS), s.authSvc.ClientIP(r), r.UserAgent(), 200, res.DurationMs, "")
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handleListRemoteMounts(w http.ResponseWriter, r *http.Request) {
	list, err := disk.ListRemoteMounts(s.st)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleSaveRemoteMount(w http.ResponseWriter, r *http.Request) {
	var item disk.RemoteMount
	if err := decodeBody(r, &item); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	saved, err := disk.SaveRemoteMount(s.st, item)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, saved, "ok")
}

func (s *Server) handleMountRemote(w http.ResponseWriter, r *http.Request) {
	if err := disk.MountRemote(s.st, r.PathValue("id")); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleUnmountRemote(w http.ResponseWriter, r *http.Request) {
	if err := disk.UnmountRemote(s.st, r.PathValue("id")); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleDeleteRemoteMount(w http.ResponseWriter, r *http.Request) {
	if err := disk.DeleteRemoteMount(s.st, r.PathValue("id")); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

// ==================== SSH GUARD ====================

func (s *Server) handleGetSSHGuard(w http.ResponseWriter, r *http.Request) {
	auth.WriteJSON(w, 200, 0, s.sshg.Status(), "ok")
}

func (s *Server) handlePutSSHGuardConfig(w http.ResponseWriter, r *http.Request) {
	var cfg struct {
		Enabled   bool     `json:"enabled"`
		WindowSec int      `json:"window_sec"`
		MaxFails  int      `json:"max_fails"`
		BanHours  int      `json:"ban_hours"`
		Whitelist []string `json:"whitelist"`
	}
	if err := decodeBody(r, &cfg); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	saved, err := s.sshg.SaveConfig(cfg)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, saved, "ok")
}

func (s *Server) handleScanSSHGuard(w http.ResponseWriter, r *http.Request) {
	banned, err := s.sshg.ScanOnce(true)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"banned": banned, "status": s.sshg.Status()}, "ok")
}

func (s *Server) handleBanSSHGuard(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IP     string `json:"ip"`
		Reason string `json:"reason"`
		Hours  int    `json:"hours"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := s.sshg.BanIP(req.IP, "", 1, req.Hours, req.Reason); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleUnbanSSHGuard(w http.ResponseWriter, r *http.Request) {
	ip, err := url.PathUnescape(r.PathValue("ip"))
	if err != nil || ip == "" {
		ip = r.PathValue("ip")
	}
	_ = s.sshg.UnbanIP(ip)
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleClearSSHGuard(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	_ = s.sshg.ClearAll()
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

// ==================== UPTIME MONITORS, ALERT RULES & EVENTS ====================

func (s *Server) handleListUptimeMonitors(w http.ResponseWriter, r *http.Request) {
	list, err := s.monSvc.ListMonitors()
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleSaveUptimeMonitor(w http.ResponseWriter, r *http.Request) {
	var m monitors.UptimeMonitor
	if err := decodeBody(r, &m); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	saved, err := s.monSvc.SaveMonitor(m)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, saved, "ok")
}

func (s *Server) handleProbeUptimeMonitor(w http.ResponseWriter, r *http.Request) {
	res, err := s.monSvc.ProbeByID(r.PathValue("id"))
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handleDeleteUptimeMonitor(w http.ResponseWriter, r *http.Request) {
	_ = s.monSvc.DeleteMonitor(r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleUptimeMonitorHistory(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := s.monSvc.ListHistory(r.PathValue("id"), limit)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, items, "ok")
}

func (s *Server) handleListAlertRules(w http.ResponseWriter, r *http.Request) {
	list, err := s.monSvc.ListAlertRules()
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleSaveAlertRule(w http.ResponseWriter, r *http.Request) {
	var rule monitors.AlertRule
	if err := decodeBody(r, &rule); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	saved, err := s.monSvc.SaveAlertRule(rule)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, saved, "ok")
}

func (s *Server) handleDeleteAlertRule(w http.ResponseWriter, r *http.Request) {
	_ = s.monSvc.DeleteAlertRule(r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleListAlertEvents(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := s.monSvc.ListAlertEvents(limit)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleClearAlertEvents(w http.ResponseWriter, r *http.Request) {
	_ = s.monSvc.ClearAlertEvents()
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

// ==================== TUNNEL & RELAY TOOLS ====================

func (s *Server) handleListTunnels(w http.ResponseWriter, r *http.Request) {
	auth.WriteJSON(w, 200, 0, s.tm.TunnelStatuses(), "ok")
}

func (s *Server) handleInstallTunnel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		ConfigText string `json:"config_text"`
		ExtraArgs  string `json:"extra_args"`
	}
	_ = decodeBody(r, &req)
	tsk := s.taskMgr.StartAsyncStreamContext("local", "install_engine", "安装穿透/中转工具 "+id, func(ctx context.Context, appendLog func(string)) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return s.tm.InstallTunnel(id, req.ConfigText, req.ExtraArgs, appendLog)
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleSaveTunnelConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ConfigText string `json:"config_text"`
		ExtraArgs  string `json:"extra_args"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := s.tm.SaveTunnelConfig(r.PathValue("id"), req.ConfigText, req.ExtraArgs); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleTunnelAction(w http.ResponseWriter, r *http.Request) {
	if err := s.tm.ActionTunnel(r.PathValue("id"), r.PathValue("action")); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleTunnelLogs(w http.ResponseWriter, r *http.Request) {
	txt, err := s.tm.LogsTunnel(r.PathValue("id"))
	if err != nil && txt == "" {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"logs": txt}, "ok")
}

func (s *Server) handleUninstallTunnel(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	purge := r.URL.Query().Get("purge") == "1"
	if err := s.tm.UninstallTunnel(r.PathValue("id"), purge); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleToolsQRCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	txt := strings.TrimSpace(req.Text)
	if txt == "" {
		auth.WriteJSON(w, 400, 40001, nil, "text is required")
		return
	}
	if len(txt) > 2048 {
		auth.WriteJSON(w, 400, 40001, nil, "text exceeds 2048 byte limit")
		return
	}
	matrix, err := vault.QRMatrix(txt)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"matrix": matrix}, "ok")
}
