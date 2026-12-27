import React, { useEffect, useRef, useState } from 'react'
import { Button, Chip, Input, Kbd, Spinner } from '@heroui/react'
import {
  Activity,
  AlertTriangle,
  Bell,
  Box,
  ChevronLeft,
  ChevronRight,
  ChevronsUpDown,
  Database,
  Folder,
  Globe,
  Info,
  KeyRound,
  Languages,
  LayoutDashboard,
  LogOut,
  Menu,
  Moon,
  Network,
  Pencil,
  Search,
  Server,
  Settings,
  ShieldCheck,
  SlidersHorizontal,
  Sparkles,
  Sun,
  Terminal,
  User,
  X,
} from 'lucide-react'
import { ApiError, api, getActiveNodeId, setActiveNodeId } from '../lib/api'
import { useVisibilityInterval } from '../hooks/useVisibilityInterval'
import { useIsMobile } from '../hooks/useIsMobile'
import { useI18n } from '../lib/i18n'
import { LOCALE_LABELS } from '../lib/locales/messages'
import { navigateTo } from '../lib/nav'
import { usePerm } from '../lib/perm'
import { useUiMode, applyNavPrefs } from '../lib/uiMode'
import { NAV_GROUP_MAP, NAV_META_MAP, NavGroupKey } from '../lib/navMeta'
import { AiDrawer } from './AiDrawer'
import { NavCustomizeModal } from './NavCustomizeModal'
import { PanelLogo } from './PanelLogo'
import { TaskItem, TasksDrawer } from './TasksDrawer'
import { CountryFlag } from './CountryFlag'
import { MobileAppShell } from './mobile/MobileAppShell'
import { HeroProgress, HeroSelect, HeroTabs, Modal } from './UiPrimitives'
import { ACTIVE_UPDATE_STORAGE_KEY, SystemUpdateStatus } from './settings/SettingsSystemTab'

export type { TaskItem }

export type NavKey =
  | 'dashboard'
  | 'nodes'
  | 'containers'
  | 'websites'
  | 'databases'
  | 'network'
  | 'files'
  | 'ssh'
  | 'hostsys'
  | 'monitors'
  | 'settings'

export const NAV_ITEMS: { key: NavKey; label: string; labelEn: string; group: string; groupKey: NavGroupKey; icon: React.ComponentType<{ className?: string }> }[] = [
  { key: 'dashboard', label: NAV_META_MAP.dashboard.labelZh, labelEn: NAV_META_MAP.dashboard.labelEn, group: NAV_GROUP_MAP.overview.labelZh, groupKey: 'overview', icon: LayoutDashboard },
  { key: 'nodes', label: NAV_META_MAP.nodes.labelZh, labelEn: NAV_META_MAP.nodes.labelEn, group: NAV_GROUP_MAP.overview.labelZh, groupKey: 'overview', icon: Server },
  { key: 'containers', label: NAV_META_MAP.containers.labelZh, labelEn: NAV_META_MAP.containers.labelEn, group: NAV_GROUP_MAP.services.labelZh, groupKey: 'services', icon: Box },
  { key: 'websites', label: NAV_META_MAP.websites.labelZh, labelEn: NAV_META_MAP.websites.labelEn, group: NAV_GROUP_MAP.services.labelZh, groupKey: 'services', icon: Globe },
  { key: 'databases', label: NAV_META_MAP.databases.labelZh, labelEn: NAV_META_MAP.databases.labelEn, group: NAV_GROUP_MAP.services.labelZh, groupKey: 'services', icon: Database },
  { key: 'network', label: NAV_META_MAP.network.labelZh, labelEn: NAV_META_MAP.network.labelEn, group: NAV_GROUP_MAP.infra.labelZh, groupKey: 'infra', icon: Network },
  { key: 'files', label: NAV_META_MAP.files.labelZh, labelEn: NAV_META_MAP.files.labelEn, group: NAV_GROUP_MAP.infra.labelZh, groupKey: 'infra', icon: Folder },
  { key: 'ssh', label: NAV_META_MAP.ssh.labelZh, labelEn: NAV_META_MAP.ssh.labelEn, group: NAV_GROUP_MAP.infra.labelZh, groupKey: 'infra', icon: Terminal },
  { key: 'hostsys', label: NAV_META_MAP.hostsys.labelZh, labelEn: NAV_META_MAP.hostsys.labelEn, group: NAV_GROUP_MAP.infra.labelZh, groupKey: 'infra', icon: Activity },
  { key: 'monitors', label: NAV_META_MAP.monitors.labelZh, labelEn: NAV_META_MAP.monitors.labelEn, group: NAV_GROUP_MAP.ops.labelZh, groupKey: 'ops', icon: Bell },
  { key: 'settings', label: NAV_META_MAP.settings.labelZh, labelEn: NAV_META_MAP.settings.labelEn, group: NAV_GROUP_MAP.ops.labelZh, groupKey: 'ops', icon: Settings },
]

interface CommandPaletteEntry {
  id: string
  titleZh: string
  titleEn: string
  keywords: string
  subLabel: string
  adminOnly?: boolean
  onRun: () => void
}

export interface NodeSummary {
  id: string
  name: string
  is_local: boolean
  public_ip: string
  status: string
  latency_ms: number
  country_code?: string
  cpu_pct?: number
  mem_pct?: number
  traffic_used_pct?: number
  agent_version?: string
  agent_commit?: string
  days_to_expire?: number
}

export function Shell({
  activeNav,
  onSelectNav,
  onPrefetchNav,
  skin,
  onToggleSkin,
  username,
  role = 'admin',
  onLogout,
  notifyToast,
  aiExternalPrompt,
  onClearAiPrompt,
  onTriggerAI,
  children,
}: {
  activeNav: NavKey
  onSelectNav: (nav: NavKey) => void
  onPrefetchNav?: (nav: NavKey) => void
  skin: 'white' | 'black'
  onToggleSkin: (s: 'white' | 'black') => void
  username: string
  role?: 'admin' | 'viewer'
  onLogout: () => void
  notifyToast: (msg: string, isErr?: boolean) => void
  aiExternalPrompt?: string
  onClearAiPrompt?: () => void
  onTriggerAI?: (prompt: string) => void
  children: React.ReactNode
}) {
  const isViewer = role === 'viewer'
  const { can, canNode, isAdmin: permIsAdmin } = usePerm()
  const visibleNavItems = permIsAdmin
    ? NAV_ITEMS
    : NAV_ITEMS.filter((i) => {
        if (i.key === 'ssh' || i.key === 'files') return !isViewer && can(i.key === 'ssh' ? 'terminal' : 'files', 'read')
        if (i.key === 'network') return can('network', 'read') || can('tools', 'read')
        if (i.key === 'hostsys') {
          return isViewer
            ? can('processes', 'read') || can('disks', 'read')
            : can('hostsys', 'read') || can('processes', 'read') || can('disks', 'read')
        }
        if (i.key === 'monitors') {
          return can('monitors', 'read') || can('backups', 'read') || can('crons', 'read') || can('security', 'read')
        }
        return can(NAV_META_MAP[i.key]?.module || i.key, 'read')
      })
  const { mode: uiMode, isSimple, setMode: setUiMode, navPrefs, setNavPrefs, resetNavPrefs } = useUiMode()
  const isMobileViewport = useIsMobile()
  const orderedNavItems = applyNavPrefs(visibleNavItems, navPrefs)
  const [navCustomizeOpen, setNavCustomizeOpen] = useState(false)
  const { lang, setLang, toggleLang, t } = useI18n()
  const [collapsed, setCollapsed] = useState(false)
  const [collapsedGroups, setCollapsedGroups] = useState<Record<string, boolean>>(() => {
    try {
      return JSON.parse(localStorage.getItem('panel-nav-collapsed-groups') || '{}') || {}
    } catch {
      return {}
    }
  })
  const toggleNavGroup = (gk: string) => {
    setCollapsedGroups((prev) => {
      const next = { ...prev, [gk]: !prev[gk] }
      try {
        localStorage.setItem('panel-nav-collapsed-groups', JSON.stringify(next))
      } catch {
        // ignore
      }
      return next
    })
  }
  const [mobileNavOpen, setMobileNavOpen] = useState(false)
  const [nodes, setNodes] = useState<NodeSummary[]>([
    { id: 'local', name: 'local-master', is_local: true, public_ip: '127.0.0.1', status: 'online', latency_ms: 0 },
  ])
  const [currentNode, setCurrentNode] = useState(() => getActiveNodeId())
  const [tasks, setTasks] = useState<TaskItem[]>([])
  const [tasksOpen, setTasksOpen] = useState(false)
  const [aiOpen, setAiOpen] = useState(false)
  const [cmdOpen, setCmdOpen] = useState(false)
  const [cmdQuery, setCmdQuery] = useState('')
  const [cmdIdx, setCmdIdx] = useState(0)
  const cmdListRef = useRef<HTMLDivElement>(null)

  const [renameTarget, setRenameTarget] = useState<NodeSummary | null>(null)
  const [renameVal, setRenameVal] = useState('')
  const [renaming, setRenaming] = useState(false)
  const [accountOpen, setAccountOpen] = useState(false)
  const [sysVer, setSysVer] = useState<{
    version?: string
    commit?: string
    latest_version?: string
    published_at?: string
    release_url?: string
    release_notes?: string
    checked_at?: number
    has_update?: boolean
    in_container?: boolean
    update_repo?: string
    update_url?: string
    is_agent?: boolean
  } | null>(null)
  const [bannerUpd, setBannerUpd] = useState<{
    status: 'idle' | 'running' | 'restarting' | 'done' | 'failed'
    progress: number
    stage: string
  }>({ status: 'idle', progress: 0, stage: '' })
  const bannerUpdPollRef = useRef<number | null>(null)
  const bannerUpdRetryRef = useRef(0)
  const bannerReloadRef = useRef<number | null>(null)
  const [verDismissedKey, setVerDismissedKey] = useState(() => {
    try {
      return sessionStorage.getItem('panel:ver-dismissed') || ''
    } catch {
      return ''
    }
  })
  const [nodeMenuOpen, setNodeMenuOpen] = useState(false)
  const [upgradeBannerDismissed, setUpgradeBannerDismissed] = useState(false)
  const [upgradingAgents, setUpgradingAgents] = useState(false)
  const nodeMenuRef = useRef<HTMLDivElement>(null)
  const accountMenuRef = useRef<HTMLDivElement>(null)
  const prevRunningRef = useRef<Map<string, TaskItem>>(new Map())
  const nodesRef = useRef<NodeSummary[]>(nodes)
  nodesRef.current = nodes
  const currentNodeRef = useRef<string>(currentNode)
  currentNodeRef.current = currentNode
  const lastNodesKeyRef = useRef('')
  const pollBusyRef = useRef(false)
  const lastNodesPollRef = useRef(0)
  const hasRunning = tasks.some((t) => t.status === 'running')

  const nodesKey = (list: NodeSummary[]) => list.map((n) => `${n.id}|${n.name}|${n.status}|${n.public_ip}`).join(';')

  const loadNodesAndTasks = async (forceNodes = false) => {
    if (pollBusyRef.current) return
    pollBusyRef.current = true
    try {
      const shouldFetchNodes = forceNodes || !hasRunning || Date.now() - lastNodesPollRef.current >= 10000
      const [nList, tList] = await Promise.all([
        shouldFetchNodes
          ? api<NodeSummary[]>('/api/v1/nodes/overview', { nodeId: 'local', silentError: true }).catch(() =>
              api<NodeSummary[]>('/api/v1/nodes', { nodeId: 'local', silentError: true }),
            )
          : Promise.resolve(null),
        api<TaskItem[]>('/api/v1/tasks', { nodeId: 'local', silentError: true }),
      ])
      if (shouldFetchNodes) {
        lastNodesPollRef.current = Date.now()
      }
      if (Array.isArray(nList) && nList.length > 0) {
        const allowedNodes = nList.filter((n) => canNode(n.id))
        const finalNodes = allowedNodes.length > 0 ? allowedNodes : nList
        setNodes(finalNodes)
        if (currentNodeRef.current !== 'local' && !finalNodes.some((n) => n.id === currentNodeRef.current)) {
          setCurrentNode('local')
          setActiveNodeId('local')
          window.dispatchEvent(new CustomEvent('panel:node-changed', { detail: 'local' }))
        }
        const nextKey = nodesKey(nList)
        if (nextKey !== lastNodesKeyRef.current) {
          lastNodesKeyRef.current = nextKey
          window.dispatchEvent(new CustomEvent('panel:nodes-updated', { detail: nList }))
        }
      }
      const list = Array.isArray(tList) ? tList : []
      const prevMap = prevRunningRef.current
      const nextRunning = new Map<string, TaskItem>()
      for (const t of list) {
        if (t.status === 'running') {
          nextRunning.set(t.id, t)
        } else if (prevMap.has(t.id)) {
          if (t.status === 'done') {
            notifyToast(`任务完成: ${t.title}`)
          } else if (t.status === 'failed') {
            notifyToast(`任务失败: ${t.title}`, true)
          } else if (t.status === 'cancelled') {
            notifyToast(`任务已取消: ${t.title}`)
          }
          window.dispatchEvent(new CustomEvent('panel:task-finished', { detail: t }))
        }
      }
      prevRunningRef.current = nextRunning
      setTasks(list)
    } catch {
      // silent background refresh
    } finally {
      pollBusyRef.current = false
    }
  }

  useEffect(() => {
    loadNodesAndTasks(true)
    const syncNode = () => setCurrentNode(getActiveNodeId())
    const syncNodeList = (ev: Event) => {
      const detail = (ev as CustomEvent).detail
      if (!Array.isArray(detail) || detail.length === 0) return
      const next: NodeSummary[] = detail.map((item: Partial<NodeSummary>) => ({
        id: String(item.id || ''),
        name: String(item.name || ''),
        is_local: Boolean(item.is_local),
        public_ip: String(item.public_ip || ''),
        status: String(item.status || 'offline'),
        latency_ms: Number(item.latency_ms || 0),
      })).filter((item) => item.id)
      if (next.length > 0) {
        lastNodesKeyRef.current = nodesKey(next)
        setNodes(next)
      }
    }
    window.addEventListener('panel:node-changed', syncNode)
    window.addEventListener('panel:nodes-updated', syncNodeList)
    return () => {
      window.removeEventListener('panel:node-changed', syncNode)
      window.removeEventListener('panel:nodes-updated', syncNodeList)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useVisibilityInterval(() => loadNodesAndTasks(false), hasRunning ? 2000 : 8000)

  useEffect(() => {
    const onStarted = () => {
      loadNodesAndTasks(true)
    }
    window.addEventListener('panel:task-started', onStarted)
    return () => window.removeEventListener('panel:task-started', onStarted)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setCmdOpen((v) => !v)
      }
      if (e.key === 'Escape') {
        setCmdOpen(false)
        setAccountOpen(false)
        setNodeMenuOpen(false)
        setTasksOpen(false)
      }
    }
    const onPointerDown = (e: MouseEvent) => {
      if (accountMenuRef.current && !accountMenuRef.current.contains(e.target as Node)) {
        setAccountOpen(false)
      }
      if (nodeMenuRef.current && !nodeMenuRef.current.contains(e.target as Node)) {
        setNodeMenuOpen(false)
      }
    }
    window.addEventListener('keydown', onKey)
    window.addEventListener('mousedown', onPointerDown)
    return () => {
      window.removeEventListener('keydown', onKey)
      window.removeEventListener('mousedown', onPointerDown)
    }
  }, [])

  const stopBannerPolling = () => {
    if (bannerUpdPollRef.current !== null) {
      window.clearInterval(bannerUpdPollRef.current)
      bannerUpdPollRef.current = null
    }
  }

  useEffect(() => {
    return () => {
      stopBannerPolling()
      if (bannerReloadRef.current !== null) {
        window.clearTimeout(bannerReloadRef.current)
        bannerReloadRef.current = null
      }
    }
  }, [])

  const pollBannerUpdateOnce = async () => {
    try {
      const res = await api<SystemUpdateStatus>('/api/v1/system/update/status', {
        nodeId: 'local',
        silentError: true,
      })
      bannerUpdRetryRef.current = 0
      if (res.status === 'done') {
        stopBannerPolling()
        try {
          sessionStorage.removeItem(ACTIVE_UPDATE_STORAGE_KEY)
        } catch {
          // ignore
        }
        setBannerUpd({
          status: 'done',
          progress: 100,
          stage: t('升级完成，正在自动刷新页面...', 'Update complete, reloading page...'),
        })
        notifyToast(t('升级完成，正在自动刷新页面...', 'Update complete, reloading page...'))
        if (bannerReloadRef.current === null) {
          bannerReloadRef.current = window.setTimeout(() => {
            window.location.reload()
          }, 800)
        }
      } else if (res.status === 'failed') {
        stopBannerPolling()
        try {
          sessionStorage.removeItem(ACTIVE_UPDATE_STORAGE_KEY)
        } catch {
          // ignore
        }
        const msg = res.stage || t('面板升级失败', 'Panel update failed')
        setBannerUpd({ status: 'failed', progress: 100, stage: msg })
        notifyToast(msg, true)
      } else if (res.status === 'running' || res.status === 'uploading' || res.status === 'restarting') {
        setBannerUpd({
          status: 'running',
          progress: Math.max(10, Math.round(res.progress || 12)),
          stage: res.stage || t('正在下载并应用更新...', 'Downloading and applying update...'),
        })
      } else {
        stopBannerPolling()
        try {
          sessionStorage.removeItem(ACTIVE_UPDATE_STORAGE_KEY)
        } catch {
          // ignore
        }
        setBannerUpd({ status: 'idle', progress: 0, stage: '' })
      }
    } catch {
      bannerUpdRetryRef.current += 1
      if (bannerUpdRetryRef.current > 60) {
        stopBannerPolling()
        try {
          sessionStorage.removeItem(ACTIVE_UPDATE_STORAGE_KEY)
        } catch {
          // ignore
        }
        setBannerUpd({
          status: 'failed',
          progress: 100,
          stage: t('等待服务重启超时，请检查 SSH 日志', 'Timed out waiting for restart'),
        })
        return
      }
      setBannerUpd((prev) => ({
        status: 'restarting',
        progress: Math.max(prev.progress, 78),
        stage: t('正在重启服务并等待恢复...', 'Restarting service...'),
      }))
    }
  }

  const startBannerPolling = () => {
    stopBannerPolling()
    bannerUpdRetryRef.current = 0
    void pollBannerUpdateOnce()
    bannerUpdPollRef.current = window.setInterval(() => {
      void pollBannerUpdateOnce()
    }, 1500)
  }

  const triggerQuickUpdate = async () => {
    if (sysVer?.in_container) {
      navigateTo('settings', 'about')
      return
    }
    setBannerUpd({
      status: 'running',
      progress: 12,
      stage: t('正在初始化升级任务...', 'Initializing update...'),
    })
    try {
      const res = await api<{ id?: string; message?: string }>('/api/v1/system/update', {
        method: 'POST',
        confirm: true,
        nodeId: 'local',
        body: JSON.stringify({
          repo: (sysVer?.update_repo || '').trim(),
          url: (sysVer?.update_url || '').trim(),
        }),
      })
      if (res?.id) {
        try {
          sessionStorage.setItem(ACTIVE_UPDATE_STORAGE_KEY, res.id)
        } catch {
          // ignore
        }
      }
      startBannerPolling()
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e)
      setBannerUpd({
        status: 'failed',
        progress: 100,
        stage: msg || t('发起升级失败', 'Failed to start update'),
      })
    }
  }

  const refreshSystemVersion = (forceCheck = false) => {
    const path = forceCheck ? '/api/v1/system/version?check=1' : '/api/v1/system/version'
    api<{
      version?: string
      commit?: string
      latest_version?: string
      published_at?: string
      release_url?: string
      release_notes?: string
      checked_at?: number
      has_update?: boolean
      in_container?: boolean
      update_repo?: string
      update_url?: string
      is_agent?: boolean
    }>(path, {
      nodeId: 'local',
      silentError: true,
    })
      .then((res) => {
        if (!res) return
        setSysVer((prev) => ({ ...prev, ...res }))
        const isStale = !res.checked_at || Date.now() / 1000 - res.checked_at > 300
        if (!forceCheck && !isViewer && isStale) {
          refreshSystemVersion(true)
        }
      })
      .catch(() => {})
  }

  useEffect(() => {
    refreshSystemVersion(false)
    if (!isViewer) {
      let activeId = ''
      try {
        activeId = sessionStorage.getItem(ACTIVE_UPDATE_STORAGE_KEY) || ''
      } catch {
        activeId = ''
      }
      void api<SystemUpdateStatus>('/api/v1/system/update/status', {
        nodeId: 'local',
        silentError: true,
      })
        .then((st) => {
          if (st && (st.status === 'running' || st.status === 'uploading')) {
            startBannerPolling()
          }
        })
        .catch(() => {
          if (activeId) startBannerPolling()
        })
    }
    const onVerUpdated = (ev: Event) => {
      const detail = (ev as CustomEvent<{
        version?: string
        commit?: string
        latest_version?: string
        published_at?: string
        release_url?: string
        release_notes?: string
        checked_at?: number
        has_update?: boolean
        in_container?: boolean
        update_repo?: string
        update_url?: string
        is_agent?: boolean
      } | undefined>).detail
      if (detail) setSysVer((prev) => ({ ...prev, ...detail }))
    }
    window.addEventListener('panel:version-updated', onVerUpdated)
    return () => {
      window.removeEventListener('panel:version-updated', onVerUpdated)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isViewer])

  useVisibilityInterval(() => refreshSystemVersion(false), isViewer ? null : 3 * 60 * 1000)

  useEffect(() => {
    if (aiExternalPrompt) {
      if (typeof window !== 'undefined' && window.innerWidth < 1024) {
        setTasksOpen(false)
      }
      setAiOpen(true)
    }
  }, [aiExternalPrompt])

  useEffect(() => {
    const onAiAnalyze = (ev: Event) => {
      if (isViewer) return
      const detail = (ev as CustomEvent<{ prompt?: string }>).detail
      if (!detail?.prompt) return
      if (typeof window !== 'undefined' && window.innerWidth < 1024) {
        setTasksOpen(false)
      }
      setAiOpen(true)
      onTriggerAI?.(detail.prompt)
    }
    window.addEventListener('panel:ai-analyze', onAiAnalyze)
    return () => window.removeEventListener('panel:ai-analyze', onAiAnalyze)
  }, [isViewer, onTriggerAI])

  const openRename = (target?: string | NodeSummary) => {
    const found =
      target && typeof target === 'object'
        ? target
        : nodesRef.current.find((n) => n.id === (typeof target === 'string' && target ? target : currentNodeRef.current))
    if (!found) return
    setRenameTarget(found)
    setRenameVal(found.name)
  }

  useEffect(() => {
    const onRename = (ev: Event) => {
      openRename((ev as CustomEvent<string | NodeSummary | undefined>).detail)
    }
    window.addEventListener('panel:rename-node', onRename)
    return () => window.removeEventListener('panel:rename-node', onRename)
  }, [])

  const submitRename = async () => {
    if (!renameTarget || renaming) return
    const next = renameVal.trim()
    if (!next) {
      notifyToast(t('节点名称不能为空', 'Node name cannot be empty'), true)
      return
    }
    if (next === renameTarget.name) {
      setRenameTarget(null)
      return
    }
    setRenaming(true)
    try {
      const updated = await api<NodeSummary>(`/api/v1/nodes/${encodeURIComponent(renameTarget.id)}`, {
        method: 'PUT',
        nodeId: 'local',
        silentError: true,
        body: JSON.stringify({ name: next }),
      })
      const optimistic = nodesRef.current.map((n) => (n.id === updated.id ? updated : n))
      setNodes(optimistic)
      setRenameTarget(null)
      notifyToast(t('节点名称已更新', 'Node name updated'))

      const fresh = await api<NodeSummary[]>('/api/v1/nodes', { nodeId: 'local', silentError: true }).catch(() => null)
      const list = Array.isArray(fresh) && fresh.length > 0 ? fresh : optimistic
      if (Array.isArray(fresh) && fresh.length > 0) {
        setNodes(fresh)
      }
      lastNodesKeyRef.current = nodesKey(list)
      window.dispatchEvent(new CustomEvent('panel:nodes-updated', { detail: list }))
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        notifyToast(t('节点名称已存在，请换一个名称', 'Node name already exists'), true)
      } else {
        notifyToast(err instanceof Error ? err.message : String(err), true)
      }
    } finally {
      setRenaming(false)
    }
  }

  const switchNode = (id: string) => {
    setCurrentNode(id)
    setActiveNodeId(id)
    const found = nodes.find((n) => n.id === id)
    notifyToast(t('已切换当前节点: {name}', 'Switched node: {name}', { name: found?.name || id }))
    window.dispatchEvent(new CustomEvent('panel:node-changed', { detail: id }))
  }

  const runningTasksCount = tasks.filter((t) => t.status === 'running').length
  const navLabel = t(NAV_ITEMS.find((n) => n.key === activeNav)?.label || '首页')
  const paletteEntries: CommandPaletteEntry[] = [
    ...visibleNavItems.map((n) => ({
      id: `nav:${n.key}`,
      titleZh: n.label,
      titleEn: t(n.label),
      keywords: `${n.key} ${n.label} ${t(n.label)} ${n.group}`,
      subLabel: `/${n.key}`,
      onRun: () => onSelectNav(n.key),
    })),
    { id: 'tab:nodes-wall', titleZh: '多节点状态墙', titleEn: 'Cluster Status Wall', keywords: 'nodes cluster wall multi-node 节点 总览', subLabel: '/nodes?tab=wall', onRun: () => navigateTo('nodes', 'wall') },
    { id: 'tab:nodes-res', titleZh: '跨节点资源汇总', titleEn: 'Cross-Node Resources', keywords: 'fleet containers websites certs alerts 跨节点 汇总', subLabel: '/nodes?tab=resources', onRun: () => navigateTo('nodes', 'resources') },
    { id: 'tab:nodes-ana', titleZh: '延迟曲线与资产账单', titleEn: 'Latency & Billing', keywords: 'latency billing cost 延迟 曲线 账单', subLabel: '/nodes?tab=analytics', onRun: () => navigateTo('nodes', 'analytics') },
    { id: 'tab:nodes-batch', titleZh: '批量指令 & Compose 分发', titleEn: 'Batch Ops & Compose Push', keywords: 'batch exec command script compose 批量 命令 分发', subLabel: '/nodes?tab=batch', adminOnly: true, onRun: () => navigateTo('nodes', 'batch') },
    { id: 'tab:c-apps', titleZh: '应用商店 (模板)', titleEn: 'App Store Catalog', keywords: 'docker app catalog template 应用 商店 模板', subLabel: '/containers?tab=apps', onRun: () => navigateTo('containers', 'apps') },
    { id: 'tab:c-compose', titleZh: 'Docker Compose 编排', titleEn: 'Docker Compose YAML', keywords: 'docker compose yaml stack 编排', subLabel: '/containers?tab=compose', onRun: () => navigateTo('containers', 'compose') },
    { id: 'tab:c-res', titleZh: '镜像 / 数据卷 / 容器网络', titleEn: 'Images, Volumes & Networks', keywords: 'docker image volume network 镜像 数据卷 网络', subLabel: '/containers?tab=resources', onRun: () => navigateTo('containers', 'resources') },
    { id: 'tab:c-reg', titleZh: 'Docker 仓库与镜像加速', titleEn: 'Docker Registries & Mirrors', keywords: 'docker registry mirror ghcr daemon.json 镜像加速 仓库', subLabel: '/containers (modal)', adminOnly: true, onRun: () => navigateTo('containers', undefined, { openDockerRegistries: true }) },
    { id: 'tab:w-certs', titleZh: 'SSL 证书 (ACME / PEM)', titleEn: 'SSL Certificates', keywords: 'ssl tls acme letsencrypt 证书', subLabel: '/websites?tab=certs', adminOnly: true, onRun: () => navigateTo('websites', 'certs') },
    { id: 'tab:w-dns', titleZh: 'DNS 解析与 DDNS', titleEn: 'DNS Records & DDNS', keywords: 'dns ddns cloudflare dnspod alidns 解析 动态域名', subLabel: '/websites?tab=dns', adminOnly: true, onRun: () => navigateTo('websites', 'dns') },
    { id: 'tab:w-logs', titleZh: '网站访问与错误日志', titleEn: 'Website Access/Error Logs', keywords: 'nginx openresty access error log 站点日志', subLabel: '/websites?tab=logs', onRun: () => navigateTo('websites', 'logs') },
    { id: 'tab:db-all', titleZh: '数据库实例 (PG/MySQL/MariaDB/Redis)', titleEn: 'Database Instances', keywords: 'postgres mysql mariadb redis db 数据库', subLabel: '/databases?tab=instances', onRun: () => navigateTo('databases', 'instances') },
    { id: 'tab:db-sqlite', titleZh: 'SQLite 浏览器与 SQL 查询', titleEn: 'SQLite Explorer & SQL', keywords: 'sqlite db browser sql query 数据库 查询', subLabel: '/databases?tab=sqlite', adminOnly: true, onRun: () => navigateTo('databases', 'sqlite') },
    { id: 'tab:n-ov', titleZh: '网卡 / 路由 / 月流量配额', titleEn: 'Interfaces, Routes & Traffic', keywords: 'nic route arp traffic quota vnstat 网卡 路由 月流量 配额', subLabel: '/network?tab=overview', onRun: () => navigateTo('network', 'overview') },
    { id: 'tab:n-tools', titleZh: '穿透协议与测速诊断工具', titleEn: 'Tunnels, Protocols & Speedtest', keywords: 'frp realm gost hysteria2 tsubasa nodequality iperf3 穿透 测速 诊断', subLabel: '/network?tab=tunnels&sub=tools', onRun: () => navigateTo('network', 'tools') },
    { id: 'tab:n-cf', titleZh: 'Cloudflare Tunnel 与 DNS/WAF', titleEn: 'Cloudflare Tunnel, DNS & WAF', keywords: 'cloudflared cloudflare tunnel dns waf 隧道 缓存', subLabel: '/network?tab=cloudflare', onRun: () => navigateTo('network', 'cloudflare') },
    { id: 'tab:n-fwd', titleZh: '端口转发与多点前置', titleEn: 'Port Forwards & Fronting', keywords: 'port forward nat load balance multi front 端口转发 前置 负载均衡', subLabel: '/network?tab=tunnels&sub=forward', onRun: () => navigateTo('network', 'forward') },
    { id: 'tab:n-wg', titleZh: 'WireGuard 与异地组网', titleEn: 'WireGuard & Mesh VPN', keywords: 'wireguard wg0 tailscale easytier netbird mesh vpn 组网', subLabel: '/network?tab=mesh&sub=wg', onRun: () => navigateTo('network', 'wg') },
    { id: 'tab:n-fw', titleZh: '主机防火墙 (nftables / ufw)', titleEn: 'Host Firewall', keywords: 'firewall nftables ufw 端口 放行 防火墙', subLabel: '/network?tab=firewall', onRun: () => navigateTo('network', 'firewall') },
    { id: 'tab:m-probe', titleZh: '公开多节点探针大屏 (/probe)', titleEn: 'Public Probe Wall (/probe)', keywords: 'probe wall status embed public 探针 大屏 嵌入', subLabel: '/probe', onRun: () => window.open('/probe', '_blank', 'noopener,noreferrer') },
    { id: 'tab:ssh-snip', titleZh: 'SSH 脚本库 / 命令片段', titleEn: 'SSH Script Snippets', keywords: 'ssh script snippet command 脚本 命令 片段', subLabel: '/ssh?tab=snippets', adminOnly: true, onRun: () => navigateTo('ssh', 'snippets') },
    { id: 'tab:ssh-keys', titleZh: 'SSH 密钥与已信任主机', titleEn: 'SSH Keys & Known Hosts', keywords: 'ssh key ed25519 rsa known_hosts 公钥 私钥 信任主机', subLabel: '/ssh?tab=keys', adminOnly: true, onRun: () => navigateTo('ssh', 'keys') },
    { id: 'tab:h-procs', titleZh: '进程与 Systemd 服务', titleEn: 'Processes & Systemd', keywords: 'process systemd service 进程 服务', subLabel: '/hostsys?tab=procs', onRun: () => navigateTo('hostsys', 'procs') },
    { id: 'tab:h-disks', titleZh: '磁盘 / S.M.A.R.T. / 挂载', titleEn: 'Disks, S.M.A.R.T. & Mounts', keywords: 'disk smart nfs smb rclone fstab 磁盘 挂载 清理', subLabel: '/hostsys?tab=disks', onRun: () => navigateTo('hostsys', 'disks') },
    { id: 'tab:h-disk-bench', titleZh: '磁盘读写测速 (顺序 / 4K 随机)', titleEn: 'Disk Speed Benchmark', keywords: 'disk bench benchmark iops speed 磁盘 测速 读写 nvme ssd', subLabel: '/hostsys?tab=disks&sub=bench', adminOnly: true, onRun: () => navigateTo('disks', 'bench') },
    { id: 'tab:h-sys', titleZh: '内核调优 / DNS / 软件包 / 用户', titleEn: 'Kernel, DNS, Packages & Users', keywords: 'bbr sysctl hostname timezone resolv hosts apt dnf apk users reboot 内核 时区 软件包 用户 重启', subLabel: '/hostsys?tab=system', adminOnly: true, onRun: () => navigateTo('hostsys', 'system') },
    { id: 'tab:h-logs', titleZh: '日志中心 (Journald / var/log)', titleEn: 'Log Center', keywords: 'journalctl journald var log syslog auth.log dmesg 日志中心', subLabel: '/hostsys?tab=logs', onRun: () => navigateTo('hostsys', 'logs') },
    { id: 'tab:m-up', titleZh: '监控与告警 / 公开状态页', titleEn: 'Monitors, Alerts & Status Pages', keywords: 'uptime http tcp ping status page alert rule event telegram bark wecom dingtalk feishu serverchan pushplus ntfy 拨测 状态页 监控 告警 通知 推送', subLabel: '/monitors?tab=uptime', onRun: () => navigateTo('monitors', 'uptime') },
    { id: 'tab:m-bak', titleZh: '备份与容灾 / 存储源 / 整机迁移', titleEn: 'Backups, DR, Storages & Migration', keywords: 'backup restore s3 r2 sftp webdav snapshot migration 备份 恢复 快照 容灾 迁移', subLabel: '/monitors?tab=backups', onRun: () => navigateTo('monitors', 'backups') },
    { id: 'tab:m-cron', titleZh: '任务与自动化 (Cron / 剧本)', titleEn: 'Tasks & Automation', keywords: 'cron schedule job automation playbook 计划任务 定时 自动化 剧本', subLabel: '/monitors?tab=crons', onRun: () => navigateTo('monitors', 'crons') },
    { id: 'tab:m-sec', titleZh: '安全防护 (漏洞 / 基线 / 防爆破)', titleEn: 'Security, CVE, Baseline & Defense', keywords: 'cve baseline sshd ssh guard fail2ban blacklist waf 漏洞 基线 防爆破 黑名单', subLabel: '/monitors?tab=security', onRun: () => navigateTo('monitors', 'security') },
    { id: 'tab:m-logs', titleZh: '日志与审计 (系统 / API / 录像)', titleEn: 'Logs, Audits & SSH Replay', keywords: 'journalctl var log audit ssh replay 日志 审计 录像', subLabel: '/monitors?tab=logcenter', onRun: () => navigateTo('monitors', 'logcenter') },
    { id: 'tab:w-domains', titleZh: '域名到期提醒 / DNS / DDNS', titleEn: 'Domain Expiry, DNS & DDNS', keywords: 'domain expiry whois dns ddns 域名 到期 解析', subLabel: '/websites?tab=dns', adminOnly: true, onRun: () => navigateTo('websites', 'domains') },
    { id: 'tab:set-gen', titleZh: '常规 / 外观 / 镜像 / 保留策略', titleEn: 'General, Appearance, Mirrors & Retention', keywords: 'region mirror proxy cn global theme language retention 外观 主题 语言 镜像 区域 代理 保留', subLabel: '/settings?tab=general', adminOnly: true, onRun: () => navigateTo('settings', 'general') },
    { id: 'tab:set-sec', titleZh: '安全入口 / HTTPS / 2FA / 用户', titleEn: 'Security, HTTPS, 2FA & Users', keywords: 'entrance whitelist https tls password totp 2fa session api key rbac users 安全 入口 改密 会话 用户 权限', subLabel: '/settings?tab=sec', adminOnly: true, onRun: () => navigateTo('settings', 'sec') },
    { id: 'tab:set-ai', titleZh: 'AI 与 MCP / 巡检剧本 / 网关', titleEn: 'AI, MCP & Local Gateway', keywords: 'ai openai cloudflare provider key mcp playbook ollama gateway 接口 模型 巡检 网关', subLabel: '/settings?tab=ai', adminOnly: true, onRun: () => navigateTo('settings', 'ai') },
    { id: 'tab:set-plugins', titleZh: '插件模块与工具包市场', titleEn: 'Plugins & Tool-Pack Market', keywords: 'plugin module switch marketplace extension webhook toolpack 插件 模块 开关 市场 扩展 工具包', subLabel: '/settings?tab=plugins', adminOnly: true, onRun: () => navigateTo('settings', 'plugins') },
    { id: 'tab:set-about', titleZh: '版本更新与关于', titleEn: 'Updates & About', keywords: 'update version release upgrade uninstall cli rescue 更新 版本 关于 卸载', subLabel: '/settings?tab=about', adminOnly: true, onRun: () => navigateTo('settings', 'about') },
    ...(isViewer
      ? [
          {
            id: 'tab:set-account',
            titleZh: '账户安全 (改密 / 2FA / 会话)',
            titleEn: 'Account Security (Password / 2FA / Sessions)',
            keywords: 'account password 2fa totp session 改密 会话',
            subLabel: '/settings',
            onRun: () => navigateTo('settings'),
          },
        ]
      : []),
    ...nodes.map((nd) => ({
      id: `node:${nd.id}`,
      titleZh: `切换节点: ${nd.name}`,
      titleEn: `Switch Node: ${nd.name}`,
      keywords: `switch node ${nd.name} ${nd.public_ip} ${nd.id}`,
      subLabel: nd.public_ip || nd.id,
      onRun: () => switchNode(nd.id),
    })),
  ]
  const q = cmdQuery.trim().toLowerCase()
  const matchedCmds = paletteEntries.filter(
    (item) =>
      (!isViewer || !item.adminOnly) &&
      (!q ||
        item.titleZh.toLowerCase().includes(q) ||
        item.titleEn.toLowerCase().includes(q) ||
        item.keywords.toLowerCase().includes(q) ||
        item.subLabel.toLowerCase().includes(q)),
  )
  const filteredCmds = matchedCmds.slice(0, 24)

  const runCmdItem = (item: CommandPaletteEntry) => {
    item.onRun()
    setCmdOpen(false)
    setCmdQuery('')
    setCmdIdx(0)
  }

  useEffect(() => {
    setCmdIdx(0)
  }, [cmdQuery, cmdOpen])

  useEffect(() => {
    if (cmdOpen) {
      cmdListRef.current?.querySelector('[data-cmd-active="true"]')?.scrollIntoView({ block: 'nearest' })
    }
  }, [cmdIdx, cmdOpen])
  const mobileBottomItems: { key: NavKey; label: string; icon: React.ComponentType<{ className?: string }> }[] = isViewer
    ? [
        { key: 'dashboard', label: '首页', icon: LayoutDashboard },
        { key: 'containers', label: '容器', icon: Box },
        { key: 'websites', label: '网站', icon: Globe },
        { key: 'monitors', label: '监控', icon: Bell },
      ]
    : [
        { key: 'dashboard', label: '首页', icon: LayoutDashboard },
        { key: 'containers', label: '容器', icon: Box },
        { key: 'websites', label: '网站', icon: Globe },
        { key: 'files', label: '文件', icon: Folder },
      ]
  const verText = sysVer?.version || '—'
  const hasUpdate = !isViewer && Boolean(sysVer?.has_update)
  const updateKey = `${sysVer?.latest_version || ''}|${sysVer?.published_at || ''}`
  const showUpdateBanner = hasUpdate && Boolean(sysVer?.latest_version) && verDismissedKey !== updateKey
  const dismissUpdateBanner = () => {
    setVerDismissedKey(updateKey)
    try {
      sessionStorage.setItem('panel:ver-dismissed', updateKey)
    } catch {
      // ignore storage errors
    }
  }
  const masterNode = nodes.find((n) => n.is_local)
  const offlineCount = nodes.filter((n) => !n.is_local && n.status !== 'online').length
  const outdatedAgents = nodes.filter((n) => {
    if (n.is_local || n.status !== 'online' || !masterNode?.agent_version) return false
    const nv = (n.agent_version || '').trim()
    const mv = (masterNode.agent_version || '').trim()
    if (!nv || nv !== mv) return true
    const nc = (n.agent_commit || '').trim().slice(0, 7)
    const mc = (masterNode.agent_commit || '').trim().slice(0, 7)
    return Boolean(mc && mc !== 'dev' && nc && nc !== 'dev' && nc !== mc)
  })
  const activeNodeObj = nodes.find((n) => n.id === currentNode) || nodes[0]

  if (isMobileViewport) {
    return (
      <>
        <MobileAppShell
          activeNav={activeNav}
          onSelectNav={onSelectNav}
          skin={skin}
          onToggleSkin={onToggleSkin}
          username={username}
          isViewer={isViewer}
          nodes={nodes}
          currentNode={currentNode}
          onSwitchNode={switchNode}
          runningTasksCount={runningTasksCount}
          totalTasksCount={tasks.length}
          outdatedCount={outdatedAgents.length}
          masterVer={masterNode?.agent_version || verText}
          version={verText}
          hasUpdate={hasUpdate}
          latestVersion={sysVer?.latest_version}
          showUpdateBanner={showUpdateBanner}
          updatingPanel={bannerUpd.status === 'running' || bannerUpd.status === 'restarting' || bannerUpd.status === 'done'}
          updateProgress={bannerUpd.progress}
          updateStage={bannerUpd.stage}
          onDismissUpdate={dismissUpdateBanner}
          onGoUpdate={() => void triggerQuickUpdate()}
          onOpenAI={() => {
            setTasksOpen(false)
            setAiOpen(true)
          }}
          onOpenTasks={() => {
            setAiOpen(false)
            setTasksOpen(true)
          }}
          onAskAI={onTriggerAI}
          onLogout={onLogout}
          toast={notifyToast}
        >
          {children}
        </MobileAppShell>

        <AiDrawer
          open={aiOpen}
          onClose={() => setAiOpen(false)}
          navKey={activeNav}
          navLabel={navLabel}
          isViewer={isViewer}
          externalPrompt={aiExternalPrompt}
          onClearExternalPrompt={onClearAiPrompt}
        />

        <TasksDrawer
          open={tasksOpen}
          onClose={() => setTasksOpen(false)}
          tasks={tasks}
          setTasks={setTasks}
          isViewer={isViewer}
          onRefresh={loadNodesAndTasks}
          onTriggerAI={onTriggerAI}
        />
      </>
    )
  }

  return (
    <div className="h-dvh flex flex-col bg-[var(--bg)] text-[var(--text)] overflow-hidden">
      {/* Top Bar */}
      <header className="relative z-30 h-14 shrink-0 border-b border-[var(--border)] px-3 sm:px-5 flex items-center justify-between gap-2 bg-[var(--bg-elevated)]">
        <div className="flex items-center gap-2.5 min-w-0">
          <Button
            size="sm"
            variant="outline"
            isIconOnly
            className="md:hidden shrink-0"
            onPress={() => setMobileNavOpen(true)}
            aria-label={t('打开导航菜单', 'Open navigation menu')}
          >
            <Menu className="w-4 h-4" />
          </Button>
          <Button
            size="sm"
            variant="outline"
            isIconOnly
            className="hidden md:inline-flex shrink-0"
            onPress={() => setCollapsed((c) => !c)}
            aria-label={t('折叠侧边栏', 'Toggle sidebar')}
          >
            {collapsed ? <ChevronRight className="w-4 h-4" /> : <ChevronLeft className="w-4 h-4" />}
          </Button>
          <div className="flex items-center gap-2 font-semibold tracking-wider text-[14px] shrink-0">
            <PanelLogo size={26} />
            <span className="hidden sm:inline">PANEL</span>
          </div>
          <span className="text-[var(--border-strong)]">/</span>
          <span className="text-[14px] font-semibold truncate max-w-[140px] sm:max-w-none">
            {isSimple && activeNav === 'network' ? t('工具', 'Tools') : navLabel}
          </span>
        </div>

        <div className="flex items-center gap-1.5 sm:gap-2 shrink-0">
          {(!isSimple || nodes.length > 1) && (
          <div ref={nodeMenuRef} className="hidden md:flex items-center gap-1 shrink-0 relative">
            <button
              type="button"
              onClick={() => setNodeMenuOpen((v) => !v)}
              aria-expanded={nodeMenuOpen}
              aria-haspopup="menu"
              aria-label={t('切换管理节点', 'Switch target node')}
              className="h-8 px-2.5 rounded-xl border border-[var(--border)] bg-[var(--field-background)] hover:bg-[var(--surface-hover)] flex items-center gap-2 text-[12px] cursor-pointer transition-colors max-w-[260px]"
            >
              <span className={`w-2 h-2 rounded-full shrink-0 ${activeNodeObj?.status === 'online' || activeNodeObj?.is_local ? 'bg-emerald-500' : 'bg-red-500'}`} />
              {activeNodeObj?.country_code && <CountryFlag code={activeNodeObj.country_code} />}
              <span className="truncate font-medium">{activeNodeObj?.name || currentNode}</span>
              {offlineCount > 0 && (
                <Chip size="sm" variant="soft" color="warning" className="text-[10px] h-4 px-1 shrink-0">
                  {offlineCount} {t('离线', 'off')}
                </Chip>
              )}
              <ChevronsUpDown className="w-3.5 h-3.5 text-[var(--text-subtle)] shrink-0" />
            </button>
            {nodeMenuOpen && (
              <div className="absolute right-0 top-full mt-1.5 z-50 w-80 max-w-[calc(100vw-2rem)] rounded-2xl border border-[var(--border-strong)] bg-[var(--bg-elevated)] shadow-2xl p-1.5 space-y-1 max-h-96 overflow-y-auto">
                {nodes.map((n) => {
                  const online = n.is_local || n.status === 'online'
                  const selected = n.id === currentNode
                  return (
                    <button
                      key={n.id}
                      type="button"
                      onClick={() => {
                        switchNode(n.id)
                        setNodeMenuOpen(false)
                      }}
                      className={`w-full text-left px-3 py-2 rounded-xl cursor-pointer transition-colors ${
                        selected ? 'bg-[var(--surface-2)] border border-[var(--border-strong)]' : 'hover:bg-[var(--surface-hover)] border border-transparent'
                      }`}
                    >
                      <div className="flex items-center justify-between gap-2 text-[12.5px]">
                        <div className="flex items-center gap-2 min-w-0">
                          <span className={`w-2 h-2 rounded-full shrink-0 ${online ? 'bg-emerald-500' : 'bg-red-500'}`} />
                          {n.country_code && <CountryFlag code={n.country_code} />}
                          <span className="font-semibold truncate">{n.name}</span>
                        </div>
                        <div className="flex items-center gap-1.5 shrink-0">
                          {n.public_ip && (
                            <span className="mono text-[10.5px] text-[var(--text-subtle)] truncate max-w-[110px]">
                              {n.public_ip}
                            </span>
                          )}
                          {typeof n.days_to_expire === 'number' && n.days_to_expire <= 7 && (
                            <Chip size="sm" variant="soft" color={n.days_to_expire < 0 ? 'danger' : 'warning'} className="text-[10px] h-4 px-1">
                              {n.days_to_expire < 0 ? t('已过期', 'Exp') : `${n.days_to_expire}d`}
                            </Chip>
                          )}
                        </div>
                      </div>
                      <div className="mt-1 flex items-center justify-between text-[11px] mono text-[var(--text-subtle)]">
                        <span>{online ? `CPU ${(n.cpu_pct ?? 0).toFixed(0)}% · RAM ${(n.mem_pct ?? 0).toFixed(0)}%` : t('离线', 'offline')}</span>
                        {(n.traffic_used_pct ?? 0) > 0 && <span>{t('流量', 'TRF')} {(n.traffic_used_pct ?? 0).toFixed(0)}%</span>}
                      </div>
                    </button>
                  )
                })}
              </div>
            )}
            {!isViewer && (
              <Button
                size="sm"
                variant="outline"
                isIconOnly
                className="h-7 w-7 min-w-7 shrink-0"
                onPress={() => openRename(currentNode)}
                aria-label={t('自定义节点名称', 'Rename node')}
              >
                <Pencil className="w-3.5 h-3.5" />
              </Button>
            )}
          </div>
          )}

          <Button size="sm" variant="outline" className="mono px-2 sm:px-2.5 gap-1.5" onPress={() => setCmdOpen(true)} aria-label={t('快速跳转', 'Quick jump')}>
            <Search className="w-3.5 h-3.5" />
            <Kbd className="hidden sm:inline-flex text-[10px] px-1.5 py-0.5 border border-[var(--border)] bg-[var(--surface-2)] rounded">
              Ctrl K
            </Kbd>
          </Button>

          {!isViewer && (
            <Button
              size="sm"
              variant={aiOpen ? 'primary' : 'outline'}
              className="px-2 sm:px-3"
              onPress={() =>
                setAiOpen((v) => {
                  const next = !v
                  if (next && typeof window !== 'undefined' && window.innerWidth < 1024) setTasksOpen(false)
                  return next
                })
              }
            >
              <Sparkles className="w-3.5 h-3.5" />
              <span>AI</span>
            </Button>
          )}

          <Button
            size="sm"
            variant={tasksOpen ? 'primary' : 'outline'}
            className="mono px-2 sm:px-3"
            onPress={() =>
              setTasksOpen((v) => {
                const next = !v
                if (next && typeof window !== 'undefined' && window.innerWidth < 1024) setAiOpen(false)
                return next
              })
            }
          >
            {runningTasksCount > 0 ? (
              <Spinner size="sm" color="current" />
            ) : (
              <span className="w-1.5 h-1.5 rounded-full bg-[var(--text-subtle)] inline-block" />
            )}
            <span className="hidden sm:inline">
              {t('任务', 'Tasks')} ({runningTasksCount || tasks.length})
            </span>
            <span className="sm:hidden">({runningTasksCount || tasks.length})</span>
          </Button>

          <Button
            size="sm"
            variant="outline"
            className="hidden sm:inline-flex shrink-0 mono px-2.5"
            onPress={toggleLang}
            aria-label={t('切换语言', 'Switch language')}
          >
            <Languages className="w-3.5 h-3.5" />
            <span>{LOCALE_LABELS[lang]}</span>
          </Button>

          <HeroTabs
            className="hidden sm:inline-flex shrink-0"
            value={uiMode}
            onChange={(k) => setUiMode(k as 'simple' | 'geek')}
            items={[
              { key: 'simple', label: t('小白', 'Simple') },
              { key: 'geek', label: t('极客', 'Geek') },
            ]}
          />

          <Button
            size="sm"
            variant="outline"
            isIconOnly
            className="hidden sm:inline-flex shrink-0 h-8 w-8 min-w-8"
            onPress={() => onToggleSkin(skin === 'white' ? 'black' : 'white')}
            aria-label={skin === 'white' ? t('切换深色主题', 'Switch to dark mode') : t('切换浅色主题', 'Switch to light mode')}
          >
            {skin === 'white' ? <Moon className="w-4 h-4" /> : <Sun className="w-4 h-4" />}
          </Button>

          <Button size="sm" variant="outline" isIconOnly className="hidden sm:inline-flex" onPress={onLogout} aria-label={`${t('退出', 'Sign out')} (${username})`}>
            <LogOut className="w-3.5 h-3.5" />
          </Button>
        </div>
      </header>

      {/* New Panel Version Available / Direct One-Click Upgrade Banner */}
      {!isViewer && (showUpdateBanner || bannerUpd.status !== 'idle') && (
        bannerUpd.status === 'running' || bannerUpd.status === 'restarting' || bannerUpd.status === 'done' ? (
          <div
            role="status"
            className="shrink-0 px-4 py-2 bg-[var(--surface-2)] border-b border-[var(--border-strong)] flex flex-wrap items-center justify-between gap-3 text-[12px]"
          >
            <span className="inline-flex items-center gap-2 min-w-0">
              <span className="inline-block w-2 h-2 rounded-full bg-[var(--text)] animate-pulse shrink-0" />
              <span className="truncate font-medium">{bannerUpd.stage}</span>
            </span>
            <div className="flex items-center gap-2.5 shrink-0">
              <HeroProgress value={bannerUpd.progress} ariaLabel={t('系统升级进度', 'Panel upgrade progress')} className="w-36 sm:w-52" />
              <span className="mono text-[11.5px] text-[var(--text-muted)] w-9 text-right">{Math.round(bannerUpd.progress)}%</span>
            </div>
          </div>
        ) : bannerUpd.status === 'failed' ? (
          <div
            role="alert"
            className="shrink-0 px-4 py-1.5 border-b flex flex-wrap items-center justify-between gap-2 text-[12px]"
            style={{
              background: 'var(--danger-bg)',
              borderColor: 'var(--danger-border)',
              color: 'var(--danger-text)',
            }}
          >
            <span className="inline-flex items-center gap-2 min-w-0">
              <AlertTriangle className="w-3.5 h-3.5 shrink-0" />
              <span className="truncate">{bannerUpd.stage}</span>
            </span>
            <div className="flex items-center gap-2 shrink-0">
              <Button size="sm" variant="outline" onPress={() => void triggerQuickUpdate()}>
                {t('重试', 'Retry')}
              </Button>
              <Button size="sm" variant="ghost" onPress={() => navigateTo('settings', 'about')}>
                {t('查看详情', 'Details')}
              </Button>
              <Button
                size="sm"
                variant="ghost"
                isIconOnly
                aria-label={t('关闭提示', 'Dismiss')}
                onPress={() => setBannerUpd({ status: 'idle', progress: 0, stage: '' })}
              >
                <X className="w-3.5 h-3.5" />
              </Button>
            </div>
          </div>
        ) : (
          <div className="shrink-0 px-4 py-1.5 bg-[var(--surface-2)] border-b border-[var(--border-strong)] flex flex-wrap items-center justify-between gap-2 text-[12px]">
            <span className="inline-flex items-center gap-2 text-[var(--text)]">
              <Sparkles className="w-3.5 h-3.5 shrink-0 text-emerald-500" />
              <span>
                {t('发现 Panel 新版本 {latest}（当前 {cur}）', 'Panel update available: {latest} (current {cur})', {
                  latest: sysVer?.latest_version || '',
                  cur: verText,
                })}
              </span>
            </span>
            <div className="flex items-center gap-2">
              <Button size="sm" variant="primary" onPress={() => void triggerQuickUpdate()}>
                {t('立即升级', 'Upgrade Now')}
              </Button>
              <Button size="sm" variant="ghost" isIconOnly aria-label={t('忽略提示', 'Dismiss')} onPress={dismissUpdateBanner}>
                <X className="w-3.5 h-3.5" />
              </Button>
            </div>
          </div>
        )
      )}

      {/* Outdated Remote Agent Sync Banner */}
      {!isViewer && !upgradeBannerDismissed && outdatedAgents.length > 0 && (
        <div className="shrink-0 px-4 py-1.5 bg-amber-500/10 border-b border-amber-500/25 flex flex-wrap items-center justify-between gap-2 text-[12px]">
          <span className="inline-flex items-center gap-2 text-amber-700 dark:text-amber-300">
            <AlertTriangle className="w-3.5 h-3.5 shrink-0" />
            {t(
              '检测到 {n} 台在线远程节点版本落后于主控（{v}）',
              '{n} online remote node(s) lag behind master ({v})',
              { n: outdatedAgents.length, v: masterNode?.agent_version || verText },
            )}
          </span>
          <div className="flex items-center gap-2">
            <Button
              size="sm"
              variant="primary"
              isDisabled={upgradingAgents}
              onPress={async () => {
                setUpgradingAgents(true)
                try {
                  await api('/api/v1/nodes/upgrade-all', {
                    method: 'POST',
                    nodeId: 'local',
                    confirm: true,
                    body: JSON.stringify({ only_outdated: true }),
                  })
                  notifyToast(t('已发起落后节点同步升级任务', 'Started outdated node upgrade task'))
                  setUpgradeBannerDismissed(true)
                } finally {
                  setUpgradingAgents(false)
                }
              }}
            >
              {upgradingAgents ? t('升级中...', 'Upgrading...') : t('一键同步升级', 'Sync Upgrade')}
            </Button>
            <Button size="sm" variant="ghost" isIconOnly aria-label={t('忽略提示', 'Dismiss')} onPress={() => setUpgradeBannerDismissed(true)}>
              <X className="w-3.5 h-3.5" />
            </Button>
          </div>
        </div>
      )}

      {/* Main Body */}
      <div className="flex-1 flex min-h-0 relative">
        {/* Left Navigation (Desktop) */}
        <aside
          className={`hidden md:flex shrink-0 border-r border-[var(--border)] bg-[var(--bg-elevated)] flex-col pt-2.5 pb-2 relative overflow-visible transition-all ${
            collapsed ? 'w-16 px-2' : 'w-52 px-2.5'
          }`}
        >
          <nav className="space-y-0.5 flex-1 min-h-0 overflow-y-auto no-scrollbar">
            {(() => {
              const showGroups = !collapsed && !isSimple
              return orderedNavItems.map((item, idx) => {
                const Icon = item.icon
                const active = activeNav === item.key
                const showGroup = showGroups && (idx === 0 || orderedNavItems[idx - 1].groupKey !== item.groupKey)
                const gMeta = NAV_GROUP_MAP[item.groupKey]
                const isGroupClosed = showGroups && Boolean(collapsedGroups[item.groupKey]) && !active
                return (
                  <React.Fragment key={item.key}>
                    {showGroup && (
                      <button
                        type="button"
                        onClick={() => toggleNavGroup(item.groupKey)}
                        className={`w-full flex items-center justify-between px-3 text-[10.5px] font-semibold uppercase tracking-wider text-[var(--text-subtle)] hover:text-[var(--text)] cursor-pointer ${idx > 0 ? 'mt-1.5 pt-1.5 pb-0.5' : 'pb-0.5'}`}
                      >
                        <span>{t(gMeta.labelZh, gMeta.labelEn)}</span>
                        <span className="text-[10px]">{collapsedGroups[item.groupKey] ? '▸' : '▾'}</span>
                      </button>
                    )}
                    {!isGroupClosed && (
                      <button
                        onClick={() => onSelectNav(item.key)}
                        onMouseEnter={() => onPrefetchNav?.(item.key)}
                        onFocus={() => onPrefetchNav?.(item.key)}
                        title={isSimple && item.key === 'network' ? t('工具', 'Tools') : t(item.label, item.labelEn)}
                        className={`w-full flex items-center gap-3 px-3 ${isSimple ? 'py-2.5 text-[14px]' : 'py-1.5 text-[13px]'} leading-5 rounded-xl font-medium transition-all cursor-pointer ${
                          active
                            ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] shadow-sm'
                            : 'text-[var(--text-muted)] hover:text-[var(--text)] hover:bg-[var(--surface-hover)]'
                        }`}
                      >
                        <Icon className={`${isSimple ? 'w-[18px] h-[18px]' : 'w-4 h-4'} shrink-0`} />
                        {!collapsed && (
                          <span className="truncate">
                            {isSimple && item.key === 'network' ? t('工具', 'Tools') : t(item.label, item.labelEn)}
                          </span>
                        )}
                      </button>
                    )}
                  </React.Fragment>
                )
              })
            })()}
          </nav>
          <div className="pt-1 pb-1">
            <button
              type="button"
              onClick={() => setNavCustomizeOpen(true)}
              title={t('自定义左侧菜单（排序/显隐）', 'Customize sidebar menu (reorder/hide)')}
              className={`w-full flex items-center ${collapsed ? 'justify-center py-2' : 'gap-2.5 px-3 py-1.5'} rounded-xl text-[12px] text-[var(--text-subtle)] hover:text-[var(--text)] hover:bg-[var(--surface-hover)] cursor-pointer transition-colors`}
            >
              <SlidersHorizontal className="w-4 h-4 shrink-0" />
              {!collapsed && <span className="truncate">{t('自定义菜单', 'Customize Menu')}</span>}
            </button>
          </div>
          <div ref={accountMenuRef} className="relative pt-1.5 border-t border-[var(--border)]">
            {accountOpen && (
              <div
                className={`absolute bottom-full mb-1.5 z-50 rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)] shadow-xl p-1.5 space-y-0.5 ${
                  collapsed ? 'left-0 w-44' : 'left-0 right-0'
                }`}
              >
                <div className="px-2.5 py-1.5 border-b border-[var(--border)] mb-1 flex items-center justify-between gap-1.5">
                  <span className="mono text-[11px] font-medium truncate">{username}</span>
                  {isViewer && (
                    <Chip size="sm" variant="soft" className="mono text-[9px] px-1.5 h-4 shrink-0">
                      {t('只读', 'VIEWER')}
                    </Chip>
                  )}
                </div>
                <button
                  type="button"
                  onClick={() => {
                    setAccountOpen(false)
                    if (isViewer) navigateTo('settings')
                    else navigateTo('settings', 'sec')
                  }}
                  className="w-full flex items-center gap-2 px-2.5 py-1.5 rounded-lg text-[11px] text-[var(--text-muted)] hover:text-[var(--text)] hover:bg-[var(--surface-hover)] cursor-pointer text-left"
                >
                  <KeyRound className="w-3.5 h-3.5 shrink-0" />
                  <span>{t('修改密码', 'Change Password')}</span>
                </button>
                <button
                  type="button"
                  onClick={() => {
                    setAccountOpen(false)
                    if (isViewer) navigateTo('settings')
                    else navigateTo('settings', 'mfa')
                  }}
                  className="w-full flex items-center gap-2 px-2.5 py-1.5 rounded-lg text-[11px] text-[var(--text-muted)] hover:text-[var(--text)] hover:bg-[var(--surface-hover)] cursor-pointer text-left"
                >
                  <ShieldCheck className="w-3.5 h-3.5 shrink-0" />
                  <span>{t('2FA 与会话', '2FA & Sessions')}</span>
                </button>
                {!isViewer && (
                  <button
                    type="button"
                    onClick={() => {
                      setAccountOpen(false)
                      navigateTo('settings', 'about')
                    }}
                    className="w-full flex items-center justify-between gap-2 px-2.5 py-1.5 rounded-lg text-[11px] text-[var(--text-muted)] hover:text-[var(--text)] hover:bg-[var(--surface-hover)] cursor-pointer text-left"
                  >
                    <span className="flex items-center gap-2 min-w-0">
                      <Info className="w-3.5 h-3.5 shrink-0" />
                      <span className="truncate">{t('更新与关于', 'Updates & About')}</span>
                    </span>
                    {hasUpdate && <span className="w-1.5 h-1.5 rounded-full bg-[var(--text)] shrink-0" />}
                  </button>
                )}
                <div className="border-t border-[var(--border)] my-1" />
                <button
                  type="button"
                  onClick={() => {
                    setAccountOpen(false)
                    onLogout()
                  }}
                  className="w-full flex items-center gap-2 px-2.5 py-1.5 rounded-lg text-[11px] text-[var(--text-muted)] hover:text-[var(--text)] hover:bg-[var(--surface-hover)] cursor-pointer text-left"
                >
                  <LogOut className="w-3.5 h-3.5 shrink-0" />
                  <span>{t('退出登录', 'Sign out')}</span>
                </button>
              </div>
            )}

            {collapsed ? (
              <button
                type="button"
                onClick={() => setAccountOpen((v) => !v)}
                title={`${username} · ${verText}`}
                className="w-full flex items-center justify-center py-2 rounded-lg text-[var(--text-muted)] hover:text-[var(--text)] hover:bg-[var(--surface-hover)] cursor-pointer relative"
              >
                <User className="w-4 h-4 shrink-0" />
                {hasUpdate && <span className="w-1.5 h-1.5 rounded-full bg-[var(--text)] absolute top-1.5 right-2" />}
              </button>
            ) : (
              <div className="space-y-1">
                <button
                  type="button"
                  onClick={() => setAccountOpen((v) => !v)}
                  className="w-full flex items-center justify-between gap-2 px-2.5 py-2 rounded-xl text-[13px] text-[var(--text-muted)] hover:text-[var(--text)] hover:bg-[var(--surface-hover)] cursor-pointer"
                >
                  <span className="flex items-center gap-2 min-w-0">
                    <span className="w-6 h-6 rounded-full bg-[var(--accent-bg)] text-[var(--accent-fg)] text-[11px] font-semibold flex items-center justify-center shrink-0 uppercase">
                      {(username || 'A').slice(0, 1)}
                    </span>
                    <span className="truncate font-medium text-[var(--text)]">{username}</span>
                    {isViewer && (
                      <Chip size="sm" variant="soft" className="mono text-[9px] px-1.5 h-4 shrink-0">
                        {t('只读', 'VIEWER')}
                      </Chip>
                    )}
                  </span>
                  <ChevronsUpDown className="w-3.5 h-3.5 shrink-0 text-[var(--text-subtle)]" />
                </button>
                {isViewer ? (
                  <div className="px-2 pb-0.5 text-[10px] text-[var(--text-subtle)] mono truncate">{verText}</div>
                ) : (
                  <button
                    type="button"
                    onClick={() => navigateTo('settings', 'about')}
                    title={
                      hasUpdate
                        ? t('发现新版本 {v}', 'Update available: {v}', { v: sysVer?.latest_version || '' })
                        : t('查看版本与更新', 'Version & Updates')
                    }
                    className="w-full px-2 py-0.5 rounded flex items-center justify-between text-[10px] text-[var(--text-subtle)] hover:text-[var(--text)] mono cursor-pointer"
                  >
                    <span className="truncate">{verText}</span>
                    {hasUpdate && <span className="w-1.5 h-1.5 rounded-full bg-[var(--text)] shrink-0" />}
                  </button>
                )}
              </div>
            )}
          </div>
        </aside>

        {/* Mobile Slide-Over Navigation Drawer */}
        {mobileNavOpen && (
          <div
            className="fixed inset-0 z-50 md:hidden flex bg-black/45 backdrop-blur-[2px]"
            onClick={(e) => {
              if (e.target === e.currentTarget) setMobileNavOpen(false)
            }}
          >
            <aside className="w-72 max-w-[85vw] h-full bg-[var(--bg-elevated)] border-r border-[var(--border)] flex flex-col shadow-2xl">
              <div className="h-12 px-3.5 border-b border-[var(--border)] flex items-center justify-between">
                <div className="flex items-center gap-2 font-semibold tracking-wider text-[13px]">
                  <PanelLogo size={24} />
                  <span>PANEL</span>
                </div>
                <Button size="sm" variant="outline" isIconOnly onPress={() => setMobileNavOpen(false)} aria-label={t('关闭菜单', 'Close menu')}>
                  <X className="w-3.5 h-3.5" />
                </Button>
              </div>
              <div className="px-3 py-2.5 border-b border-[var(--border)]">
                <div className="text-[10px] uppercase tracking-wider text-[var(--text-subtle)] mb-1">{t('当前管理节点', 'Active Node')}</div>
                <div className="flex items-center gap-1.5">
                  <HeroSelect
                    size="sm"
                    className="flex-1"
                    ariaLabel={t('当前管理节点', 'Active Node')}
                    value={currentNode}
                    onChange={switchNode}
                    options={nodes.map((n) => ({
                      value: n.id,
                      label: `${n.status === 'online' ? '●' : '○'} ${n.name} (${n.public_ip || n.id})`,
                    }))}
                  />
                  {!isViewer && (
                    <Button
                      size="sm"
                      variant="outline"
                      isIconOnly
                      className="h-7 w-7 min-w-7 shrink-0"
                      onPress={() => {
                        setMobileNavOpen(false)
                        openRename(currentNode)
                      }}
                      aria-label={t('自定义节点名称', 'Rename node')}
                    >
                      <Pencil className="w-3.5 h-3.5" />
                    </Button>
                  )}
                </div>
              </div>
              <nav className="flex-1 overflow-y-auto px-2.5 py-2 space-y-0.5">
                {orderedNavItems.map((item, idx) => {
                  const Icon = item.icon
                  const active = activeNav === item.key
                  const showGroup = !isSimple && (idx === 0 || orderedNavItems[idx - 1].group !== item.group)
                  return (
                    <React.Fragment key={item.key}>
                      {showGroup && (
                        <div className={`px-3 text-[11px] font-semibold uppercase tracking-wider text-[var(--text-subtle)] ${idx > 0 ? 'pt-3 pb-1' : 'pb-1'}`}>
                          {t(item.group)}
                        </div>
                      )}
                      <button
                        onClick={() => {
                          onSelectNav(item.key)
                          setMobileNavOpen(false)
                        }}
                        onTouchStart={() => onPrefetchNav?.(item.key)}
                        className={`w-full flex items-center gap-3 px-3 py-2.5 rounded-xl text-[14px] font-medium transition-all cursor-pointer ${
                          active
                            ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] shadow-sm'
                            : 'text-[var(--text-muted)] hover:text-[var(--text)] hover:bg-[var(--surface-hover)]'
                        }`}
                      >
                        <Icon className="w-[18px] h-[18px] shrink-0" />
                        <span className="truncate">
                          {isSimple && item.key === 'network' ? t('工具', 'Tools') : t(item.label, item.labelEn)}
                        </span>
                      </button>
                    </React.Fragment>
                  )
                })}
              </nav>
              <div className="border-t border-[var(--border)] p-3 space-y-2.5 pb-safe">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-[12px] text-[var(--text-muted)]">{t('使用模式', 'Mode')}</span>
                  <HeroTabs
                    value={uiMode}
                    onChange={(k) => setUiMode(k as 'simple' | 'geek')}
                    items={[
                      { key: 'simple', label: t('小白', 'Simple') },
                      { key: 'geek', label: t('极客', 'Geek') },
                    ]}
                  />
                </div>
                <Button
                  size="sm"
                  variant="outline"
                  className="w-full"
                  onPress={() => {
                    setMobileNavOpen(false)
                    setNavCustomizeOpen(true)
                  }}
                >
                  <SlidersHorizontal className="w-3.5 h-3.5 mr-1.5" />
                  {t('自定义左侧菜单', 'Customize Menu')}
                </Button>
                <div className="flex items-center justify-between gap-2">
                  <span className="text-[11px] text-[var(--text-muted)]">{t('语言', 'Language')}</span>
                  <HeroTabs
                    value={lang}
                    onChange={(k) => setLang(k as 'zh' | 'en')}
                    items={[
                      { key: 'zh', label: '中文' }, // i18n-ignore: language name
                      { key: 'en', label: 'EN' },
                    ]}
                  />
                </div>
                <div className="flex items-center justify-between gap-2">
                  <span className="text-[11px] text-[var(--text-muted)]">{t('界面皮肤', 'Theme')}</span>
                  <HeroTabs
                    value={skin}
                    onChange={(k) => onToggleSkin(k as 'white' | 'black')}
                    items={[
                      { key: 'white', label: t('纯白', 'Light') },
                      { key: 'black', label: t('纯黑', 'Dark') },
                    ]}
                  />
                </div>
                <div className="flex items-center justify-between gap-2 pt-1 border-t border-[var(--border)]">
                  <div className="flex items-center gap-1.5 min-w-0">
                    <button
                      type="button"
                      onClick={() => {
                        setMobileNavOpen(false)
                        if (isViewer) navigateTo('settings')
                        else navigateTo('settings', 'mfa')
                      }}
                      className="inline-flex items-center gap-1.5 min-w-0 hover:text-[var(--text)] cursor-pointer"
                    >
                      <span className="mono text-[11px] text-[var(--text-subtle)] truncate">{username}</span>
                      {isViewer && (
                        <Chip size="sm" variant="soft" className="mono text-[9px] px-1.5 h-4 shrink-0">
                          {t('只读', 'VIEWER')}
                        </Chip>
                      )}
                    </button>
                    {isViewer ? (
                      <span className="mono text-[10px] text-[var(--text-subtle)] shrink-0">· {verText}</span>
                    ) : (
                      <button
                        type="button"
                        onClick={() => {
                          setMobileNavOpen(false)
                          navigateTo('settings', 'about')
                        }}
                        className="inline-flex items-center gap-1 mono text-[10px] text-[var(--text-subtle)] hover:text-[var(--text)] shrink-0 cursor-pointer"
                      >
                        <span>· {verText}</span>
                        {hasUpdate && <span className="w-1.5 h-1.5 rounded-full bg-[var(--text)]" />}
                      </button>
                    )}
                  </div>
                  <Button size="sm" variant="outline" onPress={onLogout}>
                    <LogOut className="w-3.5 h-3.5" />
                    <span>{t('退出', 'Sign out')}</span>
                  </Button>
                </div>
              </div>
            </aside>
          </div>
        )}

        {/* Active View Content — Full-Viewport Workspace Canvas */}
        <main className="flex-1 min-w-0 min-h-0 flex flex-col overflow-y-auto md:overflow-hidden p-4 sm:p-5 lg:p-6 bg-[var(--bg)]">
          <div className="max-w-[1600px] mx-auto w-full h-full flex flex-col min-h-0">{children}</div>
        </main>

        <AiDrawer
          open={aiOpen}
          onClose={() => setAiOpen(false)}
          navKey={activeNav}
          navLabel={navLabel}
          isViewer={isViewer}
          externalPrompt={aiExternalPrompt}
          onClearExternalPrompt={onClearAiPrompt}
        />

        <TasksDrawer
          open={tasksOpen}
          onClose={() => setTasksOpen(false)}
          tasks={tasks}
          setTasks={setTasks}
          isViewer={isViewer}
          onRefresh={loadNodesAndTasks}
          onTriggerAI={onTriggerAI}
        />
      </div>

      {/* Mobile Bottom Quick Navigation Bar */}
      <nav className="md:hidden shrink-0 border-t border-[var(--border)] bg-[var(--bg-elevated)] grid grid-cols-5 px-1 pt-1.5 pb-safe">
        {mobileBottomItems.map((item) => {
          const Icon = item.icon
          const active = activeNav === item.key
          return (
            <button
              key={item.key}
              onClick={() => onSelectNav(item.key)}
              onTouchStart={() => onPrefetchNav?.(item.key)}
              className={`flex flex-col items-center justify-center gap-0.5 py-1 rounded-lg text-[10px] transition-colors cursor-pointer ${
                active ? 'text-[var(--text)] font-semibold' : 'text-[var(--text-subtle)]'
              }`}
            >
              <Icon className="w-4 h-4" />
              <span>{t(item.label)}</span>
            </button>
          )
        })}
        <button
          onClick={() => setMobileNavOpen(true)}
          className={`flex flex-col items-center justify-center gap-0.5 py-1 rounded-lg text-[10px] transition-colors cursor-pointer ${
            !mobileBottomItems.some((i) => i.key === activeNav)
              ? 'text-[var(--text)] font-semibold'
              : 'text-[var(--text-subtle)]'
          }`}
        >
          <Menu className="w-4 h-4" />
          <span>{t('更多', 'More')}</span>
        </button>
      </nav>

      {/* Ctrl+K Command Palette */}
      {cmdOpen && (
        <Modal
          title={t('快速跳转模块与功能', 'Quick Jump')}
          onClose={() => {
            setCmdOpen(false)
            setCmdIdx(0)
          }}
          widthClass="max-w-lg"
        >
          <div className="space-y-3">
            <div className="flex items-center gap-2 border-b border-[var(--border)] pb-2.5">
              <Search className="w-4 h-4 text-[var(--text-subtle)] shrink-0" />
              <Input
                className="flex-1 h-10 text-[14px] border-none shadow-none bg-transparent"
                placeholder={t('搜模块 / 功能 / 节点 (WireGuard, 月流量, BBR, 防爆破, cloudflared...)', 'Search module, feature or node (WireGuard, Traffic, BBR, SSH Guard...)')}
                value={cmdQuery}
                onChange={(e) => setCmdQuery(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'ArrowDown') {
                    e.preventDefault()
                    setCmdIdx((i) => (filteredCmds.length ? (i + 1) % filteredCmds.length : 0))
                  } else if (e.key === 'ArrowUp') {
                    e.preventDefault()
                    setCmdIdx((i) => (filteredCmds.length ? (i - 1 + filteredCmds.length) % filteredCmds.length : 0))
                  } else if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
                    e.preventDefault()
                    if (filteredCmds[cmdIdx]) runCmdItem(filteredCmds[cmdIdx])
                  }
                }}
                autoFocus
              />
            </div>
            <div ref={cmdListRef} className="max-h-80 overflow-y-auto space-y-0.5">
              {filteredCmds.length === 0 && (
                <div className="py-8 text-center text-[12px] text-[var(--text-subtle)] mono">
                  {t('无匹配功能', 'No matching results')}
                </div>
              )}
              {filteredCmds.map((item, idx) => (
                <button
                  key={item.id}
                  data-cmd-active={idx === cmdIdx ? 'true' : undefined}
                  onMouseEnter={() => setCmdIdx(idx)}
                  onClick={() => runCmdItem(item)}
                  className={`w-full flex items-center justify-between px-3 py-2 rounded-lg text-[12px] cursor-pointer text-left ${
                    idx === cmdIdx ? 'bg-[var(--surface-hover)] text-[var(--text)]' : 'hover:bg-[var(--surface-hover)]'
                  }`}
                >
                  <span className="font-medium truncate">{t(item.titleZh, item.titleEn)}</span>
                  <span className="mono text-[11px] text-[var(--text-subtle)] shrink-0 ml-2">{item.subLabel}</span>
                </button>
              ))}
            </div>
            <div className="border-t border-[var(--border)] pt-2 flex flex-wrap items-center justify-between gap-2 text-[10px] text-[var(--text-subtle)] mono">
              <span>{t('↑↓ 选择 · Enter 跳转 · Esc 关闭', '↑↓ Navigate · Enter Open · Esc Close')}</span>
              <span>
                {t('已显示 {shown} / 共 {total} 项', 'Showing {shown} / {total}', {
                  shown: filteredCmds.length,
                  total: matchedCmds.length,
                })}
                {matchedCmds.length > filteredCmds.length ? t('，输入关键词筛选', ', type to filter') : ''}
              </span>
            </div>
          </div>
        </Modal>
      )}
      {/* Rename Node Modal */}
      {renameTarget && (
        <Modal
          title={t('自定义节点名称', 'Rename Node')}
          onClose={() => !renaming && setRenameTarget(null)}
          widthClass="max-w-sm"
        >
          <div className="space-y-3">
            <p className="text-[11px] text-[var(--text-muted)]">
              {t('仅修改面板显示名称，不会更改系统主机名。', 'Only changes the display name in Panel; does not alter the OS hostname.')}
            </p>
            <Input
              className="h-8 w-full mono"
              maxLength={64}
              autoFocus
              placeholder={t('输入新的节点名称', 'Enter node name')}
              value={renameVal}
              onChange={(e) => setRenameVal(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
                  e.preventDefault()
                  submitRename()
                }
              }}
            />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" isDisabled={renaming} onPress={() => setRenameTarget(null)}>
                {t('取消', 'Cancel')}
              </Button>
              <Button size="sm" variant="primary" isDisabled={renaming || !renameVal.trim()} onPress={submitRename}>
                {t('保存', 'Save')}
              </Button>
            </div>
          </div>
        </Modal>
      )}
      <NavCustomizeModal
        open={navCustomizeOpen}
        onClose={() => setNavCustomizeOpen(false)}
        mode={uiMode}
        allItems={visibleNavItems}
        prefs={navPrefs}
        onChange={setNavPrefs}
        onReset={resetNavPrefs}
      />
    </div>
  )
}
