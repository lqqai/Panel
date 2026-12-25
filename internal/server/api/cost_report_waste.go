package api

// cost_report_waste.go — 流量用量对比与“浪费提示”规则引擎（纯函数，阈值可配置）。

import (
	"math"
	"sort"
	"strings"
	"time"

	"panel/internal/agentcore/traffic"
)

const (
	crRuleExpired      = "expired"
	crRuleExpiring     = "expiring"
	crRuleLowTraffic   = "low_traffic"
	crRuleHighUnitCost = "high_unit_cost"
	crRuleIdle         = "idle"
	crRuleOffline      = "offline"
	crRuleTrafficHigh  = "traffic_high"
)

var crAllRules = []string{crRuleExpired, crRuleExpiring, crRuleLowTraffic, crRuleHighUnitCost, crRuleIdle, crRuleOffline, crRuleTrafficHigh}

// crRules 是可配置的规则阈值（存 settings: cost_report_rules）。
type crRules struct {
	LowTrafficPct        float64  `json:"low_traffic_pct"`           // 周期内用量低于该百分比视为低用量
	LowTrafficMinCostCNY float64  `json:"low_traffic_min_cost_cny"`  // 月成本不低于该值才算“高价节点”
	LowTrafficMinCycle   float64  `json:"low_traffic_min_cycle_pct"` // 流量周期至少已过多少百分比才判定
	ExpiringDays         int      `json:"expiring_days"`             // 距到期天数 ≤ 该值提示续费
	MaxCNYPerTB          float64  `json:"max_cny_per_tb"`            // 单位流量成本绝对阈值（CNY/TB·月）
	OutlierMultiple      float64  `json:"outlier_multiple"`          // 且高于全网中位数的倍数
	IdleCPUPct           float64  `json:"idle_cpu_pct"`
	IdleMemPct           float64  `json:"idle_mem_pct"`
	IdleLoad1            float64  `json:"idle_load1"`
	IdleMinCostCNY       float64  `json:"idle_min_cost_cny"`
	OfflineDays          int      `json:"offline_days"`
	TrafficHighPct       float64  `json:"traffic_high_pct"`
	DisabledRules        []string `json:"disabled_rules"`
}

func crDefaultRules() crRules {
	return crRules{
		LowTrafficPct: 10, LowTrafficMinCostCNY: 30, LowTrafficMinCycle: 50,
		ExpiringDays: 14, MaxCNYPerTB: 150, OutlierMultiple: 3,
		IdleCPUPct: 5, IdleMemPct: 30, IdleLoad1: 0.3, IdleMinCostCNY: 10,
		OfflineDays: 7, TrafficHighPct: 90, DisabledRules: []string{},
	}
}

func crClamp(v, lo, hi float64) float64 { return math.Min(hi, math.Max(lo, v)) }

// crSanitizeRules 把任意输入限制到合法范围；0 值（缺失字段）回退到默认值。
func crSanitizeRules(in crRules) crRules {
	d := crDefaultRules()
	pick := func(v, def, lo, hi float64) float64 {
		if v <= 0 {
			return def
		}
		return crClamp(v, lo, hi)
	}
	out := crRules{
		LowTrafficPct:        pick(in.LowTrafficPct, d.LowTrafficPct, 1, 100),
		LowTrafficMinCostCNY: pick(in.LowTrafficMinCostCNY, d.LowTrafficMinCostCNY, 0.01, 1e6),
		LowTrafficMinCycle:   pick(in.LowTrafficMinCycle, d.LowTrafficMinCycle, 1, 100),
		ExpiringDays:         int(pick(float64(in.ExpiringDays), float64(d.ExpiringDays), 1, 365)),
		MaxCNYPerTB:          pick(in.MaxCNYPerTB, d.MaxCNYPerTB, 1, 1e6),
		OutlierMultiple:      pick(in.OutlierMultiple, d.OutlierMultiple, 1, 100),
		IdleCPUPct:           pick(in.IdleCPUPct, d.IdleCPUPct, 0.1, 100),
		IdleMemPct:           pick(in.IdleMemPct, d.IdleMemPct, 1, 100),
		IdleLoad1:            pick(in.IdleLoad1, d.IdleLoad1, 0.01, 100),
		IdleMinCostCNY:       pick(in.IdleMinCostCNY, d.IdleMinCostCNY, 0.01, 1e6),
		OfflineDays:          int(pick(float64(in.OfflineDays), float64(d.OfflineDays), 1, 365)),
		TrafficHighPct:       pick(in.TrafficHighPct, d.TrafficHighPct, 1, 100),
		DisabledRules:        []string{},
	}
	known := map[string]bool{}
	for _, r := range crAllRules {
		known[r] = true
	}
	seen := map[string]bool{}
	for _, r := range in.DisabledRules {
		r = strings.ToLower(strings.TrimSpace(r))
		if known[r] && !seen[r] {
			seen[r] = true
			out.DisabledRules = append(out.DisabledRules, r)
		}
	}
	sort.Strings(out.DisabledRules)
	return out
}

func (r crRules) disabled(rule string) bool {
	for _, x := range r.DisabledRules {
		if x == rule {
			return true
		}
	}
	return false
}

// ---- 流量用量对比 ----------------------------------------------------------

type crTrafficRow struct {
	NodeID       string  `json:"node_id"`
	NodeName     string  `json:"node_name"`
	Vendor       string  `json:"vendor"`
	Group        string  `json:"group"`
	UsedBytes    int64   `json:"used_bytes"`
	LimitBytes   int64   `json:"limit_bytes"`
	UsedPct      float64 `json:"used_pct"`      // 0 表示无配额
	CyclePct     float64 `json:"cycle_pct"`     // 当前流量周期已过百分比
	ProjectedPct float64 `json:"projected_pct"` // 按周期进度外推的周期末用量百分比（进度 < 10% 时为 0）
	MonthlyCNY   float64 `json:"monthly_cny"`
	CNYPerTB     float64 `json:"cny_per_tb"` // 每 TB 配额的月成本，无配额/无价格为 0
	Expired      bool    `json:"expired"`
}

// crCycleProgress 返回流量周期已过比例 [0,1]。优先使用 agent 上报的周期，其次按重置日推算。
func crCycleProgress(a crAsset, now time.Time, loc *time.Location) float64 {
	now = now.In(loc)
	var start, end time.Time
	if s, err1 := time.ParseInLocation("2006-01-02", strings.TrimSpace(a.TrafficCycleStart), loc); err1 == nil {
		if e, err2 := time.ParseInLocation("2006-01-02", strings.TrimSpace(a.TrafficCycleEnd), loc); err2 == nil && e.After(s) {
			start, end = s, e
		}
	}
	if start.IsZero() {
		start, end = traffic.CycleWindow(now, a.TrafficResetDay)
	}
	total := end.Sub(start).Seconds()
	if total <= 0 {
		return 0
	}
	return crClamp(now.Sub(start).Seconds()/total, 0, 1)
}

func crCNYPerTB(monthlyCNY float64, limitBytes int64) float64 {
	if monthlyCNY <= 0 || limitBytes <= 0 {
		return 0
	}
	tb := float64(limitBytes) / float64(int64(1)<<40)
	return crRound2(monthlyCNY / tb)
}

// crTrafficRows 生成各节点流量用量 vs 配额的对比数据（按用量百分比降序，无配额的在后按用量降序）。
func crTrafficRows(assets []crAsset, rates map[string]float64, loc *time.Location, now time.Time) []crTrafficRow {
	rows := make([]crTrafficRow, 0, len(assets))
	for _, a := range assets {
		cny, _ := crMonthlyCNY(a.Price, a.Currency, a.Cycle, rates)
		r := crTrafficRow{
			NodeID: a.ID, NodeName: a.Name, Vendor: a.Vendor, Group: a.Group,
			UsedBytes: a.TrafficUsed, LimitBytes: a.TrafficLimit, MonthlyCNY: cny,
			Expired: crExpired(a, now),
		}
		prog := crCycleProgress(a, now, loc)
		r.CyclePct = crRound1(prog * 100)
		if a.TrafficLimit > 0 {
			r.UsedPct = crRound1(float64(a.TrafficUsed) / float64(a.TrafficLimit) * 100)
			if prog >= 0.1 {
				r.ProjectedPct = crRound1(r.UsedPct / prog)
			}
			r.CNYPerTB = crCNYPerTB(cny, a.TrafficLimit)
		}
		rows = append(rows, r)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		li, lj := rows[i].LimitBytes > 0, rows[j].LimitBytes > 0
		if li != lj {
			return li
		}
		if li && rows[i].UsedPct != rows[j].UsedPct {
			return rows[i].UsedPct > rows[j].UsedPct
		}
		if rows[i].UsedBytes != rows[j].UsedBytes {
			return rows[i].UsedBytes > rows[j].UsedBytes
		}
		return rows[i].NodeName < rows[j].NodeName
	})
	return rows
}

// ---- 浪费提示 --------------------------------------------------------------

type crFinding struct {
	Rule       string             `json:"rule"`
	Severity   string             `json:"severity"` // high | medium | low
	NodeID     string             `json:"node_id"`
	NodeName   string             `json:"node_name"`
	Vendor     string             `json:"vendor"`
	Group      string             `json:"group"`
	MonthlyCNY float64            `json:"monthly_cny"`
	SavingCNY  float64            `json:"potential_saving_cny"`
	Params     map[string]float64 `json:"params"`
}

func crSeverityRank(s string) int {
	switch s {
	case "high":
		return 0
	case "medium":
		return 1
	default:
		return 2
	}
}

func crMedian(vs []float64) float64 {
	if len(vs) == 0 {
		return 0
	}
	c := append([]float64(nil), vs...)
	sort.Float64s(c)
	n := len(c)
	if n%2 == 1 {
		return c[n/2]
	}
	return (c[n/2-1] + c[n/2]) / 2
}

// crEvaluateWaste 按规则评估所有节点，返回排好序的提示列表及去重后的“潜在月节省”合计。
func crEvaluateWaste(assets []crAsset, rates map[string]float64, rules crRules, loc *time.Location, now time.Time) (findings []crFinding, totalSavingCNY float64, medianCNYPerTB float64) {
	rules = crSanitizeRules(rules)
	// 先收集全网单位流量成本，用于离群判定（仅未过期、有配额与价格的节点）
	var cpts []float64
	for _, a := range assets {
		if crExpired(a, now) {
			continue
		}
		cny, _ := crMonthlyCNY(a.Price, a.Currency, a.Cycle, rates)
		if v := crCNYPerTB(cny, a.TrafficLimit); v > 0 {
			cpts = append(cpts, v)
		}
	}
	medianCNYPerTB = crRound2(crMedian(cpts))

	saving := map[string]float64{}
	for _, a := range assets {
		cny, _ := crMonthlyCNY(a.Price, a.Currency, a.Cycle, rates)
		add := func(rule, sev string, save float64, params map[string]float64) {
			if rules.disabled(rule) {
				return
			}
			findings = append(findings, crFinding{
				Rule: rule, Severity: sev, NodeID: a.ID, NodeName: a.Name, Vendor: a.Vendor, Group: a.Group,
				MonthlyCNY: cny, SavingCNY: crRound2(save), Params: params,
			})
			if save > saving[a.ID] {
				saving[a.ID] = save
			}
		}
		if crExpired(a, now) {
			ago := crDaysBetween(time.Unix(a.ExpireAt, 0).In(loc), now)
			add(crRuleExpired, "high", 0, map[string]float64{"days_ago": float64(ago)})
			continue // 已过期节点不再评估其它规则
		}
		if a.ExpireAt > 0 {
			left := crDaysBetween(now, time.Unix(a.ExpireAt, 0).In(loc))
			if left <= rules.ExpiringDays {
				sev := "low"
				if left <= 3 {
					sev = "high"
				} else if left <= 7 {
					sev = "medium"
				}
				add(crRuleExpiring, sev, 0, map[string]float64{
					"days_left": float64(left), "amount_cny": crPeriodCNY(a.Price, a.Currency, rates),
				})
			}
		}
		if a.TrafficLimit > 0 {
			pct := float64(a.TrafficUsed) / float64(a.TrafficLimit) * 100
			prog := crCycleProgress(a, now, loc) * 100
			if cny >= rules.LowTrafficMinCostCNY && pct < rules.LowTrafficPct && prog >= rules.LowTrafficMinCycle {
				add(crRuleLowTraffic, "medium", cny, map[string]float64{
					"used_pct": crRound1(pct), "threshold_pct": rules.LowTrafficPct, "cycle_pct": crRound1(prog),
				})
			}
			if pct >= rules.TrafficHighPct {
				add(crRuleTrafficHigh, "low", 0, map[string]float64{"used_pct": crRound1(pct), "threshold_pct": rules.TrafficHighPct})
			}
			if v := crCNYPerTB(cny, a.TrafficLimit); v > rules.MaxCNYPerTB {
				outlier := len(cpts) < 4 || v > medianCNYPerTB*rules.OutlierMultiple
				if outlier {
					save := 0.0
					if medianCNYPerTB > 0 {
						tb := float64(a.TrafficLimit) / float64(int64(1)<<40)
						save = math.Max(0, cny-medianCNYPerTB*tb)
					}
					add(crRuleHighUnitCost, "medium", save, map[string]float64{
						"cny_per_tb": v, "median_cny_per_tb": medianCNYPerTB, "threshold": rules.MaxCNYPerTB,
					})
				}
			}
		}
		if a.Online && a.HasMetrics && cny >= rules.IdleMinCostCNY &&
			a.CPUPct < rules.IdleCPUPct && a.MemPct < rules.IdleMemPct && a.Load1 < rules.IdleLoad1 {
			add(crRuleIdle, "medium", cny, map[string]float64{
				"cpu_pct": crRound1(a.CPUPct), "mem_pct": crRound1(a.MemPct), "load1": crRound2(a.Load1),
			})
		}
		if !a.IsLocal && !a.Online && a.LastSeenAt > 0 {
			off := crDaysBetween(time.Unix(a.LastSeenAt, 0).In(loc), now)
			if off >= rules.OfflineDays {
				add(crRuleOffline, "medium", 0, map[string]float64{"offline_days": float64(off)})
			}
		}
	}
	for _, v := range saving {
		totalSavingCNY += v
	}
	totalSavingCNY = crRound2(totalSavingCNY)
	sort.SliceStable(findings, func(i, j int) bool {
		ri, rj := crSeverityRank(findings[i].Severity), crSeverityRank(findings[j].Severity)
		if ri != rj {
			return ri < rj
		}
		if findings[i].MonthlyCNY != findings[j].MonthlyCNY {
			return findings[i].MonthlyCNY > findings[j].MonthlyCNY
		}
		if findings[i].NodeName != findings[j].NodeName {
			return findings[i].NodeName < findings[j].NodeName
		}
		return findings[i].Rule < findings[j].Rule
	})
	return findings, totalSavingCNY, medianCNYPerTB
}
