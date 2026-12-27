import { Suspense, lazy, useEffect, useState } from 'react'
import { Button, Card, Chip, Input, Label } from '@heroui/react'
import { api, copyText, fmtBytes, getCached } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useUiMode } from '../lib/uiMode'
import { usePlugins } from '../lib/plugins'
import { useHashSubTab, useHashTab } from '../lib/nav'
import { SimpleNetworkCenter } from '../components/network/SimpleNetworkCenter'
import { ForwardRulesTab } from '../components/network/ForwardRulesTab'
import { NetworkModals } from '../components/network/NetworkModals'
import { WireGuardTab } from '../components/network/WireGuardTab'
import { MeshVpnTab } from '../components/network/MeshVpnTab'
import { ZeroTrustTab } from '../components/network/ZeroTrustTab'
import { FirewallTab } from '../components/network/FirewallTab'
import {
  InterfacesTab,
  NetworkOverview,
  RoutesTab,
  TrafficSummary,
  TrafficTab,
} from '../components/network/NetworkInspectTabs'

const ToolsView = lazy(() => import('./ToolsView').then((m) => ({ default: m.ToolsView })))
const CloudflareTab = lazy(() => import('../components/cloudflare/CloudflareTab').then((m) => ({ default: m.CloudflareTab })))
import {
  HeroCheckbox,
  HeroSelect,
  HeroSwitch,
  HeroTabs,
  LoadingCard,
  PageShell,
  PageToolbar,
  StatusDot,
  ViewportCard,
  useConfirmDialog,
} from '../components/UiPrimitives'
import { NodeSummary } from '../components/Shell'

interface WGConfig {
  interface: string
  cidr: string
  cidr_v6?: string
  listen_port: number
  hub_node_id: string
  mtu: number
  enabled: boolean
}

interface WGPeer {
  id: string
  peer_type: string
  node_id: string
  name: string
  overlay_ip: string
  public_key: string
  endpoint: string
  enabled: boolean
}

interface ForwardRule {
  id: string
  entry_node_id: string
  listen_port: number
  protocol: string
  target_node_id: string
  target_addr: string
  target_port: number
  auto_firewall: boolean
  enabled: boolean
  runtime_status?: string
  runtime_error?: string
  rx_bytes: number
  tx_bytes: number
  remark: string
}

interface ExposedPortInfo {
  port: number
  protocols: string[]
  bind_scope: string
  addrs: string[]
  process: string
  labels: string[]
  is_forward_listener: boolean
  is_panel_internal: boolean
}

interface FrontNodeItem {
  id: string
  name: string
  public_ip: string
  status: string
  is_local: boolean
  occupied_ports: number[]
}

interface ExposedPortsMatrix {
  target_node_id: string
  target_online: boolean
  exposed_ports: ExposedPortInfo[]
  front_nodes: FrontNodeItem[]
  checked_rules: ForwardRule[]
  nodes: NodeSummary[]
}

interface ProbeResultItem {
  rule_id: string
  entry_node_id: string
  address: string
  target_port: number
  reachable: boolean
  latency_ms: number
  error?: string
}

interface FirewallRule {
  id: string
  action: string
  proto: string
  port: string
  source: string
  proc: string
  note: string
}

interface ListeningPort {
  proto: string
  addr: string
  port: string
  proc: string
}

export function NetworkView({ toast, role = 'admin' }: { toast: (m: string, err?: boolean) => void; role?: 'admin' | 'viewer' }) {
  const isViewer = role === 'viewer'
  const { isSimple, setMode } = useUiMode()
  const { isEnabled: isPluginEnabled } = usePlugins()
  const { t } = useI18n()
  const { confirm, confirmDialog } = useConfirmDialog()
  const cachedWG = getCached<{ config: WGConfig; peers: WGPeer[] }>('/api/v1/wg/topology')
  const cachedFwd = getCached<ForwardRule[]>('/api/v1/forwards')
  const cachedFW = getCached<{ driver: string; enabled: boolean; rules: FirewallRule[]; pending_confirm: boolean }>('/api/v1/firewall/status')
  const cachedLP = getCached<ListeningPort[]>('/api/v1/firewall/listening-ports')
  const cachedNodes = getCached<NodeSummary[]>('/api/v1/nodes', 'local')

  const [rawTab, setTab] = useHashTab<'overview' | 'tunnels' | 'mesh' | 'firewall' | 'cloudflare' | 'tools' | 'forward' | 'wg' | 'zerotrust'>('overview', [
    'overview',
    'tunnels',
    'mesh',
    'firewall',
    'cloudflare',
    'tools',
    'forward',
    'wg',
    'zerotrust',
  ])
  const tab: 'overview' | 'tunnels' | 'mesh' | 'firewall' | 'cloudflare' =
    rawTab === 'tools' || rawTab === 'forward' || rawTab === 'zerotrust'
      ? 'tunnels'
      : rawTab === 'wg'
        ? 'mesh'
        : rawTab
  const [rawOvSub, setOvSubTab] = useHashSubTab<'traffic' | 'routes' | 'interfaces'>('traffic', ['traffic', 'routes', 'interfaces'])
  const ovSubTab: 'traffic' | 'routes' = rawOvSub === 'routes' ? 'routes' : 'traffic'
  const [rawTunnelSub, setTunnelSubTab] = useHashSubTab<'forward' | 'rules' | 'zerotrust' | 'tools' | 'multi_front'>('rules', ['forward', 'rules', 'zerotrust', 'tools', 'multi_front'])
  const tunnelView: 'rules' | 'multi_front' | 'zerotrust' | 'tools' =
    rawTab === 'zerotrust'
      ? 'zerotrust'
      : rawTab === 'tools'
        ? 'tools'
        : rawTunnelSub === 'multi_front'
          ? 'multi_front'
          : rawTunnelSub === 'zerotrust'
            ? 'zerotrust'
            : rawTunnelSub === 'tools'
              ? 'tools'
              : 'rules'
  const tunnelSub: 'forward' | 'zerotrust' | 'tools' =
    tunnelView === 'zerotrust' ? 'zerotrust' : tunnelView === 'tools' ? 'tools' : 'forward'
  const fwdSubTab: 'rules' | 'multi_front' = tunnelView === 'multi_front' ? 'multi_front' : 'rules'
  const [rawMeshSub, setMeshSubTab] = useHashSubTab<'wg' | 'overlay'>('wg', ['wg', 'overlay'])
  const meshSub: 'wg' | 'overlay' = rawMeshSub === 'overlay' ? 'overlay' : 'wg'
  const showZeroTrust = isPluginEnabled('zero_trust')
  const showToolsTunnels = isPluginEnabled('tools_tunnels')
  const [loaded, setLoaded] = useState(() => Boolean(cachedWG))
  const [netInfo, setNetInfo] = useState<NetworkOverview | null>(null)
  const [routesSubTab, setRoutesSubTab] = useState<'conns' | 'routes' | 'neighbors'>('conns')
  const [connProto, setConnProto] = useState('all')
  const [connState, setConnState] = useState('ALL')
  const [connQ, setConnQ] = useState('')
  const [netTables, setNetTables] = useState<{
    routes: { destination: string; gateway: string; dev: string; protocol: string; scope: string; metric: string }[]
    neighbors: { ip: string; dev: string; mac: string; state: string }[]
    connections: { proto: string; state: string; local_addr: string; remote_addr: string; pid: number; process: string }[]
  } | null>(null)
  const [traffic, setTraffic] = useState<TrafficSummary | null>(null)

  // Multi-node Fronting & Load-Balancing state
  const [frontMode, setFrontMode] = useState<'single_front' | 'multi_lb'>('single_front')
  const [originNodeId, setOriginNodeId] = useState<string>(() => {
    const jumped = typeof window !== 'undefined' ? sessionStorage.getItem('panel:front-origin-node') : null
    if (jumped) {
      sessionStorage.removeItem('panel:front-origin-node')
      return jumped
    }
    return 'local'
  })
  const [selectedFrontId, setSelectedFrontId] = useState('')
  const [matrix, setMatrix] = useState<ExposedPortsMatrix | null>(null)
  const [matrixLoading, setMatrixLoading] = useState(false)
  const [portChecks, setPortChecks] = useState<Record<number, { checked: boolean; listenPort: number; protocol: string }>>({})
  const [frontMultiChecked, setFrontMultiChecked] = useState<Record<string, boolean>>({})
  const [frontAutoFW, setFrontAutoFW] = useState(true)
  const [syncingFront, setSyncingFront] = useState(false)
  const [probeResults, setProbeResults] = useState<Record<string, ProbeResultItem>>({})
  const [probing, setProbing] = useState(false)
  const [dnsLBOpen, setDnsLBOpen] = useState(false)
  const [dnsAccounts, setDnsAccounts] = useState<{ id: string; name: string; provider: string }[]>([])
  const [dnsAccId, setDnsAccId] = useState('')
  const [dnsZones, setDnsZones] = useState<{ id: string; name: string }[]>([])
  const [dnsDomain, setDnsDomain] = useState('')
  const [dnsSub, setDnsSub] = useState('edge')
  const [dnsTTL, setDnsTTL] = useState('60')
  const [dnsProxied, setDnsProxied] = useState(false)

  const [wgCfg, setWgCfg] = useState<WGConfig | null>(() => cachedWG?.config ?? null)
  const [wgPeers, setWgPeers] = useState<WGPeer[]>(() => cachedWG?.peers || [])
  const [deploySSHModal, setDeploySSHModal] = useState(false)
  const [sshHost, setSshHost] = useState('')
  const [sshPort, setSshPort] = useState('22')
  const [sshUser, setSshUser] = useState('root')
  const [sshAuthType, setSshAuthType] = useState<'password' | 'key' | 'both'>('password')
  const [sshPass, setSshPass] = useState('')
  const [sshKeys, setSshKeys] = useState<{ id: string; name: string; algorithm: string }[]>([])
  const [sshKeyId, setSshKeyId] = useState('')
  const [sshPrivKey, setSshPrivKey] = useState('')
  const [clientName, setClientName] = useState('')
  const [clientModal, setClientModal] = useState(false)
  const [exportConf, setExportConf] = useState<{ conf: string; qr_matrix?: boolean[][] } | null>(null)

  const [nodes, setNodes] = useState<NodeSummary[]>(() => cachedNodes || [])
  const [forwards, setForwards] = useState<ForwardRule[]>(() => cachedFwd || [])
  const [fwRuleModal, setFwRuleModal] = useState(false)
  const [editingFwdId, setEditingFwdId] = useState<string | null>(null)
  const [fEntry, setFEntry] = useState('local')
  const [fPort, setFPort] = useState(15432)
  const [fProto, setFProto] = useState('TCP+UDP')
  const [fTargetNode, setFTargetNode] = useState('local')
  const [fTargetAddr, setFTargetAddr] = useState('127.0.0.1:5432')
  const [fAutoFW, setFAutoFW] = useState(true)
  const [fRemark, setFRemark] = useState('')

  const [fwDriver, setFwDriver] = useState(() => cachedFW?.driver || 'nftables')
  const [fwEnabled, setFwEnabled] = useState(() => cachedFW?.enabled ?? false)
  const [fwRules, setFwRules] = useState<FirewallRule[]>(() => cachedFW?.rules || [])
  const [fwPending, setFwPending] = useState(() => cachedFW?.pending_confirm ?? false)
  const [ports, setPorts] = useState<ListeningPort[]>(() => cachedLP || [])
  const [addRuleModal, setAddRuleModal] = useState(false)
  const [rAction, setRAction] = useState('ACCEPT')
  const [rProto, setRProto] = useState('TCP')
  const [rPort, setRPort] = useState('')
  const [rSource, setRSource] = useState('')
  const [rNote, setRNote] = useState('')
  const [delForward, setDelForward] = useState<ForwardRule | null>(null)
  const [delFwRule, setDelFwRule] = useState<FirewallRule | null>(null)

  const loadMatrix = async (targetId = originNodeId, preferFrontId = selectedFrontId) => {
    setMatrixLoading(true)
    try {
      const m = await api<ExposedPortsMatrix>(`/api/v1/forwards/exposed-ports?target_node_id=${encodeURIComponent(targetId)}`, {
        nodeId: 'local',
        silentError: true,
      })
      setMatrix(m)
      const fronts = m?.front_nodes || []
      let activeFront = preferFrontId
      if (!activeFront || !fronts.some((f) => f.id === activeFront)) {
        activeFront = fronts[0]?.id || ''
        setSelectedFrontId(activeFront)
      }
      setFrontMultiChecked((prev) => {
        if (Object.keys(prev).length > 0) return prev
        const init: Record<string, boolean> = {}
        fronts.forEach((f) => { init[f.id] = true })
        return init
      })

      // Hydrate checkboxes from existing rules
      const nextChecks: Record<number, { checked: boolean; listenPort: number; protocol: string }> = {}
      const ports = m?.exposed_ports || []
      for (const p of ports) {
        nextChecks[p.port] = {
          checked: false,
          listenPort: p.port,
          protocol: p.protocols.includes('UDP') && p.protocols.includes('TCP') ? 'TCP+UDP' : p.protocols[0] || 'TCP',
        }
      }
      const existingRules = m?.checked_rules || []
      if (activeFront && frontMode === 'single_front') {
        for (const rl of existingRules) {
          if (rl.entry_node_id === activeFront && rl.enabled) {
            const tp = rl.target_port || rl.listen_port
            nextChecks[tp] = {
              checked: true,
              listenPort: rl.listen_port,
              protocol: rl.protocol || 'TCP+UDP',
            }
          }
        }
      } else if (frontMode === 'multi_lb') {
        for (const rl of existingRules) {
          if (rl.enabled) {
            const tp = rl.target_port || rl.listen_port
            nextChecks[tp] = {
              checked: true,
              listenPort: rl.listen_port,
              protocol: rl.protocol || 'TCP+UDP',
            }
          }
        }
      }
      setPortChecks(nextChecks)
    } finally {
      setMatrixLoading(false)
    }
  }

  const loadNetTables = async (p = connProto, st = connState, qStr = connQ) => {
    const qs = new URLSearchParams()
    if (p && p !== 'all') qs.set('proto', p)
    if (st && st !== 'ALL') qs.set('state', st)
    if (qStr.trim()) qs.set('q', qStr.trim())
    const res = await api<typeof netTables>(`/api/v1/network/tables${qs.toString() ? `?${qs.toString()}` : ''}`, { silentError: true }).catch(() => null)
    if (res) setNetTables(res)
  }

  useEffect(() => {
    if (tab === 'tunnels' && tunnelSub === 'forward' && fwdSubTab === 'multi_front') {
      loadMatrix(originNodeId, selectedFrontId)
    }
    if (tab === 'overview' && ovSubTab === 'routes') {
      loadNetTables()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tab, tunnelSub, ovSubTab, fwdSubTab, originNodeId, selectedFrontId, frontMode])

  const load = async () => {
    try {
      const [wgRes, fwdRes, fwSt, lp, nList, niRes, trRes] = await Promise.all([
        api<{ config: WGConfig; peers: WGPeer[] }>('/api/v1/wg/topology'),
        api<ForwardRule[]>('/api/v1/forwards'),
        api<{ driver: string; enabled: boolean; rules: FirewallRule[]; pending_confirm: boolean }>('/api/v1/firewall/status'),
        api<ListeningPort[]>('/api/v1/firewall/listening-ports'),
        api<NodeSummary[]>('/api/v1/nodes', { nodeId: 'local' }),
        api<NetworkOverview>('/api/v1/network/interfaces', { silentError: true }).catch(() => null),
        api<TrafficSummary>('/api/v1/network/traffic', { silentError: true }).catch(() => null),
      ])
      setWgCfg(wgRes.config)
      setWgPeers(wgRes.peers || [])
      setForwards(fwdRes || [])
      setFwDriver(fwSt.driver)
      setFwEnabled(fwSt.enabled)
      setFwRules(fwSt.rules || [])
      setFwPending(fwSt.pending_confirm)
      setPorts(lp || [])
      setNodes(nList || [])
      if (niRes) setNetInfo(niRes)
      if (trRes) setTraffic(trRes)
      setLoaded(true)
    } catch (e) {
      setLoaded(true)
      toast(e instanceof Error ? e.message : String(e), true)
    }
  }

  useEffect(() => {
    load()
    const onTaskDone = () => load()
    const onNode = () => {
      load()
      setNetTables(null)
      if (tab === 'overview' && ovSubTab === 'routes') loadNetTables()
    }
    const onNodesUpdated = (ev: Event) => {
      const list = (ev as CustomEvent<NodeSummary[]>).detail
      if (Array.isArray(list)) setNodes(list)
    }
    window.addEventListener('panel:task-finished', onTaskDone)
    window.addEventListener('panel:node-changed', onNode)
    window.addEventListener('panel:nodes-updated', onNodesUpdated)
    return () => {
      window.removeEventListener('panel:task-finished', onTaskDone)
      window.removeEventListener('panel:node-changed', onNode)
      window.removeEventListener('panel:nodes-updated', onNodesUpdated)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  if (isSimple) {
    return (
      <SimpleNetworkCenter
        toast={toast}
        isViewer={isViewer}
        trafficUsedBytes={traffic?.counted_bytes}
        trafficLimitBytes={traffic?.limit_bytes}
        onSwitchGeek={() => setMode('geek')}
      />
    )
  }

  return (
    <PageShell>
      <PageToolbar>
        <HeroTabs
          value={tab}
          onChange={(k) => setTab(k as typeof tab)}
          items={[
            { key: 'overview', label: t('接口与流量', 'Interfaces & Traffic') },
            { key: 'tunnels', label: t('端口转发与隧道', 'Forwards & Tunnels') },
            { key: 'mesh', label: t('虚拟组网', 'Mesh & WG') },
            { key: 'firewall', label: t('防火墙', 'Firewall') },
            { key: 'cloudflare', label: 'Cloudflare' },
          ]}
        />

        <div className="flex flex-wrap items-center gap-2">
          {tab === 'tunnels' && tunnelSub === 'forward' && fwdSubTab === 'multi_front' && (
            <>
              <Button size="sm" variant="outline" onPress={() => loadMatrix(originNodeId, selectedFrontId)} isDisabled={matrixLoading}>
                {matrixLoading ? t('扫描中...', 'Scanning...') : t('刷新扫描端口', 'Rescan Ports')}
              </Button>
              {!isViewer && (
                <Button
                  size="sm"
                  variant="primary"
                  isDisabled={syncingFront || !matrix}
                  onPress={async () => {
                    const targetEntries =
                      frontMode === 'single_front'
                        ? (selectedFrontId ? [selectedFrontId] : [])
                        : (matrix?.front_nodes || []).filter((f) => frontMultiChecked[f.id]).map((f) => f.id)
                    if (targetEntries.length === 0) {
                      toast(t('请先选择至少一个前置节点', 'Select at least one front node'), true)
                      return
                    }
                    const selections = Object.entries(portChecks)
                      .filter(([, v]) => v.checked)
                      .map(([tp, v]) => ({
                        target_port: Number(tp),
                        listen_port: Number(v.listenPort) || Number(tp),
                        protocol: v.protocol || 'TCP+UDP',
                      }))
                    setSyncingFront(true)
                    try {
                      await api('/api/v1/forwards/sync-subscriptions', {
                        method: 'POST',
                        nodeId: 'local',
                        body: JSON.stringify({
                          target_node_id: originNodeId,
                          entry_node_ids: targetEntries,
                          auto_firewall: frontAutoFW,
                          replace_for_entries: true,
                          selections,
                        }),
                      })
                      toast(t('已同步下发至 {n} 个前置节点', 'Synced to {n} front node(s)', { n: targetEntries.length }))
                      await loadMatrix(originNodeId, selectedFrontId)
                      load()
                    } finally {
                      setSyncingFront(false)
                    }
                  }}
                >
                  {syncingFront
                    ? t('同步下发中...', 'Syncing...')
                    : frontMode === 'single_front'
                      ? t('保存勾选并同步到前置节点', 'Save & Sync Front Node')
                      : t('批量下发到全部所选前置节点', 'Sync All Selected Fronts')}
                </Button>
              )}
            </>
          )}
          {tab === 'overview' && ovSubTab === 'traffic' && !isViewer && (
            <Button
              size="sm"
              variant="outline"
              onPress={() => {
                confirm({
                  title: t('重置计费周期流量', 'Reset Traffic Counter'),
                  message: t('确认将本计费周期已统计流量清零？', 'Reset current billing cycle traffic counter to 0?'),
                  danger: true,
                  onConfirm: async () => {
                    const res = await api<TrafficSummary>('/api/v1/network/traffic/reset', { method: 'POST' })
                    setTraffic(res)
                    toast(t('当前计费周期流量已清零', 'Current billing cycle traffic reset'))
                  },
                })
              }}
            >
              {t('重置本周期计数', 'Reset Cycle')}
            </Button>
          )}
          {tab === 'overview' && ovSubTab === 'routes' && (
            <Button size="sm" variant="outline" onPress={() => loadNetTables()}>
              {t('刷新', 'Refresh')}
            </Button>
          )}

      {tab === 'mesh' && meshSub === 'wg' && !isViewer && (
            <>
              <Button
                size="sm"
                variant="outline"
                onPress={async () => {
                  await api('/api/v1/wg/reconcile', { method: 'POST' })
                  toast(t('wg0 拓扑已同步下发', 'wg0 topology reconciled'))
                  load()
                }}
              >
                {t('重配同步本机', 'Reconcile Local')}
              </Button>
              <Button
                size="sm"
                variant="outline"
                onPress={async () => {
                  await api('/api/v1/wg/sync', { method: 'POST', nodeId: 'local' })
                  toast(t('全节点 WireGuard 已下发同步', 'All WireGuard nodes synced'))
                  load()
                }}
              >
                {t('全网同步 wg0', 'Sync All Nodes')}
              </Button>
              <Button size="sm" variant="outline" onPress={() => setClientModal(true)}>
                {t('+ 管理员客户端', '+ Admin Client')}
              </Button>
              <Button
                size="sm"
                variant="primary"
                onPress={() => {
                  api<{ id: string; name: string; algorithm: string }[]>('/api/v1/ssh/keys', { silentError: true })
                    .then((ks) => {
                      setSshKeys(ks || [])
                      if (ks && ks.length > 0 && !sshKeyId) setSshKeyId(ks[0].id)
                    })
                    .catch(() => {})
                  setDeploySSHModal(true)
                }}
              >
                {t('+ SSH 一键部署节点组网', '+ SSH Deploy Peer')}
              </Button>
            </>
          )}
          {tab === 'tunnels' && tunnelSub === 'forward' && fwdSubTab === 'rules' && !isViewer && (
            <Button
              size="sm"
              variant="primary"
              onPress={() => {
                setEditingFwdId(null)
                setFEntry('local')
                setFPort(15432)
                setFProto('TCP+UDP')
                setFTargetNode('local')
                setFTargetAddr('127.0.0.1:5432')
                setFAutoFW(true)
                setFRemark('')
                setFwRuleModal(true)
              }}
            >
              {t('+ 新建任意节点转发', '+ New Port Forward')}
            </Button>
          )}
          {tab === 'firewall' && (
            isViewer ? (
              <Chip size="sm" variant="soft" className="mono gap-1.5">
                <StatusDot ok={fwEnabled} />
                <span>
                  {fwEnabled
                    ? t('防火墙已启用 ({drv})', 'Firewall On ({drv})', { drv: fwDriver })
                    : t('防火墙已关闭 (全放行)', 'Firewall Off (Allow All)')}
                </span>
              </Chip>
            ) : (
            <>
              <div className="h-8 px-2.5 rounded-lg border border-[var(--border)] bg-[var(--bg-elevated)] flex items-center">
                <HeroSwitch
                  checked={fwEnabled}
                  onChange={async (checked) => {
                    await api('/api/v1/firewall/toggle', { method: 'POST', body: JSON.stringify({ enabled: checked }) })
                    toast(
                      checked
                        ? t('防火墙已启用 (15 秒内请确认防失联)', 'Firewall enabled (confirm within 15s to keep)')
                        : t('防火墙已关闭 (全部端口放行)', 'Firewall disabled (all ports allowed)'),
                    )
                    load()
                  }}
                  label={
                    fwEnabled
                      ? t('防火墙已启用 ({drv})', 'Firewall On ({drv})', { drv: fwDriver })
                      : t('防火墙已关闭 (全放行)', 'Firewall Off (Allow All)')
                  }
                />
              </div>
              <Button size="sm" variant="primary" onPress={() => setAddRuleModal(true)}>
                {t('+ 放行 / 封禁规则', '+ Add Rule')}
              </Button>
            </>
            )
          )}
        </div>
      </PageToolbar>

      {!loaded && tab !== 'cloudflare' && !(tab === 'tunnels' && tunnelSub === 'tools') ? (
        <LoadingCard rows={6} />
      ) : (
      <>
      {tab === 'tunnels' && (
        <div className="shrink-0 mb-1 flex flex-wrap items-center justify-between gap-2">
          <HeroTabs
            variant="secondary"
            value={tunnelView}
            onChange={(k) => setTunnelSubTab(k as typeof tunnelView)}
            items={[
              { key: 'rules', label: t('转发规则', 'Rules') },
              { key: 'multi_front', label: t('多点前置', 'Multi-Front') },
              ...(showZeroTrust ? [{ key: 'zerotrust', label: t('零信任网关', 'Zero Trust') }] : []),
              ...(showToolsTunnels ? [{ key: 'tools', label: t('穿透与诊断工具', 'Tunnels & Diag') }] : []),
            ]}
          />
        </div>
      )}

      {tab === 'tunnels' && tunnelSub === 'tools' && (
        <Suspense fallback={<LoadingCard rows={6} />}>
          <ToolsView toast={toast} role={role} embedded />
        </Suspense>
      )}

      {tab === 'tunnels' && tunnelSub === 'zerotrust' && showZeroTrust && (
        <div className="flex-1 min-h-0 overflow-y-auto">
          <ZeroTrustTab toast={toast} isViewer={isViewer} />
        </div>
      )}

      {tab === 'overview' && (
        <div className="flex-1 min-h-0 flex flex-col gap-3 overflow-y-auto">
          <div className="shrink-0">
            <HeroTabs
              variant="secondary"
              value={ovSubTab}
              onChange={(k) => setOvSubTab(k as typeof ovSubTab)}
              items={[
                { key: 'traffic', label: t('月流量与网卡', 'Traffic & NICs') },
                { key: 'routes', label: t('路由与连接', 'Routes & Conns') },
              ]}
            />
          </div>
          {ovSubTab === 'traffic' ? (
            <div className="space-y-3">
              {traffic && (
                <TrafficTab
                  traffic={traffic}
                  setTraffic={setTraffic}
                  isViewer={isViewer}
                  toast={toast}
                  onReload={load}
                />
              )}
              <InterfacesTab netInfo={netInfo} />
            </div>
          ) : (
            <RoutesTab
              routesSubTab={routesSubTab}
              setRoutesSubTab={setRoutesSubTab}
              connProto={connProto}
              setConnProto={setConnProto}
              connState={connState}
              setConnState={setConnState}
              connQ={connQ}
              setConnQ={setConnQ}
              netTables={netTables}
              loadNetTables={loadNetTables}
            />
          )}
        </div>
      )}

      {tab === 'tunnels' && tunnelSub === 'forward' && fwdSubTab === 'multi_front' && (() => {
        const fronts = matrix?.front_nodes || []
        const activeFrontObj = fronts.find((f) => f.id === selectedFrontId) || null
        const occupiedSet = new Set<number>(
          frontMode === 'single_front'
            ? (activeFrontObj?.occupied_ports || [])
            : fronts.filter((f) => frontMultiChecked[f.id]).flatMap((f) => f.occupied_ports || []),
        )
        const ruleMapByPort = new Map<number, ForwardRule[]>()
        for (const rl of matrix?.checked_rules || []) {
          const tp = rl.target_port || rl.listen_port
          const arr = ruleMapByPort.get(tp) || []
          arr.push(rl)
          ruleMapByPort.set(tp, arr)
        }
        const nodeMap = new Map<string, NodeSummary>((matrix?.nodes || nodes).map((n) => [n.id, n]))
        const exposed = (matrix?.exposed_ports || []).filter((p) => !p.is_forward_listener)

        return (
          <div className="flex-1 min-h-0 flex flex-col gap-3">
            <Card className="shrink-0 bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-3.5 space-y-3 shadow-xs">
              <div className="flex flex-wrap items-center justify-between gap-2.5">
                <div className="w-64 max-w-full">
                  <HeroSelect
                    size="sm"
                    value={frontMode}
                    onChange={(v) => setFrontMode(v as 'single_front' | 'multi_lb')}
                    options={[
                      { value: 'single_front', label: t('单前置勾选 (B/C 选 A 端口)', 'Per-Front Checkboxes') },
                      { value: 'multi_lb', label: t('多前置负载均衡 (A 前置 B+C)', 'Multi-Front Load Balance') },
                    ]}
                  />
                </div>
                {!isViewer && (
                  <HeroCheckbox
                    checked={frontAutoFW}
                    onChange={setFrontAutoFW}
                    label={t('自动放行前置入口防火墙端口', 'Auto-allow firewall on fronts')}
                  />
                )}
              </div>

              <div className="grid grid-cols-1 md:grid-cols-2 gap-3 items-end">
                <div>
                  <Label className="block text-[11px] text-[var(--text-muted)] mb-1">
                    {t('后端源站节点 (A)', 'Origin Node (A)')}
                  </Label>
                  <HeroSelect
                    value={originNodeId}
                    onChange={(v) => setOriginNodeId(v)}
                    options={(matrix?.nodes || nodes).map((n) => ({
                      value: n.id,
                      label: `${n.status === 'online' ? '●' : '○'} ${n.name} (${n.public_ip || n.id})`,
                    }))}
                  />
                </div>

                {frontMode === 'single_front' ? (
                  <div>
                    <Label className="block text-[11px] text-[var(--text-muted)] mb-1">
                      {t('当前配置的前置入口节点 (B / C)', 'Front Entry Node (B / C)')}
                    </Label>
                    {fronts.length > 0 ? (
                      <HeroSelect
                        value={selectedFrontId}
                        onChange={setSelectedFrontId}
                        options={fronts.map((f) => ({
                          value: f.id,
                          label: `${f.status === 'online' ? '●' : '○'} ${f.name} (${f.public_ip || f.id})`,
                        }))}
                      />
                    ) : (
                      <div className="panel-surface px-3 py-1.5 text-[11px] text-[var(--text-muted)]">
                        {t('暂无其他节点可作为前置入口，请先在「节点」接入节点 B / C。', 'Enroll nodes B / C in Nodes first.')}
                      </div>
                    )}
                  </div>
                ) : (
                  <div>
                    <Label className="block text-[11px] text-[var(--text-muted)] mb-1">
                      {t('勾选参与负载均衡的前置节点 (可多选 B, C...)', 'Select Front Nodes (B, C...)')}
                    </Label>
                    <div className="flex flex-wrap gap-2 panel-surface p-2">
                      {fronts.length === 0 && (
                        <span className="text-[11px] text-[var(--text-muted)]">
                          {t('暂无前置节点，请先在「节点」接入', 'No remote nodes available')}
                        </span>
                      )}
                      {fronts.map((f) => (
                        <HeroCheckbox
                          key={f.id}
                          checked={!!frontMultiChecked[f.id]}
                          onChange={(chk) => setFrontMultiChecked((prev) => ({ ...prev, [f.id]: chk }))}
                          label={
                            <span className="mono text-[11px] flex items-center gap-1">
                              <StatusDot ok={f.status === 'online'} />
                              <span>{f.name}</span>
                            </span>
                          }
                        />
                      ))}
                    </div>
                  </div>
                )}
              </div>
            </Card>

            <div className="flex-1 min-h-0 grid grid-cols-1 xl:grid-cols-3 gap-3">
              <ViewportCard
                className="xl:col-span-2 min-h-[260px] xl:min-h-0"
                header={
                  <>
                    <span className="font-semibold text-[12px]">
                      {t('源站暴露端口自助勾选清单', 'Origin Exposed Ports Checkboxes')} ({exposed.length})
                    </span>
                    <span className="mono text-[11px] text-[var(--text-muted)]">
                      {matrix?.target_online ? t('● 源站实时扫描已连接', '● Live port scan ready') : t('○ 源站离线', '○ Origin offline')}
                    </span>
                  </>
                }
              >
                <div className="table-wrap">
                  <table className="panel-table">
                    <thead>
                      <tr>
                        <th className="w-12">{t('启用', 'On')}</th>
                        <th>{t('源站端口', 'Origin Port')}</th>
                        <th>{t('服务 / 进程', 'Service / Process')}</th>
                        <th>{t('监听范围', 'Scope')}</th>
                        <th>{t('前置映射端口', 'Front Port')}</th>
                        <th>{t('协议', 'Proto')}</th>
                        <th>{t('前置状态', 'Status')}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {exposed.length === 0 && (
                        <tr>
                          <td colSpan={7} className="text-center text-[var(--text-subtle)] py-12">
                            {t('未探测到源站暴露端口，请检查源站是否在线并点击「刷新扫描端口」', 'No exposed ports found on origin node')}
                          </td>
                        </tr>
                      )}
                      {exposed.map((p) => {
                        const chk = portChecks[p.port] || {
                          checked: false,
                          listenPort: p.port,
                          protocol: p.protocols.includes('UDP') && p.protocols.includes('TCP') ? 'TCP+UDP' : p.protocols[0] || 'TCP',
                        }
                        const conflict = occupiedSet.has(chk.listenPort)
                        const activeForPort = (ruleMapByPort.get(p.port) || []).filter((r) =>
                          frontMode === 'single_front' ? r.entry_node_id === selectedFrontId : true,
                        )
                        return (
                          <tr key={p.port}>
                            <td>
                              <HeroCheckbox
                                checked={chk.checked}
                                onChange={(c) => {
                                  if (isViewer) return
                                  setPortChecks((prev) => ({
                                    ...prev,
                                    [p.port]: { ...chk, checked: c },
                                  }))
                                }}
                              />
                            </td>
                            <td className="mono font-semibold">:{p.port}</td>
                            <td className="text-[11px]">
                              <div className="font-medium mono">{(p.labels && p.labels.join(' · ')) || p.process || '-'}</div>
                              {p.is_panel_internal && (
                                <span className="text-[10px] text-[var(--text-subtle)]">{t('面板端口', 'Panel Port')}</span>
                              )}
                            </td>
                            <td className="mono text-[11px]">
                              <Chip size="sm" variant="soft" className="mono text-[10px]">
                                {p.bind_scope === 'loopback'
                                  ? t('127.0.0.1 (wg0桥接)', '127.0.0.1 (wg0 bridge)')
                                  : p.bind_scope === 'private'
                                    ? t('内网', 'Private')
                                    : t('公网', 'Public')}
                              </Chip>
                            </td>
                            <td>
                              <div className="flex items-center gap-1.5">
                                <Input
                                  type="number"
                                  disabled={isViewer}
                                  className="mono h-7 w-24"
                                  value={String(chk.listenPort)}
                                  onChange={(e) =>
                                    setPortChecks((prev) => ({
                                      ...prev,
                                      [p.port]: { ...chk, listenPort: Number(e.target.value) || p.port },
                                    }))
                                  }
                                />
                                {conflict && (
                                  <span className="mono text-[10px] text-amber-600 whitespace-nowrap" title={t('前置本机原生服务已占用该端口，建议改用其他映射端口如 22022', 'Port already occupied on front node')}>
                                    [!] {t('冲突', 'Busy')}
                                  </span>
                                )}
                              </div>
                            </td>
                            <td>
                              {isViewer ? (
                                <span className="mono text-[11px]">{chk.protocol}</span>
                              ) : (
                                <HeroSelect
                                  size="sm"
                                  className="w-28"
                                  value={chk.protocol}
                                  onChange={(v) =>
                                    setPortChecks((prev) => ({
                                      ...prev,
                                      [p.port]: { ...chk, protocol: v },
                                    }))
                                  }
                                  options={[
                                    { value: 'TCP', label: 'TCP' },
                                    { value: 'UDP', label: 'UDP' },
                                    { value: 'TCP+UDP', label: 'TCP+UDP' },
                                  ]}
                                />
                              )}
                            </td>
                            <td className="mono text-[11px]">
                              {activeForPort.length === 0 ? (
                                <span className="text-[var(--text-subtle)]">-</span>
                              ) : (
                                activeForPort.map((rl) => (
                                  <div key={rl.id} className="flex items-center gap-1">
                                    <StatusDot
                                      ok={rl.runtime_status === 'active'}
                                      warn={rl.runtime_status === 'error' || rl.runtime_status === 'pending_sync'}
                                    />
                                    <span>
                                      {nodeMap.get(rl.entry_node_id)?.name || rl.entry_node_id}:
                                      {rl.runtime_status || 'active'}
                                    </span>
                                  </div>
                                ))
                              )}
                            </td>
                          </tr>
                        )
                      })}
                    </tbody>
                  </table>
                </div>
              </ViewportCard>

              <ViewportCard
                className="min-h-[260px] xl:min-h-0"
                bodyClassName="p-3.5 space-y-3"
                header={
                  <div className="flex flex-wrap items-center justify-between gap-2 w-full">
                    <span className="font-semibold text-[12px]">{t('前置多入口负载均衡矩阵', 'Front LB Endpoints')}</span>
                    {!isViewer && (
                      <div className="flex gap-1.5">
                        <Button
                          size="sm"
                          variant="outline"
                          isDisabled={probing || (matrix?.checked_rules || []).length === 0}
                          onPress={async () => {
                            setProbing(true)
                            try {
                              const res = await api<ProbeResultItem[]>('/api/v1/forwards/probe', {
                                method: 'POST',
                                nodeId: 'local',
                                body: JSON.stringify({ target_node_id: originNodeId }),
                              })
                              const mp: Record<string, ProbeResultItem> = {}
                              ;(res || []).forEach((it) => { mp[it.rule_id] = it })
                              setProbeResults(mp)
                            } finally {
                              setProbing(false)
                            }
                          }}
                        >
                          {probing ? t('测活中...', 'Probing...') : t('一键测活', 'Probe All')}
                        </Button>
                        <Button
                          size="sm"
                          variant="outline"
                          onPress={async () => {
                            const accs = await api<{ id: string; name: string; provider: string }[]>('/api/v1/dns/accounts', {
                              nodeId: 'local',
                              silentError: true,
                            }).catch(() => [])
                            setDnsAccounts(accs || [])
                            if (accs && accs.length > 0 && !dnsAccId) {
                              setDnsAccId(accs[0].id)
                              const zs = await api<{ id: string; name: string }[]>(`/api/v1/dns/accounts/${accs[0].id}/zones`, {
                                nodeId: 'local',
                                silentError: true,
                              }).catch(() => [])
                              setDnsZones(zs || [])
                              if (zs && zs.length > 0) setDnsDomain(zs[0].name)
                            }
                            setDnsLBOpen(true)
                          }}
                        >
                          {t('DNS 轮询', 'DNS LB')}
                        </Button>
                      </div>
                    )}
                  </div>
                }
              >
                {Array.from(ruleMapByPort.entries()).length === 0 ? (
                  <div className="text-center text-[var(--text-subtle)] py-12 text-[12px] mono">
                    {t('在左侧勾选端口并保存后，将在此汇聚 B / C 等多入口访问地址', 'Check ports and save to view multi-front endpoints')}
                  </div>
                ) : (
                  Array.from(ruleMapByPort.entries())
                    .sort((a, b) => a[0] - b[0])
                    .map(([tPort, rls]) => {
                      const endpoints = rls.map((rl) => {
                        const nd = nodeMap.get(rl.entry_node_id)
                        return `${nd?.public_ip || rl.entry_node_id}:${rl.listen_port}`
                      })
                      return (
                        <div key={tPort} className="panel-surface p-2.5 space-y-2">
                          <div className="flex items-center justify-between gap-2">
                            <span className="mono font-semibold text-[12px]">
                              {t('源站', 'Origin')} :{tPort} ({rls.length} {t('个入口', 'fronts')})
                            </span>
                            <Button
                              size="sm"
                              variant="outline"
                              onPress={async () => {
                                await copyText(endpoints.join(','))
                                toast(t('已复制多节点入口列表', 'Copied multi-front endpoints'))
                              }}
                            >
                              {t('复制多入口', 'Copy All')}
                            </Button>
                          </div>
                          <div className="space-y-1">
                            {rls.map((rl) => {
                              const nd = nodeMap.get(rl.entry_node_id)
                              const pr = probeResults[rl.id]
                              return (
                                <div key={rl.id} className="flex items-center justify-between gap-2 text-[11px] mono border-t border-[var(--border)]/60 pt-1">
                                  <span className="flex items-center gap-1.5 truncate">
                                    <StatusDot
                                      ok={pr ? pr.reachable : rl.runtime_status === 'active'}
                                      warn={pr ? !pr.reachable : rl.runtime_status === 'error'}
                                    />
                                    <span className="truncate">
                                      {nd?.name || rl.entry_node_id} ({nd?.public_ip || '-'}:{rl.listen_port})
                                    </span>
                                  </span>
                                  <span className="text-[var(--text-muted)] shrink-0">
                                    {pr
                                      ? pr.reachable
                                        ? `${pr.latency_ms}ms`
                                        : 'ERR'
                                      : `${fmtBytes(rl.rx_bytes + rl.tx_bytes)}`}
                                  </span>
                                </div>
                              )
                            })}
                          </div>
                        </div>
                      )
                    })
                )}
              </ViewportCard>
            </div>
          </div>
        )
      })()}

      {tab === 'cloudflare' && (
        <Suspense fallback={<LoadingCard rows={4} />}>
          <CloudflareTab toast={toast} isViewer={isViewer} />
        </Suspense>
      )}

      {tab === 'mesh' && (
        <div className="flex-1 min-h-0 flex flex-col gap-3 overflow-y-auto">
          <div className="shrink-0">
            <HeroTabs
              variant="secondary"
              value={meshSub}
              onChange={(k) => setMeshSubTab(k as typeof meshSub)}
              items={[
                { key: 'wg', label: 'WireGuard (wg0)' },
                { key: 'overlay', label: t('异地组网 (Tailscale / EasyTier)', 'Overlay Mesh') },
              ]}
            />
          </div>
          {meshSub === 'overlay' ? (
            <MeshVpnTab toast={toast} isViewer={isViewer} />
          ) : (
            <WireGuardTab
              wgCfg={wgCfg}
              wgPeers={wgPeers}
              isViewer={isViewer}
              onExportConf={setExportConf}
              onReload={load}
              toast={toast}
              confirm={confirm}
            />
          )}
        </div>
      )}

      {/* Forwards Tab */}
      {tab === 'tunnels' && tunnelSub === 'forward' && fwdSubTab === 'rules' && (
        <ForwardRulesTab
          forwards={forwards}
          isViewer={isViewer}
          onEdit={(f) => {
            setEditingFwdId(f.id)
            setFEntry(f.entry_node_id)
            setFPort(f.listen_port)
            setFProto(f.protocol)
            setFTargetNode(f.target_node_id || 'local')
            setFTargetAddr(f.target_addr)
            setFAutoFW(f.auto_firewall)
            setFRemark(f.remark || '')
            setFwRuleModal(true)
          }}
          onDelete={(f) => setDelForward(f)}
          onReload={load}
          toast={toast}
        />
      )}

      {/* Firewall Tab */}
      {tab === 'firewall' && (
        <FirewallTab
          isViewer={isViewer}
          fwPending={fwPending}
          fwRules={fwRules}
          ports={ports}
          onDeleteRule={(r) => setDelFwRule(r as FirewallRule)}
          onReload={load}
          confirm={confirm}
          toast={toast}
        />
      )}

      </>
      )}

      <NetworkModals
        toast={toast}
        onReload={load}
        nodes={nodes}
        deploySSHModal={deploySSHModal}
        setDeploySSHModal={setDeploySSHModal}
        sshHost={sshHost}
        setSshHost={setSshHost}
        sshPort={sshPort}
        setSshPort={setSshPort}
        sshUser={sshUser}
        setSshUser={setSshUser}
        sshAuthType={sshAuthType}
        setSshAuthType={setSshAuthType}
        sshPass={sshPass}
        setSshPass={setSshPass}
        sshKeys={sshKeys}
        sshKeyId={sshKeyId}
        setSshKeyId={setSshKeyId}
        sshPrivKey={sshPrivKey}
        setSshPrivKey={setSshPrivKey}
        clientModal={clientModal}
        setClientModal={setClientModal}
        clientName={clientName}
        setClientName={setClientName}
        exportConf={exportConf}
        setExportConf={setExportConf}
        fwRuleModal={fwRuleModal}
        setFwRuleModal={setFwRuleModal}
        editingFwdId={editingFwdId}
        setEditingFwdId={setEditingFwdId}
        fEntry={fEntry}
        setFEntry={setFEntry}
        fPort={fPort}
        setFPort={setFPort}
        fProto={fProto}
        setFProto={setFProto}
        fTargetNode={fTargetNode}
        setFTargetNode={setFTargetNode}
        fTargetAddr={fTargetAddr}
        setFTargetAddr={setFTargetAddr}
        fAutoFW={fAutoFW}
        setFAutoFW={setFAutoFW}
        fRemark={fRemark}
        setFRemark={setFRemark}
        addRuleModal={addRuleModal}
        setAddRuleModal={setAddRuleModal}
        rAction={rAction}
        setRAction={setRAction}
        rProto={rProto}
        setRProto={setRProto}
        rPort={rPort}
        setRPort={setRPort}
        rSource={rSource}
        setRSource={setRSource}
        rNote={rNote}
        setRNote={setRNote}
        dnsLBOpen={dnsLBOpen}
        setDnsLBOpen={setDnsLBOpen}
        dnsAccounts={dnsAccounts}
        dnsAccId={dnsAccId}
        setDnsAccId={setDnsAccId}
        dnsZones={dnsZones}
        setDnsZones={setDnsZones}
        dnsDomain={dnsDomain}
        setDnsDomain={setDnsDomain}
        dnsSub={dnsSub}
        setDnsSub={setDnsSub}
        dnsTTL={dnsTTL}
        setDnsTTL={setDnsTTL}
        dnsProxied={dnsProxied}
        setDnsProxied={setDnsProxied}
        frontNodeIds={(matrix?.front_nodes || []).map((f) => f.id)}
        frontMultiChecked={frontMultiChecked}
        delForward={delForward}
        setDelForward={setDelForward}
        delFwRule={delFwRule}
        setDelFwRule={setDelFwRule}
      />
      {confirmDialog}
    </PageShell>
  )
}
