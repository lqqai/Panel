package logs

import (
	"fmt"
	"regexp"
	"strings"
)

// Canonical log levels.
const (
	LevelDebug = "debug"
	LevelInfo  = "info"
	LevelWarn  = "warn"
	LevelError = "error"
)

var levelRank = map[string]int{LevelDebug: 0, LevelInfo: 1, LevelWarn: 2, LevelError: 3}

// LevelRank returns the severity rank (debug=0 .. error=3); unknown levels rank as info.
func LevelRank(l string) int {
	if r, ok := levelRank[l]; ok {
		return r
	}
	return 1
}

// NormalizeLevel maps common level spellings onto debug/info/warn/error.
func NormalizeLevel(s string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug", "dbg", "trace", "trc", "verbose":
		return LevelDebug, true
	case "info", "inf", "information", "notice", "log":
		return LevelInfo, true
	case "warn", "warning", "wrn":
		return LevelWarn, true
	case "error", "err", "fatal", "crit", "critical", "emerg", "emergency", "alert", "panic", "severe":
		return LevelError, true
	}
	return "", false
}

// LevelFromPriority maps a syslog / journald PRIORITY (0-7) to a canonical level.
func LevelFromPriority(p int) string {
	switch {
	case p < 0:
		return LevelInfo
	case p <= 3:
		return LevelError
	case p == 4:
		return LevelWarn
	case p <= 6:
		return LevelInfo
	default:
		return LevelDebug
	}
}

// ParseLevelSet parses a comma separated list of levels into an exact set.
func ParseLevelSet(csv string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, part := range strings.Split(csv, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		lv, ok := NormalizeLevel(part)
		if !ok {
			return nil, fmt.Errorf("invalid level %q (use debug, info, warn, error)", part)
		}
		out[lv] = true
	}
	return out, nil
}

var (
	reKVLevel    = regexp.MustCompile(`(?i)\b(?:level|lvl|severity|loglevel)["']?\s*[=:]\s*["']?([a-z]+)`)
	reBracketLvl = regexp.MustCompile(`(?i)\[(emerg|alert|crit|critical|error|err|warn|warning|notice|info|debug|trace|fatal)\]`)
	reUpperToken = regexp.MustCompile(`\b(FATAL|PANIC|CRITICAL|CRIT|EMERG|ERROR|ERR|WARNING|WARN|WRN|INFO|INF|DEBUG|DBG|TRACE)\b`)
	reErrorWords = regexp.MustCompile(`(?i)\b(panic:|fatal error:|segmentation fault|out of memory|oom-kill|error:|traceback \(most recent call last\))`)
	reWarnWords  = regexp.MustCompile(`(?i)\bwarning:`)
)

// DetectLevel infers a level from free-form log text. It returns "" when no
// level marker could be found so callers can apply a source specific default.
func DetectLevel(msg string) string {
	if m := reKVLevel.FindStringSubmatch(msg); m != nil {
		if lv, ok := NormalizeLevel(m[1]); ok {
			return lv
		}
	}
	if m := reBracketLvl.FindStringSubmatch(msg); m != nil {
		if lv, ok := NormalizeLevel(m[1]); ok {
			return lv
		}
	}
	if m := reUpperToken.FindStringSubmatch(msg); m != nil {
		if lv, ok := NormalizeLevel(m[1]); ok {
			return lv
		}
	}
	if reErrorWords.MatchString(msg) {
		return LevelError
	}
	if reWarnWords.MatchString(msg) {
		return LevelWarn
	}
	return ""
}

// LevelFromHTTPStatus classifies an HTTP status code (5xx error, 4xx warn).
func LevelFromHTTPStatus(code int) string {
	switch {
	case code >= 500:
		return LevelError
	case code >= 400:
		return LevelWarn
	default:
		return LevelInfo
	}
}
