package notify

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"mime"
	"net"
	"net/http"
	"net/smtp"
	"net/url"
	"strings"
	"time"

	"panel/internal/server/proxyhttp"
	"panel/internal/store"
	"panel/internal/vault"
)

type ActionButton struct {
	Text         string `json:"text"`
	CallbackData string `json:"callback_data"`
}

type RouteFilter struct {
	Levels     []string `json:"levels,omitempty"`
	NodeGroups []string `json:"node_groups,omitempty"`
	Tags       []string `json:"tags,omitempty"`
}

type AlertContext struct {
	Event     string
	Level     string
	NodeID    string
	NodeGroup string
	NodeTags  []string
	Title     string
	Body      string
	Actions   []ActionButton
}

type Channel struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Type        string            `json:"channel_type"` // see SupportedChannelTypes
	Config      map[string]string `json:"config"`
	Events      []string          `json:"subscribed_events"`
	RouteFilter RouteFilter       `json:"route_filter"`
	Enabled     bool              `json:"enabled"`
}

type Service struct {
	st *store.Store
}

func NewService(st *store.Store) *Service {
	return &Service{st: st}
}

func (s *Service) ListChannels() ([]Channel, error) {
	rows, err := s.st.DB.Query(`SELECT id, name, channel_type, config_enc, subscribed_events_json, COALESCE(route_filter_json,'{}'), enabled FROM notify_channels ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Channel
	for rows.Next() {
		var c Channel
		var cfgEnc, evJSON, rfJSON string
		var en int
		if rows.Scan(&c.ID, &c.Name, &c.Type, &cfgEnc, &evJSON, &rfJSON, &en) == nil {
			c.Enabled = en == 1
			_ = json.Unmarshal([]byte(evJSON), &c.Events)
			_ = json.Unmarshal([]byte(rfJSON), &c.RouteFilter)
			dec, _ := s.st.Vault.Decrypt(cfgEnc)
			var raw map[string]string
			_ = json.Unmarshal([]byte(dec), &raw)
			c.Config = maskConfig(c.Type, raw)
			out = append(out, c)
		}
	}
	return out, nil
}

func (s *Service) SaveChannel(c Channel) (Channel, error) {
	if c.Type == "" {
		return c, errors.New("channel_type required")
	}
	if !IsSupportedChannelType(c.Type) {
		return c, fmt.Errorf("unsupported channel_type: %s", c.Type)
	}
	if c.Config == nil {
		c.Config = map[string]string{}
	}
	if c.Name == "" {
		c.Name = c.Type
	}
	now := time.Now().Unix()
	if c.ID == "" {
		c.ID = "nc_" + vault.RandomHex(6)
	}
	// Preserve existing secret fields if masked bullets were passed
	var oldRaw map[string]string
	var oldEnc string
	if s.st.DB.QueryRow(`SELECT config_enc FROM notify_channels WHERE id=?`, c.ID).Scan(&oldEnc) == nil {
		dec, _ := s.st.Vault.Decrypt(oldEnc)
		_ = json.Unmarshal([]byte(dec), &oldRaw)
	}
	for k, v := range c.Config {
		if strings.HasPrefix(v, "••") && oldRaw != nil {
			c.Config[k] = oldRaw[k]
		}
	}
	cfgBytes, _ := json.Marshal(c.Config)
	cfgEnc, err := s.st.Vault.Encrypt(string(cfgBytes))
	if err != nil {
		return c, err
	}
	evBytes, _ := json.Marshal(c.Events)
	rfBytes, _ := json.Marshal(c.RouteFilter)
	enInt := 0
	if c.Enabled {
		enInt = 1
	}
	_, err = s.st.DB.Exec(`INSERT INTO notify_channels(id, name, channel_type, config_enc, subscribed_events_json, route_filter_json, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name, channel_type=excluded.channel_type, config_enc=excluded.config_enc, subscribed_events_json=excluded.subscribed_events_json, route_filter_json=excluded.route_filter_json, enabled=excluded.enabled, updated_at=excluded.updated_at`,
		c.ID, c.Name, c.Type, cfgEnc, string(evBytes), string(rfBytes), enInt, now, now)
	c.Config = maskConfig(c.Type, c.Config)
	return c, err
}

func (s *Service) DeleteChannel(id string) error {
	_, err := s.st.DB.Exec(`DELETE FROM notify_channels WHERE id=?`, id)
	return err
}

// TelegramBotChannel is the decrypted interactive-bot configuration of a Telegram channel.
type TelegramBotChannel struct {
	ID             string
	Token          string
	Endpoint       string
	ChatID         string
	AllowedUserIDs string
	AllowWrite     bool
}

func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// TelegramBotChannels returns enabled Telegram channels that opted in to two-way bot control.
func (s *Service) TelegramBotChannels() ([]TelegramBotChannel, error) {
	rows, err := s.st.DB.Query(`SELECT id, config_enc FROM notify_channels WHERE channel_type='telegram' AND enabled=1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TelegramBotChannel
	for rows.Next() {
		var id, cfgEnc string
		if rows.Scan(&id, &cfgEnc) != nil {
			continue
		}
		dec, err := s.st.Vault.Decrypt(cfgEnc)
		if err != nil {
			continue
		}
		var cfg map[string]string
		if json.Unmarshal([]byte(dec), &cfg) != nil || !truthy(cfg["bot_control"]) {
			continue
		}
		out = append(out, TelegramBotChannel{
			ID:             id,
			Token:          firstNonEmpty(cfg, "token", "bot_token"),
			Endpoint:       strings.TrimSpace(cfg["endpoint"]),
			ChatID:         strings.TrimSpace(cfg["chat_id"]),
			AllowedUserIDs: cfg["allowed_user_ids"],
			AllowWrite:     truthy(cfg["allow_write"]),
		})
	}
	return out, nil
}

func (s *Service) SendTest(id, title, body string) error {
	return s.sendWithActions(id, title, body, nil)
}

func (s *Service) sendWithActions(id, title, body string, actions []ActionButton) error {
	var ctype, cfgEnc string
	if err := s.st.DB.QueryRow(`SELECT channel_type, config_enc FROM notify_channels WHERE id=?`, id).Scan(&ctype, &cfgEnc); err != nil {
		return err
	}
	dec, err := s.st.Vault.Decrypt(cfgEnc)
	if err != nil {
		return err
	}
	var cfg map[string]string
	_ = json.Unmarshal([]byte(dec), &cfg)
	return s.dispatch(ctype, cfg, title, body, actions)
}

// CanonicalEvents lists the primary event categories emitted by Panel.
var CanonicalEvents = []string{"alert", "uptime", "cert", "backup", "security", "cron", "ddns"}

var eventAliases = map[string]string{
	"alert_metric":    "alert",
	"node_offline":    "alert",
	"node_online":     "alert",
	"cert_renew_fail": "cert",
	"cert_expiring":   "cert",
	"backup_fail":     "backup",
	"login_locked":    "security",
	"uptime_down":     "uptime",
	"cron_fail":       "cron",
	"ddns_fail":       "ddns",
}

// MatchEvent reports whether subscribed event filters match an emitted event (supporting "*" and documented aliases).
func MatchEvent(subscribed []string, event string) bool {
	if len(subscribed) == 0 {
		return true
	}
	target := strings.ToLower(strings.TrimSpace(event))
	for _, raw := range subscribed {
		ev := strings.ToLower(strings.TrimSpace(raw))
		if ev == "" {
			continue
		}
		if ev == "*" || ev == target {
			return true
		}
		if mapped, ok := eventAliases[ev]; ok && mapped == target {
			return true
		}
	}
	return false
}

// Broadcast sends an event alert asynchronously to all enabled matching channels.
func (s *Service) Broadcast(event, title, body string) {
	s.BroadcastWithActions(event, title, body, nil)
}

// BroadcastWithActions sends an alert with optional Telegram inline action buttons.
func (s *Service) BroadcastWithActions(event, title, body string, actions []ActionButton) {
	s.BroadcastRouted(AlertContext{Event: event, Title: title, Body: body, Actions: actions})
}

func matchesRouteFilter(rf RouteFilter, ctx AlertContext) bool {
	if len(rf.Levels) > 0 && ctx.Level != "" {
		ok := false
		for _, l := range rf.Levels {
			if l == "*" || strings.EqualFold(strings.TrimSpace(l), ctx.Level) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	if len(rf.NodeGroups) > 0 && ctx.NodeGroup != "" {
		ok := false
		for _, g := range rf.NodeGroups {
			if g == "*" || strings.EqualFold(strings.TrimSpace(g), ctx.NodeGroup) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	if len(rf.Tags) > 0 && len(ctx.NodeTags) > 0 {
		ok := false
		for _, want := range rf.Tags {
			if want == "*" {
				ok = true
				break
			}
			for _, have := range ctx.NodeTags {
				if strings.EqualFold(strings.TrimSpace(want), strings.TrimSpace(have)) {
					ok = true
					break
				}
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

// BroadcastRouted routes alerts by event, severity level, node group, and tags.
func (s *Service) BroadcastRouted(ctx AlertContext) {
	chans, err := s.ListChannels()
	if err != nil {
		return
	}
	for _, ch := range chans {
		if !ch.Enabled {
			continue
		}
		if MatchEvent(ch.Events, ctx.Event) && matchesRouteFilter(ch.RouteFilter, ctx) {
			chID := ch.ID
			acts := ctx.Actions
			title, body, event := ctx.Title, ctx.Body, ctx.Event
			go func() {
				if err := s.sendWithActions(chID, title, body, acts); err != nil {
					log.Printf("notify broadcast channel=%s event=%s failed: %v", chID, event, err)
				}
			}()
		}
	}
}

func firstNonEmpty(m map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(m[k]); v != "" {
			return v
		}
	}
	return ""
}

func (s *Service) dispatch(ctype string, cfg map[string]string, title, body string, actions []ActionButton) error {
	client := proxyhttp.SafeClient(s.st, 12*time.Second)
	if handled, err := dispatchCN(client, ctype, cfg, title, body); handled {
		return err
	}
	switch ctype {
	case "telegram":
		base := strings.TrimRight(cfg["endpoint"], "/")
		if base == "" {
			base = "https://api.telegram.org"
		}
		tok := firstNonEmpty(cfg, "token", "bot_token")
		chatID := cfg["chat_id"]
		if tok == "" || chatID == "" {
			return errors.New("telegram token and chat_id required")
		}
		u := fmt.Sprintf("%s/bot%s/sendMessage", base, tok)
		msgBody := map[string]any{"chat_id": chatID, "text": title + "\n" + body}
		if len(actions) > 0 {
			row := make([]map[string]string, 0, len(actions))
			for _, a := range actions {
				if a.Text != "" && a.CallbackData != "" && len(a.CallbackData) <= 64 {
					row = append(row, map[string]string{"text": a.Text, "callback_data": a.CallbackData})
				}
			}
			if len(row) > 0 {
				msgBody["reply_markup"] = map[string]any{"inline_keyboard": [][]map[string]string{row}}
			}
		}
		payload, _ := json.Marshal(msgBody)
		resp, err := client.Post(u, "application/json", bytes.NewReader(payload))
		if err != nil {
			return err
		}
		_ = resp.Body.Close()
		if resp.StatusCode >= 400 {
			return fmt.Errorf("telegram returned %d", resp.StatusCode)
		}
		return nil
	case "bark":
		var u string
		if rawURL := firstNonEmpty(cfg, "url"); rawURL != "" {
			u = fmt.Sprintf("%s/%s/%s", strings.TrimRight(rawURL, "/"), url.PathEscape(title), url.PathEscape(body))
		} else {
			srv := strings.TrimRight(firstNonEmpty(cfg, "server", "server_url"), "/")
			if srv == "" {
				srv = "https://api.day.app"
			}
			lvl := cfg["level"]
			if lvl == "" {
				lvl = "active"
			}
			u = fmt.Sprintf("%s/%s/%s/%s?level=%s", srv, url.PathEscape(cfg["device_key"]), url.PathEscape(title), url.PathEscape(body), url.QueryEscape(lvl))
		}
		resp, err := client.Get(u)
		if err != nil {
			return err
		}
		_ = resp.Body.Close()
		if resp.StatusCode >= 400 {
			return fmt.Errorf("bark returned %d", resp.StatusCode)
		}
		return nil
	case "webhook":
		payload, _ := json.Marshal(map[string]any{"title": title, "message": body, "ts": time.Now().Unix()})
		req, err := http.NewRequest("POST", cfg["url"], bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		if sec := cfg["secret"]; sec != "" {
			req.Header.Set("Authorization", sec)
			mac := hmac.New(sha256.New, []byte(sec))
			_, _ = mac.Write(payload)
			req.Header.Set("X-Panel-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		_ = resp.Body.Close()
		if resp.StatusCode >= 400 {
			return fmt.Errorf("webhook returned %d", resp.StatusCode)
		}
		return nil
	case "email":
		host := strings.TrimSpace(cfg["host"])
		port := strings.TrimSpace(cfg["port"])
		if sh := firstNonEmpty(cfg, "smtp_host", "smtp_addr"); sh != "" {
			if p := strings.SplitN(sh, ":", 2); len(p) == 2 {
				host, port = strings.TrimSpace(p[0]), strings.TrimSpace(p[1])
			} else {
				host = strings.TrimSpace(sh)
			}
		}
		if host == "" {
			return errors.New("smtp host is required")
		}
		if port == "" {
			port = "587"
		}
		user := firstNonEmpty(cfg, "user", "username", "from")
		pass := firstNonEmpty(cfg, "pass", "password")
		fromAddr := firstNonEmpty(cfg, "from", "user", "username")
		cleanHdr := func(s string) string {
			return strings.TrimSpace(strings.NewReplacer("\r", "", "\n", "").Replace(s))
		}
		fromAddr = cleanHdr(fromAddr)
		if fromAddr == "" {
			return errors.New("sender address is required")
		}
		rawTo := strings.FieldsFunc(cfg["to"], func(r rune) bool { return r == ',' || r == ';' })
		rcpts := make([]string, 0, len(rawTo))
		for _, item := range rawTo {
			if t := cleanHdr(item); t != "" {
				rcpts = append(rcpts, t)
			}
		}
		if len(rcpts) == 0 {
			return errors.New("email recipient is required")
		}
		cleanTitle := cleanHdr(title)
		msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n",
			fromAddr,
			strings.Join(rcpts, ", "),
			mime.QEncoding.Encode("utf-8", cleanTitle),
			time.Now().UTC().Format(time.RFC1123Z),
			body,
		)
		addr := net.JoinHostPort(host, port)
		dialer := &net.Dialer{Timeout: 12 * time.Second}
		tlsCfg := &tls.Config{ServerName: host}
		var conn net.Conn
		var err error
		if port == "465" {
			conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsCfg)
		} else {
			conn, err = dialer.Dial("tcp", addr)
		}
		if err != nil {
			return err
		}
		_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
		c, err := smtp.NewClient(conn, host)
		if err != nil {
			_ = conn.Close()
			return err
		}
		defer func() {
			_ = c.Close()
		}()
		if port != "465" {
			if ok, _ := c.Extension("STARTTLS"); ok {
				if err := c.StartTLS(tlsCfg); err != nil {
					return err
				}
			}
		}
		if user != "" && pass != "" {
			if err := c.Auth(smtp.PlainAuth("", user, pass, host)); err != nil {
				return err
			}
		}
		if err := c.Mail(fromAddr); err != nil {
			return err
		}
		for _, rcpt := range rcpts {
			if err := c.Rcpt(rcpt); err != nil {
				return err
			}
		}
		wc, err := c.Data()
		if err != nil {
			return err
		}
		if _, err := wc.Write([]byte(msg)); err != nil {
			_ = wc.Close()
			return err
		}
		if err := wc.Close(); err != nil {
			return err
		}
		return c.Quit()
	default:
		return fmt.Errorf("unknown channel type: %s", ctype)
	}
}

func maskConfig(ctype string, in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		if isSecretKey(ctype, k) {
			out[k] = vault.Mask(v)
		} else {
			out[k] = v
		}
	}
	return out
}
