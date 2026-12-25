export function randomSecret(len = 24): string {
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789'
  const bytes = new Uint8Array(len)
  if (typeof globalThis.crypto?.getRandomValues === 'function') {
    globalThis.crypto.getRandomValues(bytes)
  } else {
    for (let i = 0; i < len; i++) bytes[i] = Math.floor(Math.random() * 256)
  }
  let out = ''
  for (let i = 0; i < len; i++) {
    out += alphabet[bytes[i] % alphabet.length]
  }
  return out
}

export function formatHostForURL(host: string): string {
  const h = host.trim()
  if (!h) return ''
  if (h.startsWith('[') && h.endsWith(']')) return h
  if (h.includes(':')) return `[${h}]`
  return h
}

function stripTomlComment(line: string): string {
  let inQuote: '"' | "'" | null = null
  for (let i = 0; i < line.length; i++) {
    const ch = line[i]
    if ((ch === '"' || ch === "'") && line[i - 1] !== '\\') {
      if (inQuote === ch) inQuote = null
      else if (!inQuote) inQuote = ch
    } else if (ch === '#' && !inQuote) {
      return line.slice(0, i)
    }
  }
  return line
}

function parseTomlMap(cfg: string): Record<string, string> {
  const out: Record<string, string> = {}
  for (const raw of cfg.split(/\r?\n/)) {
    const clean = stripTomlComment(raw).trim()
    if (!clean || clean.startsWith('[')) continue
    const eq = clean.indexOf('=')
    if (eq <= 0) continue
    const key = clean.slice(0, eq).trim().toLowerCase()
    const val = clean.slice(eq + 1).trim().replace(/^["']|["']$/g, '')
    out[key] = val
  }
  return out
}

export function extractTsubasaPassword(cfg: string): string {
  return (parseTomlMap(cfg).password || '').trim()
}

export function replaceTsubasaPassword(cfg: string, secret: string): string {
  const re = /^(\s*password\s*=\s*)("([^"]*)"|'([^']*)')/m
  if (re.test(cfg)) {
    return cfg.replace(re, `$1"${secret}"`)
  }
  const sep = cfg && !cfg.endsWith('\n') ? '\n' : ''
  return `${cfg}${sep}password    = "${secret}"\n`
}

export function extractHy2Password(cfg: string): string {
  let inAuth = false
  for (const raw of cfg.split(/\r?\n/)) {
    const trim = raw.trim()
    if (!trim || trim.startsWith('#')) continue
    const isTop = !raw.startsWith(' ') && !raw.startsWith('\t')
    if (isTop) {
      inAuth = trim.startsWith('auth:')
      continue
    }
    if (inAuth && trim.startsWith('password:')) {
      return trim.slice('password:'.length).trim().replace(/^["']|["']$/g, '')
    }
  }
  return ''
}

export function replaceHy2Password(cfg: string, secret: string): string {
  const lines = cfg.split(/\r?\n/)
  let inAuth = false
  for (let i = 0; i < lines.length; i++) {
    const raw = lines[i]
    const trim = raw.trim()
    if (!trim || trim.startsWith('#')) continue
    const isTop = !raw.startsWith(' ') && !raw.startsWith('\t')
    if (isTop) {
      inAuth = trim.startsWith('auth:')
      continue
    }
    if (inAuth && trim.startsWith('password:')) {
      const indent = raw.slice(0, raw.length - raw.trimStart().length)
      lines[i] = `${indent}password: "${secret}"`
      return lines.join('\n')
    }
  }
  const sep = cfg && !cfg.endsWith('\n') ? '\n' : ''
  return `${cfg}${sep}\nauth:\n  type: password\n  password: "${secret}"\n`
}

export function ensureClientConfigPassword(id: string, cfg: string): string {
  if (id === 'tsubasa') {
    return extractTsubasaPassword(cfg) ? cfg : replaceTsubasaPassword(cfg, randomSecret(24))
  }
  if (id === 'hysteria2') {
    return extractHy2Password(cfg) ? cfg : replaceHy2Password(cfg, randomSecret(24))
  }
  return cfg
}

function parseFirstPort(rawListen: string, defaultPort: string): string {
  const s = (rawListen || '').trim()
  if (!s) return defaultPort
  const idx = s.lastIndexOf(':')
  const portPart = idx >= 0 ? s.slice(idx + 1).trim() : s
  const m = portPart.match(/^(\d{1,5})/)
  return m ? m[1] : defaultPort
}

export function buildTsubasaShareURI(
  cfgToml: string,
  fallbackHost: string,
  nodeLabel = 'Panel-Tsubasa',
): { uri: string; error?: string } {
  const map = parseTomlMap(cfgToml)
  const host = formatHostForURL(fallbackHost)
  if (!host) return { uri: '', error: '服务器地址为空' }
  const password = (map.password || '').trim()
  if (!password) return { uri: '', error: '请先填写或生成 password' }

  const port = parseFirstPort(map.listen, '15300')
  const params = new URLSearchParams()
  if ((map.look || '').toLowerCase() === 'quic') {
    params.set('look', 'quic')
    const rawSite = (map['look-site'] || 'www.bing.com:443').trim()
    const sni = rawSite.includes(':') && !rawSite.startsWith('[') ? rawSite.slice(0, rawSite.lastIndexOf(':')) : rawSite
    if (sni) params.set('sni', sni)
  } else {
    const obfsEnabled = map.obfs === undefined ? true : map.obfs.toLowerCase() !== 'false'
    if (obfsEnabled) {
      params.set('obfs', (map['obfs-prefix'] || 'tls').trim())
    }
  }
  const qs = params.toString()
  return {
    uri: `tsubasa://${encodeURIComponent(password)}@${host}:${port}${qs ? `?${qs}` : ''}#${encodeURIComponent(nodeLabel)}`,
  }
}

export function buildYamabikoClientConfig(
  cfgToml: string,
  fallbackHost: string,
  nodeLabel = 'Panel-Tsubasa',
): { text: string; error?: string } {
  const share = buildTsubasaShareURI(cfgToml, fallbackHost, nodeLabel)
  if (share.error) return { text: '', error: share.error }
  const map = parseTomlMap(cfgToml)
  const fecEnabled = map.fec === undefined ? true : map.fec.toLowerCase() !== 'false'
  const lines = [
    '# Yamabiko 客户端配置 (https://github.com/AFK-in-RL/yamabiko)',
    `nodes    = ["${share.uri}"]`,
    `active   = "${nodeLabel}"`,
    'tun-addr = "10.9.0.2/24" # 无管理员权限时可改为 socks-listen = "127.0.0.1:1080"', // i18n-ignore: generated config comment
    'control  = "127.0.0.1:9301"',
    '',
    '[fec]',
    `enabled = ${fecEnabled ? 'true' : 'false'}`,
    '',
    '[route]',
    'domestic = "cn"',
    '',
  ]
  return { text: lines.join('\n') }
}

export function buildHy2ShareURI(
  cfgYaml: string,
  fallbackHost: string,
  nodeLabel = 'Panel-Hy2',
): { uri: string; error?: string } {
  let listen = ':8443'
  let password = ''
  let acmeDomain = ''
  let obfsType = ''
  let obfsPassword = ''

  let section = ''
  let subSection = ''
  for (const raw of cfgYaml.split(/\r?\n/)) {
    const trim = raw.trim()
    if (!trim || trim.startsWith('#')) continue
    const indent = raw.length - raw.trimStart().length
    if (indent === 0) {
      subSection = ''
      if (trim.startsWith('listen:')) {
        listen = trim.slice('listen:'.length).trim().replace(/^["']|["']$/g, '')
        section = ''
      } else if (trim.includes(':')) {
        section = trim.slice(0, trim.indexOf(':')).trim().toLowerCase()
      }
      continue
    }
    if (section === 'auth' && trim.startsWith('password:')) {
      password = trim.slice('password:'.length).trim().replace(/^["']|["']$/g, '')
    } else if (section === 'acme') {
      if (trim.startsWith('domains:')) {
        subSection = 'domains'
      } else if (subSection === 'domains' && trim.startsWith('-') && !acmeDomain) {
        acmeDomain = trim.slice(1).trim().replace(/^["']|["']$/g, '')
      }
    } else if (section === 'obfs') {
      if (trim.startsWith('type:')) {
        obfsType = trim.slice('type:'.length).trim().replace(/^["']|["']$/g, '').toLowerCase()
      } else if (trim.startsWith('salamander:')) {
        subSection = 'salamander'
      } else if (subSection === 'salamander' && trim.startsWith('password:')) {
        obfsPassword = trim.slice('password:'.length).trim().replace(/^["']|["']$/g, '')
      }
    }
  }

  if (!password) return { uri: '', error: '请先填写或生成 auth.password' }
  const host = acmeDomain ? acmeDomain : formatHostForURL(fallbackHost)
  if (!host) return { uri: '', error: '服务器地址为空' }

  const port = parseFirstPort(listen, '8443')
  const params = new URLSearchParams()
  if (!acmeDomain) {
    params.set('sni', 'bing.com')
    params.set('insecure', '1')
  }
  if (obfsType === 'salamander' && obfsPassword) {
    params.set('obfs', 'salamander')
    params.set('obfs-password', obfsPassword)
  }
  return {
    uri: `hysteria2://${encodeURIComponent(password)}@${host}:${port}/?${params.toString()}#${encodeURIComponent(nodeLabel)}`,
  }
}

export interface TunnelFirewallRule {
  port: string
  proto: 'udp' | 'tcp' | 'both'
  note: string
}

function normalizePortSpec(rawListen: string, defaultPort: string): string | null {
  const s = (rawListen || '').trim() || `:${defaultPort}`
  const idx = s.lastIndexOf(':')
  const portPart = (idx >= 0 ? s.slice(idx + 1) : s).trim()
  const rangeMatch = /^(\d{1,5})\s*-\s*(\d{1,5})$/.exec(portPart)
  if (rangeMatch) {
    const a = Number(rangeMatch[1])
    const b = Number(rangeMatch[2])
    if (a >= 1 && a <= 65535 && b >= a && b <= 65535) {
      return `${a}-${b}`
    }
    return null
  }
  const singleMatch = /^(\d{1,5})$/.exec(portPart)
  if (singleMatch) {
    const n = Number(singleMatch[1])
    if (n >= 1 && n <= 65535) return String(n)
  }
  return null
}

export function extractTunnelFirewallRule(tunnelId: string, cfg: string): TunnelFirewallRule | null {
  if (tunnelId === 'tsubasa') {
    const map = parseTomlMap(cfg)
    const port = normalizePortSpec(map.listen || '', '15300')
    if (!port) return null
    return { port, proto: 'udp', note: 'Tsubasa' }
  }
  if (tunnelId === 'hysteria2') {
    let listen = ''
    for (const raw of cfg.split(/\r?\n/)) {
      const trim = raw.trim()
      if (!trim || trim.startsWith('#')) continue
      if (!raw.startsWith(' ') && !raw.startsWith('\t') && trim.startsWith('listen:')) {
        listen = trim.slice('listen:'.length).trim().replace(/^["']|["']$/g, '')
        break
      }
    }
    const port = normalizePortSpec(listen, '8443')
    if (!port) return null
    return { port, proto: 'udp', note: 'Hysteria 2' }
  }
  if (tunnelId === 'frps') {
    const map = parseTomlMap(cfg)
    const port = normalizePortSpec(map.bindport || '', '7000')
    if (!port) return null
    return { port, proto: 'tcp', note: 'frps' }
  }
  return null
}
