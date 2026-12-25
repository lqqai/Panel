package logs

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ParseDockerLine splits a `docker logs --timestamps` line into its RFC3339Nano
// timestamp and message.
func ParseDockerLine(line string) (ts int64, msg string, ok bool) {
	line = strings.TrimRight(line, "\r")
	i := strings.IndexByte(line, ' ')
	if i <= 0 {
		return 0, line, false
	}
	t, err := time.Parse(time.RFC3339Nano, line[:i])
	if err != nil {
		return 0, line, false
	}
	return t.UnixMilli(), line[i+1:], true
}

var (
	reNginxAccess = regexp.MustCompile(`\[(\d{2}/[A-Za-z]{3}/\d{4}:\d{2}:\d{2}:\d{2} [+-]\d{4})\] "[^"]*" (\d{3}) `)
	reNginxError  = regexp.MustCompile(`^(\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}) \[([a-z]+)\] (.*)$`)
)

// ParseNginxAccessLine parses a combined / main format access log line. The
// level is derived from the HTTP status (5xx error, 4xx warn).
func ParseNginxAccessLine(line string) (ts int64, level string, ok bool) {
	m := reNginxAccess.FindStringSubmatch(line)
	if m == nil {
		return 0, LevelInfo, false
	}
	t, err := time.Parse("02/Jan/2006:15:04:05 -0700", m[1])
	if err != nil {
		return 0, LevelInfo, false
	}
	code, _ := strconv.Atoi(m[2])
	return t.UnixMilli(), LevelFromHTTPStatus(code), true
}

// ParseNginxErrorLine parses an Nginx error log line ("2006/01/02 15:04:05 [level] ...").
// The timestamp is interpreted in loc (Nginx logs in the server's local time).
func ParseNginxErrorLine(line string, loc *time.Location) (ts int64, level, msg string, ok bool) {
	if loc == nil {
		loc = time.Local
	}
	m := reNginxError.FindStringSubmatch(line)
	if m == nil {
		return 0, LevelError, line, false
	}
	t, err := time.ParseInLocation("2006/01/02 15:04:05", m[1], loc)
	if err != nil {
		return 0, LevelError, line, false
	}
	lv := LevelInfo
	switch m[2] {
	case "debug":
		lv = LevelDebug
	case "info", "notice":
		lv = LevelInfo
	case "warn":
		lv = LevelWarn
	case "error", "crit", "alert", "emerg":
		lv = LevelError
	}
	return t.UnixMilli(), lv, "[" + m[2] + "] " + m[3], true
}

type journalRecord struct {
	Realtime string          `json:"__REALTIME_TIMESTAMP"`
	Priority json.RawMessage `json:"PRIORITY"`
	Message  json.RawMessage `json:"MESSAGE"`
	Ident    string          `json:"SYSLOG_IDENTIFIER"`
}

func decodeJournalMessage(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var arr []int
	if json.Unmarshal(raw, &arr) == nil { // journald encodes binary messages as byte arrays
		b := make([]byte, 0, len(arr))
		for _, v := range arr {
			if v >= 0 && v <= 255 {
				b = append(b, byte(v))
			}
		}
		return strings.ToValidUTF8(string(b), "�")
	}
	return ""
}

func decodeJournalPriority(raw json.RawMessage) int {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return -1
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
			return n
		}
		return -1
	}
	var n int
	if json.Unmarshal(raw, &n) == nil {
		return n
	}
	return -1
}

// ParseJournalLine parses one `journalctl -o json` record.
// Records logged with an info priority are additionally inspected for in-text
// level markers because many daemons write everything to stderr.
func ParseJournalLine(line string) (ts int64, level, msg string, ok bool) {
	line = strings.TrimSpace(line)
	if line == "" || line[0] != '{' {
		return 0, "", "", false
	}
	var rec journalRecord
	if err := json.Unmarshal([]byte(line), &rec); err != nil {
		return 0, "", "", false
	}
	us, err := strconv.ParseInt(rec.Realtime, 10, 64)
	if err != nil {
		return 0, "", "", false
	}
	msg = decodeJournalMessage(rec.Message)
	if msg == "" {
		return 0, "", "", false
	}
	level = LevelFromPriority(decodeJournalPriority(rec.Priority))
	if LevelRank(level) <= LevelRank(LevelInfo) {
		if d := DetectLevel(msg); d != "" {
			level = d
		}
	}
	return us / 1000, level, msg, true
}
