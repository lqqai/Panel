import { useEffect, useRef, useState } from 'react'
import { Card, Chip } from '@heroui/react'
import { Activity, Box, Cpu, Globe, HardDrive, MemoryStick, Network, CalendarClock, ShieldCheck } from 'lucide-react'
import { api, fmtBps, fmtBytes, getCached, wsURL } from '../lib/api'
import { useActiveNodeId } from '../hooks/useVisibilityInterval'
import { useI18n } from '../lib/i18n'
import { usePerm } from '../lib/perm'
import { useUiMode } from '../lib/uiMode'
import { navigateTo } from '../lib/nav'
import { formatSensorReadings, formatVirtLabel, virtChipColor } from '../lib/hardwareLabels'
import { SimpleContainerItem, SimpleDashboard, SimpleSiteItem } from '../components/dashboard/SimpleDashboard'
import { HeroProgress, HeroTabs, PageShell, StatusDot } from '../components/UiPrimitives'
import { NavKey } from '../components/Shell'

interface Sample {
  ts: number
  cpu_pct: number
  mem_pct: number
  mem_used_bytes: number
  mem_total_bytes: number
  load1: number
  load5: number
  load15: number
  net_rx_bps: number
  net_tx_bps: number
  disk_read_bps: number
  disk_write_bps: number
}

interface TopProc {
  pid: number
  name: string
  user: string
  cpu_pct: number
  rss: number
}

interface Overview {
  hostname: string
  os: string
  platform: string
  kernel: string
  arch: string
  virt_type?: string
  virt_role?: string
  virt_product?: string
  uptime_text: string
  cpu_cores: number
  disk_used: number
  disk_total: number
  disk_pct: number
  swap_active: boolean
  swap_label: string
  latest: Sample
  series: Sample[]
  top_processes: TopProc[]
  hardware?: {
    max_temp_c?: number
    sensors?: { label: string; chip: string; temp_c: number }[]
    gpus?: { index: number; name: string; util_pct: number; mem_used_mb: number; mem_total_mb: number; temp_c: number; power_w: number }[]
  }
}

function drawDualLineChart(
  canvas: HTMLCanvasElement | null,
  series: Sample[],
  getA: (s: Sample) => number,
  getB: (s: Sample) => number,
  fixedMax?: number,
  skin?: 'white' | 'black',
  hoverIdx?: number | null,
  primaryHex?: string,
  secondaryHex?: string,
) {
  if (!canvas) return
  const ctx = canvas.getContext('2d')
  if (!ctx) return
  const rect = canvas.getBoundingClientRect()
  const w = Math.max(240, Math.floor(rect.width))
  const h = Math.max(140, Math.floor(rect.height))
  const dpr = window.devicePixelRatio || 1
  if (canvas.width !== w * dpr || canvas.height !== h * dpr) {
    canvas.width = w * dpr
    canvas.height = h * dpr
  }
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
  ctx.clearRect(0, 0, w, h)

  const fg = primaryHex || (skin === 'black' ? '#3b82f6' : '#2563eb')
  const fgSecondary = secondaryHex || (skin === 'black' ? '#a78bfa' : '#7c3aed')
  const muted = skin === 'black' ? '#94a3b8' : '#64748b'
  const grid = skin === 'black' ? 'rgba(148,163,184,0.10)' : 'rgba(15,23,42,0.06)'

  const padL = 44
  const padR = 10
  const padT = 12
  const padB = 18
  const pw = w - padL - padR
  const ph = h - padT - padB

  const pts = series.slice(-60)
  let maxVal = fixedMax || 100
  if (!fixedMax) {
    maxVal = 1024
    for (const s of pts) {
      maxVal = Math.max(maxVal, getA(s) * 1.18, getB(s) * 1.18)
    }
  }

  ctx.strokeStyle = grid
  ctx.lineWidth = 1
  ctx.setLineDash([3, 3])
  ctx.fillStyle = muted
  ctx.font = '10.5px ui-monospace, "JetBrains Mono", monospace'
  ctx.textAlign = 'right'
  ctx.textBaseline = 'middle'

  for (let i = 0; i <= 4; i++) {
    const ratio = i / 4
    const y = padT + ph * ratio
    ctx.beginPath()
    ctx.moveTo(padL, y)
    ctx.lineTo(w - padR, y)
    ctx.stroke()
    const val = maxVal * (1 - ratio)
    const label = fixedMax ? `${Math.round(val)}%` : val >= 1024 * 1024 ? `${(val / 1048576).toFixed(1)}M` : `${Math.round(val / 1024)}K`
    ctx.fillText(label, padL - 8, y)
  }
  ctx.setLineDash([])

  if (pts.length < 2) return

  const buildPoints = (getter: (s: Sample) => number) =>
    pts.map((s, idx) => {
      const x = padL + (idx / Math.max(1, pts.length - 1)) * pw
      const v = Math.min(maxVal, Math.max(0, getter(s)))
      const y = padT + ph - (v / maxVal) * ph
      return { x, y }
    })

  const traceSmooth = (coords: { x: number; y: number }[]) => {
    ctx.beginPath()
    ctx.moveTo(coords[0].x, coords[0].y)
    for (let i = 0; i < coords.length - 1; i++) {
      const p0 = coords[i]
      const p1 = coords[i + 1]
      const cx = (p0.x + p1.x) / 2
      ctx.bezierCurveTo(cx, p0.y, cx, p1.y, p1.x, p1.y)
    }
  }

  const coordsB = buildPoints(getB)
  const coordsA = buildPoints(getA)

  // Secondary line (dashed, calmer)
  ctx.save()
  ctx.strokeStyle = fgSecondary
  ctx.lineWidth = 1.5
  ctx.setLineDash([4, 3])
  traceSmooth(coordsB)
  ctx.stroke()
  ctx.restore()

  // Primary smooth curve with subtle area fill
  ctx.save()
  ctx.beginPath()
  ctx.moveTo(coordsA[0].x, padT + ph)
  for (let i = 0; i < coordsA.length; i++) {
    if (i === 0) {
      ctx.lineTo(coordsA[0].x, coordsA[0].y)
    } else {
      const p0 = coordsA[i - 1]
      const p1 = coordsA[i]
      const cx = (p0.x + p1.x) / 2
      ctx.bezierCurveTo(cx, p0.y, cx, p1.y, p1.x, p1.y)
    }
  }
  ctx.lineTo(coordsA[coordsA.length - 1].x, padT + ph)
  ctx.closePath()
  ctx.globalAlpha = skin === 'black' ? 0.14 : 0.10
  ctx.fillStyle = fg
  ctx.fill()
  ctx.restore()

  ctx.save()
  ctx.strokeStyle = fg
  ctx.lineWidth = 2.1
  traceSmooth(coordsA)
  ctx.stroke()
  ctx.restore()

  // Interactive hover crosshair & active point dot
  if (typeof hoverIdx === 'number' && hoverIdx >= 0 && hoverIdx < pts.length) {
    const pA = coordsA[hoverIdx]
    const pB = coordsB[hoverIdx]
    ctx.save()
    ctx.strokeStyle = skin === 'black' ? 'rgba(255,255,255,0.2)' : 'rgba(11,11,12,0.16)'
    ctx.lineWidth = 1
    ctx.beginPath()
    ctx.moveTo(pA.x, padT)
    ctx.lineTo(pA.x, padT + ph)
    ctx.stroke()

    ctx.fillStyle = skin === 'black' ? '#141416' : '#ffffff'
    ctx.strokeStyle = fgSecondary
    ctx.lineWidth = 2
    ctx.beginPath()
    ctx.arc(pB.x, pB.y, 3.5, 0, Math.PI * 2)
    ctx.fill()
    ctx.stroke()

    ctx.strokeStyle = fg
    ctx.beginPath()
    ctx.arc(pA.x, pA.y, 4, 0, Math.PI * 2)
    ctx.fill()
    ctx.stroke()
    ctx.restore()
  }
}

interface TrafficSum {
  counted_bytes: number
  limit_bytes: number
  used_pct: number
  rx_bytes: number
  tx_bytes: number
  config: { enabled: boolean; reset_day: number }
}

export function DashboardView({
  skin,
  role = 'admin',
  onNavigate,
}: {
  skin: 'white' | 'black'
  role?: 'admin' | 'viewer'
  onNavigate: (nav: NavKey) => void
}) {
  const { t } = useI18n()
  const { can } = usePerm()
  const { isSimple } = useUiMode()
  const isViewer = role === 'viewer'
  const activeNodeId = useActiveNodeId()
  const canContainers = can('containers', 'read')
  const canWebsites = can('websites', 'read')
  const canNetwork = can('network', 'read')
  const canCrons = can('crons', 'read')

  const readCacheForNode = (nid: string) => {
    const ovCached = getCached<Overview>('/api/v1/metrics/overview', nid)
    const dcCached = canContainers ? getCached<{ items?: SimpleContainerItem[] }>('/api/v1/docker/containers', nid) : undefined
    const wsCached = canWebsites ? getCached<{ items?: SimpleSiteItem[] }>('/api/v1/websites', nid) : undefined
    const fwCached = canNetwork ? getCached<unknown[]>('/api/v1/forwards', nid) : undefined
    const fwallCached = canNetwork ? getCached<{ enabled: boolean }>('/api/v1/firewall/status', nid) : undefined
    const crCached = canCrons ? getCached<unknown[]>('/api/v1/crons', nid) : undefined
    const trCached = canNetwork ? getCached<TrafficSum>('/api/v1/network/traffic', nid) : undefined
    const cItems = Array.isArray(dcCached?.items) ? dcCached!.items! : []
    const sItems = Array.isArray(wsCached?.items) ? wsCached!.items! : []
    return {
      ovCached,
      cItems,
      sItems,
      hasServicesCache: (!canContainers || dcCached !== undefined) && (!canWebsites || wsCached !== undefined),
      hasMetaCache: (!canNetwork || fwallCached !== undefined) && (!canCrons || crCached !== undefined),
      summary: {
        containersRunning: cItems.filter((c) => c.state === 'running').length,
        containersTotal: cItems.length,
        sites: sItems.length,
        forwards: Array.isArray(fwCached) ? fwCached.length : 0,
        fwOn: Boolean(fwallCached?.enabled),
        crons: Array.isArray(crCached) ? crCached.length : 0,
      },
      trafficSum: trCached ?? null,
    }
  }

  const initCache = readCacheForNode(activeNodeId)
  const [ov, setOv] = useState<Overview | null>(() => initCache.ovCached ?? null)
  const [range, setRange] = useState<'live' | '1h' | '6h' | '24h' | '7d'>('live')
  const [series, setSeries] = useState<Sample[]>(() => initCache.ovCached?.series || [])
  const [summary, setSummary] = useState(() => initCache.summary)
  const [simpleSites, setSimpleSites] = useState<SimpleSiteItem[]>(() => initCache.sItems)
  const [simpleContainers, setSimpleContainers] = useState<SimpleContainerItem[]>(() => initCache.cItems)
  const [servicesLoaded, setServicesLoaded] = useState<boolean>(() => initCache.hasServicesCache)
  const [metaLoaded, setMetaLoaded] = useState<boolean>(() => initCache.hasMetaCache)
  const [trafficSum, setTrafficSum] = useState<TrafficSum | null>(() => initCache.trafficSum)

  const rangeRef = useRef(range)
  rangeRef.current = range
  const reqSeqRef = useRef(0)

  const cpuCanvasRef = useRef<HTMLCanvasElement>(null)
  const netCanvasRef = useRef<HTMLCanvasElement>(null)
  const [cpuHover, setCpuHover] = useState<number | null>(null)
  const [netHover, setNetHover] = useState<number | null>(null)
  const [procSort, setProcSort] = useState<'cpu' | 'mem'>('cpu')
  const [accentRev, setAccentRev] = useState(0)

  useEffect(() => {
    const html = document.documentElement
    const obs = new MutationObserver(() => setAccentRev((n) => n + 1))
    obs.observe(html, { attributes: true, attributeFilter: ['data-accent', 'style', 'data-skin', 'class'] })
    return () => obs.disconnect()
  }, [])

  const loadAll = (targetNodeId: string) => {
    const seq = ++reqSeqRef.current
    const snap = readCacheForNode(targetNodeId)

    // Immediately hydrate cached values for instant node switching
    setOv(snap.ovCached ?? null)
    if (rangeRef.current === 'live') {
      setSeries(snap.ovCached?.series || [])
    }
    setSimpleContainers(snap.cItems)
    setSimpleSites(snap.sItems)
    setSummary(snap.summary)
    setTrafficSum(snap.trafficSum)
    setServicesLoaded(snap.hasServicesCache)
    setMetaLoaded(snap.hasMetaCache)

    const isStale = () => seq !== reqSeqRef.current

    // Fire all requests concurrently and update UI progressively
    api<Overview>('/api/v1/metrics/overview', { nodeId: targetNodeId, silentError: true })
      .then((data) => {
        if (isStale()) return
        setOv(data)
        if (rangeRef.current === 'live') {
          setSeries(data.series || [])
        }
      })
      .catch(() => {})

    let containersDone = !canContainers
    let sitesDone = !canWebsites
    const checkServicesDone = () => {
      if (isStale()) return
      if (containersDone && sitesDone) setServicesLoaded(true)
    }

    if (canContainers) {
      api<{ items?: SimpleContainerItem[] }>('/api/v1/docker/containers', { nodeId: targetNodeId, silentError: true })
        .then((res) => {
          if (isStale()) return
          const cItems = Array.isArray(res?.items) ? res.items : []
          setSimpleContainers(cItems)
          setSummary((prev) => ({
            ...prev,
            containersRunning: cItems.filter((c) => c.state === 'running').length,
            containersTotal: cItems.length,
          }))
          if (cItems.length > 0) setServicesLoaded(true)
        })
        .catch(() => {})
        .finally(() => {
          containersDone = true
          checkServicesDone()
        })
    }

    if (canWebsites) {
      api<{ items?: SimpleSiteItem[] }>('/api/v1/websites', { nodeId: targetNodeId, silentError: true })
        .then((res) => {
          if (isStale()) return
          const sItems = Array.isArray(res?.items) ? res.items : []
          setSimpleSites(sItems)
          setSummary((prev) => ({ ...prev, sites: sItems.length }))
          if (sItems.length > 0) setServicesLoaded(true)
        })
        .catch(() => {})
        .finally(() => {
          sitesDone = true
          checkServicesDone()
        })
    }

    let fwDone = !canNetwork
    let cronsDone = !canCrons
    const checkMetaDone = () => {
      if (isStale()) return
      if (fwDone && cronsDone) setMetaLoaded(true)
    }

    if (canNetwork) {
      api<{ enabled: boolean }>('/api/v1/firewall/status', { nodeId: targetNodeId, silentError: true })
        .then((res) => {
          if (isStale()) return
          setSummary((prev) => ({ ...prev, fwOn: Boolean(res?.enabled) }))
        })
        .catch(() => {})
        .finally(() => {
          fwDone = true
          checkMetaDone()
        })

      api<TrafficSum>('/api/v1/network/traffic', { nodeId: targetNodeId, silentError: true })
        .then((res) => {
          if (isStale() || !res) return
          setTrafficSum(res)
        })
        .catch(() => {})

      if (!isSimple) {
        api<unknown[]>('/api/v1/forwards', { nodeId: targetNodeId, silentError: true })
          .then((res) => {
            if (isStale()) return
            setSummary((prev) => ({ ...prev, forwards: Array.isArray(res) ? res.length : 0 }))
          })
          .catch(() => {})
      }
    }

    if (canCrons) {
      api<unknown[]>('/api/v1/crons', { nodeId: targetNodeId, silentError: true })
        .then((res) => {
          if (isStale()) return
          setSummary((prev) => ({ ...prev, crons: Array.isArray(res) ? res.length : 0 }))
        })
        .catch(() => {})
        .finally(() => {
          cronsDone = true
          checkMetaDone()
        })
    }
  }

  useEffect(() => {
    loadAll(activeNodeId)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [activeNodeId, isSimple])

  useEffect(() => {
    let cancelled = false
    setSeries([])
    if (range === 'live') {
      const ws = new WebSocket(wsURL('/ws/v1/metrics/live', activeNodeId))
      ws.onmessage = (ev) => {
        if (cancelled) return
        try {
          const sample = JSON.parse(ev.data) as Sample
          setOv((prev) => (prev ? { ...prev, latest: sample } : prev))
          setSeries((prev) => [...prev.slice(-59), sample])
        } catch {
          // ignore
        }
      }
      return () => {
        cancelled = true
        ws.close()
      }
    } else {
      api<Sample[]>(`/api/v1/metrics/history?range=${range}`, { nodeId: activeNodeId }).then((rows) => {
        if (!cancelled && Array.isArray(rows)) setSeries(rows)
      })
      return () => {
        cancelled = true
      }
    }
  }, [range, activeNodeId])

  useEffect(() => {
    const drawAll = () => {
      const cs = getComputedStyle(document.documentElement)
      const cv = (name: string, fallback: string) => cs.getPropertyValue(name).trim() || fallback
      const cpuCol = cv('--chart-1', skin === 'black' ? '#f4f4f5' : '#0b0b0c')
      const memCol = cv('--chart-2', skin === 'black' ? '#a1a1aa' : '#71717a')
      const txCol = cv('--chart-3', skin === 'black' ? '#e4e4e7' : '#18181b')
      const rxCol = cv('--chart-4', skin === 'black' ? '#71717a' : '#a1a1aa')
      drawDualLineChart(cpuCanvasRef.current, series, (s) => s.cpu_pct, (s) => s.mem_pct, 100, skin, cpuHover, cpuCol, memCol)
      drawDualLineChart(netCanvasRef.current, series, (s) => s.net_tx_bps, (s) => s.net_rx_bps, undefined, skin, netHover, txCol, rxCol)
    }
    drawAll()
    window.addEventListener('resize', drawAll)
    return () => window.removeEventListener('resize', drawAll)
  }, [series, skin, cpuHover, netHover, accentRev])

  const chartPts = series.slice(-60)
  const handleChartMove = (e: React.MouseEvent<HTMLCanvasElement>, setter: (idx: number | null) => void) => {
    if (chartPts.length < 2) return
    const rect = e.currentTarget.getBoundingClientRect()
    const x = e.clientX - rect.left - 44
    const pw = Math.max(1, rect.width - 54)
    const ratio = Math.max(0, Math.min(1, x / pw))
    setter(Math.round(ratio * (chartPts.length - 1)))
  }
  const cpuHoverSample = cpuHover != null && chartPts[cpuHover] ? chartPts[cpuHover] : null
  const netHoverSample = netHover != null && chartPts[netHover] ? chartPts[netHover] : null

  const latest = ov?.latest

  if (isSimple) {
    const nodesCached = getCached<{ id: string; public_ip?: string }[]>('/api/v1/nodes', 'local') || []
    const pubIP = nodesCached.find((n) => n.id === (activeNodeId || 'local'))?.public_ip || ''
    return (
      <PageShell className="overflow-y-auto">
        <SimpleDashboard
          cpuPct={latest?.cpu_pct ?? 0}
          cpuCores={ov?.cpu_cores ?? 0}
          load1={latest?.load1 ?? 0}
          memPct={latest?.mem_pct ?? 0}
          memUsed={latest?.mem_used_bytes ?? 0}
          memTotal={latest?.mem_total_bytes ?? 0}
          diskPct={ov?.disk_pct ?? 0}
          diskUsed={ov?.disk_used ?? 0}
          diskTotal={ov?.disk_total ?? 0}
          netRxBps={latest?.net_rx_bps ?? 0}
          netTxBps={latest?.net_tx_bps ?? 0}
          trafficSum={trafficSum}
          publicIP={pubIP}
          sites={simpleSites}
          containers={simpleContainers}
          summary={summary}
          servicesLoading={!servicesLoaded}
          metaLoaded={metaLoaded}
          isViewer={isViewer}
          onNavigate={onNavigate}
        />
      </PageShell>
    )
  }

  return (
    <PageShell className="overflow-y-auto pb-4">
      {/* 4 KPI Cards */}
      <div className="shrink-0 grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3.5">
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 sm:p-5 space-y-2.5 shadow-xs">
          <div className="flex items-center justify-between text-[12.5px] text-[var(--text-muted)]">
            <span className="flex items-center gap-2 font-medium">
              <span className="w-8 h-8 rounded-xl bg-[var(--accent-soft)] border border-[var(--accent-border)] flex items-center justify-center text-[var(--accent-soft-fg)]">
                <Cpu className="w-4 h-4" />
              </span>
              CPU
            </span>
            <span className="mono text-[11.5px]">{t('{n} 核', '{n} vCPU', { n: ov?.cpu_cores || 0 })}</span>
          </div>
          <div className="text-[26px] font-semibold mono leading-none tracking-tight">{(latest?.cpu_pct ?? 0).toFixed(1)}%</div>
          <HeroProgress value={latest?.cpu_pct || 0} ariaLabel="CPU Usage" />
        </Card>

        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 sm:p-5 space-y-2.5 shadow-xs">
          <div className="flex items-center justify-between text-[12.5px] text-[var(--text-muted)]">
            <span className="flex items-center gap-2 font-medium">
              <span className="w-8 h-8 rounded-xl bg-[var(--accent-soft)] border border-[var(--accent-border)] flex items-center justify-center text-[var(--accent-soft-fg)]">
                <MemoryStick className="w-4 h-4" />
              </span>
              {t('内存', 'Memory')}
            </span>
            <span className="mono text-[11.5px]">
              {fmtBytes(latest?.mem_used_bytes)} / {fmtBytes(latest?.mem_total_bytes)}
            </span>
          </div>
          <div className="text-[26px] font-semibold mono leading-none tracking-tight">{(latest?.mem_pct ?? 0).toFixed(1)}%</div>
          <HeroProgress value={latest?.mem_pct || 0} ariaLabel="Memory Usage" />
        </Card>

        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 sm:p-5 space-y-2.5 shadow-xs">
          <div className="flex items-center justify-between text-[12.5px] text-[var(--text-muted)]">
            <span className="flex items-center gap-2 font-medium">
              <span className="w-8 h-8 rounded-xl bg-[var(--accent-soft)] border border-[var(--accent-border)] flex items-center justify-center text-[var(--accent-soft-fg)]">
                <Activity className="w-4 h-4" />
              </span>
              {t('负载 (1/5/15)', 'Load (1/5/15)')}
            </span>
            <span className="mono text-[11.5px]">{t('{n} 核心', '{n} CORES', { n: ov?.cpu_cores || 0 })}</span>
          </div>
          <div className="text-[26px] font-semibold mono leading-none tracking-tight">{(latest?.load1 ?? 0).toFixed(2)}</div>
          <div className="text-[12px] text-[var(--text-muted)] mono">
            {(latest?.load1 ?? 0).toFixed(2)} / {(latest?.load5 ?? 0).toFixed(2)} / {(latest?.load15 ?? 0).toFixed(2)}
          </div>
        </Card>

        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 sm:p-5 space-y-2.5 shadow-xs">
          <div className="flex items-center justify-between text-[12.5px] text-[var(--text-muted)]">
            <span className="flex items-center gap-2 font-medium">
              <span className="w-8 h-8 rounded-xl bg-[var(--accent-soft)] border border-[var(--accent-border)] flex items-center justify-center text-[var(--accent-soft-fg)]">
                <HardDrive className="w-4 h-4" />
              </span>
              {t('磁盘 /', 'Disk /')}
            </span>
            <span className="mono text-[11.5px]">
              {fmtBytes(ov?.disk_used)} / {fmtBytes(ov?.disk_total)}
            </span>
          </div>
          <div className="flex items-baseline justify-between">
            <span className="text-[26px] font-semibold mono leading-none tracking-tight">{(ov?.disk_pct ?? 0).toFixed(1)}%</span>
            <button
              className="mono text-[11.5px] text-[var(--text-muted)] hover:text-[var(--text)] cursor-pointer underline"
              onClick={() => navigateTo('hostsys', 'disks')}
            >
              {ov?.swap_active ? ov.swap_label : t('交换分区 0B', 'Swap 0B')}
            </button>
          </div>
          <HeroProgress value={ov?.disk_pct || 0} ariaLabel="Disk Usage" />
        </Card>
      </div>

      {/* Charts */}
      <div className="shrink-0 grid grid-cols-1 lg:grid-cols-2 gap-3.5">
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 sm:p-5 shadow-xs">
          <div className="flex flex-wrap items-center justify-between gap-2 mb-3">
            <div className="flex items-center gap-2 text-[13.5px] font-semibold">
              <span>{t('CPU / 内存趋势', 'CPU / Memory Trend')}</span>
              <span className="mono text-[11px] font-normal text-[var(--text-subtle)]">{t('— CPU · -- 内存', '— CPU · -- MEM')}</span>
            </div>
            <HeroTabs
              value={range}
              onChange={(k) => setRange(k as typeof range)}
              items={([
                { key: 'live', label: t('实时', 'LIVE') },
                { key: '1h', label: t('1小时', '1H') },
                { key: '6h', label: t('6小时', '6H') },
                { key: '24h', label: t('24小时', '24H') },
                { key: '7d', label: t('7天', '7D') },
              ] as const).map((r) => ({
                key: r.key,
                label: <span className="mono text-[11px]">{r.label}</span>,
              }))}
            />
          </div>
          <div className="relative">
            <canvas
              ref={cpuCanvasRef}
              onMouseMove={(e) => handleChartMove(e, setCpuHover)}
              onMouseLeave={() => setCpuHover(null)}
              className="w-full h-40 sm:h-44 block cursor-crosshair"
            />
            {cpuHoverSample && (
              <div className="pointer-events-none absolute top-1 right-2 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-elevated)]/95 backdrop-blur px-2.5 py-1.5 shadow-md text-[11px] mono flex items-center gap-3">
                <span className="inline-flex items-center gap-1"><span className="w-1.5 h-1.5 rounded-full" style={{ backgroundColor: 'var(--chart-1)' }} />CPU {cpuHoverSample.cpu_pct.toFixed(1)}%</span>
                <span className="inline-flex items-center gap-1 text-[var(--text-muted)]"><span className="w-1.5 h-1.5 rounded-full" style={{ backgroundColor: 'var(--chart-2)' }} />{t('内存', 'MEM')} {cpuHoverSample.mem_pct.toFixed(1)}%</span>
              </div>
            )}
          </div>
        </Card>

        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 sm:p-5 shadow-xs">
          <div className="flex flex-wrap items-center justify-between gap-2 mb-3">
            <div className="flex flex-wrap items-center gap-2 text-[13.5px] font-semibold">
              <span className="whitespace-nowrap">{t('网络吞吐', 'Network Throughput')}</span>
              <span className="mono text-[11px] font-normal text-[var(--text-subtle)] whitespace-nowrap">{t('— 上传 · -- 下载', '— TX · -- RX')}</span>
            </div>
            <div className="mono text-[12px] text-[var(--text-muted)] whitespace-nowrap">
              {t('下载', 'RX')} {fmtBps(latest?.net_rx_bps)} · {t('上传', 'TX')} {fmtBps(latest?.net_tx_bps)}
            </div>
          </div>
          <div className="relative">
            <canvas
              ref={netCanvasRef}
              onMouseMove={(e) => handleChartMove(e, setNetHover)}
              onMouseLeave={() => setNetHover(null)}
              className="w-full h-40 sm:h-44 block cursor-crosshair"
            />
            {netHoverSample && (
              <div className="pointer-events-none absolute top-1 right-2 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-elevated)]/95 backdrop-blur px-2.5 py-1.5 shadow-md text-[11px] mono flex items-center gap-3">
                <span className="inline-flex items-center gap-1"><span className="w-1.5 h-1.5 rounded-full" style={{ backgroundColor: 'var(--chart-3)' }} />{t('上传', 'TX')} {fmtBps(netHoverSample.net_tx_bps)}</span>
                <span className="inline-flex items-center gap-1 text-[var(--text-muted)]"><span className="w-1.5 h-1.5 rounded-full" style={{ backgroundColor: 'var(--chart-4)' }} />{t('下载', 'RX')} {fmtBps(netHoverSample.net_rx_bps)}</span>
              </div>
            )}
          </div>
        </Card>
      </div>

      {/* Module Status Strip */}
      <div className="shrink-0 grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-3">
        <Card
          onClick={() => navigateTo('network', 'overview')}
          className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-3 text-left transition-colors cursor-pointer shadow-xs"
        >
          <div className="flex items-center justify-between text-[11px] text-[var(--text-muted)]">
            <span>{t('本月流量', 'Monthly Traffic')}</span>
            <span className="mono text-[10px]">
              {(trafficSum?.limit_bytes || 0) > 0
                ? `${trafficSum!.used_pct.toFixed(0)}%`
                : t('{d}日重置', 'R{d}', { d: trafficSum?.config?.reset_day || 1 })}
            </span>
          </div>
          <div className="text-[14px] font-semibold mono mt-1 truncate">
            {(trafficSum?.limit_bytes || 0) > 0 ? (
              <>
                {fmtBytes(trafficSum?.counted_bytes || 0)}
                <span className="text-[11px] font-normal text-[var(--text-muted)]"> / {fmtBytes(trafficSum?.limit_bytes)}</span>
              </>
            ) : (
              <>
                {fmtBytes((trafficSum?.rx_bytes || 0) + (trafficSum?.tx_bytes || 0))}
                <span className="text-[11px] font-normal text-[var(--text-muted)]"> / ∞</span>
              </>
            )}
          </div>
          {(trafficSum?.limit_bytes || 0) > 0 && (
            <HeroProgress value={Math.min(100, trafficSum?.used_pct || 0)} ariaLabel="Monthly Quota" className="mt-1.5" />
          )}
        </Card>
        <Card
          onClick={() => onNavigate('containers')}
          className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-3 text-left transition-colors cursor-pointer shadow-xs"
        >
          <div className="flex items-center justify-between text-[11px] text-[var(--text-muted)]">
            <span>{t('容器运行', 'Containers')}</span>
            <Box className="w-3.5 h-3.5" />
          </div>
          <div className="text-[15px] font-semibold mono mt-1">
            {summary.containersRunning}/{summary.containersTotal}
          </div>
        </Card>
        <Card
          onClick={() => onNavigate('websites')}
          className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-3 text-left transition-colors cursor-pointer shadow-xs"
        >
          <div className="flex items-center justify-between text-[11px] text-[var(--text-muted)]">
            <span>{t('站点数量', 'Websites')}</span>
            <Globe className="w-3.5 h-3.5" />
          </div>
          <div className="text-[15px] font-semibold mono mt-1">{summary.sites}</div>
        </Card>
        <Card
          onClick={() => navigateTo('network', 'forward')}
          className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-3 text-left transition-colors cursor-pointer shadow-xs"
        >
          <div className="flex items-center justify-between text-[11px] text-[var(--text-muted)]">
            <span>{t('端口转发', 'Port Forwards')}</span>
            <Network className="w-3.5 h-3.5" />
          </div>
          <div className="text-[15px] font-semibold mono mt-1">{summary.forwards} {t('条', '')}</div>
        </Card>
        <Card
          onClick={() => navigateTo('network', 'firewall')}
          className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-3 text-left transition-colors cursor-pointer shadow-xs"
        >
          <div className="flex items-center justify-between text-[11px] text-[var(--text-muted)]">
            <span>{t('主机防火墙', 'Firewall')}</span>
            <ShieldCheck className="w-3.5 h-3.5" />
          </div>
          <div className="text-[15px] font-semibold mono mt-1 flex items-center gap-2">
            <StatusDot ok={summary.fwOn} />
            {summary.fwOn ? t('运行中', 'Active') : t('已关闭', 'Disabled')}
          </div>
        </Card>
        <Card
          onClick={() => navigateTo('monitors', 'crons')}
          className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-3 text-left transition-colors cursor-pointer shadow-xs"
        >
          <div className="flex items-center justify-between text-[11px] text-[var(--text-muted)]">
            <span>{t('计划任务', 'Cron Jobs')}</span>
            <CalendarClock className="w-3.5 h-3.5" />
          </div>
          <div className="text-[15px] font-semibold mono mt-1">{summary.crons} {t('项', '')}</div>
        </Card>
      </div>

      {/* Bottom 8:4 Grid — Top Processes + Host & Hardware */}
      <div className="shrink-0 grid grid-cols-1 xl:grid-cols-12 gap-3.5 items-start">
        <Card className="xl:col-span-8 bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl overflow-hidden shadow-xs p-0">
          <div className="px-4 sm:px-5 py-3 border-b border-[var(--border)] bg-[var(--surface-2)]/60 flex flex-wrap items-center justify-between gap-2.5">
            <span className="font-semibold text-[13px]">{t('进程占用排行', 'Top Processes')}</span>
            <div className="flex items-center gap-2.5">
              <div className="inline-flex items-center p-0.5 rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)]">
                <button
                  type="button"
                  onClick={() => setProcSort('cpu')}
                  className={`h-6 px-2.5 rounded-lg text-[11.5px] font-medium cursor-pointer transition-colors ${
                    procSort === 'cpu'
                      ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] shadow-xs'
                      : 'text-[var(--text-muted)] hover:text-[var(--text)]'
                  }`}
                >
                  {t('按 CPU', 'By CPU')}
                </button>
                <button
                  type="button"
                  onClick={() => setProcSort('mem')}
                  className={`h-6 px-2.5 rounded-lg text-[11.5px] font-medium cursor-pointer transition-colors ${
                    procSort === 'mem'
                      ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] shadow-xs'
                      : 'text-[var(--text-muted)] hover:text-[var(--text)]'
                  }`}
                >
                  {t('按内存', 'By Memory')}
                </button>
              </div>
              <button
                type="button"
                className="text-[12px] text-[var(--text-muted)] hover:text-[var(--text)] cursor-pointer transition-colors"
                onClick={() => navigateTo('hostsys', 'procs')}
              >
                {t('全部 →', 'View All →')}
              </button>
            </div>
          </div>
          {(() => {
            const sortedProcs = [...(ov?.top_processes || [])]
              .sort((a, b) => (procSort === 'mem' ? b.rss - a.rss : b.cpu_pct - a.cpu_pct))
              .slice(0, 6)
            const maxVal = sortedProcs.reduce(
              (acc, p) => Math.max(acc, procSort === 'mem' ? p.rss : p.cpu_pct),
              procSort === 'mem' ? 1 : 10,
            )
            if (sortedProcs.length === 0) {
              return (
                <div className="px-5 py-10 text-center text-[12.5px] text-[var(--text-subtle)]">
                  {t('暂无进程数据', 'No process data')}
                </div>
              )
            }
            return (
              <div className="divide-y divide-[var(--border)]">
                {sortedProcs.map((p, idx) => {
                  const pct = Math.max(2, Math.min(100, ((procSort === 'mem' ? p.rss : p.cpu_pct) / Math.max(1, maxVal)) * 100))
                  return (
                    <div
                      key={p.pid}
                      className="px-4 sm:px-5 py-2.5 flex items-center justify-between gap-4 hover:bg-[var(--surface-hover)]/40 transition-colors"
                    >
                      <div className="flex items-center gap-3 min-w-0 flex-1">
                        <span
                          className={`w-5 h-5 rounded-md border mono text-[10.5px] font-medium flex items-center justify-center shrink-0 ${
                            idx === 0
                              ? 'bg-[var(--accent-soft)] border-[var(--accent-border)] text-[var(--accent-soft-fg)]'
                              : 'bg-[var(--surface-2)] border-[var(--border)] text-[var(--text-muted)]'
                          }`}
                        >
                          {idx + 1}
                        </span>
                        <div className="min-w-0">
                          <div className="mono text-[12.5px] font-semibold truncate">{p.name}</div>
                          <div className="mono text-[10.5px] text-[var(--text-subtle)] truncate">
                            {p.user} · PID {p.pid}
                          </div>
                        </div>
                      </div>
                      <div className="flex items-center gap-4 shrink-0">
                        <div className="hidden sm:flex items-center gap-2.5 w-36 md:w-44">
                          <div className="flex-1 h-1.5 rounded-full bg-[var(--surface-2)] overflow-hidden">
                            <div
                              className="h-full rounded-full bg-[var(--accent-bg)] transition-all duration-300"
                              style={{ width: `${pct}%` }}
                            />
                          </div>
                        </div>
                        <div className="text-right w-14 mono text-[12.5px] font-medium">
                          {p.cpu_pct.toFixed(1)}%
                          <div className="text-[10px] font-normal text-[var(--text-subtle)]">CPU</div>
                        </div>
                        <div className="text-right w-20 mono text-[12.5px] font-medium">
                          {fmtBytes(p.rss)}
                          <div className="text-[10px] font-normal text-[var(--text-subtle)]">{t('内存', 'MEM')}</div>
                        </div>
                      </div>
                    </div>
                  )
                })}
              </div>
            )
          })()}
        </Card>

        <Card className="xl:col-span-4 bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl overflow-hidden shadow-xs p-0">
          <div className="px-4 sm:px-5 py-3 border-b border-[var(--border)] bg-[var(--surface-2)]/60 flex items-center justify-between gap-2">
            <div className="flex items-center gap-2 min-w-0">
              <span className="font-semibold text-[13px] whitespace-nowrap">{t('主机与硬件', 'Host & Hardware')}</span>
              {formatVirtLabel(ov?.virt_type, t) && (
                <Chip
                  size="sm"
                  variant="soft"
                  color={virtChipColor(ov?.virt_type)}
                  className="text-[10.5px] h-5 px-2 shrink-0"
                  title={ov?.virt_product || ov?.virt_type}
                >
                  {formatVirtLabel(ov?.virt_type, t)}
                </Chip>
              )}
            </div>
            <button
              type="button"
              className="text-[12px] text-[var(--text-muted)] hover:text-[var(--text)] cursor-pointer transition-colors shrink-0"
              onClick={() => navigateTo('hostsys', 'system')}
            >
              {t('主机详情 →', 'Details →')}
            </button>
          </div>
          <div className="p-4 space-y-4">
            <div className="grid grid-cols-2 gap-3 text-[12px]">
              <div className="min-w-0">
                <div className="text-[10.5px] text-[var(--text-subtle)]">{t('主机名', 'Hostname')}</div>
                <div className="mono font-medium truncate mt-0.5">{ov?.hostname || '—'}</div>
              </div>
              <div className="min-w-0">
                <div className="text-[10.5px] text-[var(--text-subtle)]">{t('运行时长', 'Uptime')}</div>
                <div className="mono font-medium truncate mt-0.5">{ov?.uptime_text || '—'}</div>
              </div>
              <div className="min-w-0">
                <div className="text-[10.5px] text-[var(--text-subtle)]">{t('操作系统', 'OS')}</div>
                <div className="mono font-medium truncate mt-0.5">{ov?.platform || ov?.os || '—'}</div>
              </div>
              <div className="min-w-0">
                <div className="text-[10.5px] text-[var(--text-subtle)]">{t('内核版本', 'Kernel')}</div>
                <div className="mono font-medium truncate mt-0.5" title={ov?.kernel}>{ov?.kernel || '—'}</div>
              </div>
              {ov?.virt_product && (
                <div className="min-w-0 col-span-2">
                  <div className="text-[10.5px] text-[var(--text-subtle)]">{t('硬件型号', 'Hardware')}</div>
                  <div className="mono font-medium truncate mt-0.5" title={ov.virt_product}>{ov.virt_product}</div>
                </div>
              )}
            </div>

            {(ov?.hardware?.gpus?.length || 0) > 0 && (
              <div className="border-t border-[var(--border)] pt-3 space-y-2">
                <div className="text-[11px] font-medium text-[var(--text-muted)]">GPU</div>
                <div className="space-y-1.5">
                  {(ov?.hardware?.gpus || []).map((g) => (
                    <div
                      key={g.index}
                      className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/50 px-3 py-2 flex flex-wrap items-center justify-between gap-2 mono text-[11.5px]"
                    >
                      <span className="font-semibold">GPU {g.index}</span>
                      <span className="text-[var(--text-muted)]">
                        {g.util_pct}% · {g.mem_used_mb}/{g.mem_total_mb} MiB · {g.temp_c}°C
                        {g.power_w > 0 ? ` · ${g.power_w}W` : ''}
                      </span>
                    </div>
                  ))}
                </div>
              </div>
            )}

            {(ov?.hardware?.sensors?.length || 0) > 0 && (
              <div className="border-t border-[var(--border)] pt-3 space-y-2">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-[11px] font-medium text-[var(--text-muted)]">{t('硬件温度', 'Temperatures')}</span>
                  {typeof ov?.hardware?.max_temp_c === 'number' && ov.hardware.max_temp_c > 0 && (
                    <span
                      className={`mono text-[10.5px] px-2 py-0.5 rounded-full bg-[var(--surface-2)] border border-[var(--border)] ${
                        ov.hardware.max_temp_c >= 70 ? 'text-amber-600 dark:text-amber-400' : 'text-[var(--text-muted)]'
                      }`}
                    >
                      {t('最高', 'Max')} {ov.hardware.max_temp_c}°C
                    </span>
                  )}
                </div>
                <div className="grid grid-cols-2 gap-2">
                  {formatSensorReadings((ov?.hardware?.sensors || []).slice(0, 6), t).map((sn, i) => (
                    <div
                      key={i}
                      title={sn.rawLabel}
                      className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/40 px-2.5 py-1.5 flex items-center justify-between gap-2 text-[11.5px]"
                    >
                      <span className="text-[var(--text-muted)] truncate">{sn.displayLabel}</span>
                      <span
                        className={`mono font-medium shrink-0 ${
                          sn.temp_c >= 70 ? 'text-amber-600 dark:text-amber-400' : 'text-[var(--text)]'
                        }`}
                      >
                        {sn.temp_c}°C
                      </span>
                    </div>
                  ))}
                </div>
              </div>
            )}
          </div>
        </Card>
      </div>
    </PageShell>
  )
}
