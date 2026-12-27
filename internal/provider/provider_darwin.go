//go:build darwin

package provider

import (
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/creack/pty"
	"github.com/shirou/gopsutil/v4/load"
	gopsnet "github.com/shirou/gopsutil/v4/net"
)

type darwinProvider struct {
	dataDir string
}

func New(dataDir string) OSProvider {
	return &darwinProvider{dataDir: dataDir}
}

func (d *darwinProvider) RootDiskPath() string { return "/" }

func (d *darwinProvider) LoadAvg() (float64, float64, float64) {
	avg, err := load.Avg()
	if err != nil || avg == nil {
		return 0, 0, 0
	}
	return avg.Load1, avg.Load5, avg.Load15
}

func (d *darwinProvider) DockerAvailable() bool {
	if _, err := os.Stat("/var/run/docker.sock"); err == nil {
		return true
	}
	if home, err := os.UserHomeDir(); err == nil {
		if _, serr := os.Stat(filepath.Join(home, ".docker", "run", "docker.sock")); serr == nil {
			return true
		}
	}
	return false
}

func (d *darwinProvider) DockerHTTPClient() *http.Client {
	sock := "/var/run/docker.sock"
	if _, err := os.Stat(sock); err != nil {
		if home, herr := os.UserHomeDir(); herr == nil {
			sock = filepath.Join(home, ".docker", "run", "docker.sock")
		}
	}
	return &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{
			Dial: func(network, addr string) (net.Conn, error) {
				return net.Dial("unix", sock)
			},
		},
	}
}

func (d *darwinProvider) FirewallStatus() (string, bool, []FirewallRule, error) {
	out, err := exec.Command("pfctl", "-s", "info").CombinedOutput()
	if err != nil {
		return "pf", false, []FirewallRule{}, nil
	}
	enabled := strings.Contains(string(out), "Status: Enabled")
	return "pf", enabled, []FirewallRule{}, nil
}

func (d *darwinProvider) FirewallSetEnabled(enabled bool) error {
	flag := "-d"
	if enabled {
		flag = "-e"
	}
	return exec.Command("pfctl", flag).Run()
}

func (d *darwinProvider) FirewallAddRule(_, _, _, _, _ string) error {
	return errors.New("pf rule editing not yet supported automatically on macOS")
}

func (d *darwinProvider) FirewallDeleteRule(_ string) error {
	return errors.New("pf rule editing not yet supported automatically on macOS")
}

func (d *darwinProvider) ListeningPorts() ([]ListeningPort, error) {
	conns, err := gopsnet.Connections("inet")
	if err != nil {
		return []ListeningPort{}, err
	}
	out := make([]ListeningPort, 0)
	for _, c := range conns {
		if c.Status == "LISTEN" || c.Type == 2 {
			proto := "tcp"
			if c.Type == 2 {
				proto = "udp"
			}
			out = append(out, ListeningPort{Proto: proto, Addr: c.Laddr.IP, Port: strconv.Itoa(int(c.Laddr.Port))})
		}
	}
	return out, nil
}

func (d *darwinProvider) ListServices() ([]ServiceInfo, error) {
	out, err := exec.Command("launchctl", "list").Output()
	if err != nil {
		return []ServiceInfo{}, err
	}
	res := make([]ServiceInfo, 0)
	for _, line := range strings.Split(string(out), "\n")[1:] {
		fields := strings.Fields(line)
		if len(fields) >= 3 {
			active := fields[0] != "-" && fields[0] != ""
			res = append(res, ServiceInfo{Name: fields[2], Active: active, Enabled: true})
		}
	}
	return res, nil
}

func (d *darwinProvider) ServiceAction(name, action string) error {
	switch action {
	case "start":
		return exec.Command("launchctl", "start", name).Run()
	case "stop":
		return exec.Command("launchctl", "stop", name).Run()
	case "restart":
		_ = exec.Command("launchctl", "stop", name).Run()
		return exec.Command("launchctl", "start", name).Run()
	default:
		return errors.New("unsupported action on macOS launchctl")
	}
}

func (d *darwinProvider) ServiceLogs(name string, lines int) (string, error) {
	if lines <= 0 {
		lines = 100
	}
	out, err := exec.Command("log", "show", "--last", "15m", "--predicate", `subsystem contains "`+name+`"`).CombinedOutput()
	return string(out), err
}

func (d *darwinProvider) CreateCustomService(_, _, _, _ string) error {
	return errors.New("custom launchd plist creation not supported yet")
}

func (d *darwinProvider) DeleteCustomService(_ string) error {
	return errors.New("custom launchd plist removal not supported yet")
}

func (d *darwinProvider) SwapStatus() (bool, uint64, string) { return false, 0, "macOS dynamic swap" }
func (d *darwinProvider) SwapCreate(_ int) (string, error)   { return "", errors.New("managed by macOS") }
func (d *darwinProvider) SwapRemove() (string, error)        { return "", errors.New("managed by macOS") }

type darwinPTY struct {
	f   *os.File
	cmd *exec.Cmd
}

func (p *darwinPTY) Read(b []byte) (int, error)  { return p.f.Read(b) }
func (p *darwinPTY) Write(b []byte) (int, error) { return p.f.Write(b) }
func (p *darwinPTY) Close() error {
	_ = p.f.Close()
	if p.cmd != nil && p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
	}
	return nil
}
func (p *darwinPTY) Resize(cols, rows uint16) error {
	return pty.Setsize(p.f, &pty.Winsize{Cols: cols, Rows: rows})
}

func (d *darwinProvider) SpawnPTY() (PTYSession, error) { return d.SpawnPTYInDir("") }
func (d *darwinProvider) SpawnPTYInDir(dir string) (PTYSession, error) {
	cmd := exec.Command("/bin/zsh")
	if dir != "" {
		cmd.Dir = dir
	}
	f, err := pty.Start(cmd)
	if err != nil {
		return nil, err
	}
	return &darwinPTY{f: f, cmd: cmd}, nil
}
func (d *darwinProvider) SpawnExecPTY(name string, args ...string) (PTYSession, error) {
	cmd := exec.Command(name, args...)
	f, err := pty.Start(cmd)
	if err != nil {
		return nil, err
	}
	return &darwinPTY{f: f, cmd: cmd}, nil
}

func (d *darwinProvider) ReadSSHDConfig() (SSHDConfig, error) {
	return SSHDConfig{Port: 22, PermitRoot: "prohibit-password", AuthMode: "both", PasswordAuth: true, PubkeyAuth: true}, nil
}
func (d *darwinProvider) WriteSSHDConfig(_ SSHDConfig) error {
	return errors.New("sshd_config editing not automated on macOS")
}
