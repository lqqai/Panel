package podman

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"panel/internal/provider"
	"panel/internal/store"
)

const (
	decisionTTL = 3 * time.Second
	detectTTL   = 6 * time.Second
	prefTTL     = 2 * time.Second
)

var defaultResolver atomic.Pointer[Resolver]

// Default returns the resolver installed by WrapProvider (nil in unit tests that never wrapped).
func Default() *Resolver { return defaultResolver.Load() }

// Resolver implements provider.OSProvider by delegating to the inner provider (Docker) unless
// Podman is the active runtime, in which case the Docker-compatible API socket of Podman is used.
type Resolver struct {
	provider.OSProvider
	st    *store.Store
	probe Probe

	mu        sync.Mutex
	prefVal   string
	prefAt    time.Time
	decSock   string
	decAt     time.Time
	info      []RuntimeInfo
	infoAt    time.Time
	clientSck string
	client    *http.Client

	env envState
}

// WrapProvider returns inner wrapped by a Resolver. With no preference stored, or "docker",
// every call is delegated untouched, so Docker hosts behave exactly as before.
func WrapProvider(inner provider.OSProvider, st *store.Store) provider.OSProvider {
	r := &Resolver{OSProvider: inner, st: st, probe: DefaultProbe()}
	defaultResolver.Store(r)
	return r
}

// NewResolver builds a standalone resolver (tests / handlers without a wrapped provider).
func NewResolver(inner provider.OSProvider, st *store.Store, p Probe) *Resolver {
	return &Resolver{OSProvider: inner, st: st, probe: p}
}

// Refresh drops cached decisions (call after the preference changed).
func (r *Resolver) Refresh() {
	r.mu.Lock()
	r.prefAt, r.decAt, r.infoAt = time.Time{}, time.Time{}, time.Time{}
	r.mu.Unlock()
}

// Preference returns the stored node preference (auto when unset/invalid).
func (r *Resolver) Preference() string {
	r.mu.Lock()
	if !r.prefAt.IsZero() && time.Since(r.prefAt) < prefTTL {
		v := r.prefVal
		r.mu.Unlock()
		return v
	}
	r.mu.Unlock()
	v := PrefAuto
	if r.st != nil {
		if n, err := NormalizePreference(r.st.GetSetting(SettingKey)); err == nil {
			v = n
		}
	}
	r.mu.Lock()
	r.prefVal, r.prefAt = v, time.Now()
	r.mu.Unlock()
	return v
}

// SetPreference validates and persists the preference.
func (r *Resolver) SetPreference(v string) (string, error) {
	n, err := NormalizePreference(v)
	if err != nil {
		return "", err
	}
	if r.st != nil {
		if err := r.st.SetSetting(SettingKey, n, false); err != nil {
			return "", err
		}
	}
	r.Refresh()
	return n, nil
}

// Info returns the (briefly cached) runtime picture.
func (r *Resolver) Info(ctx context.Context) Info {
	r.mu.Lock()
	if r.info != nil && time.Since(r.infoAt) < detectTTL {
		rts := r.info
		r.mu.Unlock()
		return BuildInfo(r.probe.GOOS, r.Preference(), rts)
	}
	r.mu.Unlock()
	rts := Detect(ctx, r.probe)
	r.mu.Lock()
	r.info, r.infoAt = rts, time.Now()
	r.mu.Unlock()
	return BuildInfo(r.probe.GOOS, r.Preference(), rts)
}

// ActiveRuntime reports which runtime is currently driven ("docker" | "podman").
func (r *Resolver) ActiveRuntime(ctx context.Context) string { return r.Info(ctx).Active }

// activeSocket returns the Podman compat socket to use, or "" to keep delegating to Docker.
func (r *Resolver) activeSocket() string {
	r.mu.Lock()
	if !r.decAt.IsZero() && time.Since(r.decAt) < decisionTTL {
		s := r.decSock
		r.mu.Unlock()
		return s
	}
	r.mu.Unlock()
	sock := r.computeSocket()
	r.mu.Lock()
	r.decSock, r.decAt = sock, time.Now()
	r.mu.Unlock()
	return sock
}

func (r *Resolver) computeSocket() string {
	if runtime.GOOS != "linux" {
		return ""
	}
	pref := r.Preference()
	if pref == RuntimeDocker {
		return ""
	}
	if pref == PrefAuto && r.OSProvider.DockerAvailable() {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	for _, sock := range PodmanSocketCandidates(r.probe) {
		if !r.probe.Exists(sock) {
			continue
		}
		body, err := r.probe.HTTPGet(ctx, sock, "/version")
		if err != nil {
			continue
		}
		if engine, _, _, perr := ParseEngineVersion(body); perr == nil && engine == RuntimePodman {
			return sock
		}
	}
	return ""
}

// DockerAvailable implements provider.OSProvider.
func (r *Resolver) DockerAvailable() bool {
	sock := r.activeSocket()
	r.applyEnv(sock)
	if sock != "" {
		return true
	}
	return r.OSProvider.DockerAvailable()
}

// DockerHTTPClient implements provider.OSProvider.
func (r *Resolver) DockerHTTPClient() *http.Client {
	sock := r.activeSocket()
	r.applyEnv(sock)
	if sock == "" {
		return r.OSProvider.DockerHTTPClient()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.client == nil || r.clientSck != sock {
		if r.client != nil {
			r.client.CloseIdleConnections()
		}
		r.client, r.clientSck = NewSocketClient(sock, 15*time.Second), sock
	}
	return r.client
}

// ---------------------------------------------------------------- CLI environment

type envState struct {
	mu          sync.Mutex
	sock        string
	active      bool
	origHost    string
	origHostSet bool
	origPath    string
}

// applyEnv points docker CLI invocations (exec.Command("docker", ...)) at the Podman socket
// while Podman is active, and restores the environment when switching back. When no docker
// CLI exists, a tiny `docker -> podman` shim is placed first in PATH (what podman-docker does).
func (r *Resolver) applyEnv(sock string) {
	e := &r.env
	e.mu.Lock()
	defer e.mu.Unlock()
	if sock == e.sock && (sock == "") == !e.active {
		return
	}
	if sock == "" {
		if e.active {
			if e.origHostSet {
				_ = os.Setenv("DOCKER_HOST", e.origHost)
			} else {
				_ = os.Unsetenv("DOCKER_HOST")
			}
			_ = os.Setenv("PATH", e.origPath)
		}
		e.active, e.sock = false, ""
		return
	}
	if !e.active {
		e.origHost, e.origHostSet = os.LookupEnv("DOCKER_HOST")
		e.origPath = os.Getenv("PATH")
	}
	_ = os.Setenv("DOCKER_HOST", "unix://"+sock)
	_ = os.Setenv("PATH", e.origPath)
	if _, err := r.probe.LookPath("docker"); err != nil && r.st != nil && r.st.DataDir != "" {
		if dir, serr := ensureDockerShim(filepath.Join(r.st.DataDir, "podman-shim")); serr == nil {
			_ = os.Setenv("PATH", dir+string(os.PathListSeparator)+e.origPath)
		}
	}
	e.active, e.sock = true, sock
}

func ensureDockerShim(dir string) (string, error) {
	if runtime.GOOS == "windows" {
		return "", os.ErrInvalid
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	target := filepath.Join(dir, "docker")
	script := "#!/bin/sh\n# Generated by Panel: Podman provides the docker-compatible CLI.\nexec podman \"$@\"\n"
	if b, err := os.ReadFile(target); err == nil && strings.TrimSpace(string(b)) == strings.TrimSpace(script) {
		return dir, nil
	}
	if err := os.WriteFile(target, []byte(script), 0o755); err != nil {
		return "", err
	}
	return dir, nil
}
