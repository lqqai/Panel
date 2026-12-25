// Package podman adds container-runtime abstraction (docker | podman) on top of the
// Docker-compatible HTTP API. It provides:
//   - node capability probing (rootful / rootless sockets, podman CLI, compose providers),
//   - preference resolution (auto | docker | podman, persisted in settings),
//   - a provider.OSProvider wrapper so the existing docker.Manager transparently talks to
//     the Podman compat socket when Podman is the active runtime (zero change for Docker).
package podman

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"panel/internal/agentcore/orchexec"
)

const (
	RuntimeDocker = "docker"
	RuntimePodman = "podman"

	PrefAuto = "auto"

	// SettingKey is the settings-table key storing the node's runtime preference.
	SettingKey = "container_runtime"

	RootfulPodmanSocket = "/run/podman/podman.sock"
)

var dockerSockets = []string{"/var/run/docker.sock", "/run/docker.sock"}

// Features are capability flags the UI uses to enable / hide runtime specific actions.
type Features struct {
	Containers      bool `json:"containers"`
	Images          bool `json:"images"`
	Volumes         bool `json:"volumes"`
	Networks        bool `json:"networks"`
	Compose         bool `json:"compose"`
	Swarm           bool `json:"swarm"`
	Pods            bool `json:"pods"`
	GenerateSystemd bool `json:"generate_systemd"`
	Quadlet         bool `json:"quadlet"`
}

// RuntimeInfo describes one container runtime found (or not) on the node.
type RuntimeInfo struct {
	Name       string   `json:"name"`
	Installed  bool     `json:"installed"`
	Available  bool     `json:"available"`
	Version    string   `json:"version,omitempty"`
	APIVersion string   `json:"api_version,omitempty"`
	Socket     string   `json:"socket,omitempty"`
	Rootless   bool     `json:"rootless"`
	CLIPath    string   `json:"cli_path,omitempty"`
	Compose    string   `json:"compose,omitempty"`
	Features   Features `json:"features"`
	// ReasonCode is a stable machine code when !Available: cli_missing, socket_not_found,
	// socket_not_active, daemon_unreachable, served_by_podman, unsupported_os, not_installed.
	ReasonCode string `json:"reason_code,omitempty"`
	Error      string `json:"error,omitempty"`
}

// Info is the aggregated node runtime picture returned by GET /api/v1/runtime/info.
type Info struct {
	OS              string        `json:"os"`
	Supported       bool          `json:"supported"`
	Preference      string        `json:"preference"`
	Active          string        `json:"active"`
	ActiveAvailable bool          `json:"active_available"`
	Fallback        bool          `json:"fallback"`
	Runtimes        []RuntimeInfo `json:"runtimes"`
}

// Probe injects every OS interaction so detection can be fixture-tested on any host.
type Probe struct {
	GOOS     string
	UID      int
	Getenv   func(string) string
	Exists   func(path string) bool
	LookPath func(name string) (string, error)
	Run      orchexec.Runner
	HTTPGet  func(ctx context.Context, socket, urlPath string) ([]byte, error)
}

// DefaultProbe returns the production probe.
func DefaultProbe() Probe {
	return Probe{
		GOOS:   runtime.GOOS,
		UID:    os.Getuid(),
		Getenv: os.Getenv,
		Exists: func(p string) bool {
			_, err := os.Stat(p)
			return err == nil
		},
		LookPath: exec.LookPath,
		Run:      orchexec.Exec,
		HTTPGet:  httpGetUnix,
	}
}

// NewSocketClient returns an http.Client that always dials the given unix socket.
func NewSocketClient(socket string, timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			MaxIdleConns:        16,
			MaxIdleConnsPerHost: 16,
			IdleConnTimeout:     60 * time.Second,
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", socket)
			},
		},
	}
}

func httpGetUnix(ctx context.Context, socket, urlPath string) ([]byte, error) {
	cli := NewSocketClient(socket, 4*time.Second)
	defer cli.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://d"+urlPath, nil)
	if err != nil {
		return nil, err
	}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("http %d", resp.StatusCode)
	}
	return body, nil
}

// ---------------------------------------------------------------- parsers

// ParseEngineVersion parses GET /version from a Docker-compatible API and tells Docker and
// Podman apart ("docker" | "podman").
func ParseEngineVersion(b []byte) (engine, version, apiVersion string, err error) {
	var raw struct {
		Version    string `json:"Version"`
		APIVersion string `json:"ApiVersion"`
		Platform   struct {
			Name string `json:"Name"`
		} `json:"Platform"`
		Components []struct {
			Name    string `json:"Name"`
			Version string `json:"Version"`
		} `json:"Components"`
	}
	if err = json.Unmarshal(b, &raw); err != nil {
		return "", "", "", fmt.Errorf("parse /version: %w", err)
	}
	engine = RuntimeDocker
	version = raw.Version
	if strings.Contains(strings.ToLower(raw.Platform.Name), "podman") {
		engine = RuntimePodman
	}
	for _, c := range raw.Components {
		if strings.Contains(strings.ToLower(c.Name), "podman") {
			engine = RuntimePodman
			if version == "" {
				version = c.Version
			}
		}
		if engine == RuntimeDocker && strings.EqualFold(c.Name, "Engine") && version == "" {
			version = c.Version
		}
	}
	if raw.Version == "" && len(raw.Components) == 0 && raw.APIVersion == "" {
		return "", "", "", errors.New("not a container engine /version payload")
	}
	return engine, version, raw.APIVersion, nil
}

// ParsePodmanInfo parses `podman info --format json`.
func ParsePodmanInfo(b []byte) (version string, rootless bool, socketPath string, socketExists bool, err error) {
	var raw struct {
		Host struct {
			Security struct {
				Rootless bool `json:"rootless"`
			} `json:"security"`
			RemoteSocket struct {
				Path   string `json:"path"`
				Exists bool   `json:"exists"`
			} `json:"remoteSocket"`
		} `json:"host"`
		Version struct {
			Version string `json:"Version"`
		} `json:"version"`
	}
	if err = json.Unmarshal(b, &raw); err != nil {
		return "", false, "", false, fmt.Errorf("parse podman info: %w", err)
	}
	sp := strings.TrimPrefix(raw.Host.RemoteSocket.Path, "unix://")
	return raw.Version.Version, raw.Host.Security.Rootless, sp, raw.Host.RemoteSocket.Exists, nil
}

var reVersionLine = regexp.MustCompile(`(?i)version\s+v?([0-9][0-9A-Za-z.+_-]*)`)

// ParseVersionLine extracts the version from `podman --version` ("podman version 4.9.3").
func ParseVersionLine(s string) string {
	if m := reVersionLine.FindStringSubmatch(s); len(m) == 2 {
		return m[1]
	}
	return ""
}

// VersionAtLeast compares dotted numeric versions ("4.9.3-dev" >= "4.4").
func VersionAtLeast(v, min string) bool {
	a, b := versionParts(v), versionParts(min)
	for i := 0; i < len(b); i++ {
		var x int
		if i < len(a) {
			x = a[i]
		}
		if x != b[i] {
			return x > b[i]
		}
	}
	return len(a) > 0
}

func versionParts(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+ "); i >= 0 {
		v = v[:i]
	}
	var out []int
	for _, p := range strings.Split(v, ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			break
		}
		out = append(out, n)
	}
	return out
}

// ---------------------------------------------------------------- detection

// PodmanSocketCandidates lists Docker-compatible Podman sockets in probing order.
func PodmanSocketCandidates(p Probe) []string {
	var rootless []string
	if x := strings.TrimSpace(p.Getenv("XDG_RUNTIME_DIR")); x != "" {
		rootless = append(rootless, path.Join(x, "podman", "podman.sock"))
	}
	if p.UID > 0 {
		rootless = append(rootless, fmt.Sprintf("/run/user/%d/podman/podman.sock", p.UID))
	}
	var ordered []string
	if p.UID == 0 {
		ordered = append([]string{RootfulPodmanSocket}, rootless...)
	} else {
		ordered = append(append([]string{}, rootless...), RootfulPodmanSocket)
	}
	seen := map[string]bool{}
	out := ordered[:0:0]
	for _, s := range ordered {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func trimOut(r orchexec.Result) string { return strings.TrimSpace(string(r.Stdout)) }

func detectCompose(ctx context.Context, p Probe, engine string) string {
	if engine == RuntimeDocker {
		if res, err := p.Run(ctx, orchexec.Spec{Name: "docker", Args: []string{"compose", "version", "--short"}, Timeout: 5 * time.Second}); err == nil && trimOut(res) != "" {
			return "docker compose"
		}
		if _, err := p.LookPath("docker-compose"); err == nil {
			return "docker-compose"
		}
		return ""
	}
	if _, err := p.LookPath("podman-compose"); err == nil {
		return "podman-compose"
	}
	if _, err := p.LookPath("docker-compose"); err == nil {
		return "docker-compose (podman compose)"
	}
	return ""
}

func detectDocker(ctx context.Context, p Probe) RuntimeInfo {
	ri := RuntimeInfo{Name: RuntimeDocker}
	cli, cliErr := p.LookPath("docker")
	if cliErr == nil {
		ri.CLIPath = cli
	}
	if p.GOOS != "linux" {
		ri.Installed = cliErr == nil
		if !ri.Installed {
			ri.ReasonCode = "cli_missing"
			return ri
		}
		res, err := p.Run(ctx, orchexec.Spec{Name: "docker", Args: []string{"version", "--format", "{{.Server.Version}}"}, Timeout: 6 * time.Second})
		if err != nil {
			ri.ReasonCode, ri.Error = "daemon_unreachable", err.Error()
			return ri
		}
		ri.Available, ri.Version = true, trimOut(res)
		ri.Compose = detectCompose(ctx, p, RuntimeDocker)
		ri.Features = featuresFor(ri)
		return ri
	}
	sock := ""
	for _, s := range dockerSockets {
		if p.Exists(s) {
			sock = s
			break
		}
	}
	ri.Socket = sock
	ri.Installed = cliErr == nil || sock != ""
	if sock == "" {
		ri.ReasonCode = "socket_not_found"
		if cliErr != nil {
			ri.ReasonCode = "cli_missing"
		}
		return ri
	}
	body, err := p.HTTPGet(ctx, sock, "/version")
	if err != nil {
		ri.ReasonCode, ri.Error = "daemon_unreachable", err.Error()
		return ri
	}
	engine, ver, api, perr := ParseEngineVersion(body)
	if perr != nil {
		ri.ReasonCode, ri.Error = "daemon_unreachable", perr.Error()
		return ri
	}
	if engine == RuntimePodman {
		// podman-docker style symlink: /var/run/docker.sock is served by Podman.
		ri.ReasonCode = "served_by_podman"
		return ri
	}
	ri.Available, ri.Version, ri.APIVersion = true, ver, api
	ri.Compose = detectCompose(ctx, p, RuntimeDocker)
	ri.Features = featuresFor(ri)
	return ri
}

func detectPodman(ctx context.Context, p Probe) RuntimeInfo {
	ri := RuntimeInfo{Name: RuntimePodman}
	cli, cliErr := p.LookPath("podman")
	cliOK := cliErr == nil
	var cliSock string
	var cliRootless bool
	if cliOK {
		ri.CLIPath = cli
		if res, err := p.Run(ctx, orchexec.Spec{Name: "podman", Args: []string{"info", "--format", "json"}, Timeout: 10 * time.Second}); err == nil {
			if v, rl, sp, _, perr := ParsePodmanInfo(res.Stdout); perr == nil {
				ri.Version, cliRootless, cliSock = v, rl, sp
			}
		}
		if ri.Version == "" {
			if res, err := p.Run(ctx, orchexec.Spec{Name: "podman", Args: []string{"--version"}, Timeout: 5 * time.Second}); err == nil {
				ri.Version = ParseVersionLine(string(res.Stdout))
			}
		}
		ri.Rootless = cliRootless
	}
	if p.GOOS != "linux" {
		ri.Installed = cliOK
		ri.ReasonCode = "unsupported_os"
		if !cliOK {
			ri.ReasonCode = "not_installed"
		}
		ri.Compose = ""
		ri.Features = featuresFor(ri)
		return ri
	}
	candidates := PodmanSocketCandidates(p)
	if cliSock != "" {
		dup := false
		for _, c := range candidates {
			dup = dup || c == cliSock
		}
		if !dup {
			candidates = append(candidates, cliSock)
		}
	}
	var lastErr error
	for _, sock := range candidates {
		if !p.Exists(sock) {
			continue
		}
		body, err := p.HTTPGet(ctx, sock, "/version")
		if err != nil {
			lastErr = err
			continue
		}
		engine, ver, api, perr := ParseEngineVersion(body)
		if perr != nil || engine != RuntimePodman {
			lastErr = perr
			continue
		}
		ri.Available, ri.Socket, ri.APIVersion = true, sock, api
		if ri.Version == "" {
			ri.Version = ver
		}
		ri.Rootless = sock != RootfulPodmanSocket
		break
	}
	ri.Installed = cliOK || ri.Available
	if !ri.Available {
		switch {
		case lastErr != nil:
			ri.ReasonCode, ri.Error = "daemon_unreachable", lastErr.Error()
		case cliOK:
			ri.ReasonCode = "socket_not_active"
		default:
			ri.ReasonCode = "not_installed"
		}
	}
	if ri.Installed {
		ri.Compose = detectCompose(ctx, p, RuntimePodman)
	}
	ri.Features = featuresFor(ri)
	return ri
}

func featuresFor(ri RuntimeInfo) Features {
	f := Features{Compose: ri.Compose != ""}
	switch ri.Name {
	case RuntimeDocker:
		if ri.Available {
			f.Containers, f.Images, f.Volumes, f.Networks, f.Swarm = true, true, true, true, true
		}
	case RuntimePodman:
		if ri.Available {
			f.Containers, f.Images, f.Volumes, f.Networks = true, true, true, true
		}
		cli := ri.CLIPath != ""
		f.Pods = cli
		f.GenerateSystemd = cli
		f.Quadlet = cli && VersionAtLeast(ri.Version, "4.4")
	}
	return f
}

// Detect probes Docker and Podman on this node.
func Detect(ctx context.Context, p Probe) []RuntimeInfo {
	return []RuntimeInfo{detectDocker(ctx, p), detectPodman(ctx, p)}
}

// ---------------------------------------------------------------- preference

// NormalizePreference validates a user supplied preference ("" → auto).
func NormalizePreference(v string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", PrefAuto:
		return PrefAuto, nil
	case RuntimeDocker:
		return RuntimeDocker, nil
	case RuntimePodman:
		return RuntimePodman, nil
	}
	return "", fmt.Errorf("unsupported runtime %q (want auto|docker|podman)", v)
}

func findRuntime(rts []RuntimeInfo, name string) (RuntimeInfo, bool) {
	for _, r := range rts {
		if r.Name == name {
			return r, true
		}
	}
	return RuntimeInfo{}, false
}

// ResolveActive picks the runtime the panel should drive. An explicit preference wins when
// that runtime is available; otherwise auto order is docker, then podman. When nothing is
// available it falls back to "docker" (so the existing "not installed" UI keeps working).
func ResolveActive(pref string, rts []RuntimeInfo) (active string, available bool, fallback bool) {
	pref, _ = NormalizePreference(pref)
	if pref != PrefAuto {
		if r, ok := findRuntime(rts, pref); ok && r.Available {
			return pref, true, false
		}
	}
	for _, name := range []string{RuntimeDocker, RuntimePodman} {
		if r, ok := findRuntime(rts, name); ok && r.Available {
			return name, true, pref != PrefAuto && pref != name
		}
	}
	return RuntimeDocker, false, false
}

// BuildInfo assembles the response payload.
func BuildInfo(goos, pref string, rts []RuntimeInfo) Info {
	pref, _ = NormalizePreference(pref)
	active, avail, fb := ResolveActive(pref, rts)
	return Info{
		OS: goos, Supported: goos == "linux", Preference: pref,
		Active: active, ActiveAvailable: avail, Fallback: fb, Runtimes: rts,
	}
}
