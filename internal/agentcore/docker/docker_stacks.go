package docker

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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
