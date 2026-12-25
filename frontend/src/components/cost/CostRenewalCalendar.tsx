import { useEffect, useMemo, useState } from 'react'
import { Button, Card } from '@heroui/react'
import { ChevronLeft, ChevronRight, Download } from 'lucide-react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroSelect } from '../UiPrimitives'
import { CostCalendarSubscribe } from './CostCalendarSubscribe'
import {
  buildMonthGrid,
  currentMonth,
  fmtCNY,
  groupByDate,
  shiftMonth,
  type RenewalItem,
  type RenewalKind,
  type RenewalTotals,
  type TFn,
} from './costUtils'

interface RenewalsResp {
  month: string
  today: string
  items: RenewalItem[]
  totals: RenewalTotals
  upcoming: RenewalItem[]
  expired: RenewalItem[]
}

function kindLabel(k: RenewalKind, t: TFn): string {
  switch (k) {
    case 'due':
      return t('待续费', 'Due')
    case 'forecast':
      return t('预计续费', 'Projected')
    case 'expired':
      return t('已过期', 'Expired')
    case 'expiry':
      return t('到期', 'Expiry')
    default:
      return t('已付（推算）', 'Paid (est.)')
  }
}

function KindDot({ kind }: { kind: RenewalKind }) {
  if (kind === 'expired') return <span className="inline-block w-2 h-2 rounded-full shrink-0 bg-[var(--danger-text)]" />
  if (kind === 'due' || kind === 'expiry') return <span className="inline-block w-2 h-2 rounded-full shrink-0 bg-[var(--text)]" />
  if (kind === 'forecast') return <span className="inline-block w-2 h-2 rounded-full shrink-0 border border-[var(--text-muted)]" />
  return <span className="inline-block w-2 h-2 rounded-full shrink-0 bg-[var(--text-subtle)] opacity-50" />
}

function amountText(it: RenewalItem): string {
  if (it.amount <= 0) return '-'
  return `${it.amount.toFixed(2)} ${it.currency}`
}

function RenewalRow({ it, t }: { it: RenewalItem; t: TFn }) {
  const overdue = it.kind === 'expired'
  return (
    <div className="flex items-start justify-between gap-3 py-2 border-t first:border-t-0 border-[var(--border)] text-[12px]">
      <div className="flex items-start gap-2 min-w-0">
        <span className="mt-1.5">
          <KindDot kind={it.kind} />
        </span>
        <div className="min-w-0">
          <div className="font-medium truncate">{it.node_name}</div>
          <div className="text-[11px] text-[var(--text-subtle)] truncate">
            {[it.vendor, it.group].filter(Boolean).join(' · ') || '-'} · {kindLabel(it.kind, t)}
          </div>
        </div>
      </div>
      <div className="text-right shrink-0 tabular-nums">
        <div className={overdue ? 'text-[var(--danger-text)]' : ''}>{it.date}</div>
        <div className="text-[11px] text-[var(--text-subtle)]">
          {amountText(it)}
          {it.currency !== 'CNY' && it.amount_cny > 0 ? ` · ≈${fmtCNY(it.amount_cny)}` : ''}
        </div>
        {it.kind !== 'paid' && (
          <div className="text-[11px] text-[var(--text-subtle)]">
            {it.days_left < 0 ? t('已超期 {n} 天', '{n}d overdue', { n: -it.days_left }) : it.days_left === 0 ? t('今天', 'Today') : t('{n} 天后', 'in {n}d', { n: it.days_left })}
          </div>
        )}
      </div>
    </div>
  )
}

export function CostRenewalCalendar({ toast, isViewer, reloadKey }: { toast: (m: string, err?: boolean) => void; isViewer: boolean; reloadKey: number }) {
  const { t, lang } = useI18n()
  const [month, setMonth] = useState(currentMonth())
  const [data, setData] = useState<RenewalsResp | null>(null)
  const [selected, setSelected] = useState<string | null>(null)
  const [alarm, setAlarm] = useState('7,1')

  useEffect(() => {
    let alive = true
    ;(async () => {
      try {
        const res = await api<RenewalsResp>(`/api/v1/fleet/cost/renewals?month=${month}`, { nodeId: 'local' })
        if (alive) setData(res)
      } catch {
        // handled
      }
    })()
    return () => {
      alive = false
    }
  }, [month, reloadKey])

  const grid = useMemo(() => buildMonthGrid(month), [month])
  const byDate = useMemo(() => groupByDate(data?.items || []), [data])
  const listItems = useMemo(() => (selected ? byDate[selected] || [] : data?.items || []), [selected, byDate, data])
  const weekdays = [t('一', 'Mon'), t('二', 'Tue'), t('三', 'Wed'), t('四', 'Thu'), t('五', 'Fri'), t('六', 'Sat'), t('日', 'Sun')]
  const today = data?.today || ''
  const totals = data?.totals

  const exportICS = () => {
    window.open(`/api/v1/fleet/cost/renewals.ics?alarm=${encodeURIComponent(alarm)}&lang=${lang}`, '_blank', 'noopener,noreferrer')
  }

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-1 xl:grid-cols-[minmax(0,1fr)_340px] gap-4">
        <Card className="panel-card p-4 space-y-3 min-w-0">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-1.5">
              <Button size="sm" variant="outline" isIconOnly aria-label={t('上个月', 'Previous month')} onPress={() => setMonth((m) => shiftMonth(m, -1))}>
                <ChevronLeft className="w-4 h-4" />
              </Button>
              <span className="text-[14px] font-semibold tabular-nums w-20 text-center">{month}</span>
              <Button size="sm" variant="outline" isIconOnly aria-label={t('下个月', 'Next month')} onPress={() => setMonth((m) => shiftMonth(m, 1))}>
                <ChevronRight className="w-4 h-4" />
              </Button>
              <Button size="sm" variant="outline" onPress={() => setMonth(currentMonth())}>
                {t('本月', 'Today')}
              </Button>
            </div>
            <div className="text-[12px] text-[var(--text-muted)] tabular-nums">
              {t('待付 {d}', 'Due {d}', { d: fmtCNY(totals?.due_cny) })}
              {(totals?.paid_cny ?? 0) > 0 && <span className="ml-3">{t('已付（推算） {p}', 'Paid (est.) {p}', { p: fmtCNY(totals?.paid_cny) })}</span>}
            </div>
          </div>

          {/* 月视图网格：窄屏隐藏，使用下方议程列表 */}
          <div className="hidden sm:block">
            <div className="grid grid-cols-7 text-[11px] text-[var(--text-subtle)] mb-1">
              {weekdays.map((w) => (
                <div key={w} className="px-1.5 py-1">
                  {w}
                </div>
              ))}
            </div>
            <div className="grid grid-cols-7 border-l border-t border-[var(--border)] rounded-lg overflow-hidden">
              {grid.flat().map((c) => {
                const evs = byDate[c.date] || []
                const isToday = c.date === today
                const isSel = c.date === selected
                return (
                  <button
                    type="button"
                    key={c.date}
                    onClick={() => setSelected(isSel ? null : c.date)}
                    aria-pressed={isSel}
                    className={`min-h-[84px] p-1.5 text-left border-r border-b border-[var(--border)] align-top flex flex-col gap-1 transition-colors cursor-pointer ${
                      c.inMonth ? '' : 'opacity-40'
                    } ${isSel ? 'bg-[var(--surface-hover)]' : 'hover:bg-[var(--surface-2)]'}`}
                  >
                    <span
                      className={`text-[11px] tabular-nums inline-flex items-center justify-center w-5 h-5 rounded-full ${
                        isToday ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] font-semibold' : 'text-[var(--text-muted)]'
                      }`}
                    >
                      {c.day}
                    </span>
                    {evs.slice(0, 2).map((e) => (
                      <span key={`${e.node_id}-${e.kind}`} className="flex items-center gap-1 text-[10.5px] leading-tight min-w-0">
                        <KindDot kind={e.kind} />
                        <span className={`truncate ${e.kind === 'expired' ? 'text-[var(--danger-text)]' : e.kind === 'paid' || e.kind === 'forecast' ? 'text-[var(--text-muted)]' : ''}`}>{e.node_name}</span>
                      </span>
                    ))}
                    {evs.length > 2 && <span className="text-[10px] text-[var(--text-subtle)]">+{evs.length - 2}</span>}
                  </button>
                )
              })}
            </div>
          </div>

          <div>
            <div className="flex items-center justify-between text-[12px] mb-1">
              <span className="font-medium">{selected ? t('{d} 的事项', 'Items on {d}', { d: selected }) : t('本月事项', 'This month')}</span>
              {selected && (
                <button type="button" className="text-[11px] text-[var(--text-muted)] hover:text-[var(--text)] cursor-pointer" onClick={() => setSelected(null)}>
                  {t('显示全月', 'Show all')}
                </button>
              )}
            </div>
            {listItems.length === 0 ? (
              <div className="text-center text-[12px] text-[var(--text-muted)] py-6">{t('该时间段没有续费事项', 'No renewals in this period')}</div>
            ) : (
              listItems.map((it) => <RenewalRow key={`${it.node_id}-${it.date}-${it.kind}`} it={it} t={t} />)
            )}
          </div>
          <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[11px] text-[var(--text-muted)]">
            {(['due', 'forecast', 'expired', 'paid'] as RenewalKind[]).map((k) => (
              <span key={k} className="inline-flex items-center gap-1.5">
                <KindDot kind={k} />
                {kindLabel(k, t)}
              </span>
            ))}
          </div>
        </Card>

        <div className="space-y-4 min-w-0">
          <Card className="panel-card p-4 space-y-1">
            <div className="font-semibold text-[13px] mb-1">{t('未来 60 天', 'Next 60 days')}</div>
            {(data?.upcoming || []).length === 0 ? (
              <div className="text-[12px] text-[var(--text-muted)] py-3">{t('近期没有需要续费的节点', 'No upcoming renewals')}</div>
            ) : (
              (data?.upcoming || []).slice(0, 12).map((it) => <RenewalRow key={`${it.node_id}-${it.date}`} it={it} t={t} />)
            )}
          </Card>
          {(data?.expired || []).length > 0 && (
            <Card className="panel-card p-4 space-y-1">
              <div className="font-semibold text-[13px] mb-1 text-[var(--danger-text)]">{t('已过期未处理', 'Expired, not handled')}</div>
              {(data?.expired || []).map((it) => (
                <RenewalRow key={`${it.node_id}-${it.date}`} it={it} t={t} />
              ))}
            </Card>
          )}
          <Card className="panel-card p-4 space-y-3">
            <div className="font-semibold text-[13px]">{t('导出 iCal', 'Export iCal')}</div>
            <p className="text-[11px] leading-relaxed text-[var(--text-subtle)]">
              {t('生成包含未来 12 个月续费日与提醒的 .ics 文件，可导入 Apple / Google / Outlook 日历。', 'Download a .ics with the next 12 months of renewals and reminders for Apple, Google or Outlook calendars.')}
            </p>
            <div className="flex flex-wrap items-center gap-2">
              <HeroSelect
                size="sm"
                className="w-40"
                ariaLabel={t('提醒时间', 'Reminder')}
                value={alarm}
                onChange={setAlarm}
                options={[
                  { value: '7,1', label: t('提前 7 天与 1 天', '7 days & 1 day before') },
                  { value: '3', label: t('提前 3 天', '3 days before') },
                  { value: '1', label: t('提前 1 天', '1 day before') },
                  { value: '0', label: t('当天 09:00', 'Same day 09:00') },
                  { value: 'none', label: t('不提醒', 'No reminder') },
                ]}
              />
              <Button size="sm" variant="primary" onPress={exportICS}>
                <Download className="w-3.5 h-3.5 mr-1" />
                {t('导出 .ics', 'Export .ics')}
              </Button>
            </div>
          </Card>
          <CostCalendarSubscribe toast={toast} isViewer={isViewer} alarm={alarm} />
        </div>
      </div>
    </div>
  )
}
