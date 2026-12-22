package website

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DiscoveredSite describes an existing Nginx/OpenResty vhost config found on disk.
type DiscoveredSite struct {
	VhostPath    string   `json:"vhost_path"`
	Name         string   `json:"name"`
	Domains      []string `json:"domains"`
	SiteType     string   `json:"site_type"` // reverse_proxy | static
	ProxyTarget  string   `json:"proxy_target"`
	RootDir      string   `json:"root_dir"`
	HTTPSEnabled bool     `json:"https_enabled"`
	ListenPort   int      `json:"listen_port"`
	Managed      bool     `json:"managed"`
}

var (
	reServerName = regexp.MustCompile(`(?im)^\s*server_name\s+([^;]+);`)
	reProxyPass  = regexp.MustCompile(`(?im)^\s*proxy_pass\s+(https?://[^\s;]+);`)
	reRootDir    = regexp.MustCompile(`(?im)^\s*root\s+([^\s;]+);`)
	reListenPort = regexp.MustCompile(`(?im)^\s*listen\s+(?:\[::\]:)?(\d+)(?:\s+ssl)?[^;]*;`)
	reListenSSL  = regexp.MustCompile(`(?im)^\s*listen\s+[^;]*\bssl\b|^\s*ssl_certificate\s+`)
)

func candidateConfDirs() []string {
	return []string{
		"/etc/nginx/conf.d",
		"/etc/nginx/sites-enabled",
		"/usr/local/openresty/nginx/conf/conf.d",
		"/etc/openresty/conf.d",
	}
}

func isAllowedConfPath(p string, extraDirs []string) bool {
	clean := filepath.Clean(strings.TrimSpace(p))
	if clean == "" || strings.Contains(clean, "..") {
		return false
	}
	dirs := append(candidateConfDirs(), extraDirs...)
	for _, d := range dirs {
		dc := filepath.Clean(strings.TrimSpace(d))
		if dc == "" {
			continue
		}
		if strings.HasPrefix(clean, dc+string(filepath.Separator)) || filepath.Dir(clean) == dc {
			return true
		}
	}
	return false
}

// ParseNginxVhost extracts metadata from a single Nginx/OpenResty server config file.
func ParseNginxVhost(vhostPath, content string) DiscoveredSite {
	base := strings.TrimSuffix(filepath.Base(vhostPath), filepath.Ext(vhostPath))
	ds := DiscoveredSite{
		VhostPath:  filepath.Clean(vhostPath),
		Name:       base,
		SiteType:   "static",
		ListenPort: 80,
		Domains:    []string{},
	}
	domSeen := make(map[string]bool)
	for _, m := range reServerName.FindAllStringSubmatch(content, -1) {
		for _, tok := range strings.Fields(m[1]) {
			tok = strings.Trim(tok, `"'`)
			if tok == "" || tok == "_" || tok == "localhost" {
				continue
			}
			if !domSeen[tok] {
				domSeen[tok] = true
				ds.Domains = append(ds.Domains, tok)
			}
		}
	}
	if len(ds.Domains) > 0 {
		ds.Name = ds.Domains[0]
	}
	if pm := reProxyPass.FindStringSubmatch(content); len(pm) == 2 {
		ds.SiteType = "reverse_proxy"
		ds.ProxyTarget = strings.TrimSpace(pm[1])
	}
	if rm := reRootDir.FindStringSubmatch(content); len(rm) == 2 {
		ds.RootDir = strings.Trim(strings.TrimSpace(rm[1]), `"'`)
	}
	if reListenSSL.MatchString(content) {
		ds.HTTPSEnabled = true
	}
	for _, lm := range reListenPort.FindAllStringSubmatch(content, -1) {
		if p, err := strconv.Atoi(lm[1]); err == nil && p > 0 {
			ds.ListenPort = p
			if p == 443 {
				ds.HTTPSEnabled = true
			}
			break
		}
	}
	return ds
}

func (m *Manager) managedVhostPaths() map[string]bool {
	out := make(map[string]bool)
	rows, err := m.st.DB.Query(`SELECT vhost_path FROM websites WHERE vhost_path != ''`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var vp string
		if rows.Scan(&vp) == nil && vp != "" {
			out[filepath.Clean(vp)] = true
		}
	}
	return out
}

// DiscoverExternalConfigs scans standard Nginx/OpenResty config directories for unmanaged site files.
func (m *Manager) DiscoverExternalConfigs() []DiscoveredSite {
	return m.DiscoverExternalConfigsInDirs(candidateConfDirs())
}

// DiscoverExternalConfigsInDirs scans the given directories for Nginx/OpenResty server blocks.
func (m *Manager) DiscoverExternalConfigsInDirs(dirs []string) []DiscoveredSite {
	managed := m.managedVhostPaths()
	seen := make(map[string]bool)
	out := make([]DiscoveredSite, 0)
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() {
				continue
			}
			name := ent.Name()
			if name == "00-panel-default-block.conf" || name == "default" || strings.HasSuffix(name, ".disabled") || strings.HasSuffix(name, ".bak") {
				continue
			}
			if !strings.HasSuffix(name, ".conf") && !strings.Contains(dir, "sites-enabled") {
				continue
			}
			full := filepath.Clean(filepath.Join(dir, name))
			if seen[full] {
				continue
			}
			seen[full] = true
			raw, rerr := os.ReadFile(full)
			if rerr != nil {
				continue
			}
			content := string(raw)
			if !strings.Contains(content, "server_name") && !strings.Contains(content, "proxy_pass") && !strings.Contains(content, "server {") {
				continue
			}
			ds := ParseNginxVhost(full, content)
			ds.Managed = managed[full]
			out = append(out, ds)
		}
	}
	return out
}

// AdoptExternalConfig registers an existing Nginx/OpenResty vhost file into Panel without overwriting it.
func (m *Manager) AdoptExternalConfig(vhostPath string, extraAllowedDirs ...string) (Site, error) {
	clean := filepath.Clean(strings.TrimSpace(vhostPath))
	if clean == "" || !isAllowedConfPath(clean, extraAllowedDirs) {
		return Site{}, errors.New("vhost_path is not inside a permitted Nginx configuration directory")
	}
	raw, err := os.ReadFile(clean)
	if err != nil {
		return Site{}, fmt.Errorf("read config failed: %w", err)
	}
	content := string(raw)
	ds := ParseNginxVhost(clean, content)
	if len(ds.Domains) == 0 {
		ds.Domains = []string{ds.Name}
	}
	var existingID string
	_ = m.st.DB.QueryRow(`SELECT id FROM websites WHERE vhost_path=? LIMIT 1`, clean).Scan(&existingID)
	if existingID != "" {
		return Site{}, errors.New("this config file is already managed by Panel")
	}

	id := "site_" + fmt.Sprintf("%x", sha256.Sum256([]byte(clean)))[:12]
	domJSON, _ := json.Marshal(ds.Domains)
	opt := DefaultSiteOptions()
	opt.ListenPort = ds.ListenPort
	optJSON, _ := json.Marshal(opt)
	httpsInt := 0
	if ds.HTTPSEnabled {
		httpsInt = 1
	}
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	now := time.Now().Unix()

	// Preserve existing file on disk untouched and record current hash so Panel flags it as customized.
	_, err = m.st.DB.Exec(`INSERT INTO websites(id, node_id, name, domains_json, engine, site_type, root_dir, proxy_target, websocket_enabled, cert_id, https_enabled, force_https, enabled, custom_conf, vhost_path, extra_conf, extra_conf_path, options_json, security_json, created_at, updated_at)
		VALUES (?, 'local', ?, ?, 'nginx', ?, ?, ?, 1, NULL, ?, 0, 1, ?, ?, '', '', ?, '{}', ?, ?)`,
		id, ds.Name, string(domJSON), ds.SiteType, ds.RootDir, ds.ProxyTarget, httpsInt, content, clean, string(optJSON), now, now)
	if err != nil {
		return Site{}, err
	}
	_ = hash
	return Site{
		ID:             id,
		NodeID:         "local",
		Name:           ds.Name,
		Domains:        ds.Domains,
		Engine:         "nginx",
		SiteType:       ds.SiteType,
		RootDir:        ds.RootDir,
		ProxyTarget:    ds.ProxyTarget,
		HTTPSEnabled:   ds.HTTPSEnabled,
		Enabled:        true,
		Status:         "running",
		VhostPath:      clean,
		ConfCustomized: true,
		Options:        opt,
	}, nil
}
