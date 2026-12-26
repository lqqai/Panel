package docker

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"panel/internal/agentcore/hostsys"
)

type ContainerFileEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	IsDir bool   `json:"is_dir"`
	Perm  string `json:"perm"`
	Size  int64  `json:"size"`
	MTime string `json:"mtime"`
}

func CleanContainerPath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		p = "/"
	}
	if strings.ContainsRune(p, 0) || strings.ContainsAny(p, "\r\n") {
		return "", errors.New("invalid container path")
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return path.Clean(p), nil
}

// ParseContainerLsOutput parses GNU or BusyBox `ls -la` output into sorted entries.
func ParseContainerLsOutput(dir, output string) []ContainerFileEntry {
	cleanDir := path.Clean(dir)
	if !strings.HasPrefix(cleanDir, "/") {
		cleanDir = "/" + cleanDir
	}
	out := make([]ContainerFileEntry, 0)
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "total ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 9 {
			continue
		}
		perm := fields[0]
		if len(perm) < 10 {
			continue
		}
		isDir := perm[0] == 'd'
		size, _ := strconv.ParseInt(fields[4], 10, 64)
		// Handle GNU --full-time (YYYY-MM-DD HH:MM:SS.nnn +0000 name) vs standard ls -la (Mon DD HH:MM name)
		nameIdx := 8
		mtime := strings.Join(fields[5:8], " ")
		if len(fields) >= 9 && strings.Count(fields[5], "-") == 2 {
			mtime = fields[5] + " " + strings.Split(fields[6], ".")[0]
			nameIdx = 8
		}
		if nameIdx >= len(fields) {
			continue
		}
		name := strings.Join(fields[nameIdx:], " ")
		if perm[0] == 'l' {
			if targetIdx := strings.Index(name, " -> "); targetIdx >= 0 {
				name = name[:targetIdx]
			}
		}
		if name == "" || name == "." || name == ".." {
			continue
		}
		full := path.Join(cleanDir, name)
		out = append(out, ContainerFileEntry{
			Name:  name,
			Path:  full,
			IsDir: isDir,
			Perm:  perm,
			Size:  size,
			MTime: mtime,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (m *Manager) ListContainerFiles(id, dir string) ([]ContainerFileEntry, error) {
	cleanID, err := ValidateContainerRef(id)
	if err != nil {
		return nil, err
	}
	cleanDir, err := CleanContainerPath(dir)
	if err != nil {
		return nil, err
	}
	if !m.Available() || runtime.GOOS != "linux" || hostsys.ForceMock {
		return []ContainerFileEntry{
			{Name: "conf.d", Path: path.Join(cleanDir, "conf.d"), IsDir: true, Perm: "drwxr-xr-x", Size: 4096, MTime: "2026-12-26 10:00"},
			{Name: "config.yml", Path: path.Join(cleanDir, "config.yml"), IsDir: false, Perm: "-rw-r--r--", Size: 256, MTime: "2026-12-26 10:00"},
		}, nil
	}
	out, err := exec.Command("docker", "exec", cleanID, "sh", "-c", `ls -la --full-time "$1" 2>/dev/null || ls -la "$1"`, "--", cleanDir).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("list container files failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	return ParseContainerLsOutput(cleanDir, string(out)), nil
}

func (m *Manager) ReadContainerFile(id, filePath string) (string, int64, bool, error) {
	cleanID, err := ValidateContainerRef(id)
	if err != nil {
		return "", 0, false, err
	}
	cleanPath, err := CleanContainerPath(filePath)
	if err != nil {
		return "", 0, false, err
	}
	if !m.Available() || runtime.GOOS != "linux" || hostsys.ForceMock {
		mock := "# mock config for " + cleanID + ":" + cleanPath + "\nlisten: 8080\n"
		return mock, int64(len(mock)), false, nil
	}
	cmd := exec.Command("docker", "cp", cleanID+":"+cleanPath, "-")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", 0, false, err
	}
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Start(); err != nil {
		return "", 0, false, err
	}
	tr := tar.NewReader(stdout)
	hdr, terr := tr.Next()
	if terr != nil {
		_ = cmd.Wait()
		if msg := strings.TrimSpace(errBuf.String()); msg != "" {
			return "", 0, false, errors.New(msg)
		}
		return "", 0, false, terr
	}
	if hdr.Typeflag == tar.TypeDir {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return "", 0, false, errors.New("path is a directory")
	}
	const maxText = 1 << 20
	data, _ := io.ReadAll(io.LimitReader(tr, maxText+1))
	_ = cmd.Wait()
	truncated := len(data) > maxText
	if truncated {
		data = data[:maxText]
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return "", hdr.Size, false, errors.New("binary file cannot be edited as text")
	}
	return string(data), hdr.Size, truncated, nil
}

func (m *Manager) DownloadContainerFile(id, filePath string, w io.Writer) (string, error) {
	cleanID, err := ValidateContainerRef(id)
	if err != nil {
		return "", err
	}
	cleanPath, err := CleanContainerPath(filePath)
	if err != nil {
		return "", err
	}
	baseName := path.Base(cleanPath)
	if !m.Available() || runtime.GOOS != "linux" || hostsys.ForceMock {
		_, err := io.WriteString(w, "mock content of "+cleanPath+"\n")
		return baseName, err
	}
	cmd := exec.Command("docker", "cp", cleanID+":"+cleanPath, "-")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Start(); err != nil {
		return "", err
	}
	tr := tar.NewReader(stdout)
	hdr, terr := tr.Next()
	if terr != nil {
		_ = cmd.Wait()
		if msg := strings.TrimSpace(errBuf.String()); msg != "" {
			return "", errors.New(msg)
		}
		return "", terr
	}
	if hdr.Typeflag == tar.TypeDir {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return "", errors.New("cannot download directory directly")
	}
	const maxDownload = 100 << 20
	if _, err := io.Copy(w, io.LimitReader(tr, maxDownload)); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return "", err
	}
	_ = cmd.Wait()
	return baseName, nil
}

func (m *Manager) WriteContainerFile(id, filePath string, data []byte) error {
	cleanID, err := ValidateContainerRef(id)
	if err != nil {
		return err
	}
	cleanPath, err := CleanContainerPath(filePath)
	if err != nil || cleanPath == "/" {
		return errors.New("invalid target file path")
	}
	if !m.Available() || runtime.GOOS != "linux" || hostsys.ForceMock {
		return nil
	}
	parentDir := path.Dir(cleanPath)
	baseName := path.Base(cleanPath)
	var tarBuf bytes.Buffer
	tw := tar.NewWriter(&tarBuf)
	if err := tw.WriteHeader(&tar.Header{
		Name: baseName,
		Mode: 0o644,
		Size: int64(len(data)),
	}); err != nil {
		return err
	}
	if _, err := tw.Write(data); err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	cmd := exec.Command("docker", "cp", "-", cleanID+":"+parentDir)
	cmd.Stdin = &tarBuf
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("docker cp write failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	return nil
}
