// 成本报表：类型定义与纯函数（无 React 依赖，便于单元测试）。

export type TFn = (
  zh: string,
  enOrVars?: string | Record<string, string | number>,
  vars?: Record<string, string | number>,
) => string

export interface CostSummary {
  total_nodes: number
  priced_nodes: number
  monthly_cny: number
  annual_cny: number
  monthly_by_currency: Record<string, number>
  this_month_cash_cny: number
  next_30d_cny: number
  next_90d_cny: number
  ytd_amortized_cny: number
  ytd_cash_cny: number
  prev_month_cny: number
  mom_change_pct: number
  expiring_count: number
  expired_count: number
  fx_missing: string[]
}

export interface TrendPoint {
  month: string
  amortized_cny: number
  cash_cny: number
  nodes: number
  forecast: boolean
}

export interface YearPoint {
  year: number
  amortized_cny: number
  cash_cny: number
  forecast_months: number
}

export interface ShareItem {
  key: string
  nodes: number
  monthly_cny: number
  annual_cny: number
  share_pct: number
  by_currency: Record<string, number>
}

export type RenewalKind = 'paid' | 'due' | 'forecast' | 'expired' | 'expiry'

export interface RenewalItem {
  node_id: string
  node_name: string
  vendor: string
  group: string
  date: string // YYYY-MM-DD
  kind: RenewalKind
  amount: number
  currency: string
  amount_cny: number
  cycle: string
  days_left: number
}

export interface RenewalTotals {
  count: number
  due_cny: number
  paid_cny: number
  by_currency: Record<string, number>
  expired_count: number
}

export interface TrafficRow {
  node_id: string
  node_name: string
  vendor: string
  group: string
  used_bytes: number
  limit_bytes: number
  used_pct: number
  cycle_pct: number
  projected_pct: number
  monthly_cny: number
  cny_per_tb: number
  expired: boolean
}

export type Severity = 'high' | 'medium' | 'low'

export interface WasteFinding {
  rule: string
  severity: Severity
  node_id: string
  node_name: string
  vendor: string
  group: string
  monthly_cny: number
  potential_saving_cny: number
  params: Record<string, number>
}

export interface CostRules {
  low_traffic_pct: number
  low_traffic_min_cost_cny: number
  low_traffic_min_cycle_pct: number
  expiring_days: number
  max_cny_per_tb: number
  outlier_multiple: number
  idle_cpu_pct: number
  idle_mem_pct: number
  idle_load1: number
  idle_min_cost_cny: number
  offline_days: number
  traffic_high_pct: number
  disabled_rules: string[]
}

// ---- 数字格式化 ------------------------------------------------------------

const nf2 = new Intl.NumberFormat('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })

export function fmtCNY(n: number | undefined | null): string {
  const v = Number(n || 0)
  return `${v < 0 ? '-' : ''}¥${nf2.format(Math.abs(v))}`
}

/** 坐标轴短标签：1234 -> 1.2k */
export function fmtCompact(n: number): string {
  const v = Math.abs(n)
  if (v >= 1_000_000) return `${(n / 1_000_000).toFixed(1).replace(/\.0$/, '')}M`
  if (v >= 1_000) return `${(n / 1_000).toFixed(1).replace(/\.0$/, '')}k`
  return String(Math.round(n * 10) / 10)
}

export function fmtPct(n: number | undefined | null, digits = 1): string {
  return `${Number(n || 0).toFixed(digits)}%`
}

// ---- 月份 / 日历 -----------------------------------------------------------

export function currentMonth(now = new Date()): string {
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`
}

export function shiftMonth(ym: string, delta: number): string {
  const [y, m] = ym.split('-').map(Number)
  const total = y * 12 + (m - 1) + delta
  const ny = Math.floor(total / 12)
  const nm = total - ny * 12 + 1
  return `${ny}-${String(nm).padStart(2, '0')}`
}

export interface CalendarCell {
  date: string // YYYY-MM-DD
  day: number
  inMonth: boolean
}

/** 周一为每周第一天的月视图网格（4~6 行 × 7 列）。 */
export function buildMonthGrid(ym: string): CalendarCell[][] {
  const [y, m] = ym.split('-').map(Number)
  const first = new Date(Date.UTC(y, m - 1, 1))
  const lead = (first.getUTCDay() + 6) % 7 // 周一=0
  const daysInMonth = new Date(Date.UTC(y, m, 0)).getUTCDate()
  const weeks = Math.ceil((lead + daysInMonth) / 7)
  const out: CalendarCell[][] = []
  for (let w = 0; w < weeks; w++) {
    const row: CalendarCell[] = []
    for (let d = 0; d < 7; d++) {
      const dt = new Date(Date.UTC(y, m - 1, 1 - lead + w * 7 + d))
      const iso = dt.toISOString().slice(0, 10)
      row.push({ date: iso, day: dt.getUTCDate(), inMonth: dt.getUTCMonth() === m - 1 })
    }
    out.push(row)
  }
  return out
}

export function groupByDate<T extends { date: string }>(items: T[]): Record<string, T[]> {
  const out: Record<string, T[]> = {}
  for (const it of items) {
    ;(out[it.date] ||= []).push(it)
  }
  return out
}

// ---- 图表辅助 --------------------------------------------------------------

/** 把最大值向上取整到“好看”的刻度上限（1/2/2.5/5 × 10^n）。 */
export function niceMax(v: number): number {
  if (!Number.isFinite(v) || v <= 0) return 10
  const exp = Math.floor(Math.log10(v))
  const base = Math.pow(10, exp)
  for (const m of [1, 2, 2.5, 5, 10]) {
    if (v <= m * base) return m * base
  }
  return 10 * base
}

export interface XY {
  x: number
  y: number
}

/** Catmull-Rom → 三次贝塞尔的平滑折线路径。 */
export function smoothPath(pts: XY[], tension = 0.5): string {
  if (pts.length === 0) return ''
  if (pts.length === 1) return `M ${pts[0].x.toFixed(1)} ${pts[0].y.toFixed(1)}`
  let d = `M ${pts[0].x.toFixed(1)} ${pts[0].y.toFixed(1)}`
  for (let i = 0; i < pts.length - 1; i++) {
    const p0 = pts[i - 1] || pts[i]
    const p1 = pts[i]
    const p2 = pts[i + 1]
    const p3 = pts[i + 2] || p2
    const c1 = { x: p1.x + ((p2.x - p0.x) * tension) / 3, y: p1.y + ((p2.y - p0.y) * tension) / 3 }
    const c2 = { x: p2.x - ((p3.x - p1.x) * tension) / 3, y: p2.y - ((p3.y - p1.y) * tension) / 3 }
    d += ` C ${c1.x.toFixed(1)} ${c1.y.toFixed(1)}, ${c2.x.toFixed(1)} ${c2.y.toFixed(1)}, ${p2.x.toFixed(1)} ${p2.y.toFixed(1)}`
  }
  return d
}

/** 灰阶系列的透明度阶梯（中性底色 + 单主色比例）。 */
export const SHARE_SHADES = [0.88, 0.66, 0.48, 0.34, 0.22, 0.13]

/** 取前 max-1 项，其余合并为“其他”（key 使用 __other__）。 */
export function collapseShares(items: ShareItem[], max = SHARE_SHADES.length): ShareItem[] {
  if (items.length <= max) return items
  const head = items.slice(0, max - 1)
  const rest = items.slice(max - 1)
  const other: ShareItem = {
    key: '__other__',
    nodes: rest.reduce((a, b) => a + b.nodes, 0),
    monthly_cny: Math.round(rest.reduce((a, b) => a + b.monthly_cny, 0) * 100) / 100,
    annual_cny: Math.round(rest.reduce((a, b) => a + b.annual_cny, 0) * 100) / 100,
    share_pct: Math.round(rest.reduce((a, b) => a + b.share_pct, 0) * 10) / 10,
    by_currency: {},
  }
  return [...head, other]
}

// ---- 订阅链接 --------------------------------------------------------------

export const CALENDAR_SCOPE = 'calendar:read'

export const ALARM_PRESETS = ['7,1', '1', '3', '0', 'none'] as const

export function buildSubscribeURL(origin: string, token: string, alarm: string, lang: 'zh' | 'en'): string {
  const q = new URLSearchParams({ token, alarm, lang })
  return `${origin.replace(/\/+$/, '')}/api/v1/public/calendar/renewals.ics?${q.toString()}`
}

export function toWebcal(url: string): string {
  return url.replace(/^https?:/i, 'webcal:')
}

export function hasCalendarScope(scopesJSON: string): boolean {
  try {
    const arr = JSON.parse(scopesJSON) as unknown
    return Array.isArray(arr) && arr.some((s) => typeof s === 'string' && ['calendar:read', 'calendar'].includes(s.trim().toLowerCase()))
  } catch {
    return false
  }
}

// ---- 浪费提示文案（双语，随语言切换）---------------------------------------

export interface FindingText {
  title: string
  detail: string
  advice: string
}

const n1 = (v: number | undefined) => (Math.round((v ?? 0) * 10) / 10).toString()
const n0 = (v: number | undefined) => Math.round(v ?? 0).toString()

export function describeFinding(f: WasteFinding, t: TFn): FindingText {
  const p = f.params || {}
  switch (f.rule) {
    case 'expired':
      return {
        title: t('已过期未处理', 'Expired, not handled'),
        detail: t('已过期 {d} 天，仍保留在面板中。', 'Expired {d} days ago but still listed.', { d: n0(p.days_ago) }),
        advice: t('已续费请更新到期日；不再使用请删除节点。', 'Update the expiry date if renewed, or remove the node if no longer used.'),
      }
    case 'expiring':
      return {
        title: t('即将到期未续费', 'Expiring soon'),
        detail:
          (p.days_left ?? 0) <= 0
            ? t('今天到期，续费金额约 ¥{a}。', 'Expires today; renewal ≈ ¥{a}.', { a: n1(p.amount_cny) })
            : t('{d} 天后到期，续费金额约 ¥{a}。', 'Expires in {d} days; renewal ≈ ¥{a}.', { d: n0(p.days_left), a: n1(p.amount_cny) }),
        advice: t('提前确认是否续费，并对比同类套餐价格。', 'Confirm the renewal early and compare similar plans.'),
      }
    case 'low_traffic':
      return {
        title: t('高价节点流量用量偏低', 'High-cost node, low traffic'),
        detail: t('流量周期已过 {c}%，仅用了 {u}%（阈值 {th}%）。', 'Cycle {c}% elapsed, only {u}% of quota used (threshold {th}%).', {
          c: n0(p.cycle_pct),
          u: n1(p.used_pct),
          th: n0(p.threshold_pct),
        }),
        advice: t('降配到更小流量套餐，或合并负载后退订。', 'Downgrade to a smaller quota plan, or consolidate workloads and cancel.'),
      }
    case 'high_unit_cost':
      return {
        title: t('单位流量成本偏高', 'High cost per TB'),
        detail: t('每 TB 配额月成本 ¥{v}（阈值 ¥{th}，全网中位 ¥{m}）。', '¥{v}/TB per month (threshold ¥{th}, fleet median ¥{m}).', {
          v: n1(p.cny_per_tb),
          th: n0(p.threshold),
          m: n1(p.median_cny_per_tb),
        }),
        advice: t('对比其他商家的大流量套餐，或迁移到单位流量更便宜的方案。', 'Compare larger-quota plans from other vendors, or migrate.'),
      }
    case 'idle':
      return {
        title: t('疑似闲置节点', 'Possibly idle'),
        detail: t('CPU {c}% · 内存 {m}% · 负载 {l}，均低于闲置阈值。', 'CPU {c}% · Mem {m}% · load {l}, all below the idle thresholds.', {
          c: n1(p.cpu_pct),
          m: n1(p.mem_pct),
          l: (Math.round((p.load1 ?? 0) * 100) / 100).toString(),
        }),
        advice: t('观察一段时间后降配、合并服务或退订。', 'Observe for a while, then downsize, consolidate, or cancel.'),
      }
    case 'offline':
      return {
        title: t('长期离线仍在计费', 'Offline but still billed'),
        detail: t('已离线约 {d} 天。', 'Offline for about {d} days.', { d: n0(p.offline_days) }),
        advice: t('检查 Agent 与网络；确认弃用请及时退订。', 'Check the agent and network; cancel promptly if abandoned.'),
      }
    case 'traffic_high':
      return {
        title: t('流量接近配额', 'Quota nearly exhausted'),
        detail: t('已使用 {u}%（阈值 {th}%）。', '{u}% used (threshold {th}%).', { u: n1(p.used_pct), th: n0(p.threshold_pct) }),
        advice: t('留意限速或超额流量费用，必要时升级套餐。', 'Watch for throttling or overage fees; upgrade if needed.'),
      }
    default:
      return { title: f.rule, detail: '', advice: '' }
  }
}

export interface RuleField {
  key: keyof Omit<CostRules, 'disabled_rules'>
  label: (t: TFn) => string
  step: number
}

export const RULE_FIELDS: RuleField[] = [
  { key: 'low_traffic_pct', label: (t) => t('低用量阈值 (%)', 'Low-usage threshold (%)'), step: 1 },
  { key: 'low_traffic_min_cost_cny', label: (t) => t('高价节点月成本下限 (¥)', 'High-cost floor (¥/mo)'), step: 1 },
  { key: 'low_traffic_min_cycle_pct', label: (t) => t('判定所需周期进度 (%)', 'Min cycle progress (%)'), step: 5 },
  { key: 'expiring_days', label: (t) => t('到期提前提示 (天)', 'Expiry warning (days)'), step: 1 },
  { key: 'max_cny_per_tb', label: (t) => t('单位流量成本上限 (¥/TB)', 'Max cost per TB (¥)'), step: 10 },
  { key: 'outlier_multiple', label: (t) => t('离群倍数（相对中位）', 'Outlier multiple (vs median)'), step: 0.5 },
  { key: 'idle_cpu_pct', label: (t) => t('闲置 CPU 阈值 (%)', 'Idle CPU (%)'), step: 1 },
  { key: 'idle_mem_pct', label: (t) => t('闲置内存阈值 (%)', 'Idle memory (%)'), step: 5 },
  { key: 'idle_load1', label: (t) => t('闲置负载阈值', 'Idle load1'), step: 0.1 },
  { key: 'idle_min_cost_cny', label: (t) => t('闲置判定月成本下限 (¥)', 'Idle cost floor (¥/mo)'), step: 1 },
  { key: 'offline_days', label: (t) => t('离线提示 (天)', 'Offline warning (days)'), step: 1 },
  { key: 'traffic_high_pct', label: (t) => t('流量告急阈值 (%)', 'Quota high (%)'), step: 1 },
]

export const RULE_TITLES: Record<string, (t: TFn) => string> = {
  expired: (t) => t('已过期未处理', 'Expired'),
  expiring: (t) => t('即将到期', 'Expiring'),
  low_traffic: (t) => t('高价低用量', 'Low traffic'),
  high_unit_cost: (t) => t('单位流量成本高', 'High cost/TB'),
  idle: (t) => t('闲置', 'Idle'),
  offline: (t) => t('长期离线', 'Offline'),
  traffic_high: (t) => t('流量告急', 'Quota high'),
}

export function sumSaving(items: WasteFinding[]): number {
  const best = new Map<string, number>()
  for (const f of items) best.set(f.node_id, Math.max(best.get(f.node_id) || 0, f.potential_saving_cny || 0))
  let total = 0
  for (const v of best.values()) total += v
  return Math.round(total * 100) / 100
}
