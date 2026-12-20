package tools

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"panel/internal/server/tasks"
	"panel/internal/vault"
)

func ValidateVertexInstall(opts *VertexInstallOpts) error {
	if opts == nil {
		return errors.New("options required")
	}
	opts.ContainerName = strings.TrimSpace(opts.ContainerName)
	opts.Image = strings.TrimSpace(opts.Image)
	opts.DataDir = strings.TrimSpace(opts.DataDir)
	opts.Username = strings.TrimSpace(opts.Username)
	opts.TZ = strings.TrimSpace(opts.TZ)
	opts.RestoreZipURL = strings.TrimSpace(opts.RestoreZipURL)

	if opts.ContainerName == "" {
		opts.ContainerName = "vertex"
	}
	if opts.Image == "" {
		opts.Image = DefaultVertexImage
	}
	if opts.Port == 0 {
		opts.Port = 3000
	}
	if opts.DataDir == "" {
		opts.DataDir = defaultVertexDir
	}
	if opts.Username == "" {
		opts.Username = "admin"
	}
	if opts.TZ == "" {
		opts.TZ = "Asia/Shanghai"
	}

	if !reContainerName.MatchString(opts.ContainerName) {
		return errors.New("container_name must match ^[a-zA-Z0-9_-]{1,48}$")
	}
	if err := validateNoShellMeta(opts.Image, "image"); err != nil {
		return err
	}
	if opts.Port < 1024 || opts.Port > 65535 {
		return errors.New("port must be in 1024..65535")
	}
	cleanDir, err := validateSafeAbsPath(opts.DataDir)
	if err != nil {
		return fmt.Errorf("data_dir: %w", err)
	}
	if opts.PurgeData {
		if _, err := validateSafePurgeDir(cleanDir); err != nil {
			return fmt.Errorf("data_dir: %w", err)
		}
	}
	opts.DataDir = cleanDir
	if !reUsername.MatchString(opts.Username) {
		return errors.New("username must match ^[a-zA-Z0-9._-]{1,32}$")
	}
	if err := validateNoShellMeta(opts.TZ, "tz"); err != nil {
		return err
	}
	if opts.RestoreZipURL != "" {
		u, err := url.Parse(opts.RestoreZipURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return errors.New("restore_zip_url must be a valid http(s) URL")
		}
	}
	return nil
}

// HashQBPassword generates the version-appropriate qBittorrent WebUI password config line.
func (m *Manager) loadVertexMeta() (vertexMeta, bool) {
	raw := strings.TrimSpace(m.st.GetSetting(metaKeyVertex))
	if raw == "" {
		return vertexMeta{}, false
	}
	var meta vertexMeta
	if err := json.Unmarshal([]byte(raw), &meta); err != nil {
		return vertexMeta{}, false
	}
	return meta, true
}

func (m *Manager) saveVertexMeta(meta vertexMeta) error {
	b, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	return m.st.SetSetting(metaKeyVertex, string(b), false)
}

func (m *Manager) fillVertexStatus(st *VertexStatus) {
	if !dockerAvailable() || st.ContainerName == "" {
		return
	}
	out, err := exec.Command("docker", "inspect", st.ContainerName,
		"--format", "{{.State.Running}}|{{.State.Status}}|{{.State.StartedAt}}|{{.Config.Image}}").Output()
	if err != nil {
		return
	}
	parts := strings.Split(strings.TrimSpace(string(out)), "|")
	if len(parts) < 4 {
		return
	}
	st.Installed = true
	st.ContainerState = parts[1]
	st.Running = parts[0] == "true" && st.ContainerState == "running"
	st.StartedAt = parts[2]
	if parts[3] != "" {
		st.Image = parts[3]
	}

	if !st.Running {
		return
	}
	if statOut, err := exec.Command("docker", "stats", "--no-stream", "--format", "{{.CPUPerc}}|{{.MemUsage}}", st.ContainerName).Output(); err == nil {
		sp := strings.Split(strings.TrimSpace(string(statOut)), "|")
		if len(sp) >= 1 {
			cpuStr := strings.TrimSuffix(strings.TrimSpace(sp[0]), "%")
			if v, err := strconv.ParseFloat(cpuStr, 64); err == nil {
				st.CPUPct = v
			}
		}
		if len(sp) >= 2 {
			st.MemUsageText = strings.TrimSpace(sp[1])
			usedPart, _, _ := strings.Cut(st.MemUsageText, "/")
			st.MemBytes = parseHumanMemBytes(usedPart)
		}
	}

	if st.Port > 0 {
		client := &http.Client{Timeout: 2 * time.Second}
		resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/", st.Port))
		if err == nil {
			resp.Body.Close()
			st.HTTPStatus = resp.StatusCode
			st.HTTPOK = resp.StatusCode >= 200 && resp.StatusCode < 400
		}
	}
}

func (m *Manager) ensureDocker(appendLog func(string)) error {
	if dockerAvailable() {
		return nil
	}
	appendLog("Docker not detected, installing Docker Engine first...\n")
	region := m.st.GetSetting("network_region")
	cmd := "export DEBIAN_FRONTEND=noninteractive; curl -fsSL https://get.docker.com | sh && systemctl enable --now docker"
	if region == "cn" {
		cmd = "export DEBIAN_FRONTEND=noninteractive; curl -fsSL https://get.docker.com | sh -s docker --mirror Aliyun && systemctl enable --now docker"
	}
	if err := tasks.RunShellStream(cmd, appendLog); err != nil {
		return fmt.Errorf("install docker: %w", err)
	}
	return nil
}

// InstallVertex deploys Vertex in Docker with optional data.zip restore and credential setup.
func (m *Manager) InstallVertex(opts VertexInstallOpts, appendLog func(string)) error {
	userSuppliedPass := strings.TrimSpace(opts.Password) != ""
	if err := ValidateVertexInstall(&opts); err != nil {
		return err
	}

	pass := opts.Password
	if pass == "" && opts.RestoreZipURL == "" {
		pass = m.st.GetSetting(passKeyVertex)
		if pass == "" {
			pass = vault.RandomHex(8)
		}
	}

	if runtime.GOOS != "linux" {
		appendLog(fmt.Sprintf("[win-mock] Deploying Vertex %s (%s) on :%d (purge_data=%v)\n", opts.Image, opts.ContainerName, opts.Port, opts.PurgeData))
		if opts.PurgeData {
			appendLog(fmt.Sprintf("[win-mock] Purging Vertex data directory %s...\n", opts.DataDir))
		}
		_ = m.saveVertexMeta(vertexMeta{
			ContainerName: opts.ContainerName,
			Image:         opts.Image,
			Port:          opts.Port,
			DataDir:       opts.DataDir,
			Username:      opts.Username,
			TZ:            opts.TZ,
			InstalledAt:   time.Now().Unix(),
		})
		if pass != "" {
			_ = m.st.SetSetting(passKeyVertex, pass, true)
		}
		appendLog("[win-mock] Vertex deployed\n")
		return nil
	}

	if err := m.ensureDocker(appendLog); err != nil {
		return err
	}

	var tmpZip string
	if opts.RestoreZipURL != "" {
		tmpFile, terr := os.CreateTemp("", "panel-vertex-*.zip")
		if terr != nil {
			return fmt.Errorf("create temp restore file: %w", terr)
		}
		tmpZip = tmpFile.Name()
		_ = tmpFile.Close()
		defer os.Remove(tmpZip)
		if err := m.downloadFileVerified([]string{opts.RestoreZipURL}, tmpZip, "", appendLog); err != nil {
			return fmt.Errorf("download restore archive: %w", err)
		}
	}

	appendLog(fmt.Sprintf("Pulling image %s...\n", opts.Image))
	if err := tasks.RunCmdStream("docker", []string{"pull", opts.Image}, appendLog); err != nil {
		return err
	}

	if prev, ok := m.loadVertexMeta(); ok && prev.ContainerName != "" && prev.ContainerName != opts.ContainerName {
		appendLog(fmt.Sprintf("Removing previous Vertex container %s...\n", prev.ContainerName))
		_ = exec.Command("docker", "rm", "-f", prev.ContainerName).Run()
	}
	_ = exec.Command("docker", "rm", "-f", opts.ContainerName).Run()

	if opts.PurgeData {
		appendLog(fmt.Sprintf("Purging Vertex data directory %s...\n", opts.DataDir))
		if err := purgeDirContents(opts.DataDir); err != nil {
			return fmt.Errorf("purge data_dir: %w", err)
		}
	}
	if err := os.MkdirAll(opts.DataDir, 0o755); err != nil {
		return err
	}

	if tmpZip != "" {
		if err := m.extractRestoreZip(tmpZip, opts.DataDir, opts.RestoreZipPassword, appendLog); err != nil {
			return fmt.Errorf("extract restore archive: %w", err)
		}
	}

	appendLog(fmt.Sprintf("Starting container %s on port %d...\n", opts.ContainerName, opts.Port))
	if err := tasks.RunCmdStream("docker", []string{
		"run", "-d",
		"--name", opts.ContainerName,
		"--restart", "unless-stopped",
		"-e", "TZ=" + opts.TZ,
		"-v", opts.DataDir + ":/vertex",
		"-p", fmt.Sprintf("%d:3000", opts.Port),
		"--add-host=host.docker.internal:host-gateway",
		opts.Image,
	}, appendLog); err != nil {
		return err
	}

	if opts.RestoreZipURL == "" || userSuppliedPass {
		if err := m.patchVertexCredentials(opts, pass, appendLog); err != nil {
			return err
		}
	}

	if err := m.saveVertexMeta(vertexMeta{
		ContainerName: opts.ContainerName,
		Image:         opts.Image,
		Port:          opts.Port,
		DataDir:       opts.DataDir,
		Username:      opts.Username,
		TZ:            opts.TZ,
		InstalledAt:   time.Now().Unix(),
	}); err != nil {
		return err
	}
	if pass != "" {
		if err := m.st.SetSetting(passKeyVertex, pass, true); err != nil {
			return err
		}
	}

	appendLog(fmt.Sprintf("Probing Vertex HTTP endpoint on 127.0.0.1:%d...\n", opts.Port))
	client := &http.Client{Timeout: 2 * time.Second}
	var lastCode int
	for i := 0; i < 10; i++ {
		resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/", opts.Port))
		if err == nil {
			lastCode = resp.StatusCode
			resp.Body.Close()
			if lastCode >= 200 && lastCode < 400 {
				break
			}
		}
		time.Sleep(1 * time.Second)
	}
	if lastCode >= 200 && lastCode < 400 {
		appendLog(fmt.Sprintf("Vertex HTTP probe OK (status=%d)\n", lastCode))
	} else {
		appendLog(fmt.Sprintf("Warning: Vertex HTTP probe returned status=%d (container may still be booting)\n", lastCode))
	}
	appendLog("Vertex deployment finished.\n")
	return nil
}

func (m *Manager) extractRestoreZip(zipPath, destDir, zipPass string, appendLog func(string)) error {
	appendLog(fmt.Sprintf("Extracting restore archive into %s...\n", destDir))
	if zipPass == "" {
		r, err := zip.OpenReader(zipPath)
		if err != nil {
			return err
		}
		defer r.Close()
		cleanDest := filepath.Clean(destDir) + string(os.PathSeparator)
		for _, f := range r.File {
			target := filepath.Join(destDir, f.Name)
			if !strings.HasPrefix(filepath.Clean(target)+string(os.PathSeparator), cleanDest) && filepath.Clean(target) != filepath.Clean(destDir) {
				return fmt.Errorf("unsafe zip entry path: %s", f.Name)
			}
			if f.Mode()&os.ModeSymlink != 0 {
				continue
			}
			if f.FileInfo().IsDir() {
				if err := os.MkdirAll(target, 0o755); err != nil {
					return err
				}
				continue
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			rc, err := f.Open()
			if err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
			if err != nil {
				rc.Close()
				return err
			}
			_, cerr := io.Copy(out, rc)
			out.Close()
			rc.Close()
			if cerr != nil {
				return cerr
			}
		}
		return nil
	}

	if _, err := exec.LookPath("unzip"); err != nil {
		installUnzip := `set -e
if command -v apt-get >/dev/null 2>&1; then
  export DEBIAN_FRONTEND=noninteractive
  apt-get -o DPkg::Lock::Timeout=60 update -qq && apt-get -o DPkg::Lock::Timeout=60 install -y -qq unzip
elif command -v dnf >/dev/null 2>&1; then
  dnf install -y unzip
elif command -v yum >/dev/null 2>&1; then
  yum install -y unzip
elif command -v apk >/dev/null 2>&1; then
  apk add --no-cache unzip
else
  echo "unsupported package manager (apt-get/dnf/yum/apk required)" >&2
  exit 1
fi`
		if err := tasks.RunShellStream(installUnzip, appendLog); err != nil {
			return err
		}
	}
	if zOut, zerr := exec.Command("unzip", "-Z", zipPath).Output(); zerr == nil {
		for _, ln := range strings.Split(string(zOut), "\n") {
			if strings.HasPrefix(strings.TrimSpace(ln), "l") {
				return fmt.Errorf("unsafe symlink entry in zip archive")
			}
		}
	}
	listOut, err := exec.Command("unzip", "-Z1", zipPath).Output()
	if err != nil {
		return fmt.Errorf("inspect zip entries: %w", err)
	}
	for _, entry := range strings.Split(string(listOut), "\n") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if strings.HasPrefix(entry, "/") || strings.Contains(entry, "..") {
			return fmt.Errorf("unsafe zip entry path: %s", entry)
		}
	}
	out, err := exec.Command("unzip", "-o", "-P", zipPass, zipPath, "-d", destDir).CombinedOutput()
	if err != nil {
		return fmt.Errorf("unzip: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (m *Manager) patchVertexCredentials(opts VertexInstallOpts, pass string, appendLog func(string)) error {
	settingPath := filepath.Join(opts.DataDir, "data", "setting.json")
	appendLog(fmt.Sprintf("Waiting for %s...\n", settingPath))
	for i := 0; i < 45; i++ {
		if _, err := os.Stat(settingPath); err == nil {
			break
		}
		time.Sleep(1 * time.Second)
	}

	if err := os.MkdirAll(filepath.Dir(settingPath), 0o755); err != nil {
		return err
	}
	dataMap := map[string]any{}
	if b, err := os.ReadFile(settingPath); err == nil && len(bytes.TrimSpace(b)) > 0 {
		if jerr := json.Unmarshal(b, &dataMap); jerr != nil {
			dataMap = map[string]any{}
		}
	}
	dataMap["username"] = opts.Username
	dataMap["password"] = md5HexLower(pass)

	encoded, err := json.MarshalIndent(dataMap, "", "  ")
	if err != nil {
		return err
	}
	tmpFile := settingPath + ".tmp"
	if err := os.WriteFile(tmpFile, encoded, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmpFile, settingPath); err != nil {
		_ = os.Remove(tmpFile)
		return err
	}
	_ = os.Remove(filepath.Join(opts.DataDir, "data", "password"))
	appendLog(fmt.Sprintf("Configured Vertex credentials for %s and restarting container...\n", opts.Username))
	return tasks.RunCmdStream("docker", []string{"restart", opts.ContainerName}, appendLog)
}

func (m *Manager) ActionVertex(action string) error {
	switch action {
	case "start", "stop", "restart":
	default:
		return fmt.Errorf("invalid action: %s", action)
	}
	meta, ok := m.loadVertexMeta()
	name := "vertex"
	if ok && meta.ContainerName != "" {
		name = meta.ContainerName
	}
	if runtime.GOOS != "linux" {
		return nil
	}
	out, err := exec.Command("docker", action, name).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (m *Manager) UninstallVertex(purgeData bool, appendLog func(string)) error {
	meta, hasMeta := m.loadVertexMeta()
	name := "vertex"
	dataDir := defaultVertexDir
	if hasMeta {
		if meta.ContainerName != "" {
			name = meta.ContainerName
		}
		if meta.DataDir != "" {
			dataDir = meta.DataDir
		}
	}

	if runtime.GOOS != "linux" {
		appendLog(fmt.Sprintf("[win-mock] Uninstalling Vertex %s (purge_data=%v)\n", name, purgeData))
		_, _ = m.st.DB.Exec(`DELETE FROM settings WHERE key IN (?, ?)`, metaKeyVertex, passKeyVertex)
		return nil
	}

	appendLog(fmt.Sprintf("Removing container %s...\n", name))
	_ = exec.Command("docker", "rm", "-f", name).Run()

	if purgeData {
		if cleanDir, err := validateSafeAbsPath(dataDir); err == nil {
			appendLog(fmt.Sprintf("Purging data directory %s...\n", cleanDir))
			_ = os.RemoveAll(cleanDir)
		}
	}

	_, _ = m.st.DB.Exec(`DELETE FROM settings WHERE key IN (?, ?)`, metaKeyVertex, passKeyVertex)
	appendLog("Vertex uninstalled.\n")
	return nil
}

func (m *Manager) LogsVertex() (string, error) {
	meta, ok := m.loadVertexMeta()
	name := "vertex"
	if ok && meta.ContainerName != "" {
		name = meta.ContainerName
	}
	if runtime.GOOS != "linux" {
		return "[win-mock] vertex docker logs unavailable on Windows", nil
	}
	out, err := exec.Command("docker", "logs", "--tail", "150", name).CombinedOutput()
	return string(out), err
}

func (m *Manager) RevealVertexPassword() (string, error) {
	pw := m.st.GetSetting(passKeyVertex)
	if pw == "" {
		return "", errors.New("no stored password for Vertex")
	}
	return pw, nil
}
