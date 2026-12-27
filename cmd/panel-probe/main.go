package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	gopsnet "github.com/shirou/gopsutil/v4/net"

	"panel/internal/version"
)

// panel-probe is a zero-SQLite, ultra-lightweight monitoring & light-ops agent.
// Target footprint: < 12 MB static binary, < 25 MB RSS on 256-512 MB VPS hosts.

type probeStats struct {
	CPUPct   float64 `json:"cpu_pct"`
	MemPct   float64 `json:"mem_pct"`
	DiskPct  float64 `json:"disk_pct"`
	Load1    float64 `json:"load1"`
	NetRxBps int64   `json:"net_rx_bps"`
	NetTxBps int64   `json:"net_tx_bps"`
}

type rpcReq struct {
	Type    string          `json:"type"`
	ReqID   string          `json:"req_id"`
	Method  string          `json:"method"`
	Path    string          `json:"path"`
	Body    json.RawMessage `json:"body"`
	Token   string          `json:"token,omitempty"`
}

type rpcResp struct {
	Type   string `json:"type"`
	ReqID  string `json:"req_id"`
	Status int    `json:"status"`
	Body   any    `json:"body,omitempty"`
	Error  string `json:"error,omitempty"`
}

var (
	prevRx uint64
	prevTx uint64
	prevAt time.Time
	netMu  sync.Mutex
)

func collectStats() probeStats {
	st := probeStats{}
	if pcts, err := cpu.Percent(0, false); err == nil && len(pcts) > 0 {
		st.CPUPct = float64(int(pcts[0]*10+0.5)) / 10
	}
	if vm, err := mem.VirtualMemory(); err == nil && vm != nil {
		st.MemPct = float64(int(vm.UsedPercent*10+0.5)) / 10
	}
	root := "/"
	if runtime.GOOS == "windows" {
		root = `C:\`
	}
	if du, err := disk.Usage(root); err == nil && du != nil {
		st.DiskPct = float64(int(du.UsedPercent*10+0.5)) / 10
	}
	if l, err := load.Avg(); err == nil && l != nil {
		st.Load1 = float64(int(l.Load1*100+0.5)) / 100
	}
	if ios, err := gopsnet.IOCounters(false); err == nil && len(ios) > 0 {
		now := time.Now()
		netMu.Lock()
		if !prevAt.IsZero() {
			dt := now.Sub(prevAt).Seconds()
			if dt > 0 {
				if ios[0].BytesRecv >= prevRx {
					st.NetRxBps = int64(float64(ios[0].BytesRecv-prevRx) / dt)
				}
				if ios[0].BytesSent >= prevTx {
					st.NetTxBps = int64(float64(ios[0].BytesSent-prevTx) / dt)
				}
			}
		}
		prevRx = ios[0].BytesRecv
		prevTx = ios[0].BytesSent
		prevAt = now
		netMu.Unlock()
	}
	return st
}

func buildOverview() map[string]any {
	st := collectStats()
	hn, _ := os.Hostname()
	hi, _ := host.Info()
	plat, kern := runtime.GOOS, ""
	var up uint64
	if hi != nil {
		plat = hi.Platform + " " + hi.PlatformVersion
		kern = hi.KernelVersion
		up = hi.Uptime
	}
	return map[string]any{
		"hostname":    hn,
		"os":          runtime.GOOS,
		"platform":    strings.TrimSpace(plat),
		"kernel":      kern,
		"arch":        runtime.GOARCH,
		"uptime_sec":  up,
		"disk_pct":    st.DiskPct,
		"probe_mode":  true,
		"agent_ver":   version.Version,
		"latest": map[string]any{
			"ts":         time.Now().Unix(),
			"cpu_pct":    st.CPUPct,
			"mem_pct":    st.MemPct,
			"load1":      st.Load1,
			"net_rx_bps": st.NetRxBps,
			"net_tx_bps": st.NetTxBps,
		},
	}
}

func handleRPC(req rpcReq, allowExec bool) rpcResp {
	switch {
	case req.Method == http.MethodGet && strings.HasPrefix(req.Path, "/api/v1/metrics/overview"):
		return rpcResp{Type: "rpc", ReqID: req.ReqID, Status: 200, Body: map[string]any{"code": 0, "data": buildOverview(), "message": "ok"}}
	case req.Method == http.MethodGet && strings.HasPrefix(req.Path, "/api/v1/metrics/hardware"):
		return rpcResp{Type: "rpc", ReqID: req.ReqID, Status: 200, Body: map[string]any{"code": 0, "data": map[string]any{"sensors": []any{}, "gpus": []any{}}, "message": "ok"}}
	case req.Method == http.MethodPost && req.Path == "/api/v1/host/exec":
		if !allowExec {
			return rpcResp{Type: "rpc", ReqID: req.ReqID, Status: 403, Error: "remote exec disabled on probe"}
		}
		var body struct {
			Command string `json:"command"`
		}
		_ = json.Unmarshal(req.Body, &body)
		if strings.TrimSpace(body.Command) == "" {
			return rpcResp{Type: "rpc", ReqID: req.ReqID, Status: 400, Error: "empty command"}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "sh", "-c", body.Command).CombinedOutput()
		code := 0
		if err != nil {
			code = 1
		}
		return rpcResp{Type: "rpc", ReqID: req.ReqID, Status: 200, Body: map[string]any{"code": 0, "data": map[string]any{"exit_code": code, "output": string(out)}, "message": "ok"}}
	default:
		return rpcResp{Type: "rpc", ReqID: req.ReqID, Status: 501, Error: "not supported in ultra-light probe mode"}
	}
}

func makeTLSConfig(pin string) *tls.Config {
	cleanPin := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(pin), ":", ""))
	if cleanPin == "" {
		return &tls.Config{MinVersion: tls.VersionTLS12}
	}
	return &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: true, // Verified via exact SHA-256 leaf fingerprint below.
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return fmt.Errorf("missing peer certificate")
			}
			sum := sha256.Sum256(cs.PeerCertificates[0].Raw)
			got := hex.EncodeToString(sum[:])
			if got != cleanPin {
				return fmt.Errorf("tls fingerprint mismatch: got %s", got)
			}
			return nil
		},
	}
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Printf("panel-probe %s (%s/%s) built %s\n", version.FullDisplay(), runtime.GOOS, runtime.GOARCH, version.BuildTime)
		return
	}
	hubURL := flag.String("hub", os.Getenv("PANEL_HUB_URL"), "Master WSS URL (e.g. wss://hub:19999/ws/agent)")
	token := flag.String("token", os.Getenv("PANEL_ENROLL_TOKEN"), "Enrollment token")
	pin := flag.String("pin", os.Getenv("PANEL_TLS_PIN"), "Optional SHA-256 TLS cert fingerprint")
	allowExec := flag.Bool("allow-exec", false, "Allow remote shell exec RPC")
	flag.Parse()

	if strings.TrimSpace(*hubURL) == "" {
		log.Fatal("panel-probe: --hub (or PANEL_HUB_URL) is required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dialer := websocket.Dialer{
		TLSClientConfig:  makeTLSConfig(*pin),
		HandshakeTimeout: 15 * time.Second,
	}
	u, err := url.Parse(*hubURL)
	if err != nil {
		log.Fatalf("invalid hub URL: %v", err)
	}
	q := u.Query()
	if *token != "" {
		q.Set("token", *token)
	}
	q.Set("version", version.Version+"-probe")
	q.Set("commit", version.ShortCommit())
	q.Set("os", runtime.GOOS)
	q.Set("arch", runtime.GOARCH)
	u.RawQuery = q.Encode()

	log.Printf("[panel-probe] %s connecting to %s", version.FullDisplay(), u.Host)
	for ctx.Err() == nil {
		conn, _, derr := dialer.DialContext(ctx, u.String(), nil)
		if derr != nil {
			log.Printf("[panel-probe] connect error: %v (retrying in 5s)", derr)
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
				continue
			}
		}
		var wmu sync.Mutex
		sendJSON := func(v any) error {
			wmu.Lock()
			defer wmu.Unlock()
			return conn.WriteJSON(v)
		}
		hbDone := make(chan struct{})
		go func() {
			defer close(hbDone)
			t := time.NewTicker(5 * time.Second)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					if sendJSON(map[string]any{"type": "heartbeat", "stats": collectStats(), "version": version.Version + "-probe", "commit": version.ShortCommit()}) != nil {
						return
					}
				}
			}
		}()
		for {
			_, data, rerr := conn.ReadMessage()
			if rerr != nil {
				break
			}
			var req rpcReq
			if json.Unmarshal(data, &req) != nil || req.ReqID == "" {
				continue
			}
			resp := handleRPC(req, *allowExec)
			_ = sendJSON(resp)
		}
		_ = conn.Close()
		<-hbDone
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}
