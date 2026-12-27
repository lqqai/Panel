package auth

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

// AllPermissionModules lists every RBAC module shown in the role permission matrix.
var AllPermissionModules = []string{
	"dashboard",
	"nodes",
	"containers",
	"apps",
	"websites",
	"databases",
	"runtimes",
	"deploys",
	"files",
	"terminal",
	"network",
	"processes",
	"disks",
	"hostsys",
	"crons",
	"backups",
	"monitors",
	"tools",
	"ai",
	"security",
	"settings",
	"users",
	"roles",
	"system",
}

// BuiltinRoleDef defines one seeded role row.
type BuiltinRoleDef struct {
	ID          string
	Name        string
	Description string
	Permissions map[string][]string
}

// BuiltinRoles returns the three default roles seeded into the roles table.
func BuiltinRoles() []BuiltinRoleDef {
	opPerms := map[string][]string{}
	for _, m := range AllPermissionModules {
		switch m {
		case "users", "roles", "settings", "security", "system":
			continue
		default:
			opPerms[m] = []string{"read", "write", "exec"}
		}
	}
	return []BuiltinRoleDef{
		{
			ID:          "admin",
			Name:        "admin",
			Description: "超级管理员，拥有全部节点与模块权限",
			Permissions: map[string][]string{"*": {"read", "write", "exec"}},
		},
		{
			ID:          "operator",
			Name:        "operator",
			Description: "运维人员，可操作全部业务模块，不可管理用户/角色/系统设置与安全策略",
			Permissions: opPerms,
		},
		{
			ID:          "viewer",
			Name:        "viewer",
			Description: "只读观察者，仅可浏览非敏感监控与状态信息",
			Permissions: map[string][]string{"*": {"read"}},
		},
	}
}

// AllowsPerm checks whether a permission map grants (module, action).
func AllowsPerm(perms map[string][]string, module, action string) bool {
	if module == "self" {
		return true
	}
	if len(perms) == 0 {
		return false
	}
	if containsAction(perms["*"], action) {
		return true
	}
	if containsAction(perms[module], action) {
		return true
	}
	return false
}

func containsAction(list []string, target string) bool {
	for _, a := range list {
		if a == "*" || strings.EqualFold(a, target) {
			return true
		}
	}
	return false
}

// AllowsNode reports whether the principal is allowed to access nodeID.
func (p *Principal) AllowsNode(nodeID string) bool {
	if p == nil {
		return false
	}
	if p.IsAdmin() {
		return true
	}
	nid := strings.TrimSpace(nodeID)
	if nid == "" {
		nid = "local"
	}
	// Empty NodeGrants means unrestricted for backwards compatibility with legacy users.
	if len(p.NodeGrants) == 0 {
		return true
	}
	for _, g := range p.NodeGrants {
		if g == "*" || g == nid {
			return true
		}
	}
	return false
}

// AllowedContainersForNode returns the container allowlist for nodeID, or nil if unrestricted.
func (p *Principal) AllowedContainersForNode(nodeID string) []string {
	if p == nil || p.IsAdmin() || len(p.ContainerGrants) == 0 {
		return nil
	}
	nid := strings.TrimSpace(nodeID)
	if nid == "" {
		nid = "local"
	}
	if list, ok := p.ContainerGrants[nid]; ok && len(list) > 0 {
		return list
	}
	return nil
}

// AllowsContainer checks whether the principal may access containerName on nodeID.
func (p *Principal) AllowsContainer(nodeID, containerName string) bool {
	allow := p.AllowedContainersForNode(nodeID)
	if len(allow) == 0 {
		return true
	}
	clean := strings.TrimPrefix(strings.TrimSpace(containerName), "/")
	for _, a := range allow {
		if a == "*" || strings.EqualFold(a, clean) {
			return true
		}
	}
	return false
}

// HasPerm checks whether the principal has (module, action).
func (p *Principal) HasPerm(module, action string) bool {
	if p == nil {
		return false
	}
	if module == "self" {
		return true
	}
	if p.IsAdmin() {
		return true
	}
	if len(p.Permissions) > 0 {
		return AllowsPerm(p.Permissions, module, action)
	}
	// Fallback for legacy viewer principals without a loaded permission map.
	if p.IsViewer() {
		return action == "read"
	}
	return false
}

// IsCustomRole reports whether the principal uses a role other than builtin admin/viewer.
func (p *Principal) IsCustomRole() bool {
	if p == nil {
		return false
	}
	r := strings.ToLower(strings.TrimSpace(p.Role))
	return r != "" && r != "admin" && r != "viewer"
}

// ResolveRoutePermission maps an authenticated API or WS route to (module, action, mapped).
// Unmapped routes return mapped=false and are denied by default for non-admin users.
func ResolveRoutePermission(method, path string) (module, action string, mapped bool) {
	isRead := method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
	defaultAct := "write"
	if isRead {
		defaultAct = "read"
	}

	// Self-service endpoints accessible to every signed-in user.
	switch {
	case path == "/api/v1/auth/me",
		path == "/api/v1/auth/logout",
		strings.HasPrefix(path, "/api/v1/auth/2fa/"),
		strings.HasPrefix(path, "/api/v1/auth/sessions"),
		strings.HasPrefix(path, "/api/v1/auth/passkeys"),
		path == "/api/v1/settings/password",
		path == "/api/v1/mobile/push-tokens",
		strings.HasPrefix(path, "/api/v1/mobile/push-tokens/"):
		return "self", defaultAct, true
	}

	// Interactive WebSocket shell endpoints require exec.
	if path == "/ws/v1/ssh/terminal" {
		return "terminal", "exec", true
	}
	if strings.HasPrefix(path, "/ws/v1/docker/containers/") && strings.HasSuffix(path, "/exec") {
		return "containers", "exec", true
	}
	if strings.HasPrefix(path, "/ws/v1/docker/") {
		return "containers", "read", true
	}
	if path == "/ws/v1/logs/tail" {
		return "monitors", "read", true
	}
	if strings.HasPrefix(path, "/ws/v1/deploys/") {
		return "deploys", "read", true
	}
	if path == "/ws/v1/metrics/live" {
		return "dashboard", "read", true
	}

	// Explicit overrides.
	if path == "/api/v1/ai/command/execute" || path == "/api/v1/host/exec" || path == "/api/v1/nodes/batch-exec" {
		return "terminal", "exec", true
	}
	if path == "/api/v1/metrics/prometheus" || strings.HasPrefix(path, "/api/v1/metrics/") {
		return "dashboard", "read", true
	}

	prefixTable := []struct {
		prefix string
		mod    string
	}{
		{"/api/v1/auth/roles", "roles"},
		{"/api/v1/auth/users", "users"},
		{"/api/v1/auth/api-keys", "users"},
		{"/api/v1/settings", "settings"},
		{"/api/v1/plugins", "settings"},
		{"/api/v1/system", "system"},
		{"/api/v1/pve", "nodes"},
		{"/api/v1/zerotrust", "network"},
		{"/api/v1/audits", "security"},
		{"/api/v1/security", "security"},
		{"/api/v1/nodes", "nodes"},
		{"/api/v1/fleet", "nodes"},
		{"/api/v1/docker", "containers"},
		{"/api/v1/runtime", "containers"},
		{"/api/v1/swarm", "containers"},
		{"/api/v1/k3s", "containers"},
		{"/api/v1/apps", "apps"},
		{"/api/v1/websites", "websites"},
		{"/api/v1/streams", "websites"},
		{"/api/v1/certs", "websites"},
		{"/api/v1/dns", "websites"},
		{"/api/v1/cloudflare", "network"},
		{"/api/v1/ddns", "websites"},
		{"/api/v1/databases", "databases"},
		{"/api/v1/catalog", "runtimes"},
		{"/api/v1/runtimes", "runtimes"},
		{"/api/v1/deploys", "deploys"},
		{"/api/v1/files", "files"},
		{"/api/v1/snapshots", "files"},
		{"/api/v1/forwards", "network"},
		{"/api/v1/network", "network"},
		{"/api/v1/firewall", "network"},
		{"/api/v1/wg", "network"},
		{"/api/v1/processes", "processes"},
		{"/api/v1/services", "processes"},
		{"/api/v1/journal", "processes"},
		{"/api/v1/logs", "monitors"},
		{"/api/v1/disks", "disks"},
		{"/api/v1/ssh", "terminal"},
		{"/api/v1/host", "hostsys"},
		{"/api/v1/crons", "crons"},
		{"/api/v1/tasks", "dashboard"},
		{"/api/v1/snippets", "tools"},
		{"/api/v1/tools", "tools"},
		{"/api/v1/storages", "backups"},
		{"/api/v1/backups", "backups"},
		{"/api/v1/notifications", "monitors"},
		{"/api/v1/monitors", "monitors"},
		{"/api/v1/automation", "monitors"},
		{"/api/v1/ai", "ai"},
		{"/api/v1/mcp", "ai"},
		{"/api/v1/iac", "settings"},
		{"/api/v1/mobile", "dashboard"},
		{"/api/v1/waf", "security"},
	}
	for _, entry := range prefixTable {
		if path == entry.prefix || strings.HasPrefix(path, entry.prefix+"/") {
			return entry.mod, defaultAct, true
		}
	}
	return "", defaultAct, false
}

// denyAuditLimiter throttles RBAC denial audit rows so a noisy client cannot flood audit_logs.
type denyAuditLimiter struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

var rbacDenyLimiter = &denyAuditLimiter{seen: map[string]time.Time{}}

func (l *denyAuditLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if last, ok := l.seen[key]; ok && now.Sub(last) < 30*time.Second {
		return false
	}
	if len(l.seen) > 2048 {
		for k, ts := range l.seen {
			if now.Sub(ts) >= 30*time.Second {
				delete(l.seen, k)
			}
		}
	}
	l.seen[key] = now
	return true
}

func parseJSONStringList(raw string) []string {
	var out []string
	if strings.TrimSpace(raw) == "" {
		return out
	}
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

func parseContainerGrants(raw string) map[string][]string {
	out := map[string][]string{}
	if strings.TrimSpace(raw) == "" || strings.TrimSpace(raw) == "{}" {
		return out
	}
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

func parsePermissionsMap(raw string) map[string][]string {
	out := map[string][]string{}
	if strings.TrimSpace(raw) == "" || strings.TrimSpace(raw) == "{}" {
		return out
	}
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}
