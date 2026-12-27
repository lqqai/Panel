package plugins

import (
	"encoding/json"
	"strings"
	"time"

	"panel/internal/store"
)

// BuiltinPlugin describes a toggleable vertical module in Panel.
type BuiltinPlugin struct {
	ID          string `json:"id"`
	NameZH      string `json:"name_zh"`
	NameEN      string `json:"name_en"`
	Category    string `json:"category"`
	Description string `json:"description"`
	Enabled     bool   `json:"enabled"`
}

// ExternalPlugin describes a user-registered HTTP/Webhook extension.
type ExternalPlugin struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Category      string   `json:"category"`
	Description   string   `json:"description"`
	EndpointURL   string   `json:"endpoint_url"`
	WebhookEvents []string `json:"webhook_events"`
	UIMount       string   `json:"ui_mount"`
	LastPingOK    bool     `json:"last_ping_ok"`
	LastPingAt    int64    `json:"last_ping_at"`
	LastPingMs    int64    `json:"last_ping_ms"`
	Enabled       bool     `json:"enabled"`
	CreatedAt     int64    `json:"created_at"`
}

const settingsKey = "plugins_state_json"

var defaultCatalog = []BuiltinPlugin{
	{ID: "tools_pt", NameZH: "PT / Seedbox 工具", NameEN: "PT / Seedbox Tools", Category: "tools", Description: "qBittorrent / Vertex 调优与安装工具", Enabled: true},
	{ID: "tools_emby", NameZH: "Emby + 115 套件", NameEN: "Emby + 115 Stack", Category: "tools", Description: "Emby 与 QMediaSync 影音直连套件", Enabled: true},
	{ID: "tools_tunnels", NameZH: "代理与隧道工具箱", NameEN: "Proxy & Tunnel Tools", Category: "tools", Description: "frp / realm / gost / Tsubasa / Hysteria 2", Enabled: true},
	{ID: "tools_bench", NameZH: "测速与诊断工具", NameEN: "Speed & Diag Tools", Category: "tools", Description: "NodeQuality / iperf3 / 网络诊断", Enabled: true},
	{ID: "orchestrator_k3s", NameZH: "K3s 集群管理", NameEN: "K3s Orchestrator", Category: "containers", Description: "K3s 节点/Pod/Deployment 轻量面板（默认关闭，按需开启）", Enabled: false},
	{ID: "orchestrator_swarm", NameZH: "Docker Swarm", NameEN: "Docker Swarm", Category: "containers", Description: "Swarm 服务/节点/Stack 管理（默认关闭，按需开启）", Enabled: false},
	{ID: "ai_infra", NameZH: "本地 AI 底座与网关", NameEN: "Local AI & Gateway", Category: "ai", Description: "Ollama / vLLM 模型管理与统一 OpenAI 网关", Enabled: true},
	{ID: "zero_trust", NameZH: "零信任穿透网关", NameEN: "Zero-Trust Gateway", Category: "network", Description: "Forward Auth 统一鉴权与免 root 用户态隧道", Enabled: true},
	{ID: "storage_adv", NameZH: "ZFS/Btrfs 与 PVE", NameEN: "ZFS/Btrfs & PVE", Category: "host", Description: "ZFS/Btrfs 存储池快照与 Proxmox LXC/VM 纳管（默认关闭，按需开启）", Enabled: false},
}

// LoadState returns the persisted enabled/disabled map merged with defaults.
func LoadState(st *store.Store) map[string]bool {
	out := make(map[string]bool, len(defaultCatalog))
	for _, p := range defaultCatalog {
		out[p.ID] = p.Enabled
	}
	if st == nil {
		return out
	}
	raw := strings.TrimSpace(st.GetSetting(settingsKey))
	if raw != "" {
		var saved map[string]bool
		if json.Unmarshal([]byte(raw), &saved) == nil {
			for k, v := range saved {
				if _, ok := out[k]; ok {
					out[k] = v
				}
			}
		}
	}
	return out
}

// ListBuiltin returns the built-in module catalog with current enabled states.
func ListBuiltin(st *store.Store) []BuiltinPlugin {
	state := LoadState(st)
	out := make([]BuiltinPlugin, 0, len(defaultCatalog))
	for _, p := range defaultCatalog {
		p.Enabled = state[p.ID]
		out = append(out, p)
	}
	return out
}

// Toggle updates a built-in module's enabled state.
func Toggle(st *store.Store, id string, enabled bool) (bool, error) {
	state := LoadState(st)
	if _, ok := state[id]; !ok {
		return false, nil
	}
	state[id] = enabled
	b, _ := json.Marshal(state)
	return true, st.SetSetting(settingsKey, string(b), false)
}

// IsEnabled checks whether a built-in module is currently active.
func IsEnabled(st *store.Store, id string) bool {
	state := LoadState(st)
	v, ok := state[id]
	if !ok {
		return true
	}
	return v
}

// ListExternal lists user-registered external plugins.
func ListExternal(st *store.Store) ([]ExternalPlugin, error) {
	rows, err := st.DB.Query(`SELECT id, name, category, description, endpoint_url, COALESCE(webhook_events_json,'[]'), COALESCE(ui_mount,''), COALESCE(last_ping_ok,0), COALESCE(last_ping_at,0), COALESCE(last_ping_ms,0), enabled, created_at FROM external_plugins ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ExternalPlugin, 0)
	for rows.Next() {
		var p ExternalPlugin
		var evJSON string
		var pingOK, en int
		if rows.Scan(&p.ID, &p.Name, &p.Category, &p.Description, &p.EndpointURL, &evJSON, &p.UIMount, &pingOK, &p.LastPingAt, &p.LastPingMs, &en, &p.CreatedAt) == nil {
			_ = json.Unmarshal([]byte(evJSON), &p.WebhookEvents)
			if p.WebhookEvents == nil {
				p.WebhookEvents = []string{}
			}
			p.LastPingOK = pingOK == 1
			p.Enabled = en == 1
			out = append(out, p)
		}
	}
	return out, nil
}

// SaveExternal inserts or updates an external plugin.
func SaveExternal(st *store.Store, id, name, category, description, endpointURL, token string, enabled bool) error {
	tokEnc := ""
	if token != "" && !strings.HasPrefix(token, "••") {
		tokEnc, _ = st.Vault.Encrypt(token)
	}
	enInt := 0
	if enabled {
		enInt = 1
	}
	now := time.Now().Unix()
	_, err := st.DB.Exec(`INSERT INTO external_plugins(id, name, category, description, endpoint_url, token_enc, enabled, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name, category=excluded.category, description=excluded.description, endpoint_url=excluded.endpoint_url, token_enc=COALESCE(NULLIF(excluded.token_enc,''),external_plugins.token_enc), enabled=excluded.enabled, updated_at=excluded.updated_at`,
		id, name, category, description, endpointURL, tokEnc, enInt, now, now)
	return err
}
