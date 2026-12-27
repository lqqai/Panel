package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"panel/internal/agentcore/website"
	"panel/internal/auth"
	"panel/internal/server/acme"
	"panel/internal/server/storage"
	"panel/internal/vault"
)

// ==================== WEBSITES SECURITY, LOGS & DNS RECORDS ====================

func (s *Server) handleWebsiteGetSecurity(w http.ResponseWriter, r *http.Request) {
	cfg := s.wm.LoadSiteSecurity(r.PathValue("id"))
	cfg.BasicAuthHasPass = cfg.BasicAuthPass != ""
	cfg.BasicAuthPass = ""
	auth.WriteJSON(w, 200, 0, cfg, "ok")
}

func (s *Server) handleWebsiteSaveSecurity(w http.ResponseWriter, r *http.Request) {
	var cfg website.SiteSecurityConfig
	if err := decodeBody(r, &cfg); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if gerr := s.wafGuardSiteSecurity(r.Context(), r, &cfg); gerr != nil {
		auth.WriteJSON(w, 400, 40001, nil, gerr.Error())
		return
	}
	saved, err := s.wm.SaveSiteSecurity(r.PathValue("id"), cfg)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, saved, "ok")
}

func (s *Server) handleWebsiteGetLogs(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if kind == "" {
		kind = "access"
	}
	lines, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	grep := r.URL.Query().Get("grep")
	path, txt, err := s.wm.ReadSiteLogs(r.PathValue("id"), kind, lines, grep)
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"path": path, "logs": txt}, "ok")
}

func (s *Server) handleWebsiteClearLogs(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	if kind == "" {
		kind = "access"
	}
	if err := s.wm.ClearSiteLogs(r.PathValue("id"), kind); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleListDNSZones(w http.ResponseWriter, r *http.Request) {
	zones, err := acme.ListZones(s.st, r.PathValue("id"))
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, zones, "ok")
}

func (s *Server) handleListDNSRecords(w http.ResponseWriter, r *http.Request) {
	dom := strings.TrimSpace(r.URL.Query().Get("domain"))
	if dom == "" {
		auth.WriteJSON(w, 400, 40001, nil, "domain is required")
		return
	}
	recs, err := acme.ListRecords(s.st, r.PathValue("id"), dom, r.URL.Query().Get("type"))
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, recs, "ok")
}

func (s *Server) handleCreateDNSRecord(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Domain string `json:"domain"`
		acme.DNSRecord
	}
	if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.Domain) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "domain and record fields required")
		return
	}
	rec, err := acme.CreateRecord(s.st, r.PathValue("id"), req.Domain, req.DNSRecord)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, rec, "ok")
}

func (s *Server) handleUpdateDNSRecord(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Domain string `json:"domain"`
		acme.DNSRecord
	}
	if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.Domain) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "domain and record fields required")
		return
	}
	if err := acme.UpdateRecord(s.st, r.PathValue("id"), req.Domain, r.PathValue("rid"), req.DNSRecord); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleDeleteDNSRecord(w http.ResponseWriter, r *http.Request) {
	dom := strings.TrimSpace(r.URL.Query().Get("domain"))
	if dom == "" {
		auth.WriteJSON(w, 400, 40001, nil, "domain is required")
		return
	}
	if err := acme.DeleteRecord(s.st, r.PathValue("id"), dom, r.PathValue("rid")); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

// ==================== BACKUPS, STORAGES & SNAPSHOTS ====================

func (s *Server) handleTestStorage(w http.ResponseWriter, r *http.Request) {
	if err := storage.TestTarget(s.st, r.PathValue("id")); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleDownloadBackup(w http.ResponseWriter, r *http.Request) {
	var sid, objPath, srcName, expectedSHA string
	var isEnc int
	if err := s.st.DB.QueryRow(`SELECT storage_id, object_path, source_name, COALESCE(sha256,''), is_encrypted FROM backup_records WHERE id=?`, r.PathValue("id")).
		Scan(&sid, &objPath, &srcName, &expectedSHA, &isEnc); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "backup not found")
		return
	}
	tmpF, err := os.CreateTemp("", "panel-dl-*")
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	tmp := tmpF.Name()
	_ = tmpF.Close()
	defer os.Remove(tmp)

	if err := storage.DownloadToFile(s.st, sid, objPath, tmp); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if expectedSHA != "" {
		if got, serr := fileSHA256Hex(tmp); serr == nil && !strings.EqualFold(got, expectedSHA) {
			auth.WriteJSON(w, 500, 50001, nil, "backup SHA-256 verification failed")
			return
		}
	}
	dlName := filepath.Base(objPath)
	if isEnc == 1 {
		plainF, perr := os.CreateTemp("", "panel-dl-dec-*")
		if perr != nil {
			auth.WriteJSON(w, 500, 50001, nil, perr.Error())
			return
		}
		plainPath := plainF.Name()
		_ = plainF.Close()
		defer os.Remove(plainPath)
		if derr := storage.DecryptFile(s.st.Vault, tmp, plainPath); derr != nil {
			auth.WriteJSON(w, 500, 50001, nil, "decrypt backup failed: "+derr.Error())
			return
		}
		tmp = plainPath
		dlName = strings.TrimSuffix(dlName, ".enc")
	}
	serveSafeAttachment(w, r, tmp, dlName)
}

func (s *Server) handleRestoreBackup(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	var req struct {
		TargetNodeID string `json:"target_node_id"`
	}
	_ = decodeBody(r, &req)
	var nodeID, cat, srcID, srcName, sid, objPath, expectedSHA string
	var isEnc int
	if err := s.st.DB.QueryRow(`SELECT node_id, category, source_id, source_name, storage_id, object_path, COALESCE(sha256,''), is_encrypted FROM backup_records WHERE id=?`, r.PathValue("id")).
		Scan(&nodeID, &cat, &srcID, &srcName, &sid, &objPath, &expectedSHA, &isEnc); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "backup not found")
		return
	}
	if nodeID == "" {
		nodeID = "local"
	}
	targetNode := strings.TrimSpace(req.TargetNodeID)
	if targetNode == "" {
		targetNode = nodeID
	}
	if p, ok := auth.GetPrincipal(r); ok && !p.AllowsNode(targetNode) {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "no permission for target node")
		return
	}
	tsk := s.taskMgr.StartAsyncStreamContext(targetNode, "backup", "恢复备份 "+srcName, func(ctx context.Context, appendLog func(string)) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		tmpF, err := os.CreateTemp("", "panel-restore-*")
		if err != nil {
			return err
		}
		tmp := tmpF.Name()
		_ = tmpF.Close()
		defer os.Remove(tmp)

		appendLog("[restore] downloading archive from storage...\n")
		if err := storage.DownloadToFile(s.st, sid, objPath, tmp); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if expectedSHA != "" {
			if got, serr := fileSHA256Hex(tmp); serr == nil && !strings.EqualFold(got, expectedSHA) {
				return fmt.Errorf("backup SHA-256 mismatch (expected=%s, got=%s)", expectedSHA, got)
			}
		}
		archivePath := tmp
		if isEnc == 1 {
			appendLog("[restore] decrypting archive...\n")
			decF, derr := os.CreateTemp("", "panel-restore-dec-*")
			if derr != nil {
				return derr
			}
			decPath := decF.Name()
			_ = decF.Close()
			defer os.Remove(decPath)
			if derr := storage.DecryptFile(s.st.Vault, tmp, decPath); derr != nil {
				return derr
			}
			archivePath = decPath
		}
		if err := ctx.Err(); err != nil {
			return err
		}

		if targetNode != "local" && cat != "panel" {
			return s.restoreRemoteBackupArchiveContext(ctx, targetNode, cat, srcID, archivePath, appendLog)
		}
		return s.restoreLocalBackupArchive(cat, srcID, archivePath, appendLog)
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) restoreLocalBackupArchive(cat, srcID, archivePath string, appendLog func(string)) error {
	if srcID != "" && (cat == "postgresql" || cat == "mysql" || cat == "mariadb" || cat == "redis" || cat == "database" || cat == "db") {
		appendLog("[restore] restoring database server " + srcID + "...\n")
		if err := s.dbm.RestoreServer(srcID, archivePath); err != nil {
			return err
		}
		appendLog("[restore] database restore completed\n")
		return nil
	}
	if cat == "website" {
		stageDir, err := os.MkdirTemp("", "panel-webrestore-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(stageDir)
		if err := s.fm.Extract(archivePath, stageDir); err != nil {
			return err
		}
		var manifest struct {
			WebsiteID string `json:"website_id"`
			VhostPath string `json:"vhost_path"`
			RootDir   string `json:"root_dir"`
		}
		if b, rerr := os.ReadFile(filepath.Join(stageDir, "manifest.json")); rerr == nil {
			_ = json.Unmarshal(b, &manifest)
		}
		if manifest.VhostPath == "" && manifest.RootDir == "" && srcID != "" {
			_ = s.st.DB.QueryRow(`SELECT root_dir, vhost_path FROM websites WHERE id=?`, srcID).Scan(&manifest.RootDir, &manifest.VhostPath)
		}
		if manifest.VhostPath != "" && fileExists(filepath.Join(stageDir, "vhost.conf")) {
			_ = copyStreamFile(filepath.Join(stageDir, "vhost.conf"), manifest.VhostPath, 0o644)
		}
		if manifest.RootDir != "" && fileExists(filepath.Join(stageDir, "site")) {
			_ = copyDirTree(filepath.Join(stageDir, "site"), manifest.RootDir)
		}
		_, _ = s.wm.Reload()
		appendLog("[restore] website restored & web engine reloaded\n")
		return nil
	}
	if cat == "docker_volume" {
		return s.restoreDockerVolumeBackup(srcID, archivePath, appendLog)
	}
	if cat == "compose" {
		return s.restoreComposeBackup(srcID, archivePath, appendLog)
	}
	if cat == "directory" || cat == "volume" {
		rawTarget := strings.TrimSpace(srcID)
		validAbs := rawTarget != "" && ((runtime.GOOS != "windows" && strings.HasPrefix(filepath.ToSlash(rawTarget), "/")) || (runtime.GOOS == "windows" && filepath.IsAbs(rawTarget)))
		if !validAbs {
			return fmt.Errorf("refusing to restore directory backup without a valid non-root target path: %q", srcID)
		}
		cleanTarget := filepath.Clean(rawTarget)
		slashTarget := filepath.ToSlash(cleanTarget)
		if slashTarget == "/" || slashTarget == "." {
			return fmt.Errorf("refusing to restore directory backup without a valid non-root target path: %q", srcID)
		}
		stageDir, err := os.MkdirTemp("", "panel-dirrestore-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(stageDir)
		if err := s.fm.Extract(archivePath, stageDir); err != nil {
			return err
		}
		entries, err := os.ReadDir(stageDir)
		if err != nil {
			return err
		}
		base := filepath.Base(cleanTarget)
		srcCopy := stageDir
		if len(entries) == 1 && entries[0].Name() == base {
			srcCopy = filepath.Join(stageDir, base)
		}
		info, serr := os.Stat(srcCopy)
		if serr != nil {
			return serr
		}
		appendLog("[restore] restoring directory backup to " + cleanTarget + "...\n")
		if !info.IsDir() {
			return copyStreamFile(srcCopy, cleanTarget, 0o644)
		}
		return copyDirTree(srcCopy, cleanTarget)
	}
	// Panel backup restore
	stageDir, err := os.MkdirTemp("", "panel-sysrestore-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stageDir)
	if err := s.fm.Extract(archivePath, stageDir); err != nil {
		return err
	}
	dbSrc := filepath.Join(stageDir, "panel.db")
	if !fileExists(dbSrc) {
		return fmt.Errorf("panel backup archive missing panel.db")
	}
	if err := s.replacePanelDataDir(stageDir, dbSrc); err != nil {
		return err
	}
	appendLog("[restore] panel database & keys restored (pre-restore backup saved); restarting...\n")
	go func() {
		time.Sleep(600 * time.Millisecond)
		s.exitFn()
	}()
	return nil
}

func (s *Server) restoreRemoteBackupArchiveContext(ctx context.Context, nodeID, cat, srcID, localArchive string, appendLog func(string)) error {
	remoteTmp := fmt.Sprintf("/tmp/panel-restore-%s.tar.gz", vault.RandomHex(6))
	f, err := os.Open(localArchive)
	if err != nil {
		return err
	}
	defer f.Close()
	appendLog("[restore] streaming archive to remote node " + nodeID + "...\n")
	if err := s.uploadStreamToRemote(ctx, nodeID, remoteTmp, f); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	payload, _ := json.Marshal(map[string]string{
		"category":     cat,
		"source_id":    srcID,
		"archive_path": remoteTmp,
	})
	resp, err := s.hub.ForwardWithOptions(ctx, nodeID, http.MethodPost, "/api/v1/backups/agent-restore",
		map[string]string{"Content-Type": "application/json"}, payload, 5*time.Minute)
	if err != nil {
		return err
	}
	if resp.Status >= 400 {
		return fmt.Errorf("remote restore failed: %s", string(resp.Body))
	}
	appendLog("[restore] remote node restore completed\n")
	return nil
}

func (s *Server) handleAgentBackupArchive(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Category   string `json:"category"`
		ServerID   string `json:"server_id"`
		WebsiteID  string `json:"website_id"`
		SourcePath string `json:"source_path"`
		VolumeName string `json:"volume_name"`
		StackName  string `json:"stack_name"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	tmpF, err := os.CreateTemp("", "panel-agent-bak-*")
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	tmp := tmpF.Name()
	_ = tmpF.Close()
	if err := s.buildLocalBackupArchive(req.ServerID, req.WebsiteID, req.SourcePath, tmp, req.VolumeName, req.StackName); err != nil {
		_ = os.Remove(tmp)
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"path": tmp}, "ok")
}

func (s *Server) handleAgentBackupRestore(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Category    string `json:"category"`
		SourceID    string `json:"source_id"`
		ArchivePath string `json:"archive_path"`
	}
	if err := decodeBody(r, &req); err != nil || req.ArchivePath == "" {
		auth.WriteJSON(w, 400, 40001, nil, "archive_path is required")
		return
	}
	defer os.Remove(req.ArchivePath)
	if err := s.restoreLocalBackupArchive(req.Category, req.SourceID, req.ArchivePath, func(string) {}); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleDeleteBackup(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	var sid, objPath string
	if err := s.st.DB.QueryRow(`SELECT storage_id, object_path FROM backup_records WHERE id=?`, r.PathValue("id")).Scan(&sid, &objPath); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "backup not found")
		return
	}
	_ = storage.DeleteObject(s.st, sid, objPath)
	_, _ = s.st.DB.Exec(`DELETE FROM backup_records WHERE id=?`, r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleListAllSnapshots(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, target_path, content, created_by, created_at FROM config_snapshots WHERE node_id='local' ORDER BY created_at DESC LIMIT 60`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	list := make([]map[string]any, 0)
	for rows.Next() {
		var id, p, c, cb string
		var ca int64
		if rows.Scan(&id, &p, &c, &cb, &ca) == nil {
			list = append(list, map[string]any{"id": id, "target_path": p, "content": c, "created_by": cb, "created_at": ca})
		}
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

