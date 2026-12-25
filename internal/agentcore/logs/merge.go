package logs

import (
	"sort"
	"unicode/utf8"
)

// SortEntries orders entries newest first. The sort is stable, so lines that
// share a timestamp keep their relative collection order.
func SortEntries(es []Entry) {
	sort.SliceStable(es, func(i, j int) bool {
		if es[i].TS != es[j].TS {
			return es[i].TS > es[j].TS
		}
		if es[i].NodeID != es[j].NodeID {
			return es[i].NodeID < es[j].NodeID
		}
		return es[i].Source < es[j].Source
	})
}

// Page returns the [offset, offset+limit) slice of es (never nil).
func Page(es []Entry, offset, limit int) []Entry {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || offset >= len(es) {
		return []Entry{}
	}
	end := offset + limit
	if end > len(es) {
		end = len(es)
	}
	return es[offset:end]
}

// TruncateMessage cuts msg to at most max bytes without splitting a UTF-8 rune.
func TruncateMessage(msg string, max int) string {
	if max <= 0 || len(msg) <= max {
		return msg
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(msg[cut]) {
		cut--
	}
	return msg[:cut] + "…"
}

// CapOutput truncates over-long messages and stops adding entries once the
// accumulated payload would exceed maxBytes. The bool reports whether anything was cut.
func CapOutput(es []Entry, maxMsg, maxBytes int) ([]Entry, bool) {
	out := make([]Entry, 0, len(es))
	total := 0
	cut := false
	for _, e := range es {
		m := TruncateMessage(e.Message, maxMsg)
		if m != e.Message {
			cut = true
			e.Message = m
		}
		size := len(e.Message) + len(e.Source) + len(e.Name) + 64
		if maxBytes > 0 && total+size > maxBytes {
			return out, true
		}
		total += size
		out = append(out, e)
	}
	return out, cut
}

// KeepNewest sorts es newest first and trims it to at most n entries.
func KeepNewest(es []Entry, n int) []Entry {
	SortEntries(es)
	if n > 0 && len(es) > n {
		return es[:n]
	}
	return es
}
