package acme

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"panel/internal/server/proxyhttp"
)

func (s *Service) runCertPostHooks(certID, domain string) {
	if s == nil || s.st == nil || s.st.DB == nil {
		return
	}
	var webhookURL string
	_ = s.st.DB.QueryRow(`SELECT COALESCE(post_hook_webhook,'') FROM certificates WHERE id=?`, certID).Scan(&webhookURL)
	webhookURL = strings.TrimSpace(webhookURL)
	if webhookURL == "" {
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"event":   "cert_renewed",
		"cert_id": certID,
		"domain":  domain,
		"ts":      time.Now().Unix(),
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(payload))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if resp, err := proxyhttp.SafeClient(s.st, 10*time.Second).Do(req); err == nil && resp != nil {
		_ = resp.Body.Close()
	}
}
