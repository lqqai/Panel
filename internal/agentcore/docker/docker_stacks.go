package docker

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"panel/internal/server/tasks"
	"panel/internal/vault"
)

func (m *Manager) SaveAndRunStack(name, yamlText, envText, action string) (string, error) {
	return m.SaveAndRunStackWithOptions(name, yamlText, envText, action, false)
}

func (m *Manager) SaveAndRunStackWithOptions(name, yamlText, envText, action string, purgeData bool) (string, error) {
	var b strings.Builder
	err := m.SaveAndRunStackStreamWithOptions(name, yamlText, envText, action, purgeData, func(s string) { b.WriteString(s) })
	return b.String(), err
}

func (m *Manager) SaveAndRunStackStream(name, yamlText, envText, action string, logf func(string)) error {
	return m.SaveAndRunStackStreamWithOptions(name, yamlText, envText, action, false, logf)
}

func (m *Manager) SaveAndRunStackStreamWithOptions(name, yamlText, envText, action string, purgeData bool, logf func(string)) error {
	if logf == nil {
		logf = func(string) {}
	}
	cleanName := regexp.MustCompile(`[^a-zA-Z0-9_-]`).ReplaceAllString(name, "")
	if cleanName == "" {
		return errors.New("invalid stack name")
	}
	workDir := filepath.Join(m.st.DataDir, "stacks", cleanName)
	if action == "up" && purgeData {
		composeFile := filepath.Join(workDir, "docker-compose.yml")
		if _, statErr := os.Stat(composeFile); statErr == nil && m.Available() {
			logf("Purging stack volumes and containers (docker compose down -v)...\n")
			if derr := tasks.RunCmdStream("docker", []string{"compose", "-f", composeFile, "down", "-v", "--remove-orphans"}, logf); derr != nil {
				logf(fmt.Sprintf("Warning: compose down -v returned error (continuing): %v\n", derr))
			}
		}
		if entries, rerr := os.ReadDir(workDir); rerr == nil {
			for _, entry := range entries {
				en := entry.Name()
				if en == "docker-compose.yml" || en == ".env" {
					continue
				}
				target := filepath.Join(workDir, en)
				if err := os.RemoveAll(target); err != nil {
					return fmt.Errorf("purge stack entry %s: %w", target, err)
				}
				logf(fmt.Sprintf("Removed stack data entry: %s\n", en))
			}
		}
	}
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(workDir, "docker-compose.yml"), []byte(yamlText), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(workDir, ".env"), []byte(envText), 0o600); err != nil {
		return err
	}
	envEnc, _ := m.st.Vault.Encrypt(envText)
	now := time.Now().Unix()
	id := "stk_" + vault.RandomHex(8)
	_, err := m.st.DB.Exec(`INSERT INTO compose_stacks(id, node_id, name, work_dir, compose_yaml, env_enc, status, created_at, updated_at)
		VALUES (?, 'local', ?, ?, ?, ?, 'stopped', ?, ?)
		ON CONFLICT(node_id, name) DO UPDATE SET compose_yaml=excluded.compose_yaml, env_enc=excluded.env_enc, updated_at=excluded.updated_at`,
		id, cleanName, workDir, yamlText, envEnc, now, now)
	if err != nil {
		return err
	}
	if action == "" || action == "save" {
		logf("saved\n")
		return nil
	}
	var args []string
	switch action {
	case "up":
		args = []string{"compose", "-f", filepath.Join(workDir, "docker-compose.yml"), "up", "-d"}
	case "down":
		args = []string{"compose", "-f", filepath.Join(workDir, "docker-compose.yml"), "down"}
	case "restart":
		args = []string{"compose", "-f", filepath.Join(workDir, "docker-compose.yml"), "restart"}
	case "pull":
		args = []string{"compose", "-f", filepath.Join(workDir, "docker-compose.yml"), "pull"}
	default:
		return errors.New("unsupported compose action")
	}
	err = tasks.RunCmdStream("docker", args, logf)
	if err == nil && action != "pull" {
		newSt := "running"
		if action == "down" {
			newSt = "stopped"
		}
		_, _ = m.st.DB.Exec(`UPDATE compose_stacks SET status=?, updated_at=? WHERE node_id='local' AND name=?`, newSt, time.Now().Unix(), cleanName)
	}
	return err
}

type ContainerStatItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	CPUPerc  string `json:"cpu_perc"`
	MemUsage string `json:"mem_usage"`
	MemPerc  string `json:"mem_perc"`
	NetIO    string `json:"net_io"`
	BlockIO  string `json:"block_io"`
}

func (m *Manager) ContainerStats() ([]ContainerStatItem, error) {
	if !m.Available() {
		return []ContainerStatItem{}, nil
	}
	out, err := exec.Command("docker", "stats", "--no-stream", "--format", "{{.ID}}|{{.Name}}|{{.CPUPerc}}|{{.MemUsage}}|{{.MemPerc}}|{{.NetIO}}|{{.BlockIO}}").Output()
	if err != nil {
		return []ContainerStatItem{}, err
	}
	res := make([]ContainerStatItem, 0)
	for _, ln := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		p := strings.SplitN(strings.TrimSpace(ln), "|", 7)
		if len(p) == 7 {
			res = append(res, ContainerStatItem{
				ID: p[0], Name: p[1], CPUPerc: p[2], MemUsage: p[3], MemPerc: p[4], NetIO: p[5], BlockIO: p[6],
			})
		}
	}
	return res, nil
}

func (m *Manager) StackComposeFile(idOrName string) (string, error) {
	var workDir string
	if err := m.st.DB.QueryRow(`SELECT work_dir FROM compose_stacks WHERE node_id='local' AND (id=? OR name=?) LIMIT 1`, idOrName, idOrName).Scan(&workDir); err != nil {
		return "", err
	}
	stacksRoot := filepath.Clean(filepath.Join(m.st.DataDir, "stacks"))
	cleanDir := filepath.Clean(workDir)
	rel, err := filepath.Rel(stacksRoot, cleanDir)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return "", errors.New("invalid stack work directory")
	}
	composeFile := filepath.Join(cleanDir, "docker-compose.yml")
	if _, statErr := os.Stat(composeFile); statErr != nil {
		return "", fmt.Errorf("docker-compose.yml not found: %w", statErr)
	}
	return composeFile, nil
}

// DiscoveredStack describes a host Docker Compose project discovered via container labels.
type DiscoveredStack struct {
	Name        string   `json:"name"`
	WorkDir     string   `json:"work_dir"`
	ConfigFiles []string `json:"config_files"`
	Status      string   `json:"status"`
	Running     int      `json:"running"`
	Total       int      `json:"total"`
	Services    []string `json:"services"`
	Managed     bool     `json:"managed"`
}

func parseDiscoveredStacks(output string, managedNames map[string]bool) []DiscoveredStack {
	type acc struct {
		item    DiscoveredStack
		svcSet  map[string]bool
		fileSet map[string]bool
	}
	byName := map[string]*acc{}
	for _, raw := range strings.Split(strings.TrimSpace(output), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 5 {
			continue
		}
		name := strings.TrimSpace(parts[0])
		if name == "" {
			continue
		}
		workDir := strings.TrimSpace(parts[1])
		cfgList := strings.TrimSpace(parts[2])
		svc := strings.TrimSpace(parts[3])
		state := strings.ToLower(strings.TrimSpace(parts[4]))

		a, ok := byName[name]
		if !ok {
			a = &acc{
				item: DiscoveredStack{
					Name:        name,
					WorkDir:     workDir,
					ConfigFiles: []string{},
					Services:    []string{},
					Managed:     managedNames[name],
				},
				svcSet:  map[string]bool{},
				fileSet: map[string]bool{},
			}
			byName[name] = a
		}
		if a.item.WorkDir == "" && workDir != "" {
			a.item.WorkDir = workDir
		}
		if cfgList != "" {
			for _, cf := range strings.Split(cfgList, ",") {
				cf = strings.TrimSpace(cf)
				if cf != "" && !a.fileSet[cf] {
					a.fileSet[cf] = true
					a.item.ConfigFiles = append(a.item.ConfigFiles, cf)
				}
			}
		}
		if svc != "" && !a.svcSet[svc] {
			a.svcSet[svc] = true
			a.item.Services = append(a.item.Services, svc)
		}
		a.item.Total++
		if state == "running" {
			a.item.Running++
		}
	}

	out := make([]DiscoveredStack, 0, len(byName))
	for _, a := range byName {
		sort.Strings(a.item.Services)
		switch {
		case a.item.Running == 0:
			a.item.Status = "stopped"
		case a.item.Running >= a.item.Total:
			a.item.Status = "running"
		default:
			a.item.Status = "partial"
		}
		out = append(out, a.item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Managed != out[j].Managed {
			return !out[i].Managed
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (m *Manager) managedStackNames() map[string]bool {
	managed := map[string]bool{}
	if m == nil || m.st == nil || m.st.DB == nil {
		return managed
	}
	rows, err := m.st.DB.Query(`SELECT name FROM compose_stacks WHERE node_id='local'`)
	if err != nil {
		return managed
	}
	defer rows.Close()
	for rows.Next() {
		var nm string
		if rows.Scan(&nm) == nil && nm != "" {
			managed[nm] = true
		}
	}
	return managed
}

// DiscoverHostStacks inspects Docker container labels to find host Compose stacks.
func (m *Manager) DiscoverHostStacks() ([]DiscoveredStack, error) {
	if !m.Available() {
		return []DiscoveredStack{}, nil
	}
	out, err := exec.Command(
		"docker", "ps", "-a",
		"--filter", "label=com.docker.compose.project",
		"--format", `{{.Label "com.docker.compose.project"}}{{"\t"}}{{.Label "com.docker.compose.project.working_dir"}}{{"\t"}}{{.Label "com.docker.compose.project.config_files"}}{{"\t"}}{{.Label "com.docker.compose.service"}}{{"\t"}}{{.State}}`,
	).Output()
	if err != nil {
		return []DiscoveredStack{}, err
	}
	return parseDiscoveredStacks(string(out), m.managedStackNames()), nil
}

func readVerifiedComposeAndEnv(name, configFile string, discovered []DiscoveredStack) (cleanName, yamlText, envText string, err error) {
	name = strings.TrimSpace(name)
	configFile = strings.TrimSpace(configFile)
	if name == "" || configFile == "" {
		return "", "", "", errors.New("stack name and config_file are required")
	}
	cleanCfg := filepath.Clean(configFile)
	if !filepath.IsAbs(cleanCfg) {
		return "", "", "", errors.New("config_file must be an absolute path")
	}
	ext := strings.ToLower(filepath.Ext(cleanCfg))
	if ext != ".yml" && ext != ".yaml" {
		return "", "", "", errors.New("config_file must end with .yml or .yaml")
	}
	allowed := false
	for _, d := range discovered {
		if d.Name != name {
			continue
		}
		for _, cf := range d.ConfigFiles {
			if filepath.Clean(cf) == cleanCfg {
				allowed = true
				break
			}
		}
		if allowed {
			break
		}
	}
	if !allowed {
		return "", "", "", errors.New("config_file does not belong to a discovered docker compose project")
	}
	info, statErr := os.Stat(cleanCfg)
	if statErr != nil {
		return "", "", "", fmt.Errorf("stat compose file: %w", statErr)
	}
	if !info.Mode().IsRegular() {
		return "", "", "", errors.New("compose file must be a regular file")
	}
	if info.Size() > 1<<20 {
		return "", "", "", errors.New("compose file exceeds 1 MiB limit")
	}
	yamlBytes, rerr := os.ReadFile(cleanCfg)
	if rerr != nil {
		return "", "", "", fmt.Errorf("read compose file: %w", rerr)
	}
	envPath := filepath.Join(filepath.Dir(cleanCfg), ".env")
	if eInfo, eStatErr := os.Stat(envPath); eStatErr == nil && eInfo.Mode().IsRegular() && eInfo.Size() <= 256*1024 {
		if eb, eErr := os.ReadFile(envPath); eErr == nil {
			envText = string(eb)
		}
	}
	cleanName = regexp.MustCompile(`[^a-zA-Z0-9_-]`).ReplaceAllString(name, "")
	if cleanName == "" {
		return "", "", "", errors.New("invalid stack name")
	}
	return cleanName, string(yamlBytes), envText, nil
}

// AdoptExternalStack safely imports a discovered host Docker Compose project into Panel management.
func (m *Manager) AdoptExternalStack(name, configFile string) (cleanName, yamlText, envText string, err error) {
	discovered, derr := m.DiscoverHostStacks()
	if derr != nil {
		return "", "", "", derr
	}
	cleanName, yamlText, envText, err = readVerifiedComposeAndEnv(name, configFile, discovered)
	if err != nil {
		return "", "", "", err
	}
	if _, serr := m.SaveAndRunStack(cleanName, yamlText, envText, "save"); serr != nil {
		return "", "", "", serr
	}
	// Reflect current running state immediately.
	for _, d := range discovered {
		if d.Name == name && d.Status == "running" {
			_, _ = m.st.DB.Exec(`UPDATE compose_stacks SET status='running', updated_at=? WHERE node_id='local' AND name=?`, time.Now().Unix(), cleanName)
			break
		}
	}
	return cleanName, yamlText, envText, nil
}

func (m *Manager) DeleteStack(idOrName string) error {
	var id, name, workDir string
	if err := m.st.DB.QueryRow(`SELECT id, name, work_dir FROM compose_stacks WHERE node_id='local' AND (id=? OR name=?) LIMIT 1`, idOrName, idOrName).Scan(&id, &name, &workDir); err != nil {
		return err
	}
	stacksRoot := filepath.Clean(filepath.Join(m.st.DataDir, "stacks"))
	cleanDir := filepath.Clean(workDir)
	if rel, err := filepath.Rel(stacksRoot, cleanDir); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
		composeFile := filepath.Join(cleanDir, "docker-compose.yml")
		if _, statErr := os.Stat(composeFile); statErr == nil && m.Available() {
			_ = exec.Command("docker", "compose", "-f", composeFile, "down").Run()
		}
		_ = os.RemoveAll(cleanDir)
	}
	_, err := m.st.DB.Exec(`DELETE FROM compose_stacks WHERE id=?`, id)
	return err
}

func (m *Manager) LoginMatchingRegistry(imageRef string) {
	if m == nil || m.st == nil || m.st.DB == nil {
		return
	}
	ref := strings.TrimSpace(imageRef)
	host := ""
	if idx := strings.IndexByte(ref, '/'); idx > 0 {
		cand := ref[:idx]
		if strings.Contains(cand, ".") || strings.Contains(cand, ":") || cand == "localhost" {
			host = strings.ToLower(cand)
		}
	}
	rows, err := m.st.DB.Query(`SELECT registry_url, username, password_enc FROM docker_registries WHERE username != '' AND password_enc != ''`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var regURL, user, passEnc string
		if rows.Scan(&regURL, &user, &passEnc) != nil {
			continue
		}
		u := strings.TrimSpace(regURL)
		regHost := strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://"), "/"))
		if slash := strings.IndexByte(regHost, '/'); slash > 0 {
			regHost = regHost[:slash]
		}
		if host != "" && regHost != host {
			continue
		}
		if host == "" && regHost != "docker.io" && regHost != "registry-1.docker.io" && regHost != "index.docker.io" {
			continue
		}
		pass, derr := m.st.Vault.Decrypt(passEnc)
		if derr != nil || pass == "" {
			continue
		}
		cmd := exec.Command("docker", "login", "--username", user, "--password-stdin", regHost)
		cmd.Stdin = strings.NewReader(pass)
		_, _ = cmd.CombinedOutput()
	}
}
