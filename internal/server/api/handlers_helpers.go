package api

import (
	"net"
	"net/http"
	"os"
	"regexp"
	"strings"
	"github.com/gorilla/websocket"
	"panel/internal/auth"
)

var wsUpgrader = websocket.Upgrader{
	CheckOrigin: auth.CheckSameOrigin,
}

func (s *Server) upgradeWS(w http.ResponseWriter, r *http.Request) (*websocket.Conn, error) {
	up := wsUpgrader
	if s != nil && s.authSvc != nil {
		up.CheckOrigin = s.authSvc.CheckSameOrigin
	}
	return up.Upgrade(w, r, nil)
}

var (
	reAgentToken = regexp.MustCompile(`^[a-zA-Z0-9_-]{8,128}$`)
	reAgentNID   = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
	reHostSafe   = regexp.MustCompile(`^[a-zA-Z0-9._:-]{1,253}$`)
	reAPIScope   = regexp.MustCompile(`^(\*|read|write|[a-z0-9_-]+(:(read|write))?)$`)
	reSecretLog  = regexp.MustCompile(`(?i)((?:token|password|passwd|secret|api_key|psid_)[=:\s]+)[^\s"'&]+`)
)

func extractHost(hostPort string) string {
	h := strings.TrimSpace(hostPort)
	if h == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(h); err == nil {
		return strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	}
	return strings.TrimSuffix(strings.TrimPrefix(h, "["), "]")
}

func formatHostPortURL(host, port string) string {
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		return net.JoinHostPort(host, port)
	}
	return host + ":" + port
}

func (s *Server) effectiveWebPort() string {
	if p := strings.TrimSpace(os.Getenv("PANEL_WEB_PORT")); p != "" {
		return p
	}
	if p := strings.TrimSpace(s.st.GetSetting("web_port")); p != "" {
		return p
	}
	return "18888"
}

func (s *Server) effectiveAPIPort() string {
	if p := strings.TrimSpace(os.Getenv("PANEL_API_PORT")); p != "" {
		return p
	}
	if p := strings.TrimSpace(s.st.GetSetting("api_port")); p != "" {
		return p
	}
	return "19999"
}

func redactLogSecrets(s string) string {
	return reSecretLog.ReplaceAllString(s, "${1}[REDACTED]")
}

func redactCmdline(s string) string {
	s = reSecretLog.ReplaceAllString(s, "${1}[REDACTED]")
	reFlags := regexp.MustCompile(`(?i)(--?(?:token|password|passwd|pass|secret|api-key|auth)|-[pa])(\s+|=)[^\s"']+`)
	return reFlags.ReplaceAllString(s, "${1}${2}[REDACTED]")
}

