package api

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"

	"panel/internal/auth"
	"panel/internal/server/storage"
	"panel/internal/vault"
)

func (s *Server) handleDRGetConfig(w http.ResponseWriter, r *http.Request) {
	hasPass := strings.TrimSpace(s.st.GetSetting("dr_backup_passphrase_enc")) != ""
	keep, _ := strconv.Atoi(s.st.GetSetting("dr_backup_keep"))
	if keep <= 0 {
		keep = 7
	}
	lastRun, _ := strconv.ParseInt(s.st.GetSetting("dr_backup_last_run"), 10, 64)
	auth.WriteJSON(w, 200, 0, map[string]any{
		"enabled":         s.st.GetSetting("dr_backup_enabled") == "true",
		"storage_id":      s.st.GetSetting("dr_backup_storage_id"),
		"interval_hours":  drIntervalHours(s.st.GetSetting("dr_backup_interval_hours")),
		"keep":            keep,
		"has_passphrase":  hasPass,
		"last_run_at":     lastRun,
		"last_status":     s.st.GetSetting("dr_backup_last_status"),
		"last_object":     s.st.GetSetting("dr_backup_last_object"),
		"last_error":      s.st.GetSetting("dr_backup_last_error"),
	}, "ok")
}

func drIntervalHours(raw string) int {
	h, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || h < 1 {
		return 24
	}
	if h > 168 {
		return 168
	}
	return h
}

func (s *Server) handleDRSaveConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled       bool   `json:"enabled"`
		StorageID     string `json:"storage_id"`
		IntervalHours int    `json:"interval_hours"`
		Keep          int    `json:"keep"`
		Passphrase    string `json:"passphrase"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if req.IntervalHours < 1 {
		req.IntervalHours = 24
	}
	if req.Keep < 1 {
		req.Keep = 7
	}
	if req.Enabled && strings.TrimSpace(req.Passphrase) == "" && strings.TrimSpace(s.st.GetSetting("dr_backup_passphrase_enc")) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "启用主控云端容灾必须设置恢复口令")
		return
	}
	en := "false"
	if req.Enabled {
		en = "true"
	}
	_ = s.st.SetSetting("dr_backup_enabled", en, false)
	_ = s.st.SetSetting("dr_backup_storage_id", strings.TrimSpace(req.StorageID), false)
	_ = s.st.SetSetting("dr_backup_interval_hours", strconv.Itoa(req.IntervalHours), false)
	_ = s.st.SetSetting("dr_backup_keep", strconv.Itoa(req.Keep), false)
	if strings.TrimSpace(req.Passphrase) != "" {
		_ = s.st.SetSetting("dr_backup_passphrase_enc", strings.TrimSpace(req.Passphrase), true)
	}
	auth.WriteJSON(w, 200, 0, map[string]bool{"ok": true}, "ok")
}

// buildEncryptedDRBundle packs panel.db + master.key + TLS certs into a PNLMIG1 encrypted archive.
func (s *Server) buildEncryptedDRBundle(passphrase, outPath string) (string, error) {
	if len(passphrase) < 8 {
		return "", errors.New("passphrase must be at least 8 characters")
	}
	stageDir, err := os.MkdirTemp("", "panel-dr-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stageDir)
	dbSnap := filepath.Join(stageDir, "panel.db")
	if err := s.st.SafeBackup(dbSnap); err != nil {
		return "", err
	}
	paths := []string{dbSnap}
	if kp := vault.KeyFilePath(s.st.DataDir); fileExists(kp) {
		paths = append(paths, kp)
	}
	for _, fn := range []string{"panel-acme.crt", "panel-acme.key", "panel-tls.crt", "panel-tls.key"} {
		if fp := filepath.Join(s.st.DataDir, fn); fileExists(fp) {
			paths = append(paths, fp)
		}
	}
	plainTar := filepath.Join(stageDir, "bundle.tar.gz")
	if err := s.fm.Compress(paths, plainTar); err != nil {
		return "", err
	}
	plainBytes, err := os.ReadFile(plainTar)
	if err != nil {
		return "", err
	}
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	key := argon2.IDKey([]byte(passphrase), salt, 2, 32*1024, 2, 32)
	blk, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	_, _ = rand.Read(nonce)
	sealed := gcm.Seal(nil, nonce, plainBytes, nil)

	out, err := os.OpenFile(outPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := out.Write([]byte("PNLMIG1")); err != nil {
		_ = out.Close()
		return "", err
	}
	if _, err := out.Write(salt); err != nil {
		_ = out.Close()
		return "", err
	}
	if _, err := out.Write(nonce); err != nil {
		_ = out.Close()
		return "", err
	}
	if _, err := out.Write(sealed); err != nil {
		_ = out.Close()
		return "", err
	}
	if err := out.Close(); err != nil {
		return "", err
	}
	return fileSHA256Hex(outPath)
}

func (s *Server) runMasterDRBackup() (map[string]any, error) {
	pass := s.st.GetSetting("dr_backup_passphrase_enc")
	if len(pass) < 8 {
		return nil, errors.New("未配置有效的 DR 恢复口令（至少 8 位）")
	}
	storageID := strings.TrimSpace(s.st.GetSetting("dr_backup_storage_id"))
	keep, _ := strconv.Atoi(s.st.GetSetting("dr_backup_keep"))
	if keep <= 0 {
		keep = 7
	}
	now := time.Now()
	objName := fmt.Sprintf("panel-dr-%s.pmig", now.UTC().Format("20060102-150405"))
	tmpDir := filepath.Join(s.st.DataDir, "backups")
	_ = os.MkdirAll(tmpDir, 0o700)
	localPath := filepath.Join(tmpDir, objName)

	sum, err := s.buildEncryptedDRBundle(pass, localPath)
	if err != nil {
		_ = s.st.SetSetting("dr_backup_last_status", "failed", false)
		_ = s.st.SetSetting("dr_backup_last_error", err.Error(), false)
		return nil, err
	}
	var sz int64
	if fi, serr := os.Stat(localPath); serr == nil {
		sz = fi.Size()
	}
	resolvedID, remoteObj, uerr := storage.Upload(s.st, storageID, localPath, objName)
	if uerr != nil {
		_ = os.Remove(localPath)
		_ = s.st.SetSetting("dr_backup_last_status", "failed", false)
		_ = s.st.SetSetting("dr_backup_last_error", uerr.Error(), false)
		return nil, uerr
	}
	// Upload pointer JSON for install.sh --restore-from-s3 discovery
	ptr := map[string]any{
		"object_name": objName,
		"remote_path": remoteObj,
		"sha256":      sum,
		"size_bytes":  sz,
		"created_at":  now.Unix(),
	}
	ptrPath := filepath.Join(tmpDir, "panel-dr-latest.json")
	if b, merr := json.MarshalIndent(ptr, "", "  "); merr == nil && os.WriteFile(ptrPath, b, 0o600) == nil {
		_, _, _ = storage.Upload(s.st, resolvedID, ptrPath, "panel-dr-latest.json")
		_ = os.Remove(ptrPath)
	}
	if filepath.Clean(remoteObj) != filepath.Clean(localPath) {
		_ = os.Remove(localPath)
	}
	_, _ = s.st.DB.Exec(`INSERT INTO backup_records(id, node_id, category, source_id, source_name, storage_id, object_path, size_bytes, sha256, is_encrypted, status, error_msg, started_at, finished_at, created_at)
		VALUES (?, 'local', 'dr', 'master-dr', ?, ?, ?, ?, ?, 1, 'success', '', ?, ?, ?)`,
		newID("bak"), objName, resolvedID, remoteObj, sz, sum, now.Unix(), now.Unix(), now.Unix())
	storage.EnforceRetention(s.st, "local", "dr", "master-dr", keep)
	_ = s.st.SetSetting("dr_backup_last_run", strconv.FormatInt(now.Unix(), 10), false)
	_ = s.st.SetSetting("dr_backup_last_status", "ok", false)
	_ = s.st.SetSetting("dr_backup_last_object", remoteObj, false)
	_ = s.st.SetSetting("dr_backup_last_error", "", false)
	return ptr, nil
}

func (s *Server) handleDRRun(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	ptr, err := s.runMasterDRBackup()
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "operation", "local", "backups", "dr_backup_run", fmt.Sprint(ptr["object_name"]), s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "ok")
	auth.WriteJSON(w, 200, 0, ptr, "ok")
}

func (s *Server) handleDRHistory(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, source_name, storage_id, object_path, size_bytes, COALESCE(sha256,''), status, COALESCE(error_msg,''), created_at FROM backup_records WHERE category='dr' ORDER BY created_at DESC LIMIT 30`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id, name, sid, obj, sha, st, emsg string
		var sz, ca int64
		if rows.Scan(&id, &name, &sid, &obj, &sz, &sha, &st, &emsg, &ca) == nil {
			out = append(out, map[string]any{
				"id": id, "source_name": name, "storage_id": sid, "object_path": obj,
				"size_bytes": sz, "sha256": sha, "status": st, "error_msg": emsg, "created_at": ca,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, out, "ok")
}

func (s *Server) startMasterDRScheduler() {
	if s.isAgentMode {
		return
	}
	s.safeTicker("master_dr", 15*time.Minute, func() {
		if s.st.GetSetting("dr_backup_enabled") != "true" {
			return
		}
		hours := drIntervalHours(s.st.GetSetting("dr_backup_interval_hours"))
		lastRun, _ := strconv.ParseInt(s.st.GetSetting("dr_backup_last_run"), 10, 64)
		if lastRun > 0 && time.Now().Unix()-lastRun < int64(hours*3600) {
			return
		}
		if _, err := s.runMasterDRBackup(); err != nil {
			s.st.RecordAlertEvent("local", "backup", "critical", "[Panel Alert] 主控云端 DR 灾备失败", err.Error())
		}
	})
}

// DecryptDRBundle decrypts a PNLMIG1 disaster recovery file into dstTarGz (used by panel restore-dr CLI).
func DecryptDRBundle(srcPath, passphrase, dstTarGz string) error {
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer f.Close()
	raw, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	const magic = "PNLMIG1"
	if len(raw) < len(magic)+16+12+16 || string(raw[:len(magic)]) != magic {
		return errors.New("invalid DR bundle header (expected PNLMIG1)")
	}
	offset := len(magic)
	salt := raw[offset : offset+16]
	offset += 16
	nonce := raw[offset : offset+12]
	offset += 12
	sealed := raw[offset:]
	key := argon2.IDKey([]byte(passphrase), salt, 2, 32*1024, 2, 32)
	blk, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return err
	}
	plain, err := gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		return errors.New("decrypt DR bundle failed (wrong passphrase or corrupted archive)")
	}
	return os.WriteFile(dstTarGz, plain, 0o600)
}
