import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Button, Input } from '@heroui/react'
import { Ban, Download, ListChecks, RefreshCw, Unlock } from 'lucide-react'
import { fmtTime } from '../../lib/api'
import { biLang, useI18n } from '../../lib/i18n'
import { TablePagination } from '../TablePagination'
import { CountryFlag } from '../CountryFlag'
import { StatusDot, useConfirmDialog } from '../UiPrimitives'
import { GlobalListsModal } from './GlobalListsModal'
import { HitsPanel } from './HitsPanel'
import { ManualBanModal } from './ManualBanModal'
import { fetchBans, fetchWafOverview, unbanItems } from './wafApi'
import {
  BAN_SOURCES,
  BAN_SOURCE_LABELS,
  banKey,
  bansToCSV,
  bansToJSON,
  countBySource,
  downloadTextFile,
  engineState,
  exportFileName,
  filterBans,
  findEngine,
  formatDuration,
  pruneSelection,
  remainingState,
  selectableKeys,
  selectedEntries,
  toUnbanItem,
  toggleAll,
  toggleKey,
  toggleSource,
} from './wafHelpers'
import type { BanEntry, BanSource, EngineInfo, WAFOverview } from './wafTypes'

const SOURCE_DOT: Record<BanSource, string> = {
  sshguard: 'bg-sky-500',
  fail2ban: 'bg-amber-500',
  crowdsec: 'bg-violet-500',
  manual: 'bg-zinc-500',
  site: 'bg-emerald-500',
}

function SourceBadge({ source }: { source: BanSource }) {
  const { lang } = useI18n()
  return (
    <span className="inline-flex items-center gap-1.5 h-5 px-2 rounded-md border border-[var(--border)] bg-[var(--surface-2)]/60 text-[11px] whitespace-nowrap">
      <span className={`w-1.5 h-1.5 rounded-full ${SOURCE_DOT[source]}`} />
      {BAN_SOURCE_LABELS[source]?.[biLang(lang)] ?? source}
    </span>
  )
}

function StatCard({
  title,
  status,
  tone,
  detail,
  muted,
}: {
  title: string
  status: string
  tone: 'ok' | 'warn' | 'off'
  detail?: string
  muted?: boolean
}) {
  return (
    <div className={`min-w-0 rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)] px-3.5 py-3 shadow-xs ${muted ? 'opacity-60' : ''}`}>
      <div className="flex items-center justify-between gap-2">
        <span className="text-[12px] font-semibold truncate">{title}</span>
        <span className="inline-flex items-center gap-1.5 text-[11px] text-[var(--text-muted)] whitespace-nowrap">
          <StatusDot ok={tone === 'ok'} warn={tone === 'warn'} />
          {status}
        </span>
      </div>
      {detail && <div className="mt-1 text-[11px] text-[var(--text-muted)] leading-relaxed break-words">{detail}</div>}
    </div>
  )
}

function Overview({ ov }: { ov: WAFOverview | null }) {
  const { t } = useI18n()
  const engineCard = (name: EngineInfo['name'], label: string) => {
    const info = findEngine(ov?.integrations, name)
    const st = engineState(info)
    if (!ov) return <StatCard key={name} title={label} status="…" tone="off" muted />
    if (st === 'missing') {
      return (
        <StatCard
          key={name}
          title={label}
          status={t('未安装', 'Not installed')}
          tone="off"
          muted
          detail={t('可选组件，安装后可在此统一查看与封禁', 'Optional; install it to manage bans here')}
        />
      )
    }
    const jails = info?.jails || []
    const detail = [
      info?.version ? `v${info.version.replace(/^v/i, '')}` : '',
      st === 'running' ? t('{n} 个 jail / 决策组', '{n} jails / scopes', { n: jails.length }) : '',
      info?.error || '',
    ]
      .filter(Boolean)
      .join(' · ')
    return (
      <StatCard
        key={name}
        title={label}
        status={st === 'running' ? t('运行中', 'Running') : t('未运行', 'Stopped')}
        tone={st === 'running' ? 'ok' : 'warn'}
        detail={detail}
      />
    )
  }
  return (
    <div className="shrink-0 grid grid-cols-2 xl:grid-cols-4 gap-2.5">
      {engineCard('fail2ban', 'fail2ban')}
      {engineCard('crowdsec', 'CrowdSec')}
      <StatCard
        title={t('面板 SSH 防护', 'Panel SSH Guard')}
        status={!ov ? '…' : ov.sshguard.enabled ? t('已启用', 'Enabled') : t('未启用', 'Disabled')}
        tone={ov?.sshguard.enabled ? 'ok' : 'off'}
        muted={!!ov && !ov.sshguard.enabled}
        detail={ov ? t('当前封禁 {n} 个 IP', '{n} IPs banned', { n: ov.sshguard.bans }) : undefined}
      />
      <StatCard
        title={t('全局名单与手动封禁', 'Global lists & manual bans')}
        status={!ov ? '…' : t('生效拒绝 {n}', '{n} effective denies', { n: ov.effective_deny_count })}
        tone={ov && ov.effective_deny_count > 0 ? 'ok' : 'off'}
        detail={
          ov
            ? t('白名单 {a} · 黑名单 {d} · 手动封禁 {m}{mock}', 'Allow {a} · Deny {d} · Manual {m}{mock}', {
                a: ov.global.allow.length,
                d: ov.global.deny.length,
                m: ov.manual_count,
                mock: ov.mock ? ' · mock' : '',
              })
            : undefined
        }
      />
    </div>
  )
}

export function BanListPanel({ toast }: { toast: (m: string, err?: boolean) => void }) {
  const { lang, t } = useI18n()
  const { confirm, confirmDialog } = useConfirmDialog()
  const [overview, setOverview] = useState<WAFOverview | null>(null)
  const [items, setItems] = useState<BanEntry[]>([])
  const [warnings, setWarnings] = useState<string[]>([])
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)
  const [fetchedAt, setFetchedAt] = useState(() => Math.floor(Date.now() / 1000))
  const [now, setNow] = useState(() => Math.floor(Date.now() / 1000))
  const [q, setQ] = useState('')
  const [sources, setSources] = useState<BanSource[]>([])
  const [selected, setSelected] = useState<Set<string>>(() => new Set())
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(50)
  const [manualOpen, setManualOpen] = useState<{ ip: string } | null>(null)
  const [globalOpen, setGlobalOpen] = useState(false)
  const [hitsKey, setHitsKey] = useState(0)
  const seq = useRef(0)

  const load = useCallback(async () => {
    const my = ++seq.current
    setLoading(true)
    const [ov, bans] = await Promise.allSettled([fetchWafOverview(true), fetchBans()])
    if (my !== seq.current) return
    if (ov.status === 'fulfilled') setOverview(ov.value)
    if (bans.status === 'fulfilled') {
      const list = bans.value.items || []
      setItems(list)
      setWarnings(bans.value.warnings || [])
      setError('')
      setSelected((s) => pruneSelection(s, list))
    } else {
      setItems([])
      setError(bans.reason instanceof Error ? bans.reason.message : String(bans.reason))
    }
    const ts = Math.floor(Date.now() / 1000)
    setFetchedAt(ts)
    setNow(ts)
    setLoading(false)
  }, [])

  useEffect(() => {
    const ref = seq
    load()
    const onNode = () => {
      setOverview(null)
      setItems([])
      setSelected(new Set())
      load()
    }
    window.addEventListener('panel:node-changed', onNode)
    const timer = window.setInterval(() => setNow(Math.floor(Date.now() / 1000)), 30000)
    return () => {
      window.removeEventListener('panel:node-changed', onNode)
      window.clearInterval(timer)
      ref.current++
    }
  }, [load])

  const requesterIP = overview?.requester_ip || ''
  const jails = useMemo(() => findEngine(overview?.integrations, 'fail2ban')?.jails?.map((j) => j.name) || [], [overview])
  const counts = useMemo(() => countBySource(items), [items])
  const filtered = useMemo(() => filterBans(items, { q, sources }), [items, q, sources])
  const totalPages = Math.max(1, Math.ceil(filtered.length / pageSize))
  const curPage = Math.min(page, totalPages)
  const pageItems = filtered.slice((curPage - 1) * pageSize, curPage * pageSize)
  const pageKeys = selectableKeys(pageItems)
  const allKeys = selectableKeys(filtered)
  const pageAllOn = pageKeys.length > 0 && pageKeys.every((k) => selected.has(k))
  const chosen = selectedEntries(items, selected)

  const unban = (entries: BanEntry[]) => {
    if (entries.length === 0) return
    const preview = entries
      .slice(0, 5)
      .map((e) => e.ip)
      .join(', ')
    confirm({
      title: entries.length > 1 ? t('批量解封', 'Bulk Unban') : t('解封', 'Unban'),
      message:
        entries.length > 1
          ? t('确认解封所选 {n} 项？\n{list}{more}', 'Unban {n} selected entries?\n{list}{more}', {
              n: entries.length,
              list: preview,
              more: entries.length > 5 ? ` …` : '',
            })
          : t('确认解封 {ip}？', 'Unban {ip}?', { ip: entries[0].ip }),
      danger: true,
      confirmText: t('解封', 'Unban'),
      onConfirm: async () => {
        try {
          const res = await unbanItems(entries.map(toUnbanItem))
          if (res.removed > 0) toast(t('已解封 {n} 项', 'Unbanned {n}', { n: res.removed }))
          if (res.failed?.length) {
            toast(
              t('{n} 项解封失败：{err}', '{n} failed: {err}', {
                n: res.failed.length,
                err: res.failed
                  .slice(0, 3)
                  .map((f) => `${f.ip} (${f.error})`)
                  .join('; '),
              }),
              true,
            )
          }
          setSelected(new Set())
          load()
        } catch {
          // error toast is emitted by the api layer
        }
      },
    })
  }

  const exportAs = (kind: 'csv' | 'json') => {
    if (filtered.length === 0) return
    if (kind === 'csv') downloadTextFile(exportFileName('csv'), bansToCSV(filtered), 'text/csv')
    else downloadTextFile(exportFileName('json'), bansToJSON(filtered), 'application/json')
  }

  const remainText = (e: BanEntry) => {
    const r = remainingState(e, now, fetchedAt)
    if (r.kind === 'permanent') return t('永久', 'Permanent')
    if (r.kind === 'unknown') return t('未知', 'Unknown')
    if (r.kind === 'expired') return t('即将过期', 'Expiring')
    return formatDuration(r.sec, biLang(lang))
  }

  return (
    <div className="flex-1 min-h-0 flex flex-col gap-3 md:overflow-y-auto pr-0.5">
      <Overview ov={overview} />

      <div className="shrink-0 bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl overflow-hidden shadow-xs">
        <div className="px-4 sm:px-5 py-3 border-b border-[var(--border)] bg-[var(--surface-2)]/60 space-y-2.5">
          <div className="flex flex-wrap items-center justify-between gap-2.5">
            <span className="font-semibold text-[12px]">
              {t('统一封禁列表', 'Unified Ban List')} <span className="mono tabular-nums text-[var(--text-muted)]">({filtered.length}/{items.length})</span>
            </span>
            <div className="flex flex-wrap items-center gap-2">
              <Input
                aria-label={t('搜索封禁', 'Search bans')}
                className="mono h-8 w-48"
                placeholder={t('搜索 IP/原因/jail/站点...', 'Search IP/reason/jail/site...')}
                value={q}
                onChange={(e) => {
                  setQ(e.target.value)
                  setPage(1)
                }}
              />
              <Button size="sm" variant="outline" isDisabled={loading} onPress={load}>
                <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
                {t('刷新', 'Refresh')}
              </Button>
              <Button size="sm" variant="outline" isDisabled={filtered.length === 0} onPress={() => exportAs('csv')}>
                <Download className="w-3.5 h-3.5" />
                CSV
              </Button>
              <Button size="sm" variant="outline" isDisabled={filtered.length === 0} onPress={() => exportAs('json')}>
                <Download className="w-3.5 h-3.5" />
                JSON
              </Button>
              <Button size="sm" variant="outline" onPress={() => setGlobalOpen(true)}>
                <ListChecks className="w-3.5 h-3.5" />
                {t('全局黑白名单', 'Global Lists')}
              </Button>
              <Button size="sm" variant="primary" onPress={() => setManualOpen({ ip: '' })}>
                <Ban className="w-3.5 h-3.5" />
                {t('手动封禁', 'Manual Ban')}
              </Button>
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            <button
              type="button"
              aria-pressed={sources.length === 0}
              onClick={() => {
                setSources([])
                setPage(1)
              }}
              className={`h-6 px-2.5 rounded-lg border text-[11.5px] cursor-pointer ${
                sources.length === 0 ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] border-transparent' : 'border-[var(--border)] text-[var(--text-muted)] hover:bg-[var(--surface-hover)]'
              }`}
            >
              {t('全部', 'All')} <span className="mono tabular-nums">{items.length}</span>
            </button>
            {BAN_SOURCES.map((s) => {
              const on = sources.includes(s)
              return (
                <button
                  key={s}
                  type="button"
                  aria-pressed={on}
                  onClick={() => {
                    setSources(toggleSource(sources, s))
                    setPage(1)
                  }}
                  className={`h-6 px-2.5 rounded-lg border text-[11.5px] cursor-pointer inline-flex items-center gap-1.5 ${
                    on ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] border-transparent' : 'border-[var(--border)] text-[var(--text-muted)] hover:bg-[var(--surface-hover)]'
                  }`}
                >
                  <span className={`w-1.5 h-1.5 rounded-full ${SOURCE_DOT[s]}`} />
                  {BAN_SOURCE_LABELS[s][biLang(lang)]} <span className="mono tabular-nums">{counts[s]}</span>
                </button>
              )
            })}
          </div>
          {chosen.length > 0 && (
            <div className="flex flex-wrap items-center gap-2 text-[12px]">
              <span className="text-[var(--text-muted)]">{t('已选 {n} 项', '{n} selected', { n: chosen.length })}</span>
              {allKeys.length > pageKeys.length && chosen.length < allKeys.length && (
                <button type="button" className="underline underline-offset-2 text-[var(--text-muted)] cursor-pointer" onClick={() => setSelected(new Set(allKeys))}>
                  {t('选择全部 {n} 条筛选结果', 'Select all {n} filtered', { n: allKeys.length })}
                </button>
              )}
              <Button size="sm" variant="danger" onPress={() => unban(chosen)}>
                <Unlock className="w-3.5 h-3.5" />
                {t('批量解封', 'Unban Selected')}
              </Button>
              <Button size="sm" variant="ghost" onPress={() => setSelected(new Set())}>
                {t('清除选择', 'Clear')}
              </Button>
            </div>
          )}
          {warnings.length > 0 && (
            <div className="text-[11px] text-amber-600 dark:text-amber-400 space-y-0.5">
              {warnings.slice(0, 4).map((w, i) => (
                <div key={i} className="break-words">
                  ! {w}
                </div>
              ))}
            </div>
          )}
        </div>
        <div className="table-wrap">
          <table className="panel-table">
            <thead>
              <tr>
                <th className="w-8">
                  <input
                    type="checkbox"
                    aria-label={t('全选本页', 'Select page')}
                    className="w-3.5 h-3.5 cursor-pointer align-middle"
                    checked={pageAllOn}
                    disabled={pageKeys.length === 0}
                    onChange={() => setSelected(toggleAll(selected, pageKeys))}
                  />
                </th>
                <th>{t('来源', 'Source')}</th>
                <th>IP</th>
                <th>{t('国家', 'Country')}</th>
                <th>{t('原因', 'Reason')}</th>
                <th>{t('封禁时间', 'Banned At')}</th>
                <th>{t('剩余', 'Remaining')}</th>
                <th>{t('Jail / 站点', 'Jail / Site')}</th>
                <th className="text-right">{t('操作', 'Action')}</th>
              </tr>
            </thead>
            <tbody>
              {pageItems.length === 0 && (
                <tr>
                  <td colSpan={9} className="text-center text-[var(--text-subtle)] py-12">
                    {error || (loading ? t('加载中...', 'Loading...') : items.length === 0 ? t('当前没有任何封禁记录', 'No active bans') : t('没有符合筛选条件的记录', 'No entries match the filter'))}
                  </td>
                </tr>
              )}
              {pageItems.map((e) => {
                const key = banKey(e)
                return (
                  <tr key={key}>
                    <td>
                      <input
                        type="checkbox"
                        aria-label={t('选择 {ip}', 'Select {ip}', { ip: e.ip })}
                        className="w-3.5 h-3.5 cursor-pointer align-middle disabled:cursor-not-allowed"
                        checked={selected.has(key)}
                        disabled={!e.removable}
                        onChange={() => setSelected(toggleKey(selected, key))}
                      />
                    </td>
                    <td>
                      <SourceBadge source={e.source} />
                    </td>
                    <td className="mono tabular-nums font-medium whitespace-nowrap">{e.ip}</td>
                    <td>
                      {e.country ? (
                        <span className="inline-flex items-center gap-1.5">
                          <CountryFlag code={e.country} />
                          <span className="mono text-[11px]">{e.country}</span>
                        </span>
                      ) : (
                        <span className="text-[var(--text-subtle)]">-</span>
                      )}
                    </td>
                    <td className="text-[11.5px] text-[var(--text-muted)] max-w-[260px] truncate" title={e.reason}>
                      {e.reason || '-'}
                    </td>
                    <td className="mono tabular-nums text-[11px] text-[var(--text-muted)] whitespace-nowrap">{fmtTime(e.created_at)}</td>
                    <td className="mono tabular-nums text-[11.5px] whitespace-nowrap">{remainText(e)}</td>
                    <td className="text-[11.5px] text-[var(--text-muted)] max-w-[180px] truncate" title={e.jail || e.site_name || e.site_id || ''}>
                      {e.jail || e.site_name || e.site_id || '-'}
                    </td>
                    <td className="text-right">
                      {e.removable ? (
                        <Button size="sm" variant="outline" onPress={() => unban([e])}>
                          {t('解封', 'Unban')}
                        </Button>
                      ) : (
                        <span className="text-[11px] text-[var(--text-subtle)]" title={t('由站点防护设置管理，请到站点设置中修改', 'Managed by site protection settings')}>
                          {t('站点设置', 'Site settings')}
                        </span>
                      )}
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
        {filtered.length > 0 && (
          <div className="px-4 sm:px-5 py-2.5 border-t border-[var(--border)] bg-[var(--surface-2)]/40">
            <TablePagination
              page={curPage}
              pageSize={pageSize}
              total={filtered.length}
              onPageChange={setPage}
              onPageSizeChange={(n) => {
                setPageSize(n)
                setPage(1)
              }}
            />
          </div>
        )}
      </div>

      <HitsPanel onBan={(ip) => setManualOpen({ ip })} refreshKey={hitsKey} />

      {manualOpen && (
        <ManualBanModal
          initialIP={manualOpen.ip}
          jails={jails}
          requesterIP={requesterIP}
          confirm={confirm}
          onClose={() => setManualOpen(null)}
          onDone={(ip) => {
            setManualOpen(null)
            toast(t('已封禁 {ip}', 'Banned {ip}', { ip }))
            load()
            setHitsKey((k) => k + 1)
          }}
        />
      )}
      {globalOpen && (
        <GlobalListsModal
          initial={overview?.global}
          requesterIP={requesterIP}
          confirm={confirm}
          toast={toast}
          onClose={() => setGlobalOpen(false)}
          onSaved={() => {
            setGlobalOpen(false)
            load()
          }}
        />
      )}
      {confirmDialog}
    </div>
  )
}
