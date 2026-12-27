//go:build unix

package deploy

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"panel/internal/provider"
)

// RunRelease executes a full Git clone -> build -> atomic symlink switch -> restart -> healthcheck
// (with automatic rollback on failure) on Unix hosts.
func RunRelease(ctx context.Context, dataDir string, prov provider.OSProvider, p Project, appendLog func(string)) ReleaseResult {
	var logBuf strings.Builder
	emit := func(s string) {
		logBuf.WriteString(s)
		if appendLog != nil {
			appendLog(s)
		}
	}
	if err := ValidateProject(p); err != nil {
		emit("[ERROR] " + err.Error() + "\n")
		return ReleaseResult{Status: "failed", LogText: logBuf.String()}
	}
	if p.KeepReleases <= 0 {
		p.KeepReleases = 5
	}
	projDir := filepath.Join(dataDir, "deploys", p.Name)
	releasesDir := filepath.Join(projDir, "releases")
	currentLink := filepath.Join(projDir, "current")
	ts := time.Now().Format("20060102-150405")
	relDir := filepath.Join(releasesDir, ts)
	if err := os.MkdirAll(releasesDir, 0o755); err != nil {
		emit("[ERROR] mkdir releases: " + err.Error() + "\n")
		return ReleaseResult{Status: "failed", LogText: logBuf.String()}
	}

	// Build git environment (deploy key or askpass token, never logged).
	gitEnv := append([]string{}, os.Environ()...)
	if p.AuthType == "deploy_key" && p.DeployKeyPriv != "" {
		kf, err := os.CreateTemp("", "panel-deploy-key-*")
		if err != nil {
			emit("[ERROR] create temp key: " + err.Error() + "\n")
			return ReleaseResult{Status: "failed", LogText: logBuf.String()}
		}
		keyPath := kf.Name()
		_, _ = kf.WriteString(p.DeployKeyPriv)
		_ = kf.Close()
		_ = os.Chmod(keyPath, 0o600)
		defer os.Remove(keyPath)
		gitEnv = append(gitEnv, fmt.Sprintf("GIT_SSH_COMMAND=ssh -i %s -o StrictHostKeyChecking=accept-new -o IdentitiesOnly=yes", keyPath))
	} else if p.AuthType == "token" && p.Token != "" {
		af, err := os.CreateTemp("", "panel-git-askpass-*")
		if err == nil {
			askPath := af.Name()
			_, _ = af.WriteString("#!/bin/sh\necho \"$PANEL_GIT_TOKEN\"\n")
			_ = af.Close()
			_ = os.Chmod(askPath, 0o700)
			defer os.Remove(askPath)
			gitEnv = append(gitEnv, "GIT_ASKPASS="+askPath, "GIT_TERMINAL_PROMPT=0", "PANEL_GIT_TOKEN="+p.Token)
		}
	}

	emit(fmt.Sprintf("[deploy] cloning %s (%s) into %s ...\n", p.RepoURL, p.Branch, relDir))
	cloneCmd := exec.CommandContext(ctx, "git", "clone", "--depth", "1", "--branch", p.Branch, "--", p.RepoURL, relDir)
	cloneCmd.Env = gitEnv
	if out, err := cloneCmd.CombinedOutput(); err != nil {
		emit(string(out) + "\n[ERROR] git clone failed: " + err.Error() + "\n")
		_ = os.RemoveAll(relDir)
		return ReleaseResult{Status: "failed", ReleaseDir: relDir, LogText: logBuf.String()}
	}

	// Read commit metadata
	sha, msg := "", ""
	if b, err := exec.CommandContext(ctx, "git", "-C", relDir, "rev-parse", "--short", "HEAD").Output(); err == nil {
		sha = strings.TrimSpace(string(b))
	}
	if b, err := exec.CommandContext(ctx, "git", "-C", relDir, "log", "-1", "--pretty=%s").Output(); err == nil {
		msg = strings.TrimSpace(string(b))
	}
	emit(fmt.Sprintf("[deploy] commit %s %s\n", sha, msg))

	workDir := relDir
	if rd := strings.TrimSpace(p.RootDir); rd != "" {
		workDir = filepath.Join(relDir, rd)
	}
	if p.EnvText != "" {
		_ = os.WriteFile(filepath.Join(workDir, ".env"), []byte(p.EnvText), 0o600)
	}

	// Prepend managed runtime bin directory onto PATH if configured.
	pathEnv := os.Getenv("PATH")
	if p.Runtime != "static" && p.RuntimeVersion != "" {
		rtBin := filepath.Join(dataDir, "runtimes", p.Runtime, p.RuntimeVersion, "bin")
		if _, err := os.Stat(rtBin); err == nil {
			pathEnv = rtBin + ":" + pathEnv
		}
	}
	runStep := func(label, command string) error {
		command = strings.TrimSpace(command)
		if command == "" {
			return nil
		}
		emit(fmt.Sprintf("[deploy] %s: %s\n", label, command))
		c := exec.CommandContext(ctx, "bash", "-lc", command)
		c.Dir = workDir
		c.Env = append(os.Environ(), "PATH="+pathEnv)
		out, err := c.CombinedOutput()
		if len(out) > 0 {
			emit(string(out) + "\n")
		}
		return err
	}
	if err := runStep("install", p.InstallCmd); err != nil {
		emit("[ERROR] install failed: " + err.Error() + "\n")
		return ReleaseResult{CommitSHA: sha, CommitMsg: msg, ReleaseDir: relDir, Status: "failed", LogText: logBuf.String()}
	}
	if err := runStep("build", p.BuildCmd); err != nil {
		emit("[ERROR] build failed: " + err.Error() + "\n")
		return ReleaseResult{CommitSHA: sha, CommitMsg: msg, ReleaseDir: relDir, Status: "failed", LogText: logBuf.String()}
	}

	prevTarget, _ := os.Readlink(currentLink)
	if err := atomicSymlink(relDir, currentLink); err != nil {
		emit("[ERROR] switch symlink: " + err.Error() + "\n")
		return ReleaseResult{CommitSHA: sha, CommitMsg: msg, ReleaseDir: relDir, Status: "failed", LogText: logBuf.String()}
	}
	emit("[deploy] switched current -> " + relDir + "\n")

	if p.Runtime == "dockerfile" || p.Runtime == "compose" {
		if p.Runtime == "dockerfile" {
			df := strings.TrimSpace(p.DockerfilePath)
			if df == "" {
				df = "Dockerfile"
			}
			tag := fmt.Sprintf("panel-deploy-%s:%s", p.Name, sha)
			if sha == "" {
				tag = fmt.Sprintf("panel-deploy-%s:latest", p.Name)
			}
			cname := "panel-deploy-" + p.Name
			prevImg := ""
			if b, ierr := exec.CommandContext(ctx, "docker", "inspect", "-f", "{{.Config.Image}}", cname).Output(); ierr == nil {
				prevImg = strings.TrimSpace(string(b))
			}
			emit(fmt.Sprintf("[deploy] docker build -f %s -t %s .\n", df, tag))
			bc := exec.CommandContext(ctx, "docker", "build", "-f", df, "-t", tag, ".")
			bc.Dir = workDir
			if out, err := bc.CombinedOutput(); err != nil {
				emit(string(out) + "\n[ERROR] docker build failed: " + err.Error() + "\n")
				return ReleaseResult{CommitSHA: sha, CommitMsg: msg, ReleaseDir: relDir, Status: "failed", LogText: logBuf.String()}
			} else if len(out) > 0 {
				emit(string(out) + "\n")
			}
			_ = exec.CommandContext(ctx, "docker", "rm", "-f", cname).Run()
			runArgs := []string{"run", "-d", "--name", cname, "--restart", "unless-stopped"}
			if p.ListenPort > 0 {
				runArgs = append(runArgs, "-p", fmt.Sprintf("%d:%d", p.ListenPort, p.ListenPort))
			}
			if p.EnvText != "" {
				runArgs = append(runArgs, "--env-file", filepath.Join(workDir, ".env"))
			}
			runArgs = append(runArgs, tag)
			if out, err := exec.CommandContext(ctx, "docker", runArgs...).CombinedOutput(); err != nil {
				emit(string(out) + "\n[ERROR] docker run failed: " + err.Error() + "\n")
				return ReleaseResult{CommitSHA: sha, CommitMsg: msg, ReleaseDir: relDir, Status: "failed", LogText: logBuf.String()}
			}
			if p.ListenPort > 0 && strings.TrimSpace(p.HealthPath) != "" && !waitHealth(ctx, p.ListenPort, p.HealthPath, 25*time.Second) {
				emit("[ERROR] dockerfile health check failed — rolling back\n")
				_ = exec.CommandContext(ctx, "docker", "rm", "-f", cname).Run()
				if prevImg != "" {
					rbArgs := []string{"run", "-d", "--name", cname, "--restart", "unless-stopped"}
					if p.ListenPort > 0 {
						rbArgs = append(rbArgs, "-p", fmt.Sprintf("%d:%d", p.ListenPort, p.ListenPort))
					}
					rbArgs = append(rbArgs, prevImg)
					_ = exec.CommandContext(ctx, "docker", rbArgs...).Run()
				}
				return ReleaseResult{CommitSHA: sha, CommitMsg: msg, ReleaseDir: relDir, Status: "rolled_back", LogText: logBuf.String()}
			}
		} else {
			cf := strings.TrimSpace(p.ComposeFile)
			if cf == "" {
				cf = "docker-compose.yml"
			}
			emit(fmt.Sprintf("[deploy] docker compose -f %s up -d --build --remove-orphans\n", cf))
			cc := exec.CommandContext(ctx, "docker", "compose", "-f", cf, "up", "-d", "--build", "--remove-orphans")
			cc.Dir = workDir
			if out, err := cc.CombinedOutput(); err != nil {
				emit(string(out) + "\n[ERROR] docker compose up failed: " + err.Error() + "\n")
				return ReleaseResult{CommitSHA: sha, CommitMsg: msg, ReleaseDir: relDir, Status: "failed", LogText: logBuf.String()}
			} else if len(out) > 0 {
				emit(string(out) + "\n")
			}
			if p.ListenPort > 0 && strings.TrimSpace(p.HealthPath) != "" && !waitHealth(ctx, p.ListenPort, p.HealthPath, 25*time.Second) {
				emit("[ERROR] compose health check failed — rolling back\n")
				if prevTarget != "" {
					_ = atomicSymlink(prevTarget, currentLink)
					rb := exec.CommandContext(ctx, "docker", "compose", "-f", cf, "up", "-d")
					rb.Dir = prevTarget
					_ = rb.Run()
				}
				return ReleaseResult{CommitSHA: sha, CommitMsg: msg, ReleaseDir: relDir, Status: "rolled_back", LogText: logBuf.String()}
			}
		}
		pruneReleases(releasesDir, p.KeepReleases)
		emit("[deploy] release completed\n")
		return ReleaseResult{CommitSHA: sha, CommitMsg: msg, ReleaseDir: relDir, Status: "success", LogText: logBuf.String()}
	}

	if p.Runtime != "static" && strings.TrimSpace(p.StartCmd) != "" {
		unitName := "panel-app-" + p.Name
		svcDir := currentLink
		if rd := strings.TrimSpace(p.RootDir); rd != "" {
			svcDir = filepath.Join(currentLink, rd)
		}
		if prov != nil {
			if err := prov.CreateCustomService(unitName, svcDir, "/bin/bash -lc "+shQuote(p.StartCmd), "root"); err != nil {
				emit("[WARN] create service: " + err.Error() + "\n")
			}
		}
		_ = exec.CommandContext(ctx, "systemctl", "restart", unitName).Run()
		if p.ListenPort > 0 && strings.TrimSpace(p.HealthPath) != "" {
			if !waitHealth(ctx, p.ListenPort, p.HealthPath, 20*time.Second) {
				emit("[ERROR] health check failed — rolling back\n")
				if prevTarget != "" {
					_ = atomicSymlink(prevTarget, currentLink)
					_ = exec.CommandContext(ctx, "systemctl", "restart", unitName).Run()
				}
				return ReleaseResult{CommitSHA: sha, CommitMsg: msg, ReleaseDir: relDir, Status: "rolled_back", LogText: logBuf.String()}
			}
			emit("[deploy] health check passed\n")
		}
	}

	pruneReleases(releasesDir, p.KeepReleases)
	emit("[deploy] release completed\n")
	return ReleaseResult{CommitSHA: sha, CommitMsg: msg, ReleaseDir: relDir, Status: "success", LogText: logBuf.String()}
}

// RollbackTo switches the current symlink to targetDir and restarts the managed systemd unit.
func RollbackTo(ctx context.Context, dataDir string, p Project, targetDir string, appendLog func(string)) error {
	projDir := filepath.Join(dataDir, "deploys", p.Name)
	currentLink := filepath.Join(projDir, "current")
	if err := atomicSymlink(targetDir, currentLink); err != nil {
		return err
	}
	if appendLog != nil {
		appendLog("[rollback] switched current -> " + targetDir + "\n")
	}
	if p.Runtime != "static" {
		unitName := "panel-app-" + p.Name
		if out, err := exec.CommandContext(ctx, "systemctl", "restart", unitName).CombinedOutput(); err != nil {
			if appendLog != nil {
				appendLog(string(out) + "\n")
			}
			return err
		}
	}
	return nil
}

func atomicSymlink(target, link string) error {
	tmp := link + ".tmp"
	_ = os.Remove(tmp)
	if err := os.Symlink(target, tmp); err != nil {
		return err
	}
	return os.Rename(tmp, link)
}

func waitHealth(ctx context.Context, port int, path string, timeout time.Duration) bool {
	u := fmt.Sprintf("http://127.0.0.1:%d%s", port, path)
	cl := &http.Client{Timeout: 3 * time.Second}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return false
		}
		resp, err := cl.Get(u)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 400 {
				return true
			}
		}
		time.Sleep(time.Second)
	}
	return false
}

func pruneReleases(releasesDir string, keep int) {
	entries, err := os.ReadDir(releasesDir)
	if err != nil || len(entries) <= keep {
		return
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for i := 0; i < len(names)-keep; i++ {
		_ = os.RemoveAll(filepath.Join(releasesDir, names[i]))
	}
}

func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}
