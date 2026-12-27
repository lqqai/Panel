import { useCallback, useEffect, useState } from 'react'
import { Button, Input, Spinner } from '@heroui/react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { AiAnalyzeButton } from '../AiAnalyzeButton'
import { ConfirmOptions, HeroSelect, HeroTabs, ViewportCard } from '../UiPrimitives'

export interface WebsiteLogStats {
  total_requests: number
  status_2xx: number
  status_3xx: number
  status_4xx: number
  status_5xx: number
  total_bytes: number
  top_ips: { key: string; count: number }[]
  top_paths: { key: string; count: number }[]
}

export function WebsiteLogsTab(p: {
  sites: { id: string; name: string }[]
  isViewer: boolean
  logSiteId: string
  setLogSiteId: (v: string) => void
  logKind: 'access' | 'error'
  setLogKind: (v: 'access' | 'error') => void
  logGrep: string
  setLogGrep: (v: string) => void
  logPath: string
  setLogPath: (v: string) => void
  logText: string
  setLogText: (v: string) => void
  logStats: WebsiteLogStats | null
  setLogStats: (v: WebsiteLogStats | null) => void
  hideSiteSelect?: boolean
  autoLoad?: boolean
  inModal?: boolean
  confirm: (opts: ConfirmOptions) => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const [loading, setLoading] = useState(false)

  const fetchLogs = useCallback(async (siteId = p.logSiteId, kind = p.logKind, grep = p.logGrep) => {
    if (!siteId) return
    setLoading(true)
    try {
      const res = await api<{ path: string; logs: string }>(
        `/api/v1/websites/${siteId}/logs?kind=${kind}&lines=300&grep=${encodeURIComponent(grep)}`,
      )
      p.setLogPath(res.path)
      p.setLogText(res.logs)
      if (kind === 'access') {
        const st = await api<WebsiteLogStats>(`/api/v1/websites/${siteId}/logs/stats`, { silentError: true }).catch(() => null)
        p.setLogStats(st)
      }
    } finally {
      setLoading(false)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [p.logSiteId, p.logKind, p.logGrep])

  useEffect(() => {
    if (!p.autoLoad || !p.logSiteId) return
    void fetchLogs(p.logSiteId, p.logKind, p.logGrep)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [p.autoLoad, p.logSiteId, p.logKind])

  const toolbar = (
    <div className="flex flex-wrap items-center gap-2 w-full">
      {!p.hideSiteSelect && (
        <HeroSelect
          size="sm"
          className="w-44"
          value={p.logSiteId}
          onChange={p.setLogSiteId}
          options={p.sites.map((s) => ({ value: s.id, label: s.name }))}
        />
      )}
      <HeroTabs
        variant="secondary"
        value={p.logKind}
        onChange={(k) => p.setLogKind(k as 'access' | 'error')}
        items={[
          { key: 'access', label: 'access.log' },
          { key: 'error', label: 'error.log' },
        ]}
      />
      <Input
        className="mono h-7 w-44"
        placeholder={t('关键词过滤...', 'Grep...')}
        value={p.logGrep}
        onChange={(e) => p.setLogGrep(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter') void fetchLogs()
        }}
      />
      <Button
        size="sm"
        variant="primary"
        isDisabled={!p.logSiteId || loading}
        onPress={() => void fetchLogs()}
      >
        {loading && <Spinner size="sm" color="current" />}
        {t('查询日志', 'Load Logs')}
      </Button>
      {!p.isViewer && (
        <Button
          size="sm"
          variant="outline"
          isDisabled={!p.logSiteId}
          onPress={() => {
            p.confirm({
              title: t('清空站点日志', 'Clear Website Logs'),
              message: t('确认清空当前所选站点的 {kind} 日志文件？', 'Truncate {kind} log file for selected website?', { kind: p.logKind }),
              danger: true,
              onConfirm: async () => {
                await api(`/api/v1/websites/${p.logSiteId}/logs?kind=${p.logKind}`, { method: 'DELETE' })
                p.setLogText('')
                p.toast(t('日志已清空', 'Logs cleared'))
              },
            })
          }}
        >
          {t('清空', 'Clear')}
        </Button>
      )}
    </div>
  )

  const body = (
    <>
      {p.logKind === 'access' && p.logStats && p.logStats.total_requests > 0 && (
        <div className="shrink-0 space-y-2 pb-1">
          <div className="grid grid-cols-2 sm:grid-cols-5 gap-2 mono text-[11px]">
            <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/60 px-3 py-1.5">
              <div className="text-[10px] text-[var(--text-subtle)]">{t('总请求', 'Total')}</div>
              <div className="font-semibold text-[13px]">{p.logStats.total_requests}</div>
            </div>
            <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/60 px-3 py-1.5">
              <div className="text-[10px] text-emerald-600 dark:text-emerald-400">2xx</div>
              <div className="font-semibold text-[13px]">{p.logStats.status_2xx}</div>
            </div>
            <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/60 px-3 py-1.5">
              <div className="text-[10px] text-sky-600 dark:text-sky-400">3xx</div>
              <div className="font-semibold text-[13px]">{p.logStats.status_3xx}</div>
            </div>
            <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/60 px-3 py-1.5">
              <div className="text-[10px] text-amber-600 dark:text-amber-400">4xx</div>
              <div className="font-semibold text-[13px]">{p.logStats.status_4xx}</div>
            </div>
            <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/60 px-3 py-1.5">
              <div className="text-[10px] text-red-600 dark:text-red-400">5xx</div>
              <div className="font-semibold text-[13px]">{p.logStats.status_5xx}</div>
            </div>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 text-[11px] mono">
            <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/40 px-3 py-2 space-y-0.5">
              <div className="text-[10px] text-[var(--text-subtle)]">{t('Top 5 IP', 'Top 5 IPs')}</div>
              {p.logStats.top_ips.map((it) => (
                <div key={it.key} className="flex justify-between gap-2"><span className="truncate">{it.key}</span><span className="text-[var(--text-muted)]">{it.count}</span></div>
              ))}
            </div>
            <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/40 px-3 py-2 space-y-0.5">
              <div className="text-[10px] text-[var(--text-subtle)]">{t('Top 5 URL', 'Top 5 Paths')}</div>
              {p.logStats.top_paths.map((it) => (
                <div key={it.key} className="flex justify-between gap-2"><span className="truncate">{it.key}</span><span className="text-[var(--text-muted)]">{it.count}</span></div>
              ))}
            </div>
          </div>
        </div>
      )}
      {p.logPath && <div className="mono text-[11px] text-[var(--text-subtle)]">{p.logPath}</div>}
      <pre className="term-log-box flex-1 min-h-[300px] max-h-[56vh] p-3 overflow-auto text-[11px] whitespace-pre-wrap">
        {loading && !p.logText
          ? t('正在加载日志...', 'Loading logs...')
          : p.logText || t('暂无日志输出，可点击「查询日志」重试', 'No log output yet. Click Load Logs to retry.')}
      </pre>
      {!p.isViewer && p.logText && (
        <div className="flex justify-end pt-2">
          <AiAnalyzeButton
            scene="websites"
            prompt={t('请分析以下网站访问/错误日志中的异常状态码、502/超时或攻击特征：', 'Analyze anomalies, 502/timeout errors, or attack patterns in this website log:')}
            context={p.logText}
          />
        </div>
      )}
    </>
  )

  if (p.inModal) {
    return (
      <div className="flex flex-col gap-3">
        {toolbar}
        {body}
      </div>
    )
  }

  return (
    <ViewportCard bodyClassName="p-3 flex flex-col gap-2" header={toolbar}>
      {body}
    </ViewportCard>
  )
}
