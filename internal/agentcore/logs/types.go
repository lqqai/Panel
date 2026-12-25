// Package logs implements the unified log center execution core: it discovers log
// sources (docker containers, systemd units, Nginx/OpenResty files and the panel
// agent itself), reads them without any shell, and filters / merges the lines into a
// single time-ordered stream.
//
// The package is pure Go. Collection only runs on Linux; on other platforms the
// service degrades gracefully to an empty result carrying an explanatory notice.
package logs

// Source types.
const (
	TypeAgent   = "agent"
	TypeDocker  = "docker"
	TypeSystemd = "systemd"
	TypeNginx   = "nginx"
)

// AllTypes lists the supported source types in display order.
var AllTypes = []string{TypeAgent, TypeDocker, TypeSystemd, TypeNginx}

// Limits protecting the node from oversized queries / responses.
const (
	DefaultLimit    = 100
	MaxLimit        = 500
	MaxWindow       = 2000 // offset + limit
	MaxKeywordLen   = 200
	MaxSources      = 30
	MaxRangeDays    = 31
	MaxMessageBytes = 4096
	MaxOutputBytes  = 2 << 20 // 2 MiB of entry payload per response
)

// Notice codes (stable identifiers the frontend translates).
const (
	NoticeUnsupportedOS     = "unsupported_os"
	NoticeJournalMissing    = "journalctl_missing"
	NoticeDockerUnavailable = "docker_unavailable"
	NoticeSourceError       = "source_error"
	NoticeSourceNotFound    = "source_not_found"
	NoticeTruncated         = "truncated"
	NoticeRestricted        = "restricted"
)

// Source describes one selectable log source.
type Source struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Detail  string `json:"detail,omitempty"`
	State   string `json:"state,omitempty"`
	Size    int64  `json:"size,omitempty"`
	Default bool   `json:"default,omitempty"`
}

// Entry is a single normalized log line.
type Entry struct {
	TS       int64  `json:"ts"` // unix milliseconds
	Level    string `json:"level"`
	Source   string `json:"source"`
	Type     string `json:"type"`
	Name     string `json:"name"`
	Message  string `json:"message"`
	NodeID   string `json:"node_id,omitempty"`
	NodeName string `json:"node_name,omitempty"`
}

// Notice is a non-fatal remark attached to a response.
type Notice struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Source   string `json:"source,omitempty"`
	NodeID   string `json:"node_id,omitempty"`
	NodeName string `json:"node_name,omitempty"`
}

// SourcesResult is the payload of the sources listing.
type SourcesResult struct {
	Supported bool     `json:"supported"`
	Sources   []Source `json:"sources"`
	Notices   []Notice `json:"notices"`
}

// Result is the payload of a log search.
type Result struct {
	Supported bool     `json:"supported"`
	Items     []Entry  `json:"items"`
	Total     int      `json:"total"` // matched entries inside the scanned window
	Limit     int      `json:"limit"`
	Offset    int      `json:"offset"`
	Truncated bool     `json:"truncated"`
	Queried   []string `json:"queried"`
	Notices   []Notice `json:"notices"`
}

// Query is a validated log search request.
type Query struct {
	Sources  []string
	Types    []string
	Keyword  string
	MinLevel string
	Levels   map[string]bool // exact level set; takes precedence over MinLevel
	FromMs   int64
	ToMs     int64
	Limit    int
	Offset   int

	// Access restrictions applied by the HTTP layer.
	ExcludeSensitive bool     // hide agent self logs and panel-* units (read-only roles)
	ContainerScope   []string // non-empty: docker containers only, restricted to these names
}
