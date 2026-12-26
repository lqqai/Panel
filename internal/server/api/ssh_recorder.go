package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"panel/internal/auth"
)

const maxSSHRecordingBytes = 10 << 20

type sshRecorder struct {
	mu        sync.Mutex
	srv       *Server
	id        string
	nodeID    string
	username  string
	target    string
	clientIP  string
	cols      int
	rows      int
	filePath  string
	file      *os.File
	startedAt time.Time
	size      int64
	cmdBuf    strings.Builder
	cmds      strings.Builder
	closed    bool
}

func (s *Server) newSSHRecorder(nodeID, username, target, clientIP string) *sshRecorder {
	if s.st == nil || strings.EqualFold(strings.TrimSpace(s.st.GetSetting("ssh_record_enabled")), "false") {
		return nil
	}
	dir := filepath.Join(s.st.DataDir, "ssh_recordings")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil
	}
	id := newID("srec")
	fp := filepath.Join(dir, id+".cast")
	f, err := os.OpenFile(fp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return nil
	}
	now := time.Now()
	hdr, _ := json.Marshal(map[string]any{
		"version":   2,
		"width":     80,
		"height":    24,
		"timestamp": now.Unix(),
		"title":     target,
	})
	hdr = append(hdr, '\n')
	n, _ := f.Write(hdr)
	return &sshRecorder{
		srv:       s,
		id:        id,
		nodeID:    nodeID,
		username:  username,
		target:    target,
		clientIP:  clientIP,
		cols:      80,
		rows:      24,
		filePath:  fp,
		file:      f,
		startedAt: now,
		size:      int64(n),
	}
}

func (r *sshRecorder) RecordOutput(p []byte) {
	if r == nil || len(p) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.file == nil || r.size >= maxSSHRecordingBytes {
		return
	}
	dt := time.Since(r.startedAt).Seconds()
	ev, err := json.Marshal([]any{dt, "o", string(p)})
	if err != nil {
		return
	}
	ev = append(ev, '\n')
	n, _ := r.file.Write(ev)
	r.size += int64(n)
}

func (r *sshRecorder) RecordInput(p []byte) {
	if r == nil || len(p) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.cmds.Len() >= 8192 {
		return
	}
	for _, b := range p {
		switch {
		case b == '\r' || b == '\n':
			line := strings.TrimSpace(r.cmdBuf.String())
			r.cmdBuf.Reset()
			if line != "" && r.cmds.Len()+len(line)+1 <= 8192 {
				r.cmds.WriteString(line)
				r.cmds.WriteByte('\n')
			}
		case b == 0x7f || b == '\b':
			if s := r.cmdBuf.String(); len(s) > 0 {
				r.cmdBuf.Reset()
				r.cmdBuf.WriteString(s[:len(s)-1])
			}
		case b >= 0x20 && b < 0x7f:
			if r.cmdBuf.Len() < 512 {
				r.cmdBuf.WriteByte(b)
			}
		}
	}
}

func (r *sshRecorder) RecordResize(cols, rows int) {
	if r == nil || cols <= 0 || rows <= 0 {
		return
	}
	r.mu.Lock()
	if r.size < 512 {
		r.cols = cols
		r.rows = rows
	}
	r.mu.Unlock()
}

func (r *sshRecorder) Close() {
	if r == nil {
		return
	}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	if r.file != nil {
		_ = r.file.Close()
		r.file = nil
	}
	ended := time.Now()
	durMs := ended.Sub(r.startedAt).Milliseconds()
	cmds := strings.TrimSpace(r.cmds.String())
	if last := strings.TrimSpace(r.cmdBuf.String()); last != "" && len(cmds)+len(last)+1 <= 8192 {
		if cmds != "" {
			cmds += "\n"
		}
		cmds += last
	}
	nodeID := r.nodeID
	if nodeID == "" {
		nodeID = "local"
	}
	r.mu.Unlock()

	_, _ = r.srv.st.DB.Exec(`INSERT INTO ssh_recordings(id, node_id, username, target, client_ip, cols, rows, duration_ms, size_bytes, commands_txt, file_path, started_at, ended_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.id, nodeID, r.username, r.target, r.clientIP, r.cols, r.rows, durMs, r.size, cmds, r.filePath, r.startedAt.Unix(), ended.Unix())
}

func (s *Server) handleListSSHRecordings(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	args := []any{}
	sqlStr := `SELECT id, node_id, username, target, client_ip, cols, rows, duration_ms, size_bytes, commands_txt, started_at, ended_at FROM ssh_recordings`
	if q != "" {
		sqlStr += ` WHERE target LIKE ? OR username LIKE ? OR commands_txt LIKE ? OR client_ip LIKE ?`
		like := "%" + q + "%"
		args = append(args, like, like, like, like)
	}
	sqlStr += ` ORDER BY started_at DESC LIMIT 100`
	rows, err := s.st.DB.Query(sqlStr, args...)
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	defer rows.Close()
	list := make([]map[string]any, 0)
	for rows.Next() {
		var id, nodeID, uname, target, ip, cmds string
		var cols, rowsN int
		var durMs, sz, stAt, endAt int64
		if rows.Scan(&id, &nodeID, &uname, &target, &ip, &cols, &rowsN, &durMs, &sz, &cmds, &stAt, &endAt) == nil {
			list = append(list, map[string]any{
				"id": id, "node_id": nodeID, "username": uname, "target": target,
				"client_ip": ip, "cols": cols, "rows": rowsN, "duration_ms": durMs,
				"size_bytes": sz, "commands_txt": cmds, "started_at": stAt, "ended_at": endAt,
			})
		}
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleGetSSHRecording(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var fp, target, uname string
	var cols, rowsN int
	var durMs, sz, stAt int64
	if err := s.st.DB.QueryRow(`SELECT file_path, target, username, cols, rows, duration_ms, size_bytes, started_at FROM ssh_recordings WHERE id=?`, id).
		Scan(&fp, &target, &uname, &cols, &rowsN, &durMs, &sz, &stAt); err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "recording not found")
		return
	}
	if r.URL.Query().Get("download") == "1" {
		f, err := os.Open(fp)
		if err != nil {
			auth.WriteJSON(w, 404, 40404, nil, "recording file missing")
			return
		}
		defer f.Close()
		w.Header().Set("Content-Type", "application/x-asciicast")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.cast"`, id))
		_, _ = io.Copy(w, f)
		return
	}
	data, err := os.ReadFile(fp)
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, "recording file missing")
		return
	}
	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	var events []any
	for i := 1; i < len(lines); i++ {
		var ev []any
		if json.Unmarshal(lines[i], &ev) == nil && len(ev) >= 3 {
			events = append(events, ev)
		}
	}
	if events == nil {
		events = []any{}
	}
	auth.WriteJSON(w, 200, 0, map[string]any{
		"id": id, "target": target, "username": uname, "cols": cols, "rows": rowsN,
		"duration_ms": durMs, "size_bytes": sz, "started_at": stAt, "events": events,
	}, "ok")
}

func (s *Server) handleDeleteSSHRecording(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var fp string
	_ = s.st.DB.QueryRow(`SELECT file_path FROM ssh_recordings WHERE id=?`, id).Scan(&fp)
	if _, err := s.st.DB.Exec(`DELETE FROM ssh_recordings WHERE id=?`, id); err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	if fp != "" {
		_ = os.Remove(fp)
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}
