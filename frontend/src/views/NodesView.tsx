import { useEffect, useRef, useState } from 'react'
import { Button, Card, Chip, Input, Label, TextArea } from '@heroui/react'
import { ExternalLink, GripVertical, MoreHorizontal, Terminal } from 'lucide-react'
import { api, copyText, fmtBps, fmtBytes, fmtTime, getActiveNodeId, getCached, setActiveNodeId } from '../lib/api'
import { formatVirtLabel, virtChipColor } from '../lib/hardwareLabels'
import { useVisibilityInterval } from '../hooks/useVisibilityInterval'
import { useI18n } from '../lib/i18n'
import { useHashTab, navigateTo } from '../lib/nav'
import { NodeFlagIcon } from '../components/CountryFlag'
import { FleetView } from './FleetView'
import {
  ConfirmDialog,
  HeroCheckbox,
  HeroProgress,
  HeroSelect,
  HeroTabs,
  LoadingCard,
  Modal,
  PageShell,
  PageToolbar,
  StatusDot,
  ViewportCard,
} from '../components/UiPrimitives'

interface NodeOverview {
  id: string
  name: string
  is_local: boolean
  public_ip: string
  region_mode: string
  os: string
  arch: string
  kernel_version: string
  agent_version: string
  agent_commit?: string
  status: string
  latency_ms: number
  tags: string[]
  provider?: string
  node_group?: string
  expire_at?: number
  billing_cycle?: string
  renew_price?: number
  currency?: string
  traffic_limit_gb?: number
  traffic_reset_day?: number
  traffic_mode?: string
  asset_notes?: string
  last_seen_at: number
  cpu_pct: number
  mem_pct: number
  disk_pct: number
  load1: number
  net_rx_bps: number
  net_tx_bps: number
  uptime_text: string
  virt_type?: string
  virt_product?: string
  country_code?: string
  country_name?: string
  sort_order?: number
  web_port?: number
  panel_url?: string
  traffic_used_bytes?: number
  traffic_limit_bytes?: number
  traffic_used_pct?: number
  traffic_cycle_start?: string
  traffic_cycle_end?: string
  days_to_expire?: number
  monthly_cost_cny?: number
}

interface AssetsSummary {
  total_nodes: number
  online_nodes: number
  total_monthly_cny: number
  total_annual_cny: number
  monthly_by_currency: Record<string, number>
  total_traffic_used: number
  total_traffic_limit: number
  total_traffic_pct: number
  expiring_count: number
  expired_count: number
  by_group: Record<string, number>
}

interface BatchExecRes {
  node_id: string
  node_name: string
  ok: boolean
  exit_code: number
  output: string
  duration_ms: number
}

interface BatchFileRes {
  node_id: string
  ok: boolean
  error?: string
}

function formatNodeVer(n: { agent_version?: string; agent_commit?: string }): string {
  const v = (n.agent_version || '').trim()
  const c = (n.agent_commit || '').trim().slice(0, 7)
  if (!v) return '-'
  if (!c || c === 'dev') return v
  return `${v} · ${c}`
}

function isNodeOutdated(
  n: { is_local: boolean; agent_version?: string; agent_commit?: string },
  master?: { agent_version?: string; agent_commit?: string },
): boolean {
  if (n.is_local || !master) return false
  const nv = (n.agent_version || '').trim()
  const mv = (master.agent_version || '').trim()
  if (!mv) return false
  if (!nv || nv !== mv) return true
  const nc = (n.agent_commit || '').trim().slice(0, 7)
  const mc = (master.agent_commit || '').trim().slice(0, 7)
  if (mc && mc !== 'dev' && nc && nc !== 'dev') {
    return nc !== mc
  }
  return false
}

export function NodesView({
  toast,
  role = 'admin',
  onOpenTerminal,
}: {
  toast: (m: string, err?: boolean) => void
  role?: 'admin' | 'viewer'
  onOpenTerminal?: () => void
}) {
  const { t } = useI18n()
  const isViewer = role === 'viewer'
  const [tab, setTab] = useHashTab<'wall' | 'resources' | 'analytics' | 'batch'>('wall', ['wall', 'resources', 'analytics', 'batch'])
  const [batchMode, setBatchMode] = useState<'cmd' | 'compose'>('cmd')
  const cached = getCached<NodeOverview[]>('/api/v1/nodes/overview', 'local')
  const [nodes, setNodes] = useState<NodeOverview[]>(() => cached || [])
  const [loaded, setLoaded] = useState(() => Boolean(cached))
  const [assetsSummary, setAssetsSummary] = useState<AssetsSummary | null>(null)
  const [groupFilter, setGroupFilter] = useState('__all__')
  const [tagFilter, setTagFilter] = useState('__all__')
  const [geoProvider, setGeoProvider] = useState('ipinfo')
  const [dragNodeId, setDragNodeId] = useState<string | null>(null)
  const [dragOverId, setDragOverId] = useState<string | null>(null)
  const reorderingRef = useRef(false)

  const [editNode, setEditNode] = useState<NodeOverview | null>(null)
  const [eName, setEName] = useState('')
  const [eIP, setEIP] = useState('')
  const [eRegion, setERegion] = useState('inherit')
  const [eTags, setETags] = useState('')
  const [eProvider, setEProvider] = useState('')
  const [eGroup, setEGroup] = useState('')
  const [eExpireDate, setEExpireDate] = useState('')
  const [eBillingCycle, setEBillingCycle] = useState('monthly')
  const [eRenewPrice, setERenewPrice] = useState('')
  const [eCurrency, setECurrency] = useState('CNY')
  const [eTrafficLimitGB, setETrafficLimitGB] = useState('')
  const [eTrafficResetDay, setETrafficResetDay] = useState('1')
  const [eTrafficMode, setETrafficMode] = useState('both')
  const [eAssetNotes, setEAssetNotes] = useState('')

  const [addModal, setAddModal] = useState(false)
  const [nName, setNName] = useState('')
  const [nIP, setNIP] = useState('')
  const [nEnableWebUI, setNEnableWebUI] = useState(true)
  const [installCmd, setInstallCmd] = useState('')
  const [delNode, setDelNode] = useState<NodeOverview | null>(null)

  const [sshModal, setSshModal] = useState(false)
  const [sshEnableWebUI, setSshEnableWebUI] = useState(true)
  const [sshHost, setSshHost] = useState('')
  const [sshPort, setSshPort] = useState('22')
  const [sshUser, setSshUser] = useState('root')
  const [sshAuthType, setSshAuthType] = useState<'password' | 'key' | 'both'>('password')
  const [sshPass, setSshPass] = useState('')
  const [sshKeys, setSshKeys] = useState<{ id: string; name: string; algorithm: string }[]>([])
  const [sshKeyId, setSshKeyId] = useState('')
  const [sshPrivKey, setSshPrivKey] = useState('')

  const [selectedIds, setSelectedIds] = useState<Record<string, boolean>>({ local: true })
  const [batchCmd, setBatchCmd] = useState('uname -a && uptime')
  const [snippets, setSnippets] = useState<{ id: string; name: string; category: string; content: string }[]>([])
  const [batchRunning, setBatchRunning] = useState(false)
  const [batchResults, setBatchResults] = useState<BatchExecRes[]>([])
  const [pushPath, setPushPath] = useState('/tmp/panel-script.sh')
  const [pushContent, setPushContent] = useState('#!/usr/bin/env bash\necho "hello from panel"\n')
  const [pushResults, setPushResults] = useState<BatchFileRes[]>([])
  const [rotateTarget, setRotateTarget] = useState<NodeOverview | null>(null)
  const [rotatedTokenRes, setRotatedTokenRes] = useState<{ name: string; token: string; install_cmd?: string } | null>(null)
  const [openMenuNodeId, setOpenMenuNodeId] = useState<string | null>(null)

  useEffect(() => {
    if (!openMenuNodeId) return
    const onDocClick = (e: MouseEvent) => {
      const target = e.target as HTMLElement | null
      if (!target?.closest('[data-node-menu]')) setOpenMenuNodeId(null)
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpenMenuNodeId(null)
    }
    document.addEventListener('mousedown', onDocClick)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('mousedown', onDocClick)
      document.removeEventListener('keydown', onKey)
    }
  }, [openMenuNodeId])

  const load = async (silent = false) => {
    if (silent && reorderingRef.current) return
    try {
      const list = await api<NodeOverview[]>('/api/v1/nodes/overview', { nodeId: 'local', silentError: silent })
      if (silent && reorderingRef.current) return
      setNodes(list || [])
      setLoaded(true)
      api<AssetsSummary>('/api/v1/nodes/assets/summary', { nodeId: 'local', silentError: true })
        .then((s) => setAssetsSummary(s))
        .catch(() => {})
    } catch {
      setLoaded(true)
    }
  }

  const reorderNodes = async (sourceId: string, targetId: string) => {
    if (isViewer || !sourceId || !targetId || sourceId === targetId) return
    const prevNodes = nodes
    const fromIdx = prevNodes.findIndex((x) => x.id === sourceId)
    const toIdx = prevNodes.findIndex((x) => x.id === targetId)
    if (fromIdx < 0 || toIdx < 0 || fromIdx === toIdx) return
    const nextNodes = prevNodes.slice()
    const [moved] = nextNodes.splice(fromIdx, 1)
    nextNodes.splice(toIdx, 0, moved)
    setNodes(nextNodes)
    reorderingRef.current = true
    try {
      await api('/api/v1/nodes/reorder', {
        method: 'PUT',
        nodeId: 'local',
        body: JSON.stringify({ ids: nextNodes.map((x) => x.id) }),
      })
      window.dispatchEvent(new CustomEvent('panel:nodes-updated', { detail: nextNodes }))
      toast(t('节点排序已保存', 'Node order saved'))
    } catch {
      setNodes(prevNodes)
    } finally {
      reorderingRef.current = false
    }
  }

  useEffect(() => {
    if (isViewer && tab === 'batch') {
      setTab('wall')
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isViewer, tab])

  useEffect(() => {
    load(false)
    if (!isViewer) {
      api<{ id: string; name: string; category: string; content: string }[]>('/api/v1/snippets', {
        nodeId: 'local',
        silentError: true,
      })
        .then((d) => setSnippets(d || []))
        .catch(() => {})
      api<Record<string, string>>('/api/v1/settings', { nodeId: 'local', silentError: true })
        .then((st) => {
          if (st?.geoip_provider) setGeoProvider(st.geoip_provider)
        })
        .catch(() => {})
    }
    const applyDraft = () => {
      const draft = sessionStorage.getItem('panel:batch-cmd-draft')
      if (draft) {
        sessionStorage.removeItem('panel:batch-cmd-draft')
        setBatchCmd(draft)
      }
    }
    applyDraft()
    const onUpdated = () => load(true)
    window.addEventListener('panel:nodes-updated', onUpdated)
    window.addEventListener('panel:batch-cmd-draft', applyDraft)
    return () => {
      window.removeEventListener('panel:nodes-updated', onUpdated)
      window.removeEventListener('panel:batch-cmd-draft', applyDraft)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useVisibilityInterval(() => load(true), 6000)

  const allTags = Array.from(new Set(nodes.flatMap((n) => n.tags || [])))
  const allGroups = Array.from(new Set(nodes.map((n) => (n.node_group || '').trim()).filter(Boolean)))
  const visibleNodes = nodes.filter(
    (n) =>
      (tagFilter === '__all__' || (n.tags || []).includes(tagFilter)) &&
      (groupFilter === '__all__' || (n.node_group || '').trim() === groupFilter),
  )

  const onlineCount = nodes.filter((n) => n.status === 'online').length
  const avgCpu = nodes.length > 0 ? nodes.reduce((s, n) => s + (n.cpu_pct || 0), 0) / nodes.length : 0
  const avgMem = nodes.length > 0 ? nodes.reduce((s, n) => s + (n.mem_pct || 0), 0) / nodes.length : 0

  const switchToNode = (n: NodeOverview) => {
    setActiveNodeId(n.id)
    window.dispatchEvent(new CustomEvent('panel:node-changed', { detail: n.id }))
    toast(t('已切换当前节点: {name}', 'Switched node: {name}', { name: n.name }))
  }

  const openEdit = (n: NodeOverview) => {
    setEditNode(n)
    setEName(n.name)
    setEIP(n.public_ip || '')
    setERegion(n.region_mode || 'inherit')
    setETags((n.tags || []).join(', '))
    setEProvider(n.provider || '')
    setEGroup(n.node_group || '')
    setEExpireDate(n.expire_at && n.expire_at > 0 ? new Date(n.expire_at * 1000).toISOString().slice(0, 10) : '')
    setEBillingCycle(n.billing_cycle || 'monthly')
    setERenewPrice(n.renew_price && n.renew_price > 0 ? String(n.renew_price) : '')
    setECurrency(n.currency || 'CNY')
    setETrafficLimitGB(n.traffic_limit_gb && n.traffic_limit_gb > 0 ? String(n.traffic_limit_gb) : '')
    setETrafficResetDay(String(n.traffic_reset_day || 1))
    setETrafficMode(n.traffic_mode || 'both')
    setEAssetNotes(n.asset_notes || '')
  }

  const saveEdit = async () => {
    if (!editNode) return
    const tags = eTags
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean)
    const expireAt = eExpireDate ? Math.floor(new Date(`${eExpireDate}T00:00:00Z`).getTime() / 1000) : 0
    await api(`/api/v1/nodes/${encodeURIComponent(editNode.id)}`, {
      method: 'PUT',
      nodeId: 'local',
      body: JSON.stringify({
        name: eName.trim(),
        public_ip: eIP.trim(),
        region_mode: eRegion,
        tags,
        provider: eProvider.trim(),
        node_group: eGroup.trim(),
        expire_at: Number.isFinite(expireAt) ? expireAt : 0,
        billing_cycle: eBillingCycle,
        renew_price: parseFloat(eRenewPrice) || 0,
        currency: eCurrency,
        traffic_limit_gb: parseFloat(eTrafficLimitGB) || 0,
        traffic_reset_day: Math.min(31, Math.max(1, parseInt(eTrafficResetDay, 10) || 1)),
        traffic_mode: eTrafficMode,
        asset_notes: eAssetNotes.trim(),
      }),
    })
    toast(t('节点配置已保存', 'Node updated'))
    setEditNode(null)
    load()
    const fresh = await api<NodeOverview[]>('/api/v1/nodes', { nodeId: 'local', silentError: true }).catch(() => null)
    if (fresh) window.dispatchEvent(new CustomEvent('panel:nodes-updated', { detail: fresh }))
  }

  const chosenIds = nodes.filter((n) => selectedIds[n.id]).map((n) => n.id)
  const masterNode = nodes.find((x) => x.is_local)
  const outdatedOnlineCount = nodes.filter((x) => !x.is_local && x.status === 'online' && isNodeOutdated(x, masterNode)).length

  return (
    <PageShell>
      <PageToolbar>
        <HeroTabs
          value={tab}
          onChange={(k) => setTab(k as typeof tab)}
          items={[
            { key: 'wall', label: t('状态墙', 'Status Wall') },
            { key: 'resources', label: t('跨节点资源', 'Resources') },
            { key: 'analytics', label: t('延迟与账单', 'Latency & Billing') },
            ...(!isViewer ? [{ key: 'batch', label: t('批量运维', 'Batch Ops') }] : []),
          ]}
        />
        <div className="flex flex-wrap items-center gap-2">
          {tab === 'wall' && !isViewer && (
            <HeroSelect
              size="sm"
              className="w-28"
              ariaLabel={t('IP 归属地解析源', 'GeoIP Provider')}
              value={geoProvider}
              onChange={async (v) => {
                setGeoProvider(v)
                await api('/api/v1/settings', {
                  method: 'PUT',
                  nodeId: 'local',
                  body: JSON.stringify({ geoip_provider: v }),
                })
                toast(v === 'none' ? t('已关闭节点 IP 国旗解析', 'GeoIP disabled') : t('已切换 IP 解析源为 {p}', 'GeoIP provider: {p}', { p: v }))
                load(true)
                if (v !== 'none') {
                  window.setTimeout(() => load(true), 1800)
                }
              }}
              options={[
                { value: 'none', label: t('无', 'None') },
                { value: 'ipinfo', label: 'ipinfo.io' },
                { value: 'ip-api', label: 'ip-api.com' },
                { value: 'geojs', label: 'geojs.io' },
              ]}
            />
          )}
          {tab === 'wall' && allGroups.length > 0 && (
            <HeroSelect
              size="sm"
              className="w-32"
              ariaLabel={t('分组筛选', 'Filter by group')}
              value={groupFilter}
              onChange={setGroupFilter}
              options={[
                { value: '__all__', label: t('全部分组', 'All Groups') },
                ...allGroups.map((g) => ({ value: g, label: g })),
              ]}
            />
          )}
          {tab === 'wall' && allTags.length > 0 && (
            <HeroSelect
              size="sm"
              className="w-32"
              ariaLabel={t('标签筛选', 'Filter by tag')}
              value={tagFilter}
              onChange={setTagFilter}
              options={[
                { value: '__all__', label: t('全部标签', 'All Tags') },
                ...allTags.map((tg) => ({ value: tg, label: `#${tg}` })),
              ]}
            />
          )}
          {tab === 'wall' && !isViewer && (
            <>
              {outdatedOnlineCount > 0 && (
                <Button
                  size="sm"
                  variant="outline"
                  onPress={async () => {
                    await api('/api/v1/nodes/upgrade-all', {
                      method: 'POST',
                      nodeId: 'local',
                      body: JSON.stringify({ only_outdated: true }),
                    })
                    toast(t('已下发 {n} 台落后节点升级任务', 'Upgrade started for {n} outdated node(s)', { n: outdatedOnlineCount }))
                  }}
                >
                  {t('升级落后 ({n})', 'Upgrade ({n})', { n: outdatedOnlineCount })}
                </Button>
              )}
              <Button
                size="sm"
                variant="outline"
                onPress={() => {
                  api<{ id: string; name: string; algorithm: string }[]>('/api/v1/ssh/keys', { silentError: true })
                    .then((ks) => {
                      setSshKeys(ks || [])
                      if (ks && ks.length > 0 && !sshKeyId) setSshKeyId(ks[0].id)
                    })
                    .catch(() => {})
                  setSshModal(true)
                }}
              >
                {t('SSH 部署', 'SSH Deploy')}
              </Button>
              <Button size="sm" variant="primary" onPress={() => { setInstallCmd(''); setAddModal(true) }}>
                {t('+ 接入节点', '+ Enroll Node')}
              </Button>
            </>
          )}
        </div>
      </PageToolbar>

      {tab === 'wall' && (!loaded ? <LoadingCard rows={5} /> : (
        <div className="flex-1 min-h-0 flex flex-col gap-3 overflow-y-auto">
          <div className="shrink-0 grid grid-cols-2 lg:grid-cols-4 gap-2.5">
            <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-3.5 shadow-xs flex flex-col justify-between gap-1">
              <div className="text-[11.5px] font-medium text-[var(--text-muted)]">{t('节点总数 / 在线', 'Total / Online')}</div>
              <div className="text-[20px] font-semibold mono leading-none">{onlineCount} / {nodes.length}</div>
              <div className="text-[11px] text-[var(--text-subtle)] mono">CPU {avgCpu.toFixed(0)}% · {t('内存', 'RAM')} {avgMem.toFixed(0)}%</div>
            </Card>
            <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-3.5 shadow-xs flex flex-col justify-between gap-1">
              <div className="text-[11.5px] font-medium text-[var(--text-muted)]">{t('折算月费', 'Est. Monthly Cost')}</div>
              <div className="text-[20px] font-semibold mono leading-none">¥{(assetsSummary?.total_monthly_cny ?? 0).toFixed(2)}</div>
              <div className="text-[11px] text-[var(--text-subtle)] mono truncate">
                {t('年费', 'Annual')} ¥{(assetsSummary?.total_annual_cny ?? 0).toFixed(0)}
                {assetsSummary && Object.keys(assetsSummary.monthly_by_currency || {}).length > 0 && (
                  <> · {Object.entries(assetsSummary.monthly_by_currency).map(([c, v]) => `${v}${c}`).join(' ')}</>
                )}
              </div>
            </Card>
            <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-3.5 shadow-xs flex flex-col justify-between gap-1">
              <div className="text-[11.5px] font-medium text-[var(--text-muted)]">{t('总流量使用', 'Total Traffic')}</div>
              <div className="text-[20px] font-semibold mono leading-none truncate">
                {fmtBytes(assetsSummary?.total_traffic_used || 0)}
                <span className="text-[11.5px] font-normal text-[var(--text-muted)]">
                  {' / '}{(assetsSummary?.total_traffic_limit || 0) > 0 ? fmtBytes(assetsSummary?.total_traffic_limit) : '∞'}
                </span>
              </div>
              {(assetsSummary?.total_traffic_limit || 0) > 0 ? (
                <HeroProgress value={Math.min(100, assetsSummary?.total_traffic_pct || 0)} ariaLabel="Total Traffic" />
              ) : (
                <div className="text-[11px] text-[var(--text-subtle)] mono">{t('未设总量上限', 'Unlimited quota')}</div>
              )}
            </Card>
            <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-3.5 shadow-xs flex flex-col justify-between gap-1">
              <div className="text-[11.5px] font-medium text-[var(--text-muted)]">{t('即将到期 / 已过期', 'Expiring / Expired')}</div>
              <div className={`text-[20px] font-semibold mono leading-none ${(assetsSummary?.expired_count || 0) > 0 ? 'text-red-500' : (assetsSummary?.expiring_count || 0) > 0 ? 'text-amber-500' : ''}`}>
                {assetsSummary?.expiring_count ?? 0} / {assetsSummary?.expired_count ?? 0}
              </div>
              <div className="text-[11px] text-[var(--text-subtle)] mono">{t('分组', 'Groups')} {allGroups.length} · {t('标签', 'Tags')} {allTags.length}</div>
            </Card>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 gap-3">
            {visibleNodes.map((n) => {
              const activeNodeId = getActiveNodeId()
              const isActive = n.id === activeNodeId || (n.is_local && (!activeNodeId || activeNodeId === 'local'))
              const virtLabel = formatVirtLabel(n.virt_type, t)
              const barTone = (pct: number) =>
                pct >= 90 ? 'bg-rose-500' : pct >= 75 ? 'bg-amber-500' : 'bg-[var(--accent-bg)]'
              const metrics = [
                { key: 'cpu', label: 'CPU', pct: Math.max(0, Math.min(100, n.cpu_pct || 0)) },
                { key: 'mem', label: t('内存', 'RAM'), pct: Math.max(0, Math.min(100, n.mem_pct || 0)) },
                { key: 'disk', label: t('磁盘', 'Disk'), pct: Math.max(0, Math.min(100, n.disk_pct || 0)) },
              ]
              const menuOpen = openMenuNodeId === n.id
              return (
              <div
                key={n.id}
                draggable={!isViewer}
                onDragStart={(e) => {
                  if (isViewer) return
                  const target = e.target as HTMLElement | null
                  if (target?.closest('button, a, input, select, textarea, [data-node-menu]')) {
                    e.preventDefault()
                    return
                  }
                  e.dataTransfer.effectAllowed = 'move'
                  e.dataTransfer.setData('text/plain', n.id)
                  setDragNodeId(n.id)
                }}
                onDragOver={(e) => {
                  if (isViewer || !dragNodeId || dragNodeId === n.id) return
                  e.preventDefault()
                  e.dataTransfer.dropEffect = 'move'
                  if (dragOverId !== n.id) setDragOverId(n.id)
                }}
                onDragLeave={(e) => {
                  if (!e.currentTarget.contains(e.relatedTarget as Node | null) && dragOverId === n.id) {
                    setDragOverId(null)
                  }
                }}
                onDrop={(e) => {
                  if (isViewer) return
                  e.preventDefault()
                  const srcId = dragNodeId || e.dataTransfer.getData('text/plain')
                  setDragNodeId(null)
                  setDragOverId(null)
                  void reorderNodes(srcId, n.id)
                }}
                onDragEnd={() => {
                  setDragNodeId(null)
                  setDragOverId(null)
                }}
                className={`h-full rounded-2xl transition-all duration-150 ${
                  dragNodeId === n.id ? 'opacity-50 scale-[0.98]' : ''
                } ${dragOverId === n.id && dragNodeId !== n.id ? 'ring-2 ring-[var(--text)]/60' : ''}`}
              >
              <Card
                className={`h-full bg-[var(--bg-elevated)] border rounded-2xl p-3.5 space-y-2.5 shadow-xs transition-colors hover:border-[var(--border-strong)] ${
                  dragOverId === n.id && dragNodeId !== n.id ? 'border-[var(--text)]' : 'border-[var(--border)]'
                }`}
              >
                <div className="flex items-start justify-between gap-1.5">
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-1.5 font-semibold text-[14px] leading-tight min-w-0">
                      {!isViewer && (
                        <span
                          title={t('拖拽排序', 'Drag to reorder')}
                          className="inline-flex items-center text-[var(--text-subtle)] hover:text-[var(--text)] shrink-0 cursor-grab active:cursor-grabbing"
                        >
                          <GripVertical className="w-3.5 h-3.5" />
                        </span>
                      )}
                      <NodeFlagIcon code={n.country_code} name={n.country_name} online={n.status === 'online'} />
                      <span className="truncate">{n.name}</span>
                      {n.is_local && (
                        <Chip size="sm" variant="soft" className="mono text-[9.5px] h-4 px-1.5 shrink-0">
                          {t('主控', 'MASTER')}
                        </Chip>
                      )}
                      {virtLabel && (
                        <Chip
                          size="sm"
                          variant="soft"
                          color={virtChipColor(n.virt_type)}
                          className="text-[9.5px] h-4 px-1.5 shrink-0"
                          title={n.virt_product || n.virt_type}
                        >
                          {virtLabel}
                        </Chip>
                      )}
                    </div>
                    <div className="mono text-[10.5px] text-[var(--text-muted)] mt-1 truncate">
                      {n.public_ip || '-'}{n.web_port ? `:${n.web_port}` : ''} · {n.arch || n.os} · {formatNodeVer(n)}
                    </div>
                  </div>
                  <div className="mono text-[10px] text-[var(--text-subtle)] shrink-0 pt-0.5">
                    {n.region_mode === 'cn' ? 'CN' : n.region_mode === 'global' ? 'GL' : 'AUTO'}
                  </div>
                </div>

                <div className="grid grid-cols-3 gap-1.5">
                  {metrics.map((m) => (
                    <div
                      key={m.key}
                      className="rounded-lg bg-[var(--surface-2)]/70 border border-[var(--border)] px-2 py-1.5"
                    >
                      <div className="flex items-center justify-between gap-1 text-[10px] leading-none mb-1.5">
                        <span className="text-[var(--text-muted)] truncate">{m.label}</span>
                        <span className="mono font-semibold text-[var(--text)] tabular-nums">{m.pct.toFixed(0)}%</span>
                      </div>
                      <div className="h-1 w-full rounded-full bg-[var(--border-strong)]/60 overflow-hidden">
                        <div
                          className={`h-full rounded-full transition-all duration-300 ${barTone(m.pct)}`}
                          style={{ width: `${m.pct}%` }}
                        />
                      </div>
                    </div>
                  ))}
                </div>

                <div className="space-y-1 text-[11px] mono text-[var(--text-muted)]">
                  <div className="flex items-center justify-between gap-2">
                    <span className="truncate">↓ {fmtBps(n.net_rx_bps)} · ↑ {fmtBps(n.net_tx_bps)}</span>
                    <span className="shrink-0">{t('负载', 'Load')} {n.load1.toFixed(2)}</span>
                  </div>
                  <div className="flex items-center justify-between gap-2">
                    <span className="truncate">
                      {t('月流量', 'Traffic')} {fmtBytes(n.traffic_used_bytes || 0)}
                      {(n.traffic_limit_bytes || 0) > 0 ? ` / ${fmtBytes(n.traffic_limit_bytes)}` : ' / ∞'}
                    </span>
                    <span className="shrink-0 text-[var(--text-subtle)]">{n.uptime_text || fmtTime(n.last_seen_at)}</span>
                  </div>
                  {(n.traffic_limit_bytes || 0) > 0 && (
                    <div className="h-[3px] w-full rounded-full bg-[var(--border-strong)]/60 overflow-hidden">
                      <div
                        className={`h-full rounded-full transition-all duration-300 ${barTone(Math.min(100, n.traffic_used_pct || 0))}`}
                        style={{ width: `${Math.min(100, n.traffic_used_pct || 0)}%` }}
                      />
                    </div>
                  )}
                </div>

                {(n.provider || n.node_group || n.days_to_expire !== undefined || (n.renew_price || 0) > 0 || (n.tags || []).length > 0) && (
                  <div className="flex flex-wrap gap-1">
                    {n.node_group && (
                      <Chip size="sm" variant="soft" className="text-[10px] h-4 px-1.5">{n.node_group}</Chip>
                    )}
                    {n.provider && (
                      <Chip size="sm" variant="soft" className="text-[10px] h-4 px-1.5">{n.provider}</Chip>
                    )}
                    {n.days_to_expire !== undefined && (
                      <Chip
                        size="sm"
                        variant="soft"
                        color={n.days_to_expire < 0 ? 'danger' : n.days_to_expire <= 7 ? 'warning' : 'default'}
                        className="mono text-[10px] h-4 px-1.5"
                      >
                        {n.days_to_expire < 0
                          ? t(`已过期 ${-n.days_to_expire}d`, `Expired ${-n.days_to_expire}d`)
                          : t(`剩余 ${n.days_to_expire}d`, `${n.days_to_expire}d left`)}
                      </Chip>
                    )}
                    {(n.renew_price || 0) > 0 && (
                      <Chip size="sm" variant="soft" className="mono text-[10px] h-4 px-1.5">
                        {n.renew_price} {n.currency || 'CNY'}/{n.billing_cycle || 'monthly'}
                      </Chip>
                    )}
                    {n.tags.map((tg) => (
                      <Chip key={tg} size="sm" variant="soft" className="mono text-[10px] h-4 px-1.5">
                        #{tg}
                      </Chip>
                    ))}
                  </div>
                )}

                <div className="mt-auto pt-2 border-t border-[var(--border)] flex items-center justify-between gap-1">
                  <div className="flex items-center gap-1 min-w-0">
                    <Button
                      size="sm"
                      variant={isActive ? 'secondary' : 'outline'}
                      isDisabled={isActive}
                      className="h-7 px-2 text-[11.5px] min-w-0"
                      onPress={() => switchToNode(n)}
                    >
                      {isActive ? t('当前', 'Active') : t('设为当前', 'Use')}
                    </Button>
                    {!isViewer && (
                      <Button
                        size="sm"
                        variant="outline"
                        className="h-7 px-2 text-[11.5px] min-w-0"
                        onPress={() => {
                          switchToNode(n)
                          onOpenTerminal?.()
                        }}
                      >
                        <Terminal className="w-3 h-3" />
                        <span>SSH</span>
                      </Button>
                    )}
                    {!n.is_local && n.panel_url && (
                      <Button
                        size="sm"
                        variant="outline"
                        className="h-7 px-2 text-[11.5px] min-w-0"
                        onPress={() => window.open(n.panel_url, '_blank', 'noopener,noreferrer')}
                        aria-label={t('打开面板', 'Open Panel')}
                      >
                        <ExternalLink className="w-3 h-3" />
                        <span className="hidden 2xl:inline">{t('面板', 'Panel')}</span>
                      </Button>
                    )}
                  </div>
                  {!isViewer && (
                    <div className="relative flex items-center gap-1 shrink-0" data-node-menu>
                      <Button size="sm" variant="outline" className="h-7 px-2 text-[11.5px] min-w-0" onPress={() => openEdit(n)}>
                        {t('编辑', 'Edit')}
                      </Button>
                      <Button
                        size="sm"
                        variant="outline"
                        isIconOnly
                        className="h-7 w-7 min-w-7"
                        aria-label={t('更多操作', 'More actions')}
                        onPress={() => setOpenMenuNodeId(menuOpen ? null : n.id)}
                      >
                        <MoreHorizontal className="w-3.5 h-3.5" />
                      </Button>
                      {menuOpen && (
                        <div className="absolute right-0 bottom-8 z-30 min-w-[128px] rounded-xl border border-[var(--border-strong)] bg-[var(--overlay)] shadow-lg p-1 flex flex-col gap-0.5">
                          <button
                            type="button"
                            className="w-full text-left px-2.5 py-1.5 rounded-lg text-[12px] hover:bg-[var(--surface-hover)] cursor-pointer transition-colors"
                            onClick={() => {
                              setOpenMenuNodeId(null)
                              sessionStorage.setItem('panel:front-origin-node', n.id)
                              navigateTo('network', 'multi_front')
                            }}
                          >
                            {t('前置反代', 'Fronting')}
                          </button>
                          {!n.is_local && (
                            <>
                              <button
                                type="button"
                                className="w-full text-left px-2.5 py-1.5 rounded-lg text-[12px] hover:bg-[var(--surface-hover)] cursor-pointer transition-colors"
                                onClick={() => {
                                  setOpenMenuNodeId(null)
                                  setRotateTarget(n)
                                }}
                              >
                                {t('轮换令牌', 'Rotate Token')}
                              </button>
                              <div className="my-0.5 border-t border-[var(--border)]" />
                              <button
                                type="button"
                                className="w-full text-left px-2.5 py-1.5 rounded-lg text-[12px] text-red-600 dark:text-red-400 hover:bg-[var(--danger-bg)] cursor-pointer transition-colors"
                                onClick={() => {
                                  setOpenMenuNodeId(null)
                                  setDelNode(n)
                                }}
                              >
                                {t('删除', 'Delete')}
                              </button>
                            </>
                          )}
                        </div>
                      )}
                    </div>
                  )}
                </div>
              </Card>
              </div>
              )
            })}
          </div>
        </div>
      ))}

      {tab === 'resources' && (
        <FleetView nodes={nodes} toast={toast} isViewer={isViewer} mode="resources" />
      )}

      {tab === 'analytics' && (
        <div className="flex-1 min-h-0 overflow-y-auto">
          <FleetView nodes={nodes} toast={toast} isViewer={isViewer} mode="analytics" />
        </div>
      )}

      {tab === 'batch' && !isViewer && (
        <div className="flex-1 min-h-0 flex flex-col gap-3">
          <div className="shrink-0">
            <HeroTabs
              variant="secondary"
              value={batchMode}
              onChange={(k) => setBatchMode(k as typeof batchMode)}
              items={[
                { key: 'cmd', label: t('批量指令 & 文件分发', 'Commands & Files') },
                { key: 'compose', label: t('批量下发 Compose', 'Batch Compose') },
              ]}
            />
          </div>
          {batchMode === 'compose' ? (
            <div className="flex-1 min-h-0 overflow-y-auto">
              <FleetView nodes={nodes} toast={toast} isViewer={isViewer} mode="deploy" />
            </div>
          ) : (
        <div className="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-3 gap-3">
          <ViewportCard
            className="min-h-[240px] lg:min-h-0"
            bodyClassName="p-3.5 space-y-2"
            header={
              <>
                <span className="font-semibold text-[12px]">{t('选择目标节点', 'Target Nodes')} ({chosenIds.length})</span>
                <div className="flex flex-wrap gap-1.5">
                  <Button
                    size="sm"
                    variant="outline"
                    onPress={() => {
                      const next: Record<string, boolean> = {}
                      nodes.filter((n) => n.status === 'online').forEach((n) => { next[n.id] = true })
                      setSelectedIds(next)
                    }}
                  >
                    {t('全选在线', 'All Online')}
                  </Button>
                  {allGroups.map((g) => (
                    <Button
                      key={g}
                      size="sm"
                      variant="outline"
                      onPress={() => {
                        const next = { ...selectedIds }
                        nodes.filter((n) => n.node_group === g).forEach((n) => { next[n.id] = true })
                        setSelectedIds(next)
                      }}
                    >
                      +{g}
                    </Button>
                  ))}
                  <Button size="sm" variant="outline" onPress={() => setSelectedIds({})}>
                    {t('清空', 'Clear')}
                  </Button>
                </div>
              </>
            }
          >
            {nodes.map((n) => (
              <div key={n.id} className="panel-surface p-2.5 flex items-center justify-between gap-2">
                <HeroCheckbox
                  checked={!!selectedIds[n.id]}
                  onChange={(chk) => setSelectedIds((p) => ({ ...p, [n.id]: chk }))}
                  label={
                    <span className="flex items-center gap-1.5 text-[12px]">
                      <StatusDot ok={n.status === 'online'} />
                      <span className="font-medium">{n.name}</span>
                    </span>
                  }
                />
                <span className="mono text-[10px] text-[var(--text-subtle)]">{n.public_ip}</span>
              </div>
            ))}
          </ViewportCard>

          <ViewportCard
            className="lg:col-span-2 min-h-[340px] lg:min-h-0"
            bodyClassName="p-4 space-y-4"
            header={<span className="font-semibold text-[12px]">{t('并发命令执行 & 文件下发', 'Concurrent Command & File Push')}</span>}
          >
            <div className="space-y-2">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <Label className="block text-[11px] text-[var(--text-muted)]">{t('批量执行 Shell 命令', 'Batch Shell Command')}</Label>
                <div className="flex items-center gap-1.5">
                  {snippets.length > 0 && (
                    <div className="w-48">
                      <HeroSelect
                        size="sm"
                        ariaLabel={t('从脚本库插入', 'Insert from Snippets')}
                        value=""
                        onChange={(id) => {
                          const found = snippets.find((s) => s.id === id)
                          if (found) setBatchCmd(found.content)
                        }}
                        options={[
                          { value: '', label: t('从脚本库插入...', 'Insert snippet...') },
                          ...snippets.map((s) => ({ value: s.id, label: `${s.name} (${s.category})` })),
                        ]}
                      />
                    </div>
                  )}
                  <Button size="sm" variant="outline" onPress={() => navigateTo('ssh', 'snippets')}>
                    {t('管理脚本库 →', 'Snippets →')}
                  </Button>
                </div>
              </div>
              <div className="flex gap-2">
                <Input
                  className="mono flex-1 h-8"
                  value={batchCmd}
                  onChange={(e) => setBatchCmd(e.target.value)}
                  placeholder="uptime && df -h /"
                />
                <Button
                  size="sm"
                  variant="primary"
                  isDisabled={batchRunning || chosenIds.length === 0 || !batchCmd.trim()}
                  onPress={async () => {
                    setBatchRunning(true)
                    try {
                      const res = await api<BatchExecRes[]>('/api/v1/nodes/batch-exec', {
                        method: 'POST',
                        nodeId: 'local',
                        confirm: true,
                        body: JSON.stringify({ node_ids: chosenIds, command: batchCmd, timeout_sec: 30 }),
                      })
                      setBatchResults(res || [])
                    } finally {
                      setBatchRunning(false)
                    }
                  }}
                >
                  {batchRunning ? t('执行中...', 'Running...') : t('并发执行', 'Run on Selected')}
                </Button>
              </div>
              {batchResults.length > 0 && (
                <div className="space-y-2 pt-1">
                  {batchResults.map((r) => (
                    <div key={r.node_id} className="panel-surface p-2.5 space-y-1.5">
                      <div className="flex items-center justify-between text-[11px] mono">
                        <span className="flex items-center gap-1.5 font-semibold">
                          <StatusDot ok={r.ok} warn={!r.ok} />
                          {r.node_name || r.node_id}
                        </span>
                        <span className="text-[var(--text-subtle)]">exit={r.exit_code} · {r.duration_ms}ms</span>
                      </div>
                      <pre className="term-log-box p-2 max-h-40 overflow-auto whitespace-pre-wrap text-[11px]">{r.output || '(empty)'}</pre>
                    </div>
                  ))}
                </div>
              )}
            </div>

            <div className="border-t border-[var(--border)] pt-3 space-y-2">
              <Label className="block text-[11px] text-[var(--text-muted)]">{t('批量文本 / 脚本下发', 'Push File / Script to Selected Nodes')}</Label>
              <div className="flex gap-2">
                <Input className="mono flex-1 h-8" value={pushPath} onChange={(e) => setPushPath(e.target.value)} placeholder="/opt/script.sh" />
                <Button
                  size="sm"
                  variant="outline"
                  isDisabled={chosenIds.length === 0 || !pushPath.trim()}
                  onPress={async () => {
                    const res = await api<BatchFileRes[]>('/api/v1/nodes/batch-file', {
                      method: 'POST',
                      nodeId: 'local',
                      confirm: true,
                      body: JSON.stringify({ node_ids: chosenIds, dest_path: pushPath.trim(), content: pushContent }),
                    })
                    setPushResults(res || [])
                    toast(t('批量分发完成', 'Batch file push completed'))
                  }}
                >
                  {t('下发文件', 'Push File')}
                </Button>
              </div>
              <TextArea
                aria-label="Push content"
                className="mono w-full min-h-[110px] text-[12px]"
                value={pushContent}
                onChange={(e) => setPushContent(e.target.value)}
              />
              {pushResults.length > 0 && (
                <div className="flex flex-wrap gap-2 text-[11px] mono">
                  {pushResults.map((r) => (
                    <Chip key={r.node_id} size="sm" variant="soft">
                      <StatusDot ok={r.ok} warn={!r.ok} /> {r.node_id}: {r.ok ? 'OK' : r.error}
                    </Chip>
                  ))}
                </div>
              )}
            </div>
          </ViewportCard>
        </div>
          )}
        </div>
      )}

      {editNode && (
        <Modal title={t('编辑节点 · {name}', 'Edit Node · {name}', { name: editNode.name })} onClose={() => setEditNode(null)} widthClass="max-w-md">
          <div className="space-y-3">
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('节点显示名称', 'Display Name')}</Label>
              <Input className="w-full h-8 mono" value={eName} onChange={(e) => setEName(e.target.value)} />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('公网入口 IP', 'Public IP')}</Label>
              <Input className="w-full h-8 mono" value={eIP} onChange={(e) => setEIP(e.target.value)} />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('节点镜像区域', 'Region Override')}</Label>
              <HeroSelect
                value={eRegion}
                onChange={setERegion}
                options={[
                  { value: 'inherit', label: t('继承全局设置 (inherit)', 'Inherit Global') },
                  { value: 'global', label: t('国际官方源 (global)', 'Global Direct') },
                  { value: 'cn', label: t('国内镜像加速 (cn)', 'China Mirrors') },
                ]}
              />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('标签 (逗号分隔)', 'Tags (comma separated)')}</Label>
              <Input className="w-full h-8 mono" placeholder="prod, hk, pt" value={eTags} onChange={(e) => setETags(e.target.value)} />
            </div>
            <div className="border-t border-[var(--border)] pt-2.5 space-y-2.5">
              <div className="text-[11px] font-medium text-[var(--text-muted)]">{t('VPS 资产信息（到期提醒 / 费用 / 流量配额）', 'VPS Asset Info (Expiry / Cost / Traffic)')}</div>
              <div className="grid grid-cols-2 gap-2">
                <div>
                  <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('商家', 'Provider')}</Label>
                  <Input className="w-full h-8" placeholder="BandwagonHost / Hetzner" value={eProvider} onChange={(e) => setEProvider(e.target.value)} />
                </div>
                <div>
                  <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('分组', 'Group')}</Label>
                  <Input className="w-full h-8" placeholder={t('香港 / 生产 / PT', 'e.g. HK / Prod / PT')} value={eGroup} onChange={(e) => setEGroup(e.target.value)} />
                </div>
              </div>
              <div className="grid grid-cols-2 gap-2">
                <div>
                  <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('到期日期', 'Expiry Date')}</Label>
                  <Input type="date" className="w-full h-8 mono" value={eExpireDate} onChange={(e) => setEExpireDate(e.target.value)} />
                </div>
                <div>
                  <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('计费周期', 'Billing Cycle')}</Label>
                  <HeroSelect
                    value={eBillingCycle}
                    onChange={setEBillingCycle}
                    options={[
                      { value: 'monthly', label: t('月付', 'Monthly') },
                      { value: 'quarterly', label: t('季付', 'Quarterly') },
                      { value: 'semiannual', label: t('半年付', 'Semi-Annual') },
                      { value: 'annual', label: t('年付', 'Annual') },
                      { value: 'onetime', label: t('一次性', 'One-time') },
                    ]}
                  />
                </div>
              </div>
              <div className="grid grid-cols-2 gap-2">
                <div>
                  <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('续费价格', 'Renew Price')}</Label>
                  <Input type="number" step="0.01" className="w-full h-8 mono" placeholder="0" value={eRenewPrice} onChange={(e) => setERenewPrice(e.target.value)} />
                </div>
                <div>
                  <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('币种', 'Currency')}</Label>
                  <HeroSelect
                    value={eCurrency}
                    onChange={setECurrency}
                    options={['CNY', 'USD', 'EUR', 'GBP', 'HKD', 'JPY'].map((c) => ({ value: c, label: c }))}
                  />
                </div>
              </div>
              <div className="grid grid-cols-3 gap-2">
                <div>
                  <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('流量配额 (GB)', 'Quota (GB)')}</Label>
                  <Input type="number" className="w-full h-8 mono" placeholder={t('留空或 0 为 ∞', '0 = ∞')} value={eTrafficLimitGB} onChange={(e) => setETrafficLimitGB(e.target.value)} />
                </div>
                <div>
                  <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('重置日', 'Reset Day')}</Label>
                  <Input type="number" min={1} max={31} className="w-full h-8 mono" value={eTrafficResetDay} onChange={(e) => setETrafficResetDay(e.target.value)} />
                </div>
                <div>
                  <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('计费方向', 'Mode')}</Label>
                  <HeroSelect
                    value={eTrafficMode}
                    onChange={setETrafficMode}
                    options={[
                      { value: 'both', label: t('双向', 'Both') },
                      { value: 'tx_only', label: t('仅出站', 'TX only') },
                      { value: 'max_dir', label: t('取大', 'Max dir') },
                    ]}
                  />
                </div>
              </div>
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('备注', 'Notes')}</Label>
                <Input className="w-full h-8" value={eAssetNotes} onChange={(e) => setEAssetNotes(e.target.value)} />
              </div>
            </div>
            <div className="flex justify-end gap-2 pt-2">
              <Button size="sm" variant="outline" onPress={() => setEditNode(null)}>{t('取消')}</Button>
              <Button size="sm" variant="primary" onPress={saveEdit}>{t('保存')}</Button>
            </div>
          </div>
        </Modal>
      )}

      {addModal && (
        <Modal title={t('接入远程节点 (panel-agent)', 'Enroll Remote Node (panel-agent)')} onClose={() => setAddModal(false)} widthClass="max-w-lg">
          <div className="space-y-3">
            <div className="panel-surface p-2.5 text-[11px] text-[var(--text-muted)] leading-relaxed">
              {t(
                '安装后节点将同时开启独立 Panel 面板（默认 :18888，HTTPS 自动跳转，默认同步主控 admin 密码与安全入口），既可在主控切换管理，也可通过 ip:18888 直接访问。',
                'Enrolling also starts a standalone Panel Web UI on the node (default :18888, HTTPS, synced with Master admin password & entrance).',
              )}
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('节点名称', 'Node Name')}</Label>
              <Input className="w-full h-8" placeholder="hk-node-01" value={nName} onChange={(e) => setNName(e.target.value)} />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('公网 IP', 'Public IP')}</Label>
              <Input className="w-full h-8 mono" placeholder="203.0.113.20" value={nIP} onChange={(e) => setNIP(e.target.value)} />
            </div>
            <HeroCheckbox
              checked={nEnableWebUI}
              onChange={setNEnableWebUI}
              label={
                <span className="text-[12px]">
                  {t('同时开启节点独立 WebUI (:18888)', 'Enable standalone Web UI (:18888)')}{' '}
                  <span className="text-[11px] text-[var(--text-subtle)]">
                    {t('关闭即纯受控轻量模式，不监听 18888', 'Off = lightweight agent-only mode')}
                  </span>
                </span>
              }
            />
            <Button
              size="sm"
              variant="primary"
              fullWidth
              onPress={async () => {
                const res = await api<{ install_cmd: string }>('/api/v1/nodes', {
                  method: 'POST',
                  nodeId: 'local',
                  body: JSON.stringify({ name: nName, public_ip: nIP, enable_webui: nEnableWebUI }),
                })
                setInstallCmd(res.install_cmd)
                load()
              }}
            >
              {t('生成一次性安装命令', 'Generate Install Command')}
            </Button>
            {installCmd && (
              <div className="panel-surface p-3 space-y-2">
                <div className="text-[11px] text-[var(--text-muted)]">{t('在目标 Linux 机器执行：', 'Run on target Linux host:')}</div>
                <pre className="term-log-box p-2 text-[11px] whitespace-pre-wrap break-all">{installCmd}</pre>
                <Button size="sm" variant="outline" onPress={async () => { await copyText(installCmd); toast(t('安装命令已复制', 'Command copied')) }}>
                  {t('复制命令', 'Copy Command')}
                </Button>
              </div>
            )}
          </div>
        </Modal>
      )}

      {sshModal && (
        <Modal title={t('SSH 一键部署节点 Agent', 'SSH Auto Deploy Agent')} onClose={() => setSshModal(false)} widthClass="max-w-md">
          <div className="space-y-3">
            <div className="panel-surface p-2.5 text-[11px] text-[var(--text-muted)] leading-relaxed">
              {t(
                '部署完成后目标节点将同步开放独立 Panel 面板（默认 :18888，同步主控 admin 密码与安全入口），并自动放行防火墙端口。',
                'After deployment the node also serves a standalone Panel Web UI on :18888 (synced with Master credentials & entrance).',
              )}
            </div>
            <Input className="mono w-full h-8" placeholder={t('目标公网 IP', 'Target Public IP')} value={sshHost} onChange={(e) => setSshHost(e.target.value)} />
            <div className="grid grid-cols-2 gap-2">
              <Input className="mono h-8" placeholder="22" value={sshPort} onChange={(e) => setSshPort(e.target.value)} />
              <Input className="mono h-8" placeholder="root" value={sshUser} onChange={(e) => setSshUser(e.target.value)} />
            </div>
            <HeroTabs
              variant="secondary"
              value={sshAuthType}
              onChange={(k) => setSshAuthType(k as 'password' | 'key' | 'both')}
              items={[
                { key: 'password', label: t('仅密码', 'Password') },
                { key: 'key', label: t('仅密钥', 'Key') },
                { key: 'both', label: t('密码 + 密钥', 'Both') },
              ]}
            />
            {(sshAuthType === 'key' || sshAuthType === 'both') && (
              <div className="space-y-2">
                {sshKeys.length > 0 && (
                  <HeroSelect
                    value={sshKeyId || '__raw__'}
                    onChange={(v) => setSshKeyId(v === '__raw__' ? '' : v)}
                    options={[
                      ...sshKeys.map((k) => ({ value: k.id, label: `${k.name} (${k.algorithm})` })),
                      { value: '__raw__', label: t('-- 手动粘贴私钥 --', '-- Paste Private Key --') },
                    ]}
                  />
                )}
                {(!sshKeyId || sshKeys.length === 0) && (
                  <TextArea
                    aria-label="Private Key"
                    spellCheck={false}
                    className="mono w-full min-h-[90px] text-[11px]"
                    placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
                    value={sshPrivKey}
                    onChange={(e) => setSshPrivKey(e.target.value)}
                  />
                )}
              </div>
            )}
            {(sshAuthType === 'password' || sshAuthType === 'both') && (
              <Input type="password" className="mono w-full h-8" placeholder={t('SSH 密码', 'SSH Password')} value={sshPass} onChange={(e) => setSshPass(e.target.value)} />
            )}
            <HeroCheckbox
              checked={sshEnableWebUI}
              onChange={setSshEnableWebUI}
              label={
                <span className="text-[12px]">
                  {t('同时开启节点独立 WebUI (:18888)', 'Enable standalone Web UI (:18888)')}{' '}
                  <span className="text-[11px] text-[var(--text-subtle)]">
                    {t('关闭即纯受控轻量模式', 'Off = agent-only mode')}
                  </span>
                </span>
              }
            />
            <Button
              size="sm"
              variant="primary"
              fullWidth
              onPress={async () => {
                await api('/api/v1/wg/deploy-ssh', {
                  method: 'POST',
                  nodeId: 'local',
                  body: JSON.stringify({
                    host: sshHost,
                    port: sshPort,
                    username: sshUser,
                    auth_type: sshAuthType,
                    password: sshPass,
                    ssh_key_id: sshKeyId,
                    private_key: sshKeyId ? '' : sshPrivKey,
                    enable_webui: sshEnableWebUI,
                  }),
                })
                toast(t('已发起远程 SSH 部署任务', 'Remote SSH deploy started'))
                setSshModal(false)
              }}
            >
              {t('立即连接并部署', 'Deploy Now')}
            </Button>
          </div>
        </Modal>
      )}

      <ConfirmDialog
        open={!!delNode}
        danger
        title={t('解绑并吊销节点', 'Unbind & Revoke Node')}
        message={t('确认删除节点「{name}」并吊销其接入令牌？', 'Confirm removing node "{name}" and revoking its token?', { name: delNode?.name || '' })}
        onCancel={() => setDelNode(null)}
        onConfirm={async () => {
          if (!delNode) return
          const removedId = delNode.id
          await api(`/api/v1/nodes/${removedId}`, { method: 'DELETE', confirm: true, nodeId: 'local' })
          toast(t('节点已解绑', 'Node unbound'))
          setDelNode(null)
          if (getActiveNodeId() === removedId) {
            setActiveNodeId('local')
            window.dispatchEvent(new CustomEvent('panel:node-changed', { detail: 'local' }))
          }
          load(true)
          const fresh = await api<NodeOverview[]>('/api/v1/nodes', { nodeId: 'local', silentError: true }).catch(() => null)
          if (fresh) window.dispatchEvent(new CustomEvent('panel:nodes-updated', { detail: fresh }))
        }}
      />
      <ConfirmDialog
        open={!!rotateTarget}
        danger
        title={t('轮换节点接入令牌', 'Rotate Node Token')}
        message={t('确认轮换节点 {name} 的接入令牌？旧令牌将立即失效，需使用新令牌重启远端 panel-agent。', 'Rotate token for {name}? Old token will be invalidated immediately.', { name: rotateTarget?.name || '' })}
        onCancel={() => setRotateTarget(null)}
        onConfirm={async () => {
          if (!rotateTarget) return
          const res = await api<{ enroll_token?: string; token?: string; install_cmd?: string }>(`/api/v1/nodes/${encodeURIComponent(rotateTarget.id)}/rotate-token`, {
            method: 'POST',
            nodeId: 'local',
            confirm: true,
          })
          setRotatedTokenRes({ name: rotateTarget.name, token: res.enroll_token || res.token || '', install_cmd: res.install_cmd })
          setRotateTarget(null)
          load(true)
        }}
      />

      {rotatedTokenRes && (
        <Modal title={t('新节点接入令牌 · {name}', 'New Node Token · {name}', { name: rotatedTokenRes.name })} onClose={() => setRotatedTokenRes(null)} widthClass="max-w-lg">
          <div className="space-y-3">
            <div className="panel-surface p-3 mono text-[12px] break-all">{rotatedTokenRes.token}</div>
            {rotatedTokenRes.install_cmd && (
              <pre className="term-log-box p-3 text-[11px] overflow-auto whitespace-pre-wrap break-all">{rotatedTokenRes.install_cmd}</pre>
            )}
            <div className="flex justify-end gap-2">
              <Button
                size="sm"
                variant="outline"
                onPress={async () => {
                  await copyText(rotatedTokenRes.install_cmd || rotatedTokenRes.token)
                  toast(t('已复制', 'Copied'))
                }}
              >
                {t('复制')}
              </Button>
              <Button size="sm" variant="primary" onPress={() => setRotatedTokenRes(null)}>{t('关闭')}</Button>
            </div>
          </div>
        </Modal>
      )}
    </PageShell>
  )
}
