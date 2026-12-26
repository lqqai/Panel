package api

import (
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"panel/internal/auth"
	"panel/internal/server/nodehub"
	"panel/internal/store"
	"panel/internal/vault"
)

type fileShareRow struct {
	ID            string `json:"id"`
	Token         string `json:"token"`
	NodeID        string `json:"node_id"`
	FilePath      string `json:"file_path"`
	FileName      string `json:"file_name"`
	SizeBytes     int64  `json:"size_bytes"`
	HasPassword   bool   `json:"has_password"`
	MaxDownloads  int    `json:"max_downloads"`
	DownloadCount int    `json:"download_count"`
	ExpiresAt     int64  `json:"expires_at"`
	CreatedBy     string `json:"created_by"`
	CreatedAt     int64  `json:"created_at"`
	ShareURL      string `json:"share_url"`
}

func (s *Server) handleListFileShares(w http.ResponseWriter, r *http.Request) {
	rows, err := s.st.DB.Query(`SELECT id, token, node_id, file_path, file_name, size_bytes, password_hash, max_downloads, download_count, expires_at, created_by, created_at FROM file_shares ORDER BY created_at DESC LIMIT 200`)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	list := make([]fileShareRow, 0)
	for rows.Next() {
		var item fileShareRow
		var pwHash string
		if rows.Scan(&item.ID, &item.Token, &item.NodeID, &item.FilePath, &item.FileName, &item.SizeBytes, &pwHash, &item.MaxDownloads, &item.DownloadCount, &item.ExpiresAt, &item.CreatedBy, &item.CreatedAt) == nil {
			item.HasPassword = pwHash != ""
			item.ShareURL = "/share/" + item.Token
			list = append(list, item)
		}
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleCreateFileShare(w http.ResponseWriter, r *http.Request) {
	var req struct {
		NodeID       string `json:"node_id"`
		Path         string `json:"path"`
		Password     string `json:"password"`
		ExpiresHours int    `json:"expires_hours"`
		MaxDownloads int    `json:"max_downloads"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	filePath := strings.TrimSpace(req.Path)
	if filePath == "" {
		auth.WriteJSON(w, 400, 40001, nil, "path is required")
		return
	}
	nodeID := strings.TrimSpace(req.NodeID)
	if nodeID == "" {
		nodeID = strings.TrimSpace(r.Header.Get("X-Node-ID"))
	}
	if nodeID == "" {
		nodeID = "local"
	}
	if p, ok := auth.GetPrincipal(r); ok && !p.AllowsNode(nodeID) {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "node not authorized")
		return
	}
	var sizeBytes int64
	if nodeID == "local" {
		fi, err := os.Stat(filePath)
		if err != nil {
			auth.WriteJSON(w, 400, 40001, nil, "file not found: "+err.Error())
			return
		}
		if fi.IsDir() {
			auth.WriteJSON(w, 400, 40001, nil, "only regular files can be shared directly (compress directories first)")
			return
		}
		sizeBytes = fi.Size()
	}
	if req.MaxDownloads < 0 {
		req.MaxDownloads = 0
	}
	now := time.Now().Unix()
	var expiresAt int64
	if req.ExpiresHours > 0 {
		expiresAt = now + int64(req.ExpiresHours)*3600
	}
	pwHash := ""
	if strings.TrimSpace(req.Password) != "" {
		pwHash = store.HashPassword(strings.TrimSpace(req.Password))
	}
	id := newID("fsh")
	tok := vault.RandomHex(12)
	fileName := filepath.Base(filePath)
	_, uname := s.actor(r)
	if _, err := s.st.DB.Exec(`INSERT INTO file_shares(id, token, node_id, file_path, file_name, size_bytes, password_hash, max_downloads, download_count, expires_at, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?)`,
		id, tok, nodeID, filePath, fileName, sizeBytes, pwHash, req.MaxDownloads, expiresAt, uname, now); err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	uid, _ := s.actor(r)
	s.st.WriteAudit(uid, uname, "operation", nodeID, "files", "file_share_create", filePath, s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, fmt.Sprintf("exp=%dh max=%d", req.ExpiresHours, req.MaxDownloads))
	auth.WriteJSON(w, 200, 0, fileShareRow{
		ID: id, Token: tok, NodeID: nodeID, FilePath: filePath, FileName: fileName,
		SizeBytes: sizeBytes, HasPassword: pwHash != "", MaxDownloads: req.MaxDownloads,
		ExpiresAt: expiresAt, CreatedBy: uname, CreatedAt: now, ShareURL: "/share/" + tok,
	}, "ok")
}

func (s *Server) handleDeleteFileShare(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	res, err := s.st.DB.Exec(`DELETE FROM file_shares WHERE id=?`, id)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	if aff, _ := res.RowsAffected(); aff == 0 {
		auth.WriteJSON(w, 404, 40404, nil, "share not found")
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) loadPublicShare(token string) (fileShareRow, string, int, string) {
	var item fileShareRow
	var pwHash string
	err := s.st.DB.QueryRow(`SELECT id, token, node_id, file_path, file_name, size_bytes, password_hash, max_downloads, download_count, expires_at, created_at FROM file_shares WHERE token=?`, strings.TrimSpace(token)).
		Scan(&item.ID, &item.Token, &item.NodeID, &item.FilePath, &item.FileName, &item.SizeBytes, &pwHash, &item.MaxDownloads, &item.DownloadCount, &item.ExpiresAt, &item.CreatedAt)
	if err != nil {
		return item, "", http.StatusNotFound, "分享链接不存在或已被撤销"
	}
	if item.ExpiresAt > 0 && time.Now().Unix() > item.ExpiresAt {
		return item, pwHash, http.StatusGone, "分享链接已过期"
	}
	if item.MaxDownloads > 0 && item.DownloadCount >= item.MaxDownloads {
		return item, pwHash, http.StatusGone, "分享链接下载次数已达上限"
	}
	item.HasPassword = pwHash != ""
	return item, pwHash, http.StatusOK, ""
}

func (s *Server) handlePublicShareInfo(w http.ResponseWriter, r *http.Request) {
	item, _, code, msg := s.loadPublicShare(r.PathValue("token"))
	if code != http.StatusOK {
		auth.WriteJSON(w, code, code*100+1, nil, msg)
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{
		"file_name":      item.FileName,
		"size_bytes":     item.SizeBytes,
		"has_password":   item.HasPassword,
		"max_downloads":  item.MaxDownloads,
		"download_count": item.DownloadCount,
		"expires_at":     item.ExpiresAt,
	}, "ok")
}

func (s *Server) handlePublicShareDownload(w http.ResponseWriter, r *http.Request) {
	item, pwHash, code, msg := s.loadPublicShare(r.PathValue("token"))
	if code != http.StatusOK {
		auth.WriteJSON(w, code, code*100+1, nil, msg)
		return
	}
	if pwHash != "" {
		pw := strings.TrimSpace(r.Header.Get("X-Share-Password"))
		if pw == "" {
			pw = strings.TrimSpace(r.URL.Query().Get("password"))
		}
		if pw == "" && r.Method == http.MethodPost {
			ct := strings.ToLower(r.Header.Get("Content-Type"))
			if strings.Contains(ct, "application/json") {
				var body struct {
					Password string `json:"password"`
				}
				_ = decodeBody(r, &body)
				pw = strings.TrimSpace(body.Password)
			} else {
				_ = r.ParseForm()
				pw = strings.TrimSpace(r.FormValue("password"))
			}
		}
		if !store.VerifyPassword(pw, pwHash) {
			auth.WriteJSON(w, http.StatusForbidden, 40301, nil, "提取码错误")
			return
		}
	}

	res, err := s.st.DB.Exec(`UPDATE file_shares SET download_count = download_count + 1 WHERE id=? AND (max_downloads=0 OR download_count < max_downloads)`, item.ID)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	if aff, _ := res.RowsAffected(); aff == 0 {
		auth.WriteJSON(w, http.StatusGone, 41001, nil, "分享链接下载次数已达上限")
		return
	}

	safeName := strings.NewReplacer(`"`, "_", "\r", "", "\n", "").Replace(item.FileName)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeName))
	w.Header().Set("X-Content-Type-Options", "nosniff")

	if item.NodeID == "local" {
		f, err := os.Open(item.FilePath)
		if err != nil {
			auth.WriteJSON(w, 404, 40404, nil, "file missing on host")
			return
		}
		defer f.Close()
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = io.Copy(w, f)
		return
	}

	st, err := s.hub.OpenHTTPStream(item.NodeID, http.MethodGet, "/api/v1/files/download?path="+url.QueryEscape(item.FilePath), map[string]string{"X-Panel-Role": "admin"})
	if err != nil {
		auth.WriteJSON(w, http.StatusBadGateway, 50201, nil, "node offline: "+err.Error())
		return
	}
	defer st.Close()
	_ = st.SendEOF()
	var head nodehub.RPCResponse
	select {
	case h, ok := <-st.Head():
		if !ok {
			auth.WriteJSON(w, http.StatusBadGateway, 50201, nil, "agent stream closed")
			return
		}
		head = h
	case <-r.Context().Done():
		return
	case <-time.After(60 * time.Second):
		auth.WriteJSON(w, http.StatusGatewayTimeout, 50401, nil, "stream timeout")
		return
	}
	if head.Status >= 400 {
		auth.WriteJSON(w, head.Status, head.Status*100+1, nil, "remote file unavailable")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	for {
		select {
		case chunk, ok := <-st.Recv():
			if !ok {
				return
			}
			if _, werr := w.Write(chunk); werr != nil {
				return
			}
		case <-r.Context().Done():
			return
		}
	}
}

func (s *Server) handlePublicShareHTML(w http.ResponseWriter, r *http.Request) {
	item, _, code, msg := s.loadPublicShare(r.PathValue("token"))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if code != http.StatusOK {
		w.WriteHeader(code)
		fmt.Fprintf(w, `<!doctype html><html lang="zh"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Panel 分享</title><style>body{font-family:system-ui,-apple-system,sans-serif;background:#f4f4f5;color:#18181b;display:flex;align-items:center;justify-content:center;min-height:100vh;margin:0;padding:16px}.card{background:#fff;border:1px solid #e4e4e7;border-radius:16px;padding:28px;max-width:400px;width:100%%;text-align:center}</style></head><body><div class="card"><h2 style="margin:0 0 8px">无法访问</h2><p style="color:#71717a;font-size:14px;margin:0">%s</p></div></body></html>`, html.EscapeString(msg))
		return
	}
	expStr := "永不过期"
	if item.ExpiresAt > 0 {
		expStr = time.Unix(item.ExpiresAt, 0).Format("2006-01-02 15:04")
	}
	remStr := "不限"
	if item.MaxDownloads > 0 {
		rem := item.MaxDownloads - item.DownloadCount
		if rem < 0 {
			rem = 0
		}
		remStr = fmt.Sprintf("%d / %d", rem, item.MaxDownloads)
	}
	dlAction := fmt.Sprintf("/api/v1/public/share/%s/download", url.PathEscape(item.Token))
	formHTML := fmt.Sprintf(`<a href="%s" style="display:block;background:#18181b;color:#fff;text-decoration:none;border-radius:10px;padding:11px 16px;font-size:14px;font-weight:500">立即下载</a>`, dlAction)
	if item.HasPassword {
		formHTML = fmt.Sprintf(`<form method="POST" action="%s" style="display:flex;flex-direction:column;gap:10px"><input name="password" type="password" placeholder="请输入提取码" required style="height:40px;border:1px solid #d4d4d8;border-radius:10px;padding:0 12px;font-size:14px"><button type="submit" style="background:#18181b;color:#fff;border:0;border-radius:10px;padding:11px 16px;font-size:14px;font-weight:500;cursor:pointer">验证并下载</button></form>`, dlAction)
	}
	fmt.Fprintf(w, `<!doctype html><html lang="zh"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s · Panel 分享</title><style>body{font-family:system-ui,-apple-system,sans-serif;background:#f4f4f5;color:#18181b;display:flex;align-items:center;justify-content:center;min-height:100vh;margin:0;padding:16px}.card{background:#fff;border:1px solid #e4e4e7;border-radius:16px;padding:28px;max-width:420px;width:100%%}.meta{background:#f4f4f5;border-radius:10px;padding:12px;font-size:12.5px;color:#52525b;margin:16px 0;line-height:1.7;font-family:ui-monospace,monospace}</style></head><body><div class="card"><div style="font-size:12px;color:#71717a;margin-bottom:6px">PANEL 文件分享</div><h2 style="margin:0;font-size:18px;word-break:break-all">%s</h2><div class="meta">大小: %d bytes<br>剩余下载: %s<br>过期时间: %s</div>%s</div></body></html>`,
		html.EscapeString(item.FileName), html.EscapeString(item.FileName), item.SizeBytes, remStr, expStr, formHTML)
}
