package podman

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"panel/internal/agentcore/orchexec"
)

const dockerVersionFixture = `{"Platform":{"Name":"Docker Engine - Community"},"Components":[{"Name":"Engine","Version":"26.1.4","Details":{"ApiVersion":"1.45"}}],"Version":"26.1.4","ApiVersion":"1.45","MinAPIVersion":"1.24","Os":"linux","Arch":"amd64"}`

const podmanVersionFixture = `{"Platform":{"Name":"linux/amd64/debian-12"},"Components":[{"Name":"Podman Engine","Version":"4.9.3","Details":{"APIVersion":"4.9.3","MinAPIVersion":"3.1.0"}}],"Version":"4.9.3","ApiVersion":"1.41","MinAPIVersion":"1.24"}`

const podmanInfoFixture = `{"host":{"security":{"rootless":true},"remoteSocket":{"path":"/run/user/1000/podman/podman.sock","exists":true}},"version":{"APIVersion":"4.9.3","Version":"4.9.3"}}`

type fakeEnv struct {
	goos     string
	uid      int
	env      map[string]string
	files    map[string]bool
	bins     map[string]bool
	http     map[string]string // socket+path → body
	runs     map[string]string // "name arg arg" → stdout
	runCalls []string
}

func (f *fakeEnv) probe() Probe {
	return Probe{
		GOOS: f.goos, UID: f.uid,
		Getenv: func(k string) string { return f.env[k] },
		Exists: func(p string) bool { return f.files[p] },
		LookPath: func(n string) (string, error) {
			if f.bins[n] {
				return "/usr/bin/" + n, nil
			}
			return "", errors.New("not found")
		},
		Run: func(_ context.Context, s orchexec.Spec) (orchexec.Result, error) {
			key := s.Name + " " + strings.Join(s.Args, " ")
			f.runCalls = append(f.runCalls, key)
			if out, ok := f.runs[key]; ok {
				return orchexec.Result{Stdout: []byte(out)}, nil
			}
			return orchexec.Result{}, errors.New("exit 1")
		},
		HTTPGet: func(_ context.Context, sock, p string) ([]byte, error) {
			if b, ok := f.http[sock+p]; ok {
				return []byte(b), nil
			}
			return nil, errors.New("connection refused")
		},
	}
}

func TestParseEngineVersion(t *testing.T) {
	eng, ver, api, err := ParseEngineVersion([]byte(dockerVersionFixture))
	if err != nil || eng != RuntimeDocker || ver != "26.1.4" || api != "1.45" {
		t.Fatalf("docker: %v %q %q %q", err, eng, ver, api)
	}
	eng, ver, api, err = ParseEngineVersion([]byte(podmanVersionFixture))
	if err != nil || eng != RuntimePodman || ver != "4.9.3" || api != "1.41" {
		t.Fatalf("podman: %v %q %q %q", err, eng, ver, api)
	}
	if _, _, _, err = ParseEngineVersion([]byte(`{}`)); err == nil {
		t.Fatal("empty payload should be rejected")
	}
	if _, _, _, err = ParseEngineVersion([]byte(`<html>`)); err == nil {
		t.Fatal("garbage should be rejected")
	}
}

func TestParsePodmanInfoAndVersionLine(t *testing.T) {
	v, rl, sp, ex, err := ParsePodmanInfo([]byte(podmanInfoFixture))
	if err != nil || v != "4.9.3" || !rl || sp != "/run/user/1000/podman/podman.sock" || !ex {
		t.Fatalf("got %q %v %q %v %v", v, rl, sp, ex, err)
	}
	if got := ParseVersionLine("podman version 5.0.1-dev\n"); got != "5.0.1-dev" {
		t.Fatalf("version line: %q", got)
	}
	if ParseVersionLine("nothing here") != "" {
		t.Fatal("expected empty")
	}
}

func TestVersionAtLeast(t *testing.T) {
	cases := []struct {
		v, min string
		want   bool
	}{
		{"4.9.3", "4.4", true}, {"4.4.0", "4.4", true}, {"4.3.9", "4.4", false},
		{"5.0.1-dev", "4.4", true}, {"v3.4.4", "4.4", false}, {"", "4.4", false}, {"4", "4.4", false},
	}
	for _, c := range cases {
		if got := VersionAtLeast(c.v, c.min); got != c.want {
			t.Errorf("VersionAtLeast(%q,%q)=%v want %v", c.v, c.min, got, c.want)
		}
	}
}

func TestPodmanSocketCandidates(t *testing.T) {
	f := &fakeEnv{env: map[string]string{"XDG_RUNTIME_DIR": "/run/user/1000"}, uid: 1000}
	got := PodmanSocketCandidates(f.probe())
	want := []string{"/run/user/1000/podman/podman.sock", RootfulPodmanSocket}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("rootless order: %v", got)
	}
	f = &fakeEnv{env: map[string]string{}, uid: 0}
	got = PodmanSocketCandidates(f.probe())
	if len(got) != 1 || got[0] != RootfulPodmanSocket {
		t.Fatalf("root order: %v", got)
	}
}

func TestDetectPodmanRootless(t *testing.T) {
	f := &fakeEnv{
		goos: "linux", uid: 1000,
		env:   map[string]string{"XDG_RUNTIME_DIR": "/run/user/1000"},
		files: map[string]bool{"/run/user/1000/podman/podman.sock": true},
		bins:  map[string]bool{"podman": true, "podman-compose": true},
		http:  map[string]string{"/run/user/1000/podman/podman.sock/version": podmanVersionFixture},
		runs:  map[string]string{"podman info --format json": podmanInfoFixture},
	}
	rts := Detect(context.Background(), f.probe())
	dk, pm := rts[0], rts[1]
	if dk.Installed || dk.Available || dk.ReasonCode != "cli_missing" {
		t.Fatalf("docker should be missing: %+v", dk)
	}
	if !pm.Available || !pm.Rootless || pm.Version != "4.9.3" || pm.Compose != "podman-compose" {
		t.Fatalf("podman: %+v", pm)
	}
	if !pm.Features.Containers || !pm.Features.Pods || !pm.Features.Quadlet || !pm.Features.GenerateSystemd || pm.Features.Swarm || !pm.Features.Compose {
		t.Fatalf("podman features: %+v", pm.Features)
	}
	info := BuildInfo("linux", "", rts)
	if info.Active != RuntimePodman || !info.ActiveAvailable || info.Fallback || info.Preference != PrefAuto {
		t.Fatalf("info: %+v", info)
	}
}

func TestDetectDockerAndPodmanTogether(t *testing.T) {
	f := &fakeEnv{
		goos: "linux", uid: 0, env: map[string]string{},
		files: map[string]bool{"/var/run/docker.sock": true, RootfulPodmanSocket: true},
		bins:  map[string]bool{"docker": true, "podman": true},
		http: map[string]string{
			"/var/run/docker.sock/version":   dockerVersionFixture,
			RootfulPodmanSocket + "/version": podmanVersionFixture,
		},
		runs: map[string]string{"docker compose version --short": "2.27.1\n"},
	}
	rts := Detect(context.Background(), f.probe())
	if !rts[0].Available || rts[0].Version != "26.1.4" || rts[0].Compose != "docker compose" || !rts[0].Features.Swarm {
		t.Fatalf("docker: %+v", rts[0])
	}
	if !rts[1].Available || rts[1].Rootless || rts[1].Socket != RootfulPodmanSocket {
		t.Fatalf("podman: %+v", rts[1])
	}
	// auto prefers docker; explicit podman wins; explicit docker wins.
	if a, _, _ := ResolveActive("auto", rts); a != RuntimeDocker {
		t.Fatalf("auto=%s", a)
	}
	if a, ok, fb := ResolveActive("podman", rts); a != RuntimePodman || !ok || fb {
		t.Fatalf("podman pref=%s %v %v", a, ok, fb)
	}
}

func TestDetectPodmanDockerSymlinkAndInactiveSocket(t *testing.T) {
	// docker.sock served by podman (podman-docker): docker not reported as available.
	f := &fakeEnv{
		goos: "linux", uid: 0, env: map[string]string{},
		files: map[string]bool{"/var/run/docker.sock": true},
		bins:  map[string]bool{"podman": true},
		http:  map[string]string{"/var/run/docker.sock/version": podmanVersionFixture},
		runs:  map[string]string{"podman --version": "podman version 4.3.1\n"},
	}
	rts := Detect(context.Background(), f.probe())
	if rts[0].Available || rts[0].ReasonCode != "served_by_podman" {
		t.Fatalf("docker: %+v", rts[0])
	}
	// podman installed, socket not activated.
	if rts[1].Available || !rts[1].Installed || rts[1].ReasonCode != "socket_not_active" || rts[1].Version != "4.3.1" {
		t.Fatalf("podman: %+v", rts[1])
	}
	if rts[1].Features.Quadlet || !rts[1].Features.GenerateSystemd {
		t.Fatalf("features: %+v", rts[1].Features)
	}
}

func TestDetectNonLinuxNeverTouchesSockets(t *testing.T) {
	f := &fakeEnv{goos: "windows", env: map[string]string{}, files: map[string]bool{}, bins: map[string]bool{}}
	rts := Detect(context.Background(), f.probe())
	if rts[0].Installed || rts[1].Installed {
		t.Fatalf("nothing installed expected: %+v", rts)
	}
	info := BuildInfo("windows", "podman", rts)
	if info.Supported || info.ActiveAvailable || info.Active != RuntimeDocker {
		t.Fatalf("info: %+v", info)
	}
}

func TestResolveActiveFallback(t *testing.T) {
	rts := []RuntimeInfo{{Name: RuntimeDocker, Available: true}, {Name: RuntimePodman}}
	a, ok, fb := ResolveActive("podman", rts)
	if a != RuntimeDocker || !ok || !fb {
		t.Fatalf("fallback: %s %v %v", a, ok, fb)
	}
	rts = []RuntimeInfo{{Name: RuntimeDocker}, {Name: RuntimePodman, Available: true}}
	if a, _, _ := ResolveActive("", rts); a != RuntimePodman {
		t.Fatalf("auto picks podman, got %s", a)
	}
}

func TestNormalizePreference(t *testing.T) {
	for in, want := range map[string]string{"": "auto", " AUTO ": "auto", "Docker": "docker", "podman": "podman"} {
		if got, err := NormalizePreference(in); err != nil || got != want {
			t.Errorf("%q → %q %v", in, got, err)
		}
	}
	if _, err := NormalizePreference("lxc"); err == nil {
		t.Fatal("lxc must be rejected")
	}
}

func TestApplyEnvSetsAndRestores(t *testing.T) {
	t.Setenv("DOCKER_HOST", "tcp://orig:2375")
	origPath := os.Getenv("PATH")
	f := &fakeEnv{goos: "linux", bins: map[string]bool{"docker": true}}
	r := NewResolver(nil, nil, f.probe())
	r.applyEnv("/run/podman/podman.sock")
	if got := os.Getenv("DOCKER_HOST"); got != "unix:///run/podman/podman.sock" {
		t.Fatalf("DOCKER_HOST=%q", got)
	}
	r.applyEnv("")
	if got := os.Getenv("DOCKER_HOST"); got != "tcp://orig:2375" {
		t.Fatalf("restored DOCKER_HOST=%q", got)
	}
	if os.Getenv("PATH") != origPath {
		t.Fatal("PATH must be restored")
	}
}
