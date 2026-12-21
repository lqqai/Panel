export interface ContainerItem {
  id: string
  name: string
  image: string
  state: string
  status: string
  ports: string
}

export interface ContainerUpdateItem {
  container_id: string
  container_name: string
  image: string
  local_digest?: string
  remote_digest?: string
  status: 'update_available' | 'up_to_date' | 'pinned' | 'error'
  update_available: boolean
  error?: string
  checked_at: number
}

export interface ImageItem {
  id: string
  tags: string[]
  size: number
  created: number
}

export interface AppTemplate {
  id: string
  slug: string
  name: string
  category: string
  version: string
  compose_yaml: string
  env_schema_json?: string
  source_url?: string
  is_builtin?: boolean
}

export interface VolumeItem {
  name: string
  driver: string
  mountpoint: string
  created_at: string
  used_by: string[]
}

export interface NetworkItem {
  id: string
  name: string
  driver: string
  scope: string
  subnet: string
  gateway: string
  internal: boolean
  containers: string[]
}

export interface ComposeStack {
  id: string
  name: string
  work_dir: string
  compose_yaml: string
  env: string
  status: string
  updated_at: number
}

export interface RegistryItem {
  id: string
  name: string
  registry_url: string
  username: string
}

export interface ContainerStatItem {
  id: string
  name: string
  cpu_perc: string
  mem_usage: string
  mem_perc: string
}

export interface ContainerPortSpec {
  host_ip: string
  host_port: number
  container_port: number
  protocol: string
}

export interface ContainerNetworkSpec {
  network: string
  mac_address: string
  ipv4: string
  ipv6: string
}

export interface ContainerMountSpec {
  type: string
  source: string
  target: string
  read_only: boolean
}

export interface ContainerExtraHostSpec {
  hostname: string
  ip: string
}

export interface ContainerSpec {
  name: string
  image: string
  force_pull?: boolean
  auto_remove?: boolean
  publish_all_ports?: boolean
  ports?: ContainerPortSpec[]
  networks?: ContainerNetworkSpec[]
  mounts?: ContainerMountSpec[]
  extra_hosts?: ContainerExtraHostSpec[]
  entrypoint?: string[]
  command?: string[]
  working_dir?: string
  user?: string
  open_stdin?: boolean
  tty?: boolean
  privileged?: boolean
  resources?: {
    nano_cpus?: number
    cpu_shares?: number
    memory_bytes?: number
    shm_size_bytes?: number
  }
  env?: string[]
  labels?: Record<string, string>
  restart_policy?: {
    name: string
    maximum_retry_count?: number
  }
  cap_add?: string[]
  devices?: string[]
  gpus?: string
  purge_mounts?: string[]
}

export interface ContainerInspectResp {
  id: string
  name: string
  running: boolean
  auto_remove: boolean
  spec: ContainerSpec
}

const BLOCKED_PURGE_ROOTS = new Set([
  '/',
  '/bin',
  '/boot',
  '/dev',
  '/etc',
  '/home',
  '/lib',
  '/lib64',
  '/opt',
  '/proc',
  '/root',
  '/run',
  '/sbin',
  '/sys',
  '/tmp',
  '/usr',
  '/var',
  '/var/lib',
  '/var/run',
  '/opt/panel',
  '/var/lib/panel',
  '/media',
  '/mnt',
  '/srv',
  '/data',
])

export function isPurgeableMount(m: ContainerMountSpec): boolean {
  const src = (m.source || '').trim()
  const tgt = (m.target || '').trim()
  if (!src || !tgt || m.read_only) return false
  if (src.startsWith('/var/run/docker.sock') || src.startsWith('/etc/localtime') || src.startsWith('/etc/timezone')) {
    return false
  }
  if (src.startsWith('/')) {
    const clean = src.length > 1 ? src.replace(/\/+$/, '') : src
    return !BLOCKED_PURGE_ROOTS.has(clean)
  }
  return /^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$/.test(src)
}

export function splitShellArgs(input: string): string[] {
  const s = input.trim()
  if (!s) return []
  const out: string[] = []
  let cur = ''
  let quote: '"' | "'" | '' = ''
  let hasToken = false
  for (let i = 0; i < s.length; i++) {
    const ch = s[i]
    if (quote) {
      if (ch === '\\' && quote === '"' && i + 1 < s.length) {
        cur += s[++i]
      } else if (ch === quote) {
        quote = ''
      } else {
        cur += ch
      }
      hasToken = true
    } else if (ch === '"' || ch === "'") {
      quote = ch
      hasToken = true
    } else if (/\s/.test(ch)) {
      if (hasToken) {
        out.push(cur)
        cur = ''
        hasToken = false
      }
    } else if (ch === '\\' && i + 1 < s.length) {
      cur += s[++i]
      hasToken = true
    } else {
      cur += ch
      hasToken = true
    }
  }
  if (hasToken) out.push(cur)
  return out
}

export function formatShellArgs(args?: string[]): string {
  if (!Array.isArray(args) || args.length === 0) return ''
  return args
    .map((a) => (/[\s"'\\]/.test(a) ? `"${a.replace(/\\/g, '\\\\').replace(/"/g, '\\"')}"` : a))
    .join(' ')
}

export function labelsToLines(labels?: Record<string, string>): string {
  if (!labels) return ''
  return Object.keys(labels)
    .sort()
    .map((k) => `${k}=${labels[k] ?? ''}`)
    .join('\n')
}

export function linesToLabels(text: string): Record<string, string> {
  const out: Record<string, string> = {}
  for (const raw of text.split('\n')) {
    const line = raw.trim()
    if (!line) continue
    const idx = line.indexOf('=')
    if (idx <= 0) continue
    const k = line.slice(0, idx).trim()
    const v = line.slice(idx + 1)
    if (k) out[k] = v
  }
  return out
}

export function nextCloneName(base: string, existing: ContainerItem[]): string {
  const names = new Set(existing.map((c) => c.name))
  const clean = (base || 'container').replace(/^-+/, '')
  const candidate = `${clean}-copy`
  if (!names.has(candidate)) return candidate
  let idx = 2
  while (names.has(`${clean}-copy-${idx}`)) idx++
  return `${clean}-copy-${idx}`
}
