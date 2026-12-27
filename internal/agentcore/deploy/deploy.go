package deploy

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	reProjectName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,40}$`)
	reBranch      = regexp.MustCompile(`^[a-zA-Z0-9._/-]{1,120}$`)
)

// Project holds deployment configuration passed to the executor.
type Project struct {
	ID             string `json:"id"`
	NodeID         string `json:"node_id"`
	Name           string `json:"name"`
	RepoURL        string `json:"repo_url"`
	Branch         string `json:"branch"`
	AuthType       string `json:"auth_type"` // none | token | deploy_key
	Token          string `json:"-"`
	DeployKeyPriv  string `json:"-"`
	DeployPubKey   string `json:"deploy_pub_key"`
	Runtime        string `json:"runtime"` // node | python | go | static | dockerfile | compose
	RuntimeVersion string `json:"runtime_version"`
	EnvGroupID     string `json:"env_group_id,omitempty"`
	DockerfilePath string `json:"dockerfile_path,omitempty"`
	ComposeFile    string `json:"compose_file,omitempty"`
	RootDir        string `json:"root_dir"`
	InstallCmd     string `json:"install_cmd"`
	BuildCmd       string `json:"build_cmd"`
	StartCmd       string `json:"start_cmd"`
	EnvText        string `json:"-"`
	ListenPort     int    `json:"listen_port"`
	HealthPath     string `json:"health_path"`
	KeepReleases   int    `json:"keep_releases"`
}

// ReleaseResult summarizes a single release or rollback execution.
type ReleaseResult struct {
	CommitSHA  string `json:"commit_sha"`
	CommitMsg  string `json:"commit_msg"`
	ReleaseDir string `json:"release_dir"`
	Status     string `json:"status"` // success | failed | rolled_back
	LogText    string `json:"log_text"`
}

// DefaultCommands returns sensible install/build/start defaults per runtime.
func DefaultCommands(runtime string) (installCmd, buildCmd, startCmd string) {
	switch strings.ToLower(strings.TrimSpace(runtime)) {
	case "node":
		return "npm ci || npm install", "npm run build", "npm start"
	case "python":
		return "python3 -m venv .venv && .venv/bin/pip install -r requirements.txt", "", ".venv/bin/python app.py"
	case "go":
		return "go mod download", "go build -o app .", "./app"
	case "static":
		return "", "", ""
	case "dockerfile":
		return "", "docker build -t app .", ""
	case "compose":
		return "", "", "docker compose up -d --build"
	default:
		return "", "", ""
	}
}

// ValidateProject rejects malformed names, unsafe repo URLs, invalid branches, and path traversal.
func ValidateProject(p Project) error {
	if !reProjectName.MatchString(p.Name) {
		return errors.New("项目名仅允许小写字母、数字和连字符 (1-41 字符)")
	}
	if err := ValidateRepoURL(p.RepoURL); err != nil {
		return err
	}
	br := strings.TrimSpace(p.Branch)
	if br == "" {
		br = "main"
	}
	if !reBranch.MatchString(br) || strings.HasPrefix(br, "-") || strings.Contains(br, "..") {
		return fmt.Errorf("无效分支/标签名: %q", p.Branch)
	}
	switch p.Runtime {
	case "auto", "node", "python", "go", "static", "dockerfile", "compose":
	default:
		return fmt.Errorf("不支持的运行时: %s", p.Runtime)
	}
	switch p.AuthType {
	case "", "none", "token", "deploy_key":
	default:
		return fmt.Errorf("不支持的认证方式: %s", p.AuthType)
	}
	if rd := strings.TrimSpace(p.RootDir); rd != "" {
		if filepath.IsAbs(rd) || strings.Contains(rd, "..") || strings.ContainsAny(rd, ";|&$`\r\n") {
			return errors.New("子目录 root_dir 必须为相对路径且不能包含 .. 或特殊字符")
		}
	}
	if p.ListenPort < 0 || p.ListenPort > 65535 {
		return errors.New("监听端口必须在 0-65535 之间")
	}
	if hp := strings.TrimSpace(p.HealthPath); hp != "" && !strings.HasPrefix(hp, "/") {
		return errors.New("健康检查路径必须以 / 开头")
	}
	return nil
}

// ValidateRepoURL allows https://, http://, ssh://, or git@host:path without whitespace or shell metacharacters.
func ValidateRepoURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("仓库地址不能为空")
	}
	if strings.ContainsAny(raw, " \t\r\n;|&$`<>\"'\\") || strings.HasPrefix(raw, "-") {
		return errors.New("仓库地址包含非法字符")
	}
	if strings.HasPrefix(raw, "git@") && strings.Contains(raw, ":") {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return errors.New("无效的 Git 仓库地址")
	}
	switch strings.ToLower(u.Scheme) {
	case "https", "http", "ssh":
		return nil
	default:
		return fmt.Errorf("不支持的仓库协议: %s", u.Scheme)
	}
}
