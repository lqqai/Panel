import type { RuntimeEntry, RuntimeInfo, RuntimeName, RuntimePreference, Tone } from './orchestratorTypes'

export const MAX_REPLICAS = 1000

type TFn = (zh: string, en?: string) => string

const K8S_LABEL = /^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$/
const K8S_NAME = /^[a-z0-9]([-a-z0-9.]{0,251}[a-z0-9])?$/
const SWARM_REF = /^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$/
const STACK_NAME = /^[a-zA-Z0-9][a-zA-Z0-9_-]{0,62}$/
const ENV_KEY = /^[A-Za-z_][A-Za-z0-9_]{0,127}$/
const K3S_VERSION = /^v\d+\.\d+\.\d+(\+k3s\d+)?$/

export const isK8sNamespace = (s: string) => K8S_LABEL.test(s.trim())
export const isK8sName = (s: string) => K8S_NAME.test(s.trim())
export const isSwarmRef = (s: string) => SWARM_REF.test(s.trim())
export const isStackName = (s: string) => STACK_NAME.test(s.trim())
export const isK3sVersion = (s: string) => s.trim() === '' || K3S_VERSION.test(s.trim())

/** Parses a replica count typed by the user; null when not an integer in 0..MAX_REPLICAS. */
export function parseReplicaInput(raw: string): number | null {
  const s = raw.trim()
  if (!/^\d{1,4}$/.test(s)) return null
  const n = Number(s)
  return n >= 0 && n <= MAX_REPLICAS ? n : null
}

/** ok = converged, warn = still converging / partially up, muted = scaled to zero. */
export function replicaTone(running: number, desired: number): Tone {
  if (desired === 0) return 'muted'
  return running >= desired ? 'ok' : 'warn'
}

export function podTone(status: string): Tone {
  const s = status.trim()
  if (s === 'Running' || s === 'Completed' || s === 'Succeeded') return 'ok'
  if (s === 'Pending' || s === 'Terminating' || s === 'ContainerCreating' || s === 'PodInitializing' || s.startsWith('Init:')) {
    return /Error|BackOff|Crash/.test(s) ? 'bad' : 'warn'
  }
  if (s === '' || s === 'Unknown') return 'muted'
  return 'bad'
}

export function swarmNodeTone(status: string, availability: string): Tone {
  if (status.toLowerCase() !== 'ready') return 'bad'
  return availability.toLowerCase() === 'active' ? 'ok' : 'warn'
}

export function updateStateTone(state: string | undefined): Tone {
  const s = (state || '').toLowerCase()
  if (!s) return 'muted'
  if (s === 'completed') return 'ok'
  if (s === 'updating' || s === 'rollback_started') return 'warn'
  return 'bad' // paused, rollback_completed, rollback_paused...
}

export function taskTone(current: string, desired: string): Tone {
  const c = current.toLowerCase()
  if (c.startsWith('running')) return 'ok'
  if (c.startsWith('failed') || c.startsWith('rejected') || c.startsWith('orphaned')) return desired.toLowerCase() === 'shutdown' ? 'muted' : 'bad'
  if (c.startsWith('shutdown') || c.startsWith('complete')) return 'muted'
  return 'warn'
}

export function toneChipColor(tone: Tone): 'success' | 'warning' | 'danger' | 'default' {
  return tone === 'ok' ? 'success' : tone === 'warn' ? 'warning' : tone === 'bad' ? 'danger' : 'default'
}

/** Compact relative age: 45s, 12m, 5h, 3d, 8mo, 2y. */
export function formatAge(createdUnix: number | undefined, nowUnix: number = Math.floor(Date.now() / 1000)): string {
  if (!createdUnix || createdUnix <= 0) return '-'
  const d = Math.max(0, nowUnix - createdUnix)
  if (d < 60) return `${d}s`
  if (d < 3600) return `${Math.floor(d / 60)}m`
  if (d < 86400) return `${Math.floor(d / 3600)}h`
  if (d < 86400 * 60) return `${Math.floor(d / 86400)}d`
  if (d < 86400 * 365) return `${Math.floor(d / (86400 * 30))}mo`
  return `${Math.floor(d / (86400 * 365))}y`
}

/** Splits KEY=VALUE lines (comments/blank ignored). `invalid` lists keys that are not valid env names. */
export function parseEnvLines(text: string): { env: string[]; invalid: string[] } {
  const env: string[] = []
  const invalid: string[] = []
  for (const raw of text.split('\n')) {
    const line = raw.replace(/\r$/, '').trim()
    if (!line || line.startsWith('#')) continue
    const eq = line.indexOf('=')
    const key = eq < 0 ? line : line.slice(0, eq)
    if (eq < 0 || !ENV_KEY.test(key)) {
      invalid.push(key)
      continue
    }
    env.push(line)
  }
  return { env, invalid }
}

export function filterRows<T>(rows: T[], query: string, pick: (row: T) => string[]): T[] {
  const q = query.trim().toLowerCase()
  if (!q) return rows
  return rows.filter((r) => pick(r).some((v) => (v || '').toLowerCase().includes(q)))
}

export interface OrchestratorTabs {
  swarm: boolean
  k3s: boolean
}

/** Tabs are only offered when the node actually runs the matching orchestrator. */
export function visibleOrchestratorTabs(info: RuntimeInfo | null | undefined): OrchestratorTabs {
  if (!info) return { swarm: false, k3s: false }
  const swarmStates = ['active', 'pending', 'locked', 'error']
  return {
    swarm: Boolean(info.swarm?.installed) && swarmStates.includes(info.swarm.state),
    k3s: Boolean(info.k3s?.supported && info.k3s.installed && info.k3s.role !== 'agent'),
  }
}

export function runtimeEntry(info: RuntimeInfo | null | undefined, name: RuntimeName): RuntimeEntry | undefined {
  return info?.runtimes?.find((r) => r.name === name)
}

export function runtimeDisplayName(name: string): string {
  return name === 'podman' ? 'Podman' : name === 'docker' ? 'Docker' : name
}

/** "Docker 26.1.4" / "Podman 4.9.3 (rootless)". */
export function activeRuntimeLabel(info: RuntimeInfo | null | undefined): string {
  if (!info) return ''
  const rt = runtimeEntry(info, info.active)
  const base = runtimeDisplayName(info.active)
  if (!rt || !rt.available) return base
  return `${base}${rt.version ? ' ' + rt.version : ''}${rt.rootless ? ' (rootless)' : ''}`
}

export function preferenceOptions(info: RuntimeInfo | null | undefined, t: TFn): { value: RuntimePreference; label: string }[] {
  const mark = (n: RuntimeName) => {
    const rt = runtimeEntry(info, n)
    return rt && rt.available ? '' : ` · ${t('未检测到', 'not detected')}`
  }
  return [
    { value: 'auto', label: t('自动（优先 Docker）', 'Auto (Docker first)') },
    { value: 'docker', label: `Docker${mark('docker')}` },
    { value: 'podman', label: `Podman${mark('podman')}` },
  ]
}

export function runtimeReasonText(code: string | undefined, t: TFn): string {
  switch (code) {
    case 'cli_missing':
      return t('未安装命令行', 'CLI not installed')
    case 'socket_not_found':
      return t('未找到 API Socket', 'API socket not found')
    case 'socket_not_active':
      return t('Socket 未启用，可执行 systemctl enable --now podman.socket', 'Socket inactive — run systemctl enable --now podman.socket')
    case 'daemon_unreachable':
      return t('守护进程无法连接', 'Daemon unreachable')
    case 'served_by_podman':
      return t('docker.sock 由 Podman 提供（podman-docker）', 'docker.sock is served by Podman (podman-docker)')
    case 'unsupported_os':
      return t('当前系统不支持', 'Not supported on this OS')
    case 'not_installed':
      return t('未安装', 'Not installed')
    case 'podman_runtime':
      return t('当前运行时为 Podman，不支持 Swarm', 'Swarm is unavailable while Podman is the active runtime')
    case 'agent_only':
      return t('仅 K3s Agent 节点，无 API Server', 'K3s agent-only node (no API server)')
    case 'no_kubectl':
      return t('未找到 kubectl', 'kubectl not found')
    case 'api_unreachable':
      return t('K3s API Server 无法连接', 'K3s API server unreachable')
    default:
      return ''
  }
}

export function swarmStateText(state: string, t: TFn): string {
  switch (state) {
    case 'active':
      return t('已启用', 'Active')
    case 'inactive':
      return t('未启用', 'Inactive')
    case 'pending':
      return t('加入中', 'Pending')
    case 'locked':
      return t('已锁定', 'Locked')
    case 'error':
      return t('异常', 'Error')
    case 'unsupported':
      return t('不支持', 'Unsupported')
    default:
      return t('不可用', 'Unavailable')
  }
}

export function ageSort<T extends { created_at: number }>(rows: T[]): T[] {
  return [...rows].sort((a, b) => b.created_at - a.created_at)
}
