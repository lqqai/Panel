import { describe, expect, it } from 'vitest'
import {
  buildMonthGrid,
  buildSubscribeURL,
  collapseShares,
  currentMonth,
  describeFinding,
  fmtCNY,
  fmtCompact,
  groupByDate,
  hasCalendarScope,
  niceMax,
  shiftMonth,
  smoothPath,
  sumSaving,
  toWebcal,
  type ShareItem,
  type TFn,
  type WasteFinding,
} from './costUtils'

// 取英文分支并做 {var} 插值，便于断言
const tEn: TFn = (zh, enOrVars, vars) => {
  const tpl = typeof enOrVars === 'string' ? enOrVars : zh
  const v = typeof enOrVars === 'string' ? vars : enOrVars
  return v ? tpl.replace(/\{(\w+)\}/g, (_, k: string) => (k in v ? String(v[k]) : `{${k}}`)) : tpl
}

describe('costUtils formatting', () => {
  it('formats CNY with grouping and sign', () => {
    expect(fmtCNY(1234.5)).toBe('¥1,234.50')
    expect(fmtCNY(-3)).toBe('-¥3.00')
    expect(fmtCNY(undefined)).toBe('¥0.00')
  })
  it('compacts axis labels', () => {
    expect(fmtCompact(0)).toBe('0')
    expect(fmtCompact(1200)).toBe('1.2k')
    expect(fmtCompact(2000)).toBe('2k')
    expect(fmtCompact(2_500_000)).toBe('2.5M')
  })
  it('picks nice axis maxima', () => {
    expect(niceMax(0)).toBe(10)
    expect(niceMax(72.5)).toBe(100)
    expect(niceMax(130)).toBe(200)
    expect(niceMax(230)).toBe(250)
    expect(niceMax(400)).toBe(500)
  })
})

describe('month helpers', () => {
  it('shifts across year boundaries', () => {
    expect(shiftMonth('2025-01', -1)).toBe('2024-12')
    expect(shiftMonth('2025-12', 1)).toBe('2026-01')
    expect(shiftMonth('2025-03', -15)).toBe('2023-12')
    expect(shiftMonth('2025-03', 0)).toBe('2025-03')
  })
  it('formats current month', () => {
    expect(currentMonth(new Date(2025, 2, 9))).toBe('2025-03')
  })
  it('builds a Monday-first grid', () => {
    const g = buildMonthGrid('2025-03') // 2025-03-01 是周六
    expect(g.length).toBe(6)
    expect(g.every((w) => w.length === 7)).toBe(true)
    expect(g[0][5].date).toBe('2025-03-01')
    expect(g[0][0].date).toBe('2025-02-24')
    expect(g[0][0].inMonth).toBe(false)
    expect(g[5][0].date).toBe('2025-03-31')
    const feb = buildMonthGrid('2026-02') // 2026-02-01 是周日，共 28 天 => 5 周
    expect(feb.length).toBe(5)
    expect(feb[0][6].date).toBe('2026-02-01')
    expect(feb.flat().filter((c) => c.inMonth).length).toBe(28)
    const leap = buildMonthGrid('2024-02')
    expect(leap.flat().filter((c) => c.inMonth).length).toBe(29)
    expect(buildMonthGrid('2025-09').length).toBe(5) // 周一开头的 30 天
  })
  it('groups items by date', () => {
    const g = groupByDate([{ date: 'a', n: 1 }, { date: 'b', n: 2 }, { date: 'a', n: 3 }])
    expect(g.a.map((x) => x.n)).toEqual([1, 3])
    expect(g.b.length).toBe(1)
  })
})

describe('chart helpers', () => {
  it('emits a bezier path', () => {
    expect(smoothPath([])).toBe('')
    expect(smoothPath([{ x: 1, y: 2 }])).toBe('M 1.0 2.0')
    const d = smoothPath([{ x: 0, y: 0 }, { x: 10, y: 10 }, { x: 20, y: 0 }])
    expect(d.startsWith('M 0.0 0.0 C ')).toBe(true)
    expect((d.match(/ C /g) || []).length).toBe(2)
    expect(d.endsWith('20.0 0.0')).toBe(true)
  })
  it('collapses small shares into "other"', () => {
    const mk = (key: string, v: number): ShareItem => ({ key, nodes: 1, monthly_cny: v, annual_cny: v * 12, share_pct: v, by_currency: {} })
    const items = ['a', 'b', 'c', 'd', 'e', 'f', 'g', 'h'].map((k, i) => mk(k, 30 - i * 3))
    const out = collapseShares(items, 6)
    expect(out.length).toBe(6)
    expect(out[5].key).toBe('__other__')
    expect(out[5].nodes).toBe(3)
    expect(out[5].monthly_cny).toBe(15 + 12 + 9)
    expect(collapseShares(items.slice(0, 3), 6).length).toBe(3)
  })
})

describe('subscription helpers', () => {
  it('builds subscription and webcal URLs', () => {
    const u = buildSubscribeURL('https://panel.example.com/', 'pnl_live_abc', '7,1', 'en')
    expect(u).toBe('https://panel.example.com/api/v1/public/calendar/renewals.ics?token=pnl_live_abc&alarm=7%2C1&lang=en')
    expect(toWebcal(u).startsWith('webcal://panel.example.com/')).toBe(true)
    expect(toWebcal('http://x/y')).toBe('webcal://x/y')
  })
  it('detects calendar scope', () => {
    expect(hasCalendarScope('["calendar:read"]')).toBe(true)
    expect(hasCalendarScope('["Calendar"]')).toBe(true)
    expect(hasCalendarScope('["*"]')).toBe(false)
    expect(hasCalendarScope('not json')).toBe(false)
  })
})

describe('describeFinding', () => {
  const base: Omit<WasteFinding, 'rule' | 'params'> = {
    severity: 'medium',
    node_id: 'n1',
    node_name: 'tokyo',
    vendor: '',
    group: '',
    monthly_cny: 60,
    potential_saving_cny: 60,
  }
  it('renders every rule with params', () => {
    const cases: [string, Record<string, number>, RegExp][] = [
      ['expired', { days_ago: 14 }, /14 days ago/],
      ['expiring', { days_left: 5, amount_cny: 72.5 }, /in 5 days.*72\.5/],
      ['expiring', { days_left: 0, amount_cny: 10 }, /today/],
      ['low_traffic', { used_pct: 4.9, threshold_pct: 10, cycle_pct: 72.5 }, /73% elapsed, only 4\.9%/],
      ['high_unit_cost', { cny_per_tb: 300, median_cny_per_tb: 11, threshold: 150 }, /¥300\/TB.*median ¥11/],
      ['idle', { cpu_pct: 1, mem_pct: 10, load1: 0.05 }, /CPU 1% · Mem 10% · load 0\.05/],
      ['offline', { offline_days: 10 }, /10 days/],
      ['traffic_high', { used_pct: 95, threshold_pct: 90 }, /95% used/],
    ]
    for (const [rule, params, re] of cases) {
      const f = describeFinding({ ...base, rule, params }, tEn)
      expect(f.title.length).toBeGreaterThan(0)
      expect(f.advice.length).toBeGreaterThan(0)
      expect(f.detail).toMatch(re)
      expect(f.detail).not.toMatch(/\{\w+\}/)
    }
    expect(describeFinding({ ...base, rule: 'mystery', params: {} }, tEn).title).toBe('mystery')
  })
  it('dedupes savings per node', () => {
    const f = (id: string, s: number): WasteFinding => ({ ...base, rule: 'idle', node_id: id, params: {}, potential_saving_cny: s })
    expect(sumSaving([f('a', 10), f('a', 30), f('b', 5.5)])).toBe(35.5)
  })
})
