package website

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// ErrConfCustomized indicates the site's main vhost file on disk diverges from Panel's rendered template.
var ErrConfCustomized = errors.New("main vhost config was manually customized")

func normalizeConfText(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
}

// IsMainConfCustomized reports whether the active vhost file on disk differs from Panel's structured render.
func (m *Manager) IsMainConfCustomized(site Site) bool {
	if site.VhostPath == "" {
		return false
	}
	targetVP := site.VhostPath
	if !site.Enabled {
		if _, err := os.Stat(targetVP + ".disabled"); err == nil {
			targetVP = targetVP + ".disabled"
		}
	}
	onDisk, err := os.ReadFile(targetVP)
	if err != nil {
		return false
	}
	sCopy := site
	sCopy.Security = m.LoadSiteSecurity(site.ID)
	cp, kp := m.CertPaths(sCopy.CertID)
	activeExtraPath := ""
	if strings.TrimSpace(sCopy.ExtraConf) != "" && sCopy.ExtraConfPath != "" {
		activeExtraPath = sCopy.ExtraConfPath
	}
	expected := m.renderVhostWithSecurity(sCopy, cp, kp, activeExtraPath)
	return normalizeConfText(string(onDisk)) != normalizeConfText(expected)
}

// Update modifies structured fields of an existing website while preserving its certificate binding,
// extra_conf include, enabled status, and security rules. When the main vhost file was manually edited,
// forceOverwrite must be true to proceed (a snapshot is always stored before overwriting).
func (m *Manager) Update(id string, in Site, forceOverwrite bool, actor string) (Site, error) {
	var cur Site
	var domJSON, optJSON string
	var ws, https, fhttps, h3, en int
	err := m.st.DB.QueryRow(`SELECT id, node_id, name, domains_json, engine, site_type, root_dir, proxy_target, websocket_enabled, COALESCE(cert_id,''), https_enabled, force_https, COALESCE(http3_enabled,0), vhost_path, COALESCE(extra_conf,''), COALESCE(extra_conf_path,''), COALESCE(options_json,'{}'), enabled FROM websites WHERE id=?`, id).
		Scan(&cur.ID, &cur.NodeID, &cur.Name, &domJSON, &cur.Engine, &cur.SiteType, &cur.RootDir, &cur.ProxyTarget, &ws, &cur.CertID, &https, &fhttps, &h3, &cur.VhostPath, &cur.ExtraConf, &cur.ExtraConfPath, &optJSON, &en)
	if err != nil {
		return cur, err
	}
	_ = json.Unmarshal([]byte(domJSON), &cur.Domains)
	cur.WebsocketEnabled = ws == 1
	cur.HTTPSEnabled = https == 1
	cur.ForceHTTPS = fhttps == 1
	cur.HTTP3Enabled = h3 == 1
	cur.Enabled = en == 1
	cur.Options = decodeSiteOptions(optJSON)
	cur.Security = m.LoadSiteSecurity(id)

	if !forceOverwrite && m.IsMainConfCustomized(cur) {
		return cur, ErrConfCustomized
	}

	updated := cur
	updated.Name = in.Name
	updated.Domains = in.Domains
	if strings.TrimSpace(in.SiteType) != "" {
		updated.SiteType = in.SiteType
	}
	updated.RootDir = in.RootDir
	updated.ProxyTarget = in.ProxyTarget
	updated.WebsocketEnabled = in.WebsocketEnabled
	updated.Options = in.Options
	updated.Conf = ""
	updated.ExtraConf = cur.ExtraConf
	updated.ExtraConfPath = cur.ExtraConfPath
	updated.CertID = cur.CertID
	updated.HTTPSEnabled = cur.HTTPSEnabled
	updated.ForceHTTPS = cur.ForceHTTPS
	updated.HTTP3Enabled = in.HTTP3Enabled
	updated.Enabled = cur.Enabled
	updated.Security = cur.Security

	if err := m.normalizeSiteInput(&updated); err != nil {
		return cur, err
	}
	// Restore DB-backed extra_conf (normalizeSiteInput shouldn't wipe it)
	updated.ExtraConf = cur.ExtraConf
	updated.ExtraConfPath = cur.ExtraConfPath
	updated.VhostPath = cur.VhostPath

	if updated.SiteType == "static" && !isMockWebMode() {
		_ = os.MkdirAll(updated.RootDir, 0o755)
	}

	cp, kp := m.CertPaths(updated.CertID)
	if updated.HTTPSEnabled && cp == "" {
		updated.HTTPSEnabled = false
		updated.ForceHTTPS = false
	}
	activeExtraPath := ""
	if strings.TrimSpace(updated.ExtraConf) != "" && updated.ExtraConfPath != "" {
		activeExtraPath = updated.ExtraConfPath
	}
	conf := m.renderVhostWithSecurity(updated, cp, kp, activeExtraPath)

	targetVP := cur.VhostPath
	if !cur.Enabled {
		if _, serr := os.Stat(cur.VhostPath + ".disabled"); serr == nil {
			targetVP = cur.VhostPath + ".disabled"
		}
	}
	prev, _ := os.ReadFile(targetVP)
	if len(prev) > 0 {
		m.snapshotConfigFile(targetVP, string(prev), actor)
	}
	if err := os.WriteFile(targetVP, []byte(conf), 0o644); err != nil {
		return cur, err
	}
	if cur.Enabled {
		if out, terr := m.Test(); terr != nil {
			_ = os.WriteFile(targetVP, prev, 0o644)
			return cur, fmt.Errorf("nginx -t failed (reverted): %s (%w)", out, terr)
		}
	}

	nextDomJSON, _ := json.Marshal(updated.Domains)
	nextOptJSON, _ := json.Marshal(updated.Options)
	ports := []int{updated.Options.ListenPort}
	if updated.HTTPSEnabled {
		ports = append(ports, 443)
	}
	portsJSON, _ := json.Marshal(ports)
	wsInt, h3Int := 0, 0
	if updated.WebsocketEnabled {
		wsInt = 1
	}
	if updated.HTTP3Enabled {
		h3Int = 1
	}
	_, err = m.st.DB.Exec(`UPDATE websites SET name=?, domains_json=?, site_type=?, listen_ports_json=?, root_dir=?, proxy_target=?, websocket_enabled=?, http3_enabled=?, options_json=?, custom_conf=?, updated_at=? WHERE id=?`,
		updated.Name, string(nextDomJSON), updated.SiteType, string(portsJSON), updated.RootDir, updated.ProxyTarget, wsInt, h3Int, string(nextOptJSON), conf, time.Now().Unix(), id)
	if err != nil {
		_ = os.WriteFile(targetVP, prev, 0o644)
		return cur, err
	}
	if cur.Enabled {
		_, _ = m.Reload()
	}
	updated.Conf = conf
	updated.ConfCustomized = false
	updated.Status = "active"
	if !updated.Enabled {
		updated.Status = "stopped"
	}
	return updated, nil
}
