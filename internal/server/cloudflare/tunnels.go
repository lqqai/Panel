package cloudflare

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// Connection is one cloudflared connection to the Cloudflare edge.
type Connection struct {
	ID                 string `json:"id"`
	UUID               string `json:"uuid,omitempty"`
	ColoName           string `json:"colo_name"`
	ClientID           string `json:"client_id,omitempty"`
	ClientVersion      string `json:"client_version,omitempty"`
	OriginIP           string `json:"origin_ip,omitempty"`
	OpenedAt           string `json:"opened_at,omitempty"`
	IsPendingReconnect bool   `json:"is_pending_reconnect,omitempty"`
}

// Tunnel is a Cloudflare Tunnel (cfd_tunnel).
type Tunnel struct {
	ID              string       `json:"id"`
	Name            string       `json:"name"`
	Status          string       `json:"status"` // inactive | degraded | healthy | down
	CreatedAt       string       `json:"created_at,omitempty"`
	DeletedAt       string       `json:"deleted_at,omitempty"`
	ConnsActiveAt   string       `json:"conns_active_at,omitempty"`
	ConnsInactiveAt string       `json:"conns_inactive_at,omitempty"`
	RemoteConfig    bool         `json:"remote_config"`
	TunType         string       `json:"tun_type,omitempty"`
	Connections     []Connection `json:"connections"`
}

func (c *Client) tunnelBase() (string, error) {
	if err := c.requireAccount(); err != nil {
		return "", err
	}
	return "/accounts/" + url.PathEscape(c.accountID) + "/cfd_tunnel", nil
}

// ListTunnels returns all non-deleted tunnels of the account.
func (c *Client) ListTunnels(ctx context.Context) ([]Tunnel, error) {
	base, err := c.tunnelBase()
	if err != nil {
		return nil, err
	}
	q := url.Values{"is_deleted": {"false"}}
	return listAll[Tunnel](ctx, c, base, q, 100, 20)
}

// GetTunnel fetches one tunnel (with its live connections).
func (c *Client) GetTunnel(ctx context.Context, id string) (Tunnel, error) {
	var t Tunnel
	base, err := c.tunnelBase()
	if err != nil {
		return t, err
	}
	if err := validID(id); err != nil {
		return t, err
	}
	_, err = c.do(ctx, http.MethodGet, base+"/"+url.PathEscape(id), nil, nil, &t)
	return t, err
}

// CreateTunnel creates a remotely-managed tunnel and returns it together with its run token.
func (c *Client) CreateTunnel(ctx context.Context, name string) (Tunnel, string, error) {
	var res struct {
		Tunnel
		Token string `json:"token"`
	}
	base, err := c.tunnelBase()
	if err != nil {
		return Tunnel{}, "", err
	}
	name = strings.TrimSpace(name)
	if err := validTunnelName(name); err != nil {
		return Tunnel{}, "", err
	}
	if _, err := c.do(ctx, http.MethodPost, base, nil, map[string]any{"name": name, "config_src": "cloudflare"}, &res); err != nil {
		return Tunnel{}, "", err
	}
	tok := res.Token
	if tok == "" {
		tok, err = c.TunnelToken(ctx, res.ID)
		if err != nil {
			return res.Tunnel, "", err
		}
	}
	return res.Tunnel, tok, nil
}

// TunnelToken fetches the connector token used by `cloudflared tunnel run --token`.
func (c *Client) TunnelToken(ctx context.Context, id string) (string, error) {
	base, err := c.tunnelBase()
	if err != nil {
		return "", err
	}
	if err := validID(id); err != nil {
		return "", err
	}
	var tok string
	if _, err := c.do(ctx, http.MethodGet, base+"/"+url.PathEscape(id)+"/token", nil, nil, &tok); err != nil {
		return "", err
	}
	return tok, nil
}

// CleanupConnections drops stale connections so a tunnel can be deleted.
func (c *Client) CleanupConnections(ctx context.Context, id string) error {
	base, err := c.tunnelBase()
	if err != nil {
		return err
	}
	if err := validID(id); err != nil {
		return err
	}
	_, err = c.do(ctx, http.MethodDelete, base+"/"+url.PathEscape(id)+"/connections", nil, nil, nil)
	return err
}

// DeleteTunnel deletes a tunnel; with cleanup=true stale connections are removed first.
func (c *Client) DeleteTunnel(ctx context.Context, id string, cleanup bool) error {
	base, err := c.tunnelBase()
	if err != nil {
		return err
	}
	if err := validID(id); err != nil {
		return err
	}
	if cleanup {
		if err := c.CleanupConnections(ctx, id); err != nil && !IsNotFound(err) {
			return err
		}
	}
	_, err = c.do(ctx, http.MethodDelete, base+"/"+url.PathEscape(id), nil, nil, nil)
	return err
}

// ---- ingress configuration ----

// IngressRule is one cloudflared ingress rule. OriginRequest keeps any unknown option untouched.
type IngressRule struct {
	Hostname      string         `json:"hostname,omitempty"`
	Path          string         `json:"path,omitempty"`
	Service       string         `json:"service"`
	OriginRequest map[string]any `json:"originRequest,omitempty"`
}

// IsCatchAll reports whether the rule has neither hostname nor path.
func (r IngressRule) IsCatchAll() bool { return r.Hostname == "" && r.Path == "" }

// TunnelConfig is the remotely managed tunnel configuration. Unknown top-level keys
// (warp-routing, originRequest, ...) are preserved verbatim.
type TunnelConfig struct {
	Ingress []IngressRule
	Other   map[string]json.RawMessage
}

// UnmarshalJSON implements json.Unmarshaler.
func (t *TunnelConfig) UnmarshalJSON(b []byte) error {
	raw := map[string]json.RawMessage{}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	t.Ingress = nil
	t.Other = map[string]json.RawMessage{}
	for k, v := range raw {
		if k == "ingress" {
			if err := json.Unmarshal(v, &t.Ingress); err != nil {
				return err
			}
			continue
		}
		t.Other[k] = v
	}
	return nil
}

// MarshalJSON implements json.Marshaler.
func (t TunnelConfig) MarshalJSON() ([]byte, error) {
	m := make(map[string]json.RawMessage, len(t.Other)+1)
	for k, v := range t.Other {
		m[k] = v
	}
	ing := t.Ingress
	if ing == nil {
		ing = []IngressRule{}
	}
	b, err := json.Marshal(ing)
	if err != nil {
		return nil, err
	}
	m["ingress"] = b
	return json.Marshal(m)
}

// GetTunnelConfig reads the remote configuration of a tunnel.
func (c *Client) GetTunnelConfig(ctx context.Context, id string) (TunnelConfig, error) {
	var res struct {
		Config *TunnelConfig `json:"config"`
	}
	base, err := c.tunnelBase()
	if err != nil {
		return TunnelConfig{}, err
	}
	if err := validID(id); err != nil {
		return TunnelConfig{}, err
	}
	if _, err := c.do(ctx, http.MethodGet, base+"/"+url.PathEscape(id)+"/configurations", nil, nil, &res); err != nil {
		return TunnelConfig{}, err
	}
	if res.Config == nil {
		return TunnelConfig{}, nil
	}
	return *res.Config, nil
}

// PutTunnelConfig replaces the remote configuration. The ingress list is normalised so it always
// ends with the mandatory catch-all rule.
func (c *Client) PutTunnelConfig(ctx context.Context, id string, cfg TunnelConfig) error {
	base, err := c.tunnelBase()
	if err != nil {
		return err
	}
	if err := validID(id); err != nil {
		return err
	}
	cfg.Ingress = NormalizeIngress(cfg.Ingress)
	for _, r := range cfg.Ingress {
		if err := ValidateIngressRule(r); err != nil {
			return err
		}
	}
	_, err = c.do(ctx, http.MethodPut, base+"/"+url.PathEscape(id)+"/configurations", nil, map[string]any{"config": cfg}, nil)
	return err
}

// DefaultCatchAll is the mandatory last ingress rule.
const DefaultCatchAll = "http_status:404"

// NormalizeIngress strips every catch-all rule and appends exactly one default catch-all.
func NormalizeIngress(rules []IngressRule) []IngressRule {
	out := make([]IngressRule, 0, len(rules)+1)
	catch := IngressRule{Service: DefaultCatchAll}
	for _, r := range rules {
		if r.IsCatchAll() {
			if strings.TrimSpace(r.Service) != "" {
				catch = r
			}
			continue
		}
		out = append(out, r)
	}
	return append(out, catch)
}

// UpsertIngress inserts or replaces the rule with the same hostname+path (before the catch-all).
func UpsertIngress(rules []IngressRule, rule IngressRule) []IngressRule {
	rule.Hostname = strings.ToLower(strings.TrimSpace(rule.Hostname))
	norm := NormalizeIngress(rules)
	replaced := false
	for i, r := range norm {
		if r.IsCatchAll() {
			continue
		}
		if strings.EqualFold(r.Hostname, rule.Hostname) && r.Path == rule.Path {
			norm[i] = rule
			replaced = true
			break
		}
	}
	if !replaced {
		catch := norm[len(norm)-1]
		norm = append(norm[:len(norm)-1], rule, catch)
	}
	return norm
}

// RemoveIngress removes the rule with the same hostname+path and reports whether one existed.
func RemoveIngress(rules []IngressRule, hostname, path string) ([]IngressRule, bool) {
	hostname = strings.ToLower(strings.TrimSpace(hostname))
	norm := NormalizeIngress(rules)
	out := make([]IngressRule, 0, len(norm))
	removed := false
	for _, r := range norm {
		if !r.IsCatchAll() && strings.EqualFold(r.Hostname, hostname) && r.Path == path {
			removed = true
			continue
		}
		out = append(out, r)
	}
	return out, removed
}

var (
	reHostLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	reID        = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	reTunName   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]{0,62}$`)
)

func validID(id string) error {
	if !reID.MatchString(id) {
		return fmt.Errorf("invalid id %q", id)
	}
	return nil
}

func validTunnelName(name string) error {
	if !reTunName.MatchString(name) {
		return errors.New("tunnel name must be 1-63 chars of letters, digits, space, dot, dash, underscore")
	}
	return nil
}

// ValidateHostname accepts a DNS hostname with an optional leading wildcard label.
func ValidateHostname(h string) error {
	h = strings.ToLower(strings.TrimSpace(h))
	if h == "" || len(h) > 253 {
		return errors.New("hostname is empty or too long")
	}
	h = strings.TrimPrefix(h, "*.")
	labels := strings.Split(h, ".")
	if len(labels) < 2 {
		return fmt.Errorf("hostname %q must be a fully-qualified domain name", h)
	}
	for _, l := range labels {
		if !reHostLabel.MatchString(l) {
			return fmt.Errorf("invalid hostname label %q", l)
		}
	}
	return nil
}

var allowedServiceSchemes = map[string]bool{
	"http": true, "https": true, "tcp": true, "ssh": true, "rdp": true, "smb": true,
	"unix": true, "unix+tls": true, "http_status": true, "hello_world": true, "bastion": true,
}

// ValidateService checks an ingress `service` string (http://localhost:8080, http_status:404, ...).
func ValidateService(s string) error {
	s = strings.TrimSpace(s)
	if s == "" {
		return errors.New("service is required")
	}
	if strings.ContainsAny(s, " \t\r\n") {
		return errors.New("service must not contain whitespace")
	}
	switch {
	case s == "hello_world" || s == "bastion":
		return nil
	case strings.HasPrefix(s, "http_status:"):
		code := strings.TrimPrefix(s, "http_status:")
		if len(code) != 3 || code[0] < '1' || code[0] > '5' {
			return fmt.Errorf("invalid http_status code %q", code)
		}
		return nil
	case strings.HasPrefix(s, "unix:") || strings.HasPrefix(s, "unix+tls:"):
		return nil
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme == "" || !allowedServiceSchemes[strings.ToLower(u.Scheme)] {
		return fmt.Errorf("unsupported service %q (use http://host:port, https://host:port, tcp://..., ssh://..., http_status:404)", s)
	}
	host, port := u.Hostname(), u.Port()
	if host == "" {
		return fmt.Errorf("service %q has no host", s)
	}
	if port != "" {
		if _, err := net.LookupPort("tcp", port); err != nil {
			return fmt.Errorf("service %q has invalid port", s)
		}
	}
	return nil
}

// ValidateIngressRule validates a single rule (catch-all rules only need a service).
func ValidateIngressRule(r IngressRule) error {
	if err := ValidateService(r.Service); err != nil {
		return err
	}
	if r.IsCatchAll() {
		return nil
	}
	if r.Hostname != "" {
		if err := ValidateHostname(r.Hostname); err != nil {
			return err
		}
	}
	if r.Path != "" {
		if _, err := regexp.Compile(r.Path); err != nil {
			return fmt.Errorf("invalid ingress path regex: %w", err)
		}
	}
	return nil
}

// TunnelCNAMETarget is the CNAME target for a tunnel id.
func TunnelCNAMETarget(tunnelID string) string { return tunnelID + ".cfargotunnel.com" }
