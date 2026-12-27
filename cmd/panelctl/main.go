package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"panel/internal/server/zerotrust"
	"panel/internal/version"
)

type cliProfile struct {
	URL      string `json:"url"`
	Token    string `json:"token"`
	Entrance string `json:"entrance,omitempty"`
	Insecure bool   `json:"insecure,omitempty"`
}

func configPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".panelctl.json")
}

func loadProfiles() map[string]cliProfile {
	out := map[string]cliProfile{}
	b, err := os.ReadFile(configPath())
	if err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

func saveProfiles(m map[string]cliProfile) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(configPath(), b, 0o600)
}

func doAPI(p cliProfile, method, path, nodeID string, body any, confirm bool) ([]byte, int, error) {
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	u := strings.TrimRight(p.URL, "/") + path
	req, err := http.NewRequest(method, u, rdr)
	if err != nil {
		return nil, 0, err
	}
	if p.Token != "" {
		req.Header.Set("Authorization", "Bearer "+p.Token)
	}
	if p.Entrance != "" {
		req.Header.Set("X-Entrance-Code", p.Entrance)
	}
	if nodeID != "" {
		req.Header.Set("X-Node-ID", nodeID)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if confirm {
		req.Header.Set("X-Confirm-Action", "true")
	}
	tr := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: p.Insecure}}
	client := &http.Client{Transport: tr, Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return data, resp.StatusCode, nil
}

func run(args []string, stdout io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		_, _ = fmt.Fprintln(stdout, "Usage: panelctl <version|login|nodes|containers|backups|iac>")
		return nil
	}
	cmd := args[0]
	rest := args[1:]
	if cmd == "version" {
		_, _ = fmt.Fprintf(stdout, "panelctl %s\n", version.FullDisplay())
		return nil
	}
	if cmd == "tunnel" {
		var serverURL, tok, target string
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--server":
				if i+1 < len(rest) {
					serverURL = rest[i+1]
					i++
				}
			case "--token":
				if i+1 < len(rest) {
					tok = rest[i+1]
					i++
				}
			case "--target":
				if i+1 < len(rest) {
					target = rest[i+1]
					i++
				}
			}
		}
		if serverURL == "" || tok == "" || target == "" {
			return fmt.Errorf("usage: panelctl tunnel --server <ws(s)://host/ws/v1/zerotrust/tunnel> --token <ztt_...> --target <127.0.0.1:port>")
		}
		u, err := url.Parse(serverURL)
		if err != nil {
			return err
		}
		q := u.Query()
		q.Set("token", tok)
		u.RawQuery = q.Encode()
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		_, _ = fmt.Fprintf(stdout, "panelctl tunnel connecting to %s -> %s\n", u.Host, target)
		return zerotrust.DialClient(ctx, u.String(), target)
	}
	profiles := loadProfiles()
	if cmd == "login" {
		p := cliProfile{}
		name := "default"
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--url":
				if i+1 < len(rest) {
					p.URL = rest[i+1]
					i++
				}
			case "--token":
				if i+1 < len(rest) {
					p.Token = rest[i+1]
					i++
				}
			case "--entrance":
				if i+1 < len(rest) {
					p.Entrance = rest[i+1]
					i++
				}
			case "--profile":
				if i+1 < len(rest) {
					name = rest[i+1]
					i++
				}
			case "--insecure", "-k":
				p.Insecure = true
			}
		}
		if p.URL == "" || p.Token == "" {
			return fmt.Errorf("--url and --token are required")
		}
		profiles[name] = p
		if err := saveProfiles(profiles); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(stdout, "saved profile %q -> %s\n", name, p.URL)
		return nil
	}
	p, ok := profiles["default"]
	if !ok {
		return fmt.Errorf("not logged in; run `panelctl login --url ... --token ...`")
	}
	switch cmd {
	case "nodes":
		sub := "ls"
		if len(rest) > 0 {
			sub = rest[0]
		}
		if sub == "ls" {
			b, _, err := doAPI(p, http.MethodGet, "/api/v1/nodes", "local", nil, false)
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintln(stdout, string(b))
			return nil
		}
		if sub == "exec" && len(rest) >= 3 {
			b, _, err := doAPI(p, http.MethodPost, "/api/v1/host/exec", rest[1], map[string]any{"command": strings.Join(rest[2:], " ")}, true)
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintln(stdout, string(b))
			return nil
		}
	case "containers":
		sub := "ls"
		if len(rest) > 0 {
			sub = rest[0]
		}
		nodeID := "local"
		if sub == "ls" {
			b, _, err := doAPI(p, http.MethodGet, "/api/v1/docker/containers", nodeID, nil, false)
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintln(stdout, string(b))
			return nil
		}
		if (sub == "start" || sub == "stop" || sub == "restart") && len(rest) >= 2 {
			b, _, err := doAPI(p, http.MethodPost, "/api/v1/docker/containers/"+rest[1]+"/"+sub, nodeID, nil, true)
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintln(stdout, string(b))
			return nil
		}
	case "backups":
		sub := "ls"
		if len(rest) > 0 {
			sub = rest[0]
		}
		switch sub {
		case "ls":
			b, _, err := doAPI(p, http.MethodGet, "/api/v1/backups", "local", nil, false)
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintln(stdout, string(b))
			return nil
		case "verify":
			if len(rest) < 2 {
				return fmt.Errorf("backup id required")
			}
			b, _, err := doAPI(p, http.MethodPost, "/api/v1/backups/"+rest[1]+"/verify", "local", nil, false)
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintln(stdout, string(b))
			return nil
		}
	case "iac":
		sub := "export"
		if len(rest) > 0 {
			sub = rest[0]
		}
		if sub == "export" {
			b, _, err := doAPI(p, http.MethodGet, "/api/v1/iac/export", "local", nil, false)
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintln(stdout, string(b))
			return nil
		}
	}
	return fmt.Errorf("unknown command: %s", strings.Join(args, " "))
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "panelctl:", err)
		os.Exit(1)
	}
}
