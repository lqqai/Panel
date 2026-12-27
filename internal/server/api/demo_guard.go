package api

import (
	"net/http"
	"os"
	"strings"

	"panel/internal/auth"
)

func isDemoMode() bool {
	return strings.TrimSpace(os.Getenv("PANEL_DEMO_MODE")) == "1"
}

var demoDeniedReadPrefixes = []string{
	"/api/v1/agent",
	"/api/v1/files",
	"/api/v1/snapshots",
	"/api/v1/databases/sqlite",
	"/api/v1/auth/users",
	"/api/v1/auth/api-keys",
	"/api/v1/auth/sessions",
	"/api/v1/settings",
	"/api/v1/ai/providers",
	"/api/v1/notifications/channels",
	"/api/v1/dns/accounts",
"/api/v1/cloudflare",
	"/api/v1/ddns",
	"/api/v1/storages",
	"/api/v1/backups",
	"/api/v1/certs",
	"/api/v1/ssh",
	"/api/v1/security/ip-blacklist",
	"/api/v1/security/ssh-guard",
	"/api/v1/security/baseline",
	"/api/v1/audits",
	"/api/v1/host/network-files",
	"/api/v1/host/packages",
	"/api/v1/host/users",
	"/api/v1/host/logs",
	"/api/v1/disks/remotes",
	"/api/v1/disks/fstab",
	"/api/v1/docker/stacks",
	"/api/v1/docker/registries",
	"/api/v1/journal",
	"/api/v1/tools/tunnels",
	"/api/v1/snippets",
	"/api/v1/crons",
	"/api/v1/metrics/prometheus",
	"/api/v1/automation",
	"/api/v1/iac",
	"/api/v1/mcp",
	"/api/v1/network/mesh",
	"/api/v1/settings/sso",
	"/api/v1/ai/playbooks",
	"/api/v1/backups/dr",
	"/api/v1/backups/incremental",
	"/api/v1/mobile/push-tokens",
	"/api/v1/deploys/env-groups",
	"/api/v1/plugins",
	"/api/v1/zerotrust",
	"/api/v1/pve",
	"/api/v1/ai/infra",
	"/api/v1/ai/gateway",
	"/api/v1/disks/pools",
}

var demoDeniedReadSuffixes = []string{
	"/password",
	"/private",
	"/export",
	"/download",
	"/unit",
	"/logs",
	"/conf",
	"/config",
	"/redis",
}

func isDemoDeniedReadPath(path string) bool {
	for _, pre := range demoDeniedReadPrefixes {
		if path == pre || strings.HasPrefix(path, pre+"/") {
			return true
		}
	}
	for _, suf := range demoDeniedReadSuffixes {
		if strings.HasSuffix(path, suf) {
			return true
		}
	}
	return false
}

// demoModeGuard enforces a strict read-only, non-sensitive sandbox whenever PANEL_DEMO_MODE=1.
func (s *Server) demoModeGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isDemoMode() {
			next.ServeHTTP(w, r)
			return
		}
		path := r.URL.Path
		if strings.HasPrefix(path, "/ws/") {
			if r.Method == http.MethodGet && path == "/ws/v1/metrics/live" {
				next.ServeHTTP(w, r)
				return
			}
			auth.WriteJSON(w, http.StatusForbidden, 40309, nil, "公开演示模式已禁用交互式终端与日志流")
			return
		}
		if strings.HasPrefix(path, "/api/") {
			isRead := r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions
			if !isRead {
				if r.Method == http.MethodPost && (path == "/api/v1/auth/login" || path == "/api/v1/auth/logout") {
					next.ServeHTTP(w, r)
					return
				}
				auth.WriteJSON(w, http.StatusForbidden, 40309, nil, "公开演示模式仅支持只读浏览")
				return
			}
			if isDemoDeniedReadPath(path) {
				auth.WriteJSON(w, http.StatusForbidden, 40309, nil, "公开演示模式已隐藏敏感数据接口")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
