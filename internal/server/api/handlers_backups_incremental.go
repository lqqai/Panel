package api

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"panel/internal/auth"
	"panel/internal/server/storage"
)

func (s *Server) registerBackupExtRoutes(reg func(string, http.HandlerFunc)) {
	reg("POST /api/v1/backups/{id}/verify", s.handleVerifyBackup)
	// Incremental deduplicated backups (restic / kopia)
	reg("GET /api/v1/backups/incremental/engines", s.handleIncEngines)
	reg("GET /api/v1/backups/incremental/repos", s.handleIncListRepos)
	reg("POST /api/v1/backups/incremental/repos", s.handleIncSaveRepo)
	reg("DELETE /api/v1/backups/incremental/repos/{id}", s.handleIncDeleteRepo)
	reg("POST /api/v1/backups/incremental/repos/{id}/init", s.handleIncInitRepo)
	reg("POST /api/v1/backups/incremental/repos/{id}/snapshot", s.handleIncSnapshot)
	reg("GET /api/v1/backups/incremental/repos/{id}/snapshots", s.handleIncListSnapshots)
	reg("POST /api/v1/backups/incremental/repos/{id}/restore", s.handleIncRestore)
	reg("POST /api/v1/backups/incremental/repos/{id}/check", s.handleIncCheck)
	reg("POST /api/v1/backups/incremental/repos/{id}/prune", s.handleIncPrune)
	// Master DR cloud cold backup
	reg("GET /api/v1/backups/dr/config", s.handleDRGetConfig)
	reg("PUT /api/v1/backups/dr/config", s.handleDRSaveConfig)
	reg("POST /api/v1/backups/dr/run", s.handleDRRun)
	reg("GET /api/v1/backups/dr/history", s.handleDRHistory)
}

func (s *Server) restoreDockerVolumeBackup(srcID, archivePath string, appendLog func(string)) error {
	volName := strings.TrimSpace(srcID)
	if err := validateBackupDockerName("volume_name", volName); err != nil {
		return err
	}
	stageDir, err := os.MkdirTemp("", "panel-volrestore-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stageDir)
	if err := s.fm.Extract(archivePath, stageDir); err != nil {
		return err
	}
	if runtime.GOOS != "linux" {
		appendLog("[restore] (mock) docker volume " + volName + " archive verified\n")
		return nil
	}
	out, err := exec.Command("docker", "volume", "inspect", "--format", "{{.Mountpoint}}", "--", volName).Output()
	if err != nil {
		if cerr := exec.Command("docker", "volume", "create", "--", volName).Run(); cerr != nil {
			return fmt.Errorf("create docker volume %q: %w", volName, cerr)
		}
		out, err = exec.Command("docker", "volume", "inspect", "--format", "{{.Mountpoint}}", "--", volName).Output()
		if err != nil {
			return fmt.Errorf("inspect docker volume %q: %w", volName, err)
		}
	}
	mp := strings.TrimSpace(string(out))
	if mp == "" || mp == "/" {
		return fmt.Errorf("invalid mountpoint for volume %q", volName)
	}
	srcCopy := stageDir
	if entries, rerr := os.ReadDir(stageDir); rerr == nil && len(entries) == 1 && entries[0].IsDir() {
		srcCopy = filepath.Join(stageDir, entries[0].Name())
	}
	appendLog("[restore] restoring docker volume " + volName + " -> " + mp + "...\n")
	return copyDirTree(srcCopy, mp)
}

func (s *Server) restoreComposeBackup(srcID, archivePath string, appendLog func(string)) error {
	stackName := strings.TrimSpace(srcID)
	if err := validateBackupDockerName("stack_name", stackName); err != nil {
		return err
	}
	var workDir string
	_ = s.st.DB.QueryRow(`SELECT work_dir FROM compose_stacks WHERE name=? ORDER BY updated_at DESC LIMIT 1`, stackName).Scan(&workDir)
	if strings.TrimSpace(workDir) == "" {
		_ = s.st.DB.QueryRow(`SELECT work_dir FROM installed_apps WHERE name=? ORDER BY updated_at DESC LIMIT 1`, stackName).Scan(&workDir)
	}
	if strings.TrimSpace(workDir) == "" {
		workDir = filepath.Join("/opt/panel/stacks", stackName)
	}
	stageDir, err := os.MkdirTemp("", "panel-cmprestore-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stageDir)
	if err := s.fm.Extract(archivePath, stageDir); err != nil {
		return err
	}
	if runtime.GOOS != "linux" {
		appendLog("[restore] (mock) compose stack " + stackName + " archive verified\n")
		return nil
	}
	srcCopy := stageDir
	if entries, rerr := os.ReadDir(stageDir); rerr == nil && len(entries) == 1 && entries[0].IsDir() && entries[0].Name() == filepath.Base(workDir) {
		srcCopy = filepath.Join(stageDir, entries[0].Name())
	}
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		return err
	}
	if err := copyDirTree(srcCopy, workDir); err != nil {
		return err
	}
	appendLog("[restore] starting compose stack " + stackName + " in " + workDir + "...\n")
	cmd := exec.Command("docker", "compose", "up", "-d")
	cmd.Dir = workDir
	if b, uerr := cmd.CombinedOutput(); uerr != nil {
		return fmt.Errorf("docker compose up failed: %w (%s)", uerr, string(b))
	}
	return nil
}

func (s *Server) handleVerifyBackup(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	var sid, objPath, expectedSHA string
	var isEnc int
	if err := s.st.DB.QueryRow(`SELECT storage_id, object_path, COALESCE(sha256,''), is_encrypted FROM backup_records WHERE id=?`, id).
		Scan(&sid, &objPath, &expectedSHA, &isEnc); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "backup not found")
		return
	}
	now := time.Now().Unix()
	saveStatus := func(status, msg string) {
		_, _ = s.st.DB.Exec(`UPDATE backup_records SET verified_at=?, verify_status=?, verify_msg=? WHERE id=?`, now, status, msg, id)
	}
	tmpF, err := os.CreateTemp("", "panel-verify-*")
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	tmp := tmpF.Name()
	_ = tmpF.Close()
	defer os.Remove(tmp)

	if err := storage.DownloadToFile(s.st, sid, objPath, tmp); err != nil {
		saveStatus("failed", err.Error())
		auth.WriteJSON(w, 400, 40001, map[string]any{"status": "failed", "message": err.Error()}, err.Error())
		return
	}
	if expectedSHA != "" {
		got, serr := fileSHA256Hex(tmp)
		if serr != nil || !strings.EqualFold(got, expectedSHA) {
			msg := fmt.Sprintf("SHA-256 mismatch: expected %s got %s", expectedSHA, got)
			saveStatus("failed", msg)
			auth.WriteJSON(w, 400, 40001, map[string]any{"status": "failed", "message": msg}, msg)
			return
		}
	}
	checkPath := tmp
	if isEnc == 1 {
		plainF, perr := os.CreateTemp("", "panel-verify-dec-*")
		if perr != nil {
			auth.WriteJSON(w, 500, 50001, nil, perr.Error())
			return
		}
		plainPath := plainF.Name()
		_ = plainF.Close()
		defer os.Remove(plainPath)
		if derr := storage.DecryptFile(s.st.Vault, tmp, plainPath); derr != nil {
			saveStatus("failed", "decrypt failed: "+derr.Error())
			auth.WriteJSON(w, 400, 40001, map[string]any{"status": "failed", "message": derr.Error()}, "decrypt failed: "+derr.Error())
			return
		}
		checkPath = plainPath
	}
	// Verify gzip/tar readability
	lowerObj := strings.ToLower(strings.TrimSuffix(objPath, ".enc"))
	entries := 0
	if strings.HasSuffix(lowerObj, ".tar.gz") || strings.HasSuffix(lowerObj, ".tgz") {
		f, ferr := os.Open(checkPath)
		if ferr != nil {
			saveStatus("failed", ferr.Error())
			auth.WriteJSON(w, 400, 40001, nil, ferr.Error())
			return
		}
		gz, gerr := gzip.NewReader(f)
		if gerr != nil {
			_ = f.Close()
			saveStatus("failed", "invalid gzip: "+gerr.Error())
			auth.WriteJSON(w, 400, 40001, map[string]any{"status": "failed", "message": gerr.Error()}, "invalid gzip")
			return
		}
		tr := tar.NewReader(gz)
		for {
			_, terr := tr.Next()
			if errors.Is(terr, io.EOF) {
				break
			}
			if terr != nil {
				_ = gz.Close()
				_ = f.Close()
				saveStatus("failed", "corrupt tar archive: "+terr.Error())
				auth.WriteJSON(w, 400, 40001, map[string]any{"status": "failed", "message": terr.Error()}, "corrupt tar archive")
				return
			}
			entries++
		}
		_ = gz.Close()
		_ = f.Close()
	} else if strings.HasSuffix(lowerObj, ".gz") {
		f, ferr := os.Open(checkPath)
		if ferr == nil {
			gz, gerr := gzip.NewReader(f)
			if gerr != nil {
				_ = f.Close()
				saveStatus("failed", "invalid gzip: "+gerr.Error())
				auth.WriteJSON(w, 400, 40001, map[string]any{"status": "failed", "message": gerr.Error()}, "invalid gzip")
				return
			}
			_, _ = io.Copy(io.Discard, io.LimitReader(gz, 64<<10))
			_ = gz.Close()
			_ = f.Close()
		}
	}
	msg := "ok"
	if entries > 0 {
		msg = fmt.Sprintf("ok (%d entries)", entries)
	}
	saveStatus("ok", msg)
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "operation", "local", "backups", "verify_backup", id, s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, msg)
	auth.WriteJSON(w, 200, 0, map[string]any{"status": "ok", "message": msg, "entries": entries, "verified_at": now}, "ok")
}

// ==================== Incremental Backups (restic / kopia) ====================

func (s *Server) loadIncRepo(id string) (engine, repoURI, password string, extraEnv map[string]string, err error) {
	var pwEnc, envEnc string
	err = s.st.DB.QueryRow(`SELECT engine, repo_uri, password_enc, env_enc FROM incremental_repos WHERE id=?`, id).
		Scan(&engine, &repoURI, &pwEnc, &envEnc)
	if err != nil {
		return "", "", "", nil, err
	}
	if pwEnc != "" {
		password, _ = s.st.Vault.Decrypt(pwEnc)
	}
	extraEnv = map[string]string{}
	if envEnc != "" {
		if dec, derr := s.st.Vault.Decrypt(envEnc); derr == nil && dec != "" {
			_ = json.Unmarshal([]byte(dec), &extraEnv)
		}
	}
	return engine, repoURI, password, extraEnv, nil
}

func (s *Server) handleIncEngines(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	auth.WriteJSON(w, 200, 0, storage.DetectIncrementalEngines(ctx), "ok")
}

func (s *Server) handleIncListRepos(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, name, engine, repo_uri, storage_id, retention_json, last_snapshot_at, status, created_at, updated_at FROM incremental_repos ORDER BY created_at DESC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, eng, uri, sid, retJSON, st string
		var lastSnap, ca, ua int64
		if rows.Scan(&id, &name, &eng, &uri, &sid, &retJSON, &lastSnap, &st, &ca, &ua) == nil {
			out = append(out, map[string]any{
				"id": id, "name": name, "engine": eng, "repo_uri": uri,
				"storage_id": sid, "retention_json": retJSON, "last_snapshot_at": lastSnap,
				"status": st, "created_at": ca, "updated_at": ua,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) handleIncSaveRepo(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID            string            `json:"id"`
		Name          string            `json:"name"`
		Engine        string            `json:"engine"`
		RepoURI       string            `json:"repo_uri"`
		Password      string            `json:"password"`
		Env           map[string]string `json:"env"`
		StorageID     string            `json:"storage_id"`
		RetentionJSON string            `json:"retention_json"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Engine = strings.ToLower(strings.TrimSpace(req.Engine))
	if req.Name == "" || (req.Engine != "restic" && req.Engine != "kopia") || strings.TrimSpace(req.RepoURI) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "name, engine (restic|kopia), and repo_uri are required")
		return
	}
	var pwEnc, envEnc string
	if req.Password != "" {
		pwEnc, _ = s.st.Vault.Encrypt(req.Password)
	}
	if len(req.Env) > 0 {
		b, _ := json.Marshal(req.Env)
		envEnc, _ = s.st.Vault.Encrypt(string(b))
	}
	ret := req.RetentionJSON
	if strings.TrimSpace(ret) == "" {
		ret = `{"keep_last":7,"keep_daily":7,"keep_weekly":4}`
	}
	now := time.Now().Unix()
	if strings.TrimSpace(req.ID) != "" {
		_, err := s.st.DB.Exec(`UPDATE incremental_repos SET name=?, engine=?, repo_uri=?, password_enc=COALESCE(NULLIF(?,''),password_enc), env_enc=COALESCE(NULLIF(?,''),env_enc), storage_id=?, retention_json=?, updated_at=? WHERE id=?`,
			req.Name, req.Engine, req.RepoURI, pwEnc, envEnc, req.StorageID, ret, now, strings.TrimSpace(req.ID))
		if err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
		auth.WriteJSON(w, 200, 0, map[string]string{"id": req.ID}, "ok")
		return
	}
	id := newID("inc")
	_, err := s.st.DB.Exec(`INSERT INTO incremental_repos(id, name, engine, repo_uri, password_enc, env_enc, storage_id, retention_json, status, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?, 'ready', ?, ?)`,
		id, req.Name, req.Engine, req.RepoURI, pwEnc, envEnc, req.StorageID, ret, now, now)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"id": id}, "ok")
}

func (s *Server) handleIncDeleteRepo(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	_, _ = s.st.DB.Exec(`DELETE FROM incremental_repos WHERE id=?`, r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleIncInitRepo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	eng, uri, pw, env, err := s.loadIncRepo(id)
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "repo not found")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	out, err := storage.InitIncrementalRepo(ctx, eng, uri, pw, env)
	if err != nil {
		_, _ = s.st.DB.Exec(`UPDATE incremental_repos SET status='error', updated_at=? WHERE id=?`, time.Now().Unix(), id)
		auth.WriteJSON(w, 400, 40001, map[string]string{"output": out}, err.Error())
		return
	}
	_, _ = s.st.DB.Exec(`UPDATE incremental_repos SET status='ok', updated_at=? WHERE id=?`, time.Now().Unix(), id)
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}

func (s *Server) handleIncSnapshot(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Paths []string `json:"paths"`
		Tags  []string `json:"tags"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	eng, uri, pw, env, err := s.loadIncRepo(id)
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "repo not found")
		return
	}
	tsk := s.taskMgr.StartAsyncStreamContext("local", "backup", "增量快照 "+eng, func(ctx context.Context, appendLog func(string)) error {
		out, serr := storage.SnapshotIncremental(ctx, eng, uri, pw, env, req.Paths, req.Tags)
		appendLog(out + "\n")
		if serr != nil {
			return serr
		}
		_, _ = s.st.DB.Exec(`UPDATE incremental_repos SET last_snapshot_at=?, status='ok', updated_at=? WHERE id=?`, time.Now().Unix(), time.Now().Unix(), id)
		return nil
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleIncListSnapshots(w http.ResponseWriter, r *http.Request) {
	eng, uri, pw, env, err := s.loadIncRepo(r.PathValue("id"))
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "repo not found")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	list, err := storage.ListIncrementalSnapshots(ctx, eng, uri, pw, env)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleIncRestore(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := r.PathValue("id")
	var req struct {
		SnapshotID string `json:"snapshot_id"`
		TargetDir  string `json:"target_dir"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	eng, uri, pw, env, err := s.loadIncRepo(id)
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "repo not found")
		return
	}
	tsk := s.taskMgr.StartAsyncStreamContext("local", "backup", "恢复增量快照 "+req.SnapshotID, func(ctx context.Context, appendLog func(string)) error {
		out, rerr := storage.RestoreIncremental(ctx, eng, uri, pw, env, req.SnapshotID, req.TargetDir)
		appendLog(out + "\n")
		return rerr
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleIncCheck(w http.ResponseWriter, r *http.Request) {
	eng, uri, pw, env, err := s.loadIncRepo(r.PathValue("id"))
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "repo not found")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	out, err := storage.CheckIncremental(ctx, eng, uri, pw, env)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, map[string]string{"output": out}, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}

func (s *Server) handleIncPrune(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := r.PathValue("id")
	var req struct {
		KeepLast   int `json:"keep_last"`
		KeepDaily  int `json:"keep_daily"`
		KeepWeekly int `json:"keep_weekly"`
	}
	_ = decodeBody(r, &req)
	eng, uri, pw, env, err := s.loadIncRepo(id)
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "repo not found")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	out, err := storage.PruneIncremental(ctx, eng, uri, pw, env, req.KeepLast, req.KeepDaily, req.KeepWeekly)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, map[string]string{"output": out}, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"output": out}, "ok")
}
