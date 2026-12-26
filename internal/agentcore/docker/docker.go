package docker

import (
	"bytes"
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

	"panel/internal/provider"
	"panel/internal/store"
)

type PortSpec struct {
	HostIP        string `json:"host_ip"`
	HostPort      int    `json:"host_port"`
	ContainerPort int    `json:"container_port"`
	Protocol      string `json:"protocol"`
}

type NetworkSpec struct {
	Network    string `json:"network"`
	MacAddress string `json:"mac_address"`
	IPv4       string `json:"ipv4"`
	IPv6       string `json:"ipv6"`
}

type MountSpec struct {
	Type     string `json:"type"`
	Source   string `json:"source"`
	Target   string `json:"target"`
	ReadOnly bool   `json:"read_only"`
}

type ExtraHostSpec struct {
	Hostname string `json:"hostname"`
	IP       string `json:"ip"`
}

type ResourcesSpec struct {
	NanoCPUs     int64 `json:"nano_cpus"`
	CPUShares    int64 `json:"cpu_shares"`
	MemoryBytes  int64 `json:"memory_bytes"`
	ShmSizeBytes int64 `json:"shm_size_bytes"`
}

type RestartPolicySpec struct {
	Name              string `json:"name"`
	MaximumRetryCount int    `json:"maximum_retry_count"`
}

type ContainerCreateSpec struct {
	Name            string            `json:"name"`
	Image           string            `json:"image"`
	ForcePull       bool              `json:"force_pull"`
	AutoRemove      bool              `json:"auto_remove"`
	PublishAllPorts bool              `json:"publish_all_ports"`
	Ports           []PortSpec        `json:"ports"`
	Networks        []NetworkSpec     `json:"networks"`
	Mounts          []MountSpec       `json:"mounts"`
	ExtraHosts      []ExtraHostSpec   `json:"extra_hosts"`
	Entrypoint      []string          `json:"entrypoint"`
	Command         []string          `json:"command"`
	WorkingDir      string            `json:"working_dir"`
	User            string            `json:"user"`
	OpenStdin       bool              `json:"open_stdin"`
	TTY             bool              `json:"tty"`
	Privileged      bool              `json:"privileged"`
	Resources       ResourcesSpec     `json:"resources"`
	Env             []string          `json:"env"`
	Labels          map[string]string `json:"labels"`
	RestartPolicy   RestartPolicySpec `json:"restart_policy"`
	CapAdd          []string          `json:"cap_add"`
	Devices         []string          `json:"devices"`
	GPUs            string            `json:"gpus"`
	PurgeMounts     []string          `json:"purge_mounts,omitempty"`
}

type ContainerSummary struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Image  string `json:"image"`
	State  string `json:"state"`
	Status string `json:"status"`
	Ports  string `json:"ports"`
}

type InspectInfo struct {
	ID         string              `json:"id"`
	Name       string              `json:"name"`
	Running    bool                `json:"running"`
	AutoRemove bool                `json:"auto_remove"`
	Spec       ContainerCreateSpec `json:"spec"`
}

var (
	ErrContainerNotFound = errors.New("container not found")
	reContainerRef       = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)
	reVolumeName         = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)
)

func validateSafeDockerPurgeDir(p string) (string, error) {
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
	case "/", "/bin", "/boot", "/dev", "/etc", "/home", "/lib", "/lib64", "/opt", "/proc", "/root", "/run", "/sbin", "/sys", "/tmp", "/usr", "/var", "/var/lib", "/var/run", "/opt/panel", "/var/lib/panel", "/media", "/mnt", "/srv", "/data":
		return "", fmt.Errorf("refusing system or broad root directory for purge: %s", cleaned)
	}
	return cleaned, nil
}

func removeDockerDirEntries(dir string) error {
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

func purgeDockerDirContents(rawDir string) error {
	cleanDir, err := validateSafeDockerPurgeDir(rawDir)
	if err != nil {
		return err
	}
	return removeDockerDirEntries(cleanDir)
}

func validatePurgeMounts(spec ContainerCreateSpec) (bindDirs []string, volumes []string, err error) {
	if len(spec.PurgeMounts) == 0 {
		return nil, nil, nil
	}
	seen := make(map[string]bool, len(spec.PurgeMounts))
	for _, raw := range spec.PurgeMounts {
		src := strings.TrimSpace(raw)
		if src == "" || seen[src] {
			continue
		}
		seen[src] = true
		var matched *MountSpec
		for i := range spec.Mounts {
			ms := &spec.Mounts[i]
			mSrc := strings.TrimSpace(ms.Source)
			if mSrc == src || (strings.HasPrefix(src, "/") && strings.HasPrefix(mSrc, "/") && path.Clean(mSrc) == path.Clean(src)) {
				matched = ms
				break
			}
		}
		if matched == nil {
			return nil, nil, fmt.Errorf("purge mount %q does not match any configured mount", src)
		}
		if matched.ReadOnly {
			return nil, nil, fmt.Errorf("refusing to purge read-only mount %q", src)
		}
		if strings.HasPrefix(src, "/") || strings.EqualFold(matched.Type, "bind") {
			cleanDir, cerr := validateSafeDockerPurgeDir(src)
			if cerr != nil {
				return nil, nil, fmt.Errorf("purge mount %q: %w", src, cerr)
			}
			bindDirs = append(bindDirs, cleanDir)
		} else if reVolumeName.MatchString(src) {
			volumes = append(volumes, src)
		} else {
			return nil, nil, fmt.Errorf("invalid purge mount/volume name %q", src)
		}
	}
	return bindDirs, volumes, nil
}

func ValidateContainerRef(id string) (string, error) {
	s := strings.TrimSpace(id)
	if !reContainerRef.MatchString(s) {
		return "", fmt.Errorf("invalid container identifier: %q", id)
	}
	return s, nil
}

type ImageSummary struct {
	ID      string   `json:"id"`
	Tags    []string `json:"tags"`
	Size    int64    `json:"size"`
	Created int64    `json:"created"`
}

type Manager struct {
	prov provider.OSProvider
	st   *store.Store
}

func NewManager(prov provider.OSProvider, st *store.Store) *Manager {
	return &Manager{prov: prov, st: st}
}

func (m *Manager) Available() bool {
	return m.prov.DockerAvailable()
}

func (m *Manager) apiReq(method, path string, body any) ([]byte, int, error) {
	if runtime.GOOS == "windows" {
		return nil, 0, errors.New("use cli on windows")
	}
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, "http://docker"+path, r)
	if err != nil {
		return nil, 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := m.prov.DockerHTTPClient().Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return out, resp.StatusCode, nil
}

func (m *Manager) ListContainers() ([]ContainerSummary, error) {
	if !m.Available() {
		return []ContainerSummary{}, nil
	}
	if runtime.GOOS == "windows" {
		out, err := exec.Command("docker", "ps", "-a", "--format", "{{.ID}}|{{.Names}}|{{.Image}}|{{.State}}|{{.Status}}|{{.Ports}}").Output()
		if err != nil {
			return []ContainerSummary{}, nil
		}
		var list []ContainerSummary
		for _, ln := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			p := strings.SplitN(ln, "|", 6)
			if len(p) == 6 {
				list = append(list, ContainerSummary{ID: p[0], Name: p[1], Image: p[2], State: p[3], Status: p[4], Ports: p[5]})
			}
		}
		return list, nil
	}
	b, code, err := m.apiReq("GET", "/containers/json?all=true", nil)
	if err != nil || code >= 400 {
		return nil, fmt.Errorf("docker list containers failed (%d): %v", code, err)
	}
	var raw []struct {
		ID     string   `json:"Id"`
		Names  []string `json:"Names"`
		Image  string   `json:"Image"`
		State  string   `json:"State"`
		Status string   `json:"Status"`
		Ports  []struct {
			IP          string `json:"IP"`
			PrivatePort int    `json:"PrivatePort"`
			PublicPort  int    `json:"PublicPort"`
			Type        string `json:"Type"`
		} `json:"Ports"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, err
	}
	out := make([]ContainerSummary, 0, len(raw))
	for _, c := range raw {
		nm := ""
		if len(c.Names) > 0 {
			nm = strings.TrimPrefix(c.Names[0], "/")
		}
		var ps []string
		for _, pt := range c.Ports {
			if pt.PublicPort > 0 {
				ps = append(ps, fmt.Sprintf("%d:%d/%s", pt.PublicPort, pt.PrivatePort, pt.Type))
			} else {
				ps = append(ps, fmt.Sprintf("%d/%s", pt.PrivatePort, pt.Type))
			}
		}
		id := c.ID
		if len(id) > 12 {
			id = id[:12]
		}
		out = append(out, ContainerSummary{
			ID:     id,
			Name:   nm,
			Image:  c.Image,
			State:  c.State,
			Status: c.Status,
			Ports:  strings.Join(ps, ", "),
		})
	}
	return out, nil
}

func (m *Manager) ContainerAction(id, action string) error {
	cleanID, err := ValidateContainerRef(id)
	if err != nil {
		return err
	}
	id = cleanID
	switch action {
	case "start", "stop", "restart", "pause", "unpause":
	default:
		return errors.New("unsupported action")
	}
	if runtime.GOOS == "windows" {
		return exec.Command("docker", action, id).Run()
	}
	b, code, err := m.apiReq("POST", "/containers/"+id+"/"+action, nil)
	if err != nil {
		return err
	}
	if code >= 400 && code != 304 {
		return fmt.Errorf("docker %s failed: %s", action, string(b))
	}
	return nil
}

func (m *Manager) RemoveContainer(id string, force, removeVolumes bool) error {
	cleanID, err := ValidateContainerRef(id)
	if err != nil {
		return err
	}
	id = cleanID
	if runtime.GOOS == "windows" {
		args := []string{"rm"}
		if force {
			args = append(args, "-f")
		}
		if removeVolumes {
			args = append(args, "-v")
		}
		args = append(args, id)
		return exec.Command("docker", args...).Run()
	}
	q := fmt.Sprintf("/containers/%s?force=%t&v=%t", id, force, removeVolumes)
	b, code, err := m.apiReq("DELETE", q, nil)
	if err != nil {
		return err
	}
	if code >= 400 {
		return fmt.Errorf("docker rm failed: %s", string(b))
	}
	return nil
}

func (m *Manager) ContainerLogs(id string, tail int) (string, error) {
	cleanID, err := ValidateContainerRef(id)
	if err != nil {
		return "", err
	}
	if tail <= 0 {
		tail = 200
	}
	out, err := exec.Command("docker", "logs", "--tail", strconv.Itoa(tail), cleanID).CombinedOutput()
	return string(out), err
}

func (m *Manager) ListImages() ([]ImageSummary, error) {
	if !m.Available() {
		return []ImageSummary{}, nil
	}
	if runtime.GOOS == "windows" {
		out, err := exec.Command("docker", "images", "--format", "{{.ID}}|{{.Repository}}:{{.Tag}}|{{.Size}}").Output()
		if err != nil {
			return []ImageSummary{}, nil
		}
		var list []ImageSummary
		for _, ln := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			p := strings.SplitN(ln, "|", 3)
			if len(p) == 3 {
				list = append(list, ImageSummary{ID: p[0], Tags: []string{p[1]}})
			}
		}
		return list, nil
	}
	b, code, err := m.apiReq("GET", "/images/json", nil)
	if err != nil {
		return []ImageSummary{}, err
	}
	if code >= 400 {
		return []ImageSummary{}, fmt.Errorf("docker images (%d): %s", code, strings.TrimSpace(string(b)))
	}
	var raw []struct {
		ID       string   `json:"Id"`
		RepoTags []string `json:"RepoTags"`
		Size     int64    `json:"Size"`
		Created  int64    `json:"Created"`
	}
	_ = json.Unmarshal(b, &raw)
	out := make([]ImageSummary, 0, len(raw))
	for _, im := range raw {
		id := strings.TrimPrefix(im.ID, "sha256:")
		if len(id) > 12 {
			id = id[:12]
		}
		out = append(out, ImageSummary{ID: id, Tags: im.RepoTags, Size: im.Size, Created: im.Created})
	}
	return out, nil
}

func (m *Manager) Prune() (string, error) {
	out, err := exec.Command("docker", "system", "prune", "-f").CombinedOutput()
	return string(out), err
}

var dockerDaemonMu sync.Mutex

func parseDockerMem(raw string) int64 {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		return 0
	}
	mult := int64(1)
	v = strings.TrimSuffix(v, "b")
	switch {
	case strings.HasSuffix(v, "g"):
		mult = 1024 * 1024 * 1024
		v = strings.TrimSuffix(v, "g")
	case strings.HasSuffix(v, "m"):
		mult = 1024 * 1024
		v = strings.TrimSuffix(v, "m")
	case strings.HasSuffix(v, "k"):
		mult = 1024
		v = strings.TrimSuffix(v, "k")
	}
	if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && f > 0 {
		return int64(f * float64(mult))
	}
	return 0
}

func (m *Manager) ReadDaemonMirrors() []string {
	if runtime.GOOS != "linux" {
		return []string{}
	}
	dockerDaemonMu.Lock()
	defer dockerDaemonMu.Unlock()
	b, err := os.ReadFile("/etc/docker/daemon.json")
	if err != nil {
		return []string{}
	}
	var cfg struct {
		Mirrors []string `json:"registry-mirrors"`
	}
	if json.Unmarshal(b, &cfg) != nil || cfg.Mirrors == nil {
		return []string{}
	}
	return cfg.Mirrors
}

func (m *Manager) WriteDaemonMirrors(mirrors []string) error {
	_, err := m.WriteDaemonMirrorsOpt(mirrors, true)
	return err
}

// UpdateContainerResources applies live CPU and memory limits via `docker update`.
func (m *Manager) UpdateContainerResources(id string, nanoCPUs, memoryBytes int64) error {
	cleanID, err := ValidateContainerRef(id)
	if err != nil {
		return err
	}
	if nanoCPUs < 0 || memoryBytes < 0 {
		return errors.New("resource limits must be non-negative")
	}
	if !m.Available() || runtime.GOOS != "linux" {
		return nil
	}
	args := []string{"update"}
	if nanoCPUs > 0 {
		cpus := float64(nanoCPUs) / 1e9
		args = append(args, "--cpus", strconv.FormatFloat(cpus, 'f', 2, 64))
	} else {
		args = append(args, "--cpus", "0")
	}
	if memoryBytes > 0 {
		args = append(args, "--memory", strconv.FormatInt(memoryBytes, 10), "--memory-swap", "-1")
	} else {
		args = append(args, "--memory", "0", "--memory-swap", "0")
	}
	args = append(args, cleanID)
	if out, err := exec.Command("docker", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("docker update failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	return nil
}

func (m *Manager) WriteDaemonMirrorsOpt(mirrors []string, reload bool) (bool, error) {
	if runtime.GOOS != "linux" {
		return false, nil
	}
	dockerDaemonMu.Lock()
	defer dockerDaemonMu.Unlock()
	_ = os.MkdirAll("/etc/docker", 0o755)
	cfgPath := "/etc/docker/daemon.json"
	cfg := map[string]any{}
	if b, err := os.ReadFile(cfgPath); err == nil {
		_ = json.Unmarshal(b, &cfg)
	}
	if len(mirrors) == 0 {
		delete(cfg, "registry-mirrors")
	} else {
		cfg["registry-mirrors"] = mirrors
	}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	if err := os.WriteFile(cfgPath, b, 0o644); err != nil {
		return false, err
	}
	if reload {
		if err := exec.Command("systemctl", "reload-or-restart", "docker").Run(); err == nil {
			return true, nil
		}
	}
	return false, nil
}

// SaveAndRunStack writes docker-compose.yml and decrypted .env (0600) and runs action.
