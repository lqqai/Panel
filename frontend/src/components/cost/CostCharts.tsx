import { useId, useMemo, useState } from 'react'
import { fmtBytes } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import {
  SHARE_SHADES,
  fmtCNY,
  fmtCompact,
  fmtPct,
  niceMax,
  smoothPath,
  type ShareItem,
  type TrafficRow,
  type TrendPoint,
} from './costUtils'

const W = 640
const H = 232
const PAD = { l: 44, r: 12, t: 12, b: 28 }

/**
 * 月度费用趋势：柱 = 现金口径（付款日计整期），线 = 摊销口径（每月折算）。
 * 预测月份使用斜线纹理与虚线。纯 SVG，无图表依赖。
 */
export function TrendChart({ points }: { points: TrendPoint[] }) {
  const { t } = useI18n()
  const uid = useId().replace(/:/g, '')
  const [hover, setHover] = useState<number | null>(null)

  const geo = useMemo(() => {
    const maxV = niceMax(Math.max(0, ...points.map((p) => Math.max(p.amortized_cny, p.cash_cny))))
    const iw = W - PAD.l - PAD.r
    const ih = H - PAD.t - PAD.b
    const step = points.length > 0 ? iw / points.length : iw
    const xOf = (i: number) => PAD.l + step * i + step / 2
    const yOf = (v: number) => PAD.t + ih - (v / maxV) * ih
    const line = points.map((p, i) => ({ x: xOf(i), y: yOf(p.amortized_cny) }))
    const firstFc = points.findIndex((p) => p.forecast)
    const histEnd = firstFc === -1 ? points.length : firstFc
    // 历史段 [0, histEnd)；预测段从最后一个历史点连到末尾，保持线条连续
    const hist = smoothPath(line.slice(0, histEnd))
    const fc = firstFc === -1 ? '' : smoothPath(line.slice(Math.max(0, firstFc - 1)))
    return { maxV, ih, step, xOf, yOf, hist, fc }
  }, [points])

  if (points.length === 0) {
    return <div className="text-center text-[12px] text-[var(--text-muted)] py-10">{t('暂无数据', 'No data')}</div>
  }
  const curIdx = points.findIndex((p) => p.forecast) - 1
  const idx = hover ?? (curIdx >= 0 ? curIdx : points.length - 1)
  const act = points[Math.min(Math.max(idx, 0), points.length - 1)]
  const ticks = [0, 0.5, 1].map((r) => r * geo.maxV)
  const labelEvery = points.length > 14 ? 2 : 1
  const barW = Math.max(4, Math.min(28, geo.step * 0.5))

  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[12px] tabular-nums min-h-[20px]">
        <span className="mono font-medium">{act.month}</span>
        <span className="text-[var(--text-muted)]">
          {t('摊销', 'Amortized')} <span className="text-[var(--text)] font-medium">{fmtCNY(act.amortized_cny)}</span>
        </span>
        <span className="text-[var(--text-muted)]">
          {t('现金', 'Cash')} <span className="text-[var(--text)] font-medium">{fmtCNY(act.cash_cny)}</span>
        </span>
        <span className="text-[var(--text-muted)]">
          {t('计费节点', 'Nodes')} <span className="text-[var(--text)] font-medium">{act.nodes}</span>
        </span>
        {act.forecast && <span className="text-[var(--text-subtle)]">{t('预测', 'Projected')}</span>}
      </div>
      <div className="overflow-x-auto no-scrollbar">
        <svg
          viewBox={`0 0 ${W} ${H}`}
          className="w-full min-w-[460px] h-auto"
          role="img"
          aria-label={t('月度费用趋势图', 'Monthly cost trend')}
          onMouseLeave={() => setHover(null)}
        >
          <defs>
            <pattern id={`hatch-${uid}`} patternUnits="userSpaceOnUse" width="6" height="6" patternTransform="rotate(45)">
              <line x1="0" y1="0" x2="0" y2="6" stroke="var(--text-subtle)" strokeWidth="1.4" />
            </pattern>
          </defs>
          {ticks.map((v) => (
            <g key={v}>
              <line x1={PAD.l} x2={W - PAD.r} y1={geo.yOf(v)} y2={geo.yOf(v)} stroke="var(--border)" strokeDasharray={v === 0 ? undefined : '2 4'} />
              <text x={PAD.l - 6} y={geo.yOf(v) + 3} fontSize={10} textAnchor="end" fill="var(--text-subtle)" className="tabular-nums">
                {fmtCompact(v)}
              </text>
            </g>
          ))}
          {points.map((p, i) => {
            const x = geo.xOf(i)
            const top = geo.yOf(p.cash_cny)
            const h = Math.max(0, PAD.t + geo.ih - top)
            return (
              <g key={p.month}>
                {hover === i && <rect x={x - geo.step / 2} y={PAD.t} width={geo.step} height={geo.ih} fill="var(--surface-hover)" opacity={0.6} />}
                {h > 0 && (
                  <>
                    <rect x={x - barW / 2} y={top} width={barW} height={h} rx={3} fill="var(--text)" opacity={p.forecast ? 0.05 : 0.14} />
                    {p.forecast && <rect x={x - barW / 2} y={top} width={barW} height={h} rx={3} fill={`url(#hatch-${uid})`} opacity={0.35} />}
                  </>
                )}
                {i % labelEvery === 0 && (
                  <text x={x} y={H - 10} fontSize={10} textAnchor="middle" fill="var(--text-subtle)" className="tabular-nums">
                    {p.month.slice(2)}
                  </text>
                )}
                <rect
                  x={x - geo.step / 2}
                  y={PAD.t}
                  width={geo.step}
                  height={geo.ih}
                  fill="transparent"
                  tabIndex={0}
                  aria-label={`${p.month} ${fmtCNY(p.amortized_cny)} / ${fmtCNY(p.cash_cny)}`}
                  onMouseEnter={() => setHover(i)}
                  onFocus={() => setHover(i)}
                  onBlur={() => setHover(null)}
                  onClick={() => setHover(i)}
                />
              </g>
            )
          })}
          {geo.hist && <path d={geo.hist} fill="none" stroke="var(--text)" strokeWidth={1.75} strokeLinecap="round" />}
          {geo.fc && <path d={geo.fc} fill="none" stroke="var(--text)" strokeWidth={1.5} strokeDasharray="4 4" opacity={0.7} />}
          {points.map((p, i) =>
            hover === i ? <circle key={p.month} cx={geo.xOf(i)} cy={geo.yOf(p.amortized_cny)} r={3.5} fill="var(--bg-elevated)" stroke="var(--text)" strokeWidth={1.5} /> : null,
          )}
        </svg>
      </div>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[11px] text-[var(--text-muted)]">
        <span className="inline-flex items-center gap-1.5">
          <span className="inline-block w-3 h-[2px] bg-[var(--text)]" />
          {t('摊销（每月折算）', 'Amortized (per month)')}
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="inline-block w-2.5 h-2.5 rounded-[3px] bg-[var(--text)] opacity-[0.14]" />
          {t('现金（付款日计整期）', 'Cash (full period at payment date)')}
        </span>
        <span className="inline-flex items-center gap-1.5">
          <svg width="12" height="10" aria-hidden>
            <rect width="12" height="10" rx="2" fill={`url(#hatch-${uid})`} opacity={0.5} />
          </svg>
          {t('预测', 'Projected')}
        </span>
      </div>
    </div>
  )
}

/** 分摊占比：单条分段堆叠条 + 图例（灰阶明度阶梯）。 */
export function ShareStackBar({ items, labelOf }: { items: ShareItem[]; labelOf: (key: string) => string }) {
  const total = items.reduce((a, b) => a + b.monthly_cny, 0)
  if (total <= 0) return null
  return (
    <div className="space-y-2">
      <div className="flex h-3 w-full overflow-hidden rounded-md bg-[var(--surface-2)]" role="img" aria-label="share">
        {items.map((it, i) => (
          <div
            key={it.key}
            title={`${labelOf(it.key)} ${fmtPct(it.share_pct)}`}
            style={{ width: `${(it.monthly_cny / total) * 100}%`, background: 'var(--text)', opacity: SHARE_SHADES[i % SHARE_SHADES.length] }}
            className={i > 0 ? 'border-l border-[var(--bg-elevated)]' : ''}
          />
        ))}
      </div>
      <div className="flex flex-wrap gap-x-4 gap-y-1 text-[11px] text-[var(--text-muted)]">
        {items.map((it, i) => (
          <span key={it.key} className="inline-flex items-center gap-1.5 min-w-0">
            <span className="inline-block w-2 h-2 rounded-full shrink-0" style={{ background: 'var(--text)', opacity: SHARE_SHADES[i % SHARE_SHADES.length] }} />
            <span className="truncate max-w-[140px]">{labelOf(it.key)}</span>
            <span className="tabular-nums text-[var(--text)]">{fmtPct(it.share_pct)}</span>
          </span>
        ))}
      </div>
    </div>
  )
}

/** 流量用量 vs 配额：每节点一条横向进度，竖线 = 当前流量周期进度，斜线段 = 按周期外推的预计用量。 */
export function TrafficBars({ rows }: { rows: TrafficRow[] }) {
  const { t } = useI18n()
  const uid = useId().replace(/:/g, '')
  return (
    <div className="space-y-3">
      <svg width="0" height="0" aria-hidden className="absolute">
        <defs>
          <pattern id={`th-${uid}`} patternUnits="userSpaceOnUse" width="5" height="5" patternTransform="rotate(45)">
            <line x1="0" y1="0" x2="0" y2="5" stroke="var(--text-subtle)" strokeWidth="1.2" />
          </pattern>
        </defs>
      </svg>
      {rows.map((r) => {
        const hasLimit = r.limit_bytes > 0
        const used = Math.min(100, r.used_pct)
        const proj = Math.min(100, r.projected_pct)
        const hot = r.used_pct >= 90
        return (
          <div key={r.node_id} className="grid grid-cols-1 sm:grid-cols-[minmax(120px,200px)_1fr_minmax(150px,auto)] gap-x-4 gap-y-1 items-center">
            <div className="min-w-0">
              <div className={`text-[12px] font-medium truncate ${r.expired ? 'text-[var(--text-subtle)] line-through' : ''}`}>{r.node_name}</div>
              <div className="text-[11px] text-[var(--text-subtle)] truncate">{[r.vendor, r.group].filter(Boolean).join(' · ') || '-'}</div>
            </div>
            {hasLimit ? (
              <svg viewBox="0 0 100 10" preserveAspectRatio="none" className="w-full h-2.5" role="img" aria-label={`${r.node_name} ${fmtPct(r.used_pct)}`}>
                <rect x="0" y="0" width="100" height="10" rx="2" fill="var(--surface-2)" />
                {proj > used && <rect x={used} y="0" width={proj - used} height="10" fill={`url(#th-${uid})`} opacity={0.5} />}
                <rect x="0" y="0" width={used} height="10" rx="2" fill={hot ? 'var(--danger-text)' : 'var(--text)'} opacity={hot ? 0.85 : 0.8} />
                <line x1={r.cycle_pct} x2={r.cycle_pct} y1="-1" y2="11" stroke="var(--text-muted)" strokeWidth="1.5" vectorEffect="non-scaling-stroke" />
              </svg>
            ) : (
              <div className="text-[11px] text-[var(--text-subtle)]">{t('未设置流量配额', 'No quota set')}</div>
            )}
            <div className="text-[11px] tabular-nums text-[var(--text-muted)] sm:text-right">
              <span className="text-[var(--text)] font-medium">{fmtBytes(r.used_bytes)}</span>
              {hasLimit && (
                <>
                  {' / '}
                  {fmtBytes(r.limit_bytes)} · {fmtPct(r.used_pct)}
                </>
              )}
              {hasLimit && r.cny_per_tb > 0 && <span className="block sm:inline sm:ml-2 text-[var(--text-subtle)]">{fmtCNY(r.cny_per_tb)}/TB</span>}
            </div>
          </div>
        )
      })}
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[11px] text-[var(--text-muted)] pt-1">
        <span className="inline-flex items-center gap-1.5">
          <span className="inline-block w-3 h-2 rounded-sm bg-[var(--text)] opacity-80" />
          {t('已用', 'Used')}
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="inline-block w-[2px] h-3 bg-[var(--text-muted)]" />
          {t('流量周期进度', 'Cycle progress')}
        </span>
        <span className="inline-flex items-center gap-1.5">
          <svg width="12" height="10" aria-hidden>
            <rect width="12" height="10" rx="2" fill={`url(#th-${uid})`} opacity={0.6} />
          </svg>
          {t('按进度外推', 'Projected at cycle end')}
        </span>
      </div>
    </div>
  )
}
