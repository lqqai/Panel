package mesh

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Peer represents a node in a Tailscale / Headscale / EasyTier overlay network.
type Peer struct {
	ID       string `json:"id"`
	Hostname string `json:"hostname"`
	IPs      []string `json:"ips"`
	OS       string `json:"os,omitempty"`
	Online   bool   `json:"online"`
	Relay    string `json:"relay,omitempty"`
}

// EngineStatus describes the state of an overlay VPN engine on the host.
type EngineStatus struct {
	Engine    string   `json:"engine"` // tailscale | easytier
	Installed bool     `json:"installed"`
	Running   bool     `json:"running"`
	SelfIPs   []string `json:"self_ips"`
	Hostname  string   `json:"hostname"`
	Backend   string   `json:"backend_state"`
	Peers     []Peer   `json:"peers"`
	Error     string   `json:"error,omitempty"`
}

// UpRequest holds parameters to connect a host to Tailscale/Headscale or EasyTier.
type UpRequest struct {
	AuthKey         string `json:"auth_key"`
	LoginServer     string `json:"login_server"`     // Headscale or custom Tailscale control URL
	AdvertiseExit   bool   `json:"advertise_exit"`   // --advertise-exit-node
	AdvertiseRoutes string `json:"advertise_routes"` // e.g. 10.0.0.0/24
	NetworkName     string `json:"network_name"`     // EasyTier network name
	NetworkSecret   string `json:"network_secret"`   // EasyTier secret
	PeerURL         string `json:"peer_url"`         // EasyTier peer URL (tcp://...)
}

// Runner executes external mesh CLI commands without a shell.
type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

func defaultRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

var meshRunner Runner = defaultRunner

// Status inspects tailscale and easytier status on the current node.
func Status(ctx context.Context) []EngineStatus {
	return []EngineStatus{tailscaleStatus(ctx), easytierStatus(ctx)}
}

func tailscaleStatus(ctx context.Context) EngineStatus {
	st := EngineStatus{Engine: "tailscale", SelfIPs: []string{}, Peers: []Peer{}}
	if _, err := exec.LookPath("tailscale"); err != nil {
		return st
	}
	st.Installed = true
	b, err := meshRunner(ctx, "tailscale", "status", "--json")
	if err != nil {
		st.Error = strings.TrimSpace(string(b))
		if st.Error == "" {
			st.Error = err.Error()
		}
		return st
	}
	return ParseTailscaleStatus(b)
}

// ParseTailscaleStatus parses `tailscale status --json` output.
func ParseTailscaleStatus(raw []byte) EngineStatus {
	st := EngineStatus{Engine: "tailscale", Installed: true, SelfIPs: []string{}, Peers: []Peer{}}
	var parsed struct {
		BackendState string   `json:"BackendState"`
		TailscaleIPs []string `json:"TailscaleIPs"`
		Self         struct {
			HostName     string   `json:"HostName"`
			TailscaleIPs []string `json:"TailscaleIPs"`
		} `json:"Self"`
		Peer map[string]struct {
			ID           string   `json:"ID"`
			HostName     string   `json:"HostName"`
			TailscaleIPs []string `json:"TailscaleIPs"`
			OS           string   `json:"OS"`
			Online       bool     `json:"Online"`
			Relay        string   `json:"Relay"`
		} `json:"Peer"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		st.Error = err.Error()
		return st
	}
	st.Backend = parsed.BackendState
	st.Running = strings.EqualFold(parsed.BackendState, "Running")
	st.Hostname = parsed.Self.HostName
	st.SelfIPs = append(st.SelfIPs, parsed.Self.TailscaleIPs...)
	for k, p := range parsed.Peer {
		id := p.ID
		if id == "" {
			id = k
		}
		st.Peers = append(st.Peers, Peer{ID: id, Hostname: p.HostName, IPs: p.TailscaleIPs, OS: p.OS, Online: p.Online, Relay: p.Relay})
	}
	return st
}

func easytierStatus(ctx context.Context) EngineStatus {
	st := EngineStatus{Engine: "easytier", SelfIPs: []string{}, Peers: []Peer{}}
	if _, err := exec.LookPath("easytier-cli"); err != nil {
		return st
	}
	st.Installed = true
	b, err := meshRunner(ctx, "easytier-cli", "peer", "list")
	if err != nil {
		st.Error = strings.TrimSpace(string(b))
		return st
	}
	st.Running = true
	st.Backend = "Running"
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && !strings.HasPrefix(line, "|") && !strings.HasPrefix(strings.ToLower(fields[0]), "ipv4") {
			st.Peers = append(st.Peers, Peer{Hostname: fields[1], IPs: []string{fields[0]}, Online: true})
		}
	}
	return st
}

// Up connects the specified mesh engine.
func Up(ctx context.Context, engine string, req UpRequest) (string, error) {
	eng := strings.ToLower(strings.TrimSpace(engine))
	switch eng {
	case "tailscale":
		args := []string{"up"}
		if ls := strings.TrimSpace(req.LoginServer); ls != "" {
			if strings.ContainsAny(ls, ";|&$`\r\n") {
				return "", errors.New("invalid login_server")
			}
			args = append(args, "--login-server="+ls)
		}
		if ak := strings.TrimSpace(req.AuthKey); ak != "" {
			args = append(args, "--auth-key="+ak)
		}
		if req.AdvertiseExit {
			args = append(args, "--advertise-exit-node")
		}
		if routes := strings.TrimSpace(req.AdvertiseRoutes); routes != "" {
			args = append(args, "--advertise-routes="+routes)
		}
		b, err := meshRunner(ctx, "tailscale", args...)
		return string(b), err
	case "easytier":
		if strings.TrimSpace(req.NetworkName) == "" {
			return "", errors.New("network_name is required for easytier")
		}
		args := []string{"--network-name", strings.TrimSpace(req.NetworkName), "-d"}
		if s := strings.TrimSpace(req.NetworkSecret); s != "" {
			args = append(args, "--network-secret", s)
		}
		if p := strings.TrimSpace(req.PeerURL); p != "" {
			args = append(args, "-p", p)
		}
		b, err := meshRunner(ctx, "easytier-core", args...)
		return string(b), err
	default:
		return "", fmt.Errorf("unsupported mesh engine: %s", engine)
	}
}

// Down disconnects the specified mesh engine.
func Down(ctx context.Context, engine string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(engine)) {
	case "tailscale":
		b, err := meshRunner(ctx, "tailscale", "down")
		return string(b), err
	case "easytier":
		b, err := meshRunner(ctx, "pkill", "-TERM", "easytier-core")
		return string(b), err
	default:
		return "", fmt.Errorf("unsupported mesh engine: %s", engine)
	}
}
