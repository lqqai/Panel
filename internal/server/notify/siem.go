package notify

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"panel/internal/server/proxyhttp"
	"panel/internal/store"
)

// AuditEvent is a structured audit event formatted for SIEM export.
type AuditEvent struct {
	UserID     string `json:"user_id"`
	Username   string `json:"username"`
	Category   string `json:"category"`
	NodeID     string `json:"node_id"`
	Module     string `json:"module"`
	Action     string `json:"action"`
	Target     string `json:"target"`
	IP         string `json:"ip"`
	StatusCode int    `json:"status_code"`
	Detail     string `json:"detail"`
	CreatedAt  int64  `json:"created_at"`
}

// ForwardSIEM sends an audit event to configured Syslog (RFC 5424) and/or Webhook SIEM sinks.
func ForwardSIEM(st *store.Store, ev AuditEvent) error {
	if st == nil {
		return nil
	}
	var lastErr error
	if addr := strings.TrimSpace(st.GetSetting("siem_syslog_addr")); addr != "" {
		proto := strings.ToLower(strings.TrimSpace(st.GetSetting("siem_syslog_proto")))
		if proto != "tcp" {
			proto = "udp"
		}
		if err := sendSyslogRFC5424(proto, addr, ev); err != nil {
			lastErr = err
		}
	}
	if hookURL := strings.TrimSpace(st.GetSetting("siem_webhook_url")); hookURL != "" {
		if err := sendSIEMWebhook(st, hookURL, ev); err != nil {
			lastErr = err
		}
	}
	return lastErr
}

// FormatSyslogRFC5424 renders an AuditEvent as an RFC 5424 syslog message.
func FormatSyslogRFC5424(ev AuditEvent) string {
	ts := time.Unix(ev.CreatedAt, 0).UTC().Format(time.RFC3339)
	if ev.CreatedAt == 0 {
		ts = time.Now().UTC().Format(time.RFC3339)
	}
	sev := 6 // info
	if ev.StatusCode >= 400 || ev.Category == "security" {
		sev = 4 // warning
	}
	pri := 13*8 + sev // local/security-ish
	msg := fmt.Sprintf("user=%s node=%s mod=%s action=%s target=%s ip=%s status=%d detail=%s",
		ev.Username, ev.NodeID, ev.Module, ev.Action, ev.Target, ev.IP, ev.StatusCode, strings.ReplaceAll(ev.Detail, "\n", " "))
	return fmt.Sprintf("<%d>1 %s panel panel-server - %s - %s\n", pri, ts, ev.Category, msg)
}

func sendSyslogRFC5424(proto, addr string, ev AuditEvent) error {
	conn, err := net.DialTimeout(proto, addr, 4*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetWriteDeadline(time.Now().Add(4 * time.Second))
	_, err = conn.Write([]byte(FormatSyslogRFC5424(ev)))
	return err
}

func sendSIEMWebhook(st *store.Store, hookURL string, ev AuditEvent) error {
	b, _ := json.Marshal(ev)
	req, err := http.NewRequest(http.MethodPost, hookURL, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := proxyhttp.SafeClient(st, 8*time.Second).Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("siem webhook HTTP %d", resp.StatusCode)
	}
	return nil
}
