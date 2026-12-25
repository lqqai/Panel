package api

// cost_report_ics.go — RFC 5545 iCalendar 生成：文本转义、75 octet 折行、稳定 UID、VALARM 提醒。

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

type crICSEvent struct {
	UID         string
	Summary     string
	Description string
	Date        time.Time // 全天事件日期（按其所在时区的自然日）
	Categories  []string
}

// crICSEscape 按 RFC 5545 §3.3.11 转义 TEXT 值：\ ; , 与换行；丢弃其它控制字符。
func crICSEscape(s string) string {
	s = strings.ToValidUTF8(s, "\uFFFD")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == ';':
			b.WriteString(`\;`)
		case r == ',':
			b.WriteString(`\,`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			// drop
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// crICSFold 按 RFC 5545 §3.1 折行：每行不超过 75 octets（不含 CRLF），不拆分 UTF-8 多字节字符，
// 续行以单个空格开头（该空格计入续行的 75 octets）。
func crICSFold(line string) string {
	const limit = 75
	line = strings.ToValidUTF8(line, "\uFFFD")
	if len(line) <= limit {
		return line
	}
	var b strings.Builder
	cur := 0
	for _, r := range line {
		rl := utf8.RuneLen(r)
		if cur+rl > limit {
			b.WriteString("\r\n ")
			cur = 1
		}
		b.WriteRune(r)
		cur += rl
	}
	return b.String()
}

// crICSUID 生成稳定 UID：同一节点 + 同一续费日期永远得到同一 UID。
func crICSUID(nodeID string, date time.Time) string {
	var b strings.Builder
	changed := false
	for _, r := range nodeID {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
			changed = true
		}
	}
	id := b.String()
	if id == "" || changed {
		sum := sha1.Sum([]byte(nodeID))
		id += "-" + hex.EncodeToString(sum[:4])
	}
	return fmt.Sprintf("renewal-%s-%s@panel.cost", id, date.Format("20060102"))
}

// crAlarmTrigger 把“提前 days 天”转换为相对全天事件起点(00:00)的触发偏移，使提醒落在当地 09:00。
func crAlarmTrigger(days int) string {
	if days <= 0 {
		return "PT9H"
	}
	if days == 1 {
		return "-PT15H"
	}
	return fmt.Sprintf("-P%dDT15H", days-1)
}

// crBuildICS 生成完整 VCALENDAR（CRLF 行尾）。events 会按日期+UID 稳定排序。
func crBuildICS(calName string, events []crICSEvent, now time.Time, alarmDays []int) string {
	evs := append([]crICSEvent(nil), events...)
	sort.SliceStable(evs, func(i, j int) bool {
		if !evs[i].Date.Equal(evs[j].Date) {
			return evs[i].Date.Before(evs[j].Date)
		}
		return evs[i].UID < evs[j].UID
	})
	var lines []string
	add := func(s string) { lines = append(lines, crICSFold(s)) }
	add("BEGIN:VCALENDAR")
	add("VERSION:2.0")
	add("PRODID:-//Panel//Cost Report//EN")
	add("CALSCALE:GREGORIAN")
	add("METHOD:PUBLISH")
	add("X-WR-CALNAME:" + crICSEscape(calName))
	add("REFRESH-INTERVAL;VALUE=DURATION:PT12H")
	add("X-PUBLISHED-TTL:PT12H")
	stamp := now.UTC().Format("20060102T150405Z")
	for _, ev := range evs {
		start := crDateOnly(ev.Date)
		end := start.AddDate(0, 0, 1)
		add("BEGIN:VEVENT")
		add("UID:" + crICSEscape(ev.UID))
		add("DTSTAMP:" + stamp)
		add("DTSTART;VALUE=DATE:" + start.Format("20060102"))
		add("DTEND;VALUE=DATE:" + end.Format("20060102"))
		add("SUMMARY:" + crICSEscape(ev.Summary))
		if ev.Description != "" {
			add("DESCRIPTION:" + crICSEscape(ev.Description))
		}
		if len(ev.Categories) > 0 {
			cs := make([]string, 0, len(ev.Categories))
			for _, c := range ev.Categories {
				if strings.TrimSpace(c) != "" {
					cs = append(cs, crICSEscape(c))
				}
			}
			if len(cs) > 0 {
				add("CATEGORIES:" + strings.Join(cs, ","))
			}
		}
		add("TRANSP:TRANSPARENT")
		add("STATUS:CONFIRMED")
		add("SEQUENCE:0")
		for _, d := range alarmDays {
			add("BEGIN:VALARM")
			add("ACTION:DISPLAY")
			add("DESCRIPTION:" + crICSEscape(ev.Summary))
			add("TRIGGER:" + crAlarmTrigger(d))
			add("END:VALARM")
		}
		add("END:VEVENT")
	}
	add("END:VCALENDAR")
	return strings.Join(lines, "\r\n") + "\r\n"
}
