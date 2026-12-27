package plugins

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"panel/internal/server/proxyhttp"
	"panel/internal/store"
)

// SaveExternalWithMeta inserts or updates an external HTTP/Webhook extension plugin.
func SaveExternalWithMeta(st *store.Store, id, name, category, description, endpointURL, token string, webhookEvents []string, uiMount string, enabled bool) error {
	if webhookEvents == nil {
		webhookEvents = []string{}
	}
	evBytes, _ := json.Marshal(webhookEvents)
	tokEnc := ""
	if token != "" && !strings.HasPrefix(token, "••") {
		tokEnc, _ = st.Vault.Encrypt(token)
	}
	enInt := 0
	if enabled {
		enInt = 1
	}
	now := time.Now().Unix()
	_, err := st.DB.Exec(`INSERT INTO external_plugins(id, name, category, description, endpoint_url, token_enc, webhook_events_json, ui_mount, enabled, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name, category=excluded.category, description=excluded.description, endpoint_url=excluded.endpoint_url,
			token_enc=COALESCE(NULLIF(excluded.token_enc,''),external_plugins.token_enc),
			webhook_events_json=excluded.webhook_events_json, ui_mount=excluded.ui_mount, enabled=excluded.enabled, updated_at=excluded.updated_at`,
		id, name, category, description, endpointURL, tokEnc, string(evBytes), strings.TrimSpace(uiMount), enInt, now, now)
	return err
}

// PingResult reports external plugin health probe status.
type PingResult struct {
	OK        bool   `json:"ok"`
	Status    int    `json:"status"`
	LatencyMs int64  `json:"latency_ms"`
	Error     string `json:"error,omitempty"`
}

// PingExternal performs an SSRF-safe GET probe against the plugin's endpoint_url (or /health).
func PingExternal(st *store.Store, id string) (PingResult, error) {
	var ep, tokEnc string
	if err := st.DB.QueryRow(`SELECT endpoint_url, COALESCE(token_enc,'') FROM external_plugins WHERE id=?`, id).Scan(&ep, &tokEnc); err != nil {
		return PingResult{}, err
	}
	ep = strings.TrimRight(strings.TrimSpace(ep), "/")
	target := ep + "/health"
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return PingResult{OK: false, Error: err.Error()}, nil
	}
	if tokEnc != "" {
		if tok, derr := st.Vault.Decrypt(tokEnc); derr == nil && tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
	}
	resp, err := proxyhttp.SafeClient(st, 6*time.Second).Do(req)
	dur := time.Since(start).Milliseconds()
	now := time.Now().Unix()
	if err != nil {
		_, _ = st.DB.Exec(`UPDATE external_plugins SET last_ping_ok=0, last_ping_at=?, last_ping_ms=? WHERE id=?`, now, dur, id)
		return PingResult{OK: false, LatencyMs: dur, Error: err.Error()}, nil
	}
	_ = resp.Body.Close()
	ok := resp.StatusCode >= 200 && resp.StatusCode < 400
	okInt := 0
	if ok {
		okInt = 1
	}
	_, _ = st.DB.Exec(`UPDATE external_plugins SET last_ping_ok=?, last_ping_at=?, last_ping_ms=? WHERE id=?`, okInt, now, dur, id)
	return PingResult{OK: ok, Status: resp.StatusCode, LatencyMs: dur}, nil
}

// SignPayload computes sha256 HMAC signature for outbound plugin webhooks.
func SignPayload(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// SendEventToPlugin sends a signed JSON webhook event to a single external plugin.
func SendEventToPlugin(st *store.Store, id, eventType string, payload map[string]any) (int, error) {
	var ep, tokEnc string
	if err := st.DB.QueryRow(`SELECT endpoint_url, COALESCE(token_enc,'') FROM external_plugins WHERE id=?`, id).Scan(&ep, &tokEnc); err != nil {
		return 0, err
	}
	secret := ""
	if tokEnc != "" {
		secret, _ = st.Vault.Decrypt(tokEnc)
	}
	body, _ := json.Marshal(map[string]any{
		"event":     eventType,
		"timestamp": time.Now().Unix(),
		"data":      payload,
	})
	url := strings.TrimRight(strings.TrimSpace(ep), "/") + "/events"
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Panel-Event", eventType)
	req.Header.Set("X-Panel-Timestamp", strconv.FormatInt(time.Now().Unix(), 10))
	if secret != "" {
		req.Header.Set("X-Panel-Signature", SignPayload(secret, body))
	}
	resp, err := proxyhttp.SafeClient(st, 8*time.Second).Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode, nil
}

// DispatchEvent fans out an internal Panel event to all enabled external plugins subscribed to eventType (or "*").
func DispatchEvent(st *store.Store, eventType string, payload map[string]any) {
	if st == nil || st.DB == nil {
		return
	}
	list, err := ListExternal(st)
	if err != nil {
		return
	}
	for _, p := range list {
		if !p.Enabled {
			continue
		}
		matched := len(p.WebhookEvents) == 0
		for _, ev := range p.WebhookEvents {
			if ev == "*" || strings.EqualFold(ev, eventType) {
				matched = true
				break
			}
		}
		if matched {
			_, _ = SendEventToPlugin(st, p.ID, eventType, payload)
		}
	}
}

// ProxyExternal forwards an admin HTTP request safely to the plugin endpoint.
func ProxyExternal(st *store.Store, id, method, subPath string, body io.Reader, user, role string) (int, string, []byte, error) {
	var ep, tokEnc string
	var en int
	if err := st.DB.QueryRow(`SELECT endpoint_url, COALESCE(token_enc,''), enabled FROM external_plugins WHERE id=?`, id).Scan(&ep, &tokEnc, &en); err != nil {
		return 404, "application/json", nil, err
	}
	if en != 1 {
		return 403, "application/json", nil, fmt.Errorf("plugin disabled")
	}
	cleanPath := "/" + strings.TrimLeft(strings.ReplaceAll(subPath, "..", ""), "/")
	target := strings.TrimRight(strings.TrimSpace(ep), "/") + cleanPath
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return 400, "application/json", nil, err
	}
	req.Header.Set("X-Panel-User", user)
	req.Header.Set("X-Panel-Role", role)
	if tokEnc != "" {
		if tok, derr := st.Vault.Decrypt(tokEnc); derr == nil && tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
	}
	resp, err := proxyhttp.SafeClient(st, 15*time.Second).Do(req)
	if err != nil {
		return 502, "application/json", nil, err
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/json"
	}
	return resp.StatusCode, ct, out, nil
}
