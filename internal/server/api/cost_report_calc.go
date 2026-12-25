package api

// cost_report_calc.go — 服务器资产与成本报表的纯计算逻辑（无 I/O，便于单元测试）。
//
// 口径说明（界面同样会展示）：
//   - 不新增历史快照表，历史月份按“当前配置回溯推算”：以节点的到期日 expire_at 为锚点，
//     按计费周期向前/向后逐期推算付款日；节点添加到面板（created_at）之前的周期不计入。
//   - 摊销口径（amortized）：每个“活跃月”整月计入 价格/周期月数 × 汇率；
//     节点已过期（expire_at < now）则到期当月之后不再计入；未过期节点默认未来续费。
//   - 现金口径（cash）：在每个付款日计入整期价格 × 汇率；一次性买断(onetime)只在
//     created_at 所在月计一次现金，摊销为 0（与既有 monthlyCostCNYDynamic 一致）。
//   - 月末边界：月份运算采用“截断到月末”（1/31 + 1 月 = 2/28 或 2/29），且始终从锚点日期
//     一次性计算，避免逐月累加造成日期漂移。

import (
	"math"
	"sort"
	"strings"
	"time"
)

// crAsset 是成本报表使用的节点资产快照（与 hub / store 解耦）。
type crAsset struct {
	ID        string
	Name      string
	Vendor    string // provider
	Group     string // node_group
	Price     float64
	Currency  string
	Cycle     string
	ExpireAt  int64
	CreatedAt int64

	IsLocal    bool
	Online     bool
	LastSeenAt int64

	TrafficUsed       int64
	TrafficLimit      int64
	TrafficResetDay   int
	TrafficCycleStart string // 2006-01-02
	TrafficCycleEnd   string // 2006-01-02（不含）

	HasMetrics bool
	CPUPct     float64
	MemPct     float64
	Load1      float64
}

// crCycleMonths 返回计费周期对应的月数；onetime 返回 0；未知周期按月付处理（与既有逻辑一致）。
func crCycleMonths(cycle string) int {
	switch strings.ToLower(strings.TrimSpace(cycle)) {
	case "quarterly":
		return 3
	case "semiannual":
		return 6
	case "annual":
		return 12
	case "onetime":
		return 0
	default:
		return 1
	}
}

func crNormCurrency(c string) string {
	c = strings.ToUpper(strings.TrimSpace(c))
	if c == "" {
		return "CNY"
	}
	return c
}

// crRate 返回币种兑 CNY 汇率；缺失时按 1.0 处理并返回 missing=true。
func crRate(rates map[string]float64, currency string) (rate float64, missing bool) {
	c := crNormCurrency(currency)
	if c == "CNY" {
		return 1, false
	}
	if r, ok := rates[c]; ok && r > 0 {
		return r, false
	}
	return 1, true
}

func crRound2(v float64) float64 { return math.Round(v*100) / 100 }
func crRound1(v float64) float64 { return math.Round(v*10) / 10 }

// crMonthlyCNY 把一期价格折算为“每月 CNY”（保留两位小数，与 monthlyCostCNYDynamic 一致）。
func crMonthlyCNY(price float64, currency, cycle string, rates map[string]float64) (cny float64, fxMissing bool) {
	if price <= 0 {
		return 0, false
	}
	m := crCycleMonths(cycle)
	rate, missing := crRate(rates, currency)
	if m == 0 {
		return 0, missing
	}
	return crRound2(price / float64(m) * rate), missing
}

// crPeriodCNY 把一期价格折算为 CNY（现金口径）。
func crPeriodCNY(price float64, currency string, rates map[string]float64) float64 {
	if price <= 0 {
		return 0
	}
	rate, _ := crRate(rates, currency)
	return crRound2(price * rate)
}

func crFloorDiv(a, b int) int {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

// crAddMonths 在 t 上加 n 个月，日期超出目标月天数时截断到月末（保留时分秒与时区）。
func crAddMonths(t time.Time, n int) time.Time {
	y, m, d := t.Date()
	hh, mm, ss := t.Clock()
	total := y*12 + int(m) - 1 + n
	ny := crFloorDiv(total, 12)
	nm := total - ny*12 + 1
	last := time.Date(ny, time.Month(nm)+1, 0, 0, 0, 0, 0, t.Location()).Day()
	if d > last {
		d = last
	}
	return time.Date(ny, time.Month(nm), d, hh, mm, ss, t.Nanosecond(), t.Location())
}

func crMonthStart(t time.Time) time.Time {
	y, m, _ := t.Date()
	return time.Date(y, m, 1, 0, 0, 0, 0, t.Location())
}

func crDateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// crDaysBetween 返回 a、b 两个日期（按 loc 自然日）相差的天数 b-a。
func crDaysBetween(a, b time.Time) int {
	da := crDateOnly(a)
	db := crDateOnly(b.In(a.Location()))
	return int(math.Round(db.Sub(da).Hours() / 24))
}

// crExpired 判定节点是否已过期未处理。
func crExpired(a crAsset, now time.Time) bool {
	return a.ExpireAt > 0 && a.ExpireAt < now.Unix()
}

// crActiveInMonth 判定节点在 [ms, me) 月份内是否参与摊销。
func crActiveInMonth(a crAsset, ms, me time.Time, now time.Time) bool {
	if a.CreatedAt > 0 && a.CreatedAt >= me.Unix() {
		return false
	}
	if crExpired(a, now) && a.ExpireAt < ms.Unix() {
		return false
	}
	return true
}

// ---- 付款 / 续费事件 -------------------------------------------------------

const (
	crKindPaid     = "paid"     // 历史推算已付款
	crKindDue      = "due"      // 下一次续费（expire_at）
	crKindForecast = "forecast" // 更远期的预测续费
	crKindExpired  = "expired"  // 已过期未续费
	crKindExpiry   = "expiry"   // 一次性买断到期提醒（金额 0）
)

type crPayment struct {
	NodeID    string
	NodeName  string
	Vendor    string
	Group     string
	Date      time.Time
	Kind      string
	Amount    float64
	Currency  string
	AmountCNY float64
	Cycle     string
	ExpireAt  int64
}

// crCountsAsCash 返回该事件是否计入现金口径。
func crCountsAsCash(kind string) bool {
	return kind == crKindPaid || kind == crKindDue || kind == crKindForecast
}

// crPayments 生成节点在 [from, to) 内的付款/续费事件。
func crPayments(a crAsset, rates map[string]float64, loc *time.Location, now, from, to time.Time) []crPayment {
	mk := func(d time.Time, kind string) crPayment {
		return crPayment{
			NodeID: a.ID, NodeName: a.Name, Vendor: a.Vendor, Group: a.Group,
			Date: d, Kind: kind, Amount: a.Price, Currency: crNormCurrency(a.Currency),
			AmountCNY: crPeriodCNY(a.Price, a.Currency, rates), Cycle: a.Cycle, ExpireAt: a.ExpireAt,
		}
	}
	in := func(d time.Time) bool { return !d.Before(from) && d.Before(to) }
	var out []crPayment
	months := crCycleMonths(a.Cycle)

	if months == 0 { // onetime
		if a.Price > 0 && a.CreatedAt > 0 {
			if d := time.Unix(a.CreatedAt, 0).In(loc); in(d) {
				out = append(out, mk(d, crKindPaid))
			}
		}
		if a.ExpireAt > 0 {
			d := time.Unix(a.ExpireAt, 0).In(loc)
			if in(d) {
				p := mk(d, crKindExpiry)
				p.Amount, p.AmountCNY = 0, 0
				if a.ExpireAt < now.Unix() {
					p.Kind = crKindExpired
				}
				out = append(out, p)
			}
		}
		return out
	}
	if a.ExpireAt <= 0 {
		return nil // 无到期日，无法定位付款日
	}
	anchor := time.Unix(a.ExpireAt, 0).In(loc)
	expired := a.ExpireAt < now.Unix()

	// k=0：下一次续费（或已过期未续）
	if in(anchor) {
		kind := crKindDue
		if expired {
			kind = crKindExpired
		}
		out = append(out, mk(anchor, kind))
	}
	// 未来预测：仅对未过期节点假设持续续费
	if !expired {
		for j := 1; j <= 600; j++ {
			d := crAddMonths(anchor, j*months)
			if !d.Before(to) {
				break
			}
			if in(d) {
				out = append(out, mk(d, crKindForecast))
			}
		}
	}
	// 历史推算：D_k = anchor - k*months，付款覆盖 [D_k, D_{k-1})
	for k := 1; k <= 600; k++ {
		d := crAddMonths(anchor, -k*months)
		periodEnd := crAddMonths(anchor, -(k-1)*months)
		if a.CreatedAt > 0 && periodEnd.Unix() <= a.CreatedAt {
			break // 该周期结束于节点加入面板之前
		}
		if d.Before(from) {
			break
		}
		if d.After(now) {
			continue // 预付多期的情形：付款发生在过去未知时点，不推算
		}
		if in(d) {
			out = append(out, mk(d, crKindPaid))
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Date.Equal(out[j].Date) {
			return out[i].Date.Before(out[j].Date)
		}
		return out[i].NodeName < out[j].NodeName
	})
	return out
}

// ---- 趋势 -----------------------------------------------------------------

type crTrendPoint struct {
	Month        string  `json:"month"`
	AmortizedCNY float64 `json:"amortized_cny"`
	CashCNY      float64 `json:"cash_cny"`
	Nodes        int     `json:"nodes"`
	Forecast     bool    `json:"forecast"`
}

type crYearPoint struct {
	Year           int     `json:"year"`
	AmortizedCNY   float64 `json:"amortized_cny"`
	CashCNY        float64 `json:"cash_cny"`
	ForecastMonths int     `json:"forecast_months"`
}

// crBuildTrendRange 生成 [first, last] 月份（均为月初）的逐月趋势。
func crBuildTrendRange(assets []crAsset, rates map[string]float64, loc *time.Location, now, first, last time.Time) ([]crTrendPoint, []string) {
	first = crMonthStart(first.In(loc))
	last = crMonthStart(last.In(loc))
	if last.Before(first) {
		return nil, nil
	}
	curMonth := crMonthStart(now.In(loc))
	var pts []crTrendPoint
	idx := map[string]int{}
	for m := first; !m.After(last); m = crAddMonths(m, 1) {
		key := m.Format("2006-01")
		idx[key] = len(pts)
		pts = append(pts, crTrendPoint{Month: key, Forecast: m.After(curMonth)})
	}
	end := crAddMonths(last, 1)
	fxMissing := map[string]bool{}
	for _, a := range assets {
		mcny, miss := crMonthlyCNY(a.Price, a.Currency, a.Cycle, rates)
		if miss && a.Price > 0 {
			fxMissing[crNormCurrency(a.Currency)] = true
		}
		for m := first; !m.After(last); m = crAddMonths(m, 1) {
			if a.Price > 0 && crActiveInMonth(a, m, crAddMonths(m, 1), now) {
				i := idx[m.Format("2006-01")]
				pts[i].Nodes++
				pts[i].AmortizedCNY += mcny
			}
		}
		for _, p := range crPayments(a, rates, loc, now, first, end) {
			if !crCountsAsCash(p.Kind) {
				continue
			}
			if i, ok := idx[p.Date.Format("2006-01")]; ok {
				pts[i].CashCNY += p.AmountCNY
			}
		}
	}
	for i := range pts {
		pts[i].AmortizedCNY = crRound2(pts[i].AmortizedCNY)
		pts[i].CashCNY = crRound2(pts[i].CashCNY)
	}
	miss := make([]string, 0, len(fxMissing))
	for k := range fxMissing {
		miss = append(miss, k)
	}
	sort.Strings(miss)
	return pts, miss
}

// crBuildTrend 生成 “过去 back 个月（含当月）+ 未来 ahead 个月” 的趋势。
func crBuildTrend(assets []crAsset, rates map[string]float64, loc *time.Location, now time.Time, back, ahead int) ([]crTrendPoint, []string) {
	if back < 1 {
		back = 1
	}
	if ahead < 0 {
		ahead = 0
	}
	cur := crMonthStart(now.In(loc))
	return crBuildTrendRange(assets, rates, loc, now, crAddMonths(cur, -(back-1)), crAddMonths(cur, ahead))
}

// crAggregateYears 把逐月趋势按自然年汇总。
func crAggregateYears(pts []crTrendPoint) []crYearPoint {
	byYear := map[int]*crYearPoint{}
	var years []int
	for _, p := range pts {
		if len(p.Month) < 4 {
			continue
		}
		y := 0
		for _, c := range p.Month[:4] {
			y = y*10 + int(c-'0')
		}
		yp := byYear[y]
		if yp == nil {
			yp = &crYearPoint{Year: y}
			byYear[y] = yp
			years = append(years, y)
		}
		yp.AmortizedCNY += p.AmortizedCNY
		yp.CashCNY += p.CashCNY
		if p.Forecast {
			yp.ForecastMonths++
		}
	}
	sort.Ints(years)
	out := make([]crYearPoint, 0, len(years))
	for _, y := range years {
		yp := byYear[y]
		yp.AmortizedCNY = crRound2(yp.AmortizedCNY)
		yp.CashCNY = crRound2(yp.CashCNY)
		out = append(out, *yp)
	}
	return out
}

// ---- 分摊 -----------------------------------------------------------------

type crShare struct {
	Key        string             `json:"key"` // 空串表示未设置
	Nodes      int                `json:"nodes"`
	MonthlyCNY float64            `json:"monthly_cny"`
	AnnualCNY  float64            `json:"annual_cny"`
	SharePct   float64            `json:"share_pct"`
	ByCurrency map[string]float64 `json:"by_currency"`
}

// crBreakdown 按 vendor / group 分摊当前每月成本（仅统计未过期节点）。
func crBreakdown(assets []crAsset, rates map[string]float64, by string, now time.Time) (items []crShare, totalMonthly float64, excludedExpired int) {
	m := map[string]*crShare{}
	for _, a := range assets {
		if crExpired(a, now) {
			excludedExpired++
			continue
		}
		key := strings.TrimSpace(a.Vendor)
		if by == "group" {
			key = strings.TrimSpace(a.Group)
		}
		s := m[key]
		if s == nil {
			s = &crShare{Key: key, ByCurrency: map[string]float64{}}
			m[key] = s
		}
		s.Nodes++
		cny, _ := crMonthlyCNY(a.Price, a.Currency, a.Cycle, rates)
		s.MonthlyCNY += cny
		if mm := crCycleMonths(a.Cycle); a.Price > 0 && mm > 0 {
			c := crNormCurrency(a.Currency)
			s.ByCurrency[c] = crRound2(s.ByCurrency[c] + a.Price/float64(mm))
		}
		totalMonthly += cny
	}
	items = make([]crShare, 0, len(m))
	for _, s := range m {
		s.MonthlyCNY = crRound2(s.MonthlyCNY)
		s.AnnualCNY = crRound2(s.MonthlyCNY * 12)
		if totalMonthly > 0 {
			s.SharePct = crRound1(s.MonthlyCNY / totalMonthly * 100)
		}
		items = append(items, *s)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].MonthlyCNY != items[j].MonthlyCNY {
			return items[i].MonthlyCNY > items[j].MonthlyCNY
		}
		return items[i].Key < items[j].Key
	})
	return items, crRound2(totalMonthly), excludedExpired
}

// ---- 续费日历 --------------------------------------------------------------

type crRenewal struct {
	NodeID    string  `json:"node_id"`
	NodeName  string  `json:"node_name"`
	Vendor    string  `json:"vendor"`
	Group     string  `json:"group"`
	Date      string  `json:"date"` // 2006-01-02
	Kind      string  `json:"kind"`
	Amount    float64 `json:"amount"`
	Currency  string  `json:"currency"`
	AmountCNY float64 `json:"amount_cny"`
	Cycle     string  `json:"cycle"`
	DaysLeft  int     `json:"days_left"`
}

func crToRenewal(p crPayment, now time.Time) crRenewal {
	return crRenewal{
		NodeID: p.NodeID, NodeName: p.NodeName, Vendor: p.Vendor, Group: p.Group,
		Date: p.Date.Format("2006-01-02"), Kind: p.Kind, Amount: p.Amount, Currency: p.Currency,
		AmountCNY: p.AmountCNY, Cycle: p.Cycle, DaysLeft: crDaysBetween(now, p.Date),
	}
}

// crRenewalsInRange 汇总所有节点在 [from, to) 的事件，按日期、节点名排序。
func crRenewalsInRange(assets []crAsset, rates map[string]float64, loc *time.Location, now, from, to time.Time, kinds map[string]bool) []crRenewal {
	var ps []crPayment
	for _, a := range assets {
		for _, p := range crPayments(a, rates, loc, now, from, to) {
			if kinds == nil || kinds[p.Kind] {
				ps = append(ps, p)
			}
		}
	}
	sort.SliceStable(ps, func(i, j int) bool {
		if !ps[i].Date.Equal(ps[j].Date) {
			return ps[i].Date.Before(ps[j].Date)
		}
		if ps[i].NodeName != ps[j].NodeName {
			return ps[i].NodeName < ps[j].NodeName
		}
		return ps[i].NodeID < ps[j].NodeID
	})
	out := make([]crRenewal, 0, len(ps))
	for _, p := range ps {
		out = append(out, crToRenewal(p, now))
	}
	return out
}

type crRenewalTotals struct {
	Count      int                `json:"count"`
	DueCNY     float64            `json:"due_cny"`     // due + forecast
	PaidCNY    float64            `json:"paid_cny"`    // 历史推算
	ByCurrency map[string]float64 `json:"by_currency"` // 原币种合计（due + forecast + paid）
	Expired    int                `json:"expired_count"`
}

func crTotalRenewals(items []crRenewal) crRenewalTotals {
	t := crRenewalTotals{ByCurrency: map[string]float64{}}
	for _, it := range items {
		t.Count++
		switch it.Kind {
		case crKindDue, crKindForecast:
			t.DueCNY += it.AmountCNY
			t.ByCurrency[it.Currency] += it.Amount
		case crKindPaid:
			t.PaidCNY += it.AmountCNY
			t.ByCurrency[it.Currency] += it.Amount
		case crKindExpired:
			t.Expired++
		}
	}
	t.DueCNY = crRound2(t.DueCNY)
	t.PaidCNY = crRound2(t.PaidCNY)
	for k, v := range t.ByCurrency {
		t.ByCurrency[k] = crRound2(v)
	}
	return t
}

// ---- 概览 -----------------------------------------------------------------

type crSummary struct {
	TotalNodes        int                `json:"total_nodes"`
	PricedNodes       int                `json:"priced_nodes"`
	MonthlyCNY        float64            `json:"monthly_cny"`
	AnnualCNY         float64            `json:"annual_cny"`
	MonthlyByCurrency map[string]float64 `json:"monthly_by_currency"`
	ThisMonthCashCNY  float64            `json:"this_month_cash_cny"`
	Next30dCNY        float64            `json:"next_30d_cny"`
	Next90dCNY        float64            `json:"next_90d_cny"`
	YTDAmortizedCNY   float64            `json:"ytd_amortized_cny"`
	YTDCashCNY        float64            `json:"ytd_cash_cny"`
	PrevMonthCNY      float64            `json:"prev_month_cny"`
	MoMChangePct      float64            `json:"mom_change_pct"`
	ExpiringCount     int                `json:"expiring_count"`
	ExpiredCount      int                `json:"expired_count"`
	FXMissing         []string           `json:"fx_missing"`
}

func crBuildSummary(assets []crAsset, rates map[string]float64, loc *time.Location, now time.Time, expiringDays int) crSummary {
	sum := crSummary{TotalNodes: len(assets), MonthlyByCurrency: map[string]float64{}, FXMissing: []string{}}
	missing := map[string]bool{}
	for _, a := range assets {
		if crExpired(a, now) {
			sum.ExpiredCount++
			continue
		}
		if a.ExpireAt > 0 && crDaysBetween(now, time.Unix(a.ExpireAt, 0).In(loc)) <= expiringDays {
			sum.ExpiringCount++
		}
		cny, miss := crMonthlyCNY(a.Price, a.Currency, a.Cycle, rates)
		if a.Price > 0 {
			sum.PricedNodes++
			if miss {
				missing[crNormCurrency(a.Currency)] = true
			}
		}
		sum.MonthlyCNY += cny
		if mm := crCycleMonths(a.Cycle); a.Price > 0 && mm > 0 {
			c := crNormCurrency(a.Currency)
			sum.MonthlyByCurrency[c] = crRound2(sum.MonthlyByCurrency[c] + a.Price/float64(mm))
		}
	}
	sum.MonthlyCNY = crRound2(sum.MonthlyCNY)
	sum.AnnualCNY = crRound2(sum.MonthlyCNY * 12)
	for k := range missing {
		sum.FXMissing = append(sum.FXMissing, k)
	}
	sort.Strings(sum.FXMissing)

	cur := crMonthStart(now.In(loc))
	jan := time.Date(cur.Year(), 1, 1, 0, 0, 0, 0, loc)
	pts, _ := crBuildTrendRange(assets, rates, loc, now, crAddMonths(jan, 0), cur)
	prev := crAddMonths(cur, -1)
	prevPts, _ := crBuildTrendRange(assets, rates, loc, now, prev, prev)
	if len(prevPts) == 1 {
		sum.PrevMonthCNY = prevPts[0].AmortizedCNY
	}
	var curAmort float64
	for i, p := range pts {
		sum.YTDAmortizedCNY += p.AmortizedCNY
		sum.YTDCashCNY += p.CashCNY
		if i == len(pts)-1 {
			sum.ThisMonthCashCNY = p.CashCNY
			curAmort = p.AmortizedCNY
		}
	}
	sum.YTDAmortizedCNY = crRound2(sum.YTDAmortizedCNY)
	sum.YTDCashCNY = crRound2(sum.YTDCashCNY)
	if sum.PrevMonthCNY > 0 {
		sum.MoMChangePct = crRound1((curAmort - sum.PrevMonthCNY) / sum.PrevMonthCNY * 100)
	}

	day0 := crDateOnly(now.In(loc))
	for _, r := range crRenewalsInRange(assets, rates, loc, now, day0, day0.AddDate(0, 0, 90), map[string]bool{crKindDue: true, crKindForecast: true}) {
		sum.Next90dCNY += r.AmountCNY
		if r.DaysLeft < 30 {
			sum.Next30dCNY += r.AmountCNY
		}
	}
	sum.Next30dCNY = crRound2(sum.Next30dCNY)
	sum.Next90dCNY = crRound2(sum.Next90dCNY)
	return sum
}
