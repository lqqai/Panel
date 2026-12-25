package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"panel/internal/auth"
	"panel/internal/provider"
	"panel/internal/store"
	"panel/internal/vault"
)

var crCST = time.FixedZone("CST", 8*3600)

func crT(y int, m time.Month, d, hh int) time.Time { return time.Date(y, m, d, hh, 0, 0, 0, crCST) }

func crNow() time.Time { return crT(2025, 3, 15, 12) }

func crRates() map[string]float64 {
	r := map[string]float64{}
	for k, v := range approxCNYRates {
		r[k] = v
	}
	return r
}

func TestCrCycleMonthsAndMonthlyCNY(t *testing.T) {
	cases := map[string]int{"monthly": 1, "": 1, "weird": 1, "Quarterly": 3, " semiannual ": 6, "annual": 12, "onetime": 0}
	for c, want := range cases {
		if got := crCycleMonths(c); got != want {
			t.Errorf("cycle %q = %d want %d", c, got, want)
		}
	}
	rates := crRates()
	// 跨币种 + 周期折算
	if v, _ := crMonthlyCNY(120, "USD", "annual", rates); v != 72.5 {
		t.Errorf("USD annual 120 => %.2f want 72.50", v)
	}
	if v, _ := crMonthlyCNY(30, "eur", "quarterly", rates); v != 78.5 {
		t.Errorf("EUR quarterly 30 => %.2f want 78.50", v)
	}
	if v, _ := crMonthlyCNY(600, "JPY", "semiannual", rates); v != 4.8 {
		t.Errorf("JPY semiannual 600 => %.2f want 4.80", v)
	}
	if v, _ := crMonthlyCNY(99, "CNY", "onetime", rates); v != 0 {
		t.Errorf("onetime must amortize to 0, got %.2f", v)
	}
	if v, _ := crMonthlyCNY(-1, "CNY", "monthly", rates); v != 0 {
		t.Errorf("negative price => %.2f", v)
	}
	// 与既有 monthlyCostCNY 保持一致
	for _, cyc := range []string{"monthly", "quarterly", "semiannual", "annual", "onetime"} {
		for _, cur := range []string{"CNY", "USD", "EUR", "GBP", "HKD", "JPY"} {
			got, _ := crMonthlyCNY(77.7, cur, cyc, rates)
			if want := monthlyCostCNY(77.7, cur, cyc); got != want {
				t.Errorf("%s/%s: %.2f != legacy %.2f", cur, cyc, got, want)
			}
		}
	}
	// 未知币种：按 1.0 并标记缺失
	v, miss := crMonthlyCNY(12, "XYZ", "monthly", rates)
	if v != 12 || !miss {
		t.Errorf("unknown currency => %.2f miss=%v", v, miss)
	}
	if _, miss := crMonthlyCNY(12, "", "monthly", rates); miss {
		t.Error("empty currency defaults to CNY")
	}
}

func TestCrAddMonthsBoundaries(t *testing.T) {
	d := func(y int, m time.Month, day int) time.Time { return time.Date(y, m, day, 10, 30, 0, 0, crCST) }
	cases := []struct {
		in   time.Time
		n    int
		want time.Time
	}{
		{d(2025, 1, 31), 1, d(2025, 2, 28)},
		{d(2024, 1, 31), 1, d(2024, 2, 29)}, // 闰年
		{d(2025, 3, 31), -1, d(2025, 2, 28)},
		{d(2025, 1, 31), 2, d(2025, 3, 31)}, // 不漂移
		{d(2025, 1, 31), 3, d(2025, 4, 30)},
		{d(2024, 2, 29), 12, d(2025, 2, 28)},
		{d(2024, 2, 29), 48, d(2028, 2, 29)},
		{d(2025, 1, 15), -2, d(2024, 11, 15)},
		{d(2025, 12, 31), 2, d(2026, 2, 28)},
		{d(2025, 6, 30), -18, d(2023, 12, 30)},
		{d(2025, 5, 31), 0, d(2025, 5, 31)},
	}
	for _, c := range cases {
		if got := crAddMonths(c.in, c.n); !got.Equal(c.want) {
			t.Errorf("%s %+d => %s want %s", c.in.Format("2006-01-02"), c.n, got.Format("2006-01-02 15:04"), c.want.Format("2006-01-02 15:04"))
		}
	}
}

func TestCrPaymentsMonthEndAnchor(t *testing.T) {
	a := crAsset{ID: "n1", Name: "n1", Price: 10, Currency: "CNY", Cycle: "monthly",
		ExpireAt: crT(2025, 3, 31, 10).Unix(), CreatedAt: crT(2024, 12, 1, 0).Unix()}
	ps := crPayments(a, crRates(), crCST, crNow(), crT(2025, 1, 1, 0), crT(2025, 6, 1, 0))
	var got []string
	for _, p := range ps {
		got = append(got, p.Date.Format("01-02")+":"+p.Kind)
	}
	want := []string{"01-31:paid", "02-28:paid", "03-31:due", "04-30:forecast", "05-31:forecast"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestCrPaymentsQuarterlyCreatedBound(t *testing.T) {
	a := crAsset{ID: "q", Name: "q", Price: 90, Currency: "USD", Cycle: "quarterly",
		ExpireAt: crT(2025, 4, 20, 9).Unix(), CreatedAt: crT(2024, 6, 1, 0).Unix()}
	ps := crPayments(a, crRates(), crCST, crNow(), crT(2024, 1, 1, 0), crT(2026, 1, 1, 0))
	counts := map[string]int{}
	for _, p := range ps {
		counts[p.Kind]++
		if p.AmountCNY != 652.5 {
			t.Errorf("amount cny %.2f", p.AmountCNY)
		}
	}
	// 2024-04-20 覆盖节点加入日 2024-06-01，故被计入；2024-01-20 周期早于加入，不计
	if counts[crKindPaid] != 4 || counts[crKindDue] != 1 || counts[crKindForecast] != 2 {
		t.Fatalf("unexpected kinds: %v", counts)
	}
	if ps[0].Date.Format("2006-01-02") != "2024-04-20" {
		t.Errorf("first payment %s", ps[0].Date.Format("2006-01-02"))
	}
}

func TestCrPaymentsExpiredAndOnetimeAndNoAnchor(t *testing.T) {
	exp := crAsset{ID: "e", Name: "e", Price: 120, Currency: "CNY", Cycle: "annual",
		ExpireAt: crT(2025, 2, 15, 0).Unix(), CreatedAt: crT(2023, 1, 1, 0).Unix()}
	ps := crPayments(exp, crRates(), crCST, crNow(), crT(2024, 1, 1, 0), crT(2026, 1, 1, 0))
	kinds := map[string]int{}
	for _, p := range ps {
		kinds[p.Kind]++
	}
	if kinds[crKindExpired] != 1 || kinds[crKindForecast] != 0 || kinds[crKindDue] != 0 || kinds[crKindPaid] != 1 {
		t.Fatalf("expired kinds=%v", kinds)
	}
	one := crAsset{ID: "o", Name: "o", Price: 300, Currency: "CNY", Cycle: "onetime",
		CreatedAt: crT(2025, 1, 5, 0).Unix(), ExpireAt: crT(2026, 1, 5, 0).Unix()}
	ps = crPayments(one, crRates(), crCST, crNow(), crT(2025, 1, 1, 0), crT(2026, 6, 1, 0))
	if len(ps) != 2 || ps[0].Kind != crKindPaid || ps[0].AmountCNY != 300 || ps[1].Kind != crKindExpiry || ps[1].AmountCNY != 0 {
		t.Fatalf("onetime payments: %+v", ps)
	}
	if got := crPayments(crAsset{ID: "x", Price: 5, Cycle: "monthly"}, crRates(), crCST, crNow(), crT(2025, 1, 1, 0), crT(2026, 1, 1, 0)); len(got) != 0 {
		t.Fatalf("no anchor should yield no payments: %v", got)
	}
}

func TestCrBuildTrend(t *testing.T) {
	rates := crRates()
	active := crAsset{ID: "a", Name: "a", Price: 120, Currency: "CNY", Cycle: "annual",
		ExpireAt: crT(2025, 9, 10, 0).Unix(), CreatedAt: crT(2024, 11, 20, 0).Unix()}
	expired := crAsset{ID: "b", Name: "b", Price: 120, Currency: "CNY", Cycle: "annual",
		ExpireAt: crT(2025, 2, 15, 0).Unix(), CreatedAt: crT(2023, 1, 1, 0).Unix()}
	pts, _ := crBuildTrend([]crAsset{active, expired}, rates, crCST, crNow(), 6, 6)
	if len(pts) != 12 || pts[0].Month != "2024-10" || pts[11].Month != "2025-09" {
		t.Fatalf("points: %+v", pts)
	}
	want := map[string]struct {
		amort, cash float64
		nodes       int
		fc          bool
	}{
		"2024-10": {10, 0, 1, false}, // active 尚未加入；expired 仍在计费
		"2024-11": {20, 0, 2, false},
		"2025-02": {20, 0, 2, false}, // expired 到期当月仍计入整月
		"2025-03": {10, 0, 1, false}, // 到期次月不再计入
		"2025-04": {10, 0, 1, true},
		"2025-09": {10, 120, 1, true}, // 预测续费
	}
	for _, p := range pts {
		if w, ok := want[p.Month]; ok {
			if p.AmortizedCNY != w.amort || p.CashCNY != w.cash || p.Nodes != w.nodes || p.Forecast != w.fc {
				t.Errorf("%s => %+v want %+v", p.Month, p, w)
			}
		}
	}
	// 年度汇总
	ys := crAggregateYears(pts)
	if len(ys) != 2 || ys[0].Year != 2024 || ys[1].Year != 2025 {
		t.Fatalf("years: %+v", ys)
	}
	if ys[1].ForecastMonths != 6 {
		t.Errorf("forecast months = %d", ys[1].ForecastMonths)
	}
}

func TestCrBuildSummaryCrossCurrency(t *testing.T) {
	assets := []crAsset{
		{ID: "1", Name: "usd", Price: 5, Currency: "USD", Cycle: "monthly", ExpireAt: crT(2025, 3, 20, 0).Unix(), CreatedAt: crT(2024, 1, 1, 0).Unix()},
		{ID: "2", Name: "eur", Price: 30, Currency: "EUR", Cycle: "quarterly", ExpireAt: crT(2025, 6, 1, 0).Unix(), CreatedAt: crT(2024, 1, 1, 0).Unix()},
		{ID: "3", Name: "xyz", Price: 12, Currency: "XYZ", Cycle: "monthly", ExpireAt: crT(2025, 8, 1, 0).Unix(), CreatedAt: crT(2024, 1, 1, 0).Unix()},
		{ID: "4", Name: "dead", Price: 100, Currency: "CNY", Cycle: "monthly", ExpireAt: crT(2025, 1, 1, 0).Unix(), CreatedAt: crT(2024, 1, 1, 0).Unix()},
	}
	s := crBuildSummary(assets, crRates(), crCST, crNow(), 14)
	if s.MonthlyCNY != 36.25+78.5+12 {
		t.Errorf("monthly = %.2f", s.MonthlyCNY)
	}
	if s.AnnualCNY != crRound2(s.MonthlyCNY*12) {
		t.Errorf("annual = %.2f", s.AnnualCNY)
	}
	if s.ExpiredCount != 1 || s.ExpiringCount != 1 || s.PricedNodes != 3 || s.TotalNodes != 4 {
		t.Errorf("counts: %+v", s)
	}
	if len(s.FXMissing) != 1 || s.FXMissing[0] != "XYZ" {
		t.Errorf("fx missing: %v", s.FXMissing)
	}
	if s.MonthlyByCurrency["USD"] != 5 || s.MonthlyByCurrency["EUR"] != 10 {
		t.Errorf("by currency: %v", s.MonthlyByCurrency)
	}
	// 未来 30 天：usd 3/20 续费 5USD=36.25；3/20 之后的 4/19(forecast) 也在 30 天内 [3/15,4/14)? 4/20 不在
	if s.Next30dCNY != 36.25 {
		t.Errorf("next30d = %.2f", s.Next30dCNY)
	}
}

func TestCrBreakdown(t *testing.T) {
	assets := []crAsset{
		{ID: "1", Name: "a", Vendor: "A", Group: "g1", Price: 10, Currency: "CNY", Cycle: "monthly"},
		{ID: "2", Name: "b", Vendor: "A", Group: "g2", Price: 120, Currency: "CNY", Cycle: "annual"},
		{ID: "3", Name: "c", Vendor: "B", Group: "g1", Price: 20, Currency: "CNY", Cycle: "monthly"},
		{ID: "4", Name: "d", Vendor: "", Group: "", Price: 10, Currency: "CNY", Cycle: "monthly"},
		{ID: "5", Name: "e", Vendor: "A", Group: "g1", Price: 999, Currency: "CNY", Cycle: "monthly", ExpireAt: crT(2025, 1, 1, 0).Unix()},
	}
	items, total, excl := crBreakdown(assets, crRates(), "vendor", crNow())
	if total != 50 || excl != 1 || len(items) != 3 {
		t.Fatalf("total=%.2f excl=%d items=%+v", total, excl, items)
	}
	// A = 10 + 120/12 = 20 与 B = 20 并列，按 key 升序 => A 在 B 前
	if items[0].Key != "A" || items[0].MonthlyCNY != 20 || items[0].SharePct != 40 || items[1].Key != "B" {
		t.Errorf("order/first: %+v", items)
	}
	items, _, _ = crBreakdown(assets, crRates(), "group", crNow())
	byKey := map[string]crShare{}
	for _, it := range items {
		byKey[it.Key] = it
	}
	if byKey["g1"].MonthlyCNY != 30 || byKey["g2"].MonthlyCNY != 10 || byKey[""].Nodes != 1 {
		t.Errorf("group breakdown: %+v", byKey)
	}
}

func TestCrRenewalsAndTotals(t *testing.T) {
	assets := []crAsset{
		{ID: "a", Name: "alpha", Price: 10, Currency: "USD", Cycle: "monthly", ExpireAt: crT(2025, 3, 20, 8).Unix(), CreatedAt: crT(2024, 1, 1, 0).Unix()},
		{ID: "b", Name: "beta", Price: 100, Currency: "CNY", Cycle: "annual", ExpireAt: crT(2025, 3, 1, 8).Unix(), CreatedAt: crT(2024, 1, 1, 0).Unix()},
	}
	month := crT(2025, 3, 1, 0)
	items := crRenewalsInRange(assets, crRates(), crCST, crNow(), month, crAddMonths(month, 1), nil)
	if len(items) != 2 || items[0].NodeName != "beta" || items[0].Kind != crKindExpired || items[1].Kind != crKindDue {
		t.Fatalf("items: %+v", items)
	}
	if items[1].DaysLeft != 5 || items[1].AmountCNY != 72.5 {
		t.Errorf("due item: %+v", items[1])
	}
	tot := crTotalRenewals(items)
	if tot.DueCNY != 72.5 || tot.Expired != 1 || tot.ByCurrency["USD"] != 10 {
		t.Errorf("totals: %+v", tot)
	}
}

func TestCrICSEscapeFoldUID(t *testing.T) {
	if got := crICSEscape("a,b;c\\d\r\ne\nf\x01g"); got != `a\,b\;c\\d\ne\nfg` {
		t.Errorf("escape = %q", got)
	}
	if got := crICSEscape("tab\there"); got != "tab\there" {
		t.Errorf("tab = %q", got)
	}
	if got := crICSEscape("bad\xffutf"); !utf8.ValidString(got) {
		t.Errorf("invalid utf8 retained")
	}
	short := "SUMMARY:短"
	if crICSFold(short) != short {
		t.Error("short line must not fold")
	}
	long := "DESCRIPTION:" + strings.Repeat("续费节点，", 40) + strings.Repeat("a", 90)
	folded := crICSFold(long)
	lines := strings.Split(folded, "\r\n")
	if len(lines) < 3 {
		t.Fatalf("expected folding, got %d lines", len(lines))
	}
	for i, ln := range lines {
		if len(ln) > 75 {
			t.Errorf("line %d has %d octets", i, len(ln))
		}
		if !utf8.ValidString(ln) {
			t.Errorf("line %d splits a multibyte rune", i)
		}
		if i > 0 && !strings.HasPrefix(ln, " ") {
			t.Errorf("continuation line %d must start with a space", i)
		}
	}
	if strings.ReplaceAll(folded, "\r\n ", "") != long {
		t.Error("unfolding does not restore the original line")
	}
	d := time.Date(2025, 4, 20, 0, 0, 0, 0, crCST)
	u1, u2 := crICSUID("node_abc", d), crICSUID("node_abc", d)
	if u1 != u2 || u1 != "renewal-node_abc-20250420@panel.cost" {
		t.Errorf("uid = %q", u1)
	}
	if crICSUID("a b/c", d) == crICSUID("a-b-c", d) {
		t.Error("sanitised ids must stay distinct via hash suffix")
	}
	if strings.ContainsAny(crICSUID("节点 1;x", d), " ;,\\\r\n") {
		t.Error("uid has unsafe characters")
	}
}

func TestCrAlarmTrigger(t *testing.T) {
	cases := map[int]string{0: "PT9H", 1: "-PT15H", 2: "-P1DT15H", 7: "-P6DT15H"}
	for d, want := range cases {
		if got := crAlarmTrigger(d); got != want {
			t.Errorf("alarm %d = %s want %s", d, got, want)
		}
	}
	if d, ok := crParseAlarmDays(""); !ok || len(d) != 2 || d[0] != 7 || d[1] != 1 {
		t.Errorf("default alarms: %v %v", d, ok)
	}
	if d, ok := crParseAlarmDays("1,7,7,3"); !ok || len(d) != 3 || d[0] != 7 || d[2] != 1 {
		t.Errorf("alarms: %v %v", d, ok)
	}
	for _, bad := range []string{"x", "-1", "61", "1,2,3,4,5"} {
		if _, ok := crParseAlarmDays(bad); ok {
			t.Errorf("%q must be rejected", bad)
		}
	}
	if d, ok := crParseAlarmDays("none"); !ok || len(d) != 0 {
		t.Errorf("none: %v %v", d, ok)
	}
}

func TestCrBuildICS(t *testing.T) {
	now := time.Date(2025, 3, 15, 4, 0, 0, 0, time.UTC)
	evs := []crICSEvent{
		{UID: "b@x", Summary: "后一个, 有逗号;分号", Description: "L1\nL2", Date: crT(2025, 5, 1, 0), Categories: []string{"续费", "a,b"}},
		{UID: "a@x", Summary: "Renewal: node", Date: crT(2025, 4, 1, 0)},
	}
	out := crBuildICS("名称, test", evs, now, []int{7, 1})
	if !strings.HasPrefix(out, "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:") || !strings.HasSuffix(out, "END:VCALENDAR\r\n") {
		t.Fatalf("bad envelope:\n%s", out)
	}
	if strings.Contains(strings.ReplaceAll(out, "\r\n", ""), "\n") || strings.Count(out, "\r\n") != strings.Count(out, "\n") {
		t.Error("all line endings must be CRLF")
	}
	if strings.Count(out, "BEGIN:VEVENT") != 2 || strings.Count(out, "BEGIN:VALARM") != 4 {
		t.Errorf("event/alarm counts wrong:\n%s", out)
	}
	for _, want := range []string{
		"DTSTAMP:20250315T040000Z", "DTSTART;VALUE=DATE:20250401", "DTEND;VALUE=DATE:20250402",
		"TRIGGER:-P6DT15H", "TRIGGER:-PT15H", `X-WR-CALNAME:名称\, test`,
		`SUMMARY:后一个\, 有逗号\;分号`, `DESCRIPTION:L1\nL2`, `CATEGORIES:续费,a\,b`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Index(out, "UID:a@x") > strings.Index(out, "UID:b@x") {
		t.Error("events must be sorted by date")
	}
	for _, ln := range strings.Split(out, "\r\n") {
		if len(ln) > 75 {
			t.Errorf("line too long (%d): %q", len(ln), ln)
		}
	}
	// 相同输入应产生完全相同的输出（稳定）
	if out != crBuildICS("名称, test", []crICSEvent{evs[1], evs[0]}, now, []int{7, 1}) {
		t.Error("output must be deterministic regardless of input order")
	}
	if noAlarm := crBuildICS("x", evs, now, nil); strings.Contains(noAlarm, "VALARM") {
		t.Error("no alarms requested")
	}
}

func TestCrRenewalEvents(t *testing.T) {
	items := []crRenewal{
		{NodeID: "n1", NodeName: "tokyo,1", Vendor: "Ven;dor", Date: "2025-04-01", Kind: crKindDue, Amount: 5, Currency: "USD", AmountCNY: 36.25, Cycle: "monthly"},
		{NodeID: "n2", NodeName: "old", Date: "2025-03-01", Kind: crKindExpired},
	}
	zh := crRenewalEvents(items, "zh", crCST)
	en := crRenewalEvents(items, "en-US", crCST)
	if len(zh) != 2 || !strings.HasPrefix(zh[0].Summary, "续费：tokyo,1") || !strings.HasPrefix(en[1].Summary, "Expired: old") {
		t.Fatalf("summaries: %+v %+v", zh, en)
	}
	if zh[0].UID != "renewal-n1-20250401@panel.cost" || zh[0].UID != en[0].UID {
		t.Errorf("uid unstable across languages: %s %s", zh[0].UID, en[0].UID)
	}
}

func crWasteBase() []crAsset {
	return []crAsset{
		{ID: "exp", Name: "exp", Price: 20, Currency: "CNY", Cycle: "monthly", ExpireAt: crT(2025, 3, 1, 0).Unix()},
		{ID: "soon", Name: "soon", Price: 20, Currency: "CNY", Cycle: "monthly", ExpireAt: crT(2025, 3, 20, 0).Unix()},
	}
}

func crRuleSet(fs []crFinding, node string) map[string]crFinding {
	m := map[string]crFinding{}
	for _, f := range fs {
		if f.NodeID == node {
			m[f.Rule] = f
		}
	}
	return m
}

func TestCrEvaluateWasteBasicRules(t *testing.T) {
	assets := crWasteBase()
	assets = append(assets,
		crAsset{ID: "low", Name: "low", Price: 60, Currency: "CNY", Cycle: "monthly", Online: true,
			TrafficUsed: 50 << 30, TrafficLimit: 1 << 40, TrafficCycleStart: "2025-03-01", TrafficCycleEnd: "2025-03-21"},
		crAsset{ID: "early", Name: "early", Price: 60, Currency: "CNY", Cycle: "monthly", Online: true,
			TrafficUsed: 1 << 30, TrafficLimit: 1 << 40, TrafficCycleStart: "2025-03-01", TrafficCycleEnd: "2025-04-30"},
		crAsset{ID: "idle", Name: "idle", Price: 50, Currency: "CNY", Cycle: "monthly", Online: true, HasMetrics: true, CPUPct: 1, MemPct: 10, Load1: 0.05},
		crAsset{ID: "busy", Name: "busy", Price: 50, Currency: "CNY", Cycle: "monthly", Online: true, HasMetrics: true, CPUPct: 40, MemPct: 10, Load1: 0.05},
		crAsset{ID: "off", Name: "off", Price: 5, Currency: "CNY", Cycle: "monthly", Online: false, LastSeenAt: crNow().Add(-10 * 24 * time.Hour).Unix()},
		crAsset{ID: "hot", Name: "hot", Price: 5, Currency: "CNY", Cycle: "monthly", Online: true, TrafficUsed: 95 << 30, TrafficLimit: 100 << 30},
	)
	fs, saving, _ := crEvaluateWaste(assets, crRates(), crDefaultRules(), crCST, crNow())
	if r := crRuleSet(fs, "exp"); len(r) != 1 || r[crRuleExpired].Severity != "high" || r[crRuleExpired].Params["days_ago"] != 14 {
		t.Errorf("exp: %+v", r)
	}
	if r := crRuleSet(fs, "soon"); r[crRuleExpiring].Severity != "medium" || r[crRuleExpiring].Params["days_left"] != 5 {
		t.Errorf("soon: %+v", r)
	}
	if r := crRuleSet(fs, "low"); r[crRuleLowTraffic].SavingCNY != 60 || r[crRuleLowTraffic].Params["used_pct"] != 4.9 {
		t.Errorf("low: %+v", r)
	}
	if r := crRuleSet(fs, "early"); len(r) != 0 {
		t.Errorf("early in cycle must not be flagged: %+v", r)
	}
	if r := crRuleSet(fs, "idle"); r[crRuleIdle].SavingCNY != 50 {
		t.Errorf("idle: %+v", r)
	}
	if r := crRuleSet(fs, "busy"); len(r) != 0 {
		t.Errorf("busy: %+v", r)
	}
	if r := crRuleSet(fs, "off"); r[crRuleOffline].Params["offline_days"] != 10 {
		t.Errorf("off: %+v", r)
	}
	if r := crRuleSet(fs, "hot"); r[crRuleTrafficHigh].Severity != "low" {
		t.Errorf("hot: %+v", r)
	}
	if saving != 110 { // low 60 + idle 50
		t.Errorf("saving = %.2f", saving)
	}
	if fs[0].Severity != "high" {
		t.Errorf("findings must be severity-sorted: %+v", fs[0])
	}
	// 阈值可配置 + 禁用规则
	rules := crDefaultRules()
	rules.IdleCPUPct = 50
	rules.DisabledRules = []string{crRuleExpired, crRuleOffline}
	fs, _, _ = crEvaluateWaste(assets, crRates(), rules, crCST, crNow())
	if len(crRuleSet(fs, "busy")) != 1 || len(crRuleSet(fs, "exp")) != 0 || len(crRuleSet(fs, "off")) != 0 {
		t.Errorf("config not honored: %+v", fs)
	}
	rules = crDefaultRules()
	rules.ExpiringDays = 3
	fs, _, _ = crEvaluateWaste(assets, crRates(), rules, crCST, crNow())
	if len(crRuleSet(fs, "soon")) != 0 {
		t.Error("expiring_days=3 must skip a node 5 days out")
	}
}

func TestCrEvaluateWasteHighUnitCost(t *testing.T) {
	mk := func(id string, price float64) crAsset {
		return crAsset{ID: id, Name: id, Price: price, Currency: "CNY", Cycle: "monthly", Online: true, TrafficLimit: 1 << 40, TrafficUsed: 900 << 30}
	}
	cheap := []crAsset{mk("c1", 10), mk("c2", 12), mk("c3", 11), mk("c4", 9), mk("pricey", 300)}
	fs, _, median := crEvaluateWaste(cheap, crRates(), crDefaultRules(), crCST, crNow())
	if median != 11 {
		t.Errorf("median = %.2f", median)
	}
	r := crRuleSet(fs, "pricey")[crRuleHighUnitCost]
	if r.Rule == "" || r.Params["cny_per_tb"] != 300 || r.SavingCNY != 289 {
		t.Errorf("pricey: %+v", r)
	}
	if len(crRuleSet(fs, "c1")) != 0 {
		t.Error("cheap node flagged")
	}
	// 整体都贵：绝对阈值超标但不离群 => 不提示
	allExpensive := []crAsset{mk("e1", 200), mk("e2", 210), mk("e3", 190), mk("e4", 205)}
	fs, _, _ = crEvaluateWaste(allExpensive, crRates(), crDefaultRules(), crCST, crNow())
	for _, f := range fs {
		if f.Rule == crRuleHighUnitCost {
			t.Errorf("uniformly expensive fleet should not flag outliers: %+v", f)
		}
	}
	// 少于 4 个样本：只看绝对阈值
	fs, _, _ = crEvaluateWaste([]crAsset{mk("e1", 200)}, crRates(), crDefaultRules(), crCST, crNow())
	if len(crRuleSet(fs, "e1")) == 0 {
		t.Error("small fleet falls back to the absolute threshold")
	}
}

func TestCrSanitizeRules(t *testing.T) {
	d := crSanitizeRules(crRules{})
	if d.LowTrafficPct != 10 || d.ExpiringDays != 14 || d.MaxCNYPerTB != 150 || len(d.DisabledRules) != 0 {
		t.Errorf("defaults: %+v", d)
	}
	c := crSanitizeRules(crRules{LowTrafficPct: 500, ExpiringDays: 9999, IdleCPUPct: -3, DisabledRules: []string{"IDLE", "idle", "bogus", " expired "}})
	if c.LowTrafficPct != 100 || c.ExpiringDays != 365 || c.IdleCPUPct != 5 {
		t.Errorf("clamp: %+v", c)
	}
	if len(c.DisabledRules) != 2 || c.DisabledRules[0] != "expired" || c.DisabledRules[1] != "idle" {
		t.Errorf("disabled: %v", c.DisabledRules)
	}
}

func TestCrCycleProgressAndTrafficRows(t *testing.T) {
	now := crNow() // 3/15 12:00
	a := crAsset{TrafficCycleStart: "2025-03-01", TrafficCycleEnd: "2025-03-31"}
	if p := crCycleProgress(a, now, crCST); p < 0.48 || p > 0.49 {
		t.Errorf("reported cycle progress = %.4f", p)
	}
	// 缺失周期 => 按重置日推算：重置日 10 => 3/10~4/10，已过 5.5/31
	b := crAsset{TrafficResetDay: 10}
	if p := crCycleProgress(b, now, crCST); p < 0.17 || p > 0.18 {
		t.Errorf("reset-day progress = %.4f", p)
	}
	rows := crTrafficRows([]crAsset{
		{ID: "n", Name: "nolimit", TrafficUsed: 5 << 30},
		{ID: "a", Name: "a", Price: 30, Currency: "CNY", Cycle: "monthly", TrafficUsed: 100 << 30, TrafficLimit: 1000 << 30, TrafficCycleStart: "2025-03-01", TrafficCycleEnd: "2025-03-31"},
		{ID: "b", Name: "b", Price: 30, Currency: "CNY", Cycle: "monthly", TrafficUsed: 900 << 30, TrafficLimit: 1000 << 30},
	}, crRates(), crCST, now)
	if rows[0].NodeID != "b" || rows[2].NodeID != "n" {
		t.Fatalf("order: %+v", rows)
	}
	if rows[1].UsedPct != 10 || rows[1].ProjectedPct < 20 || rows[1].ProjectedPct > 21 {
		t.Errorf("a: %+v", rows[1])
	}
	if rows[1].CNYPerTB != crRound2(30/(1000.0/1024.0)) {
		t.Errorf("cny per tb: %.2f", rows[1].CNYPerTB)
	}
}

// ---- 路由 / 订阅链接集成测试 ------------------------------------------------

func TestCostReportEndpointsAndCalendarToken(t *testing.T) {
	t.Setenv("PANEL_INIT_PASS", "AdminPass123!")
	dir := t.TempDir()
	v, err := vault.LoadOrInit(dir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv := NewServer(st, provider.New(dir))
	defer srv.Close()
	h := srv.Router(true)

	loginBody, _ := json.Marshal(map[string]string{"username": "admin", "password": "AdminPass123!"})
	lreq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody))
	lreq.Header.Set("Content-Type", "application/json")
	lreq.AddCookie(&http.Cookie{Name: auth.EntranceCookieName, Value: "panel"})
	lrr := httptest.NewRecorder()
	h.ServeHTTP(lrr, lreq)
	var ck *http.Cookie
	for _, c := range lrr.Result().Cookies() {
		if c.Name == auth.SessionCookieName {
			ck = c
		}
	}
	if ck == nil {
		t.Fatalf("login failed: %d %s", lrr.Code, lrr.Body.String())
	}
	do := func(method, path string, body any, bearer string) *httptest.ResponseRecorder {
		var rdr *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		} else {
			rdr = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, rdr)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		} else if !strings.HasPrefix(path, "/api/v1/public/") {
			req.AddCookie(ck)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr
	}

	expireAt := time.Now().Add(20 * 24 * time.Hour).Unix()
	if rr := do(http.MethodPut, "/api/v1/nodes/local", map[string]any{
		"provider": "Hetzner", "node_group": "prod", "expire_at": expireAt,
		"billing_cycle": "annual", "renew_price": 120.0, "currency": "USD", "traffic_limit_gb": 1000,
	}, ""); rr.Code != http.StatusOK {
		t.Fatalf("update node: %d %s", rr.Code, rr.Body.String())
	}

	var sum struct {
		Data struct {
			Summary crSummary `json:"summary"`
		} `json:"data"`
	}
	rr := do(http.MethodGet, "/api/v1/fleet/cost/summary", nil, "")
	if rr.Code != 200 {
		t.Fatalf("summary: %d %s", rr.Code, rr.Body.String())
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &sum)
	if sum.Data.Summary.MonthlyCNY != 72.5 || sum.Data.Summary.AnnualCNY != 870 {
		t.Errorf("summary: %+v", sum.Data.Summary)
	}

	rr = do(http.MethodGet, "/api/v1/fleet/cost/breakdown?by=vendor", nil, "")
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), `"Hetzner"`) || !strings.Contains(rr.Body.String(), `"share_pct":100`) {
		t.Errorf("breakdown: %d %s", rr.Code, rr.Body.String())
	}
	for _, bad := range []string{"/api/v1/fleet/cost/breakdown?by=x", "/api/v1/fleet/cost/trend?range=abc", "/api/v1/fleet/cost/trend?range=99m",
		"/api/v1/fleet/cost/trend?ahead=99", "/api/v1/fleet/cost/renewals?month=2025-13", "/api/v1/fleet/cost/renewals.ics?alarm=zzz"} {
		if rr := do(http.MethodGet, bad, nil, ""); rr.Code != http.StatusBadRequest {
			t.Errorf("%s => %d want 400", bad, rr.Code)
		}
	}
	for _, ok := range []string{"/api/v1/fleet/cost/trend?range=12m&ahead=3", "/api/v1/fleet/cost/trend?range=2y", "/api/v1/fleet/cost/renewals",
		"/api/v1/fleet/cost/traffic", "/api/v1/fleet/cost/waste", "/api/v1/fleet/cost/rules"} {
		if rr := do(http.MethodGet, ok, nil, ""); rr.Code != 200 {
			t.Errorf("%s => %d %s", ok, rr.Code, rr.Body.String())
		}
	}

	// 规则可配置并持久化
	if rr := do(http.MethodPut, "/api/v1/fleet/cost/rules", map[string]any{"low_traffic_pct": 25, "expiring_days": 30, "disabled_rules": []string{"idle"}}, ""); rr.Code != 200 {
		t.Fatalf("put rules: %d %s", rr.Code, rr.Body.String())
	}
	if got := srv.costReportRules(); got.LowTrafficPct != 25 || got.ExpiringDays != 30 || len(got.DisabledRules) != 1 {
		t.Errorf("rules not persisted: %+v", got)
	}
	rr = do(http.MethodGet, "/api/v1/fleet/cost/waste", nil, "")
	if !strings.Contains(rr.Body.String(), `"rule":"expiring"`) {
		t.Errorf("waste should flag node expiring in 20d with 30d window: %s", rr.Body.String())
	}

	// 已登录导出 .ics
	rr = do(http.MethodGet, "/api/v1/fleet/cost/renewals.ics?alarm=7,1&lang=en", nil, "")
	if rr.Code != 200 || !strings.HasPrefix(rr.Header().Get("Content-Type"), "text/calendar") ||
		!strings.Contains(rr.Header().Get("Content-Disposition"), "panel-renewals.ics") ||
		!strings.Contains(rr.Body.String(), "BEGIN:VALARM") || !strings.Contains(rr.Body.String(), "Renewal: ") {
		t.Fatalf("ics export: %d %v\n%s", rr.Code, rr.Header(), rr.Body.String())
	}

	// 订阅 Token：仅 calendar:read 有效
	mkKey := func(scopes string) string {
		rr := do(http.MethodPost, "/api/v1/auth/api-keys", map[string]any{"name": "cal", "scopes": scopes}, "")
		var env struct {
			Data struct {
				Token string `json:"token"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rr.Body.Bytes(), &env)
		if rr.Code != 200 || env.Data.Token == "" {
			t.Fatalf("create key %s: %d %s", scopes, rr.Code, rr.Body.String())
		}
		return env.Data.Token
	}
	calTok := mkKey(`["calendar:read"]`)
	wildTok := mkKey(`["*"]`)
	readTok := mkKey(`["read"]`)

	rr = do(http.MethodGet, "/api/v1/public/calendar/renewals.ics?token="+calTok, nil, "")
	if rr.Code != 200 || !strings.HasPrefix(rr.Header().Get("Content-Type"), "text/calendar") || !strings.Contains(rr.Body.String(), "BEGIN:VEVENT") {
		t.Fatalf("public ics: %d %s", rr.Code, rr.Body.String())
	}
	if strings.Contains(rr.Header().Get("Content-Disposition"), "attachment") {
		t.Error("subscription feed should not be an attachment")
	}
	for name, tok := range map[string]string{"wildcard": wildTok, "read": readTok, "garbage": "pnl_live_deadbeef", "empty": ""} {
		if rr := do(http.MethodGet, "/api/v1/public/calendar/renewals.ics?token="+tok, nil, ""); rr.Code != http.StatusNotFound {
			t.Errorf("%s token must get 404, got %d", name, rr.Code)
		}
	}
	// calendar:read Token 不能用于常规 API
	if rr := do(http.MethodGet, "/api/v1/fleet/cost/summary", nil, calTok); rr.Code != http.StatusForbidden {
		t.Errorf("calendar token on summary => %d want 403", rr.Code)
	}
	// 普通 read Token 可读取成本接口
	if rr := do(http.MethodGet, "/api/v1/fleet/cost/summary", nil, readTok); rr.Code != 200 {
		t.Errorf("read token on summary => %d", rr.Code)
	}
}

func TestCostReportRoutesHaveRBACMapping(t *testing.T) {
	t.Setenv("PANEL_INIT_PASS", "AdminPass123!")
	dir := t.TempDir()
	v, _ := vault.LoadOrInit(dir)
	st, err := store.Open(dir, v)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv := NewServer(st, provider.New(dir))
	defer srv.Close()
	n := 0
	srv.registerCostReportRoutes(func(pattern string, _ http.HandlerFunc) {
		n++
		parts := strings.SplitN(pattern, " ", 2)
		mod, act, mapped := auth.ResolveRoutePermission(parts[0], parts[1])
		if !mapped || mod != "nodes" {
			t.Errorf("%s => %s/%s mapped=%v", pattern, mod, act, mapped)
		}
		if parts[0] == http.MethodPut && act != "write" {
			t.Errorf("PUT must require write: %s", pattern)
		}
	})
	if n != 9 {
		t.Errorf("registered %d routes", n)
	}
}
