package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"panel/internal/agentcore/hostsys"
	"panel/internal/auth"
	"panel/internal/provider"
	"panel/internal/store"
	"panel/internal/vault"
)

func TestComputeHasUpdate(t *testing.T) {
	if computeHasUpdate("v1.0.8", "2026-12-22T12:00:00Z", "", "") {
		t.Fatalf("empty latest tag must not report update")
	}
	if !computeHasUpdate("v1.0.7", "2026-12-22T12:00:00Z", "v1.0.8", "2026-12-22T12:05:00Z") {
		t.Fatalf("different tag must report update")
	}
	if computeHasUpdate("v1.0.8", "2026-12-22T12:00:00Z", "v1.0.8", "2026-12-22T12:03:00Z") {
		t.Fatalf("same tag published within 5m buffer must not report update")
	}
	if !computeHasUpdate("v1.0.8", "2026-12-22T12:00:00Z", "v1.0.8", "2026-12-22T12:30:00Z") {
		t.Fatalf("same tag rebuilt/republished >5m later must report update")
	}
	if computeHasUpdate("v1.0.8", "dev", "v1.0.8", "2026-12-22T12:30:00Z") {
		t.Fatalf("dev buildTime with same tag should not false-positive")
	}
}

func TestInferUpdateProgress(t *testing.T) {
	cases := []struct {
		name     string
		status   string
		log      string
		wantPct  int
		wantSub  string
	}{
		{name: "idle", status: "idle", log: "", wantPct: 0, wantSub: ""},
		{name: "done", status: "done", log: "", wantPct: 100, wantSub: "更新完成"},
		{name: "failed_plain", status: "failed", log: "boom", wantPct: 100, wantSub: "更新失败"},
		{name: "failed_rollback", status: "failed", log: "[Panel] Health check failed! Rolling back to previous binary", wantPct: 100, wantSub: "已自动回滚"},
		{name: "running_init", status: "running", log: "starting...", wantPct: 12, wantSub: "初始化"},
		{name: "running_download", status: "running", log: "[Panel] Downloading update from https://example.com", wantPct: 28, wantSub: "下载"},
		{name: "running_verify", status: "running", log: "[Panel] Downloading update...\n[Panel] Verifying SHA-256 checksum...", wantPct: 48, wantSub: "SHA-256"},
		{name: "running_elf", status: "running", log: "[Panel] verified ELF binary (1024 bytes)", wantPct: 48, wantSub: "SHA-256"},
		{name: "running_stop_backup", status: "running", log: "[Panel] Stopping panel-server & backing up database...", wantPct: 62, wantSub: "备份数据库"},
		{name: "running_agent_stop_backup", status: "running", log: "[Panel] Stopping panel-agent & backing up database...", wantPct: 62, wantSub: "备份数据库"},
		{name: "running_backed_up", status: "running", log: "[Panel] Backed up panel.db -> pre-update.db", wantPct: 62, wantSub: "备份数据库"},
		{name: "running_restart", status: "running", log: "[Panel] Starting updated panel-server & running health check...", wantPct: 78, wantSub: "重启服务"},
		{name: "running_agent_restart", status: "running", log: "[Panel] Starting updated panel-agent & running health check...", wantPct: 78, wantSub: "重启服务"},
		{name: "running_sync", status: "running", log: "[Panel] Syncing panel-agent binaries & helper scripts...", wantPct: 88, wantSub: "Agent"},
		{name: "running_sync_agent_helper", status: "running", log: "[Panel] Syncing update helper script...", wantPct: 88, wantSub: "Agent"},
		{name: "running_finish", status: "running", log: "[Panel] Updated successfully -> v1.0.0", wantPct: 96, wantSub: "收尾"},
		{name: "running_offline_restarted", status: "running", log: "[Panel] panel-server restarted successfully -> v1.0.0", wantPct: 96, wantSub: "收尾"},
		{name: "running_agent_offline_restarted", status: "running", log: "[Panel] panel-agent restarted successfully -> v1.0.0", wantPct: 96, wantSub: "收尾"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pct, stage := inferUpdateProgress(tc.status, tc.log)
			if pct != tc.wantPct {
				t.Fatalf("status=%s log=%q: got pct=%d, want %d", tc.status, tc.log, pct, tc.wantPct)
			}
			if tc.wantSub != "" && !strings.Contains(stage, tc.wantSub) {
				t.Fatalf("status=%s log=%q: got stage=%q, want substring %q", tc.status, tc.log, stage, tc.wantSub)
			}
			if tc.wantSub == "" && stage != "" {
				t.Fatalf("status=%s: got stage=%q, want empty", tc.status, stage)
			}
		})
	}
}

func TestNormalizeUpdateLogCR(t *testing.T) {
	if got := normalizeUpdateLogCR("10%\r50%\r100%\n"); got != "100%\n" {
		t.Fatalf("got %q, want %q", got, "100%\n")
	}
	if got := normalizeUpdateLogCR("line1\r\nline2\r\n"); got != "line1\nline2\n" {
		t.Fatalf("crlf got %q", got)
	}
	big := strings.Repeat("中", 30000) // ~90 KiB, multi-byte UTF-8
	trunc := normalizeUpdateLogCR(big)
	if !strings.HasPrefix(trunc, "...[truncated earlier logs]...\n") {
		t.Fatalf("expected truncation prefix, got %q", trunc[:min(40, len(trunc))])
	}
	if !utf8.ValidString(trunc) {
		t.Fatalf("truncated log is not valid UTF-8")
	}
}

func TestSystemUpdateStatusEndpointAndRBAC(t *testing.T) {
	hostsys.ForceMock = true
	defer func() { hostsys.ForceMock = false }()

	t.Setenv("PANEL_INIT_PASS", "UpdPass123!")
	dir := t.TempDir()
	v, err := vault.LoadOrInit(dir)
	if err != nil {
		t.Fatalf("vault init: %v", err)
	}
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatalf("store open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	srv := NewServer(st, provider.NewMock(dir))
	defer srv.Close()
	h := srv.Router(true)

	login := func(user, pass string) *http.Cookie {
		res, lerr := srv.authSvc.Login(user, pass, "127.0.0.1", "test")
		if lerr != nil {
			t.Fatalf("login %s: %v", user, lerr)
		}
		return &http.Cookie{Name: auth.SessionCookieName, Value: res.Token}
	}
	adminCookie := login("admin", "UpdPass123!")

	// Seed a viewer user via API
	createBody, _ := json.Marshal(map[string]string{
		"username": "viewer_upd",
		"password": "ViewerPass123!",
		"role":     "viewer",
	})
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/users", bytes.NewReader(createBody))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.Header.Set("X-Confirm-Action", "true")
	createReq.AddCookie(adminCookie)
	createRR := httptest.NewRecorder()
	h.ServeHTTP(createRR, createReq)
	if createRR.Code != http.StatusOK {
		t.Fatalf("create viewer: %d %s", createRR.Code, createRR.Body.String())
	}
	viewerCookie := login("viewer_upd", "ViewerPass123!")

	doGet := func(cookie *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/system/update/status", nil)
		req.AddCookie(cookie)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	// Admin gets idle when no state file exists
	rr := doGet(adminCookie)
	if rr.Code != http.StatusOK {
		t.Fatalf("admin idle status code=%d body=%s", rr.Code, rr.Body.String())
	}
	var env struct {
		Code int `json:"code"`
		Data struct {
			Status   string `json:"status"`
			Progress int    `json:"progress"`
			Log      string `json:"log"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode idle: %v", err)
	}
	if env.Code != 0 || env.Data.Status != "idle" || env.Data.Progress != 0 {
		t.Fatalf("unexpected idle envelope: %+v", env)
	}

	// Viewer is denied with 403 / 40304
	rrV := doGet(viewerCookie)
	if rrV.Code != http.StatusForbidden {
		t.Fatalf("viewer status code=%d body=%s, want 403", rrV.Code, rrV.Body.String())
	}
	var envV struct {
		Code int `json:"code"`
	}
	_ = json.Unmarshal(rrV.Body.Bytes(), &envV)
	if envV.Code != 40304 {
		t.Fatalf("viewer code=%d, want 40304", envV.Code)
	}

	// Running state with milestone log is parsed and returned with normalized CR
	stateBytes, _ := json.Marshal(systemUpdateState{
		ID:        "upd_test123",
		Mode:      "online",
		Status:    "running",
		Target:    "lqqai/Panel",
		StartedAt: time.Now().Unix(),
	})
	if err := os.WriteFile(filepath.Join(dir, "panel-update.state"), stateBytes, 0o600); err != nil {
		t.Fatalf("write state: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "panel-update.log"), []byte("[Panel] Downloading update...\n10%\r50%\r[Panel] Verifying SHA-256 checksum...\n"), 0o600); err != nil {
		t.Fatalf("write log: %v", err)
	}
	rrR := doGet(adminCookie)
	if rrR.Code != http.StatusOK {
		t.Fatalf("admin running status code=%d body=%s", rrR.Code, rrR.Body.String())
	}
	var envR struct {
		Data struct {
			Status   string `json:"status"`
			Progress int    `json:"progress"`
			Stage    string `json:"stage"`
			Log      string `json:"log"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rrR.Body.Bytes(), &envR); err != nil {
		t.Fatalf("decode running: %v", err)
	}
	if envR.Data.Status != "running" || envR.Data.Progress != 48 || strings.Contains(envR.Data.Log, "10%") {
		t.Fatalf("unexpected running response: %+v", envR.Data)
	}
}

func TestParseSystemdServiceFromCgroup(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{name: "cgroup_v2_server", raw: "0::/system.slice/panel-server.service\n", want: "panel-server"},
		{name: "cgroup_v2_custom", raw: "0::/system.slice/my-custom-panel.service\n", want: "my-custom-panel"},
		{name: "cgroup_v1_agent", raw: "12:memory:/system.slice/panel-agent.service\n1:name=systemd:/system.slice/panel-agent.service\n", want: "panel-agent"},
		{name: "ignore_transient_and_user", raw: "0::/user.slice/user-0.slice/user@0.service\n0::/system.slice/panel-update-123.service\n0::/system.slice/panel-restart-456.service\n0::/system.slice/panel-uninstall-789.service\n", want: ""},
		{name: "ignore_docker", raw: "0::/system.slice/docker-abcdef123456.scope\n1:name=systemd:/docker/abcdef123456/panel-server.service\n", want: ""},
		{name: "ignore_non_panel_runner", raw: "0::/system.slice/hosted-compute-agent.service\n", want: ""},
		{name: "empty", raw: "", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseSystemdServiceFromCgroup(tc.raw); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDetectAppContainer(t *testing.T) {
	cases := []struct {
		name            string
		hasSystemdDir   bool
		hasDockerEnv    bool
		hasContainerEnv bool
		pid             int
		proc1Cgroup     string
		want            bool
	}{
		{name: "docker_env", hasDockerEnv: true, pid: 100, want: true},
		{name: "podman_env", hasContainerEnv: true, pid: 100, want: true},
		{name: "pid1_no_systemd", pid: 1, want: true},
		{name: "container_cgroup", pid: 42, proc1Cgroup: "0::/kubepods/pod-1", want: true},
		{name: "lxc_with_systemd", hasSystemdDir: true, hasContainerEnv: true, pid: 150, proc1Cgroup: "0::/lxc/101", want: false},
		{name: "normal_host", hasSystemdDir: true, pid: 1234, proc1Cgroup: "0::/init.scope", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := detectAppContainer(tc.hasSystemdDir, tc.hasDockerEnv, tc.hasContainerEnv, tc.pid, tc.proc1Cgroup)
			if got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestValidateLinuxELFArch(t *testing.T) {
	makeELF := func(eMachineLo, eMachineHi byte) []byte {
		b := make([]byte, 24)
		b[0], b[1], b[2], b[3] = 0x7f, 'E', 'L', 'F'
		b[18], b[19] = eMachineLo, eMachineHi
		return b
	}
	if err := validateLinuxELFArch(makeELF(0x3e, 0x00), "amd64"); err != nil {
		t.Fatalf("valid amd64 rejected: %v", err)
	}
	if err := validateLinuxELFArch(makeELF(0xb7, 0x00), "arm64"); err != nil {
		t.Fatalf("valid arm64 rejected: %v", err)
	}
	if err := validateLinuxELFArch(makeELF(0xb7, 0x00), "amd64"); err == nil {
		t.Fatalf("arm64 binary should fail amd64 check")
	}
	if err := validateLinuxELFArch(makeELF(0x3e, 0x00), "arm64"); err == nil {
		t.Fatalf("amd64 binary should fail arm64 check")
	}
	if err := validateLinuxELFArch([]byte("not an elf binary at all"), "amd64"); err == nil {
		t.Fatalf("non-ELF should fail")
	}
	if err := validateLinuxELFArch([]byte{0x7f, 'E', 'L', 'F'}, "amd64"); err == nil {
		t.Fatalf("short ELF should fail")
	}
}

func TestBuildUpdateRunnerScriptsServerAndAgent(t *testing.T) {
	hostsys.ForceMock = true
	defer func() { hostsys.ForceMock = false }()

	makeServer := func(isAgent bool) (*Server, string) {
		dir := t.TempDir()
		v, err := vault.LoadOrInit(dir)
		if err != nil {
			t.Fatalf("vault init: %v", err)
		}
		st, err := store.Open(dir, v)
		if err != nil {
			t.Fatalf("store open: %v", err)
		}
		t.Cleanup(func() { _ = st.Close() })
		var srv *Server
		if isAgent {
			srv = NewAgentServer(st, provider.NewMock(dir))
		} else {
			srv = NewServer(st, provider.NewMock(dir))
		}
		t.Cleanup(srv.Close)
		return srv, dir
	}

	updState := systemUpdateState{ID: "upd_abc", Mode: "online", Status: "running", Target: "lqqai/Panel", StartedAt: 100}

	masterSrv, _ := makeServer(false)
	masterOnline := masterSrv.buildOnlineUpdateRunnerScript(updState, "lqqai/Panel", "--repo 'lqqai/Panel'")
	for _, want := range []string{
		"export PANEL_TARGET='server'",
		"export PANEL_SERVICE_NAME='panel-server'",
		"export PANEL_API_PORT=",
		"export PANEL_BIN_PATH='/opt/panel/panel-server'",
		"grep -q 'PANEL_TARGET' /opt/panel/update.sh",
	} {
		if !strings.Contains(masterOnline, want) {
			t.Fatalf("master online runner missing %q:\n%s", want, masterOnline)
		}
	}
	masterOffline := masterSrv.buildOfflineUpdateRunnerScript(updState, "/opt/panel/panel-server", "/opt/panel/panel-server.bak", "panel-server")
	for _, want := range []string{
		"TARGET='server'",
		"SERVICE_NAME='panel-server'",
		"fail_and_rollback",
		"Creating",
	} {
		if !strings.Contains(strings.ToLower(masterOffline), strings.ToLower(want)) {
			t.Fatalf("master offline runner missing %q:\n%s", want, masterOffline)
		}
	}

	agentSrv, _ := makeServer(true)
	agentOnline := agentSrv.buildOnlineUpdateRunnerScript(updState, "lqqai/Panel", "--repo 'lqqai/Panel'")
	for _, want := range []string{
		"export PANEL_TARGET='agent'",
		"export PANEL_SERVICE_NAME='panel-agent'",
		"export PANEL_BIN_PATH='/opt/panel/panel-agent'",
		"grep -q 'PANEL_TARGET' /opt/panel/update.sh",
	} {
		if !strings.Contains(agentOnline, want) {
			t.Fatalf("agent online runner missing %q:\n%s", want, agentOnline)
		}
	}
	if strings.Contains(agentOnline, "export PANEL_API_PORT=") {
		t.Fatalf("agent online runner should not export PANEL_API_PORT")
	}
	agentOffline := agentSrv.buildOfflineUpdateRunnerScript(updState, "/opt/panel/panel-agent", "/opt/panel/panel-agent.bak", "panel-agent")
	for _, want := range []string{
		"TARGET='agent'",
		"SERVICE_NAME='panel-agent'",
		"fail_and_rollback",
		`"$BIN_PATH" --version`,
	} {
		if !strings.Contains(agentOffline, want) {
			t.Fatalf("agent offline runner missing %q:\n%s", want, agentOffline)
		}
	}
}

func TestSystemVersionModeFields(t *testing.T) {
	hostsys.ForceMock = true
	defer func() { hostsys.ForceMock = false }()
	t.Setenv("PANEL_INIT_PASS", "VerPass123!")

	checkMode := func(isAgent bool, wantMode, wantSvc string) {
		t.Helper()
		dir := t.TempDir()
		v, err := vault.LoadOrInit(dir)
		if err != nil {
			t.Fatalf("vault init: %v", err)
		}
		st, err := store.Open(dir, v)
		if err != nil {
			t.Fatalf("store open: %v", err)
		}
		t.Cleanup(func() { _ = st.Close() })
		var srv *Server
		if isAgent {
			srv = NewAgentServer(st, provider.NewMock(dir))
		} else {
			srv = NewServer(st, provider.NewMock(dir))
		}
		defer srv.Close()
		loginRes, err := srv.authSvc.Login("admin", "VerPass123!", "127.0.0.1", "test")
		if err != nil {
			t.Fatalf("login: %v", err)
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/system/version", nil)
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: loginRes.Token})
		rr := httptest.NewRecorder()
		srv.Router(true).ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
		}
		var env struct {
			Data struct {
				Mode        string `json:"mode"`
				IsAgent     bool   `json:"is_agent"`
				ServiceName string `json:"service_name"`
				InContainer bool   `json:"in_container"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rr.Body.Bytes(), &env); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if env.Data.Mode != wantMode || env.Data.IsAgent != isAgent || env.Data.ServiceName != wantSvc || env.Data.InContainer {
			t.Fatalf("unexpected version data: %+v", env.Data)
		}
	}

	checkMode(false, "server", "panel-server")
	checkMode(true, "agent", "panel-agent")
}
