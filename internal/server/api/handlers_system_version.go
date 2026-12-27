package api

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"panel/internal/auth"
	"panel/internal/server/proxyhttp"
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

func parseSemverCore(raw string) ([3]int, bool, bool) {
	var parts [3]int
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if s == "" {
		return parts, false, false
	}
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}
	hasPre := false
	if i := strings.IndexByte(s, '-'); i >= 0 {
		hasPre = true
		s = s[:i]
	}
	segs := strings.Split(s, ".")
	if len(segs) < 2 || len(segs) > 3 {
		return parts, false, false
	}
	for i, seg := range segs {
		n, err := strconv.Atoi(seg)
		if err != nil || n < 0 {
			return parts, false, false
		}
		parts[i] = n
	}
	return parts, hasPre, true
}

func computeHasUpdate(currentVer, buildTime, latestTag, publishedAt string) bool {
	lt := strings.TrimSpace(latestTag)
	cv := strings.TrimSpace(currentVer)
	if lt == "" {
		return false
	}
	lCore, lPre, lOK := parseSemverCore(lt)
	cCore, cPre, cOK := parseSemverCore(cv)
	if lOK && cOK {
		for i := 0; i < 3; i++ {
			if lCore[i] < cCore[i] {
				return false
			}
			if lCore[i] > cCore[i] {
				return true
			}
		}
		if cPre && !lPre {
			return true
		}
		if lPre && !cPre {
			return false
		}
		bt, errB := time.Parse(time.RFC3339, strings.TrimSpace(buildTime))
		pa, errP := time.Parse(time.RFC3339, strings.TrimSpace(publishedAt))
		if errB == nil && errP == nil && pa.After(bt.Add(5*time.Minute)) {
			return true
		}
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
	if !force && cur.Repo == repo && !cur.CheckedAt.IsZero() && time.Since(cur.CheckedAt) < 5*time.Minute {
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
		case <-time.After(3 * time.Second):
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
		ticker := time.NewTicker(5 * time.Minute)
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
		if !s.isAgentMode && (chk.CheckedAt.IsZero() || time.Since(chk.CheckedAt) >= 5*time.Minute) {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				defer cancel()
				s.checkLatestVersion(ctx, false)
			}()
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
