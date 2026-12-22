package api

import (
	"crypto/subtle"
	"net"
	"net/http"
	"strings"

	"panel/internal/auth"
	"panel/internal/embedfs"
)

// AgentRouter exposes only agent enrollment, binary download, WS hub, and health on :19999 in production.
func (s *Server) AgentRouter() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		auth.WriteJSON(w, 200, 0, map[string]any{"status": "ok"}, "ok")
	})
	mux.HandleFunc("GET /ws/agent", s.hub.HandleAgentWS)
	mux.HandleFunc("GET /api/v1/agent/install.sh", s.handleAgentInstallScript)
	mux.HandleFunc("GET /api/v1/agent/binary", s.handleAgentBinary)
	return s.securityHeaders(s.demoModeGuard(mux))
}

// AgentLocalRouter serves all node-scoped API routes for in-memory execution inside panel-agent.
func (s *Server) AgentLocalRouter() http.Handler {
	mux := http.NewServeMux()
	reg := func(pattern string, h http.HandlerFunc) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			req := auth.WithPrincipal(r, &auth.Principal{UserID: "usr_agent", Username: "agent", Role: "admin"})
			h(w, req)
		})
	}
	s.registerNodeAPIRoutes(reg)
	reg("POST /api/v1/backups/agent-archive", s.handleAgentBackupArchive)
	reg("POST /api/v1/backups/agent-restore", s.handleAgentBackupRestore)
	reg("POST /api/v1/agent/cert-sync", s.handleAgentCertSync)
	reg("POST /api/v1/agent/wg-apply", s.handleAgentWGApply)
	reg("POST /api/v1/agent/acme-challenge", s.handleAgentACMEChallengeWrite)
	reg("DELETE /api/v1/agent/acme-challenge/{token}", s.handleAgentACMEChallengeDelete)
	reg("POST /api/v1/agent/monitor-probe", s.handleAgentMonitorProbe)
	s.registerDeployAgentRoutes(reg)
	return mux
}

func (s *Server) registerNodeAPIRoutes(reg func(string, http.HandlerFunc)) {
	// Metrics
	reg("GET /api/v1/metrics/overview", s.handleMetricsOverview)
	reg("GET /api/v1/metrics/history", s.handleMetricsHistory)

	// Containers, Run, Compose, Apps & Registries
	reg("GET /api/v1/docker/containers", s.handleListContainers)
	reg("POST /api/v1/docker/containers", s.handleCreateContainer)
	reg("POST /api/v1/docker/containers/check-updates", s.handleCheckContainerUpdates)
	reg("GET /api/v1/docker/containers/{id}", s.handleInspectContainer)
	reg("PUT /api/v1/docker/containers/{id}", s.handleUpdateContainer)
	reg("POST /api/v1/docker/containers/{id}/upgrade", s.handleUpgradeContainer)
	reg("POST /api/v1/docker/containers/{id}/{action}", s.handleContainerAction)
	reg("DELETE /api/v1/docker/containers/{id}", s.handleDeleteContainer)
	reg("POST /api/v1/docker/run/parse", s.handleParseDockerRun)
	reg("POST /api/v1/docker/run/exec", s.handleCreateContainer)
	reg("POST /api/v1/docker/install", s.handleInstallDocker)
	reg("GET /api/v1/docker/images", s.handleListImages)
	reg("POST /api/v1/docker/images/pull", s.handlePullImage)
	reg("DELETE /api/v1/docker/images/{id}", s.handleDeleteImage)
	reg("GET /api/v1/docker/images/export", s.handleExportImage)
	reg("POST /api/v1/docker/images/import", s.handleImportImage)
	reg("GET /api/v1/docker/volumes", s.handleListVolumes)
	reg("POST /api/v1/docker/volumes", s.handleCreateVolume)
	reg("DELETE /api/v1/docker/volumes/{name}", s.handleDeleteVolume)
	reg("GET /api/v1/docker/networks", s.handleListNetworks)
	reg("POST /api/v1/docker/networks", s.handleCreateNetwork)
	reg("DELETE /api/v1/docker/networks/{id}", s.handleDeleteNetwork)
	reg("POST /api/v1/docker/prune", s.handleDockerPrune)
	reg("GET /api/v1/docker/stats", s.handleContainerStats)
	reg("GET /api/v1/docker/mirrors", s.handleGetDockerMirrors)
	reg("GET /api/v1/docker/registries", s.handleListRegistries)
	reg("POST /api/v1/docker/registries", s.handleSaveRegistries)
	reg("PUT /api/v1/docker/registries/{id}", s.handleSaveRegistries)
	reg("DELETE /api/v1/docker/registries/{id}", s.handleSaveRegistries)
	reg("GET /api/v1/docker/stacks", s.handleListStacks)
	reg("GET /api/v1/docker/stacks/discovered", s.handleDiscoverStacks)
	reg("POST /api/v1/docker/stacks/adopt", s.handleAdoptStack)
	reg("POST /api/v1/docker/stacks", s.handleSaveStack)
	reg("POST /api/v1/docker/stacks/{name}/{action}", s.handleStackAction)
	reg("DELETE /api/v1/docker/stacks/{id}", s.handleDeleteStack)
	s.registerAppStoreRoutes(reg)
	s.registerDeployRoutes(reg)

	// Websites, Certs & DNS
	reg("GET /api/v1/websites", s.handleListWebsites)
	reg("POST /api/v1/websites/engine/install", s.handleInstallWebEngine)
	reg("POST /api/v1/websites/engine/uninstall", s.handleUninstallWebEngine)
	reg("POST /api/v1/websites/default-block", s.handleDefaultBlock)
	reg("POST /api/v1/websites", s.handleCreateWebsite)
	reg("PUT /api/v1/websites/{id}", s.handleUpdateWebsite)
	reg("POST /api/v1/websites/{id}/toggle", s.handleToggleWebsite)
	reg("DELETE /api/v1/websites/{id}", s.handleDeleteWebsite)
	reg("POST /api/v1/websites/{id}/ssl", s.handleWebsiteSSL)
	reg("GET /api/v1/websites/{id}/security", s.handleWebsiteGetSecurity)
	reg("PUT /api/v1/websites/{id}/security", s.handleWebsiteSaveSecurity)
	reg("GET /api/v1/websites/{id}/logs", s.handleWebsiteGetLogs)
	reg("DELETE /api/v1/websites/{id}/logs", s.handleWebsiteClearLogs)
	reg("GET /api/v1/websites/{id}/conf", s.handleWebsiteGetConf)
	reg("PUT /api/v1/websites/{id}/conf", s.handleWebsiteSaveConf)
	reg("POST /api/v1/websites/preview-conf", s.handleWebsitePreviewConf)
	reg("POST /api/v1/websites/nginx/test", s.handleNginxTest)
	reg("POST /api/v1/websites/nginx/reload", s.handleNginxReload)
	reg("GET /api/v1/certs", s.handleListCerts)
	reg("POST /api/v1/certs/upload", s.handleUploadCert)
	reg("POST /api/v1/certs/issue", s.handleIssueCert)
	reg("POST /api/v1/certs/{id}/renew", s.handleRenewCert)
	reg("DELETE /api/v1/certs/{id}", s.handleDeleteCert)
	reg("GET /api/v1/dns/accounts", s.handleListDNSAccounts)
	reg("POST /api/v1/dns/accounts", s.handleCreateDNSAccount)
	reg("DELETE /api/v1/dns/accounts/{id}", s.handleDeleteDNSAccount)
	reg("GET /api/v1/dns/accounts/{id}/zones", s.handleListDNSZones)
	reg("GET /api/v1/dns/accounts/{id}/records", s.handleListDNSRecords)
	reg("POST /api/v1/dns/accounts/{id}/records", s.handleCreateDNSRecord)
	reg("PUT /api/v1/dns/accounts/{id}/records/{rid}", s.handleUpdateDNSRecord)
	reg("DELETE /api/v1/dns/accounts/{id}/records/{rid}", s.handleDeleteDNSRecord)

	// Databases, Backups & Storages
	reg("GET /api/v1/databases/env", s.handleDBEnv)
	reg("GET /api/v1/databases/servers", s.handleListDBServers)
	reg("POST /api/v1/databases/engine/install", s.handleInstallDBEngine)
	reg("DELETE /api/v1/databases/servers/{id}", s.handleDeleteDBServer)
	reg("GET /api/v1/databases/servers/{id}/password", s.handleDBRevealPassword)
	reg("GET /api/v1/databases/servers/{id}/dbs", s.handleDBListDatabases)
	reg("POST /api/v1/databases/servers/{id}/dbs", s.handleDBCreateDatabase)
	reg("DELETE /api/v1/databases/servers/{id}/dbs/{name}", s.handleDBDeleteDatabase)
	reg("GET /api/v1/databases/servers/{id}/dbs/{name}/password", s.handleDBRevealDatabasePassword)
	reg("GET /api/v1/databases/servers/{id}/redis", s.handleDBRedisInspect)
	reg("GET /api/v1/databases/servers/{id}/config", s.handleDBGetConfig)
	reg("PUT /api/v1/databases/servers/{id}/config", s.handleDBUpdateConfig)
	reg("POST /api/v1/databases/servers/{id}/query", s.handleDBExecSQL)
	reg("GET /api/v1/databases/sqlite/inspect", s.handleSQLiteInspect)
	reg("POST /api/v1/databases/sqlite/query", s.handleSQLiteQuery)
	reg("GET /api/v1/storages", s.handleListStorages)
	reg("POST /api/v1/storages", s.handleSaveStorage)
	reg("POST /api/v1/storages/{id}/test", s.handleTestStorage)
	reg("DELETE /api/v1/storages/{id}", s.handleDeleteStorage)
	reg("GET /api/v1/backups", s.handleListBackups)
	reg("POST /api/v1/backups/run", s.handleRunBackup)
	reg("GET /api/v1/backups/{id}/download", s.handleDownloadBackup)
	reg("POST /api/v1/backups/{id}/restore", s.handleRestoreBackup)
	reg("DELETE /api/v1/backups/{id}", s.handleDeleteBackup)

	// Catalog & Runtimes (Node / Python / Go)
	reg("GET /api/v1/catalog/versions", s.handleCatalogVersions)
	reg("GET /api/v1/runtimes/{lang}", s.handleRuntimeOverview)
	reg("POST /api/v1/runtimes/{lang}/install", s.handleRuntimeInstall)
	reg("POST /api/v1/runtimes/{lang}/use", s.handleRuntimeUse)
	reg("DELETE /api/v1/runtimes/{lang}/{version}", s.handleRuntimeDelete)
	reg("PUT /api/v1/runtimes/{lang}/mirror", s.handleRuntimeMirror)
	reg("POST /api/v1/runtimes/python/venvs", s.handleCreateVenv)
	reg("DELETE /api/v1/runtimes/python/venvs/{id}", s.handleDeleteVenv)

	// Node-local Tools (qBittorrent & Vertex)
	reg("GET /api/v1/tools/catalog", s.handleToolsCatalog)
	reg("GET /api/v1/tools/status", s.handleToolsStatus)
	reg("POST /api/v1/tools/qbittorrent/install", s.handleToolQBInstall)
	reg("POST /api/v1/tools/qbittorrent/uninstall", s.handleToolQBUninstall)
	reg("POST /api/v1/tools/qbittorrent/{action}", s.handleToolQBAction)
	reg("GET /api/v1/tools/qbittorrent/logs", s.handleToolQBLogs)
	reg("GET /api/v1/tools/qbittorrent/password", s.handleToolQBPassword)
	reg("POST /api/v1/tools/vertex/install", s.handleToolVertexInstall)
	reg("POST /api/v1/tools/vertex/uninstall", s.handleToolVertexUninstall)
	reg("POST /api/v1/tools/vertex/{action}", s.handleToolVertexAction)
	reg("GET /api/v1/tools/vertex/logs", s.handleToolVertexLogs)
	reg("GET /api/v1/tools/vertex/password", s.handleToolVertexPassword)
	reg("POST /api/v1/tools/stack/install", s.handleToolStackInstall)
	reg("POST /api/v1/tools/emby/install", s.handleToolEmbyInstall)
	reg("POST /api/v1/tools/emby/uninstall", s.handleToolEmbyUninstall)
	reg("POST /api/v1/tools/emby/{action}", s.handleToolEmbyAction)
	reg("GET /api/v1/tools/emby/logs", s.handleToolEmbyLogs)
	reg("POST /api/v1/tools/qmediasync/install", s.handleToolQMSInstall)
	reg("POST /api/v1/tools/qmediasync/uninstall", s.handleToolQMSUninstall)
	reg("POST /api/v1/tools/qmediasync/{action}", s.handleToolQMSAction)
	reg("GET /api/v1/tools/qmediasync/logs", s.handleToolQMSLogs)
	reg("POST /api/v1/tools/emby-stack/install", s.handleToolEmbyStackInstall)
	reg("POST /api/v1/tools/diag", s.handleToolDiag)
	reg("POST /api/v1/tools/qrcode", s.handleToolsQRCode)
	reg("GET /api/v1/tools/tunnels", s.handleListTunnels)
	reg("POST /api/v1/tools/tunnels/{id}/install", s.handleInstallTunnel)
	reg("PUT /api/v1/tools/tunnels/{id}/config", s.handleSaveTunnelConfig)
	reg("POST /api/v1/tools/tunnels/{id}/{action}", s.handleTunnelAction)
	reg("GET /api/v1/tools/tunnels/{id}/logs", s.handleTunnelLogs)
	reg("DELETE /api/v1/tools/tunnels/{id}", s.handleUninstallTunnel)

	// Files, Snapshots & Trash
	reg("GET /api/v1/files/list", s.handleFilesList)
	reg("GET /api/v1/files/content", s.handleFilesRead)
	reg("PUT /api/v1/files/content", s.handleFilesWrite)
	reg("POST /api/v1/files/mkdir", s.handleFilesMkdir)
	reg("POST /api/v1/files/rename", s.handleFilesRename)
	reg("POST /api/v1/files/copy", s.handleFilesCopy)
	reg("POST /api/v1/files/move", s.handleFilesMove)
	reg("POST /api/v1/files/chmod", s.handleFilesChmod)
	reg("POST /api/v1/files/chown", s.handleFilesChown)
	reg("POST /api/v1/files/compress", s.handleFilesCompress)
	reg("POST /api/v1/files/extract", s.handleFilesExtract)
	reg("POST /api/v1/files/upload", s.handleFilesUpload)
	reg("GET /api/v1/files/download", s.handleFilesDownload)
	reg("POST /api/v1/files/delete", s.handleFilesDelete)
	reg("GET /api/v1/files/search", s.handleFilesSearch)
	reg("GET /api/v1/files/checksum", s.handleFilesChecksum)
	reg("POST /api/v1/files/remote-download", s.handleFilesRemoteDownload)
	reg("GET /api/v1/files/trash", s.handleFilesTrash)
	reg("POST /api/v1/files/trash/{id}/restore", s.handleFilesRestoreTrash)
	reg("DELETE /api/v1/files/trash/{id}", s.handleFilesDeleteTrash)
	reg("DELETE /api/v1/files/trash", s.handleFilesEmptyTrash)
	reg("POST /api/v1/files/transfer-node", s.handleTransferNodeFile)
	reg("POST /api/v1/files/receive", s.handleReceiveNodeFile)
	reg("GET /api/v1/snapshots", s.handleListSnapshots)
	reg("GET /api/v1/snapshots/all", s.handleListAllSnapshots)
	reg("POST /api/v1/snapshots/rollback", s.handleRollbackSnapshot)

	// Firewall & Forwards & Traffic & Host Network
	reg("GET /api/v1/forwards/local-ports", s.handleLocalExposedPorts)
	reg("POST /api/v1/forwards/agent-sync", s.handleAgentSyncForwards)
	reg("GET /api/v1/forwards/agent-stats", s.handleAgentForwardStats)
	reg("GET /api/v1/forwards", s.handleListForwards)
	reg("POST /api/v1/forwards", s.handleCreateForward)
	reg("PUT /api/v1/forwards/{id}", s.handleUpdateForward)
	reg("POST /api/v1/forwards/{id}/toggle", s.handleToggleForward)
	reg("DELETE /api/v1/forwards/{id}", s.handleDeleteForward)
	reg("GET /api/v1/network/interfaces", s.handleNetworkInterfaces)
	reg("GET /api/v1/network/tables", s.handleNetworkTables)
	reg("GET /api/v1/network/traffic", s.handleTrafficSummary)
	reg("PUT /api/v1/network/traffic/config", s.handleTrafficSaveConfig)
	reg("POST /api/v1/network/traffic/reset", s.handleTrafficReset)
	reg("GET /api/v1/firewall/status", s.handleFirewallStatus)
	reg("POST /api/v1/firewall/toggle", s.handleFirewallToggle)
	reg("POST /api/v1/firewall/rules", s.handleFirewallAddRule)
	reg("DELETE /api/v1/firewall/rules", s.handleFirewallDeleteRule)
	reg("POST /api/v1/firewall/confirm", s.handleFirewallConfirm)
	reg("POST /api/v1/firewall/rollback", s.handleFirewallRollback)
	reg("GET /api/v1/firewall/listening-ports", s.handleListeningPorts)

	// Processes, Services, Disks, Swap
	reg("GET /api/v1/processes", s.handleListProcesses)
	reg("POST /api/v1/processes/{pid}/kill", s.handleKillProcess)
	reg("GET /api/v1/services", s.handleListServices)
	reg("POST /api/v1/services/daemon-reload", s.handleServiceDaemonReload)
	reg("POST /api/v1/services/custom", s.handleCreateCustomService)
	reg("DELETE /api/v1/services/custom/{name}", s.handleDeleteCustomService)
	reg("GET /api/v1/services/{name}/unit", s.handleGetServiceUnit)
	reg("GET /api/v1/services/{name}/logs", s.handleServiceLogs)
	reg("POST /api/v1/services/{name}/{action}", s.handleServiceAction)
	reg("GET /api/v1/journal", s.handleQueryJournal)
	reg("GET /api/v1/disks/mounts", s.handleDiskMounts)
	reg("GET /api/v1/disks/analyze", s.handleDiskAnalyze)
	reg("POST /api/v1/disks/swap", s.handleDiskSwap)
	reg("POST /api/v1/disks/clean/scan", s.handleDiskCleanScan)
	reg("POST /api/v1/disks/clean/execute", s.handleDiskCleanExec)
	reg("GET /api/v1/disks/smart", s.handleDiskSmart)
	reg("POST /api/v1/disks/smart/install", s.handleDiskSmartInstall)
	reg("GET /api/v1/disks/remotes", s.handleListRemoteMounts)
	reg("POST /api/v1/disks/remotes", s.handleSaveRemoteMount)
	reg("POST /api/v1/disks/remotes/{id}/mount", s.handleMountRemote)
	reg("POST /api/v1/disks/remotes/{id}/unmount", s.handleUnmountRemote)
	reg("DELETE /api/v1/disks/remotes/{id}", s.handleDeleteRemoteMount)
	reg("GET /api/v1/disks/fstab", s.handleDiskListFstab)
	reg("POST /api/v1/disks/fstab", s.handleDiskAddFstab)
	reg("DELETE /api/v1/disks/fstab/{lineNo}", s.handleDiskDeleteFstab)
	reg("POST /api/v1/disks/fstab/verify", s.handleDiskVerifyFstab)
	reg("POST /api/v1/disks/fstab/mount-all", s.handleDiskMountAllFstab)

	// SSH Keys/Hosts/SSHD
	reg("GET /api/v1/ssh/keys", s.handleListSSHKeys)
	reg("POST /api/v1/ssh/keys", s.handleGenSSHKey)
	reg("POST /api/v1/ssh/keys/{id}/authorize", s.handleAuthorizeSSHKey)
	reg("POST /api/v1/ssh/keys/{id}/private", s.handleRevealSSHPrivateKey)
	reg("POST /api/v1/ssh/authorize-pubkey", s.handleAuthorizeSSHPublicKey)
	reg("DELETE /api/v1/ssh/keys/{id}", s.handleDeleteSSHKey)
	reg("GET /api/v1/ssh/hosts", s.handleListSSHHosts)
	reg("POST /api/v1/ssh/hosts", s.handleSaveSSHHost)
	reg("PUT /api/v1/ssh/hosts/{id}", s.handleSaveSSHHost)
	reg("DELETE /api/v1/ssh/hosts/{id}", s.handleDeleteSSHHost)
	reg("GET /api/v1/ssh/sshd-config", s.handleGetSSHDConfig)
	reg("PUT /api/v1/ssh/sshd-config", s.handlePutSSHDConfig)

	// Crons, CVE, Tuning, Tasks
	reg("GET /api/v1/crons", s.handleListCrons)
	reg("POST /api/v1/crons", s.handleCreateCron)
	reg("PUT /api/v1/crons/{id}", s.handleUpdateCron)
	reg("POST /api/v1/crons/{id}/run", s.handleRunCron)
	reg("POST /api/v1/crons/{id}/toggle", s.handleToggleCron)
	reg("DELETE /api/v1/crons/{id}", s.handleDeleteCron)
	reg("GET /api/v1/crons/{id}/runs", s.handleCronRuns)

	reg("POST /api/v1/security/cve/scan", s.handleCVEScan)
	reg("GET /api/v1/security/cve/latest", s.handleCVELatest)
	reg("POST /api/v1/security/cve/fix", s.handleCVEFix)
	reg("POST /api/v1/security/cve/fix-all", s.handleCVEFixAll)
	reg("POST /api/v1/security/cve/fix-security", s.handleCVEFixSecurity)
	reg("GET /api/v1/security/baseline/node", s.handleSecurityBaselineNode)

	reg("GET /api/v1/tasks", s.handleListTasks)
	reg("POST /api/v1/tasks/{id}/cancel", s.handleCancelTask)
	reg("DELETE /api/v1/tasks", s.handleClearTasks)
	reg("GET /api/v1/host/tuning", s.handleGetTuning)
	reg("PUT /api/v1/host/tuning", s.handlePutTuning)
	reg("GET /api/v1/host/system", s.handleGetHostSystem)
	reg("PUT /api/v1/host/system", s.handlePutHostSystem)
	reg("GET /api/v1/host/network-files", s.handleGetNetworkFiles)
	reg("PUT /api/v1/host/network-files", s.handlePutNetworkFiles)
	reg("POST /api/v1/host/power", s.handleHostPower)
	reg("POST /api/v1/host/exec", s.handleHostExec)
	reg("GET /api/v1/host/packages", s.handleHostListPackages)
	reg("POST /api/v1/host/packages/action", s.handleHostPackageAction)
	reg("GET /api/v1/host/users", s.handleHostListUsers)
	reg("POST /api/v1/host/users", s.handleHostCreateUser)
	reg("PUT /api/v1/host/users/{username}", s.handleHostUpdateUser)
	reg("DELETE /api/v1/host/users/{username}", s.handleHostDeleteUser)
	reg("GET /api/v1/host/logs", s.handleHostListLogs)
	reg("GET /api/v1/host/logs/read", s.handleHostReadLog)
	reg("GET /api/v1/security/ssh-guard", s.handleGetSSHGuard)
	reg("PUT /api/v1/security/ssh-guard/config", s.handlePutSSHGuardConfig)
	reg("POST /api/v1/security/ssh-guard/scan", s.handleScanSSHGuard)
	reg("POST /api/v1/security/ssh-guard/bans", s.handleBanSSHGuard)
	reg("DELETE /api/v1/security/ssh-guard/bans/{ip}", s.handleUnbanSSHGuard)
	reg("DELETE /api/v1/security/ssh-guard/bans", s.handleClearSSHGuard)
}

func (s *Server) Router(withUI bool) http.Handler {
	mux := http.NewServeMux()

	// Public / Entrance / Agent WS
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		if withUI && !s.authSvc.CheckEntrance(r) {
			ip := net.ParseIP(s.authSvc.ClientIP(r))
			if ip == nil || !ip.IsLoopback() {
				w.WriteHeader(http.StatusNotFound)
				return
			}
		}
		auth.WriteJSON(w, 200, 0, map[string]any{"status": "ok"}, "ok")
	})
	mux.HandleFunc("GET /entrance/{code}", s.authSvc.RateLimit(true, s.handleEntrance))
	mux.HandleFunc("GET /entrance/{code}/", s.authSvc.RateLimit(true, s.handleEntrance))
	mux.HandleFunc("POST /api/v1/auth/login", s.authSvc.RateLimit(true, s.handleLogin))
	mux.HandleFunc("POST /api/v1/auth/2fa/verify", s.authSvc.RateLimit(true, s.handleVerify2FA))
	mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /ws/agent", s.hub.HandleAgentWS)
	mux.HandleFunc("GET /api/v1/agent/install.sh", s.handleAgentInstallScript)
	mux.HandleFunc("GET /api/v1/agent/binary", s.handleAgentBinary)
	mux.HandleFunc("GET /api/v1/public/status/{slug}", s.handlePublicStatusJSON)
	mux.HandleFunc("GET /api/v1/public/demo-info", s.handlePublicDemoInfo)
	mux.HandleFunc("POST /api/v1/public/deploy-webhook/{id}", s.authSvc.RateLimit(true, s.handleDeployWebhook))
	if withUI {
		mux.HandleFunc("GET /status/{slug}", s.handlePublicStatusHTML)
		mux.HandleFunc("GET /status/{slug}/", s.handlePublicStatusHTML)
	}

	// Authenticated routes
	reg := func(pattern string, h http.HandlerFunc) {
		mux.HandleFunc(pattern, s.authSvc.RequireAuth(s.withNodeProxy(h)))
	}

	s.registerNodeAPIRoutes(reg)

	// Auth / Sessions / API Keys / Users
	reg("GET /api/v1/auth/me", s.handleAuthMe)
	reg("POST /api/v1/auth/2fa/setup", s.handle2FASetup)
	reg("POST /api/v1/auth/2fa/enable", s.handle2FAEnable)
	reg("POST /api/v1/auth/2fa/disable", s.handle2FADisable)
	reg("GET /api/v1/auth/sessions", s.handleListSessions)
	reg("DELETE /api/v1/auth/sessions/{id}", s.handleRevokeSession)
	reg("GET /api/v1/auth/api-keys", s.handleListAPIKeys)
	reg("POST /api/v1/auth/api-keys", s.handleCreateAPIKey)
	reg("DELETE /api/v1/auth/api-keys/{id}", s.handleDeleteAPIKey)
	reg("GET /api/v1/auth/users", s.handleListUsers)
	reg("POST /api/v1/auth/users", s.handleCreateUser)
	reg("PUT /api/v1/auth/users/{id}", s.handleUpdateUser)
	reg("DELETE /api/v1/auth/users/{id}", s.handleDeleteUser)
	s.registerRBACRoutes(reg)

	// WebSocket streams (browser <-> master or master <-> remote agent)
	mux.HandleFunc("GET /ws/v1/metrics/live", s.authSvc.RequireAuth(s.handleMetricsWS))
	mux.HandleFunc("GET /ws/v1/docker/containers/{id}/logs", s.authSvc.RequireAuth(s.handleDockerLogsWS))
	mux.HandleFunc("GET /ws/v1/docker/containers/{id}/exec", s.authSvc.RequireAuth(s.handleDockerExecWS))
	mux.HandleFunc("GET /ws/v1/docker/stacks/{id}/logs", s.authSvc.RequireAuth(s.handleDockerStackLogsWS))
	mux.HandleFunc("GET /ws/v1/ssh/terminal", s.authSvc.RequireAuth(s.handleSSHTerminalWS))
	reg("GET /api/v1/metrics/prometheus", s.handlePrometheusMetrics)

	// Master-coordinated Tools (NodeQuality & iperf3)
	reg("GET /api/v1/tools/nodequality/runs", s.handleNQListRuns)
	reg("GET /api/v1/tools/nodequality/runs/{id}", s.handleNQGetRun)
	reg("POST /api/v1/tools/nodequality/runs", s.handleNQStartRun)
	reg("POST /api/v1/tools/nodequality/runs/{id}/cancel", s.handleNQCancelRun)
	reg("DELETE /api/v1/tools/nodequality/runs/{id}", s.handleNQDeleteRun)
	reg("GET /api/v1/tools/iperf3/server", s.handleIperf3ServerStatus)
	reg("POST /api/v1/tools/iperf3/server", s.handleIperf3ServerToggle)
	reg("GET /api/v1/tools/iperf3/public-nodes", s.handleIperf3PublicNodes)
	reg("POST /api/v1/tools/iperf3/public-nodes/refresh", s.handleIperf3PublicNodesRefresh)
	reg("GET /api/v1/tools/iperf3/runs", s.handleIperf3ListRuns)
	reg("GET /api/v1/tools/iperf3/runs/{id}", s.handleIperf3GetRun)
	reg("POST /api/v1/tools/iperf3/runs", s.handleIperf3StartRun)
	reg("POST /api/v1/tools/iperf3/runs/{id}/cancel", s.handleIperf3CancelRun)
	reg("DELETE /api/v1/tools/iperf3/runs/{id}", s.handleIperf3DeleteRun)

	// Master-only Network, Security, AI, Notify, Audits, Settings & System
	reg("GET /api/v1/wg/topology", s.handleWGTopology)
	reg("POST /api/v1/wg/deploy-ssh", s.handleWGDeploySSH)
	reg("POST /api/v1/wg/reconcile", s.handleWGReconcile)
	reg("POST /api/v1/wg/sync", s.handleWGSyncNodes)
	reg("POST /api/v1/wg/clients", s.handleWGAddClient)
	reg("GET /api/v1/wg/clients/{id}/export", s.handleWGExportClient)
	reg("DELETE /api/v1/wg/clients/{id}", s.handleWGDeletePeer)
	reg("GET /api/v1/nodes", s.handleListNodes)
	reg("GET /api/v1/nodes/overview", s.handleNodesOverview)
	s.registerFleetRoutes(reg)
	s.registerFleetExtraRoutes(reg)
	reg("GET /api/v1/forwards/exposed-ports", s.handleExposedPortsMatrix)
	reg("POST /api/v1/forwards/sync-subscriptions", s.handleSyncForwardSubscriptions)
	reg("POST /api/v1/forwards/probe", s.handleProbeForwards)
	reg("POST /api/v1/forwards/dns-lb", s.handleSyncDNSLoadBalance)
	reg("POST /api/v1/nodes", s.handleCreateNode)
	reg("PUT /api/v1/nodes/reorder", s.handleReorderNodes)
	reg("PUT /api/v1/nodes/{id}", s.handleUpdateNode)
	reg("POST /api/v1/nodes/{id}/rotate-token", s.handleRotateNodeToken)
	reg("POST /api/v1/nodes/upgrade-all", s.handleNodesUpgradeAll)
	reg("POST /api/v1/nodes/batch-exec", s.handleNodesBatchExec)
	reg("POST /api/v1/nodes/batch-file", s.handleNodesBatchFile)
	reg("DELETE /api/v1/nodes/{id}", s.handleDeleteNode)
	reg("GET /api/v1/ssh/known-hosts", s.handleListSSHKnownHosts)
	reg("DELETE /api/v1/ssh/known-hosts/{host}", s.handleDeleteSSHKnownHost)

	reg("GET /api/v1/security/ip-blacklist", s.handleListIPBlacklist)
	reg("POST /api/v1/security/ip-blacklist", s.handleBanIP)
	reg("DELETE /api/v1/security/ip-blacklist/{ip}", s.handleUnbanIP)
	reg("DELETE /api/v1/security/ip-blacklist", s.handleClearIPBlacklist)

	reg("GET /api/v1/ai/providers", s.handleListAIProviders)
	reg("POST /api/v1/ai/providers", s.handleSaveAIProvider)
	reg("DELETE /api/v1/ai/providers/{id}", s.handleDeleteAIProvider)
	reg("POST /api/v1/ai/providers/models", s.handleFetchAIModels)
	reg("POST /api/v1/ai/chat/stream", s.handleAIChatStream)
	s.registerAIOpsRoutes(reg)
	s.registerAIInspectRoutes(reg)

	reg("GET /api/v1/notifications/channels", s.handleListNotifyChannels)
	reg("POST /api/v1/notifications/channels", s.handleSaveNotifyChannel)
	reg("DELETE /api/v1/notifications/channels/{id}", s.handleDeleteNotifyChannel)
	reg("POST /api/v1/notifications/channels/{id}/test", s.handleTestNotifyChannel)

	reg("GET /api/v1/monitors/uptime", s.handleListUptimeMonitors)
	reg("POST /api/v1/monitors/uptime", s.handleSaveUptimeMonitor)
	reg("POST /api/v1/monitors/uptime/{id}/probe", s.handleProbeUptimeMonitor)
	reg("GET /api/v1/monitors/uptime/{id}/history", s.handleUptimeMonitorHistory)
	reg("DELETE /api/v1/monitors/uptime/{id}", s.handleDeleteUptimeMonitor)
	reg("GET /api/v1/monitors/rules", s.handleListAlertRules)
	reg("POST /api/v1/monitors/rules", s.handleSaveAlertRule)
	reg("DELETE /api/v1/monitors/rules/{id}", s.handleDeleteAlertRule)
	reg("GET /api/v1/monitors/events", s.handleListAlertEvents)
	reg("DELETE /api/v1/monitors/events", s.handleClearAlertEvents)
	reg("GET /api/v1/monitors/status-pages", s.handleListStatusPages)
	reg("POST /api/v1/monitors/status-pages", s.handleSaveStatusPage)
	reg("DELETE /api/v1/monitors/status-pages/{id}", s.handleDeleteStatusPage)

	reg("GET /api/v1/security/baseline", s.handleSecurityBaseline)
	reg("GET /api/v1/ddns", s.handleListDDNS)
	reg("POST /api/v1/ddns", s.handleSaveDDNS)
	reg("POST /api/v1/ddns/{id}/run", s.handleRunDDNS)
	reg("POST /api/v1/ddns/{id}/toggle", s.handleToggleDDNS)
	reg("DELETE /api/v1/ddns/{id}", s.handleDeleteDDNS)
	reg("GET /api/v1/ddns/detect-ip", s.handleDetectDDNSIP)
	reg("GET /api/v1/snippets", s.handleListSnippets)
	reg("POST /api/v1/snippets", s.handleSaveSnippet)
	reg("DELETE /api/v1/snippets/{id}", s.handleDeleteSnippet)

	reg("GET /api/v1/audits", s.handleListAudits)
	reg("DELETE /api/v1/audits", s.handleClearAudits)
	reg("GET /api/v1/settings", s.handleGetSettings)
	reg("PUT /api/v1/settings", s.handlePutSettings)
	reg("PUT /api/v1/settings/password", s.handleChangePassword)
	reg("GET /api/v1/settings/tls", s.handleGetPanelTLS)
	reg("POST /api/v1/settings/tls/upload", s.handleUploadPanelTLS)
	reg("POST /api/v1/settings/tls/issue", s.handleIssuePanelTLS)
	reg("DELETE /api/v1/settings/tls/custom", s.handleDeletePanelTLSCustom)
	reg("POST /api/v1/settings/migration/export", s.handleExportMigration)
	reg("POST /api/v1/settings/migration/import", s.handleImportMigration)
	reg("GET /api/v1/system/version", s.handleSystemVersion)
	reg("GET /api/v1/system/update/status", s.handleSystemUpdateStatus)
	reg("POST /api/v1/system/update", s.handleSystemUpdate)
	reg("POST /api/v1/system/update/upload", s.handleSystemUpdateUpload)
	reg("POST /api/v1/system/uninstall", s.handleSystemUninstall)

	if withUI {
		uiHandler := embedfs.Handler()
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				auth.WriteJSON(w, http.StatusNotFound, 40404, nil, "API endpoint not found")
				return
			}
			if strings.HasPrefix(r.URL.Path, "/ws/") {
				http.NotFound(w, r)
				return
			}
			if banned, _ := s.authSvc.CheckIPBlacklist(r); banned {
				http.Error(w, "403 Forbidden: IP blacklisted for 24 hours due to repeated failed logins", http.StatusForbidden)
				return
			}
			if !s.authSvc.CheckIPWhitelist(r) {
				http.Error(w, "403 Forbidden: IP not in whitelist", http.StatusForbidden)
				return
			}
			if expected := strings.Trim(strings.TrimSpace(s.st.GetSetting("entrance_code")), "/"); expected != "" {
				trimmed := strings.Trim(r.URL.Path, "/")
				if r.Method == http.MethodGet && subtle.ConstantTimeCompare([]byte(trimmed), []byte(expected)) == 1 {
					s.setEntranceCookie(w, r, expected)
					http.Redirect(w, r, "/", http.StatusFound)
					return
				}
				if !s.authSvc.CheckEntrance(r) {
					if trimmed != "" && trimmed != "favicon.ico" && trimmed != "robots.txt" && !strings.HasPrefix(trimmed, "apple-touch-icon") && !isPWAStaticAsset(trimmed) {
						s.authSvc.RecordEntranceFail(s.authSvc.ClientIP(r), r.UserAgent())
					}
					w.WriteHeader(http.StatusNotFound)
					return
				}
			}
			if !s.authSvc.CheckEntrance(r) {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			uiHandler.ServeHTTP(w, r)
		})
	}

	return s.securityHeaders(s.demoModeGuard(gzipMiddleware(mux)))
}
