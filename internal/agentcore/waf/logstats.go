package waf

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// WatchedStatuses are the response codes counted as "blocked / throttled" by the protection rules.
var WatchedStatuses = []int{403, 429, 444}

// IPHit aggregates the watched responses of one client IP.
type IPHit struct {
	IP       string         `json:"ip"`
	Total    int            `json:"total"`
	ByStatus map[string]int `json:"by_status"`
	LastAt   int64          `json:"last_at"`
	Sites    []string       `json:"sites"`
	Country  string         `json:"country,omitempty"`
}

// HitStats is the result of scanning access logs for blocked requests.
type HitStats struct {
	WindowSec int            `json:"window_sec"`
	Total     int            `json:"total"`
	ByStatus  map[string]int `json:"by_status"`
	Top       []IPHit        `json:"top"`
	Scanned   int            `json:"scanned_files"`
}

var reAccessLine = regexp.MustCompile(`^(\S+) \S+ \S+ \[([^\]]+)\] "(?:[^"\\]|\\.)*" (\d{3}) `)

// ParseAccessLine extracts client IP, timestamp and status from a combined-format Nginx access log line.
func ParseAccessLine(ln string) (ip string, ts time.Time, status int, ok bool) {
	m := reAccessLine.FindStringSubmatch(ln)
	if m == nil {
		return "", time.Time{}, 0, false
	}
	if _, err := ParseIPStrict(m[1]); err != nil {
		return "", time.Time{}, 0, false
	}
	t, err := time.Parse("02/Jan/2006:15:04:05 -0700", m[2])
	if err != nil {
		return "", time.Time{}, 0, false
	}
	st := int(m[3][0]-'0')*100 + int(m[3][1]-'0')*10 + int(m[3][2]-'0')
	return m[1], t, st, true
}

func watched(st int) bool {
	for _, w := range WatchedStatuses {
		if st == w {
			return true
		}
	}
	return false
}

// readTail returns at most maxBytes from the end of path.
func readTail(path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err == nil && fi.Size() > maxBytes {
		_, _ = f.Seek(-maxBytes, io.SeekEnd)
	}
	return io.ReadAll(io.LimitReader(f, maxBytes))
}

// AccessLogFiles expands the default globs plus extra globs (e.g. the sandbox log dir) into unique file paths.
func AccessLogFiles(extraGlobs ...string) []string {
	seen := map[string]bool{}
	var files []string
	for _, g := range append(append([]string{}, defaultAccessLogGlobs...), extraGlobs...) {
		matches, err := filepath.Glob(g)
		if err != nil {
			continue
		}
		for _, m := range matches {
			if !seen[m] {
				seen[m] = true
				files = append(files, m)
			}
		}
	}
	sort.Strings(files)
	return files
}

func siteNameOf(path string) string {
	base := filepath.Base(path)
	base = strings.TrimSuffix(base, ".access.log")
	base = strings.TrimSuffix(base, ".log")
	return base
}

// CollectHits scans the tail (4 MiB) of each file for watched statuses inside the window and aggregates by IP.
func CollectHits(files []string, window time.Duration, now time.Time, limit int) HitStats {
	if limit <= 0 || limit > 200 {
		limit = 20
	}
	if window <= 0 {
		window = time.Hour
	}
	cutoff := now.Add(-window)
	stats := HitStats{WindowSec: int(window / time.Second), ByStatus: map[string]int{}, Top: []IPHit{}}
	agg := map[string]*IPHit{}
	siteSets := map[string]map[string]bool{}
	for _, f := range files {
		b, err := readTail(f, 4<<20)
		if err != nil {
			continue
		}
		stats.Scanned++
		site := siteNameOf(f)
		for _, ln := range strings.Split(string(b), "\n") {
			ip, ts, st, ok := ParseAccessLine(ln)
			if !ok || !watched(st) || ts.Before(cutoff) || ts.After(now.Add(5*time.Minute)) {
				continue
			}
			key := strconv.Itoa(st)
			stats.Total++
			stats.ByStatus[key]++
			h := agg[ip]
			if h == nil {
				h = &IPHit{IP: ip, ByStatus: map[string]int{}}
				agg[ip] = h
				siteSets[ip] = map[string]bool{}
			}
			h.Total++
			h.ByStatus[key]++
			if u := ts.Unix(); u > h.LastAt {
				h.LastAt = u
			}
			siteSets[ip][site] = true
		}
	}
	for ip, h := range agg {
		for s := range siteSets[ip] {
			h.Sites = append(h.Sites, s)
		}
		sort.Strings(h.Sites)
		stats.Top = append(stats.Top, *h)
	}
	sort.Slice(stats.Top, func(i, j int) bool {
		if stats.Top[i].Total != stats.Top[j].Total {
			return stats.Top[i].Total > stats.Top[j].Total
		}
		return stats.Top[i].IP < stats.Top[j].IP
	})
	if len(stats.Top) > limit {
		stats.Top = stats.Top[:limit]
	}
	return stats
}
