package waf

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFilterSortFinalizeBans(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	list := []BanEntry{
		{Source: SourceSSHGuard, IP: "203.0.113.5", Reason: "sshd_bruteforce", CreatedAt: 100, ExpiresAt: now.Unix() + 90},
		{Source: SourceFail2ban, IP: "198.51.100.7", Jail: "sshd", Reason: "fail2ban: sshd", CreatedAt: 300, ExpiryUnknown: true},
		{Source: SourceCrowdSec, IP: "192.0.2.50", Country: "DE", Reason: "crowdsecurity/http-probing", CreatedAt: 200, ExpiresAt: now.Unix() - 5},
		{Source: SourceSite, IP: "203.0.113.0/24", SiteName: "Blog", SiteID: "site_1", Reason: "site deny rule"},
		{Source: SourceManual, IP: "2001:db8::1", Reason: "abuse", CreatedAt: 400},
	}
	for i := range list {
		list[i].Finalize(now)
	}
	if list[0].RemainingSec != 90 || list[0].Permanent {
		t.Fatalf("timed: %+v", list[0])
	}
	if list[1].Permanent || list[1].RemainingSec != 0 || !list[1].ExpiryUnknown {
		t.Fatalf("unknown expiry must not be permanent: %+v", list[1])
	}
	if list[2].RemainingSec != 0 || list[2].Permanent {
		t.Fatalf("expired: %+v", list[2])
	}
	if !list[3].Permanent || !list[4].Permanent {
		t.Fatal("no expiry => permanent")
	}

	if got := FilterBans(list, "", "blog"); len(got) != 1 || got[0].Source != SourceSite {
		t.Fatalf("site name search: %+v", got)
	}
	if got := FilterBans(list, "", "de"); len(got) < 1 {
		t.Fatal("country search")
	}
	if got := FilterBans(list, "fail2ban", ""); len(got) != 1 {
		t.Fatalf("source filter: %+v", got)
	}
	if got := FilterBans(list, "all", "2001:db8"); len(got) != 1 || got[0].Source != SourceManual {
		t.Fatalf("ipv6 search: %+v", got)
	}
	if got := FilterBans(list, "", "  "); len(got) != len(list) {
		t.Fatal("blank query keeps all")
	}

	SortBans(list)
	if list[0].IP != "2001:db8::1" || list[len(list)-1].Source != SourceSite {
		t.Fatalf("sort order wrong: %v", []string{list[0].IP, list[len(list)-1].IP})
	}
	if list[0].Key() != "manual|||2001:db8::1" {
		t.Fatalf("key: %q", list[0].Key())
	}
}

func TestWriteBansCSVEscapesFormulas(t *testing.T) {
	var buf bytes.Buffer
	err := WriteBansCSV(&buf, []BanEntry{
		{Source: SourceManual, IP: "203.0.113.5", Reason: "=HYPERLINK(\"http://evil\")", Permanent: true},
		{Source: SourceSSHGuard, IP: "198.51.100.1", Reason: "a,b", ExpiresAt: 5, RemainingSec: 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.HasPrefix(out, "source,ip,country,reason,created_at,expires_at,remaining_sec,jail,site\n") {
		t.Fatalf("header: %q", out)
	}
	if strings.Contains(out, ",=HYPERLINK") || !strings.Contains(out, "'=HYPERLINK") {
		t.Fatalf("formula not neutralized: %s", out)
	}
	if !strings.Contains(out, `"a,b"`) || !strings.Contains(out, "permanent") {
		t.Fatalf("csv quoting/permanent: %s", out)
	}
}

func TestParseAccessLine(t *testing.T) {
	ln := `203.0.113.9 - - [01/May/2024:10:00:05 +0000] "GET /wp-login.php?x=\"1 HTTP/1.1" 403 153 "-" "curl/8"`
	ip, ts, st, ok := ParseAccessLine(ln)
	if !ok || ip != "203.0.113.9" || st != 403 || ts.UTC().Hour() != 10 {
		t.Fatalf("parse: %v %v %v %v", ip, ts, st, ok)
	}
	if _, _, _, ok := ParseAccessLine(`2001:db8::5 - - [01/May/2024:10:00:05 +0800] "GET / HTTP/2.0" 429 10 "-" "-"`); !ok {
		t.Fatal("ipv6 line")
	}
	for _, bad := range []string{"", "garbage", `evil;ip - - [01/May/2024:10:00:05 +0000] "GET / HTTP/1.1" 403 1 "-" "-"`, `1.2.3.4 - - [bad date] "GET / HTTP/1.1" 403 1 "-" "-"`} {
		if _, _, _, ok := ParseAccessLine(bad); ok {
			t.Errorf("line %q should not parse", bad)
		}
	}
}

func TestCollectHits(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2024, 5, 1, 12, 0, 0, 0, time.UTC)
	line := func(ip string, ago time.Duration, status int) string {
		return fmt.Sprintf(`%s - - [%s] "GET /x HTTP/1.1" %d 10 "-" "ua"`, ip, now.Add(-ago).Format("02/Jan/2006:15:04:05 -0700"), status)
	}
	siteA := strings.Join([]string{
		line("203.0.113.5", time.Minute, 403),
		line("203.0.113.5", 2*time.Minute, 429),
		line("203.0.113.5", 3*time.Minute, 200), // ignored status
		line("198.51.100.8", time.Minute, 444),
		line("198.51.100.8", 3*time.Hour, 403), // outside window
		"corrupt line",
	}, "\n")
	siteB := strings.Join([]string{
		line("203.0.113.5", time.Minute, 403),
		line("192.0.2.77", 5*time.Minute, 403),
	}, "\n")
	pa, pb := filepath.Join(dir, "blog.access.log"), filepath.Join(dir, "shop.access.log")
	_ = os.WriteFile(pa, []byte(siteA), 0o644)
	_ = os.WriteFile(pb, []byte(siteB), 0o644)

	st := CollectHits([]string{pa, pb, filepath.Join(dir, "missing.log")}, time.Hour, now, 2)
	if st.Scanned != 2 || st.Total != 5 {
		t.Fatalf("totals: %+v", st)
	}
	if st.ByStatus["403"] != 3 || st.ByStatus["429"] != 1 || st.ByStatus["444"] != 1 {
		t.Fatalf("by status: %v", st.ByStatus)
	}
	if len(st.Top) != 2 || st.Top[0].IP != "203.0.113.5" || st.Top[0].Total != 3 {
		t.Fatalf("top: %+v", st.Top)
	}
	if strings.Join(st.Top[0].Sites, ",") != "blog,shop" || st.Top[0].ByStatus["403"] != 2 {
		t.Fatalf("top[0] details: %+v", st.Top[0])
	}
	if st.Top[1].Total != 1 {
		t.Fatalf("top[1]: %+v", st.Top[1])
	}
	if st.WindowSec != 3600 {
		t.Fatalf("window: %d", st.WindowSec)
	}
	empty := CollectHits(nil, 0, now, 0)
	if empty.Total != 0 || empty.Top == nil || empty.ByStatus == nil {
		t.Fatalf("empty must have non-nil collections: %+v", empty)
	}
}
