package tools

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	QBVersion string
	LTVersion string
	Arch      string
	Family    string
	SHA256    string
}

// QBManifest holds all 34 verified qbittorrent-nox builds (17 QB/libtorrent pairs x amd64/arm64).
var QBManifest = []QBManifestEntry{
	{QBVersion: "4.1.9.1", LTVersion: "1_1_14", Arch: "amd64", Family: "legacy_41", SHA256: "b2bfaf0fc31f87ceafff276f004a81ed6179373b84cebf047eb7def9a222e500"},
	{QBVersion: "4.1.9.1", LTVersion: "1_1_14", Arch: "arm64", Family: "legacy_41", SHA256: "2f2376dfc1bf3a4645cc1c7b498ff2f0b18a22a73cd15385171bee0a5649029a"},
	{QBVersion: "4.2.5", LTVersion: "v1.2.20", Arch: "amd64", Family: "classic_pbkdf2", SHA256: "56dee662be42f272e470236b51449c3e9ecb858280901c546f2c0aa42e071a65"},
	{QBVersion: "4.2.5", LTVersion: "v1.2.20", Arch: "arm64", Family: "classic_pbkdf2", SHA256: "63c55d832cf981594455225ff7946345422f3aaeddbae364bd111a7eac8b4ecc"},
	{QBVersion: "4.3.9", LTVersion: "v1.2.20", Arch: "amd64", Family: "classic_pbkdf2", SHA256: "3dabfe162c9177570caa0eddc97b96e82a71c34199f71346c948c97801000b5e"},
	{QBVersion: "4.3.9", LTVersion: "v1.2.20", Arch: "arm64", Family: "classic_pbkdf2", SHA256: "54c398da5b7e33d2c997515805fe183a2dd5b41d32fcae22c5c77042f3a07894"},
	{QBVersion: "4.4.5", LTVersion: "v1.2.20", Arch: "amd64", Family: "modern_pbkdf2", SHA256: "ef2cf244df72022ea35f4eb70295cf532ca52776d04bbfe44e90fefb74594e5e"},
	{QBVersion: "4.4.5", LTVersion: "v1.2.20", Arch: "arm64", Family: "modern_pbkdf2", SHA256: "933dd0d0519f7316062dbc0a022fde7dd85588cae07abba72bea8ac47207ea6a"},
	{QBVersion: "4.4.5", LTVersion: "v2.0.16", Arch: "amd64", Family: "modern_pbkdf2", SHA256: "9ecdead093d83d8459fd77cbb4488f4ea69982211735f2b2f5464b251480fe7a"},
	{QBVersion: "4.4.5", LTVersion: "v2.0.16", Arch: "arm64", Family: "modern_pbkdf2", SHA256: "a29f59871d5d0ae50063799ed431f25715953dbf0bd53d612896a2ad0a9640c3"},
	{QBVersion: "4.5.5", LTVersion: "v1.2.20", Arch: "amd64", Family: "modern_pbkdf2", SHA256: "cb1a5cfd9c647e3ddd393b1b4c96835927ec925ae19248dbb0f7976bd29a0b06"},
	{QBVersion: "4.5.5", LTVersion: "v1.2.20", Arch: "arm64", Family: "modern_pbkdf2", SHA256: "3229b2c926c70744613f9071a11f40c22a789fd9d57be09c462909e174b46078"},
	{QBVersion: "4.5.5", LTVersion: "v2.0.16", Arch: "amd64", Family: "modern_pbkdf2", SHA256: "d33fc6e1297bcea33c99283262a10035f11898e64cb2ed4ad0beed8a26eab668"},
	{QBVersion: "4.5.5", LTVersion: "v2.0.16", Arch: "arm64", Family: "modern_pbkdf2", SHA256: "97b4f57fdf93469e7c75ac7a3219e2a0c0f9bbe19b650ec6600b31884ec1521a"},
	{QBVersion: "4.6.7", LTVersion: "v1.2.20", Arch: "amd64", Family: "modern_pbkdf2", SHA256: "3961ff136886f13332672d3aa63599ec45f929739e7ac9c36fe9a3fde39c85fb"},
	{QBVersion: "4.6.7", LTVersion: "v1.2.20", Arch: "arm64", Family: "modern_pbkdf2", SHA256: "583e2afe3c79ec70be78aec84ef1bfa40024dae3c27858e39f96610f21ab570a"},
	{QBVersion: "4.6.7", LTVersion: "v2.0.16", Arch: "amd64", Family: "modern_pbkdf2", SHA256: "815c76d635d1e733130bf968307a496be1efc7e06badf684c0126a60baf4f959"},
	{QBVersion: "4.6.7", LTVersion: "v2.0.16", Arch: "arm64", Family: "modern_pbkdf2", SHA256: "25f9d47bdee467e76a990f328eb709c1df3b41bb231525d8b4183a50c6ed85ae"},
	{QBVersion: "5.0.5", LTVersion: "v1.2.20", Arch: "amd64", Family: "modern_pbkdf2", SHA256: "69c3e1bda813f77004515024b7026ad563ab804cb31d2fd03658297d4c4f7859"},
	{QBVersion: "5.0.5", LTVersion: "v1.2.20", Arch: "arm64", Family: "modern_pbkdf2", SHA256: "f52d46b46b8fa91c3ec3f9f8ebb4545523c4a65e4321fc3251415aa171c9dbd4"},
	{QBVersion: "5.0.5", LTVersion: "v2.0.16", Arch: "amd64", Family: "modern_pbkdf2", SHA256: "bf2ec2d905dded13bec9d32758812945749612ce72d23029883278eed4167bf9"},
	{QBVersion: "5.0.5", LTVersion: "v2.0.16", Arch: "arm64", Family: "modern_pbkdf2", SHA256: "5c7002db41a92fdff359cc67d693a35ecf2691f5bf89093dc6ca3c4e9e52f525"},
	{QBVersion: "5.1.4", LTVersion: "v1.2.20", Arch: "amd64", Family: "modern_pbkdf2", SHA256: "2151c9bfa2dd4452bd9a12c89a9e0038b2ec1a7aaa548cedf11e2e881ca47179"},
	{QBVersion: "5.1.4", LTVersion: "v1.2.20", Arch: "arm64", Family: "modern_pbkdf2", SHA256: "54381805055bc0dbd33cfeb08e6fd9e8c04c6754ead84a660415dcfb97586db0"},
	{QBVersion: "5.1.4", LTVersion: "v2.0.16", Arch: "amd64", Family: "modern_pbkdf2", SHA256: "713a7ba5a114f9f0270384b11628c714ff6f953d7b8b424e8c4416910cc86757"},
	{QBVersion: "5.1.4", LTVersion: "v2.0.16", Arch: "arm64", Family: "modern_pbkdf2", SHA256: "88c7527376982348ea2219d89ada4a1007e4ea8dc525f5e965491974c112ea5a"},
	{QBVersion: "5.2.4", LTVersion: "v1.2.20", Arch: "amd64", Family: "modern_pbkdf2", SHA256: "234041dc6c7736fac0f6d909dfbec599048d6d03201e1c6ab279c2cea6ff9399"},
	{QBVersion: "5.2.4", LTVersion: "v1.2.20", Arch: "arm64", Family: "modern_pbkdf2", SHA256: "e1ea93ab69029d779e20ab91aa76a5539150bc0576ea1010494f6bd3fbc31991"},
	{QBVersion: "5.2.4", LTVersion: "v2.0.16", Arch: "amd64", Family: "modern_pbkdf2", SHA256: "d6111f8b21c6f36d822c13b4316ea3fb355e0ca4fc3448281b1b495d8e5b8225"},
	{QBVersion: "5.2.4", LTVersion: "v2.0.16", Arch: "arm64", Family: "modern_pbkdf2", SHA256: "db2e35cabe06b787562c0c95ed91d114264627094fefdd6202d994eb98b23131"},
	{QBVersion: "5.3.1", LTVersion: "v1.2.20", Arch: "amd64", Family: "modern_pbkdf2", SHA256: "26edfda0667ea55105aebbb02aa82b22773b3c21a19940a861a72603932801ac"},
	{QBVersion: "5.3.1", LTVersion: "v1.2.20", Arch: "arm64", Family: "modern_pbkdf2", SHA256: "5b0063b24486148433393b059854f4a26e0eeafba6ff87553f527522aab9d996"},
	{QBVersion: "5.3.1", LTVersion: "v2.1.3", Arch: "amd64", Family: "modern_pbkdf2", SHA256: "989d7894bdd48aceb94757a8c1955a5a20a138d452865b6919fd6584cb2b700d"},
	{QBVersion: "5.3.1", LTVersion: "v2.1.3", Arch: "arm64", Family: "modern_pbkdf2", SHA256: "deb0de6152b88192c10a33825631c6c9e33cfba85f0e36211993d54807d0f2a4"},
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
