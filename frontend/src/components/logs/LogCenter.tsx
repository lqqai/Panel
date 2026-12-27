import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Button, Card, Chip, Input, Label, Spinner } from '@heroui/react'
import { Link2, RefreshCw, ScrollText, X } from 'lucide-react'
import { api, copyText, getActiveNodeId } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { EmptyBox, HeroSelect, HeroSwitch, ViewportCard } from '../UiPrimitives'
import { LogExtMode, LogExtensionsModal } from './LogExtensionsModal'
import { TablePagination } from '../TablePagination'
import {
  FLEET_NODE,
  LOG_LEVELS,
  LOG_RANGES,
  LOG_TAB,
  LOG_TYPES,
  buildLogLink,
  defaultFilters,
  formatLogTime,
  fromDatetimeLocal,
  hasLogLinkParams,
  levelClass,
  logSearchPath,
  maxPage,
  noticeText,
  pageableTotal,
  parseLogLink,
  splitHighlight,
  toDatetimeLocal,
  type LogEntry,
  type LogFilters,
  type LogLevel,
  type LogSearchResult,
  type LogSource,
  type LogSourcesResult,
} from './logUtils'

interface NodeOption {
  id: string
  name: string
  status?: string
  is_local?: boolean
}

const AUTO_REFRESH_MS = 10000

function hashQuery(): string {
  if (typeof window === 'undefined') return ''
  const h = window.location.hash
  const idx = h.indexOf('?')
  return idx >= 0 ? h.slice(idx + 1) : ''
}

function initialFilters(): LogFilters {
  const base = defaultFilters(getActiveNodeId())
  const qs = hashQuery()
  return hasLogLinkParams(qs) ? { ...base, ...parseLogLink(qs) } : base
}

function LevelTag({ level }: { level: string }) {
  const lv = level || 'info'
  return (
    <span className={`mono text-[11px] font-semibold uppercase tabular-nums ${levelClass(lv)}`}>
      {lv === 'error' || lv === 'warn' ? `[!] ${lv}` : lv}
    </span>
  )
}

function Highlighted({ text, keyword }: { text: string; keyword: string }) {
  const segs = useMemo(() => splitHighlight(text, keyword), [text, keyword])
  return (
    <>
      {segs.map((s, i) =>
        s.hit ? (
          <mark key={i} className="bg-amber-500/25 text-inherit rounded-[3px] px-px">
            {s.text}
          </mark>
        ) : (
          <span key={i}>{s.text}</span>
        ),
      )}
    </>
  )
}

function sourceLabel(e: LogEntry): string {
  return e.type === 'agent' ? 'agent' : `${e.type}/${e.name}`
}

export function LogCenter({ toast }: { toast: (m: string, err?: boolean) => void; role?: 'admin' | 'viewer' }) {
  const { t } = useI18n()
  const [filters, setFilters] = useState<LogFilters>(initialFilters)
  const [qDraft, setQDraft] = useState(filters.q)
  const [nodes, setNodes] = useState<NodeOption[]>([])
  const [sources, setSources] = useState<LogSource[]>([])
  const [sourceQuery, setSourceQuery] = useState('')
  const [showSources, setShowSources] = useState(false)
  const [extModal, setExtModal] = useState<LogExtMode | null>(null)
  const [result, setResult] = useState<LogSearchResult | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [auto, setAuto] = useState(false)
  const [tick, setTick] = useState(0)
  const reqSeq = useRef(0)
  const fleet = filters.node === FLEET_NODE

  const patch = useCallback((p: Partial<LogFilters>, resetPage = true) => {
    setFilters((f) => ({ ...f, ...p, page: resetPage ? 1 : (p.page ?? f.page) }))
  }, [])

  // Nodes for the selector.
  useEffect(() => {
    let alive = true
    api<NodeOption[]>('/api/v1/nodes', { nodeId: 'local', silentError: true })
      .then((list) => alive && setNodes(Array.isArray(list) ? list : []))
      .catch(() => alive && setNodes([]))
    return () => {
      alive = false
    }
  }, [])

  // Selectable sources of the chosen node (not used for the fleet view).
  useEffect(() => {
    if (filters.node === FLEET_NODE) return
    let alive = true
    api<LogSourcesResult>('/api/v1/logs/sources', { nodeId: filters.node, silentError: true })
      .then((r) => alive && setSources(r?.sources || []))
      .catch(() => alive && setSources([]))
    return () => {
      alive = false
    }
  }, [filters.node])

  // Apply deep links (alert -> logs) while the log center is already open.
  useEffect(() => {
    const onHash = () => {
      const qs = hashQuery()
      if (new URLSearchParams(qs).get('tab') !== LOG_TAB || !hasLogLinkParams(qs)) return
      const next = { ...defaultFilters(getActiveNodeId()), ...parseLogLink(qs) }
      setFilters(next)
      setQDraft(next.q)
    }
    window.addEventListener('hashchange', onHash)
    return () => window.removeEventListener('hashchange', onHash)
  }, [])

  const load = useCallback(async () => {
    const seq = ++reqSeq.current
    setLoading(true)
    try {
      const data = await api<LogSearchResult>(logSearchPath(filters), {
        nodeId: filters.node === FLEET_NODE ? 'local' : filters.node,
        silentError: true,
      })
      if (seq !== reqSeq.current) return
      setResult(data)
      setError('')
    } catch (e) {
      if (seq !== reqSeq.current) return
      setError(e instanceof Error ? e.message : String(e))
    } finally {
      if (seq === reqSeq.current) setLoading(false)
    }
  }, [filters])

  useEffect(() => {
    void load()
  }, [load, tick])

  useEffect(() => {
    if (!auto || filters.range === 'custom') return
    const id = setInterval(() => setTick((x) => x + 1), AUTO_REFRESH_MS)
    return () => clearInterval(id)
  }, [auto, filters.range])

  const nodeOptions = useMemo(
    () => [
      { value: FLEET_NODE, label: t('全部在线节点', 'All online nodes') },
      ...nodes.map((n) => ({
        value: n.id,
        label: n.status && n.status !== 'online' && !n.is_local ? `${n.name} (${t('离线', 'offline')})` : n.name,
      })),
    ],
    [nodes, t],
  )
  const rangeOptions = useMemo(
    () => [
      ...LOG_RANGES.map((r) => ({
        value: r,
        label: {
          '15m': t('最近 15 分钟', 'Last 15 min'),
          '1h': t('最近 1 小时', 'Last 1 hour'),
          '6h': t('最近 6 小时', 'Last 6 hours'),
          '24h': t('最近 24 小时', 'Last 24 hours'),
          '7d': t('最近 7 天', 'Last 7 days'),
        }[r],
      })),
      { value: 'custom', label: t('自定义时间段', 'Custom range') },
    ],
    [t],
  )
  const levelOptions = useMemo(
    () => [
      { value: '', label: t('全部级别', 'All levels') },
      ...LOG_LEVELS.map((l) => ({ value: l, label: l === 'debug' ? 'debug +' : l === 'info' ? 'info +' : l === 'warn' ? 'warn +' : 'error' })),
    ],
    [t],
  )
  const typeLabel = (ty: string) =>
    ({ agent: t('Agent', 'Agent'), docker: t('容器', 'Docker'), systemd: 'systemd', nginx: 'Nginx' })[ty] || ty

  const shownSources = useMemo(() => {
    const q = sourceQuery.trim().toLowerCase()
    return sources.filter((s) => !q || s.name.toLowerCase().includes(q) || s.id.toLowerCase().includes(q)).slice(0, 200)
  }, [sources, sourceQuery])

  const toggleType = (ty: string) => {
    const has = filters.types.includes(ty)
    patch({ types: has ? filters.types.filter((x) => x !== ty) : [...filters.types, ty], sources: [] })
  }
  const toggleSource = (id: string) => {
    const has = filters.sources.includes(id)
    patch({ sources: has ? filters.sources.filter((x) => x !== id) : [...filters.sources, id].slice(0, 30), types: [] })
  }

  const submitKeyword = () => patch({ q: qDraft.trim() })

  const copyLink = async () => {
    const link = buildLogLink({
      node: filters.node,
      sources: filters.sources,
      types: filters.types,
      q: filters.q,
      level: filters.level,
      range: filters.range,
      from: filters.range === 'custom' ? filters.from : 0,
      to: filters.range === 'custom' ? filters.to : 0,
    })
    const ok = await copyText(`${window.location.origin}${window.location.pathname}${link}`)
    toast(ok ? t('已复制日志链接', 'Log link copied') : t('复制失败', 'Copy failed'), !ok)
  }

  const items = result?.items ?? []
  const total = result?.total ?? 0
  const notices = useMemo(() => {
    const seen = new Set<string>()
    const out: string[] = []
    for (const n of result?.notices ?? []) {
      const text = noticeText(n, t)
      if (!seen.has(text)) {
        seen.add(text)
        out.push(text)
      }
    }
    for (const e of result?.errors ?? []) out.push(`${e.node_name || e.node_id} — ${e.error}`)
    return out
  }, [result, t])
  const unsupported = result?.supported === false && !fleet

  const fieldLabel = 'text-[10.5px] text-[var(--text-subtle)] block mb-1'

  return (
    <div className="flex flex-col gap-3.5 min-h-0 md:flex-1">
      <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-3.5 sm:p-4 space-y-3 shadow-xs shrink-0">
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-2.5">
          <div>
            <Label className={fieldLabel}>{t('节点', 'Node')}</Label>
            <HeroSelect size="sm" value={filters.node} onChange={(v) => patch({ node: v, sources: [] })} options={nodeOptions} />
          </div>
          <div>
            <Label className={fieldLabel}>{t('时间范围', 'Time range')}</Label>
            <HeroSelect
              size="sm"
              value={filters.range || '1h'}
              onChange={(v) => patch(v === 'custom' ? { range: v } : { range: v, from: 0, to: 0 })}
              options={rangeOptions}
            />
          </div>
          <div>
            <Label className={fieldLabel}>{t('最低级别', 'Min level')}</Label>
            <HeroSelect size="sm" value={filters.level} onChange={(v) => patch({ level: v as '' | LogLevel })} options={levelOptions} />
          </div>
          <div>
            <Label className={fieldLabel}>{t('关键字', 'Keyword')}</Label>
            <form
              className="flex gap-1.5"
              onSubmit={(e) => {
                e.preventDefault()
                submitKeyword()
              }}
            >
              <Input
                className="h-8 flex-1 min-w-0 text-[12px]"
                placeholder={t('包含的文本（不区分大小写）', 'Contains text (case-insensitive)')}
                aria-label={t('关键字', 'Keyword')}
                value={qDraft}
                maxLength={200}
                onChange={(e) => setQDraft(e.target.value)}
              />
              <Button size="sm" variant="primary" type="submit">
                {t('搜索', 'Search')}
              </Button>
              <Button
                size="sm"
                variant="outline"
                type="button"
                onPress={() => window.open(`/api/v1/logs/export?format=txt&q=${encodeURIComponent(qDraft || '')}`, '_blank', 'noopener,noreferrer')}
              >
                {t('导出', 'Export')}
              </Button>
              <Button size="sm" variant="outline" type="button" onPress={() => setExtModal('tail')}>
                {t('实时追踪', 'Live Tail')}
              </Button>
              <Button size="sm" variant="outline" type="button" onPress={() => setExtModal('saved')}>
                {t('保存查询', 'Saved')}
              </Button>
              <Button size="sm" variant="outline" type="button" onPress={() => setExtModal('alerts')}>
                {t('日志告警', 'Alerts')}
              </Button>
            </form>
          </div>
        </div>

        {filters.range === 'custom' && (
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-2.5">
            <div>
              <Label className={fieldLabel}>{t('开始时间', 'From')}</Label>
              <Input
                type="datetime-local"
                className="h-8 w-full text-[12px] mono"
                aria-label={t('开始时间', 'From')}
                value={toDatetimeLocal(filters.from)}
                onChange={(e) => patch({ from: fromDatetimeLocal(e.target.value) })}
              />
            </div>
            <div>
              <Label className={fieldLabel}>{t('结束时间', 'To')}</Label>
              <Input
                type="datetime-local"
                className="h-8 w-full text-[12px] mono"
                aria-label={t('结束时间', 'To')}
                value={toDatetimeLocal(filters.to)}
                onChange={(e) => patch({ to: fromDatetimeLocal(e.target.value) })}
              />
            </div>
          </div>
        )}

        <div className="flex flex-wrap items-center gap-1.5">
          <span className="text-[10.5px] text-[var(--text-subtle)] mr-1">{t('日志来源', 'Sources')}</span>
          {LOG_TYPES.map((ty) => {
            const on = filters.types.includes(ty)
            return (
              <button
                key={ty}
                type="button"
                aria-pressed={on}
                onClick={() => toggleType(ty)}
                className={`h-7 px-2.5 rounded-lg border text-[12px] cursor-pointer transition-colors ${
                  on
                    ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] border-transparent'
                    : 'bg-transparent text-[var(--text-muted)] border-[var(--border)] hover:text-[var(--text)] hover:bg-[var(--surface-hover)]'
                }`}
              >
                {typeLabel(ty)}
              </button>
            )
          })}
          {!fleet && (
            <Button size="sm" variant="outline" className="h-7" onPress={() => setShowSources((v) => !v)}>
              {t('指定来源', 'Pick sources')}
              {filters.sources.length > 0 ? ` (${filters.sources.length})` : ''}
            </Button>
          )}
          {filters.sources.length > 0 && (
            <button
              type="button"
              onClick={() => patch({ sources: [] })}
              className="inline-flex items-center gap-1 text-[11px] text-[var(--text-muted)] hover:text-[var(--text)] cursor-pointer"
            >
              <X className="w-3 h-3" />
              {t('清除来源', 'Clear sources')}
            </button>
          )}
          <span className="text-[11px] text-[var(--text-subtle)] ml-auto hidden sm:inline">
            {filters.sources.length === 0 && filters.types.length === 0
              ? t('未选择时查询默认来源（Agent、运行中容器、核心服务、Nginx）', 'Default sources are searched when none selected (agent, running containers, core services, Nginx)')
              : ''}
          </span>
        </div>

        {showSources && !fleet && (
          <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/50 p-2.5 space-y-2">
            <Input
              className="h-8 w-full text-[12px]"
              placeholder={t('筛选来源名称', 'Filter sources')}
              aria-label={t('筛选来源名称', 'Filter sources')}
              value={sourceQuery}
              onChange={(e) => setSourceQuery(e.target.value)}
            />
            <div className="max-h-48 overflow-auto flex flex-wrap gap-1.5">
              {shownSources.length === 0 && (
                <span className="text-[12px] text-[var(--text-subtle)] py-2">{t('没有可用的日志来源', 'No log sources available')}</span>
              )}
              {shownSources.map((s) => {
                const on = filters.sources.includes(s.id)
                return (
                  <button
                    key={s.id}
                    type="button"
                    aria-pressed={on}
                    title={s.detail || s.id}
                    onClick={() => toggleSource(s.id)}
                    className={`h-7 px-2 rounded-lg border text-[11.5px] mono cursor-pointer inline-flex items-center gap-1.5 max-w-full ${
                      on
                        ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] border-transparent'
                        : 'bg-transparent text-[var(--text-muted)] border-[var(--border)] hover:text-[var(--text)] hover:bg-[var(--surface-hover)]'
                    }`}
                  >
                    <span className="opacity-60">{s.type}</span>
                    <span className="truncate">{s.name}</span>
                    {s.state && s.state !== 'running' && s.state !== 'active' && <span className="opacity-60">○</span>}
                  </button>
                )
              })}
            </div>
          </div>
        )}
      </Card>

      {notices.length > 0 && (
        <div className="shrink-0 rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/50 px-3 py-2 space-y-0.5">
          {notices.slice(0, 6).map((n, i) => (
            <div key={i} className="text-[11.5px] text-[var(--text-muted)] break-words">
              <span className="mono text-amber-500 mr-1.5">[!]</span>
              {n}
            </div>
          ))}
          {notices.length > 6 && (
            <div className="text-[11px] text-[var(--text-subtle)]">{t('另有 {n} 条提示', '{n} more notices', { n: notices.length - 6 })}</div>
          )}
        </div>
      )}

      <ViewportCard
        header={
          <>
            <div className="flex flex-wrap items-center gap-2 text-[12px]">
              <span className="font-semibold flex items-center gap-1.5">
                <ScrollText className="w-4 h-4" />
                {t('日志', 'Logs')}
              </span>
              <Chip size="sm" variant="soft" className="mono tabular-nums text-[11px]">
                {t('匹配 {n} 条', '{n} matched', { n: total })}
              </Chip>
              {result?.truncated && (
                <Chip size="sm" variant="soft" color="warning" className="text-[11px]">
                  {t('仅显示部分', 'Partial')}
                </Chip>
              )}
              {loading && <Spinner size="sm" color="current" />}
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <HeroSwitch
                checked={auto && filters.range !== 'custom'}
                onChange={setAuto}
                isDisabled={filters.range === 'custom'}
                ariaLabel={t('自动刷新', 'Auto refresh')}
                label={<span className="text-[12px]">{t('自动刷新', 'Auto refresh')}</span>}
              />
              <Button size="sm" variant="outline" isDisabled={loading} onPress={() => setTick((x) => x + 1)}>
                <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
                {t('刷新', 'Refresh')}
              </Button>
              <Button size="sm" variant="outline" onPress={copyLink}>
                <Link2 className="w-3.5 h-3.5" />
                {t('复制链接', 'Copy link')}
              </Button>
            </div>
          </>
        }
        footer={
          total > 0 ? (
            <TablePagination
              page={filters.page}
              pageSize={filters.pageSize}
              total={pageableTotal(total, filters.pageSize, fleet)}
              pageSizes={[50, 100, 200]}
              onPageChange={(p) => patch({ page: Math.min(p, maxPage(filters.pageSize, fleet)) }, false)}
              onPageSizeChange={(n) => patch({ pageSize: n })}
            />
          ) : undefined
        }
      >
        {error && (
          <div className="p-4 text-[12px] text-red-500 break-words">
            <span className="mono mr-1.5">[!]</span>
            {error}
          </div>
        )}
        {unsupported && !error && (
          <EmptyBox
            className="m-4"
            icon={<ScrollText className="w-6 h-6" />}
            title={t('当前节点暂不支持日志中心', 'Log center is not supported on this node')}
            description={t('日志中心依赖 Linux 的 journalctl / Docker / Nginx 日志文件。', 'The log center relies on journalctl, Docker and Nginx log files on Linux.')}
          />
        )}
        {!unsupported && !error && items.length === 0 && (
          <div className="text-center text-[var(--text-subtle)] py-14 text-[12px]">
            {loading ? t('加载中...', 'Loading...') : t('没有匹配的日志，请调整来源、级别或时间范围', 'No matching logs. Adjust sources, level or time range.')}
          </div>
        )}

        {items.length > 0 && (
          <>
            <div className="md:hidden p-3 space-y-2">
              {items.map((e, i) => (
                <Card key={`${e.node_id}|${e.source}|${e.ts}|${i}`} className="panel-surface p-3 space-y-1 text-[12px]">
                  <div className="flex items-center justify-between gap-2">
                    <LevelTag level={e.level} />
                    <span className="mono tabular-nums text-[10px] text-[var(--text-muted)]">{formatLogTime(e.ts)}</span>
                  </div>
                  <div className="mono text-[10.5px] text-[var(--text-subtle)] break-all">
                    {fleet && e.node_name ? `${e.node_name} · ` : ''}
                    {sourceLabel(e)}
                  </div>
                  <div className="mono text-[11.5px] whitespace-pre-wrap break-words">
                    <Highlighted text={e.message} keyword={filters.q} />
                  </div>
                </Card>
              ))}
            </div>
            <div className="hidden md:block table-wrap">
              <table className="panel-table">
                <thead>
                  <tr>
                    <th>{t('时间', 'Time')}</th>
                    <th>{t('级别', 'Level')}</th>
                    {fleet && <th>{t('节点', 'Node')}</th>}
                    <th>{t('来源', 'Source')}</th>
                    <th>{t('内容', 'Message')}</th>
                  </tr>
                </thead>
                <tbody>
                  {items.map((e, i) => (
                    <tr key={`${e.node_id}|${e.source}|${e.ts}|${i}`}>
                      <td className="mono tabular-nums text-[var(--text-muted)] whitespace-nowrap align-top">{formatLogTime(e.ts)}</td>
                      <td className="align-top whitespace-nowrap">
                        <LevelTag level={e.level} />
                      </td>
                      {fleet && <td className="mono align-top whitespace-nowrap">{e.node_name || e.node_id}</td>}
                      <td className="mono text-[var(--text-muted)] align-top whitespace-nowrap">{sourceLabel(e)}</td>
                      <td className="mono text-[11.5px] align-top whitespace-pre-wrap break-words">
                        <Highlighted text={e.message} keyword={filters.q} />
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </>
        )}
      </ViewportCard>
      {extModal && (
        <LogExtensionsModal
          mode={extModal}
          currentFilters={filters as unknown as Record<string, unknown>}
          onApplyFilters={(q) => patch(q as Partial<LogFilters>)}
          toast={toast}
          onClose={() => setExtModal(null)}
        />
      )}
    </div>
  )
}
