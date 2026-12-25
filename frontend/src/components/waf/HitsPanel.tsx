import { useCallback, useEffect, useState } from 'react'
import { Button } from '@heroui/react'
import { Ban, RefreshCw } from 'lucide-react'
import { fmtTime } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { CountryFlag } from '../CountryFlag'
import { HeroSelect } from '../UiPrimitives'
import { fetchHits } from './wafApi'
import { HIT_STATUSES, HIT_WINDOWS, hitCount } from './wafHelpers'
import type { HitStats } from './wafTypes'

/** "Top offending IPs" block fed by nginx access logs (GET /waf/hits). */
export function HitsPanel({ onBan, refreshKey = 0 }: { onBan: (ip: string) => void; refreshKey?: number }) {
  const { lang, t } = useI18n()
  const [minutes, setMinutes] = useState(60)
  const [stats, setStats] = useState<HitStats | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  const load = useCallback(async (m: number) => {
    setLoading(true)
    try {
      setStats(await fetchHits(m, 20))
      setError('')
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load(minutes)
    const onNode = () => load(minutes)
    window.addEventListener('panel:node-changed', onNode)
    return () => window.removeEventListener('panel:node-changed', onNode)
  }, [load, minutes, refreshKey])

  const top = stats?.top || []
  return (
    <div className="shrink-0 bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl overflow-hidden shadow-xs">
      <div className="px-4 sm:px-5 py-3 border-b border-[var(--border)] bg-[var(--surface-2)]/60 flex flex-wrap items-center justify-between gap-2.5">
        <div className="min-w-0">
          <span className="font-semibold text-[12px]">{t('近期拦截命中 Top IP', 'Top Blocked IPs')}</span>
          <span className="ml-2 text-[11px] text-[var(--text-muted)]">
            {stats
              ? t('共 {n} 次 · 扫描 {f} 个日志文件', '{n} hits · {f} log files', { n: stats.total, f: stats.scanned_files })
              : t('来自 Nginx 访问日志的 403 / 429 / 444 响应', '403 / 429 / 444 responses from Nginx access logs')}
          </span>
        </div>
        <div className="flex items-center gap-2">
          <HeroSelect
            size="sm"
            className="w-28"
            ariaLabel={t('统计窗口', 'Window')}
            value={String(minutes)}
            onChange={(v) => setMinutes(Number(v) || 60)}
            options={HIT_WINDOWS.map((w) => ({ value: String(w.minutes), label: lang === 'zh' ? w.zh : w.en }))}
          />
          <Button size="sm" variant="outline" isDisabled={loading} onPress={() => load(minutes)}>
            <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
            {t('刷新', 'Refresh')}
          </Button>
        </div>
      </div>
      <div className="table-wrap">
        <table className="panel-table">
          <thead>
            <tr>
              <th>IP</th>
              <th>{t('国家', 'Country')}</th>
              {HIT_STATUSES.map((s) => (
                <th key={s} className="text-right">
                  {s}
                </th>
              ))}
              <th className="text-right">{t('合计', 'Total')}</th>
              <th>{t('最近时间', 'Last Seen')}</th>
              <th>{t('涉及站点', 'Sites')}</th>
              <th className="text-right">{t('操作', 'Action')}</th>
            </tr>
          </thead>
          <tbody>
            {top.length === 0 && (
              <tr>
                <td colSpan={9} className="text-center text-[var(--text-subtle)] py-10">
                  {error ||
                    (loading ? t('加载中...', 'Loading...') : t('该时间窗口内没有被拦截的请求', 'No blocked requests in this window'))}
                </td>
              </tr>
            )}
            {top.map((h) => (
              <tr key={h.ip}>
                <td className="mono font-medium tabular-nums">{h.ip}</td>
                <td>
                  {h.country ? (
                    <span className="inline-flex items-center gap-1.5">
                      <CountryFlag code={h.country} />
                      <span className="mono text-[11px]">{h.country}</span>
                    </span>
                  ) : (
                    <span className="text-[var(--text-subtle)]">-</span>
                  )}
                </td>
                {HIT_STATUSES.map((s) => (
                  <td key={s} className={`mono tabular-nums text-right ${hitCount(h, s) ? '' : 'text-[var(--text-subtle)]'}`}>
                    {hitCount(h, s)}
                  </td>
                ))}
                <td className="mono tabular-nums text-right font-semibold">{h.total}</td>
                <td className="mono tabular-nums text-[11px] text-[var(--text-muted)] whitespace-nowrap">{fmtTime(h.last_at)}</td>
                <td className="text-[11px] text-[var(--text-muted)] max-w-[220px] truncate" title={(h.sites || []).join(', ')}>
                  {(h.sites || []).join(', ') || '-'}
                </td>
                <td className="text-right">
                  <Button size="sm" variant="outline" onPress={() => onBan(h.ip)}>
                    <Ban className="w-3.5 h-3.5" />
                    {t('封禁此 IP', 'Ban IP')}
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}
