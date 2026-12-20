package tools

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/process"
	"golang.org/x/crypto/pbkdf2"

	"panel/internal/server/tasks"
	"panel/internal/vault"
)

func ValidateQBInstall(opts *QBInstallOpts, arch string) (QBManifestEntry, error) {
	if opts == nil {
		return QBManifestEntry{}, errors.New("options required")
	}
	opts.QBVersion = strings.TrimSpace(opts.QBVersion)
	opts.LTVersion = strings.TrimSpace(opts.LTVersion)
	opts.Username = strings.TrimSpace(opts.Username)
	opts.DownloadDir = strings.TrimSpace(opts.DownloadDir)

	if opts.QBVersion == "" {
		opts.QBVersion = DefaultQBVersion
	}
	if opts.LTVersion == "" {
		if opts.QBVersion == DefaultQBVersion {
			opts.LTVersion = DefaultLTVersion
		} else {
			for _, e := range QBManifest {
				if e.QBVersion == opts.QBVersion && e.Arch == arch {
					opts.LTVersion = e.LTVersion
					break
				}
			}
		}
	}
	if opts.WebPort == 0 {
		opts.WebPort = 8080
	}
	if opts.IncomingPort == 0 {
		opts.IncomingPort = 6881
	}
	if opts.Username == "" {
		opts.Username = "admin"
	}
	if opts.DownloadDir == "" {
		opts.DownloadDir = defaultQBDownload
	}
	if opts.CacheMiB == 0 {
		opts.CacheMiB = RecommendedQBCacheMiB(hostTotalMemMiB())
	}
	normProfile, pErr := NormalizeQBTuningProfile(opts.TuningProfile)
	if pErr != nil {
		return QBManifestEntry{}, pErr
	}
	opts.TuningProfile = normProfile

	if arch != "amd64" && arch != "arm64" {
		return QBManifestEntry{}, fmt.Errorf("unsupported CPU architecture: %s (requires amd64 or arm64)", arch)
	}
	entry, ok := LookupManifest(opts.QBVersion, opts.LTVersion, arch)
	if !ok {
		return QBManifestEntry{}, fmt.Errorf("unsupported qBittorrent %s / libtorrent %s for %s", opts.QBVersion, opts.LTVersion, arch)
	}
	if opts.WebPort < 1024 || opts.WebPort > 65535 {
		return QBManifestEntry{}, fmt.Errorf("web_port must be in 1024..65535")
	}
	if opts.IncomingPort < 1024 || opts.IncomingPort > 65535 {
		return QBManifestEntry{}, fmt.Errorf("incoming_port must be in 1024..65535")
	}
	if opts.WebPort == opts.IncomingPort {
		return QBManifestEntry{}, errors.New("web_port and incoming_port must differ")
	}
	if !reUsername.MatchString(opts.Username) {
		return QBManifestEntry{}, errors.New("username must match ^[a-zA-Z0-9._-]{1,32}$")
	}
	cleanDir, err := validateSafeAbsPath(opts.DownloadDir)
	if err != nil {
		return QBManifestEntry{}, fmt.Errorf("download_dir: %w", err)
	}
	opts.DownloadDir = cleanDir
	if opts.CacheMiB < 16 {
		opts.CacheMiB = 16
	} else if opts.CacheMiB > 65536 {
		opts.CacheMiB = 65536
	}
	return entry, nil
}

// ValidateVertexInstall validates and fills defaults for Vertex Docker deployment options.
func HashQBPassword(family, password string) (string, error) {
	if password == "" {
		return "", errors.New("password cannot be empty")
	}
	if family == "legacy_41" {
		sum := md5.Sum([]byte(password))
		return fmt.Sprintf(`WebUI\Password_ha1=@ByteArray(%s)`, hex.EncodeToString(sum[:])), nil
	}
	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return "", err
	}
	dk := pbkdf2.Key([]byte(password), salt, 100000, 64, sha512.New)
	return fmt.Sprintf(`WebUI\Password_PBKDF2="@ByteArray(%s:%s)"`,
		base64.StdEncoding.EncodeToString(salt),
		base64.StdEncoding.EncodeToString(dk)), nil
}

// RenderQBConfig renders qBittorrent.conf for all supported version families (4.1.9.1 through 5.3.1).
func RenderQBConfig(family, qbVersion string, opts QBInstallOpts, passLine string) string {
	host := SeedboxHostInfo{StorageKind: "ssd", LinkMbps: 1000, DetectedProfile: "1g-ssd"}
	tuning := ResolveQBTuningParams(opts.TuningProfile, qbVersion, opts.LTVersion, 2048, host)
	return RenderQBConfigTuned(family, qbVersion, opts, passLine, tuning)
}

func writeQBTuningSessionLines(b *strings.Builder, tuning QBTuningParams) {
	fmt.Fprintf(b, "Session\\AsyncIOThreadsCount=%d\n", tuning.AsyncIOThreads)
	fmt.Fprintf(b, "Session\\SendBufferLowWatermark=%d\n", tuning.SendBufferLowWatermark)
	fmt.Fprintf(b, "Session\\SendBufferWatermark=%d\n", tuning.SendBufferWatermark)
	fmt.Fprintf(b, "Session\\SendBufferWatermarkFactor=%d\n", tuning.SendBufferWatermarkFactor)
	if tuning.HashingThreads > 0 {
		fmt.Fprintf(b, "Session\\HashingThreadsCount=%d\n", tuning.HashingThreads)
	}
	if tuning.DiskIOType != "" {
		fmt.Fprintf(b, "Session\\DiskIOType=%s\n", tuning.DiskIOType)
	}
	if tuning.ConnectionSpeed > 0 {
		fmt.Fprintf(b, "Session\\ConnectionSpeed=%d\n", tuning.ConnectionSpeed)
	}
	if tuning.DiskQueueSize > 0 {
		fmt.Fprintf(b, "Session\\DiskQueueSize=%d\n", tuning.DiskQueueSize)
	}
	if tuning.RequestQueueSize > 0 {
		fmt.Fprintf(b, "Session\\RequestQueueSize=%d\n", tuning.RequestQueueSize)
	}
	if tuning.ZeroSocketBuffers {
		b.WriteString("Session\\SocketSendBufferSize=0\n")
		b.WriteString("Session\\SocketReceiveBufferSize=0\n")
	}
}

// RenderQBConfigTuned renders qBittorrent.conf with full Dedicated-Seedbox & PT-Seedbox tuning.
func RenderQBConfigTuned(family, qbVersion string, opts QBInstallOpts, passLine string, tuning QBTuningParams) string {
	var b strings.Builder

	switch {
	case family == "legacy_41" || family == "classic_pbkdf2":
		b.WriteString("[BitTorrent]\n")
		writeQBTuningSessionLines(&b, tuning)
		b.WriteString("\n[LegalNotice]\nAccepted=true\n\n")
		b.WriteString("[Network]\nCookies=@Invalid()\n\n")
		b.WriteString("[Preferences]\n")
		fmt.Fprintf(&b, "Connection\\PortRangeMin=%d\n", opts.IncomingPort)
		b.WriteString("General\\UseRandomPort=false\n")
		fmt.Fprintf(&b, "Downloads\\DiskWriteCacheSize=%d\n", opts.CacheMiB)
		fmt.Fprintf(&b, "Downloads\\SavePath=%s\n", opts.DownloadDir)
		b.WriteString("Queueing\\QueueingEnabled=false\n")
		b.WriteString("WebUI\\Enabled=true\n")
		fmt.Fprintf(&b, "WebUI\\Port=%d\n", opts.WebPort)
		fmt.Fprintf(&b, "WebUI\\Username=%s\n", opts.Username)
		b.WriteString(passLine + "\n")
		b.WriteString("WebUI\\HostHeaderValidation=false\n")
		b.WriteString("WebUI\\LocalHostAuth=false\n")
		b.WriteString("WebUI\\CSRFProtection=false\n")
		fmt.Fprintf(&b, "WebUI\\AuthSubnetWhitelist=%s\n", qbAuthSubnetList)
		b.WriteString("WebUI\\AuthSubnetWhitelistEnabled=true\n")
	case strings.HasPrefix(qbVersion, "5.3."):
		b.WriteString("[Application]\n")
		fmt.Fprintf(&b, "MemoryWorkingSetLimit=%d\n\n", opts.CacheMiB)
		b.WriteString("[BitTorrent]\n")
		writeQBTuningSessionLines(&b, tuning)
		fmt.Fprintf(&b, "Session\\DefaultSavePath=%s\n", opts.DownloadDir)
		fmt.Fprintf(&b, "Session\\DiskCacheSize=%d\n", opts.CacheMiB)
		fmt.Fprintf(&b, "Session\\Port=%d\n", opts.IncomingPort)
		b.WriteString("Session\\QueueingSystemEnabled=false\n\n")
		b.WriteString("[LegalNotice]\nAccepted=true\n\n")
		b.WriteString("[Network]\nCookies=@Invalid()\n\n")
		b.WriteString("[WebUI]\n")
		b.WriteString("Enabled=true\n")
		fmt.Fprintf(&b, "Port=%d\n", opts.WebPort)
		fmt.Fprintf(&b, "Username=%s\n", opts.Username)
		b.WriteString(strings.TrimPrefix(passLine, "WebUI\\") + "\n")
		b.WriteString("HostHeaderValidation=false\n")
		b.WriteString("LocalHostAuth=false\n")
		b.WriteString("CSRFProtection=false\n")
		fmt.Fprintf(&b, "AuthSubnetWhitelist=%s\n", qbAuthSubnetList)
		b.WriteString("AuthSubnetWhitelistEnabled=true\n")
	default:
		b.WriteString("[Application]\n")
		fmt.Fprintf(&b, "MemoryWorkingSetLimit=%d\n\n", opts.CacheMiB)
		b.WriteString("[BitTorrent]\n")
		writeQBTuningSessionLines(&b, tuning)
		fmt.Fprintf(&b, "Session\\DefaultSavePath=%s\n", opts.DownloadDir)
		fmt.Fprintf(&b, "Session\\DiskCacheSize=%d\n", opts.CacheMiB)
		fmt.Fprintf(&b, "Session\\Port=%d\n", opts.IncomingPort)
		b.WriteString("Session\\QueueingSystemEnabled=false\n\n")
		b.WriteString("[LegalNotice]\nAccepted=true\n\n")
		b.WriteString("[Network]\nCookies=@Invalid()\n\n")
		b.WriteString("[Preferences]\n")
		b.WriteString("WebUI\\Enabled=true\n")
		fmt.Fprintf(&b, "WebUI\\Port=%d\n", opts.WebPort)
		fmt.Fprintf(&b, "WebUI\\Username=%s\n", opts.Username)
		b.WriteString(passLine + "\n")
		b.WriteString("WebUI\\HostHeaderValidation=false\n")
		b.WriteString("WebUI\\LocalHostAuth=false\n")
		b.WriteString("WebUI\\CSRFProtection=false\n")
		fmt.Fprintf(&b, "WebUI\\AuthSubnetWhitelist=%s\n", qbAuthSubnetList)
		b.WriteString("WebUI\\AuthSubnetWhitelistEnabled=true\n")
	}
	return b.String()
}

func md5HexLower(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func (m *Manager) loadQBMeta() (qbMeta, bool) {
	raw := strings.TrimSpace(m.st.GetSetting(metaKeyQB))
	if raw == "" {
		return qbMeta{}, false
	}
	var meta qbMeta
	if err := json.Unmarshal([]byte(raw), &meta); err != nil {
		return qbMeta{}, false
	}
	return meta, true
}

func (m *Manager) saveQBMeta(meta qbMeta) error {
	b, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	return m.st.SetSetting(metaKeyQB, string(b), false)
}

func (m *Manager) fillQBStatus(st *QBStatus, qbPass string) {
	_, binErr := os.Stat(qbBinaryPath)
	_, unitErr := os.Stat(qbUnitPath)
	if binErr != nil && unitErr != nil {
		return
	}
	st.Installed = true
	st.ServiceState = "stopped"

	if binErr == nil {
		if b, err := exec.Command(qbBinaryPath, "--version").Output(); err == nil {
			line := strings.TrimSpace(string(b))
			fields := strings.Fields(line)
			if len(fields) > 0 {
				last := strings.TrimPrefix(fields[len(fields)-1], "v")
				st.DetectedVersion = last
				if st.Version == "" {
					st.Version = last
				}
			}
		}
	}

	if out, err := exec.Command("systemctl", "show", "qbittorrent-nox",
		"--property=ActiveState,SubState,MainPID,MemoryCurrent,ActiveEnterTimestamp", "--no-page").Output(); err == nil {
		var enterTS string
		for _, line := range strings.Split(string(out), "\n") {
			k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
			if !ok {
				continue
			}
			switch k {
			case "ActiveState":
				if v != "" {
					st.ServiceState = v
				}
			case "SubState":
				st.SubState = v
			case "MainPID":
				if p, err := strconv.ParseInt(v, 10, 32); err == nil && p > 0 {
					st.PID = int32(p)
				}
			case "MemoryCurrent":
				if memVal, err := strconv.ParseUint(v, 10, 64); err == nil && memVal < (1<<60) {
					st.MemBytes = memVal
				}
			case "ActiveEnterTimestamp":
				enterTS = v
			}
		}
		st.Running = st.ServiceState == "active"
		if st.Running && enterTS != "" {
			if parsed, err := parseSystemdTime(enterTS); err == nil {
				st.Uptime = formatDurationShort(time.Since(parsed))
			}
		}
	}

	if st.Running && st.PID > 0 {
		if p, err := process.NewProcess(st.PID); err == nil {
			if cpuPct, err := p.CPUPercent(); err == nil {
				st.CPUPct = cpuPct
			}
			if mi, err := p.MemoryInfo(); err == nil && mi != nil && mi.RSS > 0 {
				st.MemBytes = mi.RSS
			}
		}
	}

	if st.Running && st.WebPort > 0 && st.Username != "" && qbPass != "" {
		m.queryQBWebAPI(st, qbPass)
	}
}

func (m *Manager) queryQBWebAPI(st *QBStatus, qbPass string) {
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Timeout: 2 * time.Second, Jar: jar}
	base := fmt.Sprintf("http://127.0.0.1:%d", st.WebPort)

	form := url.Values{}
	form.Set("username", st.Username)
	form.Set("password", qbPass)
	req, err := http.NewRequest(http.MethodPost, base+"/api/v2/auth/login", strings.NewReader(form.Encode()))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", base)
	req.Header.Set("Origin", base)

	resp, err := client.Do(req)
	if err != nil {
		return
	}
	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(bodyBytes), "Ok.") {
		return
	}
	st.APIOK = true

	if trResp, err := client.Get(base + "/api/v2/transfer/info"); err == nil {
		defer trResp.Body.Close()
		if trResp.StatusCode == 200 {
			var tr struct {
				DLInfoSpeed      int64  `json:"dl_info_speed"`
				UPInfoSpeed      int64  `json:"up_info_speed"`
				DLInfoData       int64  `json:"dl_info_data"`
				UPInfoData       int64  `json:"up_info_data"`
				DHTNodes         int64  `json:"dht_nodes"`
				ConnectionStatus string `json:"connection_status"`
			}
			if json.NewDecoder(io.LimitReader(trResp.Body, 16384)).Decode(&tr) == nil {
				st.DLSpeed = tr.DLInfoSpeed
				st.UPSpeed = tr.UPInfoSpeed
				st.DLTotal = tr.DLInfoData
				st.UPTotal = tr.UPInfoData
				st.DHTNodes = tr.DHTNodes
				st.ConnectionStatus = tr.ConnectionStatus
			}
		}
	}

	if listResp, err := client.Get(base + "/api/v2/torrents/info"); err == nil {
		defer listResp.Body.Close()
		if listResp.StatusCode == 200 {
			var items []struct {
				State string `json:"state"`
			}
			if json.NewDecoder(io.LimitReader(listResp.Body, 4*1024*1024)).Decode(&items) == nil {
				st.TorrentsTotal = len(items)
				for _, it := range items {
					switch it.State {
					case "downloading", "metaDL", "forcedDL", "stalledDL", "checkingDL", "allocating", "queuedDL":
						st.TorrentsDownloading++
					case "uploading", "forcedUP", "stalledUP", "checkingUP", "queuedUP":
						st.TorrentsSeeding++
					case "pausedDL", "pausedUP", "stoppedDL", "stoppedUP":
						st.TorrentsPaused++
					}
				}
			}
		}
	}
}

func (m *Manager) InstallQB(opts QBInstallOpts, appendLog func(string)) error {
	entry, err := ValidateQBInstall(&opts, runtime.GOARCH)
	if err != nil {
		return err
	}

	pass := opts.Password
	if pass == "" {
		pass = m.st.GetSetting(passKeyQB)
	}
	if pass == "" {
		pass = vault.RandomHex(8)
	}

	prevMeta, _ := m.loadQBMeta()
	host := DetectSeedboxHost(opts.DownloadDir)
	totalMem := hostTotalMemMiB()
	tuning := ResolveQBTuningParams(opts.TuningProfile, entry.QBVersion, entry.LTVersion, totalMem, host)
	sysTuned := prevMeta.SystemTuned || opts.ApplySystemTuning

	if runtime.GOOS != "linux" {
		appendLog(fmt.Sprintf("[win-mock] Deploying qBittorrent %s (%s) on :%d (profile=%s, cache=%dMiB, aio=%d, buf=%d/%d/%d%%)\n",
			opts.QBVersion, opts.LTVersion, opts.WebPort, tuning.ResolvedProfile, opts.CacheMiB,
			tuning.AsyncIOThreads, tuning.SendBufferLowWatermark, tuning.SendBufferWatermark, tuning.SendBufferWatermarkFactor))
		if opts.ApplySystemTuning {
			_ = ApplySeedboxSystemTuning(opts.DownloadDir, host, tuning.ResolvedProfile, totalMem, []int{opts.WebPort, opts.IncomingPort}, appendLog)
		}
		_ = m.saveQBMeta(qbMeta{
			Version:         opts.QBVersion,
			LTVersion:       opts.LTVersion,
			WebPort:         opts.WebPort,
			IncomingPort:    opts.IncomingPort,
			Username:        opts.Username,
			DownloadDir:     opts.DownloadDir,
			CacheMiB:        opts.CacheMiB,
			TuningProfile:   tuning.RequestedProfile,
			ResolvedProfile: tuning.ResolvedProfile,
			SystemTuned:     sysTuned,
			InstalledAt:     time.Now().Unix(),
		})
		_ = m.st.SetSetting(passKeyQB, pass, true)
		appendLog("[win-mock] qBittorrent deployed\n")
		return nil
	}

	appendLog(fmt.Sprintf("Deploying qBittorrent %s (libtorrent %s, arch %s)...\n", entry.QBVersion, entry.LTVersion, entry.Arch))
	if err := exec.Command("id", "-u", "qbittorrent").Run(); err != nil {
		appendLog("Creating system user qbittorrent...\n")
		if err := tasks.RunCmdStream("useradd", []string{
			"--system", "--home-dir", qbHomeDir, "--create-home", "--shell", "/usr/sbin/nologin", "qbittorrent",
		}, appendLog); err != nil {
			return fmt.Errorf("create qbittorrent user: %w", err)
		}
	}

	if err := os.MkdirAll(filepath.Dir(qbConfPath), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(opts.DownloadDir, 0o755); err != nil {
		return err
	}

	rawURL := entry.DownloadURL()
	urls := []string{rawURL}
	if m.st.GetSetting("network_region") == "cn" {
		urls = []string{"https://ghfast.top/" + rawURL, rawURL}
	}
	tmpFile, err := os.CreateTemp("", "panel-qb-*.dl")
	if err != nil {
		return err
	}
	tmpBin := tmpFile.Name()
	_ = tmpFile.Close()
	defer os.Remove(tmpBin)
	if err := m.downloadFileVerified(urls, tmpBin, entry.SHA256, appendLog); err != nil {
		return err
	}

	_ = exec.Command("systemctl", "stop", "qbittorrent-nox").Run()

	if err := copyFileAtomic(tmpBin, qbBinaryPath, 0o755); err != nil {
		return fmt.Errorf("install binary: %w", err)
	}
	_ = os.Remove(qbSymlinkPath)
	_ = os.Symlink(qbBinaryPath, qbSymlinkPath)

	passLine, err := HashQBPassword(entry.Family, pass)
	if err != nil {
		return err
	}
	confText := RenderQBConfigTuned(entry.Family, entry.QBVersion, opts, passLine, tuning)
	if err := os.WriteFile(qbConfPath, []byte(confText), 0o600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	appendLog(fmt.Sprintf("Wrote config %s (family=%s, profile=%s, web_port=%d, cache=%dMiB, aio=%d, send_buf=%d/%d/%d%%, auth_whitelist=%s)\n",
		qbConfPath, entry.Family, tuning.ResolvedProfile, opts.WebPort, opts.CacheMiB,
		tuning.AsyncIOThreads, tuning.SendBufferLowWatermark, tuning.SendBufferWatermark, tuning.SendBufferWatermarkFactor, qbAuthSubnetList))

	unitText := fmt.Sprintf(`[Unit]
Description=qBittorrent-nox daemon (managed by Panel)
After=network-online.target nss-lookup.target
Wants=network-online.target

[Service]
Type=simple
User=qbittorrent
Group=qbittorrent
Environment=HOME=%s
Environment=XDG_CONFIG_HOME=%s/.config
Environment=XDG_DATA_HOME=%s/.local/share
Environment=XDG_CACHE_HOME=%s/.cache
WorkingDirectory=%s
ExecStart=%s
LimitNOFILE=1048576
TimeoutStopSec=30
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
`, qbHomeDir, qbHomeDir, qbHomeDir, qbHomeDir, qbHomeDir, qbBinaryPath)
	if err := os.WriteFile(qbUnitPath, []byte(unitText), 0o644); err != nil {
		return fmt.Errorf("write systemd unit: %w", err)
	}

	if opts.ApplySystemTuning {
		if err := ApplySeedboxSystemTuning(opts.DownloadDir, host, tuning.ResolvedProfile, totalMem, []int{opts.WebPort, opts.IncomingPort}, appendLog); err != nil {
			appendLog(fmt.Sprintf("Warning: Seedbox system tuning returned error: %v\n", err))
		}
	}

	if err := tasks.RunCmdStream("chown", []string{"-R", "qbittorrent:qbittorrent", qbHomeDir, opts.DownloadDir}, appendLog); err != nil {
		return fmt.Errorf("chown dirs: %w", err)
	}
	if err := tasks.RunCmdStream("systemctl", []string{"daemon-reload"}, appendLog); err != nil {
		return err
	}
	if err := tasks.RunCmdStream("systemctl", []string{"enable", "--now", "qbittorrent-nox"}, appendLog); err != nil {
		return err
	}

	if err := m.saveQBMeta(qbMeta{
		Version:         entry.QBVersion,
		LTVersion:       entry.LTVersion,
		WebPort:         opts.WebPort,
		IncomingPort:    opts.IncomingPort,
		Username:        opts.Username,
		DownloadDir:     opts.DownloadDir,
		CacheMiB:        opts.CacheMiB,
		TuningProfile:   tuning.RequestedProfile,
		ResolvedProfile: tuning.ResolvedProfile,
		SystemTuned:     sysTuned,
		InstalledAt:     time.Now().Unix(),
	}); err != nil {
		return err
	}
	if err := m.st.SetSetting(passKeyQB, pass, true); err != nil {
		return err
	}

	// Probe WebUI + API auth cleanly
	appendLog(fmt.Sprintf("Probing qBittorrent WebUI on 127.0.0.1:%d...\n", opts.WebPort))
	probeOK := false
	for i := 0; i < 8; i++ {
		st := &QBStatus{Running: true, WebPort: opts.WebPort, Username: opts.Username}
		m.queryQBWebAPI(st, pass)
		if st.APIOK {
			probeOK = true
			break
		}
		time.Sleep(1 * time.Second)
	}
	if probeOK {
		appendLog("WebUI login check: OK\n")
	} else {
		appendLog("Warning: WebUI API login probe did not return Ok. within 8s (service may still be initializing)\n")
	}
	appendLog("qBittorrent deployment finished.\n")
	return nil
}

func copyFileAtomic(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

func (m *Manager) ActionQB(action string) error {
	switch action {
	case "start", "stop", "restart":
	default:
		return fmt.Errorf("invalid action: %s", action)
	}
	if runtime.GOOS != "linux" {
		return nil
	}
	out, err := exec.Command("systemctl", action, "qbittorrent-nox").CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (m *Manager) UninstallQB(purgeData bool, appendLog func(string)) error {
	meta, hasMeta := m.loadQBMeta()
	if runtime.GOOS != "linux" {
		appendLog(fmt.Sprintf("[win-mock] Uninstalling qBittorrent (purge_data=%v)\n", purgeData))
		_, _ = m.st.DB.Exec(`DELETE FROM settings WHERE key IN (?, ?)`, metaKeyQB, passKeyQB)
		return nil
	}

	appendLog("Stopping qbittorrent-nox service...\n")
	_ = exec.Command("systemctl", "stop", "qbittorrent-nox").Run()
	_ = exec.Command("systemctl", "disable", "qbittorrent-nox").Run()
	_ = os.Remove(qbUnitPath)
	_ = exec.Command("systemctl", "daemon-reload").Run()
	_ = os.Remove(qbBinaryPath)
	_ = os.Remove(qbSymlinkPath)

	if purgeData {
		appendLog(fmt.Sprintf("Purging config directory %s...\n", qbHomeDir))
		_ = os.RemoveAll(qbHomeDir)
		if hasMeta && meta.DownloadDir != "" {
			if cleanDir, err := validateSafeAbsPath(meta.DownloadDir); err == nil && cleanDir != qbHomeDir {
				appendLog(fmt.Sprintf("Purging download directory %s...\n", cleanDir))
				_ = os.RemoveAll(cleanDir)
			}
		}
	}

	_, _ = m.st.DB.Exec(`DELETE FROM settings WHERE key IN (?, ?)`, metaKeyQB, passKeyQB)
	appendLog("qBittorrent uninstalled.\n")
	return nil
}

func (m *Manager) LogsQB() (string, error) {
	if runtime.GOOS != "linux" {
		return "[win-mock] qbittorrent-nox journal logs unavailable on Windows", nil
	}
	out, err := exec.Command("journalctl", "-u", "qbittorrent-nox", "-n", "150", "--no-pager").CombinedOutput()
	return string(out), err
}

func (m *Manager) RevealQBPassword() (string, error) {
	pw := m.st.GetSetting(passKeyQB)
	if pw == "" {
		return "", errors.New("no stored password for qBittorrent")
	}
	return pw, nil
}

