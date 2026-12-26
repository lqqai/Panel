// Package tgbot implements a long-polling, two-way Telegram bot that lets authorized chats query
// Panel status and (optionally) perform confirmed write operations.
package tgbot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"panel/internal/vault"
)

// MaxMessageLen keeps replies under Telegram's 4096 character limit.
const MaxMessageLen = 3900

// ConfirmTTL is how long a pending write-operation confirmation stays valid.
const ConfirmTTL = 60 * time.Second

// Caller identifies who issued a command.
type Caller struct {
	ChatID   int64
	UserID   int64
	Username string
}

// Command is a bot command handler.
type Command struct {
	Name  string // without leading slash
	Desc  string
	Usage string
	// Write commands require AllowWrite and an inline confirmation before Run executes.
	Write bool
	// Prepare validates args for write commands and returns the confirmation prompt.
	Prepare func(args []string) (string, error)
	Run     func(ctx context.Context, c Caller, args []string) (string, error)
}

// BotConfig is the effective configuration of one bot token.
type BotConfig struct {
	Token      string
	Endpoint   string
	ChatIDs    map[int64]bool
	UserIDs    map[int64]bool // empty = any member of an authorized chat
	AllowWrite bool
}

func (b BotConfig) key() string { return b.Endpoint + "|" + b.Token }

func (b BotConfig) fingerprint() string {
	ids := func(m map[int64]bool) string {
		out := make([]string, 0, len(m))
		for k := range m {
			out = append(out, strconv.FormatInt(k, 10))
		}
		sort.Strings(out)
		return strings.Join(out, ",")
	}
	return fmt.Sprintf("%s|%s|%s|%v", b.key(), ids(b.ChatIDs), ids(b.UserIDs), b.AllowWrite)
}

// AuditFunc records a bot-issued operation.
type AuditFunc func(c Caller, command string, args []string, ok bool, detail string)

// Manager owns one poller per distinct bot token and reconciles them on Reload.
type Manager struct {
	ClientFn      func(timeout time.Duration) *http.Client
	LoadFn        func() []BotConfig
	Audit         AuditFunc
	ActionHandler func(ctx context.Context, c Caller, data string) (string, error)

	mu      sync.Mutex
	cmds    map[string]Command
	order   []string
	pollers map[string]*poller
	closed  bool
}

// NewManager creates a manager; call Register then Reload.
func NewManager(clientFn func(time.Duration) *http.Client, loadFn func() []BotConfig, audit AuditFunc) *Manager {
	return &Manager{ClientFn: clientFn, LoadFn: loadFn, Audit: audit, cmds: map[string]Command{}, pollers: map[string]*poller{}}
}

// Register adds commands (later registrations override earlier ones with the same name).
func (m *Manager) Register(cmds ...Command) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range cmds {
		if _, exists := m.cmds[c.Name]; !exists {
			m.order = append(m.order, c.Name)
		}
		m.cmds[c.Name] = c
	}
}

func (m *Manager) command(name string) (Command, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.cmds[name]
	return c, ok
}

func (m *Manager) commands() []Command {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Command, 0, len(m.order))
	for _, n := range m.order {
		out = append(out, m.cmds[n])
	}
	return out
}

// Reload reconciles running pollers against the current configuration.
func (m *Manager) Reload() {
	var cfgs []BotConfig
	if m.LoadFn != nil {
		cfgs = m.LoadFn()
	}
	merged := MergeConfigs(cfgs)

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}
	for k, p := range m.pollers {
		if nc, ok := merged[k]; !ok || nc.fingerprint() != p.cfg.fingerprint() {
			p.stop()
			delete(m.pollers, k)
		}
	}
	for k, c := range merged {
		if _, ok := m.pollers[k]; ok {
			continue
		}
		p := newPoller(m, c)
		m.pollers[k] = p
		go p.run()
	}
}

// Stop terminates all pollers.
func (m *Manager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	for k, p := range m.pollers {
		p.stop()
		delete(m.pollers, k)
	}
}

// Running reports how many bot pollers are active.
func (m *Manager) Running() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.pollers)
}

// MergeConfigs merges channels sharing the same token: chats/users are unioned, write is granted only per chat
// when every channel for that token allows it (conservative).
func MergeConfigs(cfgs []BotConfig) map[string]BotConfig {
	out := map[string]BotConfig{}
	for _, c := range cfgs {
		if strings.TrimSpace(c.Token) == "" || len(c.ChatIDs) == 0 {
			continue
		}
		if c.Endpoint == "" {
			c.Endpoint = "https://api.telegram.org"
		}
		c.Endpoint = strings.TrimRight(c.Endpoint, "/")
		k := c.key()
		ex, ok := out[k]
		if !ok {
			cp := BotConfig{Token: c.Token, Endpoint: c.Endpoint, ChatIDs: map[int64]bool{}, UserIDs: map[int64]bool{}, AllowWrite: c.AllowWrite}
			for id := range c.ChatIDs {
				cp.ChatIDs[id] = true
			}
			for id := range c.UserIDs {
				cp.UserIDs[id] = true
			}
			out[k] = cp
			continue
		}
		for id := range c.ChatIDs {
			ex.ChatIDs[id] = true
		}
		for id := range c.UserIDs {
			ex.UserIDs[id] = true
		}
		ex.AllowWrite = ex.AllowWrite && c.AllowWrite
		out[k] = ex
	}
	return out
}

// ParseIDs parses a comma/space separated list of Telegram numeric IDs.
func ParseIDs(raw string) map[int64]bool {
	out := map[int64]bool{}
	for _, p := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\n' }) {
		if id, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64); err == nil && id != 0 {
			out[id] = true
		}
	}
	return out
}

// ---------------------------------------------------------------- Telegram wire types

type tgUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	First    string `json:"first_name"`
}

type tgChat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

type tgMessage struct {
	MessageID int64   `json:"message_id"`
	From      *tgUser `json:"from"`
	Chat      tgChat  `json:"chat"`
	Text      string  `json:"text"`
}

type tgCallback struct {
	ID      string     `json:"id"`
	From    tgUser     `json:"from"`
	Message *tgMessage `json:"message"`
	Data    string     `json:"data"`
}

// Update is a Telegram update (subset).
type Update struct {
	UpdateID int64       `json:"update_id"`
	Message  *tgMessage  `json:"message"`
	Callback *tgCallback `json:"callback_query"`
}

type apiResp struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	ErrorCode   int             `json:"error_code"`
	Description string          `json:"description"`
}

// ---------------------------------------------------------------- poller

type pending struct {
	cmd     Command
	args    []string
	caller  Caller
	expires time.Time
}

type poller struct {
	m      *Manager
	cfg    BotConfig
	ctx    context.Context
	cancel context.CancelFunc

	mu      sync.Mutex
	pending map[string]pending
	rate    map[int64][]time.Time
}

func newPoller(m *Manager, cfg BotConfig) *poller {
	ctx, cancel := context.WithCancel(context.Background())
	return &poller{m: m, cfg: cfg, ctx: ctx, cancel: cancel, pending: map[string]pending{}, rate: map[int64][]time.Time{}}
}

func (p *poller) stop() { p.cancel() }

func (p *poller) client(timeout time.Duration) *http.Client {
	if p.m.ClientFn != nil {
		return p.m.ClientFn(timeout)
	}
	return &http.Client{Timeout: timeout}
}

func (p *poller) call(ctx context.Context, method string, payload any, timeout time.Duration, out any) error {
	body, _ := json.Marshal(payload)
	u := fmt.Sprintf("%s/bot%s/%s", p.cfg.Endpoint, p.cfg.Token, method)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client(timeout).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	var r apiResp
	if err := json.Unmarshal(data, &r); err != nil {
		return fmt.Errorf("telegram %s: HTTP %d", method, resp.StatusCode)
	}
	if !r.OK {
		return &apiError{Code: r.ErrorCode, Desc: r.Description}
	}
	if out != nil {
		return json.Unmarshal(r.Result, out)
	}
	return nil
}

type apiError struct {
	Code int
	Desc string
}

func (e *apiError) Error() string { return fmt.Sprintf("telegram error %d: %s", e.Code, e.Desc) }

func (p *poller) run() {
	p.publishCommands()
	var offset int64
	backoff := 2 * time.Second
	for {
		if p.ctx.Err() != nil {
			return
		}
		var updates []Update
		err := p.call(p.ctx, "getUpdates", map[string]any{
			"offset":          offset,
			"timeout":         50,
			"allowed_updates": []string{"message", "callback_query"},
		}, 65*time.Second, &updates)
		if err != nil {
			if p.ctx.Err() != nil {
				return
			}
			wait := backoff
			var ae *apiError
			if errors.As(err, &ae) && (ae.Code == 401 || ae.Code == 404) {
				wait = 10 * time.Minute // invalid token: don't hammer the API
			} else if errors.As(err, &ae) && ae.Code == 409 {
				wait = time.Minute // webhook set or another getUpdates consumer
			}
			log.Printf("tgbot: getUpdates failed: %v (retry in %s)", err, wait)
			select {
			case <-p.ctx.Done():
				return
			case <-time.After(wait):
			}
			if backoff < time.Minute {
				backoff *= 2
			}
			continue
		}
		backoff = 2 * time.Second
		for _, u := range updates {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
			p.handleUpdate(u)
		}
	}
}

func (p *poller) publishCommands() {
	cmds := p.m.commands()
	list := make([]map[string]string, 0, len(cmds))
	for _, c := range cmds {
		d := c.Desc
		if d == "" {
			d = c.Name
		}
		list = append(list, map[string]string{"command": c.Name, "description": truncate(d, 250)})
	}
	if err := p.call(p.ctx, "setMyCommands", map[string]any{"commands": list}, 15*time.Second, nil); err != nil && p.ctx.Err() == nil {
		log.Printf("tgbot: setMyCommands failed: %v", err)
	}
}

func (p *poller) authorized(chatID, userID int64) bool {
	if !p.cfg.ChatIDs[chatID] {
		return false
	}
	if len(p.cfg.UserIDs) > 0 && !p.cfg.UserIDs[userID] {
		return false
	}
	return true
}

// allow enforces a simple per-chat rate limit of 20 commands per minute.
func (p *poller) allow(chatID int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	keep := p.rate[chatID][:0]
	for _, t := range p.rate[chatID] {
		if now.Sub(t) < time.Minute {
			keep = append(keep, t)
		}
	}
	if len(keep) >= 20 {
		p.rate[chatID] = keep
		return false
	}
	p.rate[chatID] = append(keep, now)
	return true
}

func (p *poller) send(chatID int64, text string, markup any) {
	payload := map[string]any{"chat_id": chatID, "text": truncate(text, MaxMessageLen), "disable_web_page_preview": true}
	if markup != nil {
		payload["reply_markup"] = markup
	}
	if err := p.call(p.ctx, "sendMessage", payload, 15*time.Second, nil); err != nil && p.ctx.Err() == nil {
		log.Printf("tgbot: sendMessage failed: %v", err)
	}
}

func (p *poller) edit(chatID, msgID int64, text string) {
	_ = p.call(p.ctx, "editMessageText", map[string]any{"chat_id": chatID, "message_id": msgID, "text": truncate(text, MaxMessageLen)}, 15*time.Second, nil)
}

func (p *poller) answer(cbID, text string) {
	_ = p.call(p.ctx, "answerCallbackQuery", map[string]any{"callback_query_id": cbID, "text": truncate(text, 190)}, 10*time.Second, nil)
}

// ParseCommand splits "/cmd@bot arg1 arg2" into ("cmd", [arg1 arg2]). ok=false if not a command.
func ParseCommand(text string) (string, []string, bool) {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "/") {
		return "", nil, false
	}
	fields := strings.Fields(text)
	name := strings.TrimPrefix(fields[0], "/")
	if i := strings.IndexByte(name, '@'); i >= 0 {
		name = name[:i]
	}
	name = strings.ToLower(name)
	if name == "" {
		return "", nil, false
	}
	return name, fields[1:], true
}

func (p *poller) handleUpdate(u Update) {
	if u.Callback != nil {
		p.handleCallback(u.Callback)
		return
	}
	msg := u.Message
	if msg == nil || msg.From == nil {
		return
	}
	name, args, ok := ParseCommand(msg.Text)
	if !ok {
		return
	}
	caller := Caller{ChatID: msg.Chat.ID, UserID: msg.From.ID, Username: displayName(msg.From)}

	// /id is always answered so admins can discover chat/user IDs while configuring.
	if name == "id" || (name == "start" && !p.authorized(caller.ChatID, caller.UserID)) {
		auth := "未授权"
		if p.authorized(caller.ChatID, caller.UserID) {
			auth = "已授权"
		}
		p.send(caller.ChatID, fmt.Sprintf("chat_id: %d\nuser_id: %d\n状态: %s\n\n在 Panel「监控 → 推送通道」的 Telegram 通道中填写 chat_id 并开启 Bot 交互即可授权。", caller.ChatID, caller.UserID, auth), nil)
		return
	}
	if !p.authorized(caller.ChatID, caller.UserID) {
		if msg.Chat.Type == "private" {
			p.send(caller.ChatID, fmt.Sprintf("⛔ 未授权 (chat_id=%d, user_id=%d)", caller.ChatID, caller.UserID), nil)
		}
		return
	}
	if !p.allow(caller.ChatID) {
		p.send(caller.ChatID, "⏳ 操作过于频繁，请稍后再试", nil)
		return
	}
	if name == "start" || name == "help" {
		p.send(caller.ChatID, p.helpText(), nil)
		return
	}
	cmd, ok := p.m.command(name)
	if !ok {
		p.send(caller.ChatID, "未知命令 /"+name+"，发送 /help 查看可用命令", nil)
		return
	}
	if !cmd.Write {
		p.execute(cmd, caller, args, 0)
		return
	}
	if !p.cfg.AllowWrite {
		p.send(caller.ChatID, "🔒 当前 Bot 为只读模式。如需执行写操作，请在 Panel 推送通道设置中开启「允许写操作」。", nil)
		return
	}
	prompt := "确认执行 /" + name + " " + strings.Join(args, " ") + " ?"
	if cmd.Prepare != nil {
		pr, err := cmd.Prepare(args)
		if err != nil {
			p.send(caller.ChatID, "❌ "+err.Error()+usageSuffix(cmd), nil)
			return
		}
		prompt = pr
	}
	nonce := vault.RandomHex(8)
	p.mu.Lock()
	p.gcPendingLocked()
	p.pending[nonce] = pending{cmd: cmd, args: args, caller: caller, expires: time.Now().Add(ConfirmTTL)}
	p.mu.Unlock()
	p.send(caller.ChatID, "⚠️ "+prompt+"\n（60 秒内有效，仅发起人可确认）", map[string]any{
		"inline_keyboard": [][]map[string]string{{
			{"text": "✅ 确认执行", "callback_data": "ok:" + nonce},
			{"text": "✖ 取消", "callback_data": "no:" + nonce},
		}},
	})
}

func (p *poller) gcPendingLocked() {
	now := time.Now()
	for k, v := range p.pending {
		if now.After(v.expires) {
			delete(p.pending, k)
		}
	}
}

func (p *poller) handleCallback(cb *tgCallback) {
	if cb.Message == nil {
		p.answer(cb.ID, "消息已失效")
		return
	}
	chatID := cb.Message.Chat.ID
	if !p.authorized(chatID, cb.From.ID) {
		p.answer(cb.ID, "未授权")
		return
	}
	if strings.HasPrefix(cb.Data, "act:") {
		if !p.cfg.AllowWrite {
			p.answer(cb.ID, "只读模式，请在推送通道中开启允许写操作")
			return
		}
		if p.m.ActionHandler == nil {
			p.answer(cb.ID, "暂不支持该快捷操作")
			return
		}
		caller := Caller{ChatID: chatID, UserID: cb.From.ID, Username: displayName(&cb.From)}
		p.answer(cb.ID, "执行中…")
		go func() {
			ctx, cancel := context.WithTimeout(p.ctx, 30*time.Second)
			defer cancel()
			res, err := p.m.ActionHandler(ctx, caller, cb.Data)
			if err != nil {
				p.send(chatID, "❌ "+err.Error(), nil)
				if p.m.Audit != nil {
					p.m.Audit(caller, "action", []string{cb.Data}, false, err.Error())
				}
				return
			}
			p.send(chatID, res, nil)
			if p.m.Audit != nil {
				p.m.Audit(caller, "action", []string{cb.Data}, true, "")
			}
		}()
		return
	}
	action, nonce, ok := strings.Cut(cb.Data, ":")
	if !ok {
		p.answer(cb.ID, "无效操作")
		return
	}
	p.mu.Lock()
	pd, found := p.pending[nonce]
	if found && (pd.caller.ChatID != chatID || pd.caller.UserID != cb.From.ID) {
		p.mu.Unlock()
		p.answer(cb.ID, "仅发起人可确认")
		return
	}
	if found {
		delete(p.pending, nonce)
	}
	p.mu.Unlock()
	if !found || time.Now().After(pd.expires) {
		p.answer(cb.ID, "确认已过期，请重新发送命令")
		p.edit(chatID, cb.Message.MessageID, "⌛ 确认已过期")
		return
	}
	if action != "ok" {
		p.answer(cb.ID, "已取消")
		p.edit(chatID, cb.Message.MessageID, "✖ 已取消 /"+pd.cmd.Name+" "+strings.Join(pd.args, " "))
		return
	}
	if !p.cfg.AllowWrite {
		p.answer(cb.ID, "只读模式")
		return
	}
	p.answer(cb.ID, "执行中…")
	p.edit(chatID, cb.Message.MessageID, "⏳ 执行中 /"+pd.cmd.Name+" "+strings.Join(pd.args, " "))
	p.execute(pd.cmd, pd.caller, pd.args, cb.Message.MessageID)
}

func (p *poller) execute(cmd Command, caller Caller, args []string, editMsgID int64) {
	ctx, cancel := context.WithTimeout(p.ctx, 60*time.Second)
	defer cancel()
	var (
		out string
		err error
	)
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("internal error: %v", r)
			}
		}()
		out, err = cmd.Run(ctx, caller, args)
	}()
	text := out
	if err != nil {
		text = "❌ " + err.Error() + usageSuffix(cmd)
	} else if cmd.Write && text == "" {
		text = "✅ 已完成"
	}
	if cmd.Write && p.m.Audit != nil {
		detail := ""
		if err != nil {
			detail = err.Error()
		}
		p.m.Audit(caller, cmd.Name, args, err == nil, detail)
	}
	if editMsgID != 0 {
		p.edit(caller.ChatID, editMsgID, text)
		return
	}
	p.send(caller.ChatID, text, nil)
}

func (p *poller) helpText() string {
	var b strings.Builder
	b.WriteString("Panel Bot 可用命令：\n")
	for _, c := range p.m.commands() {
		if c.Write && !p.cfg.AllowWrite {
			continue
		}
		u := "/" + c.Name
		if c.Usage != "" {
			u += " " + c.Usage
		}
		mark := ""
		if c.Write {
			mark = " ⚠️"
		}
		fmt.Fprintf(&b, "%s — %s%s\n", u, c.Desc, mark)
	}
	b.WriteString("/id — 查看当前 chat_id / user_id\n")
	if !p.cfg.AllowWrite {
		b.WriteString("\n🔒 只读模式：写操作命令已隐藏")
	} else {
		b.WriteString("\n⚠️ 标记的命令需要二次确认并写入审计日志")
	}
	return b.String()
}

func usageSuffix(c Command) string {
	if c.Usage == "" {
		return ""
	}
	return "\n用法: /" + c.Name + " " + c.Usage
}

func displayName(u *tgUser) string {
	if u.Username != "" {
		return "@" + u.Username
	}
	if u.First != "" {
		return u.First
	}
	return strconv.FormatInt(u.ID, 10)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "\n…(已截断)"
}
