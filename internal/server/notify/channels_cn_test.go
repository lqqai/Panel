package notify

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type captured struct {
	path, query, auth string
	body              map[string]any
}

func newCaptureServer(t *testing.T, resp string) (*httptest.Server, *captured) {
	t.Helper()
	c := &captured{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.path, c.query, c.auth = r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization")
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &c.body)
		_, _ = w.Write([]byte(resp))
	}))
	t.Cleanup(srv.Close)
	return srv, c
}

func TestDispatchWecom(t *testing.T) {
	srv, c := newCaptureServer(t, `{"errcode":0,"errmsg":"ok"}`)
	handled, err := dispatchCN(srv.Client(), "wecom", map[string]string{"url": srv.URL + "/send?key=k"}, "T", "B")
	if !handled || err != nil {
		t.Fatalf("handled=%v err=%v", handled, err)
	}
	if c.body["msgtype"] != "text" || c.body["text"].(map[string]any)["content"] != "T\nB" {
		t.Fatalf("unexpected body %+v", c.body)
	}
	srvErr, _ := newCaptureServer(t, `{"errcode":93000,"errmsg":"invalid webhook url"}`)
	if _, err := dispatchCN(srvErr.Client(), "wecom", map[string]string{"url": srvErr.URL}, "T", "B"); err == nil || !strings.Contains(err.Error(), "93000") {
		t.Fatalf("expected errcode error, got %v", err)
	}
}

func TestDispatchDingtalkSigned(t *testing.T) {
	srv, c := newCaptureServer(t, `{"errcode":0}`)
	_, err := dispatchCN(srv.Client(), "dingtalk", map[string]string{"url": srv.URL + "/robot/send?access_token=x", "secret": "SEC"}, "T", "B")
	if err != nil {
		t.Fatal(err)
	}
	q, _ := url.ParseQuery(c.query)
	if q.Get("access_token") != "x" || q.Get("timestamp") == "" || q.Get("sign") == "" {
		t.Fatalf("missing sign params: %s", c.query)
	}
	mac := hmac.New(sha256.New, []byte("SEC"))
	_, _ = mac.Write([]byte(q.Get("timestamp") + "\nSEC"))
	if want := base64.StdEncoding.EncodeToString(mac.Sum(nil)); q.Get("sign") != want {
		t.Fatalf("bad sign %s want %s", q.Get("sign"), want)
	}
}

func TestDispatchFeishuSigned(t *testing.T) {
	srv, c := newCaptureServer(t, `{"code":0,"msg":"success"}`)
	if _, err := dispatchCN(srv.Client(), "feishu", map[string]string{"url": srv.URL, "secret": "S"}, "T", "B"); err != nil {
		t.Fatal(err)
	}
	if c.body["msg_type"] != "text" || c.body["sign"] == nil || c.body["timestamp"] == nil {
		t.Fatalf("unexpected body %+v", c.body)
	}
	srvErr, _ := newCaptureServer(t, `{"code":19021,"msg":"sign match fail"}`)
	if _, err := dispatchCN(srvErr.Client(), "feishu", map[string]string{"url": srvErr.URL}, "T", "B"); err == nil {
		t.Fatal("expected feishu error")
	}
}

func TestDispatchNtfy(t *testing.T) {
	srv, c := newCaptureServer(t, `{"id":"x"}`)
	if _, err := dispatchCN(srv.Client(), "ntfy", map[string]string{"server": srv.URL, "topic": "panel", "token": "tk", "priority": "high"}, "标题", "B"); err != nil {
		t.Fatal(err)
	}
	if c.auth != "Bearer tk" || c.body["topic"] != "panel" || c.body["title"] != "标题" || c.body["priority"].(float64) != 4 {
		t.Fatalf("unexpected ntfy request auth=%q body=%+v", c.auth, c.body)
	}
	if _, err := dispatchCN(srv.Client(), "ntfy", map[string]string{"server": srv.URL}, "T", "B"); err == nil {
		t.Fatal("expected topic required error")
	}
}

func TestDispatchValidation(t *testing.T) {
	cl := &http.Client{Timeout: time.Second}
	for _, tc := range []struct {
		ctype string
		cfg   map[string]string
	}{
		{"wecom", map[string]string{}},
		{"dingtalk", map[string]string{"url": "ftp://x"}},
		{"feishu", map[string]string{}},
		{"serverchan", map[string]string{}},
		{"pushplus", map[string]string{}},
	} {
		if handled, err := dispatchCN(cl, tc.ctype, tc.cfg, "T", "B"); !handled || err == nil {
			t.Fatalf("%s: expected validation error, handled=%v err=%v", tc.ctype, handled, err)
		}
	}
	if handled, _ := dispatchCN(cl, "telegram", nil, "T", "B"); handled {
		t.Fatal("telegram must not be handled by dispatchCN")
	}
}

func TestServerChanURLAndMask(t *testing.T) {
	if got := serverChanURL("SCT123abc"); got != "https://sctapi.ftqq.com/SCT123abc.send" {
		t.Fatalf("turbo url: %s", got)
	}
	if got := serverChanURL("sctp42tABC"); got != "https://42.push.ft07.com/send/sctp42tABC.send" {
		t.Fatalf("sc3 url: %s", got)
	}
	m := maskConfig("wecom", map[string]string{"url": "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=abcdef123456", "mentioned_mobile_list": "138"})
	if strings.Contains(m["url"], "abcdef123456") || m["mentioned_mobile_list"] != "138" {
		t.Fatalf("mask failed: %+v", m)
	}
	m = maskConfig("ntfy", map[string]string{"server": "https://ntfy.sh", "topic": "t", "token": "tk_secret_value"})
	if m["server"] != "https://ntfy.sh" || m["token"] == "tk_secret_value" {
		t.Fatalf("ntfy mask failed: %+v", m)
	}
	if !IsSupportedChannelType("pushplus") || IsSupportedChannelType("sms") {
		t.Fatal("supported type check failed")
	}
}
