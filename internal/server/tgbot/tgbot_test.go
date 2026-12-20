package tgbot

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeTG struct {
	mu    sync.Mutex
	calls []call
}

type call struct {
	method string
	body   map[string]any
}

func (f *fakeTG) handler(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(r.URL.Path, "/")
	method := parts[len(parts)-1]
	data, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(data, &body)
	f.mu.Lock()
	f.calls = append(f.calls, call{method, body})
	f.mu.Unlock()
	_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
}

func (f *fakeTG) sent(method string) []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []map[string]any
	for _, c := range f.calls {
		if c.method == method {
			out = append(out, c.body)
		}
	}
	return out
}

func (f *fakeTG) lastText() string {
	msgs := append(f.sent("sendMessage"), f.sent("editMessageText")...)
	if len(msgs) == 0 {
		return ""
	}
	// Prefer the most recent call regardless of method.
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.calls) - 1; i >= 0; i-- {
		if f.calls[i].method == "sendMessage" || f.calls[i].method == "editMessageText" {
			s, _ := f.calls[i].body["text"].(string)
			return s
		}
	}
	return ""
}

func setup(t *testing.T, allowWrite bool, users map[int64]bool) (*poller, *fakeTG, *int, *[]string) {
	t.Helper()
	f := &fakeTG{}
	srv := httptest.NewServer(http.HandlerFunc(f.handler))
	t.Cleanup(srv.Close)
	runs := 0
	var audits []string
	m := NewManager(func(d time.Duration) *http.Client { return srv.Client() }, nil, func(c Caller, cmd string, args []string, ok bool, detail string) {
		audits = append(audits, cmd)
	})
	m.Register(
		Command{Name: "status", Desc: "status", Run: func(ctx context.Context, c Caller, a []string) (string, error) { return "all good", nil }},
		Command{Name: "restart", Desc: "restart", Usage: "<name>", Write: true,
			Prepare: func(a []string) (string, error) { return "restart " + strings.Join(a, " ") + "?", nil },
			Run: func(ctx context.Context, c Caller, a []string) (string, error) {
				runs++
				return "restarted", nil
			}},
	)
	if users == nil {
		users = map[int64]bool{}
	}
	p := newPoller(m, BotConfig{Token: "T", Endpoint: srv.URL, ChatIDs: map[int64]bool{100: true}, UserIDs: users, AllowWrite: allowWrite})
	t.Cleanup(p.stop)
	return p, f, &runs, &audits
}

func msg(chatID, userID int64, text string) Update {
	return Update{Message: &tgMessage{MessageID: 1, From: &tgUser{ID: userID, Username: "u"}, Chat: tgChat{ID: chatID, Type: "private"}, Text: text}}
}

func TestParseCommand(t *testing.T) {
	name, args, ok := ParseCommand("/Restart@PanelBot  nginx  @2")
	if !ok || name != "restart" || len(args) != 2 || args[0] != "nginx" || args[1] != "@2" {
		t.Fatalf("got %q %v %v", name, args, ok)
	}
	if _, _, ok := ParseCommand("hello"); ok {
		t.Fatal("plain text must not parse as command")
	}
}

func TestUnauthorizedChatRejected(t *testing.T) {
	p, f, _, _ := setup(t, true, nil)
	p.handleUpdate(msg(999, 1, "/status"))
	if txt := f.lastText(); !strings.Contains(txt, "未授权") {
		t.Fatalf("expected unauthorized reply, got %q", txt)
	}
	// /id always answers so admins can discover IDs.
	p.handleUpdate(msg(999, 1, "/id"))
	if txt := f.lastText(); !strings.Contains(txt, "chat_id: 999") {
		t.Fatalf("expected id reply, got %q", txt)
	}
}

func TestUserWhitelist(t *testing.T) {
	p, f, _, _ := setup(t, true, map[int64]bool{7: true})
	p.handleUpdate(msg(100, 8, "/status"))
	if strings.Contains(f.lastText(), "all good") {
		t.Fatal("non-whitelisted user must not run commands")
	}
	p.handleUpdate(msg(100, 7, "/status"))
	if f.lastText() != "all good" {
		t.Fatalf("whitelisted user should run commands, got %q", f.lastText())
	}
}

func TestReadOnlyBlocksWrite(t *testing.T) {
	p, f, runs, _ := setup(t, false, nil)
	p.handleUpdate(msg(100, 1, "/restart nginx"))
	if *runs != 0 || !strings.Contains(f.lastText(), "只读") {
		t.Fatalf("write must be blocked in read-only mode: runs=%d text=%q", *runs, f.lastText())
	}
	p.handleUpdate(msg(100, 1, "/help"))
	if strings.Contains(f.lastText(), "/restart") {
		t.Fatal("help must hide write commands in read-only mode")
	}
}

func confirmNonce(t *testing.T, f *fakeTG) string {
	t.Helper()
	msgs := f.sent("sendMessage")
	last := msgs[len(msgs)-1]
	kb := last["reply_markup"].(map[string]any)["inline_keyboard"].([]any)[0].([]any)
	data := kb[0].(map[string]any)["callback_data"].(string)
	return strings.TrimPrefix(data, "ok:")
}

func cb(chatID, userID int64, data string) Update {
	return Update{Callback: &tgCallback{ID: "cb", From: tgUser{ID: userID}, Data: data, Message: &tgMessage{MessageID: 5, Chat: tgChat{ID: chatID}}}}
}

func TestWriteRequiresConfirmation(t *testing.T) {
	p, f, runs, audits := setup(t, true, nil)
	p.handleUpdate(msg(100, 1, "/restart nginx"))
	if *runs != 0 {
		t.Fatal("must not execute before confirmation")
	}
	nonce := confirmNonce(t, f)

	// Another member of the chat cannot confirm.
	p.handleUpdate(cb(100, 2, "ok:"+nonce))
	if *runs != 0 {
		t.Fatal("only the initiator may confirm")
	}
	p.handleUpdate(cb(100, 1, "ok:"+nonce))
	if *runs != 1 || f.lastText() != "restarted" {
		t.Fatalf("expected execution after confirm: runs=%d text=%q", *runs, f.lastText())
	}
	if len(*audits) != 1 || (*audits)[0] != "restart" {
		t.Fatalf("expected audit record, got %v", *audits)
	}
	// Replay of the same nonce is rejected.
	p.handleUpdate(cb(100, 1, "ok:"+nonce))
	if *runs != 1 {
		t.Fatal("nonce replay must not execute twice")
	}
}

func TestCancelAndExpiry(t *testing.T) {
	p, f, runs, _ := setup(t, true, nil)
	p.handleUpdate(msg(100, 1, "/restart nginx"))
	p.handleUpdate(cb(100, 1, "no:"+confirmNonce(t, f)))
	if *runs != 0 || !strings.Contains(f.lastText(), "已取消") {
		t.Fatalf("cancel failed: runs=%d text=%q", *runs, f.lastText())
	}
	p.handleUpdate(msg(100, 1, "/restart nginx"))
	nonce := confirmNonce(t, f)
	p.mu.Lock()
	pd := p.pending[nonce]
	pd.expires = time.Now().Add(-time.Second)
	p.pending[nonce] = pd
	p.mu.Unlock()
	p.handleUpdate(cb(100, 1, "ok:"+nonce))
	if *runs != 0 || !strings.Contains(f.lastText(), "过期") {
		t.Fatalf("expired confirmation must not execute: runs=%d text=%q", *runs, f.lastText())
	}
}

func TestRateLimit(t *testing.T) {
	p, f, _, _ := setup(t, false, nil)
	for i := 0; i < 21; i++ {
		p.handleUpdate(msg(100, 1, "/status"))
	}
	if !strings.Contains(f.lastText(), "频繁") {
		t.Fatalf("expected rate limit, got %q", f.lastText())
	}
}

func TestMergeConfigs(t *testing.T) {
	merged := MergeConfigs([]BotConfig{
		{Token: "A", ChatIDs: ParseIDs("1, 2"), AllowWrite: true},
		{Token: "A", ChatIDs: ParseIDs("3"), AllowWrite: false},
		{Token: "B", ChatIDs: ParseIDs("")}, // no chats: skipped
	})
	if len(merged) != 1 {
		t.Fatalf("expected 1 bot, got %d", len(merged))
	}
	for _, c := range merged {
		if len(c.ChatIDs) != 3 || c.AllowWrite || c.Endpoint != "https://api.telegram.org" {
			t.Fatalf("bad merge: %+v", c)
		}
	}
}
