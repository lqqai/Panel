package disk

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// DiskAnalyzeItem represents one directory or large file entry in an interactive disk usage breakdown.
type DiskAnalyzeItem struct {
	Name      string  `json:"name"`
	Path      string  `json:"path"`
	IsDir     bool    `json:"is_dir"`
	SizeBytes int64   `json:"size_bytes"`
	Pct       float64 `json:"pct"`
	Items     int     `json:"items"`
}

// DiskAnalyzeResult holds a bounded ncdu/duf-style directory size breakdown.
type DiskAnalyzeResult struct {
	Path        string            `json:"path"`
	ParentPath  string            `json:"parent_path"`
	TotalBytes  int64             `json:"total_bytes"`
	Truncated   bool              `json:"truncated"`
	ScannedAt   int64             `json:"scanned_at"`
	Entries     []DiskAnalyzeItem `json:"entries"`
	Suggestions []string          `json:"suggestions"`
}

func defaultAnalyzeRoot() string {
	if runtime.GOOS == "windows" {
		if wd, err := os.Getwd(); err == nil {
			return wd
		}
		return "."
	}
	return "/var"
}

// AnalyzePath scans direct children of targetPath and estimates their sizes safely within a timeout/entry cap.
func AnalyzePath(parentCtx context.Context, targetPath string, maxEntries int) (DiskAnalyzeResult, error) {
	if strings.TrimSpace(targetPath) == "" {
		targetPath = defaultAnalyzeRoot()
	}
	clean := filepath.Clean(strings.TrimSpace(targetPath))
	if maxEntries <= 0 || maxEntries > 100 {
		maxEntries = 40
	}
	ctx, cancel := context.WithTimeout(parentCtx, 8*time.Second)
	defer cancel()

	dirEntries, err := os.ReadDir(clean)
	if err != nil {
		return DiskAnalyzeResult{}, err
	}

	const maxWalkNodes = 15000
	walked := 0
	truncated := false
	var total int64
	items := make([]DiskAnalyzeItem, 0, len(dirEntries))

	for _, de := range dirEntries {
		select {
		case <-ctx.Done():
			truncated = true
		default:
		}
		if truncated {
			break
		}
		full := filepath.Join(clean, de.Name())
		// Skip virtual pseudo-filesystems on Linux
		if runtime.GOOS == "linux" && (full == "/proc" || full == "/sys" || full == "/dev" || full == "/run") {
			continue
		}
		if de.IsDir() {
			var sz int64
			count := 0
			_ = filepath.WalkDir(full, func(_ string, d os.DirEntry, werr error) error {
				if werr != nil {
					return nil
				}
				walked++
				if walked > maxWalkNodes {
					truncated = true
					return filepath.SkipAll
				}
				if d.Type()&os.ModeSymlink != 0 {
					return nil
				}
				if !d.IsDir() {
					if fi, ierr := d.Info(); ierr == nil {
						sz += fi.Size()
						count++
					}
				}
				return nil
			})
			total += sz
			items = append(items, DiskAnalyzeItem{
				Name: de.Name(), Path: full, IsDir: true, SizeBytes: sz, Items: count,
			})
		} else if fi, ierr := de.Info(); ierr == nil {
			sz := fi.Size()
			total += sz
			items = append(items, DiskAnalyzeItem{
				Name: de.Name(), Path: full, IsDir: false, SizeBytes: sz, Items: 1,
			})
		}
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i].SizeBytes > items[j].SizeBytes
	})
	if len(items) > maxEntries {
		items = items[:maxEntries]
	}
	suggestions := []string{}
	for i := range items {
		if total > 0 {
			items[i].Pct = float64(int(float64(items[i].SizeBytes)*1000/float64(total)+0.5)) / 10
		}
		low := strings.ToLower(items[i].Name)
		if items[i].SizeBytes > 256<<20 && (low == "log" || low == "cache" || low == "tmp" || low == "docker" || low == "journal") {
			suggestions = append(suggestions, items[i].Path)
		}
	}
	parent := filepath.Dir(clean)
	if parent == clean {
		parent = ""
	}
	return DiskAnalyzeResult{
		Path:        clean,
		ParentPath:  parent,
		TotalBytes:  total,
		Truncated:   truncated,
		ScannedAt:   time.Now().Unix(),
		Entries:     items,
		Suggestions: suggestions,
	}, nil
}
