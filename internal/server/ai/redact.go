package ai

import "regexp"

var redactRules = []struct {
	re   *regexp.Regexp
	repl string
}{
	// PEM private key blocks
	{regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`), "[REDACTED_PRIVATE_KEY]"},
	// Authorization / Cookie / Bearer headers
	{regexp.MustCompile(`(?im)^((?:authorization|proxy-authorization|cookie|set-cookie|x-api-key)\s*:\s*).+$`), "${1}[REDACTED]"},
	{regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._\-+/=]{12,}`), "${1}[REDACTED]"},
	// Common API keys / tokens
	{regexp.MustCompile(`\b(pnl_live_[A-Za-z0-9]+|sk-[A-Za-z0-9_\-]{16,}|ghp_[A-Za-z0-9]{20,}|gho_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|AKIA[0-9A-Z]{16})\b`), "[REDACTED_TOKEN]"},
	// URL credentials (postgres://user:pass@host)
	{regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.\-]*://[^:\s/@]+:)([^@\s/]+)(@)`), "${1}[REDACTED]${3}"},
	// KEY=VALUE or KEY: VALUE secret assignments
	{regexp.MustCompile(`(?i)\b([A-Za-z0-9_]*(?:password|passwd|secret|api_?key|access_?key|private_?key|bot_?token|auth_?token|client_?secret|token)[A-Za-z0-9_]*\s*[=:]\s*)(?:"[^"\r\n]*"|'[^'\r\n]*'|[^\s,;]+)`) , "${1}[REDACTED]"},
}

// RedactSecrets masks credentials, tokens, private keys, and connection string passwords before sending context to an LLM.
func RedactSecrets(s string) string {
	out := s
	for _, r := range redactRules {
		out = r.re.ReplaceAllString(out, r.repl)
	}
	return out
}
