package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"panel/internal/agentcore/cron"
	"panel/internal/agentcore/dbclient"
	"panel/internal/agentcore/disk"
	"panel/internal/agentcore/docker"
	"panel/internal/agentcore/files"
	"panel/internal/agentcore/forward"
	"panel/internal/agentcore/metrics"
	"panel/internal/agentcore/podman"
	rtmgr "panel/internal/agentcore/runtime"
	sshmgr "panel/internal/agentcore/ssh"
	"panel/internal/agentcore/sshguard"
	toolsmgr "panel/internal/agentcore/tools"
	"panel/internal/agentcore/traffic"
	"panel/internal/agentcore/website"
	"panel/internal/agentcore/wireguard"
	"panel/internal/auth"
	"panel/internal/logging"
	"panel/internal/provider"
	"panel/internal/server/acme"
	"panel/internal/server/ai"
	"panel/internal/server/alerts"
	"panel/internal/server/appstore"
	"panel/internal/server/automation"
	"panel/internal/server/catalog"
	"panel/internal/server/cve"
	"panel/internal/server/ddns"
	"panel/internal/server/monitors"
	"panel/internal/server/nodehub"
	"panel/internal/server/notify"
	"panel/internal/server/tasks"
	"panel/internal/server/tgbot"
	"panel/internal/server/zerotrust"
	"panel/internal/store"
	"panel/internal/vault"
)

type Server struct {
	st        *store.Store
	authSvc   *auth.Service
	prov      provider.OSProvider
	mc        *metrics.Collector
	dm        *docker.Manager
	fm        *files.Manager
	wm        *website.Manager
	dbm       *dbclient.Manager
	cm        *cronmgr.Manager
	rm        *rtmgr.Manager
	fw        *forward.Engine
	wg        *wireguard.Manager
	sshm      *sshmgr.Manager
	sshg      *sshguard.Manager
	tm        *toolsmgr.Manager
	trf       *traffic.Manager
	hub       *nodehub.Hub
	cat       *catalog.Service
	cveSvc    *cve.Service
	aiSvc       *ai.Service
	aiLimiter   *ai.AlertRateLimiter
	autoSvc     *automation.Engine
	oidcStates  *auth.OIDCStateStore
	ztHub       *zerotrust.TunnelHub
	appStoreSvc *appstore.Service
	notifySvc   *notify.Service
	taskMgr   *tasks.Manager
	acmeSvc   *acme.Service
	alertSvc  *alerts.Engine
	monSvc    *monitors.Service
	ddnsSvc   *ddns.Service
	tgBot     *tgbot.Manager

	tlsMu           sync.RWMutex
	tlsEnabled      bool
	tlsSelfSigned   bool
	tlsFingerprint  string
	tlsSelfSignedFP string
	tlsReloadFn     func() (string, bool)
	tlsStatusFn     func() vault.CertMeta

	fwMu         sync.Mutex
	fwPending    bool
	fwRollbackFn func()
	fwTimer      *time.Timer

	dlMu      sync.Mutex
	dlTickets map[string]time.Time

	pruneStop   chan struct{}
	closeOnce   sync.Once
	onExit      func()
	isAgentMode bool

	agentEventMu sync.RWMutex
	onAgentEvent func(event, category, level, title, msg string)

	geoMu       sync.Mutex
	geoCache    map[string]geoCacheEntry
	geoInflight map[string]bool
	geoLoaded   bool

	fwdStatsMu       sync.Mutex
	fwdStatsLast     time.Time
	fwdStatsInflight bool

	remoteTasksMu    sync.Mutex
	remoteTasksCache map[string]remoteTaskCacheEntry

	verCheckMu sync.RWMutex
	verCache   cachedVersionCheck

	bgPanics atomic.Int64
}

func (s *Server) exitFn() {
	if s.onExit != nil {
		s.onExit()
		return
	}
	os.Exit(0)
}

func newBaseServer(st *store.Store, prov provider.OSProvider) *Server {
	logging.InitFromEnv()
	s := &Server{
		st:        st,
		authSvc:   auth.NewService(st),
		prov:      prov,
		mc:        metrics.NewCollector(prov, st),
		dm:        docker.NewManager(podman.WrapProvider(prov, st), st),
		fm:        files.NewManager(st),
		wm:        website.NewManager(st),
		dbm:       dbclient.NewManager(st),
		cm:        cronmgr.NewManager(st),
		rm:        rtmgr.NewManager(st),
		fw:        forward.NewEngine(st, prov),
		wg:        func() *wireguard.Manager { m := wireguard.NewManager(st); m.SetProvider(prov); return m }(),
		sshm:      sshmgr.NewManager(st),
		sshg:      sshguard.NewManager(st, prov),
		tm:        toolsmgr.NewManager(st),
		trf:       traffic.NewManager(st),
		hub:       nodehub.NewHub(st),
		cat:       catalog.NewService(st),
		cveSvc:    cve.NewService(st),
		aiSvc:       ai.NewService(st),
		aiLimiter:   ai.NewAlertRateLimiter(12, 30*time.Minute),
		oidcStates:  auth.NewOIDCStateStore(),
		ztHub:       zerotrust.NewTunnelHub(),
		appStoreSvc: appstore.NewService(st),
		notifySvc:   notify.NewService(st),
		taskMgr:   tasks.NewManager(st),
		acmeSvc:   acme.NewService(st),
		dlTickets: make(map[string]time.Time),
		pruneStop: make(chan struct{}),
	}
	s.aiSvc.SeedCloudflareFromEnv()
	s.mc.SetTrafficRecorder(s.trf.AddDelta)
	s.autoSvc = automation.NewEngine(st, s.buildAutomationExecutor())
	s.trf.OnQuotaAction = func(stage string, usedBytes, limitBytes int64, cfg traffic.Config) {
		usedGiB := float64(usedBytes) / (1024 * 1024 * 1024)
		limitGiB := float64(limitBytes) / (1024 * 1024 * 1024)
		var pct float64
		if limitBytes > 0 {
			pct = float64(usedBytes) / float64(limitBytes) * 100
		}
		if stage == "warn_80" {
			title := "[Panel Alert] 月流量使用已超 80%"
			msg := "本周期流量已使用 " + formatGB(usedGiB) + " / " + formatGB(limitGiB)
			s.notifySvc.Broadcast("alert", title, msg)
			s.st.RecordAlertEvent("local", "traffic", "warn", title, msg)
			s.emitAgentEvent("alert", "traffic", "warn", title, msg)
			s.autoSvc.Fire(automation.Event{Type: "traffic_pct", NodeID: "local", Summary: msg, Meta: map[string]any{"pct": pct}})
			return
		}
		if stage == "protect_95" {
			title := "[Panel Alert] 月流量触发配额保护 (>=95%)"
			msg := "本周期流量已达 " + formatGB(usedGiB) + " / " + formatGB(limitGiB)
			if cfg.ActionPauseForwards {
				_, _ = s.st.DB.Exec(`UPDATE forward_rules SET enabled=0 WHERE entry_node_id='local'`)
				_ = s.fw.Reconcile()
				_ = s.fw.ApplySyncedRules(nil)
				msg += "；已自动暂停端口转发"
			}
			if cfg.ActionPauseQB {
				_ = s.tm.ActionQB("stop")
				msg += "；已自动停止 qBittorrent"
			}
			s.notifySvc.Broadcast("alert", title, msg)
			s.st.RecordAlertEvent("local", "traffic", "critical", title, msg)
			s.emitAgentEvent("alert", "traffic", "critical", title, msg)
			s.autoSvc.Fire(automation.Event{Type: "traffic_pct", NodeID: "local", Summary: msg, Meta: map[string]any{"pct": pct}})
		}
	}
	s.sshg.OnBan = func(ip, user string, count, banHours int) {
		title := "[Panel 安全] SSH 防爆破已封禁 IP: " + ip
		msg := "检测到异常 SSH 登录尝试（用户 " + user + "），已通过防火墙拦截"
		s.notifySvc.Broadcast("security", title, msg)
		s.st.RecordAlertEvent("local", "ssh_guard", "warn", title, msg)
		s.emitAgentEvent("security", "ssh_guard", "warn", title, msg)
		s.st.WriteAudit("system", "sshguard", "security", "local", "sshguard", "ban_ip", ip, ip, "sshguard", 200, 0, "{}")
	}
	s.authSvc.OnIPBanned = func(ip, reason string) {
		title := "[Panel 安全] 登录防爆破已封禁 IP: " + ip
		msg := fmt.Sprintf("IP %s 触发防爆破策略被封禁 24 小时（原因: %s）", ip, reason)
		s.notifySvc.Broadcast("security", title, msg)
		s.st.RecordAlertEvent("local", "auth", "warn", title, msg)
	}
	s.monSvc = monitors.NewService(st, s.notifySvc)
	s.ddnsSvc = ddns.NewService(st)
	s.alertSvc = alerts.NewEngine(st, s.mc, s.notifySvc)
	s.alertSvc.SetNodeStatsProvider(func() []alerts.NodeMetric {
		stats := s.hub.NodeStats()
		nodeMap := make(map[string]nodehub.NodeInfo)
		if nodes, err := s.hub.ListNodes(); err == nil {
			for _, ni := range nodes {
				nodeMap[ni.ID] = ni
			}
		}
		out := make([]alerts.NodeMetric, 0, len(stats))
		for _, n := range stats {
			used, limit, pct := resolveRemoteNodeTrafficQuota(nodeMap[n.NodeID], n, true)
			out = append(out, alerts.NodeMetric{
				NodeID:            n.NodeID,
				NodeName:          n.NodeName,
				CPUPct:            n.CPUPct,
				MemPct:            n.MemPct,
				DiskPct:           n.DiskPct,
				Load1:             n.Load1,
				TrafficUsedBytes:  used,
				TrafficLimitBytes: limit,
				TrafficUsedPct:    pct,
			})
		}
		return out
	})
	s.alertSvc.SetContainerProvider(func() ([]alerts.ContainerState, error) {
		out := make([]alerts.ContainerState, 0)
		localName := "local"
		_ = s.st.DB.QueryRow(`SELECT name FROM nodes WHERE is_local=1 LIMIT 1`).Scan(&localName)
		if list, err := s.dm.ListContainers(); err == nil {
			for _, c := range list {
				out = append(out, alerts.ContainerState{
					NodeID:   "local",
					NodeName: localName,
					ID:       c.ID,
					Name:     c.Name,
					State:    c.State,
					Status:   c.Status,
				})
			}
		}
		if !s.isAgentMode {
			onlineIDs := s.hub.OnlineNodeIDs()
			if len(onlineIDs) > 0 {
				nameMap := make(map[string]string)
				if nodes, nerr := s.hub.ListNodes(); nerr == nil {
					for _, n := range nodes {
						nameMap[n.ID] = n.Name
					}
				}
				var mu sync.Mutex
				var wg sync.WaitGroup
				for _, nid := range onlineIDs {
					wg.Add(1)
					go func(id string) {
						defer wg.Done()
						ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
						defer cancel()
						resp, ferr := s.hub.ForwardWithOptions(ctx, id, http.MethodGet, "/api/v1/docker/containers", nil, nil, 3*time.Second)
						if ferr != nil || resp.Status >= 400 {
							return
						}
						var env struct {
							Data struct {
								Installed bool `json:"installed"`
								Items     []struct {
									ID     string `json:"id"`
									Name   string `json:"name"`
									State  string `json:"state"`
									Status string `json:"status"`
								} `json:"items"`
							} `json:"data"`
						}
						if json.Unmarshal(resp.Body, &env) != nil || !env.Data.Installed {
							return
						}
						nName := nameMap[id]
						if nName == "" {
							nName = id
						}
						mu.Lock()
						for _, c := range env.Data.Items {
							out = append(out, alerts.ContainerState{
								NodeID:   id,
								NodeName: nName,
								ID:       c.ID,
								Name:     c.Name,
								State:    c.State,
								Status:   c.Status,
							})
						}
						mu.Unlock()
					}(nid)
				}
				wg.Wait()
			}
		}
		return out, nil
	})
	return s
}

// SetOnAgentEvent registers a callback used in agent mode to forward local alerts back to Master.
func (s *Server) SetOnAgentEvent(fn func(event, category, level, title, msg string)) {
	s.agentEventMu.Lock()
	s.onAgentEvent = fn
	s.agentEventMu.Unlock()
}

func (s *Server) emitAgentEvent(event, category, level, title, msg string) {
	if !s.isAgentMode {
		return
	}
	s.agentEventMu.RLock()
	fn := s.onAgentEvent
	s.agentEventMu.RUnlock()
	if fn != nil {
		fn(event, category, level, title, msg)
	}
}

// StackComposeFile returns the validated docker-compose.yml path for a local compose stack.
func (s *Server) StackComposeFile(idOrName string) (string, error) {
	return s.dm.StackComposeFile(idOrName)
}

// MetricsSnapshot returns current host resource utilization for agent heartbeat reporting.
func (s *Server) MetricsSnapshot() nodehub.NodeMetricSnapshot {
	ov := s.mc.Overview()
	snap := nodehub.NodeMetricSnapshot{
		CPUPct:   ov.Latest.CPUPct,
		MemPct:   ov.Latest.MemPct,
		DiskPct:  ov.DiskPct,
		Load1:    ov.Latest.Load1,
		NetRxBps: int64(ov.Latest.NetRxBps),
		NetTxBps: int64(ov.Latest.NetTxBps),
	}
	if s.trf != nil {
		ts := s.trf.Summary()
		snap.TrafficUsedBytes = ts.CountedBytes
		snap.TrafficLimitBytes = ts.LimitBytes
		snap.TrafficUsedPct = ts.UsedPct
		snap.TrafficQuotaEnabled = ts.Config.Enabled && ts.LimitBytes > 0
		snap.TrafficResetDay = ts.Config.ResetDay
		snap.TrafficCycleStart = ts.CycleStart
		snap.TrafficCycleEnd = ts.CycleEnd
	}
	return snap
}

// NewServer initializes the full Master control plane server with background schedulers.
func NewServer(st *store.Store, prov provider.OSProvider) *Server {
	s := newBaseServer(st, prov)
	s.seedBuiltinRoles()
	s.st.OnAlertRecorded = s.onAlertRecordedAnalyze
	s.st.OnAuditWritten = func(uid, uname, cat, nid, mod, act, target, ip string, status int, detail string, createdAt int64) {
		if strings.TrimSpace(s.st.GetSetting("siem_syslog_addr")) == "" && strings.TrimSpace(s.st.GetSetting("siem_webhook_url")) == "" {
			return
		}
		_ = notify.ForwardSIEM(s.st, notify.AuditEvent{
			UserID: uid, Username: uname, Category: cat, NodeID: nid, Module: mod,
			Action: act, Target: target, IP: ip, StatusCode: status, Detail: detail, CreatedAt: createdAt,
		})
	}
	s.acmeSvc.OnCertRenewed = func(certID, domain string) {
		if s.autoSvc != nil {
			s.autoSvc.Fire(automation.Event{
				Type:    "cert_renewed",
				NodeID:  "local",
				Summary: "cert renewed: " + domain,
				Meta:    map[string]any{"cert_id": certID, "domain": domain},
			})
		}
	}
	// Clear stale online markers from unclean exits
	_, _ = st.DB.Exec(`UPDATE nodes SET status='offline' WHERE is_local=0 AND status='online'`)
	s.mc.Start()
	s.trf.Start()
	s.sshg.Start()
	s.cm.Start()
	s.fw.StartAll()
	s.startMasterDRScheduler()
	s.startLogAlertScheduler()
	s.safeTicker("container_metrics", 60*time.Second, func() {
		s.dm.RecordContainerMetrics("local")
	})
	if cfg, _, err := s.wg.Topology(); err == nil && cfg.Enabled {
		_ = s.wg.ReconcileLocal()
	}
	go disk.AutoMountAll(st)
	s.safeTicker("prune_retention", 6*time.Hour, func() {
		s.st.PruneRetention()
	})
	s.hub.SetOnAgentConnected(func(nid string) {
		s.syncNodeForwards(nid)
		s.syncNodeConfig(nid)
		s.syncNodeCerts(nid)
	})
	s.hub.SetOnAgentEvent(func(nid string, ev nodehub.AgentEvent) {
		nodeName := nid
		if n, err := s.hub.GetNode(nid); err == nil && strings.TrimSpace(n.Name) != "" {
			nodeName = n.Name
		}
		evType := strings.TrimSpace(ev.Event)
		if evType == "" {
			evType = "alert"
		}
		cat := strings.TrimSpace(ev.Category)
		if cat == "" {
			cat = evType
		}
		lvl := strings.TrimSpace(ev.Level)
		if lvl == "" {
			lvl = "warn"
		}
		title := fmt.Sprintf("[%s] %s", nodeName, ev.Title)
		s.notifySvc.Broadcast(evType, title, ev.Message)
		s.st.RecordAlertEvent(nid, cat, lvl, title, ev.Message)
	})
	s.acmeSvc.WriteRemoteHTTP01 = func(nodeID, token, content string) (func(), error) {
		payload, _ := json.Marshal(map[string]string{
			"token":   token,
			"content": content,
		})
		resp, err := s.hub.ForwardWithOptions(context.Background(), nodeID, http.MethodPost, "/api/v1/agent/acme-challenge",
			map[string]string{"Content-Type": "application/json"}, payload, 15*time.Second)
		if err != nil {
			return nil, err
		}
		if resp.Status >= 400 {
			return nil, fmt.Errorf("agent HTTP %d: %s", resp.Status, strings.TrimSpace(string(resp.Body)))
		}
		cleanTok := url.PathEscape(token)
		return func() {
			_, _ = s.hub.ForwardWithOptions(context.Background(), nodeID, http.MethodDelete, "/api/v1/agent/acme-challenge/"+cleanTok, nil, nil, 10*time.Second)
		}, nil
	}
	s.monSvc.RemoteProbeFn = func(nodeID string, m monitors.UptimeMonitor) (int, int, *int, error) {
		payload, _ := json.Marshal(m)
		to := time.Duration(m.TimeoutSec+5) * time.Second
		if to < 10*time.Second {
			to = 10 * time.Second
		}
		resp, err := s.hub.ForwardWithOptions(context.Background(), nodeID, http.MethodPost, "/api/v1/agent/monitor-probe",
			map[string]string{"Content-Type": "application/json"}, payload, to)
		if err != nil {
			return 0, 0, nil, fmt.Errorf("remote probe node %s unavailable: %w", nodeID, err)
		}
		if resp.Status >= 400 {
			return 0, 0, nil, fmt.Errorf("remote probe HTTP %d: %s", resp.Status, strings.TrimSpace(string(resp.Body)))
		}
		var env struct {
			Data struct {
				LatencyMs  int    `json:"latency_ms"`
				StatusCode int    `json:"status_code"`
				CertDays   *int   `json:"cert_days"`
				Error      string `json:"error"`
			} `json:"data"`
		}
		if err := json.Unmarshal(resp.Body, &env); err != nil {
			return 0, 0, nil, fmt.Errorf("decode remote probe response: %w", err)
		}
		var perr error
		if env.Data.Error != "" {
			perr = errors.New(env.Data.Error)
		}
		return env.Data.LatencyMs, env.Data.StatusCode, env.Data.CertDays, perr
	}
	s.ddnsSvc.OnFail = func(t ddns.Task, errMsg string) {
		title := "[Panel DDNS] 解析更新失败: " + t.Name
		msg := fmt.Sprintf("域名 %s.%s (%s) 更新失败: %s", t.RecordName, t.Domain, t.RecordType, errMsg)
		s.notifySvc.Broadcast("ddns", title, msg)
		s.st.RecordAlertEvent("local", "ddns", "warn", title, msg)
	}
	s.cm.OnJobFail = func(j cronmgr.Job, rec cronmgr.RunRecord) {
		title := "[Panel Cron] 计划任务失败: " + j.Name
		msg := fmt.Sprintf("任务 %s (%s) 退出码 %d\n%s", j.Name, j.JobType, rec.ExitCode, rec.OutputLog)
		s.notifySvc.Broadcast("cron", title, msg)
		s.st.RecordAlertEvent(j.NodeID, "cron", "warn", title, msg)
	}
	s.cm.OnBackupJob = func(jobType, storageID string, payload map[string]any) (string, error) {
		strVal := func(k string) string {
			if payload == nil {
				return ""
			}
			if v, ok := payload[k]; ok && v != nil {
				return strings.TrimSpace(fmt.Sprintf("%v", v))
			}
			return ""
		}
		cat := "panel"
		switch jobType {
		case "db_backup":
			cat = "database"
		case "site_backup":
			cat = "website"
		case "dir_backup":
			cat = "directory"
		case "panel_backup":
			cat = "panel"
		}
		ret, _ := strconv.Atoi(strVal("retention"))
		enc := strVal("encrypt") == "true" || strVal("encrypt") == "1"
		req := backupRunReq{
			NodeID:     strVal("node_id"),
			Category:   cat,
			ServerID:   strVal("server_id"),
			WebsiteID:  strVal("website_id"),
			SourcePath: strVal("source_path"),
			Source:     strVal("source_name"),
			StorageID:  storageID,
			Retention:  ret,
			Encrypt:    enc,
		}
		if req.NodeID == "" {
			req.NodeID = "local"
		}
		if req.StorageID == "" {
			req.StorageID = strVal("storage_id")
		}
		var logBuf strings.Builder
		err := s.executeBackup(req, func(line string) { logBuf.WriteString(line) })
		return logBuf.String(), err
	}
	s.alertSvc.Start()
	s.monSvc.Start()
	s.ddnsSvc.Start()
	s.tm.StartIperf3PublicNodeScheduler()
	s.appStoreSvc.StartPeriodicRefresh()
	s.startFleetLatencyScheduler()
	s.startAIInspectScheduler()
	s.startContainerWatchScheduler()
	s.startVersionCheckScheduler()
	s.initTGBot()
	s.acmeSvc.StartAutoRenew(func(certID string) {
		s.onCertReplaced(certID, "auto_renew")
	}, func(dom string, err error) {
		s.notifySvc.Broadcast("cert", "[Panel] 证书自动续签失败: "+dom, err.Error())
		s.st.RecordAlertEvent("local", "cert", "critical", "[Panel] 证书自动续签失败: "+dom, err.Error())
	})
	return s
}

// NewAgentServer initializes a lightweight node-scoped server for panel-agent without master-only schedulers.
func NewAgentServer(st *store.Store, prov provider.OSProvider) *Server {
	s := newBaseServer(st, prov)
	s.isAgentMode = true
	s.cm.OnJobFail = func(j cronmgr.Job, rec cronmgr.RunRecord) {
		title := "[Panel Cron] 计划任务失败: " + j.Name
		msg := fmt.Sprintf("任务 %s (%s) 退出码 %d\n%s", j.Name, j.JobType, rec.ExitCode, rec.OutputLog)
		s.notifySvc.Broadcast("cron", title, msg)
		s.st.RecordAlertEvent("local", "cron", "warn", title, msg)
		s.emitAgentEvent("cron", "cron", "warn", title, msg)
	}
	s.mc.Start()
	s.trf.Start()
	s.sshg.Start()
	s.cm.Start()
	s.fw.StartAll()
	s.startMasterDRScheduler()
	s.startLogAlertScheduler()
	s.safeTicker("container_metrics", 60*time.Second, func() {
		s.dm.RecordContainerMetrics("local")
	})
	s.acmeSvc.StartAutoRenew(func(certID string) {
		s.onCertReplaced(certID, "auto_renew")
	}, func(dom string, err error) {
		s.notifySvc.Broadcast("cert", "[Panel] 证书自动续签失败: "+dom, err.Error())
		s.st.RecordAlertEvent("local", "cert", "critical", "[Panel] 证书自动续签失败: "+dom, err.Error())
	})
	go disk.AutoMountAll(st)
	return s
}

func (s *Server) SetTLSInfo(enabled, selfSigned bool, fingerprint string) {
	s.tlsMu.Lock()
	s.tlsEnabled = enabled
	s.tlsSelfSigned = selfSigned
	s.tlsFingerprint = fingerprint
	s.tlsMu.Unlock()
}

func (s *Server) tlsInfo() (bool, bool, string) {
	s.tlsMu.RLock()
	defer s.tlsMu.RUnlock()
	return s.tlsEnabled, s.tlsSelfSigned, s.tlsFingerprint
}

func (s *Server) SetSelfSignedFingerprint(fp string) {
	s.tlsMu.Lock()
	s.tlsSelfSignedFP = fp
	s.tlsMu.Unlock()
}

func (s *Server) selfSignedFingerprint() string {
	s.tlsMu.RLock()
	defer s.tlsMu.RUnlock()
	if s.tlsSelfSignedFP != "" {
		return s.tlsSelfSignedFP
	}
	return s.tlsFingerprint
}

func (s *Server) SetTLSReloader(fn func() (string, bool)) {
	s.tlsMu.Lock()
	s.tlsReloadFn = fn
	s.tlsMu.Unlock()
}

func (s *Server) SetTLSStatusFunc(fn func() vault.CertMeta) {
	s.tlsMu.Lock()
	s.tlsStatusFn = fn
	s.tlsMu.Unlock()
}

func (s *Server) reloadTLS() (string, bool) {
	s.tlsMu.RLock()
	fn := s.tlsReloadFn
	_, self, fp := s.tlsEnabled, s.tlsSelfSigned, s.tlsFingerprint
	s.tlsMu.RUnlock()
	if fn != nil {
		return fn()
	}
	return fp, self
}

func (s *Server) tlsStatusFunc() func() vault.CertMeta {
	s.tlsMu.RLock()
	defer s.tlsMu.RUnlock()
	return s.tlsStatusFn
}

func (s *Server) Close() {
	s.closeOnce.Do(func() {
		if s.pruneStop != nil {
			close(s.pruneStop)
		}
		if s.tgBot != nil {
			s.tgBot.Stop()
		}
		if s.appStoreSvc != nil {
			s.appStoreSvc.Stop()
		}
		s.fwMu.Lock()
		if s.fwTimer != nil {
			s.fwTimer.Stop()
		}
		s.fwMu.Unlock()
		if s.fw != nil {
			s.fw.Stop()
		}
		if s.mc != nil {
			s.mc.Stop()
		}
		if s.trf != nil {
			s.trf.Stop()
		}
		if s.sshg != nil {
			s.sshg.Stop()
		}
		if s.cm != nil {
			s.cm.Stop()
		}
		if s.acmeSvc != nil {
			s.acmeSvc.Stop()
		}
		if s.tm != nil {
			s.tm.Stop()
		}
		if s.taskMgr != nil {
			s.taskMgr.Stop()
		}
		if s.alertSvc != nil {
			s.alertSvc.Stop()
		}
		if s.monSvc != nil {
			s.monSvc.Stop()
		}
		if s.ddnsSvc != nil {
			s.ddnsSvc.Stop()
		}
		if s.hub != nil {
			s.hub.Close()
		}
		if s.ztHub != nil {
			s.ztHub.Close()
		}
	})
}

func (s *Server) isHTTPSRequest(r *http.Request) bool {
	if r != nil && r.TLS != nil {
		return true
	}
	if r != nil && s.authSvc != nil && s.authSvc.IsTrustedProxy(r) {
		if strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
			return true
		}
	}
	return false
}

func (s *Server) actor(r *http.Request) (string, string) {
	if p, ok := auth.GetPrincipal(r); ok && p != nil {
		uid := p.UserID
		if uid == "" {
			uid = "admin"
		}
		uname := p.Username
		if uname == "" {
			uname = "admin"
		}
		return uid, uname
	}
	return "admin", "admin"
}

func (s *Server) issueAgentDownloadTicket(ttl time.Duration) string {
	tkt := "dl_" + vault.RandomHex(16)
	now := time.Now()
	s.dlMu.Lock()
	if s.dlTickets == nil {
		s.dlTickets = make(map[string]time.Time)
	}
	for k, exp := range s.dlTickets {
		if now.After(exp) {
			delete(s.dlTickets, k)
		}
	}
	s.dlTickets[tkt] = now.Add(ttl)
	s.dlMu.Unlock()
	return tkt
}

func (s *Server) validAgentDownloadTicket(tkt string) bool {
	tkt = strings.TrimSpace(tkt)
	if tkt == "" {
		return false
	}
	now := time.Now()
	s.dlMu.Lock()
	defer s.dlMu.Unlock()
	exp, ok := s.dlTickets[tkt]
	if !ok {
		return false
	}
	if now.After(exp) {
		delete(s.dlTickets, tkt)
		return false
	}
	return true
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self' ws: wss:; worker-src 'self' blob:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'")
		_, selfSigned, _ := s.tlsInfo()
		if r.TLS != nil && !selfSigned {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

