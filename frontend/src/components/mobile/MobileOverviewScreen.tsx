import { useEffect, useRef, useState } from 'react'
import { Chip, Skeleton } from '@heroui/react'
import {
  ArrowDown,
  ArrowUp,
  ChevronRight,
  Cpu,
  ExternalLink,
  Globe,
  HardDrive,
  Lock,
  MemoryStick,
  Network,
  Unlock,
} from 'lucide-react'
import { api, fmtBps, fmtBytes, getCached } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { buildAppAccessURL, guessAppSlug, parsePrimaryHostPort } from '../../lib/simpleHelpers'
import { useVisibilityInterval } from '../../hooks/useVisibilityInterval'
import { AppIcon } from '../containers/AppIcon'
import { HeroProgress } from '../UiPrimitives'

interface OverviewData {
  cpu_cores?: number
  disk_pct?: number
  disk_used?: number
  disk_total?: number
  uptime_text?: string
  latest?: {
    cpu_pct?: number
    mem_pct?: number
    mem_used_bytes?: number
    mem_total_bytes?: number
    load1?: number
    net_rx_bps?: number
    net_tx_bps?: number
  }
}

interface SiteLite {
  id: string
  name: string
  domains: string[]
  site_type: string
  https_enabled: boolean
  enabled: boolean
}

interface ContainerLite {
  id: string
  name: string
  image: string
  state: string
  ports: string
}

interface TrafficLite {
  counted_bytes: number
  limit_bytes: number
  used_pct: number
  rx_bytes: number
  tx_bytes: number
}

export function MobileOverviewScreen({
  activeNodeId,
  publicIP,
  onOpenApps,
  onOpenWebsites,
}: {
  activeNodeId: string
  publicIP: string
  onOpenApps: () => void
  onOpenWebsites: () => void
}) {
  const { t } = useI18n()
  const [ov, setOv] = useState<OverviewData | null>(() => getCached<OverviewData>('/api/v1/metrics/overview', activeNodeId) ?? null)
  const [sites, setSites] = useState<SiteLite[]>(() => getCached<{ items?: SiteLite[] }>('/api/v1/websites', activeNodeId)?.items || [])
  const [containers, setContainers] = useState<ContainerLite[]>(
    () => getCached<{ items?: ContainerLite[] }>('/api/v1/docker/containers', activeNodeId)?.items || [],
  )
  const [traffic, setTraffic] = useState<TrafficLite | null>(
    () => getCached<TrafficLite>('/api/v1/network/traffic', activeNodeId) ?? null,
  )
  const [servicesLoaded, setServicesLoaded] = useState<boolean>(
    () =>
      getCached('/api/v1/docker/containers', activeNodeId) !== undefined &&
      getCached('/api/v1/websites', activeNodeId) !== undefined,
  )
  const seqRef = useRef(0)

  useEffect(() => {
    const seq = ++seqRef.current
    const stale = () => seq !== seqRef.current

    const cOv = getCached<OverviewData>('/api/v1/metrics/overview', activeNodeId)
    const cDc = getCached<{ items?: ContainerLite[] }>('/api/v1/docker/containers', activeNodeId)
    const cWs = getCached<{ items?: SiteLite[] }>('/api/v1/websites', activeNodeId)
    const cTr = getCached<TrafficLite>('/api/v1/network/traffic', activeNodeId)
    setOv(cOv ?? null)
    setContainers(cDc?.items || [])
    setSites(cWs?.items || [])
    setTraffic(cTr ?? null)
    setServicesLoaded(cDc !== undefined && cWs !== undefined)

    api<OverviewData>('/api/v1/metrics/overview', { nodeId: activeNodeId, silentError: true })
      .then((d) => { if (!stale()) setOv(d) })
      .catch(() => {})

    let dcDone = false
    let wsDone = false
    const checkDone = () => { if (!stale() && dcDone && wsDone) setServicesLoaded(true) }

    api<{ items?: ContainerLite[] }>('/api/v1/docker/containers', { nodeId: activeNodeId, silentError: true })
      .then((res) => { if (!stale()) setContainers(Array.isArray(res?.items) ? res.items : []) })
      .catch(() => {})
      .finally(() => { dcDone = true; checkDone() })

    api<{ items?: SiteLite[] }>('/api/v1/websites', { nodeId: activeNodeId, silentError: true })
      .then((res) => { if (!stale()) setSites(Array.isArray(res?.items) ? res.items : []) })
      .catch(() => {})
      .finally(() => { wsDone = true; checkDone() })

    api<TrafficLite>('/api/v1/network/traffic', { nodeId: activeNodeId, silentError: true })
      .then((res) => { if (!stale() && res) setTraffic(res) })
      .catch(() => {})
  }, [activeNodeId])

  useVisibilityInterval(() => {
    const seq = seqRef.current
    api<OverviewData>('/api/v1/metrics/overview', { nodeId: activeNodeId, silentError: true })
      .then((d) => { if (seq === seqRef.current) setOv(d) })
      .catch(() => {})
  }, 5000)

  const latest = ov?.latest
  const ovLoaded = ov !== null
  const cpuPct = latest?.cpu_pct ?? 0
  const memPct = latest?.mem_pct ?? 0
  const memUsed = latest?.mem_used_bytes ?? 0
  const memTotal = latest?.mem_total_bytes ?? 0
  const diskPct = ov?.disk_pct ?? 0
  const diskUsed = ov?.disk_used ?? 0
  const diskTotal = ov?.disk_total ?? 0
  const rxBps = latest?.net_rx_bps ?? 0
  const txBps = latest?.net_tx_bps ?? 0
  const trafficLoaded = traffic !== null
  const quotaOn = (traffic?.limit_bytes || 0) > 0
  const trUsed = quotaOn ? traffic?.counted_bytes || 0 : (traffic?.rx_bytes || 0) + (traffic?.tx_bytes || 0)

  const runningApps = containers.filter((c) => c.state === 'running')
  const showSkeleton = !servicesLoaded && sites.length === 0 && runningApps.length === 0

  return (
    <div className="space-y-5 pb-4">
      {/* 2x2 iOS Neutral KPI Grid */}
      <section className="grid grid-cols-2 gap-3">
        <div className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] p-4 space-y-2.5">
          <div className="flex items-center justify-between text-[12px] text-[var(--text-muted)]">
            <span className="inline-flex items-center gap-1.5 font-medium">
              <Cpu className="w-4 h-4 text-[var(--text-subtle)]" />
              CPU
            </span>
            {(ov?.cpu_cores || 0) > 0 && <span className="mono text-[11px]">{ov!.cpu_cores}C</span>}
          </div>
          {ovLoaded ? (
            <>
              <div className="text-[24px] font-semibold tracking-tight leading-none mono">{cpuPct.toFixed(1)}%</div>
              <HeroProgress value={cpuPct} ariaLabel="CPU" />
              <div className="text-[11px] text-[var(--text-subtle)] mono">Load {(latest?.load1 ?? 0).toFixed(2)}</div>
            </>
          ) : (
            <>
              <Skeleton className="h-6 w-20 rounded-md" />
              <Skeleton className="h-2 w-full rounded-full" />
              <Skeleton className="h-3 w-16 rounded-md" />
            </>
          )}
        </div>

        <div className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] p-4 space-y-2.5">
          <div className="flex items-center justify-between text-[12px] text-[var(--text-muted)]">
            <span className="inline-flex items-center gap-1.5 font-medium">
              <MemoryStick className="w-4 h-4 text-[var(--text-subtle)]" />
              {t('内存', 'RAM')}
            </span>
            <span className="mono text-[11px]">{ovLoaded && memTotal > 0 ? fmtBytes(Math.max(0, memTotal - memUsed)) : '-'}</span>
          </div>
          {ovLoaded ? (
            <>
              <div className="text-[24px] font-semibold tracking-tight leading-none mono">{memPct.toFixed(1)}%</div>
              <HeroProgress value={memPct} ariaLabel="Memory" />
              <div className="text-[11px] text-[var(--text-subtle)] mono truncate">
                {fmtBytes(memUsed)} / {fmtBytes(memTotal)}
              </div>
            </>
          ) : (
            <>
              <Skeleton className="h-6 w-20 rounded-md" />
              <Skeleton className="h-2 w-full rounded-full" />
              <Skeleton className="h-3 w-24 rounded-md" />
            </>
          )}
        </div>

        <div className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] p-4 space-y-2.5">
          <div className="flex items-center justify-between text-[12px] text-[var(--text-muted)]">
            <span className="inline-flex items-center gap-1.5 font-medium">
              <HardDrive className="w-4 h-4 text-[var(--text-subtle)]" />
              {t('硬盘', 'Disk')}
            </span>
            <span className="mono text-[11px]">{ovLoaded && diskTotal > 0 ? fmtBytes(Math.max(0, diskTotal - diskUsed)) : '-'}</span>
          </div>
          {ovLoaded ? (
            <>
              <div className="text-[24px] font-semibold tracking-tight leading-none mono">{diskPct.toFixed(1)}%</div>
              <HeroProgress value={diskPct} ariaLabel="Disk" />
              <div className="text-[11px] text-[var(--text-subtle)] mono truncate">
                {fmtBytes(diskUsed)} / {fmtBytes(diskTotal)}
              </div>
            </>
          ) : (
            <>
              <Skeleton className="h-6 w-20 rounded-md" />
              <Skeleton className="h-2 w-full rounded-full" />
              <Skeleton className="h-3 w-24 rounded-md" />
            </>
          )}
        </div>

        <div className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] p-4 space-y-2.5">
          <div className="flex items-center justify-between text-[12px] text-[var(--text-muted)]">
            <span className="inline-flex items-center gap-1.5 font-medium">
              <Network className="w-4 h-4 text-[var(--text-subtle)]" />
              {t('网络', 'Net')}
            </span>
            <span className="mono text-[11px]">{trafficLoaded ? (quotaOn ? `${(traffic?.used_pct || 0).toFixed(0)}%` : '∞') : '—'}</span>
          </div>
          {ovLoaded ? (
            <div className="space-y-1">
              <div className="flex items-center justify-between text-[12.5px] mono font-semibold">
                <span className="inline-flex items-center gap-1 text-[var(--text-subtle)] font-normal text-[11px]">
                  <ArrowDown className="w-3 h-3 text-emerald-500" />RX
                </span>
                <span className="truncate">{fmtBps(rxBps)}</span>
              </div>
              <div className="flex items-center justify-between text-[12.5px] mono font-semibold">
                <span className="inline-flex items-center gap-1 text-[var(--text-subtle)] font-normal text-[11px]">
                  <ArrowUp className="w-3 h-3 text-sky-500" />TX
                </span>
                <span className="truncate">{fmtBps(txBps)}</span>
              </div>
            </div>
          ) : (
            <div className="space-y-2 py-0.5">
              <Skeleton className="h-4 w-full rounded-md" />
              <Skeleton className="h-4 w-full rounded-md" />
            </div>
          )}
          <div className="text-[11px] text-[var(--text-subtle)] mono truncate">
            {trafficLoaded ? `${fmtBytes(trUsed)} / ${quotaOn ? fmtBytes(traffic?.limit_bytes) : '∞'}` : '—'}
          </div>
        </div>
      </section>

      {/* Active Websites Group */}
      <section className="space-y-2">
        <div className="flex items-center justify-between px-1">
          <span className="text-[13px] font-semibold text-[var(--text-muted)]">
            {t('网站', 'Websites')} ({sites.length})
          </span>
          <button
            type="button"
            onClick={onOpenWebsites}
            className="text-[12.5px] text-[var(--text-muted)] inline-flex items-center gap-0.5 py-1 cursor-pointer"
          >
            {t('全部', 'All')}
            <ChevronRight className="w-3.5 h-3.5" />
          </button>
        </div>

        {showSkeleton ? (
          <div className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] p-4 space-y-3">
            <Skeleton className="h-10 w-full rounded-xl" />
            <Skeleton className="h-10 w-full rounded-xl" />
          </div>
        ) : sites.length === 0 ? (
          <div className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] px-4 py-6 text-center text-[13px] text-[var(--text-subtle)]">
            {t('暂无网站', 'No websites')}
          </div>
        ) : (
          <div className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] divide-y divide-[var(--border)] overflow-hidden">
            {sites.slice(0, 6).map((s) => {
              const dom = s.domains?.[0] || s.name
              const url = s.domains?.[0] ? `${s.https_enabled ? 'https' : 'http'}://${s.domains[0]}` : ''
              return (
                <div key={s.id} className="min-h-[56px] px-4 py-2.5 flex items-center justify-between gap-3">
                  <div className="flex items-center gap-3 min-w-0">
                    <span className="w-9 h-9 rounded-xl bg-[var(--surface-2)] flex items-center justify-center shrink-0">
                      <Globe className="w-4 h-4 text-[var(--text-muted)]" />
                    </span>
                    <div className="min-w-0">
                      <div className="text-[14.5px] font-medium truncate">{dom}</div>
                      <div className="flex items-center gap-1.5 mt-0.5">
                        <span className={`w-1.5 h-1.5 rounded-full ${s.enabled ? 'bg-emerald-500' : 'bg-[var(--text-subtle)]'}`} />
                        <span className="text-[11.5px] text-[var(--text-subtle)]">
                          {s.enabled ? t('运行中', 'Active') : t('已停用', 'Stopped')}
                        </span>
                        <Chip
                          size="sm"
                          variant="soft"
                          color={s.https_enabled ? 'success' : 'warning'}
                          className="h-4 px-1.5 text-[10px]"
                        >
                          {s.https_enabled ? <Lock className="w-2.5 h-2.5 mr-0.5" /> : <Unlock className="w-2.5 h-2.5 mr-0.5" />}
                          {s.https_enabled ? 'HTTPS' : 'HTTP'}
                        </Chip>
                      </div>
                    </div>
                  </div>
                  {url && (
                    <a
                      href={url}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="h-9 px-3 rounded-xl bg-[var(--surface-2)] text-[12.5px] font-medium inline-flex items-center gap-1 shrink-0"
                    >
                      {t('打开', 'Open')}
                      <ExternalLink className="w-3 h-3" />
                    </a>
                  )}
                </div>
              )
            })}
          </div>
        )}
      </section>

      {/* Running Apps Group */}
      <section className="space-y-2">
        <div className="flex items-center justify-between px-1">
          <span className="text-[13px] font-semibold text-[var(--text-muted)]">
            {t('运行中的应用', 'Running Apps')} ({runningApps.length})
          </span>
          <button
            type="button"
            onClick={onOpenApps}
            className="text-[12.5px] text-[var(--text-muted)] inline-flex items-center gap-0.5 py-1 cursor-pointer"
          >
            {t('管理', 'Manage')}
            <ChevronRight className="w-3.5 h-3.5" />
          </button>
        </div>

        {showSkeleton ? (
          <div className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] p-4 space-y-3">
            <Skeleton className="h-10 w-full rounded-xl" />
            <Skeleton className="h-10 w-full rounded-xl" />
          </div>
        ) : runningApps.length === 0 ? (
          <div className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] px-4 py-6 text-center text-[13px] text-[var(--text-subtle)]">
            {t('暂无运行中的应用', 'No running apps')}
          </div>
        ) : (
          <div className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] divide-y divide-[var(--border)] overflow-hidden">
            {runningApps.slice(0, 8).map((c) => {
              const hostPort = parsePrimaryHostPort(c.ports || '')
              const url = buildAppAccessURL(publicIP, hostPort)
              return (
                <div key={c.id} className="min-h-[56px] px-4 py-2.5 flex items-center justify-between gap-3">
                  <div className="flex items-center gap-3 min-w-0">
                    <AppIcon slug={guessAppSlug(c.name, c.image)} name={c.name} size="md" />
                    <div className="min-w-0">
                      <div className="text-[14.5px] font-medium truncate">{c.name}</div>
                      <div className="text-[11.5px] text-[var(--text-subtle)] mono">
                        {hostPort ? `:${hostPort}` : t('后台服务', 'Background')}
                      </div>
                    </div>
                  </div>
                  {url && (
                    <a
                      href={url}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="h-9 px-3 rounded-xl bg-[var(--surface-2)] text-[12.5px] font-medium inline-flex items-center gap-1 shrink-0"
                    >
                      {t('打开', 'Open')}
                      <ExternalLink className="w-3 h-3" />
                    </a>
                  )}
                </div>
              )
            })}
          </div>
        )}
      </section>
    </div>
  )
}
