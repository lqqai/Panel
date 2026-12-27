package waf

import (
	"fmt"
	"regexp"
	"strings"
)

// L7Config controls OWASP-style Layer 7 request payload inspection rules.
type L7Config struct {
	Enabled        bool     `json:"enabled"`
	Mode           string   `json:"mode"` // block | detect
	SQLi           bool     `json:"sqli"`
	XSS            bool     `json:"xss"`
	PathTraversal  bool     `json:"path_traversal"`
	RCE            bool     `json:"rce"`
	BadBots        bool     `json:"bad_bots"`
	SensitiveFiles bool     `json:"sensitive_files"`
	CustomPatterns []string `json:"custom_patterns,omitempty"`
}

// L7RuleMatch describes a single rule hit from EvaluateL7.
type L7RuleMatch struct {
	Matched bool   `json:"matched"`
	RuleID  string `json:"rule_id,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

var (
	reL7SQLi = regexp.MustCompile(`(?i)(\bunion\b\s+\bselect\b|\bselect\b.+\bfrom\b|\bdrop\b\s+\btable\b|'?\s*or\s+'?1'?\s*=\s*'?1|--\s*$|/\*.*\*/|sleep\(\d+\)|benchmark\()`)
	reL7XSS  = regexp.MustCompile(`(?i)(<\s*script[^>]*>|javascript:|onerror\s*=|onload\s*=|<\s*iframe|document\.cookie)`)
	reL7Trav = regexp.MustCompile(`(?i)(\.\./|\.\.\\|%2e%2e%2f|%2e%2e/|\.\.%2f|/etc/passwd|/etc/shadow|/proc/self)`)
	reL7RCE  = regexp.MustCompile(`(?i)(;\s*(cat|id|whoami|uname|wget|curl|nc|bash|sh)\b|\|\s*(bash|sh|nc)\b|\$\([^)]+\)|` + "`[^`]+`" + `)`)
	reL7Bots = regexp.MustCompile(`(?i)(sqlmap|nikto|nmap|masscan|acunetix|dirbuster|gobuster|wpscan|zgrab)`)
	reL7Sens = regexp.MustCompile(`(?i)(/\.env|/\.git/|/wp-config\.php|/\.htaccess|\.sql(\.gz)?$|\.bak$|\.swp$)`)
)

// EvaluateL7 tests an incoming request URI, query string, and User-Agent against enabled L7 rules.
func EvaluateL7(cfg L7Config, reqURI, query, userAgent string) L7RuleMatch {
	if !cfg.Enabled {
		return L7RuleMatch{}
	}
	target := reqURI
	if query != "" {
		target = reqURI + "?" + query
	}
	if cfg.SensitiveFiles && reL7Sens.MatchString(reqURI) {
		return L7RuleMatch{Matched: true, RuleID: "OWASP-930130", Reason: "sensitive file access"}
	}
	if cfg.PathTraversal && reL7Trav.MatchString(target) {
		return L7RuleMatch{Matched: true, RuleID: "OWASP-930100", Reason: "path traversal attempt"}
	}
	if cfg.SQLi && reL7SQLi.MatchString(target) {
		return L7RuleMatch{Matched: true, RuleID: "OWASP-942100", Reason: "SQL injection pattern"}
	}
	if cfg.XSS && reL7XSS.MatchString(target) {
		return L7RuleMatch{Matched: true, RuleID: "OWASP-941100", Reason: "XSS payload pattern"}
	}
	if cfg.RCE && reL7RCE.MatchString(target) {
		return L7RuleMatch{Matched: true, RuleID: "OWASP-932100", Reason: "command injection / RCE attempt"}
	}
	if cfg.BadBots && reL7Bots.MatchString(userAgent) {
		return L7RuleMatch{Matched: true, RuleID: "OWASP-913100", Reason: "malicious scanner user-agent"}
	}
	for i, pat := range cfg.CustomPatterns {
		pat = strings.TrimSpace(pat)
		if pat == "" {
			continue
		}
		if re, err := regexp.Compile("(?i)" + pat); err == nil && re.MatchString(target) {
			return L7RuleMatch{Matched: true, RuleID: fmt.Sprintf("CUSTOM-%d", i+1), Reason: "custom pattern matched"}
		}
	}
	return L7RuleMatch{}
}

// RenderL7ServerDirectives emits Nginx server-level L7 WAF directives when enabled.
func RenderL7ServerDirectives(c L7Config, denyStatus int) string {
	if !c.Enabled || strings.EqualFold(c.Mode, "detect") {
		return ""
	}
	if denyStatus != 444 {
		denyStatus = 403
	}
	var b strings.Builder
	if c.SensitiveFiles {
		fmt.Fprintf(&b, "    location ~* (\\.env|\\.git/|wp-config\\.php|\\.htaccess|\\.sql(\\.gz)?$|\\.bak$) { return %d; }\n", denyStatus)
	}
	if c.PathTraversal {
		fmt.Fprintf(&b, "    if ($request_uri ~* \"(\\.\\./|%%2e%%2e|/etc/passwd)\") { return %d; }\n", denyStatus)
	}
	if c.SQLi {
		fmt.Fprintf(&b, "    if ($args ~* \"(union\\s+select|drop\\s+table|sleep\\([0-9]+\\))\") { return %d; }\n", denyStatus)
	}
	if c.XSS {
		fmt.Fprintf(&b, "    if ($args ~* \"(<script|javascript:|onerror=|onload=)\") { return %d; }\n", denyStatus)
	}
	if c.BadBots {
		fmt.Fprintf(&b, "    if ($http_user_agent ~* \"(sqlmap|nikto|nmap|masscan|acunetix|wpscan)\") { return %d; }\n", denyStatus)
	}
	return b.String()
}
