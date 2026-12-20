package tools

import (
	"archive/tar"
	"compress/gzip"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"panel/internal/server/proxyhttp"
	"panel/internal/server/tasks"
	"panel/internal/store"
	"panel/internal/vault"
)

const tsubasaFallbackVersion = "300.07"

var tsubasaBinaryNames = []string{"tsubasa-tun", "tsubasa-server", "tsubasa-client", "tsubasa-middle"}

type TunnelToolStatus struct {
	ID          string `json:"id"` // cloudflared | frpc | frps | realm | gost | tsubasa | hysteria2
	Name        string `json:"name"`
	Category    string `json:"category"`
	Installed   bool   `json:"installed"`
	Running     bool   `json:"running"`
	ServiceName string `json:"service_name"`
	Version     string `json:"version"`
	ConfigPath  string `json:"config_path"`
	ConfigText  string `json:"config_text"`
	ExtraArgs   string `json:"extra_args"`
}

var validTunnelIDs = map[string]bool{
	"cloudflared": true,
	"frpc":        true,
	"frps":        true,
	"realm":       true,
	"gost":        true,
	"tsubasa":     true,
	"hysteria2":   true,
}

func IsValidTunnelID(id string) bool {
	return validTunnelIDs[strings.ToLower(strings.TrimSpace(id))]
}

func (m *Manager) tunnelBaseDir() string {
	if m.st != nil && m.st.DataDir != "" {
		return filepath.Join(m.st.DataDir, "tunnels")
	}
	return "/opt/panel/data/tunnels"
}

func tunnelBinaryName(id string) string {
	switch id {
	case "tsubasa":
		return "tsubasa-tun"
	case "hysteria2":
		return "hysteria"
	default:
		return id
	}
}

func isTunnelInstalled(id, binPath, svcName string) bool {
	if _, err := os.Stat(binPath); err == nil {
		return true
	}
	if _, err := exec.LookPath(tunnelBinaryName(id)); err == nil {
		return true
	}
	if id == "tsubasa" {
		binDir := filepath.Dir(binPath)
		for _, nm := range tsubasaBinaryNames {
			if _, err := os.Stat(filepath.Join(binDir, nm)); err == nil {
				return true
			}
		}
	}
	if _, err := os.Stat("/etc/systemd/system/" + svcName + ".service"); err == nil {
		return true
	}
	return false
}

func defaultTunnelConfig(id, baseDir string) (ext string, text string) {
	switch id {
	case "cloudflared":
		return "env", "# Cloudflare Tunnel Token (Zero Trust -> Tunnels -> Configure)\nTUNNEL_TOKEN=\n"
	case "frpc":
		return "toml", "serverAddr = \"127.0.0.1\"\nserverPort = 7000\nauth.token = \"panel_frp_token\"\n\n[[proxies]]\nname = \"web\"\ntype = \"tcp\"\nlocalIP = \"127.0.0.1\"\nlocalPort = 80\nremotePort = 8080\n"
	case "frps":
		return "toml", "bindPort = 7000\nauth.token = \"panel_frp_token\"\nwebServer.addr = \"127.0.0.1\"\nwebServer.port = 7500\nwebServer.user = \"admin\"\nwebServer.password = \"admin\"\n"
	case "realm":
		return "toml", "[network]\nno_tcp = false\nuse_udp = true\n\n[[endpoints]]\nlisten = \"0.0.0.0:10080\"\nremote = \"127.0.0.1:80\"\n"
	case "gost":
		return "yaml", "services:\n  - name: tcp-forward-0\n    addr: \":18080\"\n    handler:\n      type: tcp\n    listener:\n      type: tcp\n    forwarder:\n      nodes:\n        - name: target-0\n          addr: \"127.0.0.1:80\"\n"
	case "tsubasa":
		return "toml", "# Tsubasa 协议配置 (https://github.com/AFK-in-RL/tsubasa)\n# 默认为 Exit / Full-IP VPN 网关模式 (tsubasa-tun)，适配 Yamabiko 客户端\nmode        = \"server\"\nlisten      = \":15300\"\ntun-addr    = \"10.9.0.1/24\"\ngateway     = true\nstreams     = true\nfec         = true\nobfs        = true\nobfs-prefix = \"tls\"\npassword    = \"\"\n"
	case "hysteria2":
		certDir := filepath.Join(baseDir, "hysteria2")
		certPath := filepath.ToSlash(filepath.Join(certDir, "server.crt"))
		keyPath := filepath.ToSlash(filepath.Join(certDir, "server.key"))
		return "yaml", fmt.Sprintf("# Hysteria 2 (hy2) 服务端配置\nlisten: :8443\n\ntls:\n  cert: %s\n  key: %s\n\n# 如需使用域名自动申请 Let's Encrypt 证书，请注释上方 tls 并取消下方注释：\n# acme:\n#   domains:\n#     - your.domain.com\n#   email: admin@your.domain.com\n\nauth:\n  type: password\n  password: \"\"\n\nmasquerade:\n  type: proxy\n  proxy:\n    url: https://news.ycombinator.com/\n    rewriteHost: true\n", certPath, keyPath)
	default:
		return "conf", ""
	}
}

func (m *Manager) tunnelPaths(id string) (binPath, confPath, svcName string) {
	baseDir := m.tunnelBaseDir()
	ext, _ := defaultTunnelConfig(id, baseDir)
	svcName = "panel-" + id
	confPath = filepath.Join(baseDir, id, "config."+ext)
	binName := tunnelBinaryName(id)
	if runtime.GOOS == "linux" {
		binPath = "/usr/local/bin/" + binName
	} else {
		binPath = filepath.Join(baseDir, id, binName+".mock")
	}
	return binPath, confPath, svcName
}

var (
	reTomlPassword = regexp.MustCompile(`(?m)^(\s*password\s*=\s*)("([^"]*)"|'([^']*)')`)
	reYamlAuthPass = regexp.MustCompile(`(?m)^(\s+password\s*:\s*)("([^"]*)"|'([^']*)'|([^\s#]*))`)
)

// ensureTunnelSecretInConfig fills an empty password for tsubasa/hysteria2 configs
// without overwriting any non-empty user-provided secret.
func ensureTunnelSecretInConfig(id, cfgText string) (updated string, generated string) {
	switch id {
	case "tsubasa":
		if m := reTomlPassword.FindStringSubmatchIndex(cfgText); m != nil {
			val := cfgText[m[6]:m[7]]
			if m[8] >= 0 {
				val = cfgText[m[8]:m[9]]
			}
			if strings.TrimSpace(val) != "" {
				return cfgText, ""
			}
			sec := vault.RandomHex(16)
			return cfgText[:m[4]] + `"` + sec + `"` + cfgText[m[5]:], sec
		}
		sec := vault.RandomHex(16)
		sep := ""
		if cfgText != "" && !strings.HasSuffix(cfgText, "\n") {
			sep = "\n"
		}
		return cfgText + sep + `password = "` + sec + `"` + "\n", sec

	case "hysteria2":
		lines := strings.Split(cfgText, "\n")
		inAuth := false
		for i, ln := range lines {
			trim := strings.TrimSpace(ln)
			if trim == "" || strings.HasPrefix(trim, "#") {
				continue
			}
			isTop := !strings.HasPrefix(ln, " ") && !strings.HasPrefix(ln, "\t")
			if isTop {
				inAuth = strings.HasPrefix(trim, "auth:")
				continue
			}
			if inAuth && strings.HasPrefix(trim, "password:") {
				val := strings.TrimSpace(strings.TrimPrefix(trim, "password:"))
				val = strings.Trim(val, `"'`)
				if val != "" {
					return cfgText, ""
				}
				sec := vault.RandomHex(12)
				indent := ln[:len(ln)-len(strings.TrimLeft(ln, " \t"))]
				lines[i] = fmt.Sprintf(`%spassword: "%s"`, indent, sec)
				return strings.Join(lines, "\n"), sec
			}
		}
		if m := reYamlAuthPass.FindStringSubmatch(cfgText); m != nil {
			val := strings.Trim(m[2], `"'`)
			if strings.TrimSpace(val) != "" {
				return cfgText, ""
			}
		}
		sec := vault.RandomHex(12)
		sep := ""
		if cfgText != "" && !strings.HasSuffix(cfgText, "\n") {
			sep = "\n"
		}
		return cfgText + sep + fmt.Sprintf("\nauth:\n  type: password\n  password: \"%s\"\n", sec), sec
	}
	return cfgText, ""
}

// ensureSelfSignedCert generates a 10-year ECDSA P-256 self-signed TLS cert/key
// if either file is missing or empty.
func ensureSelfSignedCert(certPath, keyPath, dnsName string) error {
	if fiC, errC := os.Stat(certPath); errC == nil && fiC.Size() > 0 {
		if fiK, errK := os.Stat(keyPath); errK == nil && fiK.Size() > 0 {
			return nil
		}
	}
	if strings.TrimSpace(dnsName) == "" {
		dnsName = "bing.com"
	}
	if err := os.MkdirAll(filepath.Dir(certPath), 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(keyPath), 0o700); err != nil {
		return err
	}
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return err
	}
	now := time.Now().Add(-1 * time.Hour)
	tmpl := x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName: dnsName,
		},
		DNSNames:              []string{dnsName},
		NotBefore:             now,
		NotAfter:              now.AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
		return err
	}
	return os.WriteFile(keyPath, keyPEM, 0o600)
}

func configReferencesPath(cfgText, targetPath string) bool {
	norm := filepath.ToSlash(targetPath)
	for _, raw := range strings.Split(cfgText, "\n") {
		trim := strings.TrimSpace(raw)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		if strings.Contains(filepath.ToSlash(trim), norm) {
			return true
		}
	}
	return false
}

// detectTsubasaBinary selects tsubasa-server, tsubasa-middle, or tsubasa-tun based on config keys.
func detectTsubasaBinary(configText, binDir string) string {
	hasUpstream := false
	hasNext := false
	hasTunAddr := false
	for _, raw := range strings.Split(configText, "\n") {
		ln := raw
		if idx := strings.IndexByte(ln, '#'); idx >= 0 {
			ln = ln[:idx]
		}
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		eq := strings.IndexByte(ln, '=')
		if eq <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(ln[:eq]))
		switch key {
		case "upstream":
			hasUpstream = true
		case "next":
			hasNext = true
		case "tun-addr":
			hasTunAddr = true
		}
	}
	switch {
	case hasUpstream && !hasTunAddr:
		return filepath.Join(binDir, "tsubasa-server")
	case hasNext && !hasTunAddr:
		return filepath.Join(binDir, "tsubasa-middle")
	default:
		return filepath.Join(binDir, "tsubasa-tun")
	}
}

func (m *Manager) TunnelStatuses() []TunnelToolStatus {
	ids := []struct {
		id, name, cat string
	}{
		{"tsubasa", "Tsubasa 协议 (tsubasa)", "隧道协议"},
		{"hysteria2", "Hysteria 2 (hy2)", "隧道协议"},
		{"cloudflared", "Cloudflare Tunnel (cloudflared)", "内网穿透"},
		{"frpc", "frpc 客户端", "内网穿透"},
		{"frps", "frps 服务端", "内网穿透"},
		{"realm", "Realm 高性能转发", "流量中转"},
		{"gost", "GOST 多协议隧道", "流量中转"},
	}

	mockState := make(map[string]map[string]any)
	if runtime.GOOS != "linux" && m.st != nil {
		if raw := m.st.GetSetting("mock_tunnels_state"); raw != "" {
			_ = json.Unmarshal([]byte(raw), &mockState)
		}
	}

	baseDir := m.tunnelBaseDir()
	out := make([]TunnelToolStatus, 0, len(ids))
	for _, it := range ids {
		binPath, confPath, svcName := m.tunnelPaths(it.id)
		_, defCfg := defaultTunnelConfig(it.id, baseDir)
		st := TunnelToolStatus{
			ID:          it.id,
			Name:        it.name,
			Category:    it.cat,
			ServiceName: svcName + ".service",
			ConfigPath:  confPath,
			ConfigText:  defCfg,
		}
		if b, err := os.ReadFile(confPath); err == nil {
			st.ConfigText = string(b)
		}
		if runtime.GOOS != "linux" {
			if ms, ok := mockState[it.id]; ok {
				st.Installed, _ = ms["installed"].(bool)
				st.Running, _ = ms["running"].(bool)
				st.Version, _ = ms["version"].(string)
				st.ExtraArgs, _ = ms["extra_args"].(string)
			}
		} else {
			st.Installed = isTunnelInstalled(it.id, binPath, svcName)
			if st.Installed {
				st.Version = probeTunnelVersion(it.id, binPath)
				st.Running = exec.Command("systemctl", "is-active", "--quiet", svcName).Run() == nil
			}
		}
		out = append(out, st)
	}
	return out
}

func probeTunnelVersion(id, binPath string) string {
	execName := binPath
	if _, err := os.Stat(execName); err != nil {
		execName = tunnelBinaryName(id)
	}
	if id == "hysteria2" {
		if vo, err := exec.Command(execName, "version").CombinedOutput(); err == nil {
			for _, ln := range strings.Split(string(vo), "\n") {
				trim := strings.TrimSpace(ln)
				if strings.HasPrefix(strings.ToLower(trim), "version:") {
					return strings.TrimSpace(trim[len("version:"):])
				}
			}
			for _, ln := range strings.Split(string(vo), "\n") {
				if trim := strings.TrimSpace(ln); trim != "" {
					return trim
				}
			}
		}
		return ""
	}
	flags := []string{"--version", "-v", "-V"}
	if id == "tsubasa" {
		flags = []string{"-version", "--version", "-v"}
	}
	for _, fl := range flags {
		if vo, err := exec.Command(execName, fl).CombinedOutput(); err == nil {
			if first := strings.TrimSpace(strings.Split(strings.TrimSpace(string(vo)), "\n")[0]); first != "" {
				return first
			}
		}
	}
	return ""
}

func (m *Manager) setMockTunnel(id string, installed, running bool, version, extraArgs string) {
	if m.st == nil {
		return
	}
	state := make(map[string]map[string]any)
	if raw := m.st.GetSetting("mock_tunnels_state"); raw != "" {
		_ = json.Unmarshal([]byte(raw), &state)
	}
	if !installed {
		delete(state, id)
	} else {
		state[id] = map[string]any{
			"installed":  true,
			"running":    running,
			"version":    version,
			"extra_args": extraArgs,
		}
	}
	b, _ := json.Marshal(state)
	_ = m.st.SetSetting("mock_tunnels_state", string(b), false)
}

func (m *Manager) ensureHy2CertIfNeeded(cfgText string, appendLog func(string)) error {
	certDir := filepath.Join(m.tunnelBaseDir(), "hysteria2")
	certPath := filepath.Join(certDir, "server.crt")
	keyPath := filepath.Join(certDir, "server.key")
	if !configReferencesPath(cfgText, certPath) && !configReferencesPath(cfgText, keyPath) {
		return nil
	}
	if err := ensureSelfSignedCert(certPath, keyPath, "bing.com"); err != nil {
		return fmt.Errorf("generate hysteria2 self-signed cert: %w", err)
	}
	if appendLog != nil {
		appendLog(fmt.Sprintf("[tunnel] self-signed TLS cert ready at %s\n", certPath))
	}
	return nil
}

func (m *Manager) InstallTunnel(id, configText, extraArgs string, appendLog func(string)) error {
	id = strings.ToLower(strings.TrimSpace(id))
	if !IsValidTunnelID(id) {
		return errors.New("unsupported tunnel tool")
	}
	if err := validateTunnelExtraArgs(extraArgs); err != nil {
		return err
	}
	if appendLog == nil {
		appendLog = func(string) {}
	}
	baseDir := m.tunnelBaseDir()
	binPath, confPath, svcName := m.tunnelPaths(id)
	_ = os.MkdirAll(filepath.Dir(confPath), 0o700)
	if strings.TrimSpace(configText) == "" {
		if existing, err := os.ReadFile(confPath); err == nil && strings.TrimSpace(string(existing)) != "" {
			configText = string(existing)
		} else {
			_, configText = defaultTunnelConfig(id, baseDir)
		}
	}
	if updated, gen := ensureTunnelSecretInConfig(id, configText); gen != "" {
		configText = updated
		appendLog("[tunnel] generated random password and saved into config\n")
	}
	if id == "hysteria2" {
		if err := m.ensureHy2CertIfNeeded(configText, appendLog); err != nil {
			return err
		}
	}
	if err := os.WriteFile(confPath, []byte(configText), 0o600); err != nil {
		return err
	}

	if runtime.GOOS != "linux" {
		appendLog(fmt.Sprintf("[win-mock] %s installed and configured at %s\n", id, confPath))
		m.setMockTunnel(id, true, true, "mock-latest", extraArgs)
		return nil
	}

	arch := runtime.GOARCH
	dlURL, extractBin, err := resolveTunnelDownload(m.st, id, arch)
	if err != nil {
		return err
	}
	appendLog(fmt.Sprintf("[tunnel] downloading %s (%s) from %s\n", id, arch, dlURL))

	tmpFile := filepath.Join(os.TempDir(), fmt.Sprintf("panel-%s-%d", id, time.Now().UnixNano()))
	defer os.Remove(tmpFile)

	client := proxyhttp.Client(m.st, 3*time.Minute)
	resp, err := client.Get(dlURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("download failed HTTP %d", resp.StatusCode)
	}
	outF, err := os.OpenFile(tmpFile, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	_, cErr := io.Copy(outF, resp.Body)
	_ = outF.Close()
	if cErr != nil {
		return cErr
	}

	if id == "tsubasa" {
		binDir := filepath.Dir(binPath)
		targets := make(map[string]string, len(tsubasaBinaryNames))
		for _, nm := range tsubasaBinaryNames {
			targets[nm] = filepath.Join(binDir, nm)
		}
		extracted, err := extractTarGzBinaries(tmpFile, targets)
		if err != nil {
			return err
		}
		if _, statErr := os.Stat(binPath); statErr != nil {
			return fmt.Errorf("binary %s not found in tsubasa archive", filepath.Base(binPath))
		}
		appendLog(fmt.Sprintf("[tunnel] extracted %d tsubasa binaries into %s\n", extracted, binDir))
	} else if extractBin == "" {
		if err := copyAndChmod(tmpFile, binPath); err != nil {
			return err
		}
		appendLog(fmt.Sprintf("[tunnel] binary installed at %s\n", binPath))
	} else {
		if err := extractTarGzBinary(tmpFile, extractBin, binPath); err != nil {
			return err
		}
		appendLog(fmt.Sprintf("[tunnel] binary installed at %s\n", binPath))
	}

	if err := writeTunnelUnit(id, binPath, confPath, svcName, configText, extraArgs); err != nil {
		return err
	}
	appendLog(fmt.Sprintf("[tunnel] starting systemd service %s...\n", svcName))
	return tasks.RunShellStream(fmt.Sprintf("systemctl daemon-reload && systemctl enable --now %s", svcName), appendLog)
}

func resolveTsubasaDownloadURL(st *store.Store, arch, ghPrefix string) string {
	tArch := "amd64"
	if arch == "arm64" {
		tArch = "arm64"
	}
	fallback := ghPrefix + fmt.Sprintf("https://github.com/AFK-in-RL/tsubasa/releases/download/v%s/tsubasa-%s-linux-%s.tar.gz", tsubasaFallbackVersion, tsubasaFallbackVersion, tArch)
	wantSuffix := fmt.Sprintf("-linux-%s.tar.gz", tArch)

	client := proxyhttp.Client(st, 10*time.Second)
	if resp, err := client.Get("https://api.github.com/repos/AFK-in-RL/tsubasa/releases/latest"); err == nil {
		defer resp.Body.Close()
		if resp.StatusCode == 200 {
			var rel struct {
				Assets []struct {
					Name               string `json:"name"`
					BrowserDownloadURL string `json:"browser_download_url"`
				} `json:"assets"`
			}
			if json.NewDecoder(io.LimitReader(resp.Body, 512*1024)).Decode(&rel) == nil {
				for _, a := range rel.Assets {
					if strings.HasPrefix(a.Name, "tsubasa-") && strings.HasSuffix(a.Name, wantSuffix) && a.BrowserDownloadURL != "" {
						return ghPrefix + a.BrowserDownloadURL
					}
				}
			}
		}
	}
	return fallback
}

func resolveTunnelDownload(st *store.Store, id, arch string) (url string, extractName string, err error) {
	isCN := st != nil && st.GetSetting("network_region") == "cn"
	ghPrefix := ""
	if isCN {
		ghPrefix = "https://ghfast.top/"
	}
	switch id {
	case "tsubasa":
		return resolveTsubasaDownloadURL(st, arch, ghPrefix), "tsubasa-tun", nil
	case "hysteria2":
		hArch := "amd64"
		if arch == "arm64" {
			hArch = "arm64"
		}
		return ghPrefix + "https://github.com/apernet/hysteria/releases/latest/download/hysteria-linux-" + hArch, "", nil
	case "cloudflared":
		cfArch := "amd64"
		if arch == "arm64" {
			cfArch = "arm64"
		}
		return ghPrefix + "https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-linux-" + cfArch, "", nil
	case "frpc", "frps":
		frpArch := "amd64"
		if arch == "arm64" {
			frpArch = "arm64"
		}
		ver := "0.61.1"
		return ghPrefix + fmt.Sprintf("https://github.com/fatedier/frp/releases/download/v%s/frp_%s_linux_%s.tar.gz", ver, ver, frpArch), id, nil
	case "realm":
		rArch := "x86_64-unknown-linux-gnu"
		if arch == "arm64" {
			rArch = "aarch64-unknown-linux-gnu"
		}
		return ghPrefix + fmt.Sprintf("https://github.com/zhboner/realm/releases/latest/download/realm-%s.tar.gz", rArch), "realm", nil
	case "gost":
		gArch := "amd64"
		if arch == "arm64" {
			gArch = "arm64"
		}
		ver := "3.0.0-rc10"
		return ghPrefix + fmt.Sprintf("https://github.com/go-gost/gost/releases/download/v%s/gost_%s_linux_%s.tar.gz", ver, ver, gArch), "gost", nil
	default:
		return "", "", errors.New("unknown tunnel tool")
	}
}

func copyAndChmod(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func extractTarGzBinary(archivePath, targetBase, dstBin string) error {
	n, err := extractTarGzBinaries(archivePath, map[string]string{targetBase: dstBin})
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("binary %s not found in archive", targetBase)
	}
	return nil
}

func extractTarGzBinaries(archivePath string, targets map[string]string) (int, error) {
	f, err := os.Open(archivePath)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return 0, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	extracted := 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return extracted, err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		dstBin, ok := targets[filepath.Base(hdr.Name)]
		if !ok {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dstBin), 0o755); err != nil {
			return extracted, err
		}
		out, err := os.OpenFile(dstBin, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			return extracted, err
		}
		_, cerr := io.Copy(out, tr)
		_ = out.Close()
		if cerr != nil {
			return extracted, cerr
		}
		extracted++
	}
	return extracted, nil
}

func validateTunnelExtraArgs(extraArgs string) error {
	if strings.ContainsAny(extraArgs, "\r\n") {
		return errors.New("extra_args cannot contain newlines")
	}
	for _, r := range extraArgs {
		if r < 0x20 || r == 0x7f {
			return errors.New("extra_args contains invalid control character")
		}
	}
	return nil
}

func writeTunnelUnit(id, binPath, confPath, svcName, configText, extraArgs string) error {
	if err := validateTunnelExtraArgs(extraArgs); err != nil {
		return err
	}
	var execLine, envLine, extraSvc string
	switch id {
	case "cloudflared":
		envLine = "EnvironmentFile=" + confPath + "\n"
		execLine = fmt.Sprintf("%s tunnel --no-autoupdate run --token ${TUNNEL_TOKEN} %s", binPath, strings.TrimSpace(extraArgs))
	case "frpc", "frps", "realm":
		execLine = fmt.Sprintf("%s -c %s %s", binPath, confPath, strings.TrimSpace(extraArgs))
	case "gost":
		execLine = fmt.Sprintf("%s -C %s %s", binPath, confPath, strings.TrimSpace(extraArgs))
	case "hysteria2":
		execLine = fmt.Sprintf("%s server -c %s %s", binPath, confPath, strings.TrimSpace(extraArgs))
	case "tsubasa":
		targetBin := detectTsubasaBinary(configText, filepath.Dir(binPath))
		execLine = fmt.Sprintf("%s -config %s %s", targetBin, confPath, strings.TrimSpace(extraArgs))
		extraSvc = "KillSignal=SIGTERM\nTimeoutStopSec=20s\n"
	}
	unit := fmt.Sprintf(`[Unit]
Description=Panel Managed %s Service
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
%sExecStart=%s
%sRestart=always
RestartSec=3
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
`, id, envLine, strings.TrimSpace(execLine), extraSvc)
	return os.WriteFile("/etc/systemd/system/"+svcName+".service", []byte(unit), 0o644)
}

func (m *Manager) SaveTunnelConfig(id, configText, extraArgs string) error {
	id = strings.ToLower(strings.TrimSpace(id))
	if !IsValidTunnelID(id) {
		return errors.New("unsupported tunnel tool")
	}
	if err := validateTunnelExtraArgs(extraArgs); err != nil {
		return err
	}
	binPath, confPath, svcName := m.tunnelPaths(id)
	_ = os.MkdirAll(filepath.Dir(confPath), 0o700)
	if updated, gen := ensureTunnelSecretInConfig(id, configText); gen != "" {
		configText = updated
	}
	if id == "hysteria2" {
		if err := m.ensureHy2CertIfNeeded(configText, nil); err != nil {
			return err
		}
	}
	if err := os.WriteFile(confPath, []byte(configText), 0o600); err != nil {
		return err
	}
	if runtime.GOOS != "linux" {
		m.setMockTunnel(id, true, true, "mock-latest", extraArgs)
		return nil
	}
	if !isTunnelInstalled(id, binPath, svcName) {
		return nil
	}
	if err := writeTunnelUnit(id, binPath, confPath, svcName, configText, extraArgs); err != nil {
		return err
	}
	_ = exec.Command("systemctl", "daemon-reload").Run()
	out, err := exec.Command("systemctl", "restart", svcName).CombinedOutput()
	if err != nil {
		return fmt.Errorf("restart %s: %s (%w)", svcName, strings.TrimSpace(string(out)), err)
	}
	return nil
}

func (m *Manager) ActionTunnel(id, action string) error {
	id = strings.ToLower(strings.TrimSpace(id))
	if !IsValidTunnelID(id) {
		return errors.New("unsupported tunnel tool")
	}
	switch action {
	case "start", "stop", "restart":
	default:
		return errors.New("unsupported action")
	}
	if runtime.GOOS != "linux" {
		m.setMockTunnel(id, true, action != "stop", "mock-latest", "")
		return nil
	}
	_, _, svcName := m.tunnelPaths(id)
	out, err := exec.Command("systemctl", action, svcName).CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl %s %s: %s (%w)", action, svcName, strings.TrimSpace(string(out)), err)
	}
	return nil
}

func (m *Manager) LogsTunnel(id string) (string, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	if !IsValidTunnelID(id) {
		return "", errors.New("unsupported tunnel tool")
	}
	if runtime.GOOS != "linux" {
		return fmt.Sprintf("[win-mock] journalctl -u panel-%s.service\n[INFO] service active\n", id), nil
	}
	_, _, svcName := m.tunnelPaths(id)
	out, err := exec.Command("journalctl", "-u", svcName, "-n", "120", "--no-pager").CombinedOutput()
	return string(out), err
}

func (m *Manager) UninstallTunnel(id string, purge bool) error {
	id = strings.ToLower(strings.TrimSpace(id))
	if !IsValidTunnelID(id) {
		return errors.New("unsupported tunnel tool")
	}
	binPath, confPath, svcName := m.tunnelPaths(id)
	if runtime.GOOS != "linux" {
		m.setMockTunnel(id, false, false, "", "")
		if purge {
			_ = os.RemoveAll(filepath.Dir(confPath))
		}
		return nil
	}
	_ = exec.Command("systemctl", "disable", "--now", svcName).Run()
	_ = os.Remove("/etc/systemd/system/" + svcName + ".service")
	_ = exec.Command("systemctl", "daemon-reload").Run()
	if id == "tsubasa" {
		binDir := filepath.Dir(binPath)
		for _, nm := range tsubasaBinaryNames {
			_ = os.Remove(filepath.Join(binDir, nm))
		}
	} else {
		_ = os.Remove(binPath)
	}
	if purge {
		_ = os.RemoveAll(filepath.Dir(confPath))
	}
	return nil
}
