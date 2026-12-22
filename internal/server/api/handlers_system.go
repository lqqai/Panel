package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"panel/internal/auth"
	"panel/internal/server/proxyhttp"
	"panel/internal/vault"
	"panel/internal/version"
)

func (s *Server) updateTargetMode() string {
	if s != nil && s.isAgentMode {
		return "agent"
	}
	return "server"
}

func (s *Server) updateDefaultBinPath() string {
	target := s.updateTargetMode()
	fallback := "/opt/panel/panel-" + target
	exe, err := os.Executable()
	if err != nil || strings.TrimSpace(exe) == "" {
		return fallback
	}
	if resolved, rerr := filepath.EvalSymlinks(exe); rerr == nil && resolved != "" {
		exe = resolved
	}
	exe = strings.TrimSuffix(exe, " (deleted)")
	base := filepath.Base(exe)
	if strings.HasSuffix(base, ".test") || strings.Contains(exe, string(filepath.Separator)+"go-build") {
		return fallback
	}
	if strings.HasPrefix(base, "panel-"+target) {
		return exe
	}
	return fallback
}

func parseSystemdServiceFromCgroup(raw string) string {
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.Contains(line, "docker") || strings.Contains(line, "containerd") || strings.Contains(line, "kubepods") {
			continue
		}
		idx := strings.LastIndex(line, "/")
		if idx < 0 || idx+1 >= len(line) {
			continue
		}
		unit := strings.TrimSpace(line[idx+1:])
		if !strings.HasSuffix(unit, ".service") {
			continue
		}
		if strings.HasPrefix(unit, "user@") ||
			strings.HasPrefix(unit, "panel-update-") ||
			strings.HasPrefix(unit, "panel-restart-") ||
			strings.HasPrefix(unit, "panel-uninstall-") {
			continue
		}
		svc := strings.TrimSuffix(unit, ".service")
		// Safety allowlist: only ever auto-detect a Panel service itself, never an unrelated
		// daemon (such as GitHub Actions' hosted-compute-agent.service or sshd.service).
		if svc != "" && reSafeServiceName.MatchString(svc) && strings.Contains(strings.ToLower(svc), "panel") {
			return svc
		}
	}
	return ""
}

func detectSelfServiceName(isAgent bool) string {
	fallback := "panel-server"
	if isAgent {
		fallback = "panel-agent"
	}
	if exe, err := os.Executable(); err == nil {
		base := filepath.Base(exe)
		if strings.HasSuffix(base, ".test") || strings.Contains(exe, string(filepath.Separator)+"go-build") {
			return fallback
		}
	}
	if runtime.GOOS == "linux" {
		if b, err := os.ReadFile("/proc/self/cgroup"); err == nil {
			if svc := parseSystemdServiceFromCgroup(string(b)); svc != "" {
				return svc
			}
		}
	}
	return fallback
}

func detectAppContainer(hasSystemdDir, hasDockerEnv, hasContainerEnv bool, pid int, proc1Cgroup string) bool {
	if hasSystemdDir {
		return false
	}
	if hasDockerEnv || hasContainerEnv || pid == 1 {
		return true
	}
	cg := strings.ToLower(proc1Cgroup)
	return strings.Contains(cg, "docker") || strings.Contains(cg, "containerd") || strings.Contains(cg, "kubepods")
}

func isAppContainer() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	_, errSD := os.Stat("/run/systemd/system")
	hasSystemdDir := errSD == nil
	_, errDocker := os.Stat("/.dockerenv")
	hasDockerEnv := errDocker == nil
	_, errContainer := os.Stat("/run/.containerenv")
	hasContainerEnv := errContainer == nil
	cgBytes, _ := os.ReadFile("/proc/1/cgroup")
	return detectAppContainer(hasSystemdDir, hasDockerEnv, hasContainerEnv, os.Getpid(), string(cgBytes))
}

func validateLinuxELFArch(raw []byte, goarch string) error {
	if len(raw) < 20 {
		return fmt.Errorf("uploaded file is too short to be a valid Linux ELF binary")
	}
	if raw[0] != 0x7f || raw[1] != 'E' || raw[2] != 'L' || raw[3] != 'F' {
		return fmt.Errorf("uploaded file is not a valid Linux ELF binary")
	}
	eMachine := binary.LittleEndian.Uint16(raw[18:20])
	switch goarch {
	case "amd64":
		if eMachine != 0x003e {
			return fmt.Errorf("ELF architecture mismatch (e_machine=0x%04x, expected 0x003e for amd64)", eMachine)
		}
	case "arm64":
		if eMachine != 0x00b7 {
			return fmt.Errorf("ELF architecture mismatch (e_machine=0x%04x, expected 0x00b7 for arm64)", eMachine)
		}
	}
	return nil
}

type cachedVersionCheck struct {
	Repo          string
	LatestVersion string
	ReleaseURL    string
	ReleaseNotes  string
	PublishedAt   string
	CheckedAt     time.Time
	HasUpdate     bool
	NotifiedKey   string
}

func computeHasUpdate(currentVer, buildTime, latestTag, publishedAt string) bool {
	lt := strings.TrimSpace(latestTag)
	cv := strings.TrimSpace(currentVer)
	if lt == "" {
		return false
	}
	if lt != cv {
		return true
	}
	// Same tag rebuilt/replaced in-place: compare published_at against buildTime (+5m buffer).
	bt, errB := time.Parse(time.RFC3339, strings.TrimSpace(buildTime))
	pa, errP := time.Parse(time.RFC3339, strings.TrimSpace(publishedAt))
	if errB == nil && errP == nil && pa.After(bt.Add(5*time.Minute)) {
		return true
	}
	return false
}

func (s *Server) checkLatestVersion(ctx context.Context, force bool) cachedVersionCheck {
	repo := strings.TrimSpace(s.st.GetSetting("update_repo"))
	if repo == "" {
		repo = version.DefaultRepo
	}
	s.verCheckMu.RLock()
	cur := s.verCache
	s.verCheckMu.RUnlock()
	if !force && cur.Repo == repo && !cur.CheckedAt.IsZero() && time.Since(cur.CheckedAt) < 15*time.Minute {
		cur.HasUpdate = computeHasUpdate(version.Version, version.BuildTime, cur.LatestVersion, cur.PublishedAt)
		return cur
	}
	if !reUpdateRepo.MatchString(repo) {
		return cur
	}
	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return cur
	}
	req.Header.Set("User-Agent", "Panel/"+version.Version)
	res, err := proxyhttp.Client(s.st, 10*time.Second).Do(req)
	if err != nil {
		return cur
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return cur
	}
	var rel struct {
		TagName     string `json:"tag_name"`
		HTMLURL     string `json:"html_url"`
		Body        string `json:"body"`
		PublishedAt string `json:"published_at"`
	}
	if json.NewDecoder(res.Body).Decode(&rel) != nil || strings.TrimSpace(rel.TagName) == "" {
		return cur
	}
	notes := strings.TrimSpace(rel.Body)
	if utf8.RuneCountInString(notes) > 1200 {
		rs := []rune(notes)
		notes = string(rs[:1200]) + "..."
	}
	next := cachedVersionCheck{
		Repo:          repo,
		LatestVersion: strings.TrimSpace(rel.TagName),
		ReleaseURL:    strings.TrimSpace(rel.HTMLURL),
		ReleaseNotes:  notes,
		PublishedAt:   strings.TrimSpace(rel.PublishedAt),
		CheckedAt:     time.Now(),
		HasUpdate:     computeHasUpdate(version.Version, version.BuildTime, rel.TagName, rel.PublishedAt),
		NotifiedKey:   cur.NotifiedKey,
	}
	s.verCheckMu.Lock()
	s.verCache = next
	s.verCheckMu.Unlock()
	return next
}

func (s *Server) startVersionCheckScheduler() {
	if s.isAgentMode {
		return
	}
	go func() {
		select {
		case <-s.pruneStop:
			return
		case <-time.After(20 * time.Second):
		}
		runOnce := func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			res := s.checkLatestVersion(ctx, true)
			if !res.HasUpdate || res.LatestVersion == "" {
				return
			}
			key := res.LatestVersion + "|" + res.PublishedAt
			s.verCheckMu.Lock()
			already := s.verCache.NotifiedKey == key
			if !already {
				s.verCache.NotifiedKey = key
			}
			s.verCheckMu.Unlock()
			if !already {
				title := "[Panel 更新] 发现新版本 " + res.LatestVersion
				msg := fmt.Sprintf("当前版本：%s\n最新版本：%s\n发布地址：%s", version.Version, res.LatestVersion, res.ReleaseURL)
				if s.notifySvc != nil {
					s.notifySvc.Broadcast("alert", title, msg)
				}
				s.st.WriteAudit("system", "version-check", "operation", "local", "system", "update_available", res.LatestVersion, "127.0.0.1", "auto-check", 200, 0, "")
			}
		}
		runOnce()
		ticker := time.NewTicker(30 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-s.pruneStop:
				return
			case <-ticker.C:
				runOnce()
			}
		}
	}()
}

func (s *Server) handleSystemVersion(w http.ResponseWriter, r *http.Request) {
	repo := strings.TrimSpace(s.st.GetSetting("update_repo"))
	if repo == "" {
		repo = version.DefaultRepo
	}
	dlURL := strings.TrimSpace(s.st.GetSetting("update_url"))
	tlsEn, tlsSelf, tlsFP := s.tlsInfo()
	mode := s.updateTargetMode()
	resp := map[string]any{
		"version":         version.Version,
		"commit":          version.ShortCommit(),
		"build_time":      version.BuildTime,
		"os":              runtime.GOOS,
		"arch":            runtime.GOARCH,
		"mode":            mode,
		"is_agent":        s.isAgentMode,
		"service_name":    detectSelfServiceName(s.isAgentMode),
		"in_container":    isAppContainer(),
		"update_repo":     repo,
		"update_url":      dlURL,
		"tls_enabled":     tlsEn,
		"tls_self_signed": tlsSelf,
		"tls_fingerprint": tlsFP,
	}
	var chk cachedVersionCheck
	if r.URL.Query().Get("check") == "1" {
		chk = s.checkLatestVersion(r.Context(), true)
	} else {
		s.verCheckMu.RLock()
		chk = s.verCache
		s.verCheckMu.RUnlock()
		if chk.LatestVersion != "" {
			chk.HasUpdate = computeHasUpdate(version.Version, version.BuildTime, chk.LatestVersion, chk.PublishedAt)
		}
	}
	if chk.LatestVersion != "" {
		resp["latest_version"] = chk.LatestVersion
		resp["release_url"] = chk.ReleaseURL
		resp["release_notes"] = chk.ReleaseNotes
		resp["published_at"] = chk.PublishedAt
		resp["has_update"] = chk.HasUpdate
		if !chk.CheckedAt.IsZero() {
			resp["checked_at"] = chk.CheckedAt.Unix()
		}
	}
	auth.WriteJSON(w, 200, 0, resp, "ok")
}

func runDetachedUnit(unitPrefix, shellCmd string) error {
	if _, err := os.Stat("/run/systemd/system"); err == nil {
		if _, lerr := exec.LookPath("systemd-run"); lerr == nil {
			unit := fmt.Sprintf("%s-%d-%s", unitPrefix, time.Now().Unix(), vault.RandomHex(3))
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if cmdErr := exec.CommandContext(ctx, "systemd-run", "--unit="+unit, "--collect", "/bin/sh", "-c", shellCmd).Run(); cmdErr == nil {
				return nil
			}
		}
	}
	return exec.Command("setsid", "/bin/sh", "-c", shellCmd+" >/tmp/panel-lifecycle.log 2>&1 </dev/null &").Start()
}

var (
	reUpdateRepo      = regexp.MustCompile(`^[a-zA-Z0-9._-]+/[a-zA-Z0-9._-]+$`)
	reSafeServiceName = regexp.MustCompile(`^[a-zA-Z0-9._@-]+$`)
)

const (
	updateLogMaxBytes   = 64 * 1024
	updateStaleDuration = 600 // 10 minutes
)

type systemUpdateState struct {
	ID         string `json:"id"`
	Mode       string `json:"mode"`
	Status     string `json:"status"`
	Target     string `json:"target"`
	StartedAt  int64  `json:"started_at"`
	FinishedAt int64  `json:"finished_at"`
}

func (s *Server) updateStatePath() string {
	return filepath.Join(s.st.DataDir, "panel-update.state")
}

func (s *Server) updateLogPath() string {
	return filepath.Join(s.st.DataDir, "panel-update.log")
}

func (s *Server) updateRunnerPath() string {
	return filepath.Join(s.st.DataDir, "panel-update-runner.sh")
}

func writeFileAtomic0600(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Server) writeUpdateState(st systemUpdateState) error {
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return writeFileAtomic0600(s.updateStatePath(), b, 0o600)
}

func (s *Server) readUpdateState() (systemUpdateState, bool) {
	var st systemUpdateState
	b, err := os.ReadFile(s.updateStatePath())
	if err != nil {
		return st, false
	}
	if err := json.Unmarshal(b, &st); err != nil || st.Status == "" {
		return st, false
	}
	return st, true
}

func (s *Server) writeUpdateLog(text string) {
	_ = os.MkdirAll(s.st.DataDir, 0o700)
	_ = os.WriteFile(s.updateLogPath(), []byte(text), 0o600)
}

func (s *Server) appendUpdateLog(line string) {
	_ = os.MkdirAll(s.st.DataDir, 0o700)
	f, err := os.OpenFile(s.updateLogPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line)
}

func normalizeUpdateLogCR(raw string) string {
	if raw == "" {
		return ""
	}
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(raw, "\n")
	for i, line := range lines {
		if idx := strings.LastIndexByte(line, '\r'); idx >= 0 {
			lines[i] = line[idx+1:]
		}
	}
	out := strings.Join(lines, "\n")
	if len(out) > updateLogMaxBytes {
		start := len(out) - updateLogMaxBytes
		for start < len(out) && !utf8.RuneStart(out[start]) {
			start++
		}
		out = "...[truncated earlier logs]...\n" + out[start:]
	}
	return out
}

func inferUpdateProgress(status, logText string) (int, string) {
	switch status {
	case "idle":
		return 0, ""
	case "done":
		return 100, "更新完成"
	case "failed":
		if strings.Contains(logText, "Rolling back") {
			return 100, "更新失败，已自动回滚"
		}
		return 100, "更新失败"
	case "running":
		switch {
		case strings.Contains(logText, "Updated successfully") || strings.Contains(logText, "restarted successfully"):
			return 96, "正在完成收尾..."
		case strings.Contains(logText, "Syncing panel-agent") || strings.Contains(logText, "Syncing update helper"):
			return 88, "正在同步 Agent 与辅助脚本..."
		case strings.Contains(logText, "Starting updated") || strings.Contains(logText, "health check") || strings.Contains(logText, "restarting"):
			return 78, "正在重启服务并进行健康检查..."
		case strings.Contains(logText, "Stopping ") || strings.Contains(logText, "backing up database") || strings.Contains(logText, "Backed up panel.db"):
			return 62, "正在备份数据库并替换程序..."
		case strings.Contains(logText, "Verifying SHA-256") || strings.Contains(logText, "verified ELF"):
			return 48, "正在校验 SHA-256 与二进制格式..."
		case strings.Contains(logText, "Downloading update"):
			return 28, "正在下载最新二进制包..."
		default:
			return 12, "正在初始化更新任务..."
		}
	default:
		return 0, ""
	}
}

func renderUpdateStateJSONTemplate(st systemUpdateState, finalStatus string) string {
	tmp := st
	tmp.Status = finalStatus
	tmp.FinishedAt = -999999999
	b, _ := json.Marshal(tmp)
	return strings.Replace(string(b), "-999999999", "__FIN__", 1)
}

func shellQuoteSingle(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func (s *Server) buildOnlineUpdateRunnerScript(st systemUpdateState, uRepo, flagArg string) string {
	target := s.updateTargetMode()
	svcName := detectSelfServiceName(s.isAgentMode)
	binPath := s.updateDefaultBinPath()
	webPort := s.effectiveWebPort()
	apiPort := s.effectiveAPIPort()
	allowHTTP := strings.TrimSpace(os.Getenv("PANEL_ALLOW_HTTP"))
	doneJSON := renderUpdateStateJSONTemplate(st, "done")
	failedJSON := renderUpdateStateJSONTemplate(st, "failed")

	var envLines strings.Builder
	fmt.Fprintf(&envLines, "export PANEL_TARGET=%s\n", shellQuoteSingle(target))
	fmt.Fprintf(&envLines, "export PANEL_SERVICE_NAME=%s\n", shellQuoteSingle(svcName))
	fmt.Fprintf(&envLines, "export PANEL_DATA_DIR=%s\n", shellQuoteSingle(s.st.DataDir))
	fmt.Fprintf(&envLines, "export PANEL_WEB_PORT=%s\n", shellQuoteSingle(webPort))
	if !s.isAgentMode {
		fmt.Fprintf(&envLines, "export PANEL_API_PORT=%s\n", shellQuoteSingle(apiPort))
	}
	if allowHTTP != "" {
		fmt.Fprintf(&envLines, "export PANEL_ALLOW_HTTP=%s\n", shellQuoteSingle(allowHTTP))
	}
	fmt.Fprintf(&envLines, "export PANEL_BIN_PATH=%s\n", shellQuoteSingle(binPath))
	fmt.Fprintf(&envLines, "export PANEL_PID=%s\n", shellQuoteSingle(strconv.Itoa(os.Getpid())))

	return fmt.Sprintf(`#!/usr/bin/env bash
set -o pipefail
LOG_FILE=%s
STATE_FILE=%s
DONE_TMPL=%s
FAIL_TMPL=%s
exec >>"$LOG_FILE" 2>&1
umask 077
%swrite_state() {
  local tmpl="$1"
  local fin
  fin="$(date +%%s)"
  printf '%%s\n' "${tmpl/__FIN__/$fin}" > "${STATE_FILE}.tmp" && mv -f "${STATE_FILE}.tmp" "$STATE_FILE"
}
sleep 1
TMP_SCRIPT=""
if [ -x /opt/panel/update.sh ] && grep -q 'PANEL_TARGET' /opt/panel/update.sh 2>/dev/null; then
  bash /opt/panel/update.sh %s
  rc=$?
else
  TMP_SCRIPT="$(mktemp)"
  if curl -fsSL --connect-timeout 15 --max-time 60 https://raw.githubusercontent.com/%s/main/scripts/update.sh -o "$TMP_SCRIPT"; then
    bash "$TMP_SCRIPT" %s
    rc=$?
  elif [ "$PANEL_TARGET" = "server" ] && [ -x /opt/panel/update.sh ]; then
    echo "[Panel] Failed to fetch latest update.sh; falling back to local /opt/panel/update.sh"
    bash /opt/panel/update.sh %s
    rc=$?
  else
    echo "[Panel] ERROR: Failed to download update.sh from %s"
    rc=1
  fi
  [ -n "$TMP_SCRIPT" ] && rm -f "$TMP_SCRIPT"
fi
if [ "$rc" -eq 0 ]; then
  write_state "$DONE_TMPL"
else
  echo "[Panel] Update exited with status ${rc}"
  write_state "$FAIL_TMPL"
fi
exit "$rc"
`,
		shellQuoteSingle(s.updateLogPath()),
		shellQuoteSingle(s.updateStatePath()),
		shellQuoteSingle(doneJSON),
		shellQuoteSingle(failedJSON),
		envLines.String(),
		flagArg,
		uRepo,
		flagArg,
		flagArg,
		uRepo,
	)
}

func (s *Server) buildOfflineUpdateRunnerScript(st systemUpdateState, binPath, bakPath, svcName string) string {
	target := s.updateTargetMode()
	webPort := s.effectiveWebPort()
	apiPort := s.effectiveAPIPort()
	allowHTTP := strings.TrimSpace(os.Getenv("PANEL_ALLOW_HTTP"))
	doneJSON := renderUpdateStateJSONTemplate(st, "done")
	failedJSON := renderUpdateStateJSONTemplate(st, "failed")

	verCmd := `/usr/local/bin/panel version 2>/dev/null || echo ok`
	if s.isAgentMode {
		verCmd = `"$BIN_PATH" --version 2>/dev/null || echo ok`
	}

	return fmt.Sprintf(`#!/usr/bin/env bash
set -o pipefail
LOG_FILE=%s
STATE_FILE=%s
DONE_TMPL=%s
FAIL_TMPL=%s
TARGET=%s
SERVICE_NAME=%s
BIN_PATH=%s
BAK_PATH=%s
DATA_DIR=%s
WEB_PORT=%s
API_PORT=%s
ALLOW_HTTP=%s
OLD_PID=%s
exec >>"$LOG_FILE" 2>&1
umask 077
write_state() {
  local tmpl="$1"
  local fin
  fin="$(date +%%s)"
  printf '%%s\n' "${tmpl/__FIN__/$fin}" > "${STATE_FILE}.tmp" && mv -f "${STATE_FILE}.tmp" "$STATE_FILE"
}
fail_and_rollback() {
  echo "[Panel] Health check failed after restart! Rolling back to previous binary..."
  if [ "$INIT_SYS" = "systemd" ]; then
    systemctl stop "$SERVICE_NAME" 2>/dev/null || true
  elif [ "$INIT_SYS" = "openrc" ]; then
    rc-service "$SERVICE_NAME" stop 2>/dev/null || true
  fi
  if [ -f "$BAK_PATH" ]; then
    mv -f "$BAK_PATH" "$BIN_PATH"
    chmod 0755 "$BIN_PATH"
  fi
  if [ "$NEED_CREATE_UNIT" -eq 1 ] && [ "$START_OK" -ne 1 ]; then
    rm -f "$UNIT_FILE"
    systemctl daemon-reload 2>/dev/null || true
  else
    if [ "$INIT_SYS" = "systemd" ]; then
      systemctl start "$SERVICE_NAME" 2>/dev/null || true
    elif [ "$INIT_SYS" = "openrc" ]; then
      rc-service "$SERVICE_NAME" start 2>/dev/null || true
    fi
  fi
  write_state "$FAIL_TMPL"
  exit 1
}
sleep 1
INIT_SYS="none"
if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
  INIT_SYS="systemd"
elif command -v rc-service >/dev/null 2>&1; then
  INIT_SYS="openrc"
fi
UNIT_FILE="/etc/systemd/system/${SERVICE_NAME}.service"
NEED_CREATE_UNIT=0
START_OK=1
echo "[Panel] Starting updated ${SERVICE_NAME} & running health check..."
if [ "$INIT_SYS" = "systemd" ]; then
  state="$(systemctl show -p LoadState --value "${SERVICE_NAME}.service" 2>/dev/null || true)"
  if [ -z "$state" ] || [ "$state" = "not-found" ]; then
    if [ -f "$UNIT_FILE" ] || [ -f "/lib/systemd/system/${SERVICE_NAME}.service" ] || [ -f "/usr/lib/systemd/system/${SERVICE_NAME}.service" ]; then
      systemctl daemon-reload >/dev/null 2>&1 || true
      state="$(systemctl show -p LoadState --value "${SERVICE_NAME}.service" 2>/dev/null || true)"
    fi
  fi
  if [ -z "$state" ] || [ "$state" = "not-found" ]; then
    if [ "$TARGET" = "server" ]; then
      NEED_CREATE_UNIT=1
      echo "[Panel] Unit ${SERVICE_NAME}.service not found; creating ${UNIT_FILE}..."
      if [ -n "$OLD_PID" ] && kill -0 "$OLD_PID" 2>/dev/null; then
        kill -TERM "$OLD_PID" 2>/dev/null || true
        for _ in $(seq 1 10); do
          kill -0 "$OLD_PID" 2>/dev/null || break
          sleep 1
        done
        kill -0 "$OLD_PID" 2>/dev/null && kill -KILL "$OLD_PID" 2>/dev/null || true
      fi
      WORK_DIR="$(dirname "$BIN_PATH")"
      ALLOW_HTTP_LINE=""
      if [ -n "$ALLOW_HTTP" ]; then
        ALLOW_HTTP_LINE="Environment=PANEL_ALLOW_HTTP=${ALLOW_HTTP}"
      fi
      cat >"$UNIT_FILE" <<EOF
[Unit]
Description=Panel Minimalist Server Ops Master
After=network-online.target docker.service
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=${WORK_DIR}
Environment=HOME=/root
Environment=PANEL_DATA_DIR=${DATA_DIR}
Environment=PANEL_WEB_PORT=${WEB_PORT}
Environment=PANEL_API_PORT=${API_PORT}
${ALLOW_HTTP_LINE}
ExecStart=${BIN_PATH}
Restart=always
RestartSec=3
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
EOF
      chmod 0644 "$UNIT_FILE"
      systemctl daemon-reload
      systemctl enable "$SERVICE_NAME" >/dev/null 2>&1 || true
      if ! systemctl start "$SERVICE_NAME"; then
        START_OK=0
      fi
    else
      echo "[Panel] ERROR: Unit ${SERVICE_NAME}.service not found."
      fail_and_rollback
    fi
  else
    if ! systemctl restart "$SERVICE_NAME"; then
      START_OK=0
    fi
  fi
elif [ "$INIT_SYS" = "openrc" ]; then
  if [ ! -x "/etc/init.d/${SERVICE_NAME}" ]; then
    echo "[Panel] ERROR: OpenRC service /etc/init.d/${SERVICE_NAME} not found."
    START_OK=0
  elif ! rc-service "$SERVICE_NAME" restart; then
    START_OK=0
  fi
else
  echo "[Panel] ERROR: No supported service manager (systemd/openrc) detected."
  START_OK=0
fi
if [ "$START_OK" -ne 1 ]; then
  fail_and_rollback
fi
service_is_active() {
  if [ "$INIT_SYS" = "systemd" ]; then
    systemctl is-active --quiet "$SERVICE_NAME"
  elif [ "$INIT_SYS" = "openrc" ]; then
    rc-service "$SERVICE_NAME" status >/dev/null 2>&1
  else
    return 1
  fi
}
HEALTH_OK=0
if [ "$TARGET" = "server" ] || [[ "$WEB_PORT" =~ ^[1-9][0-9]{0,4}$ ]]; then
  for _ in $(seq 1 12); do
    if service_is_active && { curl -fsSk "https://127.0.0.1:${WEB_PORT}/api/v1/health" >/dev/null 2>&1 || curl -fsS "http://127.0.0.1:${WEB_PORT}/api/v1/health" >/dev/null 2>&1; }; then
      HEALTH_OK=1
      break
    fi
    sleep 1
  done
fi
if [ "$HEALTH_OK" -ne 1 ] && [ "$TARGET" = "agent" ]; then
  if service_is_active; then
    sleep 2
    if service_is_active; then
      HEALTH_OK=1
    fi
  fi
fi
if [ "$HEALTH_OK" -eq 1 ]; then
  echo "[Panel] ${SERVICE_NAME} restarted successfully -> $(%s)"
  write_state "$DONE_TMPL"
  exit 0
fi
fail_and_rollback
`,
		shellQuoteSingle(s.updateLogPath()),
		shellQuoteSingle(s.updateStatePath()),
		shellQuoteSingle(doneJSON),
		shellQuoteSingle(failedJSON),
		shellQuoteSingle(target),
		shellQuoteSingle(svcName),
		shellQuoteSingle(binPath),
		shellQuoteSingle(bakPath),
		shellQuoteSingle(s.st.DataDir),
		shellQuoteSingle(webPort),
		shellQuoteSingle(apiPort),
		shellQuoteSingle(allowHTTP),
		shellQuoteSingle(strconv.Itoa(os.Getpid())),
		verCmd,
	)
}

func (s *Server) handleSystemUpdateStatus(w http.ResponseWriter, r *http.Request) {
	if p, ok := auth.GetPrincipal(r); (ok && p.IsViewer()) || strings.EqualFold(r.Header.Get("X-Panel-Role"), "viewer") {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "read-only role does not permit viewing update status")
		return
	}
	st, ok := s.readUpdateState()
	if !ok {
		auth.WriteJSON(w, 200, 0, map[string]any{
			"id":          "",
			"mode":        "",
			"status":      "idle",
			"target":      "",
			"progress":    0,
			"stage":       "",
			"log":         "",
			"version":     version.Version,
			"build_time":  version.BuildTime,
			"started_at":  0,
			"finished_at": 0,
		}, "ok")
		return
	}
	logBytes, _ := os.ReadFile(s.updateLogPath())
	logText := normalizeUpdateLogCR(string(logBytes))
	if st.Status == "running" && st.StartedAt > 0 && time.Now().Unix()-st.StartedAt > updateStaleDuration {
		st.Status = "failed"
		st.FinishedAt = time.Now().Unix()
		_ = s.writeUpdateState(st)
		if !strings.Contains(logText, "timed out") {
			logText += "\n[Panel] Update task timed out or exited unexpectedly.\n"
		}
	}
	progress, stage := inferUpdateProgress(st.Status, logText)
	auth.WriteJSON(w, 200, 0, map[string]any{
		"id":          st.ID,
		"mode":        st.Mode,
		"status":      st.Status,
		"target":      st.Target,
		"progress":    progress,
		"stage":       stage,
		"log":         logText,
		"version":     version.Version,
		"build_time":  version.BuildTime,
		"started_at":  st.StartedAt,
		"finished_at": st.FinishedAt,
	}, "ok")
}

func (s *Server) handleSystemUpdate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL  string `json:"url"`
		Repo string `json:"repo"`
	}
	_ = decodeBody(r, &req)
	uURL := strings.TrimSpace(req.URL)
	uRepo := strings.TrimSpace(req.Repo)
	if uRepo == "" {
		uRepo = strings.TrimSpace(s.st.GetSetting("update_repo"))
	}
	if uRepo == "" {
		uRepo = version.DefaultRepo
	}
	if !reUpdateRepo.MatchString(uRepo) {
		auth.WriteJSON(w, 400, 40001, nil, "invalid update repository format (expected owner/repo)")
		return
	}
	if uURL != "" {
		parsed, uerr := url.Parse(uURL)
		if uerr != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || strings.ContainsAny(uURL, " \t\r\n;|&$`<>\"'\\") {
			auth.WriteJSON(w, 400, 40001, nil, "invalid update URL")
			return
		}
	}
	if !auth.RequireConfirm(w, r) {
		return
	}
	if runtime.GOOS == "linux" && isAppContainer() {
		auth.WriteJSON(w, 400, 40001, nil, "当前运行在容器（非 systemd）环境中，请通过拉取/重建 Docker 镜像更新（如 docker compose pull && docker compose up -d）")
		return
	}
	_ = s.st.SetSetting("update_url", uURL, false)
	_ = s.st.SetSetting("update_repo", uRepo, false)

	updID := "upd_" + vault.RandomHex(6)
	target := uRepo
	if uURL != "" {
		target = uURL
	}
	now := time.Now().Unix()
	st := systemUpdateState{
		ID:        updID,
		Mode:      "online",
		Status:    "running",
		Target:    target,
		StartedAt: now,
	}
	_ = s.writeUpdateState(st)
	s.writeUpdateLog(fmt.Sprintf("[%s] Starting online update (%s, target=%s) from %s\n", time.Now().Format(time.RFC3339), updID, s.updateTargetMode(), target))

	if runtime.GOOS != "linux" {
		s.appendUpdateLog("[win-mock] Downloading update...\n[win-mock] Verifying SHA-256 checksum...\n[win-mock] Updated successfully -> " + version.Version + "\n")
		st.Status = "done"
		st.FinishedAt = time.Now().Unix()
		_ = s.writeUpdateState(st)
		auth.WriteJSON(w, 200, 0, map[string]string{"id": updID, "message": "[win-mock] update scheduled from " + uRepo}, "ok")
		return
	}

	var flagArg string
	if uURL != "" {
		flagArg = "--url " + shellQuoteSingle(uURL)
	} else {
		flagArg = "--repo " + shellQuoteSingle(uRepo)
	}
	runnerScript := s.buildOnlineUpdateRunnerScript(st, uRepo, flagArg)
	runnerPath := s.updateRunnerPath()
	if err := writeFileAtomic0600(runnerPath, []byte(runnerScript), 0o700); err != nil {
		st.Status = "failed"
		st.FinishedAt = time.Now().Unix()
		_ = s.writeUpdateState(st)
		s.appendUpdateLog("[Panel] Failed to write runner script: " + err.Error() + "\n")
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	if err := runDetachedUnit("panel-update", "bash "+shellQuoteSingle(runnerPath)); err != nil {
		st.Status = "failed"
		st.FinishedAt = time.Now().Unix()
		_ = s.writeUpdateState(st)
		s.appendUpdateLog("[Panel] Failed to launch update runner: " + err.Error() + "\n")
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"id": updID, "message": "正在后台拉取更新并平滑重启，请查看下方实时日志"}, "ok")
}

func (s *Server) handleSystemUpdateUpload(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	if runtime.GOOS == "linux" && isAppContainer() {
		auth.WriteJSON(w, 400, 40001, nil, "当前运行在容器（非 systemd）环境中，请通过拉取/重建 Docker 镜像更新（如 docker compose pull && docker compose up -d）")
		return
	}
	if err := r.ParseMultipartForm(128 << 20); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	f, fh, err := r.FormFile("binary")
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	defer f.Close()

	updID := "upd_" + vault.RandomHex(6)
	target := "offline-upload"
	if fh != nil && strings.TrimSpace(fh.Filename) != "" {
		target = filepath.Base(fh.Filename)
	}
	st := systemUpdateState{
		ID:        updID,
		Mode:      "offline",
		Status:    "running",
		Target:    target,
		StartedAt: time.Now().Unix(),
	}
	_ = s.writeUpdateState(st)
	s.writeUpdateLog(fmt.Sprintf("[%s] Starting offline binary update (%s, target=%s): %s\n", time.Now().Format(time.RFC3339), updID, s.updateTargetMode(), target))

	raw, err := io.ReadAll(io.LimitReader(f, 128<<20))
	if err != nil {
		st.Status = "failed"
		st.FinishedAt = time.Now().Unix()
		_ = s.writeUpdateState(st)
		s.appendUpdateLog("[Panel] Failed reading uploaded file: " + err.Error() + "\n")
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	s.appendUpdateLog(fmt.Sprintf("[Panel] Received upload (%d bytes)\n", len(raw)))
	if len(raw) >= 2 && raw[0] == 0x1f && raw[1] == 0x8b {
		s.appendUpdateLog("[Panel] Decompressing gzip payload...\n")
		gz, gerr := gzip.NewReader(bytes.NewReader(raw))
		if gerr != nil {
			st.Status = "failed"
			st.FinishedAt = time.Now().Unix()
			_ = s.writeUpdateState(st)
			s.appendUpdateLog("[Panel] Invalid gzip binary\n")
			auth.WriteJSON(w, 400, 40001, nil, "invalid gzip binary")
			return
		}
		raw, err = io.ReadAll(io.LimitReader(gz, 128<<20))
		_ = gz.Close()
		if err != nil {
			st.Status = "failed"
			st.FinishedAt = time.Now().Unix()
			_ = s.writeUpdateState(st)
			s.appendUpdateLog("[Panel] Gzip decompression failed: " + err.Error() + "\n")
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
	}
	if runtime.GOOS == "linux" {
		if verr := validateLinuxELFArch(raw, runtime.GOARCH); verr != nil {
			st.Status = "failed"
			st.FinishedAt = time.Now().Unix()
			_ = s.writeUpdateState(st)
			s.appendUpdateLog("[Panel] " + verr.Error() + "\n")
			auth.WriteJSON(w, 400, 40001, nil, verr.Error())
			return
		}
	}
	s.appendUpdateLog(fmt.Sprintf("[Panel] verified ELF binary (%d bytes)\n", len(raw)))

	if runtime.GOOS != "linux" {
		s.appendUpdateLog("[win-mock] Backed up panel.db\n[win-mock] Updated successfully -> " + version.Version + "\n")
		st.Status = "done"
		st.FinishedAt = time.Now().Unix()
		_ = s.writeUpdateState(st)
		auth.WriteJSON(w, 200, 0, map[string]string{"id": updID, "message": fmt.Sprintf("[win-mock] accepted %d bytes", len(raw))}, "ok")
		return
	}

	binPath := s.updateDefaultBinPath()
	newPath := binPath + ".new"
	bakPath := binPath + ".bak"
	svcName := detectSelfServiceName(s.isAgentMode)

	bakDB := filepath.Join(s.st.DataDir, "backups", fmt.Sprintf("pre-update-%d.db", time.Now().Unix()))
	_ = os.MkdirAll(filepath.Dir(bakDB), 0o700)
	if serr := s.st.SafeBackup(bakDB); serr == nil {
		s.appendUpdateLog("[Panel] Backed up panel.db -> " + filepath.Base(bakDB) + "\n")
	} else if dbBytes, derr := os.ReadFile(filepath.Join(s.st.DataDir, "panel.db")); derr == nil {
		if werr := os.WriteFile(bakDB, dbBytes, 0o600); werr == nil {
			s.appendUpdateLog("[Panel] Backed up panel.db -> " + filepath.Base(bakDB) + "\n")
		}
	}
	if err := os.MkdirAll(filepath.Dir(binPath), 0o755); err != nil {
		st.Status = "failed"
		st.FinishedAt = time.Now().Unix()
		_ = s.writeUpdateState(st)
		s.appendUpdateLog("[Panel] Failed creating target directory: " + err.Error() + "\n")
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	if err := os.WriteFile(newPath, raw, 0o755); err != nil {
		st.Status = "failed"
		st.FinishedAt = time.Now().Unix()
		_ = s.writeUpdateState(st)
		s.appendUpdateLog("[Panel] Failed writing new binary: " + err.Error() + "\n")
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	if cur, cerr := os.ReadFile(binPath); cerr == nil {
		_ = os.WriteFile(bakPath, cur, 0o755)
	}
	if rerr := os.Rename(newPath, binPath); rerr != nil {
		_ = os.Remove(newPath)
		st.Status = "failed"
		st.FinishedAt = time.Now().Unix()
		_ = s.writeUpdateState(st)
		s.appendUpdateLog("[Panel] Failed replacing binary: " + rerr.Error() + "\n")
		auth.WriteJSON(w, 500, 50001, nil, rerr.Error())
		return
	}
	s.appendUpdateLog(fmt.Sprintf("[Panel] Replaced %s; restarting %s...\n", binPath, svcName))

	runnerScript := s.buildOfflineUpdateRunnerScript(st, binPath, bakPath, svcName)
	runnerPath := s.updateRunnerPath()
	if err := writeFileAtomic0600(runnerPath, []byte(runnerScript), 0o700); err != nil {
		st.Status = "failed"
		st.FinishedAt = time.Now().Unix()
		_ = s.writeUpdateState(st)
		s.appendUpdateLog("[Panel] Failed writing restart runner: " + err.Error() + "\n")
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	if err := runDetachedUnit("panel-restart", "bash "+shellQuoteSingle(runnerPath)); err != nil {
		st.Status = "failed"
		st.FinishedAt = time.Now().Unix()
		_ = s.writeUpdateState(st)
		s.appendUpdateLog("[Panel] Failed launching restart runner: " + err.Error() + "\n")
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"id": updID, "message": fmt.Sprintf("离线安装包已校验写入，%s 正在重启", svcName)}, "ok")
}

func (s *Server) handleSystemUninstall(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	var req struct {
		ConfirmText string `json:"confirm_text"`
		KeepData    bool   `json:"keep_data"`
	}
	if err := decodeBody(r, &req); err != nil || req.ConfirmText != "UNINSTALL" {
		auth.WriteJSON(w, 400, 40001, nil, "must pass confirm_text=UNINSTALL")
		return
	}
	if runtime.GOOS != "linux" {
		auth.WriteJSON(w, 200, 0, map[string]string{"message": "[win-mock] uninstall confirmed (no host files deleted on Windows)"}, "ok")
		return
	}
	keepFlag := ""
	cleanCmd := "rm -rf /opt/panel"
	if req.KeepData {
		keepFlag = " --keep-data"
		cleanCmd = "rm -f /opt/panel/panel-server /opt/panel/panel-server.bak /opt/panel/panel-agent /opt/panel/*.sh"
	}
	shellCmd := fmt.Sprintf(`sleep 1
if [ -x /opt/panel/uninstall.sh ]; then
  bash /opt/panel/uninstall.sh --yes%s
else
  systemctl disable --now panel-server panel-agent 2>/dev/null || true
  rm -f /etc/systemd/system/panel-server.service /etc/systemd/system/panel-agent.service
  systemctl daemon-reload 2>/dev/null || true
  nft delete table inet panel_fw 2>/dev/null || true
  rm -f /usr/local/bin/panel
  %s
fi`, keepFlag, cleanCmd)
	if err := runDetachedUnit("panel-uninstall", shellCmd); err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"message": "一键卸载指令已触发，面板服务即将在 1 秒后停止并清理"}, "ok")
}

func (s *Server) handleListIPBlacklist(w http.ResponseWriter, r *http.Request) {
	list, err := s.authSvc.ListBlacklist()
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleBanIP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IP     string `json:"ip"`
		Reason string `json:"reason"`
		Hours  int    `json:"hours"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := s.authSvc.BanIP(req.IP, req.Reason, req.Hours); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleUnbanIP(w http.ResponseWriter, r *http.Request) {
	_ = s.authSvc.UnbanIP(r.PathValue("ip"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleClearIPBlacklist(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	_ = s.authSvc.ClearBlacklist()
	auth.WriteJSON(w, 200, 0, nil, "ok")
}
