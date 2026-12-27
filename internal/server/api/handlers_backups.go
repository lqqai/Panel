package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
	"panel/internal/auth"
	"panel/internal/server/nodehub"
	"panel/internal/server/plugins"
	"panel/internal/server/storage"
	"panel/internal/vault"
)

func (s *Server) handleListStorages(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, name, type, is_default, status FROM storage_targets ORDER BY is_default DESC, created_at DESC`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	var list []map[string]any
	for rows.Next() {
		var id, nm, tp, st string
		var def int
		if rows.Scan(&id, &nm, &tp, &def, &st) == nil {
			list = append(list, map[string]any{"id": id, "name": nm, "type": tp, "is_default": def == 1, "status": st})
		}
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleSaveStorage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Type      string `json:"type"`
		Config    string `json:"config"`
		IsDefault bool   `json:"is_default"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Type = strings.ToLower(strings.TrimSpace(req.Type))
	if req.Name == "" {
		auth.WriteJSON(w, 400, 40001, nil, "storage name is required")
		return
	}
	switch req.Type {
	case "local", "s3", "sftp", "webdav":
	default:
		auth.WriteJSON(w, 400, 40001, nil, "type must be local, s3, sftp, or webdav")
		return
	}
	var enc string
	if strings.TrimSpace(req.Config) != "" {
		var eerr error
		enc, eerr = s.st.Vault.Encrypt(req.Config)
		if eerr != nil {
			auth.WriteJSON(w, 500, 50001, nil, eerr.Error())
			return
		}
	} else if strings.TrimSpace(req.ID) == "" {
		enc, _ = s.st.Vault.Encrypt("{}")
	}
	if req.IsDefault {
		_, _ = s.st.DB.Exec(`UPDATE storage_targets SET is_default = 0`)
	}
	defInt := 0
	if req.IsDefault {
		defInt = 1
	}
	now := time.Now().Unix()
	if strings.TrimSpace(req.ID) != "" {
		res, err := s.st.DB.Exec(`UPDATE storage_targets SET name=?, type=?, config_enc=COALESCE(NULLIF(?,''), config_enc), is_default=?, updated_at=? WHERE id=?`,
			req.Name, req.Type, enc, defInt, now, strings.TrimSpace(req.ID))
		if err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
		if aff, _ := res.RowsAffected(); aff > 0 {
			auth.WriteJSON(w, 200, 0, map[string]string{"id": strings.TrimSpace(req.ID)}, "ok")
			return
		}
	}
	id := newID("st")
	_, err := s.st.DB.Exec(`INSERT INTO storage_targets(id, name, type, config_enc, is_default, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, 'unknown', ?, ?)`,
		id, req.Name, req.Type, enc, defInt, now, now)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"id": id}, "ok")
}

func (s *Server) handleDeleteStorage(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	id := r.PathValue("id")
	if id == "st_local" {
		auth.WriteJSON(w, 400, 40001, nil, "cannot delete built-in local storage")
		return
	}
	if _, err := s.st.DB.Exec(`DELETE FROM storage_targets WHERE id=?`, id); err != nil {
		auth.WriteJSON(w, 409, 40901, nil, "storage target is in use by backup records or cannot be deleted: "+err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleListBackups(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, node_id, category, source_id, source_name, storage_id, object_path, size_bytes, COALESCE(sha256,''), is_encrypted, status, COALESCE(error_msg,''), COALESCE(verified_at,0), COALESCE(verify_status,''), COALESCE(verify_msg,''), created_at FROM backup_records ORDER BY created_at DESC LIMIT 80`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	list := make([]map[string]any, 0)
	for rows.Next() {
		var id, nid, cat, srcID, src, sid, obj, sum, st, emsg, vstat, vmsg string
		var sz, encFlag, vat, ca int64
		if rows.Scan(&id, &nid, &cat, &srcID, &src, &sid, &obj, &sz, &sum, &encFlag, &st, &emsg, &vat, &vstat, &vmsg, &ca) == nil {
			list = append(list, map[string]any{
				"id": id, "node_id": nid, "category": cat, "source_id": srcID,
				"source_name": src, "storage_id": sid, "object_path": obj,
				"size_bytes": sz, "sha256": sum, "is_encrypted": encFlag == 1,
				"status": st, "error_msg": emsg,
				"verified_at": vat, "verify_status": vstat, "verify_msg": vmsg,
				"created_at": ca,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

type backupRunReq struct {
	NodeID     string `json:"node_id"`
	Category   string `json:"category"`
	ServerID   string `json:"server_id"`
	Source     string `json:"source_name"`
	SourcePath string `json:"source_path"`
	WebsiteID  string `json:"website_id"`
	VolumeName string `json:"volume_name"`
	StackName  string `json:"stack_name"`
	StorageID  string `json:"storage_id"`
	Retention  int    `json:"retention"`
	Encrypt    bool   `json:"encrypt"`
}

func (s *Server) handleRunBackup(w http.ResponseWriter, r *http.Request) {
	var req backupRunReq
	_ = decodeBody(r, &req)
	if strings.TrimSpace(req.NodeID) == "" {
		req.NodeID = strings.TrimSpace(r.Header.Get("X-Node-ID"))
	}
	if strings.TrimSpace(req.NodeID) == "" {
		req.NodeID = "local"
	}
	if req.Source == "" {
		req.Source = "panel.db"
	}
	tsk := s.taskMgr.StartAsyncStreamContext(req.NodeID, "backup", "备份 "+req.Source, func(ctx context.Context, appendLog func(string)) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return s.executeBackup(req, appendLog)
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

var reBackupDockerName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

func validateBackupDockerName(kind, name string) error {
	clean := strings.TrimSpace(name)
	if clean == "" {
		return fmt.Errorf("%s is required", kind)
	}
	if strings.Contains(clean, "..") || !reBackupDockerName.MatchString(clean) {
		return fmt.Errorf("invalid %s: %q", kind, name)
	}
	return nil
}

func (s *Server) executeBackup(req backupRunReq, appendLog func(string)) error {
	if appendLog == nil {
		appendLog = func(string) {}
	}
	nodeID := strings.TrimSpace(req.NodeID)
	if nodeID == "" {
		nodeID = "local"
	}
	if strings.TrimSpace(req.Category) == "" {
		req.Category = "panel"
	}
	switch req.Category {
	case "db", "database", "postgresql", "mysql", "mariadb", "redis":
		if strings.TrimSpace(req.ServerID) == "" {
			return errors.New("server_id is required for database backup")
		}
	case "website":
		if strings.TrimSpace(req.WebsiteID) == "" {
			return errors.New("website_id is required for website backup")
		}
	case "directory":
		if strings.TrimSpace(req.SourcePath) == "" {
			return errors.New("source_path is required for directory backup")
		}
	case "docker_volume":
		if err := validateBackupDockerName("volume_name", req.VolumeName); err != nil {
			return err
		}
	case "compose":
		if err := validateBackupDockerName("stack_name", req.StackName); err != nil {
			return err
		}
	}
	if req.Source == "" {
		req.Source = "panel.db"
	}
	if req.Retention <= 0 {
		req.Retention = 7
	}
	bakDir := filepath.Join(s.st.DataDir, "backups")
	_ = os.MkdirAll(bakDir, 0o700)
	ext := ".tar.gz"
	if req.ServerID != "" {
		ext = ".sql.gz"
	}
	safeSrc := strings.NewReplacer("/", "_", "\\", "_", " ", "_").Replace(req.Source)
	objName := fmt.Sprintf("%s_%d%s", safeSrc, time.Now().Unix(), ext)
	if req.Encrypt {
		objName += ".enc"
	}
	dst := filepath.Join(bakDir, objName)

	srcID := req.ServerID
	if srcID == "" && req.SourcePath != "" {
		srcID = req.SourcePath
	} else if srcID == "" && req.WebsiteID != "" {
		srcID = req.WebsiteID
	} else if srcID == "" && req.VolumeName != "" {
		srcID = req.VolumeName
	} else if srcID == "" && req.StackName != "" {
		srcID = req.StackName
	} else if srcID == "" {
		srcID = "panel"
	}

	recordFail := func(started int64, err error) {
		sid := req.StorageID
		if sid == "" {
			sid = "st_local"
		}
		encInt := 0
		if req.Encrypt {
			encInt = 1
		}
		now := time.Now().Unix()
		_, _ = s.st.DB.Exec(`INSERT INTO backup_records(id, node_id, category, source_id, source_name, storage_id, object_path, size_bytes, sha256, is_encrypted, status, error_msg, started_at, finished_at, created_at)
			VALUES (?, ?, ?, ?, ?, ?, '', 0, '', ?, 'failed', ?, ?, ?, ?)`,
			newID("bak"), nodeID, req.Category, srcID, req.Source, sid, encInt, err.Error(), started, now, now)
	}

	started := time.Now().Unix()
	minFreeMB := int64(512)
	if raw := strings.TrimSpace(s.st.GetSetting("backup_min_free_mb")); raw != "" {
		if v, verr := strconv.ParseInt(raw, 10, 64); verr == nil && v >= 64 {
			minFreeMB = v
		}
	}
	pf, pferr := storage.CheckDiskPreflight(bakDir, 0, minFreeMB<<20)
	appendLog("[backup] preflight disk check: " + pf.Message + "\n")
	if pferr != nil {
		recordFail(started, pferr)
		s.notifySvc.Broadcast("backup", "[Panel] 备份前磁盘预检失败: "+req.Source, pferr.Error())
		s.st.RecordAlertEvent(nodeID, "backup", "critical", "[Panel] 备份前磁盘预检失败: "+req.Source, pferr.Error())
		return pferr
	}
	appendLog("[backup] creating archive " + objName + "...\n")
	rawDst := dst
	if req.Encrypt {
		rawDst = dst + ".plain"
		defer os.Remove(rawDst)
	}

	var err error
	if nodeID != "local" && req.Category != "panel" {
		err = s.fetchRemoteBackupArchive(nodeID, req.Category, req.ServerID, req.WebsiteID, req.SourcePath, req.VolumeName, req.StackName, rawDst)
	} else {
		err = s.buildLocalBackupArchive(req.ServerID, req.WebsiteID, req.SourcePath, rawDst, req.VolumeName, req.StackName)
	}
	if err != nil {
		recordFail(started, err)
		s.notifySvc.Broadcast("backup", "[Panel] 备份失败: "+req.Source, err.Error())
		s.st.RecordAlertEvent(nodeID, "backup", "critical", "[Panel] 备份失败: "+req.Source, err.Error())
		return err
	}
	if req.Encrypt {
		appendLog("[backup] encrypting archive with AES-256-GCM...\n")
		if eerr := storage.EncryptFile(s.st.Vault, rawDst, dst); eerr != nil {
			recordFail(started, eerr)
			return eerr
		}
		_ = os.Remove(rawDst)
	}

	sum, _ := fileSHA256Hex(dst)
	var sz int64
	if fi, serr := os.Stat(dst); serr == nil {
		sz = fi.Size()
	}
	resolvedID, remoteObj, uerr := storage.Upload(s.st, req.StorageID, dst, objName)
	if uerr != nil {
		_ = os.Remove(dst)
		recordFail(started, uerr)
		s.notifySvc.Broadcast("backup", "[Panel] 异地上传失败: "+req.Source, uerr.Error())
		s.st.RecordAlertEvent(nodeID, "backup", "critical", "[Panel] 异地上传失败: "+req.Source, uerr.Error())
		return uerr
	}
	if filepath.Clean(remoteObj) != filepath.Clean(dst) {
		_ = os.Remove(dst)
	}
	encInt := 0
	if req.Encrypt {
		encInt = 1
	}
	now := time.Now().Unix()
	_, _ = s.st.DB.Exec(`INSERT INTO backup_records(id, node_id, category, source_id, source_name, storage_id, object_path, size_bytes, sha256, is_encrypted, status, error_msg, started_at, finished_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'success', '', ?, ?, ?)`,
		newID("bak"), nodeID, req.Category, srcID, req.Source, resolvedID, remoteObj, sz, sum, encInt, started, now, now)
	storage.EnforceRetention(s.st, nodeID, req.Category, srcID, req.Retention)
	appendLog("[backup] stored at " + remoteObj + " (sha256=" + sum + ")\n")
	go plugins.DispatchEvent(s.st, "backup.completed", map[string]any{
		"node_id": nodeID, "category": req.Category, "source": req.Source, "size_bytes": sz, "sha256": sum,
	})
	return nil
}

func (s *Server) handleBackupPreflight(w http.ResponseWriter, r *http.Request) {
	bakDir := filepath.Join(s.st.DataDir, "backups")
	minFreeMB := int64(512)
	if raw := strings.TrimSpace(s.st.GetSetting("backup_min_free_mb")); raw != "" {
		if v, verr := strconv.ParseInt(raw, 10, 64); verr == nil && v >= 64 {
			minFreeMB = v
		}
	}
	res, err := storage.CheckDiskPreflight(bakDir, 0, minFreeMB<<20)
	if err != nil {
		auth.WriteJSON(w, 200, 0, res, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) buildLocalBackupArchive(serverID, websiteID, sourcePath, dst string, extras ...string) error {
	volumeName, stackName := "", ""
	if len(extras) > 0 {
		volumeName = strings.TrimSpace(extras[0])
	}
	if len(extras) > 1 {
		stackName = strings.TrimSpace(extras[1])
	}
	switch {
	case volumeName != "":
		if err := validateBackupDockerName("volume_name", volumeName); err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Dir(dst)); err != nil {
			_ = os.MkdirAll(filepath.Dir(dst), 0o700)
		}
		if runtime.GOOS != "linux" {
			return s.fm.Compress([]string{s.st.DataDir}, dst)
		}
		out, err := exec.Command("docker", "volume", "inspect", "--format", "{{.Mountpoint}}", "--", volumeName).Output()
		if err != nil {
			return fmt.Errorf("docker volume %q not found: %w", volumeName, err)
		}
		mp := strings.TrimSpace(string(out))
		if mp == "" || mp == "/" {
			return fmt.Errorf("invalid mountpoint for volume %q", volumeName)
		}
		return s.fm.Compress([]string{mp}, dst)
	case stackName != "":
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
		if runtime.GOOS != "linux" {
			if _, err := os.Stat(workDir); err != nil {
				return s.fm.Compress([]string{s.st.DataDir}, dst)
			}
		}
		return s.fm.Compress([]string{workDir}, dst)
	case serverID != "":
		return s.dbm.DumpServer(serverID, dst)
	case websiteID != "":
		var rootDir, vhostPath string
		if err := s.st.DB.QueryRow(`SELECT root_dir, vhost_path FROM websites WHERE id=?`, websiteID).Scan(&rootDir, &vhostPath); err != nil {
			return err
		}
		stageDir, err := os.MkdirTemp("", "panel-webbak-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(stageDir)
		manBytes, _ := json.Marshal(map[string]string{
			"website_id": websiteID,
			"vhost_path": vhostPath,
			"root_dir":   rootDir,
		})
		_ = os.WriteFile(filepath.Join(stageDir, "manifest.json"), manBytes, 0o600)
		var compressList []string
		compressList = append(compressList, filepath.Join(stageDir, "manifest.json"))
		if vhostPath != "" {
			if _, serr := os.Stat(vhostPath); serr == nil {
				vc := filepath.Join(stageDir, "vhost.conf")
				if copyStreamFile(vhostPath, vc, 0o644) == nil {
					compressList = append(compressList, vc)
				}
			}
		}
		if rootDir != "" {
			if _, serr := os.Stat(rootDir); serr == nil {
				siteCopy := filepath.Join(stageDir, "site")
				_ = copyDirTree(rootDir, siteCopy)
				compressList = append(compressList, siteCopy)
			}
		}
		return s.fm.Compress(compressList, dst)
	case sourcePath != "":
		return s.fm.Compress([]string{sourcePath}, dst)
	default:
		stageDir, err := os.MkdirTemp("", "panel-sysbak-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(stageDir)
		dbSnap := filepath.Join(stageDir, "panel.db")
		if err := s.st.SafeBackup(dbSnap); err != nil {
			return err
		}
		paths := []string{dbSnap}
		if kp := vault.KeyFilePath(s.st.DataDir); fileExists(kp) {
			paths = append(paths, kp)
		}
		if certsDir := filepath.Join(s.st.DataDir, "certs"); fileExists(certsDir) {
			paths = append(paths, certsDir)
		}
		for _, fn := range []string{"panel-acme.crt", "panel-acme.key", "panel-tls.crt", "panel-tls.key"} {
			if fp := filepath.Join(s.st.DataDir, fn); fileExists(fp) {
				paths = append(paths, fp)
			}
		}
		return s.fm.Compress(paths, dst)
	}
}

func copyDirTree(src, dst string) error {
	return filepath.Walk(src, func(cur string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, cur)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode())
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		return copyStreamFile(cur, target, info.Mode())
	})
}

func (s *Server) fetchRemoteBackupArchive(nodeID, category, serverID, websiteID, sourcePath, volumeName, stackName, localDst string) error {
	payload, _ := json.Marshal(map[string]string{
		"category":    category,
		"server_id":   serverID,
		"website_id":  websiteID,
		"source_path": sourcePath,
		"volume_name": volumeName,
		"stack_name":  stackName,
	})
	resp, err := s.hub.ForwardWithOptions(context.Background(), nodeID, http.MethodPost, "/api/v1/backups/agent-archive",
		map[string]string{"Content-Type": "application/json"}, payload, 5*time.Minute)
	if err != nil {
		return err
	}
	if resp.Status >= 400 {
		return fmt.Errorf("remote backup archive failed: %s", string(resp.Body))
	}
	var env struct {
		Code int `json:"code"`
		Data struct {
			Path string `json:"path"`
		} `json:"data"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(resp.Body, &env); err != nil || env.Code != 0 || env.Data.Path == "" {
		return fmt.Errorf("remote backup archive error: %s", env.Message)
	}
	remoteArchive := env.Data.Path
	defer func() {
		delBody, _ := json.Marshal(map[string]any{"paths": []string{remoteArchive}, "permanent": true})
		_, _ = s.hub.ForwardWithOptions(context.Background(), nodeID, http.MethodPost, "/api/v1/files/delete",
			map[string]string{"Content-Type": "application/json", "X-Confirm-Action": "true"}, delBody, 15*time.Second)
	}()

	return s.downloadRemoteFileToLocal(context.Background(), nodeID, remoteArchive, localDst)
}

func (s *Server) downloadRemoteFileToLocal(ctx context.Context, nodeID, remotePath, localDst string) error {
	st, err := s.hub.OpenHTTPStream(nodeID, http.MethodGet, "/api/v1/files/download?path="+url.QueryEscape(remotePath), map[string]string{"X-Panel-Role": "admin"})
	if err != nil {
		return err
	}
	defer st.Close()
	_ = st.SendEOF()

	var head nodehub.RPCResponse
	select {
	case h, ok := <-st.Head():
		if !ok {
			return errors.New("remote download stream closed")
		}
		head = h
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(60 * time.Second):
		return errors.New("remote download stream timeout")
	}
	if head.Status >= 400 {
		return fmt.Errorf("remote download HTTP %d", head.Status)
	}
	if err := os.MkdirAll(filepath.Dir(localDst), 0o700); err != nil {
		return err
	}
	out, err := os.OpenFile(localDst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	for {
		select {
		case chunk, ok := <-st.Recv():
			if !ok {
				return out.Close()
			}
			if _, werr := out.Write(chunk); werr != nil {
				_ = out.Close()
				return werr
			}
		case <-ctx.Done():
			_ = out.Close()
			return ctx.Err()
		}
	}
}

