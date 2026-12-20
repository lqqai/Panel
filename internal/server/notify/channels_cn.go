package notify

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// SupportedChannelTypes lists every channel type accepted by SaveChannel / dispatch.
var SupportedChannelTypes = []string{
	"telegram", "bark", "email", "webhook",
	"wecom", "dingtalk", "feishu", "serverchan", "pushplus", "ntfy",
}

// IsSupportedChannelType reports whether ctype can be dispatched.
func IsSupportedChannelType(ctype string) bool {
	for _, t := range SupportedChannelTypes {
		if t == ctype {
			return true
		}
	}
	return false
}

// maxRespBody bounds how much of a provider response we read for error inspection.
const maxRespBody = 64 << 10

// postJSON posts a JSON payload and returns the (bounded) response body.
func postJSON(client *http.Client, rawURL string, payload any, headers map[string]string) ([]byte, int, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}
	req, err := http.NewRequest(http.MethodPost, rawURL, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, maxRespBody))
	return data, resp.StatusCode, nil
}

func requireHTTPURL(raw, what string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("%s is required", what)
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("%s must be an http(s) URL", what)
	}
	return raw, nil
}

// checkCodeResp inspects common "{errcode|code: 0, errmsg|msg}" style responses.
// okCodes lists the numeric codes that mean success.
func checkCodeResp(provider string, status int, data []byte, okCodes ...int) error {
	if status >= 400 {
		return fmt.Errorf("%s returned HTTP %d: %s", provider, status, truncate(string(data), 200))
	}
	var r map[string]any
	if err := json.Unmarshal(data, &r); err != nil {
		// Non-JSON 2xx bodies are treated as success.
		return nil
	}
	var code float64
	found := false
	for _, k := range []string{"errcode", "code", "StatusCode"} {
		if v, ok := r[k]; ok {
			if f, ok := v.(float64); ok {
				code, found = f, true
				break
			}
		}
	}
	if !found {
		return nil
	}
	for _, c := range okCodes {
		if int(code) == c {
			return nil
		}
	}
	msg := ""
	for _, k := range []string{"errmsg", "msg", "message", "StatusMessage"} {
		if v, ok := r[k].(string); ok && v != "" {
			msg = v
			break
		}
	}
	return fmt.Errorf("%s returned code %d: %s", provider, int(code), msg)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// wecomURL accepts either a full webhook URL or a bare robot key.
func wecomURL(cfg map[string]string) (string, error) {
	if raw := firstNonEmpty(cfg, "url", "webhook"); raw != "" {
		return requireHTTPURL(raw, "wecom webhook url")
	}
	if key := firstNonEmpty(cfg, "key"); key != "" {
		return "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=" + url.QueryEscape(key), nil
	}
	return "", errors.New("wecom webhook url or key is required")
}

// dingtalkSign returns the signed webhook URL per DingTalk custom robot "加签" spec.
func dingtalkSign(rawURL, secret string, now time.Time) (string, error) {
	if secret == "" {
		return rawURL, nil
	}
	ts := strconv.FormatInt(now.UnixMilli(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(ts + "\n" + secret))
	sign := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("timestamp", ts)
	q.Set("sign", sign)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// feishuSign computes the Feishu/Lark custom bot signature (key = ts+"\n"+secret, empty message).
func feishuSign(secret string, ts int64) string {
	mac := hmac.New(sha256.New, []byte(fmt.Sprintf("%d\n%s", ts, secret)))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

var serverChan3Re = regexp.MustCompile(`^sctp(\d+)t`)

// serverChanURL supports both Server酱 Turbo (SCT...) and Server酱³ (sctp<uid>t...) send keys.
func serverChanURL(key string) string {
	if m := serverChan3Re.FindStringSubmatch(key); len(m) == 2 {
		return fmt.Sprintf("https://%s.push.ft07.com/send/%s.send", m[1], url.PathEscape(key))
	}
	return fmt.Sprintf("https://sctapi.ftqq.com/%s.send", url.PathEscape(key))
}

func ntfyPriority(raw string) int {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "min":
		return 1
	case "2", "low":
		return 2
	case "4", "high":
		return 4
	case "5", "max", "urgent":
		return 5
	default:
		return 3
	}
}

// dispatchCN handles the China-popular push providers. ok=false means ctype is not one of them.
func dispatchCN(client *http.Client, ctype string, cfg map[string]string, title, body string) (bool, error) {
	text := title
	if body != "" {
		text = title + "\n" + body
	}
	switch ctype {
	case "wecom":
		u, err := wecomURL(cfg)
		if err != nil {
			return true, err
		}
		payload := map[string]any{"msgtype": "text", "text": map[string]any{"content": text}}
		if m := splitList(cfg["mentioned_mobile_list"]); len(m) > 0 {
			payload["text"].(map[string]any)["mentioned_mobile_list"] = m
		}
		data, status, err := postJSON(client, u, payload, nil)
		if err != nil {
			return true, err
		}
		return true, checkCodeResp("wecom", status, data, 0)

	case "dingtalk":
		raw := firstNonEmpty(cfg, "url", "webhook")
		if raw == "" {
			if tok := firstNonEmpty(cfg, "access_token"); tok != "" {
				raw = "https://oapi.dingtalk.com/robot/send?access_token=" + url.QueryEscape(tok)
			}
		}
		raw, err := requireHTTPURL(raw, "dingtalk webhook url")
		if err != nil {
			return true, err
		}
		u, err := dingtalkSign(raw, cfg["secret"], time.Now())
		if err != nil {
			return true, err
		}
		payload := map[string]any{"msgtype": "text", "text": map[string]any{"content": text}}
		if m := splitList(cfg["at_mobiles"]); len(m) > 0 {
			payload["at"] = map[string]any{"atMobiles": m}
		}
		data, status, err := postJSON(client, u, payload, nil)
		if err != nil {
			return true, err
		}
		return true, checkCodeResp("dingtalk", status, data, 0)

	case "feishu":
		u, err := requireHTTPURL(firstNonEmpty(cfg, "url", "webhook"), "feishu webhook url")
		if err != nil {
			return true, err
		}
		payload := map[string]any{"msg_type": "text", "content": map[string]any{"text": text}}
		if sec := cfg["secret"]; sec != "" {
			ts := time.Now().Unix()
			payload["timestamp"] = strconv.FormatInt(ts, 10)
			payload["sign"] = feishuSign(sec, ts)
		}
		data, status, err := postJSON(client, u, payload, nil)
		if err != nil {
			return true, err
		}
		return true, checkCodeResp("feishu", status, data, 0)

	case "serverchan":
		key := firstNonEmpty(cfg, "sendkey", "key")
		if key == "" {
			return true, errors.New("serverchan sendkey is required")
		}
		form := url.Values{"title": {truncate(title, 32)}, "desp": {body}}
		resp, err := client.PostForm(serverChanURL(key), form)
		if err != nil {
			return true, err
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(io.LimitReader(resp.Body, maxRespBody))
		return true, checkCodeResp("serverchan", resp.StatusCode, data, 0)

	case "pushplus":
		tok := firstNonEmpty(cfg, "token")
		if tok == "" {
			return true, errors.New("pushplus token is required")
		}
		payload := map[string]any{"token": tok, "title": title, "content": body, "template": "txt"}
		if topic := strings.TrimSpace(cfg["topic"]); topic != "" {
			payload["topic"] = topic
		}
		if ch := strings.TrimSpace(cfg["channel"]); ch != "" {
			payload["channel"] = ch
		}
		data, status, err := postJSON(client, "https://www.pushplus.plus/send", payload, nil)
		if err != nil {
			return true, err
		}
		return true, checkCodeResp("pushplus", status, data, 200)

	case "ntfy":
		topic := strings.Trim(strings.TrimSpace(cfg["topic"]), "/")
		if topic == "" {
			return true, errors.New("ntfy topic is required")
		}
		srv := strings.TrimRight(firstNonEmpty(cfg, "server", "server_url"), "/")
		if srv == "" {
			srv = "https://ntfy.sh"
		}
		if _, err := requireHTTPURL(srv, "ntfy server"); err != nil {
			return true, err
		}
		headers := map[string]string{}
		if tok := firstNonEmpty(cfg, "token", "access_token"); tok != "" {
			headers["Authorization"] = "Bearer " + tok
		} else if user := strings.TrimSpace(cfg["user"]); user != "" {
			headers["Authorization"] = "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+cfg["password"]))
		}
		payload := map[string]any{
			"topic":    topic,
			"title":    title,
			"message":  body,
			"priority": ntfyPriority(cfg["priority"]),
		}
		data, status, err := postJSON(client, srv, payload, headers)
		if err != nil {
			return true, err
		}
		if status >= 400 {
			return true, fmt.Errorf("ntfy returned HTTP %d: %s", status, truncate(string(data), 200))
		}
		return true, nil
	}
	return false, nil
}

func splitList(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\n' })
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// isSecretKey reports whether a config field should be masked when returned to the UI.
func isSecretKey(ctype, k string) bool {
	switch k {
	case "token", "bot_token", "device_key", "pass", "password", "secret", "sendkey", "key", "access_token":
		return true
	case "url", "webhook":
		// Webhook URLs for these providers embed the credential itself.
		switch ctype {
		case "bark", "wecom", "dingtalk", "feishu":
			return true
		}
	}
	return false
}
