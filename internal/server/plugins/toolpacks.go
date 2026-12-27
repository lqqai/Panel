package plugins

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"panel/internal/server/proxyhttp"
	"panel/internal/store"
)

// DefaultOfficialMarketURL points to the official lqqai/panel-marketplace GitHub index.
const DefaultOfficialMarketURL = "https://raw.githubusercontent.com/lqqai/panel-marketplace/main/index.json"

const (
	marketSourcesKey = "plugin_market_sources_json"
	marketCacheKey   = "plugin_market_cache_json"
)

//go:embed builtin_toolpacks.json
var builtinToolpacksJSON []byte

// ToolPackManifest matches schema/manifest.schema.json from lqqai/panel-marketplace.
type ToolPackManifest struct {
	SchemaVersion   int               `json:"schema_version"`
	ID              string            `json:"id"`
	Kind            string            `json:"kind"` // tool-pack | compose-app | service-extension
	Name            map[string]string `json:"name"`
	Description     map[string]string `json:"description"`
	Version         string            `json:"version"`
	MinPanelVersion string            `json:"min_panel_version,omitempty"`
	Category        string            `json:"category"` // diag | tunnel | security | storage | general
	Trust           string            `json:"trust"`    // official | community | third_party
	Author          string            `json:"author"`
	License         string            `json:"license"`
	Homepage        string            `json:"homepage,omitempty"`
	Permissions     []string          `json:"permissions,omitempty"`
	Tags            []string          `json:"tags,omitempty"`
	BuiltinHandler  string            `json:"builtin_handler,omitempty"`
	IconURL         string            `json:"icon_url,omitempty"`
	ReadmeURL       string            `json:"readme_url,omitempty"`
	SourceURL       string            `json:"source_url,omitempty"`
	UI              json.RawMessage   `json:"ui,omitempty"`
	Runtime         json.RawMessage   `json:"runtime,omitempty"`
	Installed       bool              `json:"installed"`
	InstallStatus   string            `json:"install_status,omitempty"`
	InstalledConfig string            `json:"installed_config,omitempty"`
}

type marketIndexFile struct {
	Items []ToolPackManifest `json:"items"`
}

// GetMarketSources returns configured marketplace index URLs, always defaulting to the official repo.
func GetMarketSources(st *store.Store) []string {
	if st == nil {
		return []string{DefaultOfficialMarketURL}
	}
	raw := strings.TrimSpace(st.GetSetting(marketSourcesKey))
	if raw != "" {
		var list []string
		if json.Unmarshal([]byte(raw), &list) == nil && len(list) > 0 {
			out := make([]string, 0, len(list))
			for _, u := range list {
				if t := strings.TrimSpace(u); strings.HasPrefix(t, "https://") || strings.HasPrefix(t, "http://") {
					out = append(out, t)
				}
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	return []string{DefaultOfficialMarketURL}
}

// SetMarketSources validates and stores custom marketplace index URLs.
func SetMarketSources(st *store.Store, urls []string) ([]string, error) {
	out := make([]string, 0, len(urls))
	seen := map[string]bool{}
	for _, u := range urls {
		t := strings.TrimSpace(u)
		if t == "" {
			continue
		}
		if !strings.HasPrefix(t, "https://") && !strings.HasPrefix(t, "http://") {
			return nil, fmt.Errorf("invalid marketplace URL: %s", t)
		}
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		out = []string{DefaultOfficialMarketURL}
	}
	b, _ := json.Marshal(out)
	return out, st.SetSetting(marketSourcesKey, string(b), false)
}

func loadBuiltinToolPacks() []ToolPackManifest {
	var idx marketIndexFile
	if err := json.Unmarshal(builtinToolpacksJSON, &idx); err == nil && len(idx.Items) > 0 {
		return idx.Items
	}
	return []ToolPackManifest{}
}

// SyncMarket fetches all configured marketplace index URLs and merges them with built-in manifests.
func SyncMarket(ctx context.Context, st *store.Store) ([]ToolPackManifest, int, error) {
	sources := GetMarketSources(st)
	merged := map[string]ToolPackManifest{}
	for _, it := range loadBuiltinToolPacks() {
		if it.Trust == "" {
			it.Trust = "official"
		}
		it.SourceURL = DefaultOfficialMarketURL
		merged[it.ID] = it
	}
	client := proxyhttp.SafeClient(st, 15*time.Second)
	syncedCount := 0
	for _, src := range sources {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
		if err != nil {
			continue
		}
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		_ = resp.Body.Close()
		if resp.StatusCode >= 300 {
			continue
		}
		var idx marketIndexFile
		if json.Unmarshal(body, &idx) != nil {
			continue
		}
		trust := "third_party"
		if strings.Contains(src, "lqqai/panel-marketplace") {
			trust = "official"
		}
		for _, it := range idx.Items {
			if strings.TrimSpace(it.ID) == "" {
				continue
			}
			it.SourceURL = src
			if trust != "official" {
				it.Trust = "third_party"
			} else if it.Trust == "" {
				it.Trust = "official"
			}
			merged[it.ID] = it
			syncedCount++
		}
	}
	out := make([]ToolPackManifest, 0, len(merged))
	for _, v := range merged {
		out = append(out, v)
	}
	if b, err := json.Marshal(out); err == nil {
		_ = st.SetSetting(marketCacheKey, string(b), false)
	}
	return ListMarket(st), syncedCount, nil
}

// ListMarket returns the merged tool-pack catalog annotated with local installation status.
func ListMarket(st *store.Store) []ToolPackManifest {
	var catalog []ToolPackManifest
	if st != nil {
		raw := strings.TrimSpace(st.GetSetting(marketCacheKey))
		if raw != "" {
			_ = json.Unmarshal([]byte(raw), &catalog)
		}
	}
	if len(catalog) == 0 {
		catalog = loadBuiltinToolPacks()
	}
	type instState struct {
		status string
		cfg    string
	}
	instMap := map[string]instState{}
	if st != nil && st.DB != nil {
		rows, err := st.DB.Query(`SELECT id, status, COALESCE(config_json,'{}') FROM plugin_market_installed`)
		if err == nil {
			for rows.Next() {
				var id, status, cfg string
				if rows.Scan(&id, &status, &cfg) == nil {
					instMap[id] = instState{status: status, cfg: cfg}
				}
			}
			_ = rows.Close()
		}
	}
	for i := range catalog {
		if catalog[i].Trust == "" {
			catalog[i].Trust = "official"
		}
		if s, ok := instMap[catalog[i].ID]; ok {
			catalog[i].Installed = true
			catalog[i].InstallStatus = s.status
			catalog[i].InstalledConfig = s.cfg
		}
	}
	return catalog
}

// FindMarketItem looks up a single manifest by ID.
func FindMarketItem(st *store.Store, id string) (ToolPackManifest, bool) {
	for _, it := range ListMarket(st) {
		if it.ID == id {
			return it, true
		}
	}
	return ToolPackManifest{}, false
}

// InstallMarketItem records a declarative tool-pack installation and its user configuration.
func InstallMarketItem(st *store.Store, id string, configJSON string) (ToolPackManifest, error) {
	item, ok := FindMarketItem(st, id)
	if !ok {
		return ToolPackManifest{}, fmt.Errorf("tool-pack not found: %s", id)
	}
	if strings.TrimSpace(configJSON) == "" {
		configJSON = "{}"
	}
	now := time.Now().Unix()
	status := "installed"
	if item.BuiltinHandler != "" {
		status = "active"
	}
	_, err := st.DB.Exec(`INSERT INTO plugin_market_installed(id, kind, version, source_url, config_json, status, installed_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET version=excluded.version, config_json=excluded.config_json, status=excluded.status, updated_at=excluded.updated_at`,
		item.ID, item.Kind, item.Version, item.SourceURL, configJSON, status, now, now)
	if err != nil {
		return ToolPackManifest{}, err
	}
	item.Installed = true
	item.InstallStatus = status
	item.InstalledConfig = configJSON
	return item, nil
}

// ActionMarketItem handles start/stop/restart/uninstall state transitions for installed tool-packs.
func ActionMarketItem(st *store.Store, id, action string) (string, error) {
	action = strings.ToLower(strings.TrimSpace(action))
	if action == "uninstall" {
		_, err := st.DB.Exec(`DELETE FROM plugin_market_installed WHERE id=?`, id)
		return "uninstalled", err
	}
	var status string
	switch action {
	case "start", "restart", "run":
		status = "active"
	case "stop":
		status = "stopped"
	default:
		return "", fmt.Errorf("unsupported action: %s", action)
	}
	res, err := st.DB.Exec(`UPDATE plugin_market_installed SET status=?, updated_at=? WHERE id=?`, status, time.Now().Unix(), id)
	if err != nil {
		return "", err
	}
	if aff, _ := res.RowsAffected(); aff == 0 {
		return "", fmt.Errorf("tool-pack not installed: %s", id)
	}
	return status, nil
}
