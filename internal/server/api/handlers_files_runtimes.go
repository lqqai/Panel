package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"panel/internal/auth"
	"panel/internal/server/tasks"
)

// ==================== CATALOG & RUNTIMES ====================

func (s *Server) handleCatalogVersions(w http.ResponseWriter, r *http.Request) {
	target := r.URL.Query().Get("target")
	refresh := r.URL.Query().Get("refresh") == "1"
	vers := s.cat.GetVersions(target, refresh)
	auth.WriteJSON(w, 200, 0, map[string]any{"target": target, "versions": vers}, "ok")
}

func (s *Server) handleRuntimeOverview(w http.ResponseWriter, r *http.Request) {
	lang := r.PathValue("lang")
	auth.WriteJSON(w, 200, 0, s.rm.Overview(lang), "ok")
}

func (s *Server) handleRuntimeInstall(w http.ResponseWriter, r *http.Request) {
	lang := r.PathValue("lang")
	var req struct {
		Version string `json:"version"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	tsk := s.taskMgr.StartAsyncStreamContext("local", "install_runtime", "安装 "+lang+" "+req.Version, func(ctx context.Context, appendLog func(string)) error {
		return s.rm.InstallStreamContext(ctx, lang, req.Version, appendLog)
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleRuntimeUse(w http.ResponseWriter, r *http.Request) {
	lang := r.PathValue("lang")
	var req struct {
		Version string `json:"version"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := s.rm.UseGlobal(lang, req.Version); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleRuntimeDelete(w http.ResponseWriter, r *http.Request) {
	_ = s.rm.Uninstall(r.PathValue("lang"), r.PathValue("version"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleRuntimeMirror(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mirror   string `json:"mirror"`
		Corepack *bool  `json:"corepack"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	_ = s.rm.SetMirror(r.PathValue("lang"), req.Mirror, req.Corepack)
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleCreateVenv(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path    string `json:"venv_path"`
		Version string `json:"version"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	vi, err := s.rm.CreateVenv(req.Path, req.Version)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, vi, "ok")
}

func (s *Server) handleDeleteVenv(w http.ResponseWriter, r *http.Request) {
	_ = s.rm.DeleteVenv(r.PathValue("id"))
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

// ==================== FILES & SNAPSHOTS ====================

func (s *Server) handleFilesList(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	if p == "" {
		if runtime.GOOS == "windows" {
			p = s.st.DataDir
		} else if st, err := os.Stat("/root"); err == nil && st.IsDir() {
			p = "/root"
		} else {
			p = "/"
		}
	}
	hidden := r.URL.Query().Get("hidden") == "1"
	items, err := s.fm.List(p, hidden)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{"path": p, "items": items}, "ok")
}

func (s *Server) handleFilesRead(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	offset, _ := strconv.ParseInt(q.Get("offset"), 10, 64)
	tailLines, _ := strconv.Atoi(q.Get("tail"))
	txt, size, truncated, err := s.fm.ReadTextRange(q.Get("path"), offset, tailLines)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]any{
		"content":   txt,
		"size":      size,
		"truncated": truncated,
	}, "ok")
}

func (s *Server) handleFilesWrite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	p, _ := auth.GetPrincipal(r)
	user := "admin"
	if p != nil {
		user = p.Username
	}
	auth.SetAuditDetail(r, map[string]any{"path": req.Path, "bytes": len(req.Content)})
	if err := s.fm.WriteText(req.Path, req.Content, user); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleFilesMkdir(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path   string `json:"path"`
		IsFile bool   `json:"is_file"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := s.fm.Mkdir(req.Path, req.IsFile); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleFilesRename(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OldPath string `json:"old_path"`
		NewPath string `json:"new_path"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := s.fm.Rename(req.OldPath, req.NewPath); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleFilesCopy(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Src     string   `json:"src"`
		Dst     string   `json:"dst"`
		Paths   []string `json:"paths"`
		DestDir string   `json:"dest_dir"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if req.Src != "" && req.Dst != "" {
		if err := s.fm.Copy(req.Src, req.Dst); err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
		auth.WriteJSON(w, 200, 0, nil, "ok")
		return
	}
	for _, src := range req.Paths {
		dst := filepath.Join(req.DestDir, filepath.Base(src))
		if err := s.fm.Copy(src, dst); err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleFilesMove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paths   []string `json:"paths"`
		DestDir string   `json:"dest_dir"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := s.fm.MoveBatch(req.Paths, req.DestDir); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleFilesChmod(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path      string `json:"path"`
		Mode      string `json:"mode"`
		Recursive bool   `json:"recursive"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := s.fm.Chmod(req.Path, req.Mode, req.Recursive); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleFilesCompress(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paths []string `json:"paths"`
		Dest  string   `json:"dest"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := s.fm.Compress(req.Paths, req.Dest); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleFilesExtract(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Archive string `json:"archive"`
		DestDir string `json:"dest_dir"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := s.fm.Extract(req.Archive, req.DestDir); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleFilesUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 512<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	dir := strings.TrimSpace(r.FormValue("dir"))
	if dir == "" {
		dir = "/"
	}
	absDir, derr := filepath.Abs(filepath.Clean(dir))
	if derr != nil {
		auth.WriteJSON(w, 400, 40001, nil, derr.Error())
		return
	}
	rel := strings.TrimSpace(r.FormValue("rel_path"))
	f, hdr, err := r.FormFile("file")
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	defer f.Close()

	var dst string
	if rel != "" {
		cleanRel := filepath.Clean(filepath.FromSlash(strings.TrimLeft(rel, "/\\")))
		if cleanRel == "." || strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
			auth.WriteJSON(w, 400, 40001, nil, "invalid rel_path")
			return
		}
		dst = filepath.Join(absDir, cleanRel)
	} else {
		dst = filepath.Join(absDir, filepath.Base(hdr.Filename))
	}
	auth.SetAuditDetail(r, map[string]any{"path": dst, "filename": hdr.Filename, "bytes": hdr.Size})
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if realBase, e1 := filepath.EvalSymlinks(absDir); e1 == nil {
		if realParent, e2 := filepath.EvalSymlinks(filepath.Dir(dst)); e2 == nil {
			rCheck, rerr := filepath.Rel(realBase, realParent)
			if rerr != nil || strings.HasPrefix(rCheck, "..") {
				auth.WriteJSON(w, 400, 40001, nil, "upload target escapes base directory via symlink")
				return
			}
		}
	}
	if linfo, lerr := os.Lstat(dst); lerr == nil && linfo.Mode()&os.ModeSymlink != 0 {
		auth.WriteJSON(w, 400, 40001, nil, "refusing to overwrite symlink")
		return
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	defer out.Close()
	if _, err := io.Copy(out, f); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"path": dst}, "ok")
}

func (s *Server) handleFilesDownload(w http.ResponseWriter, r *http.Request) {
	serveSafeAttachment(w, r, r.URL.Query().Get("path"), "")
}

func (s *Server) handleFilesDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paths     []string `json:"paths"`
		Permanent bool     `json:"permanent"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if req.Permanent && !auth.RequireConfirm(w, r) {
		return
	}
	p, _ := auth.GetPrincipal(r)
	usr := "admin"
	if p != nil {
		usr = p.Username
	}
	if err := s.fm.Delete(req.Paths, req.Permanent, usr); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleFilesSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	res, err := s.fm.SearchWithMode(q.Get("path"), q.Get("q"), q.Get("mode"))
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}

func (s *Server) handleFilesChecksum(w http.ResponseWriter, r *http.Request) {
	sum, err := s.fm.Checksum(r.URL.Query().Get("path"))
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"sha256": sum}, "ok")
}

func validateDownloadURL(rawURL string, allowGitSSH bool) error {
	raw := strings.TrimSpace(rawURL)
	if raw == "" || strings.HasPrefix(raw, "-") || strings.ContainsAny(raw, " \t\r\n") {
		return errors.New("invalid URL")
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return errors.New("invalid URL")
		}
	}
	if allowGitSSH && strings.HasPrefix(raw, "git@") && strings.Contains(raw, ":") {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return errors.New("only http:// and https:// URLs are allowed")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || host == "localhost" || host == "metadata.google.internal" || strings.HasSuffix(host, ".localhost") {
		return errors.New("disallowed target host")
	}
	checkIP := func(ip net.IP) bool {
		return ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
	}
	if ip := net.ParseIP(host); ip != nil {
		if checkIP(ip) {
			return errors.New("disallowed loopback or link-local IP")
		}
		return nil
	}
	if ips, err := net.LookupIP(host); err == nil {
		for _, ip := range ips {
			if checkIP(ip) {
				return errors.New("target resolves to disallowed local/link-local IP")
			}
		}
	}
	return nil
}

func (s *Server) handleFilesRemoteDownload(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL     string `json:"url"`
		DestDir string `json:"dest_dir"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	isGit := strings.HasSuffix(strings.ToLower(strings.TrimSpace(req.URL)), ".git")
	if err := validateDownloadURL(req.URL, isGit); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	tsk := s.taskMgr.StartAsyncStreamContext("local", "remote_download", "远程拉取 "+req.URL, func(ctx context.Context, appendLog func(string)) error {
		if isGit {
			return tasks.RunCmdStreamContext(ctx, "git", []string{"-C", req.DestDir, "clone", "--progress", "--", req.URL}, appendLog)
		}
		return tasks.RunCmdStreamContext(ctx, "curl", []string{"-fL", "-O", "--output-dir", req.DestDir, "--", req.URL}, appendLog)
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleFilesTrash(w http.ResponseWriter, r *http.Request) {
	items, _ := s.fm.ListTrash()
	auth.WriteJSON(w, 200, 0, items, "ok")
}

func (s *Server) handleFilesRestoreTrash(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Overwrite bool `json:"overwrite"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req)
	}
	if !req.Overwrite && r.URL.Query().Get("overwrite") == "true" {
		req.Overwrite = true
	}
	if err := s.fm.RestoreTrashWithOpt(r.PathValue("id"), req.Overwrite); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleFilesDeleteTrash(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	if err := s.fm.DeleteTrashItem(r.PathValue("id")); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleFilesChown(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path      string `json:"path"`
		Owner     string `json:"owner"`
		Group     string `json:"group"`
		Recursive bool   `json:"recursive"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	if err := s.fm.Chown(req.Path, req.Owner, req.Group, req.Recursive); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleFilesEmptyTrash(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	_ = s.fm.EmptyTrash()
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleTransferNodeFile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SourceNodeID string `json:"source_node_id"`
		SourcePath   string `json:"source_path"`
		TargetNodeID string `json:"target_node_id"`
		DestPath     string `json:"dest_path"`
	}
	if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.SourcePath) == "" || strings.TrimSpace(req.TargetNodeID) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "source_path and target_node_id required")
		return
	}
	srcNode := strings.TrimSpace(req.SourceNodeID)
	if srcNode == "" {
		srcNode = strings.TrimSpace(r.Header.Get("X-Node-ID"))
	}
	if srcNode == "" {
		srcNode = "local"
	}
	destPath := strings.TrimSpace(req.DestPath)
	if destPath == "" {
		destPath = req.SourcePath
	}

	if err := s.streamCopyBetweenNodes(r.Context(), srcNode, req.SourcePath, req.TargetNodeID, destPath); err != nil {
		auth.WriteJSON(w, 502, 50201, nil, "transfer failed: "+err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"dest": destPath}, "ok")
}

func (s *Server) streamCopyBetweenNodes(ctx context.Context, srcNode, srcPath, dstNode, dstPath string) error {
	var srcReader io.ReadCloser
	if srcNode == "local" {
		f, err := os.Open(srcPath)
		if err != nil {
			return err
		}
		srcReader = f
	} else {
		st, err := s.hub.OpenHTTPStream(srcNode, http.MethodGet, "/api/v1/files/download?path="+url.QueryEscape(srcPath), map[string]string{"X-Panel-Role": "admin"})
		if err != nil {
			return err
		}
		_ = st.SendEOF()
		select {
		case head, ok := <-st.Head():
			if !ok {
				_ = st.Close()
				return errors.New("source stream closed")
			}
			if head.Status >= 400 {
				_ = st.Close()
				return fmt.Errorf("source download HTTP %d", head.Status)
			}
		case <-ctx.Done():
			_ = st.Close()
			return ctx.Err()
		case <-time.After(60 * time.Second):
			_ = st.Close()
			return errors.New("source stream timeout")
		}
		pr, pw := io.Pipe()
		go func() {
			defer st.Close()
			for {
				select {
				case chunk, ok := <-st.Recv():
					if !ok {
						_ = pw.Close()
						return
					}
					if _, werr := pw.Write(chunk); werr != nil {
						_ = pw.CloseWithError(werr)
						return
					}
				case <-ctx.Done():
					_ = pw.CloseWithError(ctx.Err())
					return
				}
			}
		}()
		srcReader = pr
	}
	defer srcReader.Close()

	if dstNode == "local" {
		if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
			return err
		}
		out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		_, cerr := io.Copy(out, srcReader)
		if err := out.Close(); err != nil && cerr == nil {
			cerr = err
		}
		return cerr
	}

	return s.uploadStreamToRemote(ctx, dstNode, dstPath, srcReader)
}

func (s *Server) uploadStreamToRemote(ctx context.Context, dstNode, dstPath string, src io.Reader) error {
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		defer pw.Close()
		_ = mw.WriteField("dir", filepath.Dir(dstPath))
		_ = mw.WriteField("rel_path", filepath.Base(dstPath))
		part, err := mw.CreateFormFile("file", filepath.Base(dstPath))
		if err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		if _, err := io.Copy(part, src); err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		if err := mw.Close(); err != nil {
			_ = pw.CloseWithError(err)
		}
	}()

	st, err := s.hub.OpenHTTPStream(dstNode, http.MethodPost, "/api/v1/files/upload", map[string]string{
		"Content-Type": mw.FormDataContentType(),
		"X-Panel-Role": "admin",
	})
	if err != nil {
		_ = pr.Close()
		return err
	}
	defer st.Close()

	sendErrCh := make(chan error, 1)
	go func() {
		buf := make([]byte, 256*1024)
		for {
			n, rerr := pr.Read(buf)
			if n > 0 {
				if serr := st.Send(buf[:n]); serr != nil {
					sendErrCh <- serr
					return
				}
			}
			if rerr == io.EOF {
				sendErrCh <- st.SendEOF()
				return
			}
			if rerr != nil {
				sendErrCh <- rerr
				return
			}
		}
	}()

	select {
	case head, ok := <-st.Head():
		if !ok {
			return errors.New("destination stream closed")
		}
		if head.Status >= 400 {
			var bodyBytes []byte
			for c := range st.Recv() {
				bodyBytes = append(bodyBytes, c...)
			}
			return fmt.Errorf("destination upload HTTP %d: %s", head.Status, string(bodyBytes))
		}
		return <-sendErrCh
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(10 * time.Minute):
		return errors.New("destination upload timeout")
	}
}

func (s *Server) handleReceiveNodeFile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DestPath string `json:"dest_path"`
		Content  string `json:"content_b64"`
	}
	if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.DestPath) == "" {
		auth.WriteJSON(w, 400, 40001, nil, "dest_path is required")
		return
	}
	raw, err := base64.StdEncoding.DecodeString(req.Content)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	_ = os.MkdirAll(filepath.Dir(req.DestPath), 0o755)
	if err := os.WriteFile(req.DestPath, raw, 0o644); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

var _ = tasks.RunShellStream

func (s *Server) handleListSnapshots(w http.ResponseWriter, r *http.Request) {
	tp := r.URL.Query().Get("path")
	rows, err := s.st.DB.Query(`SELECT id, target_path, content, created_by, created_at FROM config_snapshots WHERE node_id='local' AND target_path=? ORDER BY created_at DESC LIMIT 5`, tp)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	var list []map[string]any
	for rows.Next() {
		var id, p, c, cb string
		var ca int64
		if rows.Scan(&id, &p, &c, &cb, &ca) == nil {
			list = append(list, map[string]any{"id": id, "target_path": p, "content": c, "created_by": cb, "created_at": ca})
		}
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleRollbackSnapshot(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	var tp, content string
	if err := s.st.DB.QueryRow(`SELECT target_path, content FROM config_snapshots WHERE id=?`, req.ID).Scan(&tp, &content); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "snapshot not found")
		return
	}
	if err := s.fm.WriteText(tp, content, "rollback"); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"path": tp}, "ok")
}

func parseIntDefault(s string, def int) int {
	v, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return v
}
