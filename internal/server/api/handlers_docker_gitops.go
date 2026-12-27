package api

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"panel/internal/auth"
)

func (s *Server) registerDockerGitOpsRoutes(reg func(string, http.HandlerFunc)) {
	reg("POST /api/v1/docker/stacks/{id}/git-sync", s.handleStackGitSync)
	reg("POST /api/v1/docker/stacks/{id}/git-push", s.handleStackGitPush)
}

func (s *Server) handleStackGitSync(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := r.PathValue("id")
	var name, workDir, repoURL, branch, gitPath string
	if err := s.st.DB.QueryRow(`SELECT name, work_dir, COALESCE(git_repo_url,''), COALESCE(git_branch,'main'), COALESCE(git_path,'docker-compose.yml') FROM compose_stacks WHERE id=? OR name=? LIMIT 1`, id, id).
		Scan(&name, &workDir, &repoURL, &branch, &gitPath); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "stack not found")
		return
	}
	if strings.TrimSpace(repoURL) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "stack has no git_repo_url bound")
		return
	}
	if workDir == "" {
		workDir = filepath.Join(s.st.DataDir, "stacks", name)
	}
	tsk := s.taskMgr.StartAsyncStreamContext("local", "gitops", "GitOps 拉取 "+name, func(ctx context.Context, appendLog func(string)) error {
		_ = os.MkdirAll(workDir, 0o700)
		var cmd *exec.Cmd
		if _, err := os.Stat(filepath.Join(workDir, ".git")); err == nil {
			cmd = exec.CommandContext(ctx, "git", "-C", workDir, "pull", "--ff-only", "origin", branch)
		} else {
			cmd = exec.CommandContext(ctx, "git", "clone", "--depth", "1", "--branch", branch, "--", repoURL, workDir)
		}
		out, err := cmd.CombinedOutput()
		appendLog(string(out) + "\n")
		if err != nil {
			return err
		}
		ymlPath := filepath.Join(workDir, gitPath)
		if b, rerr := os.ReadFile(ymlPath); rerr == nil {
			_, _ = s.st.DB.Exec(`UPDATE compose_stacks SET compose_yaml=?, updated_at=? WHERE name=?`, string(b), time.Now().Unix(), name)
		}
		up := exec.CommandContext(ctx, "docker", "compose", "-f", gitPath, "up", "-d")
		up.Dir = workDir
		uout, uerr := up.CombinedOutput()
		appendLog(string(uout) + "\n")
		return uerr
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleStackGitPush(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := r.PathValue("id")
	var req struct {
		Message string `json:"message"`
	}
	_ = decodeBody(r, &req)
	msg := strings.TrimSpace(req.Message)
	if msg == "" {
		msg = "chore(panel): update compose stack"
	}
	var name, workDir, yml, repoURL, branch, gitPath string
	if err := s.st.DB.QueryRow(`SELECT name, work_dir, compose_yaml, COALESCE(git_repo_url,''), COALESCE(git_branch,'main'), COALESCE(git_path,'docker-compose.yml') FROM compose_stacks WHERE id=? OR name=? LIMIT 1`, id, id).
		Scan(&name, &workDir, &yml, &repoURL, &branch, &gitPath); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "stack not found")
		return
	}
	if strings.TrimSpace(repoURL) == "" || workDir == "" {
		auth.WriteJSON(w, 400, 40001, nil, "stack has no git_repo_url bound")
		return
	}
	if err := os.WriteFile(filepath.Join(workDir, gitPath), []byte(yml), 0o600); err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, "git", "-C", workDir, "add", gitPath).Run()
	_ = exec.CommandContext(ctx, "git", "-C", workDir, "commit", "-m", msg).Run()
	out, err := exec.CommandContext(ctx, "git", "-C", workDir, "push", "origin", branch).CombinedOutput()
	if err != nil {
		auth.WriteJSON(w, 400, 40001, map[string]string{"output": string(out)}, fmt.Sprintf("git push failed: %v", err))
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"output": string(out)}, "ok")
}
