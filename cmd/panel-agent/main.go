package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gorilla/websocket"

	"panel/internal/agentcore/docker"
	toolsmgr "panel/internal/agentcore/tools"
	"panel/internal/embedfs"
	"panel/internal/provider"
	"panel/internal/server/api"
	"panel/internal/server/nodehub"
	"panel/internal/store"
	"panel/internal/vault"
	"panel/internal/version"
)

func defaultAgentDataDir() string {
	if d := strings.TrimSpace(os.Getenv("PANEL_DATA_DIR")); d != "" {
		return d
	}
	if runtime.GOOS == "linux" && os.Geteuid() == 0 {
		return "/opt/panel/agent-data"
	}
	return "./agent-data"
}

func runAgentRescueCLI(args []string) bool {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return false
	}
	cmd := args[0]
	rest := args[1:]
	if cmd == "version" {
		fmt.Printf("panel-agent %s (%s/%s) built %s\n", version.FullDisplay(), runtime.GOOS, runtime.GOARCH, version.BuildTime)
		return true
	}
	switch cmd {
	case "info", "update", "reset-password", "reset-2fa", "reset-whitelist", "reset-blacklist", "unban", "reset-entrance", "reset-https":
	default:
		return false
	}
	dataDir := defaultAgentDataDir()
	v, err := vault.LoadOrInit(dataDir)
	if err != nil {
		log.Fatalf("agent vault init: %v", err)
	}
	st, err := store.Open(dataDir, v)
	if err != nil {
		log.Fatalf("agent store init: %v", err)
	}
	defer st.Close()

	switch cmd {
	case "info":
		fmt.Printf("Panel Agent    : %s (%s)\n", version.FullDisplay(), version.BuildTime)
		fmt.Printf("Agent DataDir  : %s\n", st.DataDir)
		fmt.Printf("Web Port       : %s\n", st.GetSetting("web_port"))
		if ent := strings.Trim(strings.TrimSpace(st.GetSetting("entrance_code")), "/"); ent != "" {
			fmt.Printf("Entrance       : /%s (or /entrance/%s)\n", ent, ent)
		} else {
			fmt.Printf("Entrance       : (disabled)\n")
		}
		fmt.Printf("Local Auth Ovr : %s\n", st.GetSetting("local_auth_override"))
		fmt.Printf("Network Region : %s\n", st.GetSetting("network_region"))
		fmt.Printf("IP Whitelist   : %s\n", st.GetSetting("ip_whitelist"))
	case "update":
		var uURL, uRepo, uFile string
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "-h", "--help":
				fmt.Println("Usage: panel update [--url <binary_or_gz_url>] [--repo <owner/repo>] [--file <local_path>]")
				return true
			case "--url":
				if i+1 < len(rest) {
					uURL = rest[i+1]
					i++
				}
			case "--repo":
				if i+1 < len(rest) {
					uRepo = rest[i+1]
					i++
				}
			case "--file":
				if i+1 < len(rest) {
					uFile = rest[i+1]
					i++
				}
			}
		}
		if uURL == "" {
			uURL = strings.TrimSpace(st.GetSetting("update_url"))
		}
		if uRepo == "" {
			uRepo = strings.TrimSpace(st.GetSetting("update_repo"))
			if uRepo == "" {
				uRepo = version.DefaultRepo
			}
		}
		if runtime.GOOS != "linux" {
			fmt.Printf("[PANEL-AGENT] (win-mock) update target: repo=%s url=%s file=%s\n", uRepo, uURL, uFile)
			return true
		}
		agentDataDir := st.DataDir
		agentWebPort := strings.TrimSpace(os.Getenv("PANEL_WEB_PORT"))
		if agentWebPort == "" {
			agentWebPort = strings.TrimSpace(st.GetSetting("web_port"))
		}
		_ = st.Close()
		var scriptArgs []string
		if uFile != "" {
			scriptArgs = append(scriptArgs, "--file", uFile)
		} else if uURL != "" {
			scriptArgs = append(scriptArgs, "--url", uURL)
		} else {
			scriptArgs = append(scriptArgs, "--repo", uRepo)
		}
		q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
		quoted := make([]string, len(scriptArgs))
		for i, a := range scriptArgs {
			quoted[i] = q(a)
		}
		rawURL := fmt.Sprintf("https://raw.githubusercontent.com/%s/main/scripts/update.sh", uRepo)
		useLocal := false
		if b, rerr := os.ReadFile("/opt/panel/update.sh"); rerr == nil && strings.Contains(string(b), "PANEL_TARGET") {
			useLocal = true
		}
		var c *exec.Cmd
		if useLocal {
			c = exec.Command("bash", append([]string{"/opt/panel/update.sh"}, scriptArgs...)...)
		} else {
			argStr := strings.Join(quoted, " ")
			rawCmd := fmt.Sprintf(`tmp="$(mktemp)"; trap 'rm -f "$tmp"' EXIT; if curl -fsSL --connect-timeout 15 --max-time 60 %s -o "$tmp"; then bash "$tmp" %s; else echo "[Panel] ERROR: failed to fetch update.sh"; exit 1; fi`, q(rawURL), argStr)
			c = exec.Command("bash", "-c", rawCmd)
		}
		env := append([]string{}, os.Environ()...)
		if strings.TrimSpace(os.Getenv("PANEL_TARGET")) == "" {
			env = append(env, "PANEL_TARGET=agent")
		}
		if strings.TrimSpace(os.Getenv("PANEL_DATA_DIR")) == "" && agentDataDir != "" {
			env = append(env, "PANEL_DATA_DIR="+agentDataDir)
		}
		if strings.TrimSpace(os.Getenv("PANEL_WEB_PORT")) == "" && agentWebPort != "" {
			env = append(env, "PANEL_WEB_PORT="+agentWebPort)
		}
		c.Env = env
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			log.Fatalf("update failed: %v", err)
		}
	case "reset-password":
		newPass := ""
		if len(rest) > 0 {
			newPass = rest[0]
		} else {
			newPass = vault.RandomHex(6)
		}
		_, err := st.DB.Exec(`UPDATE users SET password_hash=?, failed_attempts=0, locked_until=0, updated_at=? WHERE username='admin'`,
			store.HashPassword(newPass), time.Now().Unix())
		if err != nil {
			log.Fatalf("reset-password failed: %v", err)
		}
		_ = st.SetSetting("local_auth_override", "true", false)
		_, _ = st.DB.Exec(`DELETE FROM ip_blacklist`)
		_, _ = st.DB.Exec(`DELETE FROM sessions`)
		_ = os.Remove(filepath.Join(st.DataDir, "init_admin.txt"))
		fmt.Printf("[PANEL-AGENT] admin password reset to: %s (local_auth_override enabled)\n", newPass)
	case "reset-2fa":
		_, _ = st.DB.Exec(`UPDATE users SET totp_enabled=0, totp_secret_enc='' WHERE username='admin'`)
		fmt.Println("[PANEL-AGENT] 2FA (TOTP) disabled for admin")
	case "reset-whitelist":
		_ = st.SetSetting("ip_whitelist", "[]", false)
		fmt.Println("[PANEL-AGENT] IP whitelist cleared")
	case "reset-blacklist", "unban":
		if len(rest) > 0 && strings.TrimSpace(rest[0]) != "" {
			ip := strings.TrimSpace(rest[0])
			_, _ = st.DB.Exec(`DELETE FROM ip_blacklist WHERE ip=?`, ip)
			fmt.Printf("[PANEL-AGENT] IP %s removed from blacklist\n", ip)
		} else {
			_, _ = st.DB.Exec(`DELETE FROM ip_blacklist`)
			_, _ = st.DB.Exec(`UPDATE users SET failed_attempts=0, locked_until=0`)
			fmt.Println("[PANEL-AGENT] All IP blacklist entries cleared")
		}
	case "reset-entrance":
		if len(rest) > 0 && strings.Trim(strings.TrimSpace(rest[0]), "/") != "" {
			code := strings.Trim(strings.TrimSpace(rest[0]), "/")
			_ = st.SetSetting("entrance_code", code, false)
			_ = st.SetSetting("local_auth_override", "true", false)
			fmt.Printf("[PANEL-AGENT] Secret entrance set to: /%s (local_auth_override enabled)\n", code)
		} else {
			_ = st.SetSetting("entrance_code", "", false)
			_ = st.SetSetting("local_auth_override", "true", false)
			fmt.Println("[PANEL-AGENT] Secret entrance cleared (local_auth_override enabled)")
		}
	case "reset-https":
		_ = st.SetSetting("panel_https_cert_id", "", false)
		_ = st.SetSetting("panel_https", "false", false)
		_ = os.Remove(filepath.Join(st.DataDir, "panel-tls.crt"))
		_ = os.Remove(filepath.Join(st.DataDir, "panel-tls.key"))
		_ = os.Remove(filepath.Join(st.DataDir, "panel-acme.crt"))
		_ = os.Remove(filepath.Join(st.DataDir, "panel-acme.key"))
		fmt.Println("[PANEL-AGENT] Custom HTTPS certificate cleared and self-signed TLS files reset")
	}
	return true
}

func resolveAgentWebPort(flagVal, storedVal string) string {
	raw := strings.TrimSpace(flagVal)
	if raw == "" {
		raw = strings.TrimSpace(storedVal)
	}
	if raw == "" {
		return "18888"
	}
	if raw == "0" || strings.EqualFold(raw, "off") {
		return ""
	}
	if n, err := strconv.Atoi(raw); err == nil && n >= 1 && n <= 65535 {
		return strconv.Itoa(n)
	}
	return "18888"
}

func main() {
	if runAgentRescueCLI(os.Args[1:]) {
		return
	}

	masterURL := flag.String("master", os.Getenv("PANEL_MASTER_URL"), "Master WebSocket URL, e.g. wss://198.51.100.10:19999/ws/agent")
	token := flag.String("token", os.Getenv("PANEL_ENROLL_TOKEN"), "Node enroll token")
	nodeID := flag.String("node-id", os.Getenv("PANEL_NODE_ID"), "Assigned node ID")
	dataDir := flag.String("data", "./agent-data", "Agent state dir")
	webPort := flag.String("web-port", os.Getenv("PANEL_WEB_PORT"), "Standalone Web UI port (default 18888; 0 or off to disable)")
	tlsSHA256 := flag.String("tls-sha256", os.Getenv("PANEL_TLS_SHA256"), "Pinned master TLS leaf certificate SHA-256 hex")
	showVersion := flag.Bool("version", false, "Print agent version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println(version.Version)
		os.Exit(0)
	}

	if *masterURL == "" || *token == "" {
		log.Fatal("panel-agent requires --master and --token")
	}

	prov := provider.New(*dataDir)
	v, verr := vault.LoadOrInit(*dataDir)
	if verr != nil {
		log.Fatalf("agent vault init: %v", verr)
	}
	st, err := store.Open(*dataDir, v)
	if err != nil {
		log.Fatalf("agent store init: %v", err)
	}
	defer st.Close()

	sigCtx, stopSig := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSig()

	agentSrv := api.NewAgentServer(st, prov)
	defer agentSrv.Close()
	nqJobs := newNQAgentJobs()

	localMux := http.NewServeMux()
	localMux.Handle("/", agentSrv.AgentLocalRouter())
	localMux.HandleFunc("/api/v1/agent/config-sync", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			NetworkRegion     string  `json:"network_region"`
			OutboundProxy     string  `json:"outbound_proxy"`
			AdminPasswordHash string  `json:"admin_password_hash"`
			EntranceCode      *string `json:"entrance_code"`
			PublicIP          string  `json:"public_ip"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, 400, 40001, nil, err.Error())
			return
		}
		if req.NetworkRegion != "" {
			_ = st.SetSetting("network_region", req.NetworkRegion, false)
		}
		_ = st.SetSetting("outbound_proxy", req.OutboundProxy, req.OutboundProxy != "")
		if pubIP := strings.TrimSpace(req.PublicIP); pubIP != "" && pubIP != "127.0.0.1" {
			_, _ = st.DB.Exec(`UPDATE nodes SET public_ip=? WHERE is_local=1`, pubIP)
		}
		if st.GetSetting("local_auth_override") != "true" {
			if h := strings.TrimSpace(req.AdminPasswordHash); h != "" &&
				(strings.HasPrefix(h, "$argon2id$") || strings.HasPrefix(h, "$2a$") || strings.HasPrefix(h, "$2b$")) {
				_, _ = st.DB.Exec(`UPDATE users SET password_hash=?, failed_attempts=0, locked_until=0, updated_at=? WHERE username='admin'`, h, time.Now().Unix())
				_ = os.Remove(filepath.Join(*dataDir, "init_admin.txt"))
			}
			if req.EntranceCode != nil {
				_ = st.SetSetting("entrance_code", strings.Trim(strings.TrimSpace(*req.EntranceCode), "/"), false)
			}
		}
		writeJSON(w, 200, 0, nil, "ok")
	})

	localMux.HandleFunc("/api/v1/agent/nodequality/start", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			JobID  string `json:"job_id"`
			Script string `json:"script"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.JobID == "" || req.Script == "" {
			writeJSON(w, 400, 40001, nil, "job_id and script required")
			return
		}
		if err := nqJobs.start(req.JobID, req.Script); err != nil {
			writeJSON(w, 409, 40901, nil, err.Error())
			return
		}
		writeJSON(w, 200, 0, map[string]string{"job_id": req.JobID, "status": "running"}, "ok")
	})
	localMux.HandleFunc("/api/v1/agent/nodequality/status", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		cleanup := r.URL.Query().Get("cleanup") == "1"
		snap, ok := nqJobs.status(id, offset, cleanup)
		if !ok {
			writeJSON(w, 404, 40404, nil, "job not found")
			return
		}
		writeJSON(w, 200, 0, snap, "ok")
	})
	localMux.HandleFunc("/api/v1/agent/nodequality/cancel", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if !nqJobs.cancel(id) {
			writeJSON(w, 404, 40404, nil, "job not found")
			return
		}
		writeJSON(w, 200, 0, map[string]string{"job_id": id}, "ok")
	})

	u, err := url.Parse(*masterURL)
	if err != nil {
		log.Fatalf("invalid master url: %v", err)
	}
	isWSS := strings.EqualFold(u.Scheme, "wss")

	localMux.HandleFunc("/api/v1/agent/self-upgrade", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			URL       string `json:"url"`
			SHA256    string `json:"sha256"`
			TLSSHA256 string `json:"tls_sha256"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.URL == "" {
			writeJSON(w, 400, 40001, nil, "url required")
			return
		}
		if isWSS && !strings.HasPrefix(strings.ToLower(strings.TrimSpace(req.URL)), "https://") {
			writeJSON(w, 400, 40001, nil, "wss agent requires https upgrade URL")
			return
		}
		if req.SHA256 == "" {
			writeJSON(w, 400, 40001, nil, "sha256 is required for self-upgrade")
			return
		}
		dlU, dlErr := url.Parse(req.URL)
		if dlErr != nil || (dlU.Scheme != "http" && dlU.Scheme != "https") {
			writeJSON(w, 400, 40001, nil, "invalid upgrade URL")
			return
		}
		pin := strings.TrimSpace(req.TLSSHA256)
		if pin == "" && strings.EqualFold(dlU.Hostname(), u.Hostname()) {
			pin = strings.TrimSpace(*tlsSHA256)
		}
		var tlsCfg *tls.Config
		if pin != "" {
			tlsCfg = vault.NewPinnedTLSConfig(pin)
		} else {
			tlsCfg = &tls.Config{MinVersion: tls.VersionTLS12}
		}
		httpClient := &http.Client{
			Timeout: 2 * time.Minute,
			Transport: &http.Transport{
				TLSClientConfig: tlsCfg,
			},
		}
		resp, err := httpClient.Get(req.URL)
		if err != nil {
			writeJSON(w, 400, 40001, nil, err.Error())
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			writeJSON(w, 400, 40001, nil, "upgrade download HTTP "+strconv.Itoa(resp.StatusCode))
			return
		}
		exe, _ := os.Executable()
		tmp := exe + ".new"
		f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			writeJSON(w, 400, 40001, nil, err.Error())
			return
		}
		h := sha256.New()
		const maxUpgradeBytes = 256 << 20
		written, copyErr := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxUpgradeBytes+1))
		_ = f.Close()
		if copyErr != nil {
			_ = os.Remove(tmp)
			writeJSON(w, 400, 40001, nil, copyErr.Error())
			return
		}
		if written > maxUpgradeBytes {
			_ = os.Remove(tmp)
			writeJSON(w, 400, 40001, nil, "upgrade binary exceeds 256 MiB limit")
			return
		}
		if runtime.GOOS == "linux" {
			hdr := make([]byte, 4)
			if rf, rerr := os.Open(tmp); rerr == nil {
				_, _ = io.ReadFull(rf, hdr)
				_ = rf.Close()
			}
			if hdr[0] != 0x7f || hdr[1] != 'E' || hdr[2] != 'L' || hdr[3] != 'F' {
				_ = os.Remove(tmp)
				writeJSON(w, 400, 40001, nil, "downloaded upgrade is not a valid Linux ELF binary")
				return
			}
		}
		got := hex.EncodeToString(h.Sum(nil))
		if !strings.EqualFold(got, strings.TrimSpace(req.SHA256)) {
			_ = os.Remove(tmp)
			writeJSON(w, 400, 40001, nil, "sha256 mismatch")
			return
		}
		if runtime.GOOS == "linux" {
			vctx, vcancel := context.WithTimeout(context.Background(), 5*time.Second)
			verr := exec.CommandContext(vctx, tmp, "--version").Run()
			vcancel()
			if verr != nil {
				_ = os.Remove(tmp)
				writeJSON(w, 400, 40001, nil, "downloaded upgrade binary failed --version self-check")
				return
			}
		}
		_ = copySimpleFile(exe, exe+".bak")
		pendingPath := filepath.Join(*dataDir, "upgrade.pending")
		_ = os.WriteFile(pendingPath, []byte(fmt.Sprintf("%d\n", time.Now().Unix())), 0o600)
		if err := os.Rename(tmp, exe); err != nil {
			_ = os.Remove(tmp)
			_ = os.Remove(pendingPath)
			writeJSON(w, 400, 40001, nil, err.Error())
			return
		}
		writeJSON(w, 200, 0, map[string]string{"sha256": got}, "upgraded")
		go func() {
			time.Sleep(500 * time.Millisecond)
			stopSig()
		}()
	})

	// Start standalone Panel Web UI (default :18888; gracefully skipped if already occupied or agent_lite build)
	effectiveWebPort := resolveAgentWebPort(*webPort, st.GetSetting("web_port"))
	if embedfs.LiteBuild {
		if effectiveWebPort != "" {
			log.Printf("[agent] agent_lite build: standalone Web UI disabled")
		}
		effectiveWebPort = ""
	}
	activeWebPort := ""
	var webSrv *http.Server
	if effectiveWebPort != "" {
		_ = st.SetSetting("web_port", effectiveWebPort, false)
		webAddr := ":" + effectiveWebPort
		webLn, lerr := net.Listen("tcp", webAddr)
		if lerr != nil {
			log.Printf("[agent] standalone Web UI port :%s unavailable (%v); continuing in agent-only mode", effectiveWebPort, lerr)
		} else {
			activeWebPort = effectiveWebPort
			isLocalDev := runtime.GOOS != "linux" || os.Getenv("PANEL_ALLOW_HTTP") == "1" || os.Getenv("PANEL_DEV") == "1"
			useHTTPS := !isLocalDev || st.GetSetting("panel_https") == "true"
			var tlsSelfSigned bool
			if useHTTPS {
				if certID := strings.TrimSpace(st.GetSetting("panel_https_cert_id")); certID != "" {
					if cerr := api.SyncPanelCertFromDB(st, certID); cerr != nil {
						log.Printf("[agent] failed to sync configured HTTPS certificate (%s): %v", certID, cerr)
					}
				}
				var localPubIP string
				_ = st.DB.QueryRow(`SELECT public_ip FROM nodes WHERE is_local=1 LIMIT 1`).Scan(&localPubIP)
				var extraIPs []string
				if ip := strings.TrimSpace(localPubIP); ip != "" && ip != "127.0.0.1" {
					extraIPs = append(extraIPs, ip)
				}
				if selfKP, _, _, _, cerr := vault.EnsureSelfSignedCert(*dataDir, extraIPs, nil); cerr != nil {
					log.Printf("[agent] failed to initialize TLS cert (%v); falling back to HTTP on :%s", cerr, activeWebPort)
					useHTTPS = false
				} else {
					var tlsReady atomic.Bool
					hrc := vault.NewHotReloadCert(
						filepath.Join(*dataDir, "panel-acme.crt"),
						filepath.Join(*dataDir, "panel-acme.key"),
						selfKP,
						func(fp string, selfSigned bool) {
							agentSrv.SetTLSInfo(true, selfSigned, fp)
							log.Printf("[agent] TLS certificate active (self_signed=%v, sha256=%s)", selfSigned, fp)
							if tlsReady.Load() {
								agentSrv.NotifyTLSReplaced(fp, selfSigned)
							}
						},
					)
					_, initFP, initSelf := hrc.Active()
					tlsReady.Store(true)
					tlsSelfSigned = initSelf
					tlsCfg := &tls.Config{GetCertificate: hrc.GetCertificate, MinVersion: tls.VersionTLS12}
					agentSrv.SetTLSInfo(true, tlsSelfSigned, initFP)
					agentSrv.SetTLSReloader(func() (string, bool) {
						_, fp, self := hrc.ForceReload()
						return fp, self
					})
					agentSrv.SetTLSStatusFunc(hrc.Status)
					go func() {
						t := time.NewTicker(60 * time.Second)
						defer t.Stop()
						for {
							select {
							case <-sigCtx.Done():
								return
							case <-t.C:
								hrc.Active()
							}
						}
					}()
					webLn = vault.NewTLSOrRedirectListener(webLn, tlsCfg)
				}
			}
			entSuffix := ""
			if ent := strings.Trim(strings.TrimSpace(st.GetSetting("entrance_code")), "/"); ent != "" {
				entSuffix = "/" + ent
			}
			webSrv = &http.Server{
				Addr:              webAddr,
				Handler:           agentSrv.Router(true),
				ReadHeaderTimeout: 10 * time.Second,
				IdleTimeout:       60 * time.Second,
			}
			go func() {
				if useHTTPS {
					log.Printf("[agent] Standalone Panel Web UI (HTTPS) listening on https://0.0.0.0:%s%s (data=%s, self_signed=%v)", activeWebPort, entSuffix, *dataDir, tlsSelfSigned)
				} else {
					log.Printf("[agent] Standalone Panel Web UI (HTTP) listening on http://0.0.0.0:%s%s (data=%s)", activeWebPort, entSuffix, *dataDir)
				}
				if serr := webSrv.Serve(webLn); serr != nil && serr != http.ErrServerClosed {
					log.Printf("[agent] standalone Web UI server stopped: %v", serr)
				}
			}()
		}
	}
	defer func() {
		if webSrv != nil {
			shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = webSrv.Shutdown(shutCtx)
		}
	}()

	secretFile := filepath.Join(*dataDir, "agent.secret")
	q := u.Query()
	q.Set("node_id", *nodeID)
	q.Set("os", runtime.GOOS)
	q.Set("arch", runtime.GOARCH)
	q.Set("version", version.Version)
	q.Set("commit", version.ShortCommit())
	q.Set("cap", "rotate")
	if activeWebPort != "" {
		q.Set("web_port", activeWebPort)
	}
	u.RawQuery = q.Encode()

	dialer := websocket.Dialer{
		HandshakeTimeout: 12 * time.Second,
	}
	if isWSS {
		dialer.TLSClientConfig = vault.NewPinnedTLSConfig(*tlsSHA256)
	}

	pendingFile := filepath.Join(*dataDir, "upgrade.pending")
	exePath, _ := os.Executable()
	var verifyOnce sync.Once
	var rollbackTimer *time.Timer
	if exePath != "" {
		if _, perr := os.Stat(pendingFile); perr == nil {
			bakPath := exePath + ".bak"
			if _, berr := os.Stat(bakPath); berr == nil {
				rollbackTimer = time.AfterFunc(90*time.Second, func() {
					if rerr := os.Rename(bakPath, exePath); rerr == nil {
						_ = os.Remove(pendingFile)
						log.Printf("[agent] upgrade health-check timed out after 90s; rolled back to previous binary")
					} else {
						log.Printf("[agent] upgrade rollback rename failed: %v", rerr)
					}
					stopSig()
				})
			}
		}
	}
	onConnected := func() {
		verifyOnce.Do(func() {
			if rollbackTimer != nil {
				rollbackTimer.Stop()
				log.Printf("[agent] upgrade verified after successful master connection")
			}
			_ = os.Remove(pendingFile)
		})
	}

	var eventSendMu sync.RWMutex
	var activeEventSend func(nodehub.RPCResponse) error
	agentSrv.SetOnAgentEvent(func(event, category, level, title, msg string) {
		eventSendMu.RLock()
		fn := activeEventSend
		eventSendMu.RUnlock()
		if fn == nil {
			return
		}
		body, _ := json.Marshal(nodehub.AgentEvent{
			Event:    event,
			Category: category,
			Level:    level,
			Title:    title,
			Message:  msg,
		})
		_ = fn(nodehub.RPCResponse{ReqID: "agent_event", Status: 200, Body: body})
	})

	backoff := 2 * time.Second
	for {
		if sigCtx.Err() != nil {
			return
		}
		authTok := *token
		if b, rerr := os.ReadFile(secretFile); rerr == nil {
			if s := strings.TrimSpace(string(b)); s != "" {
				authTok = s
			}
		}
		startConn := time.Now()
		err := runAgentLoop(sigCtx, u.String(), authTok, secretFile, dialer, localMux, prov, agentSrv.MetricsSnapshot, agentSrv.StackComposeFile, onConnected, func(fn func(nodehub.RPCResponse) error) {
			eventSendMu.Lock()
			activeEventSend = fn
			eventSendMu.Unlock()
		})
		if sigCtx.Err() != nil {
			return
		}
		if time.Since(startConn) > 30*time.Second {
			backoff = 2 * time.Second
		}
		jitter := time.Duration(rand.Intn(1000)) * time.Millisecond
		log.Printf("[agent] disconnected: %v, reconnecting in %s", err, backoff+jitter)
		select {
		case <-sigCtx.Done():
			return
		case <-time.After(backoff + jitter):
		}
		backoff *= 2
		if backoff > 60*time.Second {
			backoff = 60 * time.Second
		}
	}
}

func copySimpleFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	_ = out.Close()
	return err
}

type agentStreamHandle struct {
	writeFn  func([]byte) error
	eofFn    func() error
	resizeFn func(int, int) error
	closeFn  func()
}

type streamHTTPWriter struct {
	headers  http.Header
	code     int
	headSent bool
	sendHead func(int, http.Header) error
	sendBody func([]byte) error
}

func (w *streamHTTPWriter) Header() http.Header { return w.headers }
func (w *streamHTTPWriter) WriteHeader(c int) {
	if w.headSent {
		return
	}
	w.code = c
	w.headSent = true
	_ = w.sendHead(c, w.headers)
}
func (w *streamHTTPWriter) Write(p []byte) (int, error) {
	if !w.headSent {
		w.WriteHeader(http.StatusOK)
	}
	if len(p) == 0 {
		return 0, nil
	}
	const chunk = 256 * 1024
	total := 0
	for len(p) > 0 {
		n := len(p)
		if n > chunk {
			n = chunk
		}
		if err := w.sendBody(p[:n]); err != nil {
			return total, err
		}
		total += n
		p = p[n:]
	}
	return total, nil
}

func runAgentLoop(ctx context.Context, wsURL, authToken, secretFile string, dialer websocket.Dialer, handler http.Handler, prov provider.OSProvider, metricsFn func() nodehub.NodeMetricSnapshot, stackFileFn func(string) (string, error), onConnected func(), setEventSender func(func(nodehub.RPCResponse) error)) error {
	hdr := http.Header{"X-Enroll-Token": []string{authToken}}
	conn, _, err := dialer.DialContext(ctx, wsURL, hdr)
	if err != nil {
		return err
	}
	defer conn.Close()
	if onConnected != nil {
		onConnected()
	}
	conn.SetReadLimit(64 << 20)
	_ = conn.SetReadDeadline(time.Now().Add(45 * time.Second))
	if parsed, perr := url.Parse(wsURL); perr == nil {
		log.Printf("[agent] connected to %s://%s%s", parsed.Scheme, parsed.Host, parsed.Path)
	}

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()

	var wmu sync.Mutex
	sendJSON := func(v any) error {
		wmu.Lock()
		defer wmu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
		return conn.WriteJSON(v)
	}
	if setEventSender != nil {
		setEventSender(func(r nodehub.RPCResponse) error { return sendJSON(r) })
		defer setEventSender(nil)
	}
	conn.SetPingHandler(func(appData string) error {
		_ = conn.SetReadDeadline(time.Now().Add(45 * time.Second))
		wmu.Lock()
		defer wmu.Unlock()
		return conn.WriteControl(websocket.PongMessage, []byte(appData), time.Now().Add(10*time.Second))
	})
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(45 * time.Second))
		return nil
	})

	var smu sync.Mutex
	streams := make(map[string]*agentStreamHandle)
	defer func() {
		smu.Lock()
		for id, h := range streams {
			delete(streams, id)
			if h.closeFn != nil {
				h.closeFn()
			}
		}
		smu.Unlock()
	}()

	closeStream := func(sid string) {
		smu.Lock()
		h, ok := streams[sid]
		if ok {
			delete(streams, sid)
		}
		smu.Unlock()
		if ok && h.closeFn != nil {
			h.closeFn()
		}
	}

	openStream := func(rq nodehub.RPCRequest) {
		sid := rq.StreamID
		sendData := func(b []byte) {
			if len(b) == 0 {
				return
			}
			_ = sendJSON(nodehub.RPCResponse{
				Type:     "stream_data",
				StreamID: sid,
				DataB64:  base64.StdEncoding.EncodeToString(b),
			})
		}
		sendClosed := func() {
			closeStream(sid)
			_ = sendJSON(nodehub.RPCResponse{Type: "stream_close", StreamID: sid})
		}

		switch rq.Kind {
		case "docker_logs":
			cleanID, verr := docker.ValidateContainerRef(rq.Target)
			if verr != nil {
				sendData([]byte("invalid container: " + verr.Error() + "\n"))
				sendClosed()
				return
			}
			ctx, cancel := context.WithCancel(context.Background())
			cmd := exec.CommandContext(ctx, "docker", "logs", "-f", "--tail", "200", cleanID)
			stdout, perr := cmd.StdoutPipe()
			if perr != nil {
				cancel()
				sendData([]byte("logs error: " + perr.Error() + "\n"))
				sendClosed()
				return
			}
			cmd.Stderr = cmd.Stdout
			if serr := cmd.Start(); serr != nil {
				cancel()
				sendData([]byte("logs error: " + serr.Error() + "\n"))
				sendClosed()
				return
			}
			smu.Lock()
			streams[sid] = &agentStreamHandle{closeFn: cancel}
			smu.Unlock()
			go func() {
				defer cancel()
				defer sendClosed()
				buf := make([]byte, 4096)
				for {
					n, rerr := stdout.Read(buf)
					if n > 0 {
						sendData(buf[:n])
					}
					if rerr != nil {
						break
					}
				}
				_ = cmd.Wait()
			}()

		case "docker_stack_logs":
			if stackFileFn == nil {
				sendData([]byte("compose logs unsupported\n"))
				sendClosed()
				return
			}
			composeFile, cerr := stackFileFn(rq.Target)
			if cerr != nil {
				sendData([]byte("compose stack error: " + cerr.Error() + "\n"))
				sendClosed()
				return
			}
			ctx, cancel := context.WithCancel(context.Background())
			cmd := exec.CommandContext(ctx, "docker", "compose", "-f", composeFile, "logs", "-f", "--tail", "200", "--no-color")
			stdout, perr := cmd.StdoutPipe()
			if perr != nil {
				cancel()
				sendData([]byte("compose logs error: " + perr.Error() + "\n"))
				sendClosed()
				return
			}
			cmd.Stderr = cmd.Stdout
			if serr := cmd.Start(); serr != nil {
				cancel()
				sendData([]byte("compose logs error: " + serr.Error() + "\n"))
				sendClosed()
				return
			}
			smu.Lock()
			streams[sid] = &agentStreamHandle{closeFn: cancel}
			smu.Unlock()
			go func() {
				defer cancel()
				defer sendClosed()
				buf := make([]byte, 4096)
				for {
					n, rerr := stdout.Read(buf)
					if n > 0 {
						sendData(buf[:n])
					}
					if rerr != nil {
						break
					}
				}
				_ = cmd.Wait()
			}()

		case "docker_exec", "pty":
			var ptySess provider.PTYSession
			var perr error
			if rq.Kind == "docker_exec" {
				cleanID, verr := docker.ValidateContainerRef(rq.Target)
				if verr != nil {
					sendData([]byte("invalid container: " + verr.Error() + "\r\n"))
					sendClosed()
					return
				}
				ptySess, perr = prov.SpawnExecPTY("docker", "exec", "-it", cleanID, "/bin/sh", "-c", "command -v bash >/dev/null 2>&1 && exec bash || exec sh")
			} else {
				ptySess, perr = prov.SpawnPTYInDir(rq.Target)
			}
			if perr != nil {
				sendData([]byte("PTY error: " + perr.Error() + "\r\n"))
				sendClosed()
				return
			}
			smu.Lock()
			streams[sid] = &agentStreamHandle{
				writeFn: func(p []byte) error {
					_, werr := ptySess.Write(p)
					return werr
				},
				resizeFn: func(cols, rows int) error {
					return ptySess.Resize(uint16(cols), uint16(rows))
				},
				closeFn: func() {
					_ = ptySess.Close()
				},
			}
			smu.Unlock()
			go func() {
				defer sendClosed()
				buf := make([]byte, 4096)
				for {
					n, rerr := ptySess.Read(buf)
					if n > 0 {
						sendData(buf[:n])
					}
					if rerr != nil {
						return
					}
				}
			}()

		case "http_stream":
			pr, pw := io.Pipe()
			smu.Lock()
			streams[sid] = &agentStreamHandle{
				writeFn: func(b []byte) error {
					_, werr := pw.Write(b)
					return werr
				},
				eofFn: func() error {
					return pw.Close()
				},
				closeFn: func() {
					_ = pw.CloseWithError(io.ErrClosedPipe)
				},
			}
			smu.Unlock()
			go func() {
				defer sendClosed()
				defer pr.Close()
				httpReq, rerr := http.NewRequest(rq.Method, rq.Path, pr)
				if rerr != nil {
					_ = sendJSON(nodehub.RPCResponse{
						Type:     "stream_data",
						StreamID: sid,
						Kind:     "http_head",
						Status:   400,
						Error:    rerr.Error(),
					})
					return
				}
				for k, v := range rq.Headers {
					httpReq.Header.Set(k, v)
				}
				sw := &streamHTTPWriter{
					headers: http.Header{},
					code:    200,
					sendHead: func(code int, hdr http.Header) error {
						flat := make(map[string]string)
						for _, hk := range []string{"Content-Type", "Content-Disposition", "Content-Length", "Content-Security-Policy", "X-Content-Type-Options"} {
							if hv := hdr.Get(hk); hv != "" {
								flat[hk] = hv
							}
						}
						return sendJSON(nodehub.RPCResponse{
							Type:     "stream_data",
							StreamID: sid,
							Kind:     "http_head",
							Status:   code,
							Headers:  flat,
						})
					},
					sendBody: func(b []byte) error {
						return sendJSON(nodehub.RPCResponse{
							Type:     "stream_data",
							StreamID: sid,
							DataB64:  base64.StdEncoding.EncodeToString(b),
						})
					},
				}
				handler.ServeHTTP(sw, httpReq)
				if !sw.headSent {
					sw.WriteHeader(http.StatusOK)
				}
			}()

		default:
			sendData([]byte("unsupported stream kind: " + rq.Kind + "\n"))
			sendClosed()
		}
	}

	go func() {
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				var snap []byte
				if metricsFn != nil {
					snap, _ = json.Marshal(metricsFn())
				}
				_ = sendJSON(nodehub.RPCResponse{ReqID: "heartbeat", Status: 200, Body: snap})
			}
		}
	}()

	for {
		var req nodehub.RPCRequest
		if err := conn.ReadJSON(&req); err != nil {
			return err
		}
		_ = conn.SetReadDeadline(time.Now().Add(45 * time.Second))
		switch req.Type {
		case "rotate_secret":
			if req.DataB64 != "" {
				if rawSec, derr := base64.StdEncoding.DecodeString(req.DataB64); derr == nil && len(rawSec) > 0 {
					tmpSec := secretFile + ".tmp"
					if werr := os.WriteFile(tmpSec, append(rawSec, '\n'), 0o600); werr == nil {
						if rerr := os.Rename(tmpSec, secretFile); rerr == nil {
							_ = sendJSON(nodehub.RPCResponse{ReqID: "rotate_ack", Status: 200})
						} else {
							_ = os.Remove(tmpSec)
						}
					}
				}
			}
			continue
		case "stream_open":
			go openStream(req)
			continue
		case "stream_data":
			smu.Lock()
			h := streams[req.StreamID]
			smu.Unlock()
			if h != nil && h.writeFn != nil && req.DataB64 != "" {
				if raw, derr := base64.StdEncoding.DecodeString(req.DataB64); derr == nil {
					_ = h.writeFn(raw)
				}
			}
			continue
		case "stream_eof":
			smu.Lock()
			h := streams[req.StreamID]
			smu.Unlock()
			if h != nil && h.eofFn != nil {
				_ = h.eofFn()
			}
			continue
		case "stream_resize":
			smu.Lock()
			h := streams[req.StreamID]
			smu.Unlock()
			if h != nil && h.resizeFn != nil && req.Cols > 0 && req.Rows > 0 {
				_ = h.resizeFn(req.Cols, req.Rows)
			}
			continue
		case "stream_close":
			closeStream(req.StreamID)
			continue
		}

		go func(rq nodehub.RPCRequest) {
			reqBody := []byte(rq.Body)
			if len(reqBody) == 0 && rq.BodyB64 != "" {
				if dec, derr := base64.StdEncoding.DecodeString(rq.BodyB64); derr == nil {
					reqBody = dec
				}
			}
			httpReq, _ := http.NewRequest(rq.Method, rq.Path, bytes.NewReader(reqBody))
			for k, v := range rq.Headers {
				httpReq.Header.Set(k, v)
			}
			rec := &memRecorder{headers: http.Header{}, code: 200, maxBytes: 48 << 20}
			handler.ServeHTTP(rec, httpReq)
			if rec.overflow {
				_ = sendJSON(nodehub.RPCResponse{
					ReqID:  rq.ReqID,
					Status: http.StatusRequestEntityTooLarge,
					Error:  "agent response exceeded 48 MiB buffer",
				})
				return
			}
			flatHdr := make(map[string]string)
			for _, hk := range []string{"Content-Type", "Content-Disposition", "Content-Length", "Content-Security-Policy", "X-Content-Type-Options"} {
				if hv := rec.headers.Get(hk); hv != "" {
					flatHdr[hk] = hv
				}
			}
			respMsg := nodehub.RPCResponse{
				ReqID:   rq.ReqID,
				Status:  rec.code,
				Headers: flatHdr,
			}
			raw := rec.buf.Bytes()
			ct := strings.ToLower(rec.headers.Get("Content-Type"))
			if len(raw) > 0 {
				trimmed := strings.TrimSpace(string(raw))
				if (ct == "" || strings.Contains(ct, "json")) && json.Valid(raw) && (strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[")) {
					respMsg.Body = raw
				} else {
					respMsg.BodyB64 = base64.StdEncoding.EncodeToString(raw)
				}
			}
			if err := sendJSON(respMsg); err != nil {
				_ = sendJSON(nodehub.RPCResponse{
					ReqID:  rq.ReqID,
					Status: http.StatusBadGateway,
					Error:  "encode agent response: " + err.Error(),
				})
			}
		}(req)
	}
}

type memRecorder struct {
	headers  http.Header
	buf      bytes.Buffer
	code     int
	maxBytes int
	overflow bool
}

func (m *memRecorder) Header() http.Header { return m.headers }
func (m *memRecorder) Write(b []byte) (int, error) {
	if m.maxBytes > 0 && m.buf.Len()+len(b) > m.maxBytes {
		m.overflow = true
		return 0, io.ErrShortBuffer
	}
	return m.buf.Write(b)
}
func (m *memRecorder) WriteHeader(c int) { m.code = c }

func writeJSON(w http.ResponseWriter, httpStatus, code int, data any, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(httpStatus)
	_ = json.NewEncoder(w).Encode(map[string]any{"code": code, "data": data, "message": msg})
	_ = io.Discard
}

type nqAgentJob struct {
	mu         sync.Mutex
	id         string
	status     string // running | done | failed | cancelled
	exitCode   int
	errMsg     string
	buf        []byte
	finishedAt time.Time
	cancelFn   context.CancelFunc
}

type nqAgentJobManager struct {
	mu   sync.Mutex
	jobs map[string]*nqAgentJob
}

func newNQAgentJobs() *nqAgentJobManager {
	return &nqAgentJobManager{jobs: make(map[string]*nqAgentJob)}
}

func (m *nqAgentJobManager) sweepLocked() {
	cutoff := time.Now().Add(-10 * time.Minute)
	for id, j := range m.jobs {
		j.mu.Lock()
		doneOld := j.status != "running" && !j.finishedAt.IsZero() && j.finishedAt.Before(cutoff)
		j.mu.Unlock()
		if doneOld {
			delete(m.jobs, id)
		}
	}
}

func (m *nqAgentJobManager) start(id, script string) error {
	m.mu.Lock()
	m.sweepLocked()
	if _, exists := m.jobs[id]; exists {
		m.mu.Unlock()
		return os.ErrExist
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	j := &nqAgentJob{
		id:       id,
		status:   "running",
		cancelFn: cancel,
	}
	m.jobs[id] = j
	m.mu.Unlock()

	go func() {
		defer cancel()
		const maxBuf = 16 * 1024 * 1024
		code, err := toolsmgr.RunLocalScript(ctx, script, func(chunk []byte) {
			j.mu.Lock()
			rem := maxBuf - len(j.buf)
			if rem > 0 {
				if len(chunk) > rem {
					chunk = chunk[:rem]
				}
				j.buf = append(j.buf, chunk...)
			}
			j.mu.Unlock()
		})
		j.mu.Lock()
		j.exitCode = code
		j.finishedAt = time.Now()
		if ctx.Err() == context.Canceled {
			j.status = "cancelled"
			j.errMsg = "cancelled"
		} else if err != nil {
			j.status = "failed"
			j.errMsg = err.Error()
		} else {
			j.status = "done"
		}
		j.mu.Unlock()
	}()
	return nil
}

func (m *nqAgentJobManager) status(id string, offset int, cleanup bool) (map[string]any, bool) {
	m.mu.Lock()
	j, ok := m.jobs[id]
	m.mu.Unlock()
	if !ok {
		return nil, false
	}

	j.mu.Lock()
	if offset < 0 {
		offset = 0
	}
	if offset > len(j.buf) {
		offset = len(j.buf)
	}
	end := len(j.buf)
	const maxChunk = 256 * 1024
	if end-offset > maxChunk {
		end = offset + maxChunk
	}
	chunkB64 := base64.StdEncoding.EncodeToString(j.buf[offset:end])
	resp := map[string]any{
		"job_id":      j.id,
		"status":      j.status,
		"exit_code":   j.exitCode,
		"error":       j.errMsg,
		"chunk_b64":   chunkB64,
		"next_offset": end,
	}
	finished := j.status != "running"
	j.mu.Unlock()

	if cleanup && finished && end == offset {
		m.mu.Lock()
		delete(m.jobs, id)
		m.mu.Unlock()
	}
	return resp, true
}

func (m *nqAgentJobManager) cancel(id string) bool {
	m.mu.Lock()
	j, ok := m.jobs[id]
	m.mu.Unlock()
	if !ok {
		return false
	}
	j.mu.Lock()
	fn := j.cancelFn
	j.mu.Unlock()
	if fn != nil {
		fn()
	}
	return true
}
