package waf

import (
	"strings"
	"testing"
)

func TestEvaluateL7Rules(t *testing.T) {
	cfg := L7Config{
		Enabled:        true,
		Mode:           "block",
		SQLi:           true,
		XSS:            true,
		PathTraversal:  true,
		RCE:            true,
		BadBots:        true,
		SensitiveFiles: true,
	}
	if m := EvaluateL7(cfg, "/api/items", "id=1 UNION SELECT * FROM users", "curl"); !m.Matched || m.RuleID != "OWASP-942100" {
		t.Fatalf("expected SQLi hit, got %+v", m)
	}
	if m := EvaluateL7(cfg, "/search", "q=<script>alert(1)</script>", "Mozilla"); !m.Matched || m.RuleID != "OWASP-941100" {
		t.Fatalf("expected XSS hit, got %+v", m)
	}
	if m := EvaluateL7(cfg, "/../../etc/passwd", "", "Mozilla"); !m.Matched {
		t.Fatalf("expected path traversal hit, got %+v", m)
	}
	if m := EvaluateL7(cfg, "/.env", "", "Mozilla"); !m.Matched || m.RuleID != "OWASP-930130" {
		t.Fatalf("expected sensitive file hit, got %+v", m)
	}
	if m := EvaluateL7(cfg, "/home", "", "sqlmap/1.7"); !m.Matched || m.RuleID != "OWASP-913100" {
		t.Fatalf("expected bot hit, got %+v", m)
	}
	if m := EvaluateL7(cfg, "/api/v1/health", "ok=1", "Mozilla/5.0"); m.Matched {
		t.Fatalf("benign request must pass, got %+v", m)
	}
	rendered := RenderL7ServerDirectives(cfg, 403)
	if !strings.Contains(rendered, "sqlmap") || !strings.Contains(rendered, "location ~*") {
		t.Fatalf("unexpected L7 nginx directives:\n%s", rendered)
	}
}
