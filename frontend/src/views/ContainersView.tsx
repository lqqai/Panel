import { Suspense, lazy, useEffect, useRef, useState } from 'react'
import { Button, Input, Label, Spinner, TextArea } from '@heroui/react'
import { Box, RefreshCw } from 'lucide-react'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import { api, copyText, getCached, wsURL } from '../lib/api'
import { useVisibilityInterval } from '../hooks/useVisibilityInterval'
import { useI18n } from '../lib/i18n'
import { useUiMode } from '../lib/uiMode'
import { useHashSubTab, useHashTab } from '../lib/nav'
import { usePlugins } from '../lib/plugins'
import { ComposeLogsModal } from '../components/containers/ComposeLogsModal'
import { RegistryWebhooksModal } from '../components/containers/RegistryWebhooksModal'
import { ContainerAuxModals } from '../components/containers/ContainerAuxModals'
import { DockerComposeTab } from '../components/containers/DockerComposeTab'
import { SimpleAppsCenter } from '../components/containers/SimpleAppsCenter'
import { CodeEditor } from '../components/CodeEditor'
import { ContainerWatchModal, ContainerWatchPolicyItem } from '../components/containers/ContainerWatchModal'
import { parsePrimaryHostPort } from '../lib/simpleHelpers'
import {
  DEFAULT_CONTAINER_COMPOSE_YAML,
  composeYAMLToSpec,
  specToComposeYAML,
} from '../components/containers/composeSpecCodec'
import { DockerImagesTab, DockerNetworksTab, DockerVolumesTab } from '../components/containers/DockerResourcesTabs'
import { RuntimeDetailsModal } from '../components/orchestrators/RuntimeDetailsModal'
import { useRuntimeInfo } from '../components/orchestrators/useRuntimeInfo'
import { runtimeDisplayName, visibleOrchestratorTabs } from '../components/orchestrators/orchestratorHelpers'
import { AppStore } from './AppStore'

const SwarmTab = lazy(() => import('../components/orchestrators/SwarmTab').then((m) => ({ default: m.SwarmTab })))
const K3sTab = lazy(() => import('../components/orchestrators/K3sTab').then((m) => ({ default: m.K3sTab })))
const GitDeployTab = lazy(() => import('../components/containers/GitDeployTab').then((m) => ({ default: m.GitDeployTab })))
import { ContainerFilesModal } from '../components/containers/ContainerFilesModal'
import { ContainerMetricsModal } from '../components/containers/ContainerMetricsModal'
import {
  ConfirmDialog,
  EmptyBox,
  HeroCheckbox,
  HeroSelect,
  HeroTabs,
  LoadingCard,
  Modal,
  PageShell,
  PageToolbar,
  StatusDot,
  ViewportCard,
  useConfirmDialog,
} from '../components/UiPrimitives'

import {
  AppTemplate,
  ComposeStack,
  ContainerExtraHostSpec,
  ContainerInspectResp,
  ContainerItem,
  ContainerMountSpec,
  ContainerNetworkSpec,
  ContainerPortSpec,
  ContainerSpec,
  ContainerStatItem,
  ContainerUpdateItem,
  ImageItem,
  NetworkItem,
  RegistryItem,
  VolumeItem,
  formatShellArgs,
  isPurgeableMount,
  labelsToLines,
  linesToLabels,
  nextCloneName,
  splitShellArgs,
} from '../components/containers/containerHelpers'

export function ContainersView({
  toast,
  skin = 'white',
  role = 'admin',
  onAskAI,
}: {
  toast: (m: string, err?: boolean) => void
  skin?: 'white' | 'black'
  role?: 'admin' | 'viewer'
  onAskAI?: (prompt: string) => void
}) {
  const isViewer = role === 'viewer'
  const { isSimple, setMode } = useUiMode()
  const { isEnabled: isPluginEnabled } = usePlugins()
  const { lang, t } = useI18n()
  const { confirm, confirmDialog } = useConfirmDialog()
  type ContainersResp = { installed: boolean; items: ContainerItem[] }
  const cachedC = getCached<ContainersResp>('/api/v1/docker/containers')

  const [tab, setTab] = useHashTab<'containers' | 'apps' | 'compose' | 'resources' | 'deploy' | 'swarm' | 'k3s'>('containers', [
    'containers',
    'apps',
    'compose',
    'resources',
    'deploy',
    'swarm',
    'k3s',
  ])
  const [selectedIds, setSelectedIds] = useState<string[]>([])
  const [quotaTarget, setQuotaTarget] = useState<ContainerItem | null>(null)
  const [quotaCPUs, setQuotaCPUs] = useState('0')
  const [quotaMemMB, setQuotaMemMB] = useState('0')
  const [filesTarget, setFilesTarget] = useState<ContainerItem | null>(null)
  const [metricsTarget, setMetricsTarget] = useState<ContainerItem | null>(null)
  const { info: rtInfo, reload: reloadRtInfo } = useRuntimeInfo()
  const [rtModalOpen, setRtModalOpen] = useState(false)
  const [webhooksOpen, setWebhooksOpen] = useState(false)
  const rawOrchTabs = visibleOrchestratorTabs(rtInfo)
  const orchTabs = {
    swarm: rawOrchTabs.swarm && isPluginEnabled('orchestrator_swarm'),
    k3s: rawOrchTabs.k3s && isPluginEnabled('orchestrator_k3s'),
  }
  useEffect(() => {
    if ((tab === 'swarm' && !orchTabs.swarm) || (tab === 'k3s' && !orchTabs.k3s)) {
      setTab('containers')
    }
  }, [rtInfo, orchTabs.swarm, orchTabs.k3s, tab, setTab])
  const [resTab, setResTab] = useHashSubTab<'images' | 'volumes' | 'networks'>('images', ['images', 'volumes', 'networks'])
  const [loaded, setLoaded] = useState(() => Boolean(cachedC))
  const [installed, setInstalled] = useState(() => cachedC?.installed ?? true)
  const [installingDocker, setInstallingDocker] = useState(false)
  const [containers, setContainers] = useState<ContainerItem[]>(() => cachedC?.items || [])
  const [, setTemplates] = useState<AppTemplate[]>(() => getCached<AppTemplate[]>('/api/v1/apps/templates') || [])
  const [stacks, setStacks] = useState<ComposeStack[]>(() => getCached<ComposeStack[]>('/api/v1/docker/stacks') || [])
  const [images, setImages] = useState<ImageItem[]>(() => getCached<ImageItem[]>('/api/v1/docker/images') || [])
  const [volumes, setVolumes] = useState<VolumeItem[]>([])
  const [networks, setNetworks] = useState<NetworkItem[]>([])
  const [registries, setRegistries] = useState<RegistryItem[]>(() => (isViewer ? [] : getCached<RegistryItem[]>('/api/v1/docker/registries') || []))

  const [pullModal, setPullModal] = useState(false)
  const [pullRef, setPullRef] = useState('nginx:alpine')
  const imgImportRef = useRef<HTMLInputElement>(null)
  const [volModal, setVolModal] = useState(false)
  const [volName, setVolName] = useState('')
  const [netModal, setNetModal] = useState(false)
  const [netName, setNetName] = useState('')
  const [netDriver, setNetDriver] = useState('bridge')
  const [netSubnet, setNetSubnet] = useState('')
  const [netGateway, setNetGateway] = useState('')
  const [tplModal, setTplModal] = useState(false)
  const [tplName, setTplName] = useState('')
  const [tplCategory, setTplCategory] = useState('自定义') // i18n-ignore: stored category value, translated on display
  const [tplYaml, setTplYaml] = useState('')
  const [tplSyncModal, setTplSyncModal] = useState(false)
  const [tplSyncURL, setTplSyncURL] = useState('')
  const [tplSyncing, setTplSyncing] = useState(false)
  const [stackLogsTarget, setStackLogsTarget] = useState<string | null>(null)

  // Compose editor state
  const [stackName, setStackName] = useState('edge-gateway')
  const [composeYaml, setComposeYaml] = useState(
    `services:\n  app:\n    image: nginx:alpine\n    container_name: edge-gateway\n    restart: unless-stopped\n    ports:\n      - "8080:80"\n    env_file:\n      - .env\n`,
  )
  const [envText, setEnvText] = useState('TZ=Asia/Shanghai\nAPI_KEY=changeme\n')

  // Create / Edit / Clone container modal
  const [createOpen, setCreateOpen] = useState(false)
  const [modalMode, setModalMode] = useState<'create' | 'edit' | 'clone'>('create')
  const [editTarget, setEditTarget] = useState<ContainerItem | null>(null)
  const [editWasAutoRemove, setEditWasAutoRemove] = useState(false)
  const [inspectingKey, setInspectingKey] = useState('')
  const [submittingContainer, setSubmittingContainer] = useState(false)
  const [formTab, setFormTab] = useState<'net' | 'mounts' | 'hosts' | 'cmd' | 'res' | 'env' | 'restart'>('net')
  const [dockerRunInput, setDockerRunInput] = useState('')
  const [cName, setCName] = useState('')
  const [cImage, setCImage] = useState('')
  const [cForcePull, setCForcePull] = useState(false)
  const [cAutoRemove, setCAutoRemove] = useState(false)
  const [cPublishAll, setCPublishAll] = useState(false)
  const [cPorts, setCPorts] = useState<ContainerPortSpec[]>([])
  const [cNetworks, setCNetworks] = useState<ContainerNetworkSpec[]>([
    { network: 'bridge', mac_address: '', ipv4: '', ipv6: '' },
  ])
  const [cMounts, setCMounts] = useState<ContainerMountSpec[]>([])
  const [cHosts, setCHosts] = useState<ContainerExtraHostSpec[]>([])
  const [cCmd, setCCmd] = useState('')
  const [cEntry, setCEntry] = useState('')
  const [cWorkDir, setCWorkDir] = useState('')
  const [cUser, setCUser] = useState('')
  const [cTTY, setCTTY] = useState(false)
  const [cStdin, setCStdin] = useState(false)
  const [cPrivileged, setCPrivileged] = useState(false)
  const [cCpu, setCCpu] = useState(0)
  const [cMemMB, setCMemMB] = useState(0)
  const [cEnvLines, setCEnvLines] = useState('')
  const [cLabelsLines, setCLabelsLines] = useState('')
  const [cRestart, setCRestart] = useState('unless-stopped')
  const [cPurgeMounts, setCPurgeMounts] = useState<string[]>([])
  const [cExtraSpec, setCExtraSpec] = useState<{
    cap_add?: string[]
    devices?: string[]
    gpus?: string
    cpu_shares?: number
    shm_size_bytes?: number
  }>({})
  const [editorMode, setEditorMode] = useState<'form' | 'yaml'>(() => {
    try {
      return localStorage.getItem('panel_container_editor_mode') === 'yaml' ? 'yaml' : 'form'
    } catch {
      return 'form'
    }
  })
  const [cYamlText, setCYamlText] = useState(DEFAULT_CONTAINER_COMPOSE_YAML)
  const [cYamlError, setCYamlError] = useState('')
  const [cYamlExtraServices, setCYamlExtraServices] = useState(0)
  const [composePurge, setComposePurge] = useState(false)

  // Logs & Exec & Confirm & Mirrors
  const [logsModal, setLogsModal] = useState<{ title: string; text: string; containerId?: string } | null>(null)
  const logsWSRef = useRef<WebSocket | null>(null)
  const [execTarget, setExecTarget] = useState<ContainerItem | null>(null)
  const execTermRef = useRef<HTMLDivElement>(null)
  const [delTarget, setDelTarget] = useState<ContainerItem | null>(null)
  const [statsMap, setStatsMap] = useState<Record<string, ContainerStatItem>>({})
  const [updateMap, setUpdateMap] = useState<Record<string, ContainerUpdateItem>>({})
  const [checkingUpdates, setCheckingUpdates] = useState(false)
  const [upgradingId, setUpgradingId] = useState('')
  const [watchOpen, setWatchOpen] = useState(false)
  const [watchPolicies, setWatchPolicies] = useState<Record<string, ContainerWatchPolicyItem>>({})
  const [watchIntervalHrs, setWatchIntervalHrs] = useState(24)
  const [linkedSites, setLinkedSites] = useState<{ id: string; name: string; domains: string[]; proxy_target?: string; https_enabled: boolean }[]>([])
  const [portSyncPrompt, setPortSyncPrompt] = useState<{ siteId: string; domain: string; oldTarget: string; newTarget: string } | null>(null)
  const refreshingStatusRef = useRef(false)
  const burstTimersRef = useRef<number[]>([])
  const [stackDelName, setStackDelName] = useState<string | null>(null)
  const [appInstTpl, setAppInstTpl] = useState<AppTemplate | null>(null)
  const [appInstName, setAppInstName] = useState('')
  const [appInstEnv, setAppInstEnv] = useState('TZ=Asia/Shanghai\n')
  const [appInstPurge, setAppInstPurge] = useState(false)
  const [mirrorsOpen, setMirrorsOpen] = useState(false)
  const [mirrorsText, setMirrorsText] = useState('')

  const openMirrorsModal = async () => {
    setMirrorsOpen(true)
    try {
      const res = await api<{ mirrors?: string[] }>('/api/v1/docker/mirrors', { silentError: true })
      setMirrorsText((res?.mirrors || []).join('\n'))
    } catch {
      // keep existing textarea text on error
    }
  }
  const [editingRegId, setEditingRegId] = useState('')
  const [regUrl, setRegUrl] = useState('')
  const [regUser, setRegUser] = useState('')
  const [regPass, setRegPass] = useState('')

  const load = async () => {
    try {
      const cRes = await api<ContainersResp>('/api/v1/docker/containers')
      setInstalled(cRes.installed)
      setContainers(cRes.items || [])
      setLoaded(true)
      if (cRes.installed) {
        api<ImageItem[]>('/api/v1/docker/images', { silentError: true }).then((d) => setImages(d || [])).catch(() => {})
        api<VolumeItem[]>('/api/v1/docker/volumes', { silentError: true }).then((d) => setVolumes(d || [])).catch(() => {})
        api<NetworkItem[]>('/api/v1/docker/networks', { silentError: true }).then((d) => setNetworks(d || [])).catch(() => {})
        api<ContainerStatItem[]>('/api/v1/docker/stats', { silentError: true })
          .then((list) => {
            const mp: Record<string, ContainerStatItem> = {}
            for (const st of list || []) {
              if (st.id) mp[st.id] = st
              if (st.name) mp[st.name] = st
            }
            setStatsMap(mp)
          })
          .catch(() => {})
      }
      api<AppTemplate[]>('/api/v1/apps/templates', { silentError: true }).then((d) => setTemplates(d || [])).catch(() => {})
      api<ComposeStack[]>('/api/v1/docker/stacks', { silentError: true }).then((d) => setStacks(d || [])).catch(() => {})
      api<{ items?: { id: string; name: string; domains: string[]; proxy_target?: string; https_enabled: boolean }[] }>('/api/v1/websites', { silentError: true })
        .then((res) => setLinkedSites(Array.isArray(res?.items) ? res.items : []))
        .catch(() => {})
      if (!isViewer) {
        api<RegistryItem[]>('/api/v1/docker/registries', { silentError: true }).then((d) => setRegistries(d || [])).catch(() => {})
        api<{ items?: ContainerWatchPolicyItem[]; interval_hours?: number }>('/api/v1/docker/watch-policies', { silentError: true })
          .then((res) => {
            const mp: Record<string, ContainerWatchPolicyItem> = {}
            for (const it of res?.items || []) mp[it.container_name] = it
            setWatchPolicies(mp)
            if (res?.interval_hours) setWatchIntervalHrs(res.interval_hours)
          })
          .catch(() => {})
      }
    } catch (e) {
      setLoaded(true)
      toast(e instanceof Error ? e.message : String(e), true)
    }
  }

  useEffect(() => {
    load()
    const openRegFromNav = () => {
      if (!isViewer && sessionStorage.getItem('panel:open-docker-registries') === '1') {
        sessionStorage.removeItem('panel:open-docker-registries')
        openMirrorsModal()
      }
    }
    openRegFromNav()
    const onNode = () => {
      clearBurstTimers()
      setUpdateMap({})
      load()
    }
    const onTaskDone = () => {
      setInstallingDocker(false)
      load()
    }
    window.addEventListener('panel:node-changed', onNode)
    window.addEventListener('panel:task-finished', onTaskDone)
    window.addEventListener('panel:open-docker-registries', openRegFromNav)
    return () => {
      clearBurstTimers()
      window.removeEventListener('panel:node-changed', onNode)
      window.removeEventListener('panel:task-finished', onTaskDone)
      window.removeEventListener('panel:open-docker-registries', openRegFromNav)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const clearBurstTimers = () => {
    for (const id of burstTimersRef.current) {
      window.clearTimeout(id)
    }
    burstTimersRef.current = []
  }

  const refreshStatusOnly = async () => {
    if (refreshingStatusRef.current) return
    refreshingStatusRef.current = true
    try {
      const cRes = await api<ContainersResp>('/api/v1/docker/containers', { silentError: true })
      setInstalled(cRes.installed)
      setContainers(cRes.items || [])
      if (cRes.installed) {
        api<ContainerStatItem[]>('/api/v1/docker/stats', { silentError: true })
          .then((list) => {
            const mp: Record<string, ContainerStatItem> = {}
            for (const st of list || []) {
              if (st.id) mp[st.id] = st
              if (st.name) mp[st.name] = st
            }
            setStatsMap(mp)
          })
          .catch(() => {})
      }
    } catch {
      // ignore transient background poll failures
    } finally {
      refreshingStatusRef.current = false
    }
  }

  const scheduleBurstRefresh = () => {
    clearBurstTimers()
    for (const delay of [1000, 3000, 6000]) {
      const id = window.setTimeout(() => {
        void refreshStatusOnly()
      }, delay)
      burstTimersRef.current.push(id)
    }
  }

  const hasTransitionalContainer = containers.some((c) => {
    const st = (c.status || '').toLowerCase()
    const state = (c.state || '').toLowerCase()
    return (
      state === 'restarting' ||
      state === 'created' ||
      st.includes('starting') ||
      st.includes('restarting') ||
      st.includes('less than a second')
    )
  })

  const pollIntervalMs =
    loaded && installed && tab === 'containers' && !execTarget
      ? hasTransitionalContainer
        ? 2000
        : 5000
      : null

  useVisibilityInterval(() => {
    void refreshStatusOnly()
  }, pollIntervalMs)

  const resetContainerForm = () => {
    setDockerRunInput('')
    setCName('')
    setCImage('')
    setCForcePull(false)
    setCAutoRemove(false)
    setCPublishAll(false)
    setCPorts([])
    setCNetworks([{ network: 'bridge', mac_address: '', ipv4: '', ipv6: '' }])
    setCMounts([])
    setCHosts([])
    setCCmd('')
    setCEntry('')
    setCWorkDir('')
    setCUser('')
    setCTTY(false)
    setCStdin(false)
    setCPrivileged(false)
    setCCpu(0)
    setCMemMB(0)
    setCEnvLines('')
    setCLabelsLines('')
    setCRestart('unless-stopped')
    setCPurgeMounts([])
    setCExtraSpec({})
    setCYamlText(DEFAULT_CONTAINER_COMPOSE_YAML)
    setCYamlError('')
    setCYamlExtraServices(0)
    setEditWasAutoRemove(false)
  }

  const buildFormSpec = (): ContainerSpec => ({
    name: cName.trim(),
    image: cImage.trim(),
    force_pull: cForcePull,
    auto_remove: cAutoRemove,
    publish_all_ports: cPublishAll,
    ports: cPorts,
    networks: cNetworks.filter((n) => n.network),
    mounts: cMounts.filter((m) => m.target),
    extra_hosts: cHosts.filter((h) => h.hostname && h.ip),
    entrypoint: splitShellArgs(cEntry),
    command: splitShellArgs(cCmd),
    working_dir: cWorkDir.trim(),
    user: cUser.trim(),
    open_stdin: cStdin,
    tty: cTTY,
    privileged: cPrivileged,
    resources: {
      nano_cpus: Math.round(cCpu * 1e9),
      cpu_shares: cExtraSpec.cpu_shares || 0,
      memory_bytes: Math.round(cMemMB * 1024 * 1024),
      shm_size_bytes: cExtraSpec.shm_size_bytes || 0,
    },
    env: cEnvLines
      .split('\n')
      .map((s) => s.trim())
      .filter(Boolean),
    labels: linesToLabels(cLabelsLines),
    restart_policy: { name: cRestart, maximum_retry_count: cRestart === 'on-failure' ? 3 : 0 },
    cap_add: cExtraSpec.cap_add,
    devices: cExtraSpec.devices,
    gpus: cExtraSpec.gpus,
  })

  const applySpecToForm = (spec: Partial<ContainerSpec>) => {
    setCName(spec.name || '')
    setCImage(spec.image || '')
    setCForcePull(Boolean(spec.force_pull))
    setCAutoRemove(Boolean(spec.auto_remove))
    setCPublishAll(Boolean(spec.publish_all_ports))
    setCPorts(Array.isArray(spec.ports) ? spec.ports : [])
    setCNetworks(
      Array.isArray(spec.networks) && spec.networks.length > 0
        ? spec.networks
        : [{ network: 'bridge', mac_address: '', ipv4: '', ipv6: '' }],
    )
    setCMounts(Array.isArray(spec.mounts) ? spec.mounts : [])
    setCHosts(Array.isArray(spec.extra_hosts) ? spec.extra_hosts : [])
    setCEntry(formatShellArgs(spec.entrypoint))
    setCCmd(formatShellArgs(spec.command))
    setCWorkDir(spec.working_dir || '')
    setCUser(spec.user || '')
    setCTTY(Boolean(spec.tty))
    setCStdin(Boolean(spec.open_stdin))
    setCPrivileged(Boolean(spec.privileged))
    const nano = Number(spec.resources?.nano_cpus || 0)
    const mem = Number(spec.resources?.memory_bytes || 0)
    setCCpu(nano > 0 ? Number((nano / 1e9).toFixed(2)) : 0)
    setCMemMB(mem > 0 ? Math.round(mem / (1024 * 1024)) : 0)
    setCEnvLines(Array.isArray(spec.env) ? spec.env.join('\n') : '')
    setCLabelsLines(labelsToLines(spec.labels))
    setCRestart(spec.restart_policy?.name || 'unless-stopped')
    setCExtraSpec({
      cap_add: spec.cap_add,
      devices: spec.devices,
      gpus: spec.gpus,
      cpu_shares: spec.resources?.cpu_shares,
      shm_size_bytes: spec.resources?.shm_size_bytes,
    })
    if ((spec.image || '').trim()) {
      setCYamlText(specToComposeYAML(spec as ContainerSpec))
    }
    setCYamlError('')
  }

  const switchEditorMode = (nextMode: 'form' | 'yaml') => {
    if (nextMode === editorMode) return
    if (nextMode === 'yaml') {
      const formSpec = buildFormSpec()
      setCYamlText(formSpec.image ? specToComposeYAML(formSpec) : DEFAULT_CONTAINER_COMPOSE_YAML)
      setCYamlError('')
      setCYamlExtraServices(0)
      setEditorMode('yaml')
      try { localStorage.setItem('panel_container_editor_mode', 'yaml') } catch { /* ignore */ }
      return
    }
    const res = composeYAMLToSpec(cYamlText, buildFormSpec())
    if (res.error || !res.spec) {
      const msg = res.error || t('Compose YAML 解析失败', 'Failed to parse Compose YAML')
      setCYamlError(msg)
      toast(msg, true)
      return
    }
    applySpecToForm(res.spec)
    setCYamlExtraServices(res.extraServicesCount || 0)
    setEditorMode('form')
    try { localStorage.setItem('panel_container_editor_mode', 'form') } catch { /* ignore */ }
  }

  const openCreateModal = () => {
    resetContainerForm()
    setModalMode('create')
    setEditTarget(null)
    setFormTab('net')
    setCreateOpen(true)
  }

  const openInspectModal = async (c: ContainerItem, mode: 'edit' | 'clone') => {
    const key = `${c.id}:${mode}`
    setInspectingKey(key)
    try {
      const info = await api<ContainerInspectResp>(`/api/v1/docker/containers/${encodeURIComponent(c.id)}`)
      resetContainerForm()
      const spec: ContainerSpec = { ...(info.spec || { name: c.name, image: c.image }) }
      if (mode === 'edit') {
        spec.name = spec.name || c.name
        setEditWasAutoRemove(Boolean(info.auto_remove))
      } else {
        spec.name = nextCloneName(spec.name || c.name, containers)
        spec.force_pull = false
        spec.networks = (spec.networks || [{ network: 'bridge', mac_address: '', ipv4: '', ipv6: '' }]).map((n) => ({
          network: n.network || 'bridge',
          mac_address: '',
          ipv4: '',
          ipv6: '',
        }))
        if (spec.labels) {
          const filtered: Record<string, string> = {}
          for (const [k, v] of Object.entries(spec.labels)) {
            if (!k.startsWith('com.docker.compose.')) filtered[k] = v
          }
          spec.labels = filtered
        }
        setEditWasAutoRemove(false)
      }
      applySpecToForm(spec)
      setModalMode(mode)
      setEditTarget(c)
      setFormTab('net')
      setCreateOpen(true)
    } catch {
      // handled by api() error toast
    } finally {
      setInspectingKey('')
    }
  }

  const parseDockerRun = async () => {
    if (!dockerRunInput.trim()) return
    try {
      const spec = await api<ContainerSpec>('/api/v1/docker/run/parse', {
        method: 'POST',
        body: JSON.stringify({ command: dockerRunInput }),
      })
      applySpecToForm(spec)
      toast(t('已解析 docker run 命令至表单', 'Parsed docker run command'))
    } catch (e) {
      toast(e instanceof Error ? e.message : String(e), true)
    }
  }

  const getPurgeableMounts = (): ContainerMountSpec[] => {
    const seen = new Set<string>()
    const out: ContainerMountSpec[] = []
    for (const m of cMounts) {
      const src = (m.source || '').trim()
      if (!isPurgeableMount(m) || seen.has(src)) continue
      seen.add(src)
      out.push({ ...m, source: src, target: (m.target || '').trim() })
    }
    return out
  }

  const submitContainer = async () => {
    let basePayload: ContainerSpec
    if (editorMode === 'yaml') {
      const parsed = composeYAMLToSpec(cYamlText, buildFormSpec())
      if (parsed.error || !parsed.spec) {
        const msg = parsed.error || t('Compose YAML 解析失败', 'Failed to parse Compose YAML')
        setCYamlError(msg)
        toast(msg, true)
        return
      }
      setCYamlError('')
      setCYamlExtraServices(parsed.extraServicesCount || 0)
      basePayload = {
        ...parsed.spec,
        force_pull: cForcePull || Boolean(parsed.spec.force_pull),
      }
    } else {
      if (!cImage.trim()) {
        toast(t('镜像名称不能为空', 'Image name is required'), true)
        return
      }
      basePayload = buildFormSpec()
    }
    const purgeableSources = new Set(getPurgeableMounts().map((m) => m.source))
    const selectedPurge = modalMode === 'edit' ? cPurgeMounts.filter((s) => purgeableSources.has(s)) : []
    const payload: ContainerSpec = {
      ...basePayload,
      ...(selectedPurge.length > 0 ? { purge_mounts: selectedPurge } : {}),
    }
    const doSubmit = async () => {
      setSubmittingContainer(true)
      try {
        if (modalMode === 'edit' && editTarget) {
          const oldHostPort = parsePrimaryHostPort(editTarget.ports || '')
          const newHostPort = (payload.ports || []).find((p) => p.host_port > 0)?.host_port || null
          await api(`/api/v1/docker/containers/${encodeURIComponent(editTarget.id)}`, {
            method: 'PUT',
            confirm: true,
            body: JSON.stringify(payload),
          })
          toast(t('容器已更新并重启', 'Container updated and restarted'))
          if (oldHostPort && newHostPort && oldHostPort !== newHostPort) {
            const hit = linkedSites.find((s) => (s.proxy_target || '').includes(`:${oldHostPort}`))
            if (hit && hit.proxy_target) {
              const nextTarget = hit.proxy_target.replace(`:${oldHostPort}`, `:${newHostPort}`)
              setPortSyncPrompt({
                siteId: hit.id,
                domain: hit.domains?.[0] || hit.name,
                oldTarget: hit.proxy_target,
                newTarget: nextTarget,
              })
            }
          }
        } else {
          await api('/api/v1/docker/containers', {
            method: 'POST',
            body: JSON.stringify(payload),
          })
          toast(
            modalMode === 'clone'
              ? t('已复用配置创建并启动容器', 'Container cloned and started')
              : t('容器已创建并启动', 'Container created and started'),
          )
        }
        setCreateOpen(false)
        setEditTarget(null)
        setCPurgeMounts([])
        load()
        scheduleBurstRefresh()
      } catch {
        // handled by api() error toast
      } finally {
        setSubmittingContainer(false)
      }
    }
    if (selectedPurge.length > 0) {
      confirm({
        title: t('确认清空挂载数据并重建容器', 'Purge Mounts & Recreate'),
        message: t(
          '将在重建前永久清空以下映射目录或删除命名卷，且无法回滚旧数据：{items}',
          'This will permanently wipe the following mapped directories/volumes before recreating (no rollback): {items}',
          { items: selectedPurge.join('、') },
        ),
        danger: true,
        confirmText: t('确认清空并重建', 'Purge & Recreate'),
        onConfirm: doSubmit,
      })
      return
    }
    await doSubmit()
  }

  const openLogs = (c: ContainerItem) => {
    logsWSRef.current?.close()
    setLogsModal({ title: `${t('实时日志', 'Live Logs')} · ${c.name}`, text: 'connecting...\n', containerId: c.id })
    const ws = new WebSocket(wsURL(`/ws/v1/docker/containers/${c.id}/logs`))
    logsWSRef.current = ws
    let first = true
    ws.onmessage = (ev) => {
      const chunk = String(ev.data || '')
      setLogsModal((prev) => {
        if (!prev) return prev
        const nextText = first ? chunk : prev.text + chunk
        first = false
        return { ...prev, text: nextText.slice(-32000) }
      })
    }
  }

  const execTermInstanceRef = useRef<Terminal | null>(null)
  const skinRef = useRef(skin)
  skinRef.current = skin

  useEffect(() => {
    if (!execTarget || !execTermRef.current) return
    const term = new Terminal({
      fontSize: 12,
      fontFamily: 'ui-monospace, Consolas, monospace',
      cursorBlink: true,
      theme: skinRef.current === 'black' ? { background: '#161920', foreground: '#dce2ec', cursor: '#dce2ec' } : { background: '#ffffff', foreground: '#09090b', cursor: '#09090b' },
    })
    execTermInstanceRef.current = term
    const fit = new FitAddon()
    term.loadAddon(fit)
    term.open(execTermRef.current)
    fit.fit()

    const ws = new WebSocket(wsURL(`/ws/v1/docker/containers/${execTarget.id}/exec`))
    ws.binaryType = 'arraybuffer'
    ws.onopen = () => {
      ws.send(JSON.stringify({ type: 'resize', cols: term.cols, rows: term.rows }))
    }
    ws.onmessage = (ev) => {
      if (ev.data instanceof ArrayBuffer) term.write(new Uint8Array(ev.data))
      else term.write(String(ev.data))
    }
    term.onData((d) => {
      if (ws.readyState === WebSocket.OPEN) ws.send(d)
    })
    const onResize = () => {
      fit.fit()
      if (ws.readyState === WebSocket.OPEN) {
        ws.send(JSON.stringify({ type: 'resize', cols: term.cols, rows: term.rows }))
      }
    }
    window.addEventListener('resize', onResize)
    return () => {
      window.removeEventListener('resize', onResize)
      ws.close()
      execTermInstanceRef.current = null
      term.dispose()
    }
  }, [execTarget])

  useEffect(() => {
    if (!execTermInstanceRef.current) return
    execTermInstanceRef.current.options.theme =
      skin === 'black' ? { background: '#161920', foreground: '#dce2ec', cursor: '#dce2ec' } : { background: '#ffffff', foreground: '#09090b', cursor: '#09090b' }
  }, [skin])

  const runComposeAction = async (action: 'up' | 'pull' | 'down' | 'save', purgeData = false) => {
    try {
      const res = await api<{ output: string }>('/api/v1/docker/stacks', {
        method: 'POST',
        confirm: purgeData,
        body: JSON.stringify({
          name: stackName.trim(),
          compose_yaml: composeYaml,
          env: envText,
          action,
          ...(purgeData ? { purge_data: true } : {}),
        }),
      })
      toast(`Stack ${stackName}: ${action} ${t('完成', 'completed')}`)
      if (purgeData) setComposePurge(false)
      if (res?.output) setLogsModal({ title: `Compose · ${stackName}`, text: res.output })
      load()
    } catch (e) {
      toast(e instanceof Error ? e.message : String(e), true)
    }
  }

  return (
    <PageShell>
      {isSimple && (tab === 'containers' || tab === 'apps') && (
        <PageToolbar>
          <HeroTabs
            value={tab}
            onChange={(k) => setTab(k as typeof tab)}
            items={[
              { key: 'containers', label: t('我的应用 ({n})', 'My Apps ({n})', { n: containers.length }) },
              { key: 'apps', label: t('应用商店', 'App Store') },
            ]}
          />
          <Button size="sm" variant="outline" onPress={() => setMode('geek')}>
            {t('极客视图', 'Geek View')}
          </Button>
        </PageToolbar>
      )}
      {isSimple && tab === 'containers' && installed && (
        <SimpleAppsCenter
          containers={containers}
          updateMap={updateMap}
          publicIP={
            (getCached<{ id: string; public_ip?: string }[]>('/api/v1/nodes', 'local') || []).find(
              (n) => n.id === (localStorage.getItem('panel-active-node') || 'local'),
            )?.public_ip || ''
          }
          isViewer={isViewer}
          checkingUpdates={checkingUpdates}
          upgradingId={upgradingId}
          onCheckUpdates={async () => {
            setCheckingUpdates(true)
            try {
              const res = await api<{ items?: ContainerUpdateItem[] }>('/api/v1/docker/containers/check-updates', {
                method: 'POST',
              })
              const mp: Record<string, ContainerUpdateItem> = {}
              let avail = 0
              for (const it of res?.items || []) {
                mp[it.container_id] = it
                if (it.update_available) avail++
              }
              setUpdateMap(mp)
              toast(
                avail > 0
                  ? t('发现 {n} 个应用有新版', '{n} app update(s) available', { n: avail })
                  : t('全部应用已是最新', 'All apps are up to date'),
              )
            } finally {
              setCheckingUpdates(false)
            }
          }}
          onOpenStore={() => setTab('apps')}
          onUpgrade={(c) => {
            confirm({
              title: t('更新应用', 'Update App'),
              message: t('将拉取新版镜像并重启 {name}，数据不会丢失。', 'Pull latest image and recreate {name} (data preserved).', { name: c.name }),
              confirmText: t('确认更新', 'Update'),
              onConfirm: async () => {
                setUpgradingId(c.id)
                try {
                  await api(`/api/v1/docker/containers/${encodeURIComponent(c.id)}/upgrade`, { method: 'POST', confirm: true })
                  toast(t('{name} 已更新', '{name} upgraded', { name: c.name }))
                  load()
                  scheduleBurstRefresh()
                } finally {
                  setUpgradingId('')
                }
              },
            })
          }}
          onStart={async (c) => {
            await api(`/api/v1/docker/containers/${c.id}/start`, { method: 'POST' })
            toast(t('已启动 {name}', 'Started {name}', { name: c.name }))
            load()
            scheduleBurstRefresh()
          }}
          onStop={async (c) => {
            await api(`/api/v1/docker/containers/${c.id}/stop`, { method: 'POST' })
            toast(t('已停止 {name}', 'Stopped {name}', { name: c.name }))
            load()
            scheduleBurstRefresh()
          }}
          onRestart={async (c) => {
            await api(`/api/v1/docker/containers/${c.id}/restart`, { method: 'POST' })
            toast(t('已重启 {name}', 'Restarted {name}', { name: c.name }))
            load()
            scheduleBurstRefresh()
          }}
          onLogs={(c) => openLogs(c)}
          onDelete={(c) => setDelTarget(c)}
          onSwitchGeek={() => setMode('geek')}
        />
      )}
      {isSimple && tab === 'apps' && (
        <div className="flex-1 min-h-0 overflow-y-auto">
          <AppStore toast={toast} isViewer={isViewer} />
        </div>
      )}
      {(!isSimple || (tab !== 'containers' && tab !== 'apps') || !installed) && (
        <>
      <PageToolbar>
        <HeroTabs
          value={tab}
          onChange={(k) => setTab(k as typeof tab)}
          items={[
            { key: 'containers', label: t('容器', 'Containers') },
            { key: 'apps', label: t('应用商店', 'App Store') },
            { key: 'compose', label: 'Compose' },
            { key: 'resources', label: t('镜像与资源', 'Resources') },
            { key: 'deploy', label: t('Git 部署', 'Git Deploy') },
            ...(orchTabs.swarm ? [{ key: 'swarm', label: 'Swarm' }] : []),
            ...(orchTabs.k3s ? [{ key: 'k3s', label: 'K3s' }] : []),
          ]}
        />

        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" variant="outline" onPress={() => setWebhooksOpen(true)}>
            {t('镜像 Webhook', 'Webhooks')}
          </Button>
          <Button size="sm" variant="outline" onPress={() => setRtModalOpen(true)}>
            <span>{rtInfo ? runtimeDisplayName(rtInfo.active) : t('运行时', 'Runtime')}</span>
            {rtInfo?.runtimes?.find((r) => r.name === rtInfo.active)?.rootless && (
              <span className="ml-1 text-[10px] text-[var(--text-subtle)]">rootless</span>
            )}
          </Button>
        {!isViewer && (
          <div className="flex flex-wrap items-center gap-2">
            {tab === 'apps' && (
              <>
                <Button
                  size="sm"
                  variant="outline"
                  onPress={() => {
                    setTplSyncURL('')
                    setTplSyncModal(true)
                  }}
                >
                  {t('从 URL 同步模板', 'Import Feed')}
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  onPress={() => {
                    setTplName('')
                    setTplYaml(composeYaml)
                    setTplModal(true)
                  }}
                >
                  {t('+ 新增模板', '+ Save Template')}
                </Button>
              </>
            )}
            {tab === 'containers' && installed && (
              <>
                {isSimple && (
                  <Button size="sm" variant="outline" onPress={() => setTab('apps')}>
                    {t('应用商店一键装', 'App Store')}
                  </Button>
                )}
                <Button
                  size="sm"
                  variant="outline"
                  isIconOnly
                  aria-label={t('刷新状态', 'Refresh status')}
                  onPress={() => void refreshStatusOnly()}
                >
                  <RefreshCw className="w-3.5 h-3.5" />
                </Button>
                <Button size="sm" variant="outline" onPress={() => setWatchOpen(true)}>
                  {t('自动更新', 'Auto-Update')}
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  isDisabled={checkingUpdates || containers.length === 0}
                onPress={async () => {
                  setCheckingUpdates(true)
                  try {
                    const res = await api<{ items?: ContainerUpdateItem[] }>('/api/v1/docker/containers/check-updates', {
                      method: 'POST',
                    })
                    const mp: Record<string, ContainerUpdateItem> = {}
                    let avail = 0
                    for (const it of res?.items || []) {
                      mp[it.container_id] = it
                      if (it.update_available) avail++
                    }
                    setUpdateMap(mp)
                    toast(
                      avail > 0
                        ? t('检测完成：发现 {n} 个容器有新镜像', 'Check complete: {n} container(s) have updates', { n: avail })
                        : t('检测完成：全部容器镜像已是最新', 'Check complete: all checked images are up to date'),
                    )
                  } catch {
                    // handled by api() error toast
                  } finally {
                    setCheckingUpdates(false)
                  }
                }}
              >
                {checkingUpdates && <Spinner size="sm" color="current" />}
                {checkingUpdates ? t('检测中...', 'Checking...') : t('检查镜像更新', 'Check Updates')}
              </Button>
              </>
            )}
            <Button size="sm" variant="outline" onPress={openMirrorsModal}>
              {t('仓库与加速配置', 'Registries & Mirrors')}
            </Button>
            {tab !== 'swarm' && tab !== 'k3s' && (
              <Button size="sm" variant="primary" onPress={openCreateModal} isDisabled={!installed}>
                {t('+ 创建容器', '+ Create Container')}
              </Button>
            )}
          </div>
        )}
        </div>
      </PageToolbar>

      {!loaded && tab === 'containers' && <LoadingCard rows={6} />}

      {loaded && !installed && tab === 'containers' && (
        <EmptyBox
          icon={<Box className="w-5 h-5" />}
          title={t('Docker Engine 尚未安装', 'Docker Engine Not Installed')}
          description={t(
            '当前主机未检测到 /var/run/docker.sock。可根据全局网络区域（国外/国内）一键安装最新 Docker Engine。',
            '/var/run/docker.sock was not found on this host. Click below to install Docker Engine based on your global network region.',
          )}
          action={
            <div className="flex flex-wrap items-center justify-center gap-2">
              {!isViewer && (
                <Button
                  variant="primary"
                  isDisabled={installingDocker}
                  onPress={async () => {
                    setInstallingDocker(true)
                    try {
                      await api('/api/v1/docker/install', { method: 'POST' })
                      toast(t('已提交 Docker 安装后台任务，可在右侧实时查看日志', 'Docker installation task started; view live logs in Tasks drawer'))
                    } catch {
                      setInstallingDocker(false)
                    }
                  }}
                >
                  {installingDocker && <Spinner size="sm" color="current" />}
                  <span>{installingDocker ? t('正在安装 Docker Engine...', 'Installing Docker Engine...') : t('一键安装 Docker Engine', 'Install Docker Engine')}</span>
                </Button>
              )}
              {rtInfo && (
                <Button variant="outline" onPress={() => setRtModalOpen(true)}>
                  {t('运行时与编排详情', 'Runtime & Orchestrators')}
                </Button>
              )}
            </div>
          }
        />
      )}

      {loaded && installed && tab === 'containers' && (
        <ViewportCard
          header={
            !isViewer && selectedIds.length > 0 ? (
              <div className="flex flex-wrap items-center justify-between gap-2 w-full">
                <span className="text-[12px] font-medium">
                  {t('已选 {n} 个容器', '{n} selected', { n: selectedIds.length })}
                </span>
                <div className="flex flex-wrap items-center gap-1.5">
                  {(['start', 'stop', 'restart'] as const).map((act) => (
                    <Button
                      key={act}
                      size="sm"
                      variant="outline"
                      onPress={async () => {
                        const res = await api<{ ok_count: number; errors?: string[] }>('/api/v1/docker/containers/batch', {
                          method: 'POST',
                          body: JSON.stringify({ ids: selectedIds, action: act }),
                        })
                        toast(
                          res?.errors?.length
                            ? t('已完成 {ok} 项，失败 {e} 项', '{ok} done, {e} failed', { ok: res.ok_count, e: res.errors.length })
                            : t('批量 {a} 完成 ({ok})', 'Batch {a} done ({ok})', { a: act, ok: res?.ok_count || selectedIds.length }),
                          Boolean(res?.errors?.length),
                        )
                        setSelectedIds([])
                        load()
                        scheduleBurstRefresh()
                      }}
                    >
                      {act === 'start' ? t('批量启动', 'Start') : act === 'stop' ? t('批量停止', 'Stop') : t('批量重启', 'Restart')}
                    </Button>
                  ))}
                  <Button
                    size="sm"
                    variant="danger"
                    onPress={() => {
                      confirm({
                        title: t('批量删除容器', 'Batch Delete Containers'),
                        message: t('确认强制删除选中的 {n} 个容器？', 'Force remove {n} selected containers?', { n: selectedIds.length }),
                        danger: true,
                        onConfirm: async () => {
                          await api('/api/v1/docker/containers/batch', {
                            method: 'POST',
                            confirm: true,
                            body: JSON.stringify({ ids: selectedIds, action: 'remove', force: true }),
                          })
                          toast(t('已批量删除', 'Batch removed'))
                          setSelectedIds([])
                          load()
                          scheduleBurstRefresh()
                        },
                      })
                    }}
                  >
                    {t('批量删除', 'Delete')}
                  </Button>
                  <Button size="sm" variant="ghost" onPress={() => setSelectedIds([])}>
                    {t('取消', 'Clear')}
                  </Button>
                </div>
              </div>
            ) : undefined
          }
        >
          <div className="table-wrap">
            <table className="panel-table">
              <thead>
                <tr>
                  {!isViewer && (
                    <th className="w-8">
                      <input
                        type="checkbox"
                        aria-label={t('全选容器', 'Select all')}
                        className="w-3.5 h-3.5 cursor-pointer"
                        checked={containers.length > 0 && selectedIds.length === containers.length}
                        onChange={(e) => setSelectedIds(e.target.checked ? containers.map((x) => x.id) : [])}
                      />
                    </th>
                  )}
                  <th>{t('容器名称', 'Name')}</th>
                  <th>{t('镜像', 'Image')}</th>
                  <th>{t('状态', 'Status')}</th>
                  <th>{t('端口映射', 'Ports')}</th>
                  <th className="text-right">{t('操作', 'Actions')}</th>
                </tr>
              </thead>
              <tbody>
                {containers.length === 0 && (
                  <tr>
                    <td colSpan={isViewer ? 5 : 6} className="text-center text-[var(--text-subtle)] py-12">
                      {t('暂无容器', 'No containers')}
                    </td>
                  </tr>
                )}
                {containers.map((c) => {
                  const st = statsMap[c.name] || statsMap[c.id] || statsMap[c.id.slice(0, 12)]
                  const upd = updateMap[c.id]
                  const wp = watchPolicies[c.name]
                  const hostPort = parsePrimaryHostPort(c.ports || '')
                  const boundSites = hostPort
                    ? linkedSites.filter((s) => (s.proxy_target || '').includes(`:${hostPort}`))
                    : []
                  return (
                  <tr key={c.id}>
                    {!isViewer && (
                      <td className="w-8">
                        <input
                          type="checkbox"
                          aria-label={c.name}
                          className="w-3.5 h-3.5 cursor-pointer"
                          checked={selectedIds.includes(c.id)}
                          onChange={(e) =>
                            setSelectedIds((prev) =>
                              e.target.checked ? Array.from(new Set([...prev, c.id])) : prev.filter((id) => id !== c.id),
                            )
                          }
                        />
                      </td>
                    )}
                    <td className="mono font-medium">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="inline-flex items-center gap-1.5 whitespace-nowrap">
                          <StatusDot ok={c.state === 'running'} />
                          <span>{c.name}</span>
                        </span>
                        {wp?.mode === 'auto' && (
                          <span className="px-1.5 py-0.5 rounded text-[9.5px] bg-emerald-500/15 text-emerald-600 dark:text-emerald-400">
                            {t('自动更新', 'Auto')}
                          </span>
                        )}
                        {wp?.mode === 'notify' && (
                          <span className="px-1.5 py-0.5 rounded text-[9.5px] bg-sky-500/15 text-sky-600 dark:text-sky-400">
                            {t('监测更新', 'Watch')}
                          </span>
                        )}
                      </div>
                      {boundSites.length > 0 && (
                        <div className="flex flex-wrap gap-1.5 mt-1">
                          {boundSites.slice(0, 2).map((bs) => {
                            const dom = bs.domains?.[0] || bs.name
                            const href = bs.domains?.[0] ? `${bs.https_enabled ? 'https' : 'http'}://${bs.domains[0]}` : ''
                            return href ? (
                              <a
                                key={bs.id}
                                href={href}
                                target="_blank"
                                rel="noopener noreferrer"
                                className="text-[10.5px] text-[var(--text-muted)] hover:text-[var(--text)] underline"
                              >
                                → {dom}
                              </a>
                            ) : (
                              <span key={bs.id} className="text-[10.5px] text-[var(--text-subtle)]">→ {dom}</span>
                            )
                          })}
                        </div>
                      )}
                    </td>
                    <td className="mono text-[var(--text-muted)]">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span>{c.image}</span>
                        {upd?.status === 'update_available' && (
                          <span className="inline-flex items-center rounded-md border border-amber-500/40 bg-amber-500/15 px-1.5 py-0.5 text-[10px] font-medium text-amber-600 dark:text-amber-300">
                            {t('有新镜像', 'Update')}
                          </span>
                        )}
                        {upd?.status === 'up_to_date' && (
                          <span className="inline-flex items-center rounded-md border border-emerald-500/35 bg-emerald-500/10 px-1.5 py-0.5 text-[10px] font-medium text-emerald-600 dark:text-emerald-300">
                            {t('最新', 'Latest')}
                          </span>
                        )}
                        {upd?.status === 'pinned' && (
                          <span className="inline-flex items-center rounded-md border border-[var(--border)] bg-[var(--surface-2)] px-1.5 py-0.5 text-[10px] text-[var(--text-subtle)]">
                            {t('固定摘要', 'Pinned')}
                          </span>
                        )}
                        {upd?.status === 'error' && (
                          <span
                            title={upd.error || ''}
                            className="inline-flex items-center rounded-md border border-[var(--border)] bg-[var(--surface-2)] px-1.5 py-0.5 text-[10px] text-[var(--text-subtle)] cursor-help"
                          >
                            {t('检测失败', 'Err')}
                          </span>
                        )}
                      </div>
                    </td>
                    <td className="mono text-[11px]">
                      {isSimple ? (
                        <div>
                          <div className="font-sans text-[12px] font-medium">
                            {c.state === 'running'
                              ? t('运行中', 'Running')
                              : c.state === 'restarting'
                                ? t('重启中', 'Restarting')
                                : c.state === 'paused'
                                  ? t('已暂停', 'Paused')
                                  : t('已停止', 'Stopped')}
                          </div>
                          <div className="text-[10px] text-[var(--text-subtle)]">{c.status}</div>
                        </div>
                      ) : (
                        <>
                          <div>{c.status}</div>
                          {st && (
                            <div className="text-[10px] text-[var(--text-subtle)]">
                              CPU {st.cpu_perc} · RAM {st.mem_usage} ({st.mem_perc})
                            </div>
                          )}
                        </>
                      )}
                    </td>
                    <td className="mono text-[11px] text-[var(--text-muted)]">{c.ports || '-'}</td>
                    <td className="text-right whitespace-nowrap">
                      <div className="inline-flex items-center gap-1">
                        {!isViewer && (
                          <>
                            {upd?.update_available && (
                              <Button
                                size="sm"
                                variant="primary"
                                isDisabled={Boolean(upgradingId)}
                                onPress={() => {
                                  confirm({
                                    title: t('拉取新镜像并重建容器', 'Pull Image & Recreate'),
                                    message: t(
                                      '将拉取最新镜像 {image} 并使用原有配置重建容器 {name}，期间服务会短暂中断。',
                                      'Pull latest image {image} and recreate container {name} with existing config. Service will briefly restart.',
                                      { image: c.image, name: c.name },
                                    ),
                                    confirmText: t('确认更新', 'Upgrade'),
                                    onConfirm: async () => {
                                      setUpgradingId(c.id)
                                      try {
                                        const res = await api<{ rolled_back?: boolean; reason?: string }>(`/api/v1/docker/containers/${encodeURIComponent(c.id)}/upgrade`, {
                                          method: 'POST',
                                          confirm: true,
                                        })
                                        setUpdateMap((prev) => {
                                          const next = { ...prev }
                                          delete next[c.id]
                                          return next
                                        })
                                        if (res?.rolled_back) {
                                          toast(t('容器 {name} 启动异常已自动回滚：{r}', '{name} auto-rolled back: {r}', { name: c.name, r: res.reason || '' }), true)
                                        } else {
                                          toast(t('容器 {name} 已更新至最新镜像（已留存回滚版本）', 'Container {name} upgraded (rollback saved)', { name: c.name }))
                                        }
                                        load()
                                        scheduleBurstRefresh()
                                      } catch {
                                        // handled by api() error toast
                                      } finally {
                                        setUpgradingId('')
                                      }
                                    },
                                  })
                                }}
                              >
                                {upgradingId === c.id && <Spinner size="sm" color="current" />}
                                {t('更新', 'Upgrade')}
                              </Button>
                            )}
                            {wp?.rollback_image && (
                              <Button
                                size="sm"
                                variant="outline"
                                onPress={() => {
                                  confirm({
                                    title: t('回滚容器镜像', 'Rollback Container'),
                                    message: t('确认将容器 {name} 回滚至上次保留的镜像 {img}？', 'Rollback {name} to {img}?', { name: c.name, img: wp.rollback_image }),
                                    danger: true,
                                    onConfirm: async () => {
                                      await api(`/api/v1/docker/containers/${encodeURIComponent(c.id)}/rollback`, {
                                        method: 'POST',
                                        confirm: true,
                                        body: JSON.stringify({ rollback_image: wp.rollback_image }),
                                      })
                                      toast(t('已回滚容器 {name}', 'Rolled back {name}', { name: c.name }))
                                      load()
                                      scheduleBurstRefresh()
                                    },
                                  })
                                }}
                              >
                                {t('回滚', 'Rollback')}
                              </Button>
                            )}
                            {c.state === 'running' ? (
                              <Button
                                size="sm"
                                variant="outline"
                                onPress={async () => {
                                  await api(`/api/v1/docker/containers/${c.id}/stop`, { method: 'POST' })
                                  toast(t('已停止 {name}', 'Stopped {name}', { name: c.name }))
                                  load()
                                  scheduleBurstRefresh()
                                }}
                              >
                                {t('停止')}
                              </Button>
                            ) : (
                              <Button
                                size="sm"
                                variant="outline"
                                onPress={async () => {
                                  await api(`/api/v1/docker/containers/${c.id}/start`, { method: 'POST' })
                                  toast(t('已启动 {name}', 'Started {name}', { name: c.name }))
                                  load()
                                  scheduleBurstRefresh()
                                }}
                              >
                                {t('启动')}
                              </Button>
                            )}
                            <Button
                              size="sm"
                              variant="outline"
                              onPress={async () => {
                                await api(`/api/v1/docker/containers/${c.id}/restart`, { method: 'POST' })
                                toast(t('已重启 {name}', 'Restarted {name}', { name: c.name }))
                                load()
                                scheduleBurstRefresh()
                              }}
                            >
                              {t('重启')}
                            </Button>
                            <Button
                              size="sm"
                              variant="outline"
                              isDisabled={Boolean(inspectingKey)}
                              onPress={() => openInspectModal(c, 'edit')}
                            >
                              {inspectingKey === `${c.id}:edit` && <Spinner size="sm" color="current" />}
                              {t('编辑', 'Edit')}
                            </Button>
                            <Button
                              size="sm"
                              variant="outline"
                              onPress={() => {
                                setQuotaTarget(c)
                                setQuotaCPUs('0')
                                setQuotaMemMB('0')
                              }}
                            >
                              {t('配额', 'Quota')}
                            </Button>
                            <Button
                              size="sm"
                              variant="outline"
                              isDisabled={Boolean(inspectingKey)}
                              onPress={() => openInspectModal(c, 'clone')}
                            >
                              {inspectingKey === `${c.id}:clone` && <Spinner size="sm" color="current" />}
                              {t('复用', 'Clone')}
                            </Button>
                          </>
                        )}
                        <Button size="sm" variant="outline" onPress={() => openLogs(c)}>
                          {t('日志')}
                        </Button>
                        <Button size="sm" variant="outline" onPress={() => setFilesTarget(c)}>
                          {t('文件', 'Files')}
                        </Button>
                        <Button size="sm" variant="outline" onPress={() => setMetricsTarget(c)}>
                          {t('曲线', 'Metrics')}
                        </Button>
                        {!isViewer && c.state === 'running' && (
                          <Button size="sm" variant="outline" onPress={() => setExecTarget(c)}>
                            {t('终端')}
                          </Button>
                        )}
                        {!isViewer && (
                          <Button size="sm" variant="outline" onPress={() => setDelTarget(c)}>
                            {t('删除')}
                          </Button>
                        )}
                      </div>
                    </td>
                  </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        </ViewportCard>
      )}

      {tab === 'apps' && (
        <div className="flex-1 min-h-0 overflow-y-auto">
          <AppStore toast={toast} isViewer={isViewer} />
        </div>
      )}

      {tab === 'compose' && (
        <DockerComposeTab
          stacks={stacks}
          stackName={stackName}
          setStackName={setStackName}
          composeYaml={composeYaml}
          setComposeYaml={setComposeYaml}
          envText={envText}
          setEnvText={setEnvText}
          composePurge={composePurge}
          setComposePurge={setComposePurge}
          isViewer={isViewer}
          installed={installed}
          onRunAction={(action, purgeData) => void runComposeAction(action, purgeData)}
          onOpenLogs={(name) => setStackLogsTarget(name)}
          onRequestDelete={(name) => setStackDelName(name)}
          onSaveAsTemplate={() => {
            setTplName(stackName)
            setTplYaml(composeYaml)
            setTplModal(true)
          }}
          onReloadStacks={() => void load()}
          confirm={confirm}
          toast={toast}
        />
      )}

      {tab === 'resources' && (
        <div className="flex-1 min-h-0 flex flex-col gap-3">
          <div className="shrink-0">
            <HeroTabs
              variant="secondary"
              value={resTab}
              onChange={(k) => setResTab(k as typeof resTab)}
              items={[
                { key: 'images', label: `${t('镜像', 'Images')} (${images.length})` },
                { key: 'volumes', label: `${t('数据卷', 'Volumes')} (${volumes.length})` },
                { key: 'networks', label: `${t('网络', 'Networks')} (${networks.length})` },
              ]}
            />
          </div>
          {resTab === 'images' && (
            <DockerImagesTab
              images={images}
              isViewer={isViewer}
              imgImportRef={imgImportRef}
              onOpenPull={() => setPullModal(true)}
              onShowLogs={(title, text) => setLogsModal({ title, text })}
              onReload={load}
              toast={toast}
              confirm={confirm}
            />
          )}
          {resTab === 'volumes' && (
            <DockerVolumesTab
              volumes={volumes}
              isViewer={isViewer}
              onOpenCreate={() => setVolModal(true)}
              onReload={load}
              toast={toast}
              confirm={confirm}
            />
          )}
          {resTab === 'networks' && (
            <DockerNetworksTab
              networks={networks}
              isViewer={isViewer}
              onOpenCreate={() => setNetModal(true)}
              onReload={load}
              toast={toast}
              confirm={confirm}
            />
          )}
        </div>
      )}

        </>
      )}

      {/* Structured Create / Edit / Clone Container Modal */}
      {createOpen && (
        <Modal
          title={
            modalMode === 'edit'
              ? t('编辑容器 · {name}', 'Edit Container · {name}', { name: editTarget?.name || '' })
              : modalMode === 'clone'
                ? t('复用容器 · {name}', 'Clone Container · {name}', { name: editTarget?.name || '' })
                : t('创建容器', 'Create Container')
          }
          onClose={() => {
            if (!submittingContainer) setCreateOpen(false)
          }}
          widthClass="max-w-3xl"
        >
          <div className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <HeroTabs
                value={editorMode}
                onChange={(k) => switchEditorMode(k as 'form' | 'yaml')}
                items={[
                  { key: 'form', label: t('表单配置', 'Form') },
                  { key: 'yaml', label: 'Compose YAML' },
                ]}
              />
              {editorMode === 'yaml' && (
                <div className="flex flex-wrap items-center gap-1.5">
                  <Button
                    size="sm"
                    variant="outline"
                    onPress={() => {
                      const res = composeYAMLToSpec(cYamlText, buildFormSpec())
                      if (res.error || !res.spec) {
                        const msg = res.error || t('Compose YAML 解析失败', 'Failed to parse Compose YAML')
                        setCYamlError(msg)
                        toast(msg, true)
                        return
                      }
                      setCYamlText(specToComposeYAML(res.spec))
                      setCYamlError('')
                      setCYamlExtraServices(res.extraServicesCount || 0)
                      toast(t('已格式化 Compose YAML', 'Formatted Compose YAML'))
                    }}
                  >
                    {t('格式化', 'Format')}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    onPress={async () => {
                      await copyText(cYamlText)
                      toast(t('已复制 docker-compose.yml', 'Copied docker-compose.yml'))
                    }}
                  >
                    {t('复制', 'Copy')}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    onPress={() => {
                      const parsed = composeYAMLToSpec(cYamlText, buildFormSpec())
                      const nextName = (parsed.spec?.name || parsed.serviceName || cName || 'app').replace(/[^a-zA-Z0-9_-]/g, '') || 'app'
                      setStackName(nextName)
                      setComposeYaml(cYamlText)
                      setCreateOpen(false)
                      setTab('compose')
                    }}
                  >
                    {t('转到 Compose 编排页', 'Open in Stacks')}
                  </Button>
                </div>
              )}
            </div>

            {editorMode === 'yaml' ? (
              <div className="space-y-3">
                {modalMode === 'edit' && (
                  <div className="px-3 py-2 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] text-[11px] text-[var(--text-muted)] leading-relaxed">
                    {t(
                      '支持直接按 docker-compose.yml 格式修改镜像、端口、挂载、环境变量、网络、资源限制等参数。保存后将按新配置重建并自动回滚失败变更。',
                      'Edit image, ports, volumes, env, networks, and limits in standard docker-compose.yml format. Saving recreates the container with automatic rollback on failure.',
                    )}
                  </div>
                )}
                <CodeEditor
                  ariaLabel="container docker-compose.yml"
                  language="yaml"
                  value={cYamlText}
                  onChange={(next) => {
                    setCYamlText(next)
                    if (cYamlError) setCYamlError('')
                    const check = composeYAMLToSpec(next, buildFormSpec())
                    setCYamlExtraServices(check.extraServicesCount || 0)
                  }}
                  minHeightClass="min-h-[360px]"
                  maxHeightClass="max-h-[52vh]"
                />
                {cYamlError && (
                  <div className="px-3 py-2 rounded-xl bg-red-500/10 border border-red-500/30 text-[12px] text-red-600 dark:text-red-400">
                    {cYamlError}
                  </div>
                )}
                {!cYamlError && cYamlExtraServices > 0 && (
                  <div className="px-3 py-2 rounded-xl bg-amber-500/10 border border-amber-500/30 text-[11px] text-amber-700 dark:text-amber-400">
                    {t(
                      '检测到 YAML 包含多个服务，当前单容器窗口仅应用第一个/同名服务；如需部署完整多服务编排，请点击右上角「转到 Compose 编排页」。',
                      'Multiple services detected; single-container mode applies only the matching/first service. Use "Open in Stacks" for full multi-service compose.',
                    )}
                  </div>
                )}
                <div className="flex flex-wrap gap-4 text-[12px]">
                  <HeroCheckbox checked={cForcePull} onChange={setCForcePull} label={t('强制拉取镜像 (pull_policy: always)', 'Force pull image')} />
                </div>
              </div>
            ) : (
              <>
            {modalMode === 'create' && (
              <div className="panel-surface p-2.5 space-y-2">
                <div className="text-[11px] text-[var(--text-muted)]">{t('命令输入 (一键解析 `docker run` 到下方表单)', 'Command Input (parse `docker run` into the form below)')}</div>
                <div className="flex gap-2">
                  <Input
                    className="mono flex-1 h-8"
                    placeholder="docker run -d --name redis -p 6379:6379 --restart always redis:7-alpine"
                    value={dockerRunInput}
                    onChange={(e) => setDockerRunInput(e.target.value)}
                  />
                  <Button size="sm" variant="outline" onPress={parseDockerRun}>
                    {t('解析命令', 'Parse')}
                  </Button>
                </div>
              </div>
            )}

            {modalMode === 'edit' && (
              <div className="px-3 py-2 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] text-[11px] text-[var(--text-muted)] leading-relaxed space-y-1">
                <div>
                  {t(
                    '保存后将按新配置重建并启动容器，不会删除已挂载目录或命名卷；如启动失败将自动回滚原容器。',
                    'Saving recreates and restarts the container with the updated config while preserving mounted dirs/volumes; failures roll back automatically.',
                  )}
                </div>
                {editWasAutoRemove && (
                  <div className="text-amber-600">
                    {t('注意：原容器启用了 --rm，重建失败时原容器无法自动恢复。', 'Note: original container uses --rm and cannot be auto-rolled back if recreate fails.')}
                  </div>
                )}
                {cLabelsLines.includes('com.docker.compose.project=') && (
                  <div className="text-amber-600">
                    {t('提示：该容器带有 Compose 标签，直接编辑重建后可能与原 Compose YAML 存在差异。', 'Tip: this container has Compose labels; recreating directly may diverge from Compose YAML.')}
                  </div>
                )}
              </div>
            )}

            {modalMode === 'clone' && (
              <div className="px-3 py-2 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] text-[11px] text-[var(--text-muted)] leading-relaxed">
                {t(
                  '已复用原容器配置（已自动清空静态 IP/MAC 与 Compose 标签），请确认容器名称与主机端口避免冲突。',
                  'Cloned from original container (static IP/MAC and Compose labels cleared); check name and host ports to avoid conflicts.',
                )}
              </div>
            )}

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('名称')}</Label>
                <Input className="mono h-8 w-full" value={cName} onChange={(e) => setCName(e.target.value)} placeholder="my-app" />
              </div>
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('镜像 *', 'Image *')}</Label>
                <Input className="mono h-8 w-full" value={cImage} onChange={(e) => setCImage(e.target.value)} placeholder="nginx:alpine" />
              </div>
            </div>

            <div className="flex flex-wrap gap-4 text-[12px]">
              <HeroCheckbox checked={cForcePull} onChange={setCForcePull} label={t('强制拉取镜像', 'Force pull')} />
              <HeroCheckbox checked={cAutoRemove} onChange={setCAutoRemove} label={t('退出后自动删除', 'Auto remove (--rm)')} />
              <HeroCheckbox checked={cPublishAll} onChange={setCPublishAll} label={t('暴露所有端口 (-P)', 'Publish all ports (-P)')} />
            </div>

            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <span className="text-[12px] font-medium">{t('端口映射', 'Port Mappings')}</span>
                <Button
                  size="sm"
                  variant="outline"
                  onPress={() => setCPorts((p) => [...p, { host_ip: '', host_port: 8080, container_port: 80, protocol: 'tcp' }])}
                >
                  {t('+ 添加端口', '+ Add Port')}
                </Button>
              </div>
              {cPorts.map((p, i) => (
                <div key={i} className="grid grid-cols-2 sm:grid-cols-5 gap-2 items-center">
                  <Input
                    className="mono h-8"
                    placeholder={t('主机 IP (留空全部)', 'Host IP (blank = all)')}
                    value={p.host_ip}
                    onChange={(e) => setCPorts((arr) => arr.map((x, idx) => (idx === i ? { ...x, host_ip: e.target.value } : x)))}
                  />
                  <Input
                    type="number"
                    className="mono h-8"
                    placeholder={t('主机端口', 'Host Port')}
                    value={String(p.host_port)}
                    onChange={(e) => setCPorts((arr) => arr.map((x, idx) => (idx === i ? { ...x, host_port: Number(e.target.value) } : x)))}
                  />
                  <Input
                    type="number"
                    className="mono h-8"
                    placeholder={t('容器端口', 'Container Port')}
                    value={String(p.container_port)}
                    onChange={(e) => setCPorts((arr) => arr.map((x, idx) => (idx === i ? { ...x, container_port: Number(e.target.value) } : x)))}
                  />
                  <HeroSelect
                    value={p.protocol}
                    onChange={(v) => setCPorts((arr) => arr.map((x, idx) => (idx === i ? { ...x, protocol: v } : x)))}
                    options={[
                      { value: 'tcp', label: 'tcp' },
                      { value: 'udp', label: 'udp' },
                    ]}
                  />
                  <Button size="sm" variant="outline" onPress={() => setCPorts((arr) => arr.filter((_, idx) => idx !== i))}>
                    {t('删除')}
                  </Button>
                </div>
              ))}
            </div>

            <HeroTabs
              value={formTab}
              onChange={(k) => setFormTab(k as typeof formTab)}
              items={[
                { key: 'net', label: t('网络') },
                { key: 'mounts', label: t('挂载', 'Mounts') },
                { key: 'hosts', label: t('主机映射', 'Extra Hosts') },
                { key: 'cmd', label: t('命令', 'Command') },
                { key: 'res', label: t('资源', 'Resources') },
                { key: 'env', label: t('标签 & 环境变量', 'Labels & Env') },
                { key: 'restart', label: t('重启规则', 'Restart Policy') },
              ]}
            />

            {formTab === 'net' && (
              <div className="space-y-2">
                <Button
                  size="sm"
                  variant="outline"
                  onPress={() => setCNetworks((arr) => [...arr, { network: 'bridge', mac_address: '', ipv4: '', ipv6: '' }])}
                >
                  {t('+ 添加网络', '+ Add Network')}
                </Button>
                {cNetworks.map((n, i) => (
                  <div key={i} className="grid grid-cols-1 sm:grid-cols-5 gap-2 items-center">
                    <Input
                      className="mono h-8"
                      placeholder="bridge / host / macvlan"
                      value={n.network}
                      onChange={(e) => setCNetworks((arr) => arr.map((x, idx) => (idx === i ? { ...x, network: e.target.value } : x)))}
                    />
                    <Input
                      className="mono h-8"
                      placeholder={t('MAC 地址', 'MAC Address')}
                      value={n.mac_address}
                      onChange={(e) => setCNetworks((arr) => arr.map((x, idx) => (idx === i ? { ...x, mac_address: e.target.value } : x)))}
                    />
                    <Input
                      className="mono h-8"
                      placeholder={t('IPv4 地址', 'IPv4 Address')}
                      value={n.ipv4}
                      onChange={(e) => setCNetworks((arr) => arr.map((x, idx) => (idx === i ? { ...x, ipv4: e.target.value } : x)))}
                    />
                    <Input
                      className="mono h-8"
                      placeholder={t('IPv6 地址', 'IPv6 Address')}
                      value={n.ipv6}
                      onChange={(e) => setCNetworks((arr) => arr.map((x, idx) => (idx === i ? { ...x, ipv6: e.target.value } : x)))}
                    />
                    {cNetworks.length > 1 && (
                      <Button size="sm" variant="outline" onPress={() => setCNetworks((arr) => arr.filter((_, idx) => idx !== i))}>
                        {t('删除')}
                      </Button>
                    )}
                  </div>
                ))}
              </div>
            )}

            {formTab === 'mounts' && (
              <div className="space-y-2">
                <Button
                  size="sm"
                  variant="outline"
                  onPress={() => setCMounts((m) => [...m, { type: 'bind', source: '/opt/data', target: '/data', read_only: false }])}
                >
                  {t('+ 添加挂载目录', '+ Add Mount')}
                </Button>
                {cMounts.map((m, i) => (
                  <div key={i} className="grid grid-cols-1 sm:grid-cols-4 gap-2 items-center">
                    <Input
                      className="mono h-8"
                      placeholder={t('宿主机路径 / 卷名', 'Host Path / Volume')}
                      value={m.source}
                      onChange={(e) => setCMounts((arr) => arr.map((x, idx) => (idx === i ? { ...x, source: e.target.value } : x)))}
                    />
                    <Input
                      className="mono h-8"
                      placeholder={t('容器内路径', 'Container Path')}
                      value={m.target}
                      onChange={(e) => setCMounts((arr) => arr.map((x, idx) => (idx === i ? { ...x, target: e.target.value } : x)))}
                    />
                    <HeroCheckbox
                      checked={m.read_only}
                      onChange={(v) => setCMounts((arr) => arr.map((x, idx) => (idx === i ? { ...x, read_only: v } : x)))}
                      label={t('只读 (ro)', 'Read-only (ro)')}
                    />
                    <Button size="sm" variant="outline" onPress={() => setCMounts((arr) => arr.filter((_, idx) => idx !== i))}>
                      {t('删除')}
                    </Button>
                  </div>
                ))}
              </div>
            )}

            {formTab === 'hosts' && (
              <div className="space-y-2">
                <Button size="sm" variant="outline" onPress={() => setCHosts((h) => [...h, { hostname: 'host.docker.internal', ip: '172.17.0.1' }])}>
                  {t('+ 添加 Host 映射', '+ Add Host Entry')}
                </Button>
                {cHosts.map((h, i) => (
                  <div key={i} className="grid grid-cols-1 sm:grid-cols-3 gap-2">
                    <Input
                      className="mono h-8"
                      placeholder={t('域名', 'Hostname')}
                      value={h.hostname}
                      onChange={(e) => setCHosts((arr) => arr.map((x, idx) => (idx === i ? { ...x, hostname: e.target.value } : x)))}
                    />
                    <Input
                      className="mono h-8"
                      placeholder="IP"
                      value={h.ip}
                      onChange={(e) => setCHosts((arr) => arr.map((x, idx) => (idx === i ? { ...x, ip: e.target.value } : x)))}
                    />
                    <Button size="sm" variant="outline" onPress={() => setCHosts((arr) => arr.filter((_, idx) => idx !== i))}>
                      {t('删除')}
                    </Button>
                  </div>
                ))}
              </div>
            )}

            {formTab === 'cmd' && (
              <div className="space-y-2.5">
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                  <Input className="mono h-8" placeholder="Entrypoint" value={cEntry} onChange={(e) => setCEntry(e.target.value)} />
                  <Input className="mono h-8" placeholder="Command" value={cCmd} onChange={(e) => setCCmd(e.target.value)} />
                  <Input className="mono h-8" placeholder="WorkingDir (/app)" value={cWorkDir} onChange={(e) => setCWorkDir(e.target.value)} />
                  <Input className="mono h-8" placeholder="User (0:0)" value={cUser} onChange={(e) => setCUser(e.target.value)} />
                </div>
                <div className="flex flex-wrap gap-4 text-[12px]">
                  <HeroCheckbox checked={cStdin} onChange={setCStdin} label="stdin (-i)" />
                  <HeroCheckbox checked={cTTY} onChange={setCTTY} label="TTY (-t)" />
                  <HeroCheckbox checked={cPrivileged} onChange={setCPrivileged} label={t('特权模式 (--privileged)', 'Privileged (--privileged)')} />
                </div>
              </div>
            )}

            {formTab === 'res' && (
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('CPU 核数限制 (0 = 不限)', 'CPU Limit (cores, 0 = unlimited)')}</Label>
                  <Input type="number" step="0.5" className="mono h-8 w-full" value={String(cCpu)} onChange={(e) => setCCpu(Number(e.target.value))} />
                </div>
                <div>
                  <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('内存上限 MiB (0 = 不限)', 'Memory Limit MiB (0 = unlimited)')}</Label>
                  <Input type="number" className="mono h-8 w-full" value={String(cMemMB)} onChange={(e) => setCMemMB(Number(e.target.value))} />
                </div>
              </div>
            )}

            {formTab === 'env' && (
              <div className="space-y-3">
                <div>
                  <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('环境变量 (每行 KEY=VALUE)', 'Environment Variables (KEY=VALUE per line)')}</Label>
                  <TextArea spellCheck={false} className="mono w-full min-h-[160px] text-[12px] leading-relaxed resize-y" value={cEnvLines} onChange={(e) => setCEnvLines(e.target.value)} placeholder="TZ=Asia/Shanghai" />
                </div>
                <div>
                  <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('标签 Labels (每行 KEY=VALUE)', 'Labels (KEY=VALUE per line)')}</Label>
                  <TextArea spellCheck={false} className="mono w-full min-h-[110px] text-[12px] leading-relaxed resize-y" value={cLabelsLines} onChange={(e) => setCLabelsLines(e.target.value)} placeholder="app=web" />
                </div>
              </div>
            )}

            {formTab === 'restart' && (
              <HeroSelect
                value={cRestart}
                onChange={setCRestart}
                options={[
                  { value: 'no', label: t('no (不重启)', 'no') },
                  { value: 'unless-stopped', label: t('unless-stopped (推荐)', 'unless-stopped (Recommended)') },
                  { value: 'always', label: t('always (总是重启)', 'always') },
                  { value: 'on-failure', label: t('on-failure (失败时重启)', 'on-failure') },
                ]}
              />
            )}
              </>
            )}

            {modalMode === 'edit' && (() => {
              const purgeable = getPurgeableMounts()
              if (purgeable.length === 0) return null
              const activeCount = purgeable.filter((m) => cPurgeMounts.includes(m.source)).length
              return (
                <div className="p-2.5 rounded-xl bg-amber-500/10 border border-amber-500/30 space-y-2 text-[11px]">
                  <div className="text-amber-700 dark:text-amber-400 leading-relaxed">
                    {t(
                      '勾选后将在重建前清空对应目录内所有文件或删除命名卷，且无法回滚旧数据。',
                      'Checked directories will have all files wiped (or named volumes removed) before recreating, with no rollback.',
                    )}
                  </div>
                  <div className="space-y-1.5 max-h-36 overflow-y-auto pr-1">
                    {purgeable.map((m) => (
                      <HeroCheckbox
                        key={m.source}
                        checked={cPurgeMounts.includes(m.source)}
                        onChange={(checked) =>
                          setCPurgeMounts((prev) =>
                            checked ? [...prev.filter((x) => x !== m.source), m.source] : prev.filter((x) => x !== m.source),
                          )
                        }
                        label={
                          <span className="mono text-[11px]">
                            {m.source} → {m.target}
                          </span>
                        }
                      />
                    ))}
                  </div>
                  {activeCount > 0 && (
                    <div className="text-red-600 dark:text-red-400 font-medium">
                      {t('已选择清空 {n} 个挂载源', 'Selected {n} mount(s) to purge', { n: activeCount })}
                    </div>
                  )}
                </div>
              )
            })()}

            <div className="flex justify-end gap-2 pt-2 border-t border-[var(--border)]">
              <Button size="sm" variant="outline" isDisabled={submittingContainer} onPress={() => setCreateOpen(false)}>
                {t('取消')}
              </Button>
              <Button
                size="sm"
                variant={
                  modalMode === 'edit' && getPurgeableMounts().some((m) => cPurgeMounts.includes(m.source))
                    ? 'danger'
                    : 'primary'
                }
                isDisabled={submittingContainer}
                onPress={submitContainer}
              >
                {submittingContainer && <Spinner size="sm" color="current" />}
                {modalMode === 'edit'
                  ? getPurgeableMounts().some((m) => cPurgeMounts.includes(m.source))
                    ? t('清空数据并重建', 'Purge & Recreate')
                    : t('保存并重启', 'Save & Restart')
                  : t('确认创建', 'Create')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      <ContainerAuxModals
        t={t}
        toast={toast}
        onReload={load}
        confirm={confirm}
        mirrorsOpen={mirrorsOpen}
        setMirrorsOpen={setMirrorsOpen}
        mirrorsText={mirrorsText}
        setMirrorsText={setMirrorsText}
        registries={registries}
        editingRegId={editingRegId}
        setEditingRegId={setEditingRegId}
        regUrl={regUrl}
        setRegUrl={setRegUrl}
        regUser={regUser}
        setRegUser={setRegUser}
        regPass={regPass}
        setRegPass={setRegPass}
        pullModal={pullModal}
        setPullModal={setPullModal}
        pullRef={pullRef}
        setPullRef={setPullRef}
        volModal={volModal}
        setVolModal={setVolModal}
        volName={volName}
        setVolName={setVolName}
        netModal={netModal}
        setNetModal={setNetModal}
        netName={netName}
        setNetName={setNetName}
        netDriver={netDriver}
        setNetDriver={setNetDriver}
        netSubnet={netSubnet}
        setNetSubnet={setNetSubnet}
        netGateway={netGateway}
        setNetGateway={setNetGateway}
        tplModal={tplModal}
        setTplModal={setTplModal}
        tplName={tplName}
        setTplName={setTplName}
        tplCategory={tplCategory}
        setTplCategory={setTplCategory}
        tplYaml={tplYaml}
        setTplYaml={setTplYaml}
        appInstTpl={appInstTpl}
        setAppInstTpl={setAppInstTpl}
        appInstName={appInstName}
        setAppInstName={setAppInstName}
        appInstEnv={appInstEnv}
        setAppInstEnv={setAppInstEnv}
        appInstPurge={appInstPurge}
        setAppInstPurge={setAppInstPurge}
        tplSyncModal={tplSyncModal}
        setTplSyncModal={setTplSyncModal}
        tplSyncURL={tplSyncURL}
        setTplSyncURL={setTplSyncURL}
        tplSyncing={tplSyncing}
        setTplSyncing={setTplSyncing}
      />

      {logsModal && (
        <Modal
          title={logsModal.title}
          onClose={() => {
            logsWSRef.current?.close()
            logsWSRef.current = null
            setLogsModal(null)
          }}
          widthClass="max-w-3xl"
        >
          <div className="space-y-2">
            {onAskAI && (
              <div className="flex justify-end">
                <Button
                  size="sm"
                  variant="outline"
                  onPress={() =>
                    onAskAI(
                      lang === 'en'
                        ? `Diagnose anomalies in container ${logsModal.title} logs:\n${logsModal.text.slice(-1500)}`
                        : `请诊断容器 ${logsModal.title} 的运行日志异常：\n${logsModal.text.slice(-1500)}`,
                    )
                  }
                >
                  {t('✦ AI 诊断日志', '✦ AI Diagnose Logs')}
                </Button>
              </div>
            )}
            <pre className="mono text-[11px] bg-[var(--surface)] border border-[var(--border)] rounded p-3 max-h-[65vh] overflow-auto whitespace-pre-wrap">
              {logsModal.text}
            </pre>
          </div>
        </Modal>
      )}

      {execTarget && (
        <Modal title={`${t('容器交互终端', 'Container Shell')} · ${execTarget.name}`} onClose={() => setExecTarget(null)} widthClass="max-w-4xl">
          <div ref={execTermRef} className="h-[420px] w-full border border-[var(--border)] rounded p-1" />
        </Modal>
      )}

      {tab === 'deploy' && (
        <Suspense fallback={<LoadingCard rows={5} />}>
          <GitDeployTab toast={toast} isViewer={isViewer} />
        </Suspense>
      )}

      {filesTarget && (
        <ContainerFilesModal
          containerId={filesTarget.id}
          containerName={filesTarget.name}
          isViewer={isViewer}
          onClose={() => setFilesTarget(null)}
          toast={toast}
        />
      )}

      {metricsTarget && (
        <ContainerMetricsModal
          container={{ id: metricsTarget.id, name: metricsTarget.name }}
          onClose={() => setMetricsTarget(null)}
        />
      )}

      {quotaTarget && (
        <Modal
          title={`${t('实时调整资源配额', 'Live Resource Quota')} · ${quotaTarget.name}`}
          onClose={() => setQuotaTarget(null)}
          widthClass="max-w-sm"
        >
          <div className="space-y-3">
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('CPU 核数上限（0 = 不限制）', 'CPU Limit (cores, 0 = unlimited)')}</Label>
              <Input type="number" step="0.5" min={0} className="mono h-8 w-full" value={quotaCPUs} onChange={(e) => setQuotaCPUs(e.target.value)} />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('内存上限 MB（0 = 不限制）', 'Memory Limit (MB, 0 = unlimited)')}</Label>
              <Input type="number" min={0} className="mono h-8 w-full" value={quotaMemMB} onChange={(e) => setQuotaMemMB(e.target.value)} />
            </div>
            <div className="flex justify-end gap-2 pt-2">
              <Button size="sm" variant="outline" onPress={() => setQuotaTarget(null)}>{t('取消')}</Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  await api(`/api/v1/docker/containers/${encodeURIComponent(quotaTarget.id)}/resources`, {
                    method: 'POST',
                    body: JSON.stringify({
                      cpus: Math.max(0, Number(quotaCPUs) || 0),
                      memory_mb: Math.max(0, Math.trunc(Number(quotaMemMB) || 0)),
                    }),
                  })
                  toast(t('已更新容器 {n} 资源配额', 'Updated quota for {n}', { n: quotaTarget.name }))
                  setQuotaTarget(null)
                  load()
                }}
              >
                {t('应用', 'Apply')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {tab === 'swarm' && (
        <Suspense fallback={<LoadingCard rows={5} />}>
          <SwarmTab isViewer={isViewer} toast={toast} confirm={confirm} />
        </Suspense>
      )}

      {tab === 'k3s' && (
        <Suspense fallback={<LoadingCard rows={5} />}>
          <K3sTab isViewer={isViewer} toast={toast} confirm={confirm} />
        </Suspense>
      )}

      {rtModalOpen && rtInfo && (
        <RuntimeDetailsModal
          info={rtInfo}
          isViewer={isViewer}
          onClose={() => setRtModalOpen(false)}
          onChanged={() => {
            void reloadRtInfo()
            void load()
          }}
          toast={toast}
          confirm={confirm}
        />
      )}

      <ConfirmDialog
        open={!!delTarget}
        danger
        title={t('删除容器', 'Delete Container')}
        message={t('确认强制移除容器 "{name}"？此操作不可撤销。', 'Force remove container "{name}"? This cannot be undone.', { name: delTarget?.name || '' })}
        onCancel={() => setDelTarget(null)}
        onConfirm={async () => {
          if (!delTarget) return
          await api(`/api/v1/docker/containers/${delTarget.id}?force=1`, { method: 'DELETE', confirm: true })
          toast(t('已删除容器 {name}', 'Deleted container {name}', { name: delTarget.name }))
          setDelTarget(null)
          load()
        }}
      />

      <ConfirmDialog
        open={!!stackDelName}
        danger
        title={t('删除 Compose 编排', 'Delete Compose Stack')}
        message={t('确认停止并删除编排 {name} 及其工作目录？', 'Stop and remove stack {name} and its working directory?', { name: stackDelName || '' })}
        onCancel={() => setStackDelName(null)}
        onConfirm={async () => {
          if (!stackDelName) return
          await api(`/api/v1/docker/stacks/${encodeURIComponent(stackDelName)}`, { method: 'DELETE', confirm: true })
          toast(t('已删除编排 {name}', 'Deleted stack {name}', { name: stackDelName }))
          setStackDelName(null)
          load()
        }}
      />

      {stackLogsTarget && (
        <ComposeLogsModal
          stackName={stackLogsTarget}
          onClose={() => setStackLogsTarget(null)}
          onAskAI={onAskAI}
        />
      )}

      {watchOpen && (
        <ContainerWatchModal
          containers={containers}
          policies={watchPolicies}
          intervalHours={watchIntervalHrs}
          onClose={() => setWatchOpen(false)}
          onSaved={load}
          toast={toast}
        />
      )}

      <ConfirmDialog
        open={!!portSyncPrompt}
        title={t('检测到绑定网站端口已变更', 'Update Bound Website Upstream')}
        message={t(
          '容器端口已变更，网站 {dom} 当前仍指向 {old}。是否一键同步更新为 {next}？',
          'Site {dom} still points to {old}. Update upstream to {next}?',
          {
            dom: portSyncPrompt?.domain || '',
            old: portSyncPrompt?.oldTarget || '',
            next: portSyncPrompt?.newTarget || '',
          },
        )}
        confirmText={t('同步更新网站', 'Update Website')}
        onCancel={() => setPortSyncPrompt(null)}
        onConfirm={async () => {
          if (!portSyncPrompt) return
          const target = portSyncPrompt
          setPortSyncPrompt(null)
          await api(`/api/v1/websites/${target.siteId}`, {
            method: 'PUT',
            body: JSON.stringify({ proxy_target: target.newTarget }),
          })
          toast(t('已同步更新网站 {dom} 反代地址', 'Updated {dom} upstream', { dom: target.domain }))
          load()
        }}
      />

      <RegistryWebhooksModal open={webhooksOpen} onClose={() => setWebhooksOpen(false)} toast={toast} isViewer={isViewer} />

      {confirmDialog}
    </PageShell>
  )
}
