import { useEffect, useState } from 'react'
import { Card } from '@heroui/react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroSelect, HeroTabs } from '../UiPrimitives'
import { ShareStackBar, TrendChart } from './CostCharts'
import {
  SHARE_SHADES,
  collapseShares,
  fmtCNY,
  fmtPct,
  type CostSummary,
  type ShareItem,
  type TrendPoint,
  type YearPoint,
} from './costUtils'

function Kpi({ label, value, sub, tone }: { label: string; value: string; sub?: React.ReactNode; tone?: 'danger' }) {
  return (
    <Card className="panel-card p-4">
      <div className="text-[11px] text-[var(--text-muted)]">{label}</div>
      <div className={`text-[20px] leading-7 font-semibold tabular-nums mt-1 ${tone === 'danger' ? 'text-[var(--danger-text)]' : ''}`}>{value}</div>
      {sub && <div className="text-[11px] text-[var(--text-subtle)] mt-1 tabular-nums">{sub}</div>}
    </Card>
  )
}

export function CostOverview({ reloadKey }: { reloadKey: number }) {
  const { t } = useI18n()
  const [summary, setSummary] = useState<CostSummary | null>(null)
  const [points, setPoints] = useState<TrendPoint[]>([])
  const [years, setYears] = useState<YearPoint[]>([])
  const [rangeM, setRangeM] = useState('12')
  const [ahead, setAhead] = useState('3')
  const [by, setBy] = useState<'vendor' | 'group'>('vendor')
  const [shares, setShares] = useState<ShareItem[]>([])
  const [totalMonthly, setTotalMonthly] = useState(0)
  const [excluded, setExcluded] = useState(0)

  useEffect(() => {
    let alive = true
    ;(async () => {
      try {
        const res = await api<{ summary: CostSummary }>('/api/v1/fleet/cost/summary', { nodeId: 'local' })
        if (alive) setSummary(res.summary)
      } catch {
        // handled by global toast
      }
    })()
    return () => {
      alive = false
    }
  }, [reloadKey])

  useEffect(() => {
    let alive = true
    ;(async () => {
      try {
        const res = await api<{ points: TrendPoint[]; years: YearPoint[] }>(`/api/v1/fleet/cost/trend?range=${rangeM}m&ahead=${ahead}`, { nodeId: 'local' })
        if (alive) {
          setPoints(res.points || [])
          setYears(res.years || [])
        }
      } catch {
        // handled
      }
    })()
    return () => {
      alive = false
    }
  }, [rangeM, ahead, reloadKey])

  useEffect(() => {
    let alive = true
    ;(async () => {
      try {
        const res = await api<{ items: ShareItem[]; total_monthly_cny: number; excluded_expired: number }>(`/api/v1/fleet/cost/breakdown?by=${by}`, { nodeId: 'local' })
        if (alive) {
          setShares(res.items || [])
          setTotalMonthly(res.total_monthly_cny || 0)
          setExcluded(res.excluded_expired || 0)
        }
      } catch {
        // handled
      }
    })()
    return () => {
      alive = false
    }
  }, [by, reloadKey])

  const labelOf = (key: string) => (key === '__other__' ? t('其他', 'Other') : key === '' ? (by === 'vendor' ? t('未填写商家', 'No vendor') : t('未分组', 'Ungrouped')) : key)
  const collapsed = collapseShares(shares)
  const mom = summary?.mom_change_pct ?? 0

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
        <Kpi
          label={t('当前月费（摊销）', 'Monthly (amortized)')}
          value={fmtCNY(summary?.monthly_cny)}
          sub={
            summary && summary.prev_month_cny > 0
              ? t('较上月 {p}', 'vs last month {p}', { p: `${mom > 0 ? '+' : ''}${fmtPct(mom)}` })
              : t('{n} 台计费节点', '{n} billed nodes', { n: summary?.priced_nodes ?? 0 })
          }
        />
        <Kpi label={t('年费折算', 'Annualized')} value={fmtCNY(summary?.annual_cny)} sub={t('今年累计摊销 {v}', 'YTD amortized {v}', { v: fmtCNY(summary?.ytd_amortized_cny) })} />
        <Kpi label={t('本月现金支出', 'Cash this month')} value={fmtCNY(summary?.this_month_cash_cny)} sub={t('今年累计现金 {v}', 'YTD cash {v}', { v: fmtCNY(summary?.ytd_cash_cny) })} />
        <Kpi
          label={t('未来 30 天待付', 'Due in 30 days')}
          value={fmtCNY(summary?.next_30d_cny)}
          sub={t('90 天内 {v} · 即将到期 {n} · 已过期 {e}', '90d {v} · expiring {n} · expired {e}', {
            v: fmtCNY(summary?.next_90d_cny),
            n: summary?.expiring_count ?? 0,
            e: summary?.expired_count ?? 0,
          })}
          tone={summary && summary.expired_count > 0 ? 'danger' : undefined}
        />
      </div>

      {summary && summary.fx_missing.length > 0 && (
        <div className="text-[12px] rounded-xl border border-[var(--border)] bg-[var(--surface-2)] px-3 py-2 text-[var(--text-muted)]">
          {t('币种 {c} 缺少汇率，已按 1:1 折算；请在「资产账单」中补充汇率。', 'No FX rate for {c}; converted 1:1. Add rates in the Billing tab.', { c: summary.fx_missing.join(', ') })}
        </div>
      )}

      <Card className="panel-card p-4 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="font-semibold text-[13px]">{t('月度费用趋势', 'Monthly cost trend')}</span>
          <div className="flex items-center gap-2">
            <HeroSelect
              size="sm"
              className="w-28"
              ariaLabel={t('回溯月数', 'History range')}
              value={rangeM}
              onChange={setRangeM}
              options={[
                { value: '6', label: t('近 6 个月', '6 months') },
                { value: '12', label: t('近 12 个月', '12 months') },
                { value: '24', label: t('近 24 个月', '24 months') },
              ]}
            />
            <HeroSelect
              size="sm"
              className="w-28"
              ariaLabel={t('预测月数', 'Projection')}
              value={ahead}
              onChange={setAhead}
              options={[
                { value: '0', label: t('不预测', 'No projection') },
                { value: '3', label: t('预测 3 个月', '+3 months') },
                { value: '6', label: t('预测 6 个月', '+6 months') },
                { value: '12', label: t('预测 12 个月', '+12 months') },
              ]}
            />
          </div>
        </div>
        <TrendChart points={points} />
        <p className="text-[11px] leading-relaxed text-[var(--text-subtle)]">
          {t(
            '口径：未保存历史快照，按节点当前的价格、周期与到期日向前回溯推算，节点加入面板之前的周期不计入；摊销按月折算，现金在每个付款日计整期，一次性买断只计现金；已过期节点在到期当月后不再计费，未过期节点预测将继续续费；币种按当前汇率折算。',
            'Basis: no historical snapshots are stored. History is reconstructed from each node’s current price, cycle and expiry; periods before a node was added are ignored. Amortized spreads cost per month; cash books the full period at each payment date; one-time purchases are cash only. Expired nodes stop billing after the expiry month; active nodes are projected to keep renewing. Amounts use current FX rates.',
          )}
        </p>
        {years.length > 0 && (
          <div className="overflow-x-auto">
            <table className="w-full text-[12px] tabular-nums min-w-[360px]">
              <thead>
                <tr className="text-left text-[11px] text-[var(--text-subtle)]">
                  <th className="font-medium py-1.5 pr-3">{t('年度', 'Year')}</th>
                  <th className="font-medium py-1.5 pr-3 text-right">{t('摊销', 'Amortized')}</th>
                  <th className="font-medium py-1.5 pr-3 text-right">{t('现金', 'Cash')}</th>
                  <th className="font-medium py-1.5 text-right">{t('说明', 'Note')}</th>
                </tr>
              </thead>
              <tbody>
                {years.map((y) => (
                  <tr key={y.year} className="border-t border-[var(--border)]">
                    <td className="py-1.5 pr-3 font-medium">{y.year}</td>
                    <td className="py-1.5 pr-3 text-right">{fmtCNY(y.amortized_cny)}</td>
                    <td className="py-1.5 pr-3 text-right">{fmtCNY(y.cash_cny)}</td>
                    <td className="py-1.5 text-right text-[var(--text-subtle)]">
                      {y.forecast_months > 0 ? t('含 {n} 个月预测', 'incl. {n} projected months', { n: y.forecast_months }) : '-'}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      <Card className="panel-card p-4 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="font-semibold text-[13px]">{t('费用分摊', 'Cost allocation')}</span>
          <HeroTabs
            variant="secondary"
            value={by}
            onChange={(v) => setBy(v as typeof by)}
            items={[
              { key: 'vendor', label: t('按商家', 'By vendor') },
              { key: 'group', label: t('按分组', 'By group') },
            ]}
          />
        </div>
        {shares.length === 0 ? (
          <div className="text-center text-[12px] text-[var(--text-muted)] py-8">{t('暂无费用数据，请先在节点资产中填写价格与周期', 'No cost data yet — set price and billing cycle in node assets')}</div>
        ) : (
          <>
            <ShareStackBar items={collapsed} labelOf={labelOf} />
            <div className="overflow-x-auto">
              <table className="w-full text-[12px] tabular-nums min-w-[520px]">
                <thead>
                  <tr className="text-left text-[11px] text-[var(--text-subtle)]">
                    <th className="font-medium py-1.5 pr-3">{by === 'vendor' ? t('商家', 'Vendor') : t('分组', 'Group')}</th>
                    <th className="font-medium py-1.5 pr-3 text-right">{t('节点', 'Nodes')}</th>
                    <th className="font-medium py-1.5 pr-3 text-right">{t('月费', 'Monthly')}</th>
                    <th className="font-medium py-1.5 pr-3 text-right">{t('年费', 'Annual')}</th>
                    <th className="font-medium py-1.5 w-[28%]">{t('占比', 'Share')}</th>
                  </tr>
                </thead>
                <tbody>
                  {shares.map((s, i) => (
                    <tr key={s.key || '__none__'} className="border-t border-[var(--border)]">
                      <td className="py-1.5 pr-3 font-medium max-w-[200px] truncate">{labelOf(s.key)}</td>
                      <td className="py-1.5 pr-3 text-right">{s.nodes}</td>
                      <td className="py-1.5 pr-3 text-right">{fmtCNY(s.monthly_cny)}</td>
                      <td className="py-1.5 pr-3 text-right">{fmtCNY(s.annual_cny)}</td>
                      <td className="py-1.5">
                        <div className="flex items-center gap-2">
                          <div className="h-1.5 flex-1 rounded-full bg-[var(--surface-2)] overflow-hidden">
                            <div className="h-full rounded-full bg-[var(--text)]" style={{ width: `${Math.min(100, s.share_pct)}%`, opacity: SHARE_SHADES[Math.min(i, SHARE_SHADES.length - 1)] }} />
                          </div>
                          <span className="w-12 text-right">{fmtPct(s.share_pct)}</span>
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
                <tfoot>
                  <tr className="border-t border-[var(--border-strong)] font-medium">
                    <td className="py-1.5 pr-3">{t('合计', 'Total')}</td>
                    <td className="py-1.5 pr-3 text-right">{shares.reduce((a, b) => a + b.nodes, 0)}</td>
                    <td className="py-1.5 pr-3 text-right">{fmtCNY(totalMonthly)}</td>
                    <td className="py-1.5 pr-3 text-right">{fmtCNY(totalMonthly * 12)}</td>
                    <td />
                  </tr>
                </tfoot>
              </table>
            </div>
            {excluded > 0 && (
              <p className="text-[11px] text-[var(--text-subtle)]">{t('已排除 {n} 个已过期节点（不再产生费用）。', '{n} expired nodes excluded (no longer billed).', { n: excluded })}</p>
            )}
          </>
        )}
      </Card>
    </div>
  )
}
