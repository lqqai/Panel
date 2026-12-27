package tools

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/mem"

	"panel/internal/server/proxyhttp"
	"panel/internal/store"
)

const (
	DefaultQBVersion   = "4.3.9"
	DefaultLTVersion   = "v1.2.20"
	DefaultVertexImage = "lswl/vertex:stable"
	QBManifestRef      = "6f2f83c436d73ac801053de8cb3910f6f57a9e1d"
	qbRawBase          = "https://raw.githubusercontent.com/jerry048/Dedicated-Seedbox/6f2f83c436d73ac801053de8cb3910f6f57a9e1d/Torrent%20Clients/qBittorrent"
)

const (
	metaKeyQB         = "tool_qb_meta"
	passKeyQB         = "tool_qb_pass"
	metaKeyVertex     = "tool_vertex_meta"
	passKeyVertex     = "tool_vertex_pass"
	qbBinaryPath      = "/usr/local/bin/qbittorrent-nox"
	qbSymlinkPath     = "/usr/bin/qbittorrent-nox"
	qbUnitPath        = "/etc/systemd/system/qbittorrent-nox.service"
	qbHomeDir         = "/opt/qbittorrent"
	qbConfPath        = "/opt/qbittorrent/.config/qBittorrent/qBittorrent.conf"
	defaultQBDownload = "/opt/qbittorrent/downloads"
	defaultVertexDir  = "/opt/vertex"
)

var (
	reUsername      = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,32}$`)
	reContainerName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,48}$`)
)

// QBManifestEntry describes a pinned static qbittorrent-nox build from Dedicated-Seedbox.
type QBManifestEntry struct {
	QBVersion string `json:"qb_version"`
	LTVersion string `json:"lt_version"`
	Arch      string `json:"arch"`
	Family    string `json:"family"`
	SHA256    string `json:"sha256"`
}

//go:embed qb_manifest.json
var qbManifestJSON []byte

// QBManifest holds all 34 verified qbittorrent-nox builds (17 QB/libtorrent pairs x amd64/arm64).
var QBManifest []QBManifestEntry

func init() {
	if err := json.Unmarshal(qbManifestJSON, &QBManifest); err != nil {
		panic("tools: invalid embedded qb_manifest.json: " + err.Error())
	}
}

var qbVersionOrder = []string{
	"4.1.9.1", "4.2.5", "4.3.9", "4.4.5", "4.5.5", "4.6.7", "5.0.5", "5.1.4", "5.2.4", "5.3.1",
}

// DownloadURL returns the pinned GitHub raw download URL for this manifest entry.
func (e QBManifestEntry) DownloadURL() string {
	archDir := "x86_64"
	if e.Arch == "arm64" {
		archDir = "ARM64"
	}
	return fmt.Sprintf("%s/%s/qBittorrent-%s%%20-%%20libtorrent-%s/qbittorrent-nox", qbRawBase, archDir, e.QBVersion, e.LTVersion)
}

type QBVersionSpec struct {
	Version            string   `json:"version"`
	LibtorrentVersions []string `json:"libtorrent_versions"`
	Family             string   `json:"family"`
	Recommended        bool     `json:"recommended,omitempty"`
}

type ToolsCatalog struct {
	QBVersions             []QBVersionSpec `json:"qb_versions"`
	DefaultQBVersion       string          `json:"default_qb_version"`
	DefaultLTVersion       string          `json:"default_lt_version"`
	DefaultVertexImage     string          `json:"default_vertex_image"`
	DefaultEmbyImage       string          `json:"default_emby_image"`
	DefaultQMediaSyncImage string          `json:"default_qmediasync_image"`
	DefaultEmbyNetwork     string          `json:"default_emby_network"`
	ManifestRef            string          `json:"manifest_ref"`
	Arch                   string          `json:"arch"`
}

type QBInstallOpts struct {
	QBVersion         string `json:"qb_version"`
	LTVersion         string `json:"libtorrent_version"`
	WebPort           int    `json:"web_port"`
	IncomingPort      int    `json:"incoming_port"`
	Username          string `json:"username"`
	Password          string `json:"password"`
	DownloadDir       string `json:"download_dir"`
	CacheMiB          int    `json:"cache_mib"`
	TuningProfile     string `json:"tuning_profile,omitempty"`
	ApplySystemTuning bool   `json:"apply_system_tuning,omitempty"`
}

type VertexInstallOpts struct {
	ContainerName      string `json:"container_name"`
	Image              string `json:"image"`
	Port               int    `json:"port"`
	DataDir            string `json:"data_dir"`
	Username           string `json:"username"`
	Password           string `json:"password"`
	TZ                 string `json:"tz"`
	RestoreZipURL      string `json:"restore_zip_url"`
	RestoreZipPassword string `json:"restore_zip_password"`
	PurgeData          bool   `json:"purge_data,omitempty"`
}

type qbMeta struct {
	Version         string `json:"version"`
	LTVersion       string `json:"libtorrent_version"`
	WebPort         int    `json:"web_port"`
	IncomingPort    int    `json:"incoming_port"`
	Username        string `json:"username"`
	DownloadDir     string `json:"download_dir"`
	CacheMiB        int    `json:"cache_mib"`
	TuningProfile   string `json:"tuning_profile,omitempty"`
	ResolvedProfile string `json:"resolved_profile,omitempty"`
	SystemTuned     bool   `json:"system_tuned,omitempty"`
	InstalledAt     int64  `json:"installed_at"`
}

type vertexMeta struct {
	ContainerName string `json:"container_name"`
	Image         string `json:"image"`
	Port          int    `json:"port"`
	DataDir       string `json:"data_dir"`
	Username      string `json:"username"`
	TZ            string `json:"tz"`
	InstalledAt   int64  `json:"installed_at"`
}

type QBStatus struct {
	Installed           bool    `json:"installed"`
	Running             bool    `json:"running"`
	ServiceState        string  `json:"service_state"`
	SubState            string  `json:"sub_state"`
	Version             string  `json:"version"`
	DetectedVersion     string  `json:"detected_version"`
	LTVersion           string  `json:"libtorrent_version"`
	WebPort             int     `json:"web_port"`
	IncomingPort        int     `json:"incoming_port"`
	Username            string  `json:"username"`
	DownloadDir         string  `json:"download_dir"`
	CacheMiB            int     `json:"cache_mib"`
	TuningProfile       string  `json:"tuning_profile,omitempty"`
	ResolvedProfile     string  `json:"resolved_profile,omitempty"`
	SystemTuned         bool    `json:"system_tuned"`
	PID                 int32   `json:"pid"`
	CPUPct              float64 `json:"cpu_pct"`
	MemBytes            uint64  `json:"mem_bytes"`
	Uptime              string  `json:"uptime"`
	InstalledAt         int64   `json:"installed_at"`
	HasPassword         bool    `json:"has_password"`
	APIOK               bool    `json:"api_ok"`
	DLSpeed             int64   `json:"dl_speed"`
	UPSpeed             int64   `json:"up_speed"`
	DLTotal             int64   `json:"dl_total"`
	UPTotal             int64   `json:"up_total"`
	DHTNodes            int64   `json:"dht_nodes"`
	ConnectionStatus    string  `json:"connection_status"`
	TorrentsTotal       int     `json:"torrents_total"`
	TorrentsDownloading int     `json:"torrents_downloading"`
	TorrentsSeeding     int     `json:"torrents_seeding"`
	TorrentsPaused      int     `json:"torrents_paused"`
}

type VertexStatus struct {
	Installed      bool    `json:"installed"`
	Running        bool    `json:"running"`
	ContainerState string  `json:"container_state"`
	ContainerName  string  `json:"container_name"`
	Image          string  `json:"image"`
	Port           int     `json:"port"`
	DataDir        string  `json:"data_dir"`
	Username       string  `json:"username"`
	TZ             string  `json:"tz"`
	CPUPct         float64 `json:"cpu_pct"`
	MemBytes       uint64  `json:"mem_bytes"`
	MemUsageText   string  `json:"mem_usage_text"`
	StartedAt      string  `json:"started_at"`
	InstalledAt    int64   `json:"installed_at"`
	HasPassword    bool    `json:"has_password"`
	HTTPOK         bool    `json:"http_ok"`
	HTTPStatus     int     `json:"http_status"`
}

type ToolsStatus struct {
	QB              QBStatus         `json:"qbittorrent"`
	Vertex          VertexStatus     `json:"vertex"`
	Emby            EmbyStatus       `json:"emby"`
	QMediaSync      QMediaSyncStatus `json:"qmediasync"`
	DockerInstalled bool             `json:"docker_installed"`
	DRIAvailable    bool             `json:"dri_available"`
	HostIP              string           `json:"host_ip"`
	TotalMemMiB         uint64           `json:"total_mem_mib"`
	RecommendedCacheMiB int              `json:"recommended_cache_mib"`
	DetectedProfile     string           `json:"detected_profile"`
	DetectedStorage     string           `json:"detected_storage"`
	DetectedLinkMbps    int              `json:"detected_link_mbps"`
	Arch                string           `json:"arch"`
}

// Manager manages qBittorrent, Vertex, NodeQuality, and iperf3 tools.
type Manager struct {
	st         *store.Store
	nqMu       sync.Mutex
	nqCancels  map[string]context.CancelFunc
	nqTargets  map[string]string
	ipfMu      sync.Mutex
	ipfCancels map[string]context.CancelFunc
	ipfSources map[string]string
	ipfSrvBusy map[string]bool
	ipfPubBusy bool
	ipfPubOnce sync.Once
	stopCh     chan struct{}
	stopOnce   sync.Once
}

func NewManager(st *store.Store) *Manager {
	m := &Manager{
		st:         st,
		nqCancels:  make(map[string]context.CancelFunc),
		nqTargets:  make(map[string]string),
		ipfCancels: make(map[string]context.CancelFunc),
		ipfSources: make(map[string]string),
		ipfSrvBusy: make(map[string]bool),
		stopCh:     make(chan struct{}),
	}
	m.MarkInterruptedNodeQualityRuns()
	m.MarkInterruptedIperf3Runs()
	return m
}

func (m *Manager) Stop() {
	m.stopOnce.Do(func() {
		if m.stopCh != nil {
			close(m.stopCh)
		}
	})
}

func normalizeArch(a string) string {
	switch a {
	case "amd64", "arm64":
		return a
	default:
		return "amd64"
	}
}

func LookupManifest(qbVersion, ltVersion, arch string) (QBManifestEntry, bool) {
	for _, e := range QBManifest {
		if e.QBVersion == qbVersion && e.LTVersion == ltVersion && e.Arch == arch {
			return e, true
		}
	}
	return QBManifestEntry{}, false
}

// Catalog returns all supported qBittorrent/libtorrent pairs and defaults.
func (m *Manager) Catalog() ToolsCatalog {
	arch := normalizeArch(runtime.GOARCH)
	specs := make([]QBVersionSpec, 0, len(qbVersionOrder))
	for _, ver := range qbVersionOrder {
		var lts []string
		family := ""
		for _, e := range QBManifest {
			if e.QBVersion == ver && e.Arch == arch {
				lts = append(lts, e.LTVersion)
				family = e.Family
			}
		}
		specs = append(specs, QBVersionSpec{
			Version:            ver,
			LibtorrentVersions: lts,
			Family:             family,
			Recommended:        ver == DefaultQBVersion,
		})
	}
	return ToolsCatalog{
		QBVersions:             specs,
		DefaultQBVersion:       DefaultQBVersion,
		DefaultLTVersion:       DefaultLTVersion,
		DefaultVertexImage:     DefaultVertexImage,
		DefaultEmbyImage:       DefaultEmbyImage,
		DefaultQMediaSyncImage: DefaultQMediaSyncImage,
		DefaultEmbyNetwork:     DefaultEmbyNetwork,
		ManifestRef:            QBManifestRef,
		Arch:                   runtime.GOARCH,
	}
}

func validateSafeAbsPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", errors.New("path is required")
	}
	if strings.ContainsAny(p, " \t\r\n;|&$`<>\"'\\") {
		return "", fmt.Errorf("path contains unsafe characters: %s", p)
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return "", fmt.Errorf("path traversal is not allowed: %s", p)
		}
	}
	cleaned := path.Clean(p)
	if !strings.HasPrefix(cleaned, "/") {
		return "", fmt.Errorf("path must be absolute: %s", p)
	}
	switch cleaned {
	case "/", "/bin", "/boot", "/dev", "/etc", "/home", "/lib", "/lib64", "/opt", "/proc", "/root", "/run", "/sbin", "/sys", "/tmp", "/usr", "/var":
		return "", fmt.Errorf("refusing system root directory: %s", cleaned)
	}
	return cleaned, nil
}

func validateSafePurgeDir(p string) (string, error) {
	cleaned, err := validateSafeAbsPath(p)
	if err != nil {
		return "", err
	}
	switch cleaned {
	case "/opt/panel", "/var/lib/panel", "/var/lib", "/var/run", "/media", "/mnt", "/srv", "/data":
		return "", fmt.Errorf("refusing broad/sensitive directory for purge: %s", cleaned)
	}
	return cleaned, nil
}

func isSameOrSubpath(parent, child string) bool {
	p := path.Clean(parent)
	c := path.Clean(child)
	return c == p || strings.HasPrefix(c, p+"/")
}

func removeDirEntries(dir string) error {
	fi, err := os.Lstat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to purge symlink: %s", dir)
	}
	if !fi.IsDir() {
		return fmt.Errorf("refusing to purge non-directory: %s", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
			return fmt.Errorf("remove %s: %w", filepath.Join(dir, entry.Name()), err)
		}
	}
	return nil
}

func purgeDirContents(rawDir string) error {
	cleanDir, err := validateSafePurgeDir(rawDir)
	if err != nil {
		return err
	}
	return removeDirEntries(cleanDir)
}

func validateNoShellMeta(val, field string) error {
	if strings.ContainsAny(val, " \t\r\n;|&$`<>\"'\\") {
		return fmt.Errorf("%s contains unsafe characters", field)
	}
	return nil
}

// ValidateQBInstall validates and fills defaults for qBittorrent deployment options.
func (m *Manager) localHostIP() string {
	var ip string
	_ = m.st.DB.QueryRow(`SELECT public_ip FROM nodes WHERE is_local=1 LIMIT 1`).Scan(&ip)
	return strings.TrimSpace(ip)
}

func dockerAvailable() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	if _, err := exec.LookPath("docker"); err != nil {
		return false
	}
	_, err := os.Stat("/var/run/docker.sock")
	return err == nil
}

// Status returns combined live telemetry for qBittorrent and Vertex.
func (m *Manager) Status() ToolsStatus {
	var totalMiB uint64
	if vm, err := mem.VirtualMemory(); err == nil && vm != nil {
		totalMiB = vm.Total / (1024 * 1024)
	}

	qbMetaVal, hasQBMeta := m.loadQBMeta()
	detectPath := qbMetaVal.DownloadDir
	if detectPath == "" {
		detectPath = defaultQBDownload
	}
	hostInfo := DetectSeedboxHost(detectPath)

	out := ToolsStatus{
		DockerInstalled:     dockerAvailable(),
		DRIAvailable:        driAvailable(),
		HostIP:              m.localHostIP(),
		TotalMemMiB:         totalMiB,
		RecommendedCacheMiB: RecommendedQBCacheMiB(totalMiB),
		DetectedProfile:     hostInfo.DetectedProfile,
		DetectedStorage:     hostInfo.StorageKind,
		DetectedLinkMbps:    hostInfo.LinkMbps,
		Arch:                runtime.GOARCH,
	}

	qbPass := m.st.GetSetting(passKeyQB)
	out.QB = QBStatus{
		Version:         qbMetaVal.Version,
		LTVersion:       qbMetaVal.LTVersion,
		WebPort:         qbMetaVal.WebPort,
		IncomingPort:    qbMetaVal.IncomingPort,
		Username:        qbMetaVal.Username,
		DownloadDir:     qbMetaVal.DownloadDir,
		CacheMiB:        qbMetaVal.CacheMiB,
		TuningProfile:   qbMetaVal.TuningProfile,
		ResolvedProfile: qbMetaVal.ResolvedProfile,
		SystemTuned:     qbMetaVal.SystemTuned,
		InstalledAt:     qbMetaVal.InstalledAt,
		HasPassword:     qbPass != "",
		ServiceState:    "not_installed",
	}

	vMetaVal, hasVMeta := m.loadVertexMeta()
	vPass := m.st.GetSetting(passKeyVertex)
	if !hasVMeta {
		vMetaVal.ContainerName = "vertex"
		vMetaVal.Image = DefaultVertexImage
		vMetaVal.Port = 3000
		vMetaVal.DataDir = defaultVertexDir
		vMetaVal.Username = "admin"
		vMetaVal.TZ = "Asia/Shanghai"
	}
	out.Vertex = VertexStatus{
		ContainerName:  vMetaVal.ContainerName,
		Image:          vMetaVal.Image,
		Port:           vMetaVal.Port,
		DataDir:        vMetaVal.DataDir,
		Username:       vMetaVal.Username,
		TZ:             vMetaVal.TZ,
		InstalledAt:    vMetaVal.InstalledAt,
		HasPassword:    vPass != "",
		ContainerState: "not_installed",
	}

	embySt, hasEmbyMeta := m.defaultEmbyStatus()
	out.Emby = embySt
	qmsSt, hasQMSMeta := m.defaultQMSStatus()
	out.QMediaSync = qmsSt

	if runtime.GOOS != "linux" {
		if hasQBMeta {
			out.QB.Installed = true
			out.QB.ServiceState = "stopped"
		}
		if hasVMeta {
			out.Vertex.Installed = true
			out.Vertex.ContainerState = "stopped"
		}
		if hasEmbyMeta {
			out.Emby.Installed = true
			out.Emby.ContainerState = "stopped"
		}
		if hasQMSMeta {
			out.QMediaSync.Installed = true
			out.QMediaSync.ContainerState = "stopped"
		}
		return out
	}

	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		m.fillQBStatus(&out.QB, qbPass)
	}()
	go func() {
		defer wg.Done()
		m.fillVertexStatus(&out.Vertex)
	}()
	go func() {
		defer wg.Done()
		m.fillEmbyStatus(&out.Emby)
	}()
	go func() {
		defer wg.Done()
		m.fillQMSStatus(&out.QMediaSync)
	}()
	wg.Wait()
	return out
}

func parseHumanMemBytes(s string) uint64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	var numStr strings.Builder
	var unitStr strings.Builder
	for _, r := range s {
		if (r >= '0' && r <= '9') || r == '.' {
			numStr.WriteRune(r)
		} else if r != ' ' {
			unitStr.WriteRune(r)
		}
	}
	val, err := strconv.ParseFloat(numStr.String(), 64)
	if err != nil {
		return 0
	}
	switch strings.ToLower(unitStr.String()) {
	case "b":
		return uint64(val)
	case "kib", "kb":
		return uint64(val * 1024)
	case "mib", "mb":
		return uint64(val * 1024 * 1024)
	case "gib", "gb":
		return uint64(val * 1024 * 1024 * 1024)
	default:
		return uint64(val)
	}
}

func parseSystemdTime(s string) (time.Time, error) {
	layouts := []string{
		"Mon 2006-01-02 15:04:05 MST",
		"Mon 2006-01-02 15:04:05 -0700",
		"2006-01-02 15:04:05 MST",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, strings.TrimSpace(s)); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New("unrecognized timestamp")
}

func formatDurationShort(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	secs := int64(d.Seconds())
	days := secs / 86400
	hours := (secs % 86400) / 3600
	mins := (secs % 3600) / 60
	if days > 0 {
		return fmt.Sprintf("%dd %dh", days, hours)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, mins)
	}
	return fmt.Sprintf("%dm", mins)
}

func (m *Manager) downloadFileVerified(urls []string, destPath, expectedSHA256 string, appendLog func(string)) error {
	client := proxyhttp.Client(m.st, 10*time.Minute)
	var lastErr error
	for _, u := range urls {
		if err := downloadSingleVerified(client, u, destPath, expectedSHA256, appendLog); err != nil {
			lastErr = err
			appendLog(err.Error() + "\n")
			continue
		}
		return nil
	}
	if lastErr == nil {
		lastErr = errors.New("all download URLs failed")
	}
	return lastErr
}

func downloadSingleVerified(client *http.Client, u, destPath, expectedSHA256 string, appendLog func(string)) error {
	appendLog(fmt.Sprintf("Downloading: %s\n", u))
	resp, err := client.Get(u)
	if err != nil {
		return fmt.Errorf("download error: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d from %s", resp.StatusCode, u)
	}

	f, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}

	h := sha256.New()
	mw := io.MultiWriter(f, h)
	buf := make([]byte, 64*1024)
	var total int64
	var nextLog int64 = 5 * 1024 * 1024
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := mw.Write(buf[:n]); werr != nil {
				f.Close()
				_ = os.Remove(destPath)
				return werr
			}
			total += int64(n)
			if total >= nextLog {
				appendLog(fmt.Sprintf("Downloaded %.1f MiB...\n", float64(total)/(1024*1024)))
				nextLog += 5 * 1024 * 1024
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			_ = os.Remove(destPath)
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(destPath)
		return err
	}

	gotSHA := hex.EncodeToString(h.Sum(nil))
	if expectedSHA256 != "" {
		if !strings.EqualFold(gotSHA, expectedSHA256) {
			_ = os.Remove(destPath)
			return fmt.Errorf("SHA-256 mismatch: expected %s, got %s", expectedSHA256, gotSHA)
		}
		appendLog(fmt.Sprintf("SHA-256 verified OK: %s (%.1f MiB)\n", gotSHA, float64(total)/(1024*1024)))
	} else {
		appendLog(fmt.Sprintf("Download complete (%.1f MiB)\n", float64(total)/(1024*1024)))
	}
	return nil
}

// InstallQB deploys or switches qBittorrent-nox using a pinned Dedicated-Seedbox static binary with SHA-256 verification.
