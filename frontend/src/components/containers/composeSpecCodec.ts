import { parse, stringify } from 'yaml'
import {
  ContainerExtraHostSpec,
  ContainerMountSpec,
  ContainerNetworkSpec,
  ContainerPortSpec,
  ContainerSpec,
  splitShellArgs,
} from './containerHelpers'

export const DEFAULT_CONTAINER_COMPOSE_YAML = `services:
  app:
    image: nginx:alpine
    container_name: my-app
    restart: unless-stopped
    ports:
      - "8080:80"
`

function toServiceName(name?: string): string {
  const clean = (name || '')
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9_-]+/g, '-')
    .replace(/^-+|-+$/g, '')
  return clean || 'app'
}

export function parseByteSize(raw: unknown): number {
  if (typeof raw === 'number' && Number.isFinite(raw) && raw > 0) {
    return Math.round(raw)
  }
  if (typeof raw !== 'string') return 0
  const s = raw.trim().toLowerCase()
  if (!s) return 0
  const m = s.match(/^([0-9]+(?:\.[0-9]+)?)\s*([kmgt]?i?b?)?$/)
  if (!m) return 0
  const num = parseFloat(m[1])
  if (!Number.isFinite(num) || num <= 0) return 0
  const unit = m[2] || 'b'
  const mult =
    unit.startsWith('t')
      ? 1024 ** 4
      : unit.startsWith('g')
        ? 1024 ** 3
        : unit.startsWith('m')
          ? 1024 ** 2
          : unit.startsWith('k')
            ? 1024
            : 1
  return Math.round(num * mult)
}

function formatMemoryMB(bytes?: number): string | undefined {
  if (!bytes || bytes <= 0) return undefined
  return `${Math.max(1, Math.round(bytes / (1024 * 1024)))}m`
}

function isSpecialNetworkMode(mode: string): boolean {
  const m = mode.trim().toLowerCase()
  return m === 'host' || m === 'none' || m.startsWith('container:') || m.startsWith('service:')
}

export function specToComposeYAML(spec: ContainerSpec): string {
  const svcName = toServiceName(spec.name)
  const svc: Record<string, unknown> = {
    image: (spec.image || '').trim(),
  }
  if (spec.name && spec.name.trim()) {
    svc.container_name = spec.name.trim()
  }
  if (spec.restart_policy?.name && spec.restart_policy.name !== 'no') {
    if (spec.restart_policy.name === 'on-failure' && (spec.restart_policy.maximum_retry_count || 0) > 0) {
      svc.restart = `on-failure:${spec.restart_policy.maximum_retry_count}`
    } else {
      svc.restart = spec.restart_policy.name
    }
  } else if (spec.restart_policy?.name === 'no') {
    svc.restart = 'no'
  }
  if (spec.force_pull) {
    svc.pull_policy = 'always'
  }

  const nets = (spec.networks || []).filter((n) => n.network && n.network.trim())
  const externalNetworks: Record<string, { external: true }> = {}
  if (nets.length === 1 && isSpecialNetworkMode(nets[0].network)) {
    svc.network_mode = nets[0].network.trim()
  } else if (nets.length > 0) {
    const hasCustom = nets.length > 1 || nets.some((n) => n.network !== 'bridge' || n.ipv4 || n.ipv6 || n.mac_address)
    if (hasCustom) {
      const mac = nets.find((n) => n.mac_address?.trim())?.mac_address?.trim()
      if (mac) svc.mac_address = mac
      const hasStaticIP = nets.some((n) => n.ipv4?.trim() || n.ipv6?.trim())
      if (hasStaticIP) {
        const netMap: Record<string, Record<string, string>> = {}
        for (const n of nets) {
          const nn = n.network.trim()
          const cfg: Record<string, string> = {}
          if (n.ipv4?.trim()) cfg.ipv4_address = n.ipv4.trim()
          if (n.ipv6?.trim()) cfg.ipv6_address = n.ipv6.trim()
          netMap[nn] = cfg
          if (nn !== 'bridge') externalNetworks[nn] = { external: true }
        }
        svc.networks = netMap
      } else {
        svc.networks = nets.map((n) => n.network.trim())
        for (const n of nets) {
          const nn = n.network.trim()
          if (nn !== 'bridge') externalNetworks[nn] = { external: true }
        }
      }
    }
  }

  const ports = (spec.ports || []).filter((p) => p.host_port > 0 && p.container_port > 0)
  if (ports.length > 0) {
    svc.ports = ports.map((p) => {
      const proto = p.protocol && p.protocol.toLowerCase() !== 'tcp' ? `/${p.protocol.toLowerCase()}` : ''
      const ip = (p.host_ip || '').trim()
      if (ip && ip !== '0.0.0.0' && ip !== '::') {
        const host = ip.includes(':') && !ip.startsWith('[') ? `[${ip}]` : ip
        return `${host}:${p.host_port}:${p.container_port}${proto}`
      }
      return `${p.host_port}:${p.container_port}${proto}`
    })
  }

  const mounts = (spec.mounts || []).filter((m) => m.source?.trim() && m.target?.trim())
  const externalVolumes: Record<string, { external: true }> = {}
  if (mounts.length > 0) {
    svc.volumes = mounts.map((m) => {
      const src = m.source.trim()
      const tgt = m.target.trim()
      const ro = m.read_only ? ':ro' : ''
      if (m.type === 'volume' || (!src.startsWith('/') && !src.startsWith('.'))) {
        externalVolumes[src] = { external: true }
      }
      return `${src}:${tgt}${ro}`
    })
  }

  const extraHosts = (spec.extra_hosts || []).filter((h) => h.hostname?.trim() && h.ip?.trim())
  if (extraHosts.length > 0) {
    svc.extra_hosts = extraHosts.map((h) => `${h.hostname.trim()}:${h.ip.trim()}`)
  }

  const envList = (spec.env || []).map((e) => e.trim()).filter(Boolean)
  if (envList.length > 0) {
    svc.environment = envList
  }

  if (spec.labels && Object.keys(spec.labels).length > 0) {
    const sorted: Record<string, string> = {}
    for (const k of Object.keys(spec.labels).sort()) {
      sorted[k] = String(spec.labels[k] ?? '')
    }
    svc.labels = sorted
  }

  if (spec.entrypoint && spec.entrypoint.length > 0) {
    svc.entrypoint = spec.entrypoint
  }
  if (spec.command && spec.command.length > 0) {
    svc.command = spec.command
  }
  if (spec.working_dir?.trim()) {
    svc.working_dir = spec.working_dir.trim()
  }
  if (spec.user?.trim()) {
    svc.user = spec.user.trim()
  }
  if (spec.open_stdin) svc.stdin_open = true
  if (spec.tty) svc.tty = true
  if (spec.privileged) svc.privileged = true
  if (spec.cap_add && spec.cap_add.length > 0) svc.cap_add = spec.cap_add
  if (spec.devices && spec.devices.length > 0) svc.devices = spec.devices

  if (spec.resources?.nano_cpus && spec.resources.nano_cpus > 0) {
    svc.cpus = Number((spec.resources.nano_cpus / 1e9).toFixed(2))
  }
  if (spec.resources?.cpu_shares && spec.resources.cpu_shares > 0) {
    svc.cpu_shares = spec.resources.cpu_shares
  }
  const mem = formatMemoryMB(spec.resources?.memory_bytes)
  if (mem) svc.mem_limit = mem
  const shm = formatMemoryMB(spec.resources?.shm_size_bytes)
  if (shm) svc.shm_size = shm

  const doc: Record<string, unknown> = {
    services: {
      [svcName]: svc,
    },
  }
  if (Object.keys(externalNetworks).length > 0) {
    doc.networks = externalNetworks
  }
  if (Object.keys(externalVolumes).length > 0) {
    doc.volumes = externalVolumes
  }
  return stringify(doc, { indent: 2, lineWidth: 0 })
}

function parsePortEntry(entry: unknown): ContainerPortSpec | null {
  if (entry && typeof entry === 'object' && !Array.isArray(entry)) {
    const obj = entry as Record<string, unknown>
    const hp = Number(obj.published ?? obj.host_port ?? 0)
    const cp = Number(obj.target ?? obj.container_port ?? 0)
    if (hp > 0 && cp > 0) {
      return {
        host_ip: String(obj.host_ip ?? '').trim(),
        host_port: hp,
        container_port: cp,
        protocol: String(obj.protocol ?? 'tcp').trim().toLowerCase() || 'tcp',
      }
    }
    return null
  }
  const raw = String(entry ?? '').trim()
  if (!raw) return null
  const [addrPart, protoRaw] = raw.split('/', 2)
  const protocol = (protoRaw || 'tcp').trim().toLowerCase() || 'tcp'

  // Handle IPv6 like [::1]:8080:80
  if (addrPart.startsWith('[')) {
    const endBracket = addrPart.indexOf(']')
    if (endBracket > 0) {
      const hip = addrPart.slice(1, endBracket)
      const rest = addrPart.slice(endBracket + 1).replace(/^:/, '').split(':')
      if (rest.length === 2) {
        const hp = Number(rest[0])
        const cp = Number(rest[1])
        if (hp > 0 && cp > 0) return { host_ip: hip, host_port: hp, container_port: cp, protocol }
      }
    }
  }
  const parts = addrPart.split(':')
  if (parts.length === 3) {
    const hp = Number(parts[1])
    const cp = Number(parts[2])
    if (hp > 0 && cp > 0) return { host_ip: parts[0].trim(), host_port: hp, container_port: cp, protocol }
  } else if (parts.length === 2) {
    const hp = Number(parts[0])
    const cp = Number(parts[1])
    if (hp > 0 && cp > 0) return { host_ip: '', host_port: hp, container_port: cp, protocol }
  }
  return null
}

function parseVolumeEntry(entry: unknown): ContainerMountSpec | null {
  if (entry && typeof entry === 'object' && !Array.isArray(entry)) {
    const obj = entry as Record<string, unknown>
    const source = String(obj.source ?? '').trim()
    const target = String(obj.target ?? '').trim()
    if (!source || !target) return null
    const rawType = String(obj.type ?? '').trim().toLowerCase()
    const type = rawType === 'bind' || rawType === 'volume' ? rawType : source.startsWith('/') || source.startsWith('.') ? 'bind' : 'volume'
    return { type, source, target, read_only: Boolean(obj.read_only) }
  }
  const raw = String(entry ?? '').trim()
  if (!raw) return null
  const parts = raw.split(':')
  if (parts.length < 2) return null
  const source = parts[0].trim()
  const target = parts[1].trim()
  if (!source || !target) return null
  const mode = (parts[2] || '').trim().toLowerCase()
  const type = source.startsWith('/') || source.startsWith('.') ? 'bind' : 'volume'
  return { type, source, target, read_only: mode === 'ro' || mode.split(',').includes('ro') }
}

function parseKeyValList(raw: unknown): string[] {
  if (Array.isArray(raw)) {
    return raw.map((x) => String(x).trim()).filter(Boolean)
  }
  if (raw && typeof raw === 'object') {
    const out: string[] = []
    for (const [k, v] of Object.entries(raw as Record<string, unknown>)) {
      out.push(`${k}=${v === null || v === undefined ? '' : String(v)}`)
    }
    return out
  }
  return []
}

function parseLabelsMap(raw: unknown): Record<string, string> {
  const out: Record<string, string> = {}
  if (Array.isArray(raw)) {
    for (const item of raw) {
      const s = String(item).trim()
      const idx = s.indexOf('=')
      if (idx > 0) out[s.slice(0, idx).trim()] = s.slice(idx + 1)
    }
  } else if (raw && typeof raw === 'object') {
    for (const [k, v] of Object.entries(raw as Record<string, unknown>)) {
      out[k] = v === null || v === undefined ? '' : String(v)
    }
  }
  return out
}

function parseCmdField(raw: unknown): string[] {
  if (Array.isArray(raw)) {
    return raw.map((x) => String(x))
  }
  if (typeof raw === 'string') {
    return splitShellArgs(raw)
  }
  return []
}

export function composeYAMLToSpec(
  yamlText: string,
  baseSpec?: Partial<ContainerSpec>,
): { spec?: ContainerSpec; serviceName?: string; extraServicesCount?: number; error?: string } {
  const trimmed = (yamlText || '').trim()
  if (!trimmed) {
    return { error: 'Compose YAML 内容不能为空' }
  }
  let parsed: unknown
  try {
    parsed = parse(trimmed)
  } catch (e) {
    return { error: `YAML 语法错误: ${e instanceof Error ? e.message : String(e)}` }
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    return { error: 'YAML 根节点必须为对象（包含 services 或单个服务配置）' }
  }

  const root = parsed as Record<string, unknown>
  let serviceName = toServiceName(baseSpec?.name)
  let svc: Record<string, unknown>
  let extraServicesCount = 0

  if (root.services && typeof root.services === 'object' && !Array.isArray(root.services)) {
    const services = root.services as Record<string, unknown>
    const keys = Object.keys(services).filter((k) => services[k] && typeof services[k] === 'object' && !Array.isArray(services[k]))
    if (keys.length === 0) {
      return { error: 'services 下未找到有效的服务定义' }
    }
    const desiredName = (baseSpec?.name || '').trim()
    let picked = keys[0]
    if (desiredName) {
      const match = keys.find((k) => {
        const sObj = services[k] as Record<string, unknown>
        return k === desiredName || String(sObj.container_name || '').trim() === desiredName
      })
      if (match) picked = match
    }
    serviceName = picked
    svc = services[picked] as Record<string, unknown>
    extraServicesCount = Math.max(0, keys.length - 1)
  } else if (typeof root.image === 'string') {
    svc = root
  } else {
    return { error: '未找到 services 字段或 image 字段' }
  }

  const image = String(svc.image ?? '').trim()
  if (!image) {
    return { error: `服务 "${serviceName}" 缺少 image 字段` }
  }

  const name = String(svc.container_name ?? baseSpec?.name ?? '').trim()

  const ports: ContainerPortSpec[] = []
  if (Array.isArray(svc.ports)) {
    for (const p of svc.ports) {
      const parsedPort = parsePortEntry(p)
      if (parsedPort) ports.push(parsedPort)
    }
  }

  const mounts: ContainerMountSpec[] = []
  if (Array.isArray(svc.volumes)) {
    for (const v of svc.volumes) {
      const parsedVol = parseVolumeEntry(v)
      if (parsedVol) mounts.push(parsedVol)
    }
  }

  const topMac = String(svc.mac_address ?? '').trim()
  const networks: ContainerNetworkSpec[] = []
  if (typeof svc.network_mode === 'string' && svc.network_mode.trim()) {
    networks.push({ network: svc.network_mode.trim(), mac_address: topMac, ipv4: '', ipv6: '' })
  } else if (Array.isArray(svc.networks)) {
    svc.networks.forEach((n, idx) => {
      const nn = String(n).trim()
      if (nn) {
        networks.push({ network: nn, mac_address: idx === 0 ? topMac : '', ipv4: '', ipv6: '' })
      }
    })
  } else if (svc.networks && typeof svc.networks === 'object') {
    let idx = 0
    for (const [nn, val] of Object.entries(svc.networks as Record<string, unknown>)) {
      const obj = val && typeof val === 'object' ? (val as Record<string, unknown>) : {}
      networks.push({
        network: nn.trim(),
        mac_address: String(obj.mac_address ?? (idx === 0 ? topMac : '')).trim(),
        ipv4: String(obj.ipv4_address ?? obj.ipv4 ?? '').trim(),
        ipv6: String(obj.ipv6_address ?? obj.ipv6 ?? '').trim(),
      })
      idx++
    }
  }
  if (networks.length === 0) {
    networks.push({ network: 'bridge', mac_address: topMac, ipv4: '', ipv6: '' })
  }

  const extraHosts: ContainerExtraHostSpec[] = []
  if (Array.isArray(svc.extra_hosts)) {
    for (const h of svc.extra_hosts) {
      const s = String(h).trim()
      const sep = s.includes('=') && !s.includes(':') ? '=' : ':'
      const idx = s.indexOf(sep)
      if (idx > 0) {
        const hostname = s.slice(0, idx).trim()
        const ip = s.slice(idx + 1).trim()
        if (hostname && ip) extraHosts.push({ hostname, ip })
      }
    }
  } else if (svc.extra_hosts && typeof svc.extra_hosts === 'object') {
    for (const [hostname, ip] of Object.entries(svc.extra_hosts as Record<string, unknown>)) {
      const h = hostname.trim()
      const i = String(ip ?? '').trim()
      if (h && i) extraHosts.push({ hostname: h, ip: i })
    }
  }

  let restartName = 'unless-stopped'
  let restartMaxRetry = 0
  if (typeof svc.restart === 'string' && svc.restart.trim()) {
    const parts = svc.restart.trim().split(':', 2)
    restartName = parts[0].trim()
    if (parts.length === 2) {
      restartMaxRetry = Math.max(0, parseInt(parts[1], 10) || 0)
    } else if (restartName === 'on-failure') {
      restartMaxRetry = 3
    }
  } else if (svc.restart === undefined && baseSpec?.restart_policy?.name) {
    restartName = baseSpec.restart_policy.name
    restartMaxRetry = baseSpec.restart_policy.maximum_retry_count || 0
  }

  const deploy = svc.deploy && typeof svc.deploy === 'object' ? (svc.deploy as Record<string, unknown>) : undefined
  const deployLimits =
    deploy?.resources && typeof deploy.resources === 'object'
      ? ((deploy.resources as Record<string, unknown>).limits as Record<string, unknown> | undefined)
      : undefined
  const rawCpus = svc.cpus ?? deployLimits?.cpus
  const cpuCores = rawCpus !== undefined ? Number(rawCpus) || 0 : 0
  const memBytes = parseByteSize(svc.mem_limit ?? deployLimits?.memory)
  const shmBytes = parseByteSize(svc.shm_size)
  const cpuShares = svc.cpu_shares !== undefined ? Math.max(0, Number(svc.cpu_shares) || 0) : (baseSpec?.resources?.cpu_shares || 0)

  const pullPolicy = String(svc.pull_policy ?? '').trim().toLowerCase()
  const spec: ContainerSpec = {
    name,
    image,
    force_pull: pullPolicy === 'always' || Boolean(baseSpec?.force_pull),
    auto_remove: Boolean(baseSpec?.auto_remove),
    publish_all_ports: Boolean(baseSpec?.publish_all_ports),
    ports,
    networks,
    mounts,
    extra_hosts: extraHosts,
    entrypoint: parseCmdField(svc.entrypoint),
    command: parseCmdField(svc.command),
    working_dir: String(svc.working_dir ?? '').trim(),
    user: String(svc.user ?? '').trim(),
    open_stdin: Boolean(svc.stdin_open),
    tty: Boolean(svc.tty),
    privileged: Boolean(svc.privileged),
    resources: {
      nano_cpus: cpuCores > 0 ? Math.round(cpuCores * 1e9) : 0,
      cpu_shares: cpuShares,
      memory_bytes: memBytes,
      shm_size_bytes: shmBytes || (baseSpec?.resources?.shm_size_bytes || 0),
    },
    env: parseKeyValList(svc.environment),
    labels: parseLabelsMap(svc.labels),
    restart_policy: { name: restartName, maximum_retry_count: restartMaxRetry },
    cap_add: Array.isArray(svc.cap_add) ? svc.cap_add.map((x) => String(x).trim()).filter(Boolean) : baseSpec?.cap_add,
    devices: Array.isArray(svc.devices) ? svc.devices.map((x) => String(x).trim()).filter(Boolean) : baseSpec?.devices,
    gpus: baseSpec?.gpus,
  }
  return { spec, serviceName, extraServicesCount }
}
