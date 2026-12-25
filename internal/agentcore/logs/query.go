package logs

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	reContainerName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)
	reUnitName      = regexp.MustCompile(`^[a-zA-Z0-9@_.:-]{1,128}$`)
	reNginxSource   = regexp.MustCompile(`^[a-z0-9_-]{1,32}/[A-Za-z0-9][A-Za-z0-9_.-]{0,199}\.log$`)
	reSince         = regexp.MustCompile(`^(\d{1,3})([mhd])$`)
	reDigits        = regexp.MustCompile(`^\d+$`)
)

var unitSuffixes = []string{".service", ".socket", ".timer", ".mount", ".path"}

// NormalizeUnit validates a systemd unit name and appends ".service" when no
// unit type suffix is present. The result is safe to pass as a journalctl -u argument.
func NormalizeUnit(name string) (string, error) {
	s := strings.TrimSpace(name)
	if s == "" || strings.HasPrefix(s, "-") || strings.Contains(s, "..") || !reUnitName.MatchString(s) {
		return "", fmt.Errorf("invalid systemd unit name: %q", name)
	}
	for _, suf := range unitSuffixes {
		if strings.HasSuffix(s, suf) {
			return s, nil
		}
	}
	if strings.Contains(s, ".") && !strings.HasSuffix(s, "@") {
		// e.g. "foo.bar" – reject unknown unit types instead of guessing.
		return "", fmt.Errorf("unsupported systemd unit type: %q", name)
	}
	return s + ".service", nil
}

// ParseSourceID validates a source identifier and returns its type and name.
// Accepted forms: "agent", "docker:<container>", "systemd:<unit>", "nginx:<dir>/<file>.log".
func ParseSourceID(id string) (typ, name string, err error) {
	id = strings.TrimSpace(id)
	if id == TypeAgent {
		return TypeAgent, "", nil
	}
	kind, rest, ok := strings.Cut(id, ":")
	if !ok || rest == "" {
		return "", "", fmt.Errorf("invalid log source %q", id)
	}
	switch kind {
	case TypeDocker:
		if !reContainerName.MatchString(rest) {
			return "", "", fmt.Errorf("invalid container name in source %q", id)
		}
		return TypeDocker, rest, nil
	case TypeSystemd:
		u, uerr := NormalizeUnit(rest)
		if uerr != nil {
			return "", "", uerr
		}
		return TypeSystemd, u, nil
	case TypeNginx:
		if !reNginxSource.MatchString(rest) || strings.Contains(rest, "..") {
			return "", "", fmt.Errorf("invalid nginx log source %q", id)
		}
		return TypeNginx, rest, nil
	}
	return "", "", fmt.Errorf("unknown log source type in %q", id)
}

// CanonicalSourceID returns the normalized identifier for a valid source.
func CanonicalSourceID(id string) (string, error) {
	typ, name, err := ParseSourceID(id)
	if err != nil {
		return "", err
	}
	if typ == TypeAgent {
		return TypeAgent, nil
	}
	return typ + ":" + name, nil
}

// ParseTimeParam parses a unix timestamp (seconds or milliseconds) or an RFC3339 time into unix ms.
func ParseTimeParam(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	if reDigits.MatchString(s) {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid time %q", s)
		}
		if n < 100_000_000_000 { // < year 5138 in seconds
			return n * 1000, nil
		}
		return n, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return 0, fmt.Errorf("invalid time %q (use unix seconds/milliseconds or RFC3339)", s)
	}
	return t.UnixMilli(), nil
}

// ParseSince converts a relative window such as "15m", "6h" or "7d" into a duration.
func ParseSince(s string) (time.Duration, error) {
	m := reSince.FindStringSubmatch(strings.ToLower(strings.TrimSpace(s)))
	if m == nil {
		return 0, fmt.Errorf("invalid since %q (use e.g. 15m, 1h, 24h, 7d)", s)
	}
	n, _ := strconv.Atoi(m[1])
	if n <= 0 {
		return 0, fmt.Errorf("invalid since %q", s)
	}
	switch m[2] {
	case "m":
		return time.Duration(n) * time.Minute, nil
	case "h":
		return time.Duration(n) * time.Hour, nil
	default:
		return time.Duration(n) * 24 * time.Hour, nil
	}
}

func splitCSVValues(vals []string) []string {
	var out []string
	for _, v := range vals {
		for _, part := range strings.Split(v, ",") {
			if p := strings.TrimSpace(part); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

// ParseQuery validates URL parameters of a search request.
//
// Parameters: source (repeatable / comma separated), type, q, level (minimum
// severity), levels (exact set), from, to, since, limit, offset.
func ParseQuery(v url.Values, now time.Time) (Query, error) {
	q := Query{Limit: DefaultLimit}

	seen := map[string]bool{}
	for _, raw := range splitCSVValues(v["source"]) {
		id, err := CanonicalSourceID(raw)
		if err != nil {
			return q, err
		}
		if !seen[id] {
			seen[id] = true
			q.Sources = append(q.Sources, id)
		}
	}
	if len(q.Sources) > MaxSources {
		return q, fmt.Errorf("too many sources (max %d)", MaxSources)
	}

	for _, t := range splitCSVValues(v["type"]) {
		t = strings.ToLower(t)
		valid := false
		for _, at := range AllTypes {
			if at == t {
				valid = true
			}
		}
		if !valid {
			return q, fmt.Errorf("invalid type %q (use agent, docker, systemd, nginx)", t)
		}
		q.Types = append(q.Types, t)
	}

	kw := strings.TrimSpace(v.Get("q"))
	if !utf8.ValidString(kw) {
		return q, fmt.Errorf("keyword is not valid UTF-8")
	}
	if len(kw) > MaxKeywordLen {
		return q, fmt.Errorf("keyword too long (max %d bytes)", MaxKeywordLen)
	}
	q.Keyword = kw

	if lv := strings.TrimSpace(v.Get("level")); lv != "" {
		n, ok := NormalizeLevel(lv)
		if !ok {
			return q, fmt.Errorf("invalid level %q (use debug, info, warn, error)", lv)
		}
		q.MinLevel = n
	}
	if raw := strings.Join(v["levels"], ","); strings.TrimSpace(raw) != "" {
		set, err := ParseLevelSet(raw)
		if err != nil {
			return q, err
		}
		if len(set) > 0 {
			q.Levels = set
		}
	}

	from, err := ParseTimeParam(v.Get("from"))
	if err != nil {
		return q, err
	}
	to, err := ParseTimeParam(v.Get("to"))
	if err != nil {
		return q, err
	}
	if from == 0 {
		if s := strings.TrimSpace(v.Get("since")); s != "" {
			d, derr := ParseSince(s)
			if derr != nil {
				return q, derr
			}
			from = now.Add(-d).UnixMilli()
		}
	}
	if from > 0 && to > 0 && from > to {
		return q, fmt.Errorf("from must not be later than to")
	}
	end := to
	if end == 0 {
		end = now.UnixMilli()
	}
	if from > 0 && end-from > int64(MaxRangeDays)*24*3600*1000 {
		return q, fmt.Errorf("time range too large (max %d days)", MaxRangeDays)
	}
	q.FromMs, q.ToMs = from, to

	if s := strings.TrimSpace(v.Get("limit")); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 {
			return q, fmt.Errorf("invalid limit %q", s)
		}
		if n > MaxLimit {
			n = MaxLimit
		}
		q.Limit = n
	}
	if s := strings.TrimSpace(v.Get("offset")); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			return q, fmt.Errorf("invalid offset %q", s)
		}
		q.Offset = n
	}
	if q.Offset+q.Limit > MaxWindow {
		return q, fmt.Errorf("offset + limit must not exceed %d", MaxWindow)
	}
	return q, nil
}

// Filter evaluates level / time / keyword conditions for entries.
type Filter struct {
	q  Query
	kw string
}

// NewFilter prepares q for repeated Match calls.
func NewFilter(q Query) *Filter {
	return &Filter{q: q, kw: strings.ToLower(q.Keyword)}
}

// Match reports whether e satisfies the query's time range, level and keyword.
func (f *Filter) Match(e Entry) bool {
	if f.q.FromMs > 0 && e.TS < f.q.FromMs {
		return false
	}
	if f.q.ToMs > 0 && e.TS > f.q.ToMs {
		return false
	}
	if len(f.q.Levels) > 0 {
		if !f.q.Levels[e.Level] {
			return false
		}
	} else if f.q.MinLevel != "" && LevelRank(e.Level) < LevelRank(f.q.MinLevel) {
		return false
	}
	if f.kw != "" && !strings.Contains(strings.ToLower(e.Message), f.kw) {
		return false
	}
	return true
}
