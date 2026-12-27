package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenAPICoversNewV13Routes(t *testing.T) {
	yamlBytes, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "openapi.yaml"))
	if err != nil {
		t.Fatalf("read docs/openapi.yaml: %v", err)
	}
	txt := string(yamlBytes)
	for _, p := range []string{
		"/api/v1/backups/{id}/verify:",
		"/api/v1/backups/incremental/repos:",
		"/api/v1/backups/dr/config:",
		"/api/v1/automation/rules:",
		"/api/v1/monitors/domains:",
		"/api/v1/streams:",
		"/api/v1/network/mesh/status:",
		"/api/v1/auth/sso/providers:",
		"/api/v1/settings/sso/providers:",
		"/api/v1/audits/export:",
		"/api/v1/ai/playbooks:",
		"/api/v1/mcp:",
		"/api/v1/iac/export:",
		"/api/v1/mobile/push-tokens:",
		"/api/v1/system/openapi.yaml:",
		"/api/v1/ai/chat/tools:",
	} {
		if !strings.Contains(txt, p) {
			t.Errorf("docs/openapi.yaml missing path %s", p)
		}
	}
}
