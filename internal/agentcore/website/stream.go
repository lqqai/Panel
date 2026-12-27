package website

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// StreamUpstream defines a single backend server for an L4 Nginx stream proxy.
type StreamUpstream struct {
	Addr   string `json:"addr"`
	Weight int    `json:"weight,omitempty"`
	Backup bool   `json:"backup,omitempty"`
}

// StreamProxy represents an Nginx L4 TCP/UDP/SNI proxy rule.
type StreamProxy struct {
	ID            string           `json:"id"`
	NodeID        string           `json:"node_id"`
	Name          string           `json:"name"`
	ListenPort    int              `json:"listen_port"`
	Protocol      string           `json:"protocol"` // tcp | udp | sni
	SNIHost       string           `json:"sni_host"`
	Upstreams     []StreamUpstream `json:"upstreams"`
	LBMethod      string           `json:"lb_method"` // round_robin | least_conn | hash
	ProxyProtocol bool             `json:"proxy_protocol"`
	Enabled       bool             `json:"enabled"`
	ConfPath      string           `json:"conf_path"`
	CreatedAt     int64            `json:"created_at"`
	UpdatedAt     int64            `json:"updated_at"`
}

var reStreamAddr = regexp.MustCompile(`^[a-zA-Z0-9._:\[\]-]+:[0-9]{1,5}$`)

// ValidateStreamProxy validates fields to prevent Nginx config injection.
func ValidateStreamProxy(sp StreamProxy) error {
	if strings.TrimSpace(sp.Name) == "" {
		return fmt.Errorf("name is required")
	}
	if sp.ListenPort < 1 || sp.ListenPort > 65535 {
		return fmt.Errorf("listen_port must be 1..65535")
	}
	proto := strings.ToLower(strings.TrimSpace(sp.Protocol))
	if proto != "tcp" && proto != "udp" && proto != "sni" {
		return fmt.Errorf("protocol must be tcp, udp, or sni")
	}
	if len(sp.Upstreams) == 0 {
		return fmt.Errorf("at least one upstream is required")
	}
	for _, u := range sp.Upstreams {
		addr := strings.TrimSpace(u.Addr)
		if !reStreamAddr.MatchString(addr) || !safeNginxToken(addr) {
			return fmt.Errorf("invalid upstream addr %q (expected host:port)", u.Addr)
		}
	}
	if sp.SNIHost != "" && !safeNginxToken(sp.SNIHost) {
		return fmt.Errorf("invalid sni_host %q", sp.SNIHost)
	}
	return nil
}

// RenderStreamConfig generates a safe Nginx stream{} snippet for a single rule.
func RenderStreamConfig(sp StreamProxy) string {
	upName := "panel_stream_" + safeConfBaseName(sp.ID)
	var b strings.Builder
	fmt.Fprintf(&b, "# Managed by Panel Stream Proxy: %s\n", sp.Name)
	fmt.Fprintf(&b, "upstream %s {\n", upName)
	switch strings.ToLower(sp.LBMethod) {
	case "least_conn":
		b.WriteString("    least_conn;\n")
	case "hash":
		b.WriteString("    hash $remote_addr consistent;\n")
	}
	for _, u := range sp.Upstreams {
		line := fmt.Sprintf("    server %s", strings.TrimSpace(u.Addr))
		if u.Weight > 0 {
			line += fmt.Sprintf(" weight=%d", u.Weight)
		}
		if u.Backup {
			line += " backup"
		}
		b.WriteString(line + ";\n")
	}
	b.WriteString("}\n\n")
	listen := fmt.Sprintf("%d", sp.ListenPort)
	if strings.EqualFold(sp.Protocol, "udp") {
		listen += " udp"
	}
	b.WriteString("server {\n")
	fmt.Fprintf(&b, "    listen %s;\n", listen)
	fmt.Fprintf(&b, "    proxy_pass %s;\n", upName)
	if sp.ProxyProtocol {
		b.WriteString("    proxy_protocol on;\n")
	}
	b.WriteString("    proxy_timeout 10m;\n")
	b.WriteString("    proxy_connect_timeout 10s;\n")
	b.WriteString("}\n")
	return b.String()
}

func (m *Manager) streamConfDir() string {
	if isMockWebMode() {
		return filepath.Join(m.st.DataDir, "nginx", "panel-stream.d")
	}
	return "/etc/nginx/panel-stream.d"
}

// WriteStreamConfig writes/removes the stream conf file and validates with nginx -t.
func (m *Manager) WriteStreamConfig(sp StreamProxy) (string, error) {
	dir := m.streamConfDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	fp := filepath.Join(dir, safeConfBaseName(sp.ID)+".conf")
	if !sp.Enabled {
		_ = os.Remove(fp)
		return fp, nil
	}
	prev, hadPrev := readFileIfExists(fp)
	conf := RenderStreamConfig(sp)
	if err := os.WriteFile(fp, []byte(conf), 0o644); err != nil {
		return "", err
	}
	if !isMockWebMode() {
		if out, err := m.Test(); err != nil {
			if hadPrev {
				_ = os.WriteFile(fp, prev, 0o644)
			} else {
				_ = os.Remove(fp)
			}
			return "", fmt.Errorf("nginx -t failed (reverted): %s (%w)", out, err)
		}
		_, _ = m.Reload()
	}
	return fp, nil
}

func readFileIfExists(p string) ([]byte, bool) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, false
	}
	return b, true
}

// EnsureUnused helper keeps http import meaningful if extended later.
var _ = http.StatusOK
var _ = time.Now
