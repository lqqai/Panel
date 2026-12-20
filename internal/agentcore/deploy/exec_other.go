//go:build !unix

package deploy

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"panel/internal/provider"
)

// RunRelease provides a deterministic local simulation on non-Unix dev hosts (e.g. Windows).
func RunRelease(ctx context.Context, dataDir string, prov provider.OSProvider, p Project, appendLog func(string)) ReleaseResult {
	emit := func(s string) {
		if appendLog != nil {
			appendLog(s)
		}
	}
	if err := ValidateProject(p); err != nil {
		emit("[ERROR] " + err.Error() + "\n")
		return ReleaseResult{Status: "failed", LogText: "[ERROR] " + err.Error() + "\n"}
	}
	relDir := filepath.Join(dataDir, "deploys", p.Name, "releases", time.Now().Format("20060102-150405"))
	_ = os.MkdirAll(relDir, 0o755)
	msg := fmt.Sprintf("[win-mock] validated %s (%s @ %s), runtime=%s\n[win-mock] simulated release at %s\n", p.Name, p.RepoURL, p.Branch, p.Runtime, relDir)
	emit(msg)
	return ReleaseResult{CommitSHA: "mock000", CommitMsg: "simulated release", ReleaseDir: relDir, Status: "success", LogText: msg}
}

// RollbackTo is a no-op simulation on non-Unix hosts.
func RollbackTo(ctx context.Context, dataDir string, p Project, targetDir string, appendLog func(string)) error {
	if appendLog != nil {
		appendLog("[win-mock] rolled back to " + targetDir + "\n")
	}
	return nil
}
