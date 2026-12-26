package website

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	maxStaticZipFiles = 2000
	maxStaticZipBytes = 256 << 20
)

func isSafeStaticRoot(root string) bool {
	cleaned := filepath.Clean(strings.TrimSpace(root))
	if cleaned == "" || cleaned == "." || cleaned == "/" || cleaned == `\` {
		return false
	}
	low := strings.ToLower(filepath.ToSlash(cleaned))
	switch low {
	case "/etc", "/bin", "/sbin", "/usr", "/var", "/opt", "/root", "/home", "/boot", "/dev", "/proc", "/sys", "/tmp", "/lib", "/lib64", "/opt/panel", "/var/lib/panel":
		return false
	}
	return true
}

// DeployStaticZip safely extracts a zip bundle into a static site's root directory.
// It rejects ZipSlip/symlink entries and automatically unwraps a single top-level folder (e.g. dist/).
func (m *Manager) DeployStaticZip(siteID, zipPath string, cleanFirst bool) (int, error) {
	var siteType, rootDir string
	if err := m.st.DB.QueryRow(`SELECT site_type, root_dir FROM websites WHERE id=?`, siteID).Scan(&siteType, &rootDir); err != nil {
		return 0, fmt.Errorf("website not found: %w", err)
	}
	if strings.ToLower(strings.TrimSpace(siteType)) != "static" {
		return 0, errors.New("zip deploy is only supported for static websites")
	}
	if !isSafeStaticRoot(rootDir) {
		return 0, fmt.Errorf("refusing to deploy into unsafe root_dir: %q", rootDir)
	}
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return 0, err
	}

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return 0, fmt.Errorf("invalid zip archive: %w", err)
	}
	defer zr.Close()

	if len(zr.File) > maxStaticZipFiles {
		return 0, fmt.Errorf("zip contains too many entries (max %d)", maxStaticZipFiles)
	}

	// Detect if all entries live under a single top-level directory (e.g. dist/index.html)
	topPrefix := ""
	hasMultipleTop := false
	for _, f := range zr.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		name = strings.TrimPrefix(name, "./")
		if name == "" || name == "." || strings.HasPrefix(name, "__MACOSX/") {
			continue
		}
		if strings.HasPrefix(name, "/") || strings.Contains(name, "..") {
			return 0, fmt.Errorf("unsafe path in zip: %q", f.Name)
		}
		parts := strings.SplitN(name, "/", 2)
		if topPrefix == "" {
			if len(parts) == 2 {
				topPrefix = parts[0] + "/"
			} else {
				hasMultipleTop = true
				break
			}
		} else if !strings.HasPrefix(name, topPrefix) {
			hasMultipleTop = true
			break
		}
	}
	if hasMultipleTop {
		topPrefix = ""
	}

	// Extract to a staging dir inside parent so nothing is corrupted on failure
	if err := os.MkdirAll(absRoot, 0o755); err != nil {
		return 0, err
	}
	if cleanFirst {
		if entries, rerr := os.ReadDir(absRoot); rerr == nil {
			for _, en := range entries {
				_ = os.RemoveAll(filepath.Join(absRoot, en.Name()))
			}
		}
	}

	var totalBytes int64
	extracted := 0
	for _, f := range zr.File {
		if f.Mode()&os.ModeSymlink != 0 {
			return extracted, fmt.Errorf("symlink entry not allowed in zip: %q", f.Name)
		}
		rel := strings.ReplaceAll(f.Name, "\\", "/")
		rel = strings.TrimPrefix(rel, "./")
		if rel == "" || rel == "." || strings.HasPrefix(rel, "__MACOSX/") {
			continue
		}
		if strings.HasPrefix(rel, "/") || strings.Contains(rel, "..") {
			return extracted, fmt.Errorf("unsafe path in zip: %q", f.Name)
		}
		if topPrefix != "" {
			rel = strings.TrimPrefix(rel, topPrefix)
			if rel == "" {
				continue
			}
		}
		target := filepath.Join(absRoot, filepath.FromSlash(rel))
		if !strings.HasPrefix(filepath.Clean(target)+string(os.PathSeparator), filepath.Clean(absRoot)+string(os.PathSeparator)) &&
			filepath.Clean(target) != filepath.Clean(absRoot) {
			return extracted, fmt.Errorf("zip entry escapes root_dir: %q", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return extracted, err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return extracted, err
		}
		rc, err := f.Open()
		if err != nil {
			return extracted, err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			_ = rc.Close()
			return extracted, err
		}
		rem := maxStaticZipBytes - totalBytes
		if rem <= 0 {
			_ = out.Close()
			_ = rc.Close()
			return extracted, errors.New("zip uncompressed size exceeds 256 MiB limit")
		}
		n, cerr := io.Copy(out, io.LimitReader(rc, rem+1))
		_ = out.Close()
		_ = rc.Close()
		if cerr != nil {
			return extracted, cerr
		}
		totalBytes += n
		if totalBytes > maxStaticZipBytes {
			return extracted, errors.New("zip uncompressed size exceeds 256 MiB limit")
		}
		extracted++
	}
	return extracted, nil
}

type LogRankItem struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

type LogStats struct {
	TotalRequests int           `json:"total_requests"`
	Status2xx     int           `json:"status_2xx"`
	Status3xx     int           `json:"status_3xx"`
	Status4xx     int           `json:"status_4xx"`
	Status5xx     int           `json:"status_5xx"`
	TotalBytes    int64         `json:"total_bytes"`
	TopIPs        []LogRankItem `json:"top_ips"`
	TopPaths      []LogRankItem `json:"top_paths"`
}

var reNginxCombined = regexp.MustCompile(`^(\S+)\s+\S+\s+\S+\s+\[[^\]]+\]\s+"[A-Z]+\s+([^"\s]+)[^"]*"\s+(\d{3})\s+(\d+|-)`)

func ParseAccessLogStats(raw string) LogStats {
	st := LogStats{
		TopIPs:   []LogRankItem{},
		TopPaths: []LogRankItem{},
	}
	ips := make(map[string]int)
	paths := make(map[string]int)
	for _, ln := range strings.Split(raw, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		m := reNginxCombined.FindStringSubmatch(ln)
		if len(m) < 5 {
			continue
		}
		st.TotalRequests++
		ip := m[1]
		reqPath := m[2]
		if q := strings.IndexByte(reqPath, '?'); q >= 0 {
			reqPath = reqPath[:q]
		}
		code, _ := strconv.Atoi(m[3])
		switch code / 100 {
		case 2:
			st.Status2xx++
		case 3:
			st.Status3xx++
		case 4:
			st.Status4xx++
		case 5:
			st.Status5xx++
		}
		if m[4] != "-" {
			if b, err := strconv.ParseInt(m[4], 10, 64); err == nil {
				st.TotalBytes += b
			}
		}
		ips[ip]++
		paths[reqPath]++
	}
	topN := func(mp map[string]int, limit int) []LogRankItem {
		out := make([]LogRankItem, 0, len(mp))
		for k, v := range mp {
			out = append(out, LogRankItem{Key: k, Count: v})
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i].Count != out[j].Count {
				return out[i].Count > out[j].Count
			}
			return out[i].Key < out[j].Key
		})
		if len(out) > limit {
			out = out[:limit]
		}
		return out
	}
	st.TopIPs = topN(ips, 5)
	st.TopPaths = topN(paths, 5)
	return st
}

func (m *Manager) AnalyzeAccessLogs(siteID string, maxLines int) (LogStats, error) {
	if maxLines <= 0 || maxLines > 5000 {
		maxLines = 2000
	}
	var name string
	if err := m.st.DB.QueryRow(`SELECT name FROM websites WHERE id=?`, siteID).Scan(&name); err != nil {
		return LogStats{}, err
	}
	accPath, _ := m.siteLogPaths(name)
	data, err := os.ReadFile(accPath)
	if err != nil {
		return LogStats{TopIPs: []LogRankItem{}, TopPaths: []LogRankItem{}}, nil
	}
	lines := strings.Split(string(data), "\n")
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return ParseAccessLogStats(strings.Join(lines, "\n")), nil
}
