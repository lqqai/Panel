package waf

import (
	"encoding/csv"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Ban sources shown in the unified ban list.
const (
	SourceSSHGuard = "sshguard"
	SourceFail2ban = "fail2ban"
	SourceCrowdSec = "crowdsec"
	SourceManual   = "manual"
	SourceSite     = "site"
)

// BanEntry is one row of the unified ban list.
type BanEntry struct {
	Source       string `json:"source"`
	IP           string `json:"ip"` // IP or CIDR
	Country      string `json:"country,omitempty"`
	Reason       string `json:"reason"`
	CreatedAt    int64  `json:"created_at"`    // 0 = unknown
	ExpiresAt    int64  `json:"expires_at"`    // 0 = permanent / unknown
	RemainingSec int64  `json:"remaining_sec"` // 0 with ExpiresAt==0 means permanent
	Permanent    bool   `json:"permanent"`
	// ExpiryUnknown is set when the engine does not expose the ban duration (neither permanent nor timed).
	ExpiryUnknown bool   `json:"expiry_unknown,omitempty"`
	Jail          string `json:"jail,omitempty"`      // fail2ban jail
	SiteID        string `json:"site_id,omitempty"`   // site rule source
	SiteName      string `json:"site_name,omitempty"` // site rule source
	Removable     bool   `json:"removable"`
}

// Finalize fills Permanent / RemainingSec relative to now.
func (b *BanEntry) Finalize(now time.Time) {
	if b.ExpiresAt > 0 {
		if rem := b.ExpiresAt - now.Unix(); rem > 0 {
			b.RemainingSec = rem
		} else {
			b.RemainingSec = 0
		}
		b.Permanent = false
	} else {
		b.RemainingSec = 0
		b.Permanent = !b.ExpiryUnknown
	}
}

// BanKey is the stable identity used for single / batch unban requests.
func (b BanEntry) Key() string {
	return b.Source + "|" + b.Jail + "|" + b.SiteID + "|" + b.IP
}

// FilterBans keeps entries matching source ("" = all) and the free-text query (IP, country, reason, jail, site).
func FilterBans(in []BanEntry, source, q string) []BanEntry {
	q = strings.ToLower(strings.TrimSpace(q))
	source = strings.ToLower(strings.TrimSpace(source))
	out := make([]BanEntry, 0, len(in))
	for _, b := range in {
		if source != "" && source != "all" && b.Source != source {
			continue
		}
		if q != "" {
			hay := strings.ToLower(strings.Join([]string{b.IP, b.Country, b.Reason, b.Jail, b.SiteName, b.Source}, "\x00"))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, b)
	}
	return out
}

// SortBans orders newest first (unknown times last), then by IP for stability.
func SortBans(list []BanEntry) {
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].CreatedAt != list[j].CreatedAt {
			return list[i].CreatedAt > list[j].CreatedAt
		}
		if list[i].IP != list[j].IP {
			return list[i].IP < list[j].IP
		}
		return list[i].Source < list[j].Source
	})
}

// WriteBansCSV renders the list as CSV with a formula-injection-safe text column set.
func WriteBansCSV(w io.Writer, list []BanEntry) error {
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"source", "ip", "country", "reason", "created_at", "expires_at", "remaining_sec", "jail", "site"})
	for _, b := range list {
		exp := "permanent"
		if !b.Permanent {
			exp = strconv.FormatInt(b.ExpiresAt, 10)
		}
		_ = cw.Write([]string{
			csvSafe(b.Source), csvSafe(b.IP), csvSafe(b.Country), csvSafe(b.Reason),
			strconv.FormatInt(b.CreatedAt, 10), exp, strconv.FormatInt(b.RemainingSec, 10), csvSafe(b.Jail), csvSafe(b.SiteName),
		})
	}
	cw.Flush()
	return cw.Error()
}

func csvSafe(s string) string {
	if s != "" && strings.ContainsAny(s[:1], "=+-@\t\r") {
		return "'" + s
	}
	return s
}
