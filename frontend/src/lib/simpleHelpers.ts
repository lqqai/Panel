import { BUNDLED_APP_ICONS } from '../components/containers/AppIcon'

const APP_ALIASES: [string, string][] = [
  ['mariadb', 'mysql'],
  ['postgresql', 'postgres'],
  ['pgvector', 'pgvector'],
  ['qbit', 'qbittorrent'],
  ['bitwarden', 'vaultwarden'],
  ['kuma', 'uptime-kuma'],
  ['nginx-proxy-manager', 'npm'],
  ['adguard', 'adguard-home'],
  ['paperless', 'paperless-ngx'],
  ['singbox', 'sing-box'],
]

const PREFERRED_WEB_PORTS = [80, 443, 8080, 8096, 3000, 5244, 8000, 9000, 8888, 3001, 5678, 8443]

export function guessAppSlug(name: string, image: string): string | undefined {
  const hay = `${name || ''} ${image || ''}`.toLowerCase()
  for (const [needle, slug] of APP_ALIASES) {
    if (hay.includes(needle) && BUNDLED_APP_ICONS.has(slug)) {
      return slug
    }
  }
  for (const slug of BUNDLED_APP_ICONS) {
    if (hay.includes(slug)) {
      return slug
    }
  }
  return undefined
}

export function parsePrimaryHostPort(portsText: string): number | null {
  if (!portsText || !portsText.trim()) return null
  const found: number[] = []
  const seen = new Set<number>()
  // Match "0.0.0.0:8096->8096/tcp", "[::]:5244->5244/tcp", or "8096:8096/tcp"
  const arrowRe = /:(\d{1,5})->\d{1,5}\/tcp/gi
  let m: RegExpExecArray | null
  while ((m = arrowRe.exec(portsText)) !== null) {
    const p = Number(m[1])
    if (p >= 1 && p <= 65535 && !seen.has(p)) {
      seen.add(p)
      found.push(p)
    }
  }
  if (found.length === 0) {
    const colonRe = /(?:^|[,\s])(\d{1,5}):\d{1,5}\/tcp/gi
    while ((m = colonRe.exec(portsText)) !== null) {
      const p = Number(m[1])
      if (p >= 1 && p <= 65535 && !seen.has(p)) {
        seen.add(p)
        found.push(p)
      }
    }
  }
  if (found.length === 0) return null
  for (const pref of PREFERRED_WEB_PORTS) {
    if (seen.has(pref)) return pref
  }
  return found[0]
}

export function buildAppAccessURL(publicIP: string, hostPort: number | null): string | null {
  if (!hostPort || hostPort < 1 || hostPort > 65535) return null
  const raw = (publicIP || '').trim()
  if (!raw) return null
  const host = raw.includes(':') && !raw.startsWith('[') ? `[${raw}]` : raw
  if (hostPort === 443) return `https://${host}`
  if (hostPort === 80) return `http://${host}`
  return `http://${host}:${hostPort}`
}

export function extractProxyPortLabel(proxyTarget: string): string {
  const s = (proxyTarget || '').trim()
  if (!s) return ''
  const m = /:(\d{1,5})(?:\/|$)/.exec(s)
  return m ? `:${m[1]}` : s
}

export function splitDomainHostRecord(domain: string): string {
  const clean = (domain || '').trim().toLowerCase().replace(/^https?:\/\//, '').split('/')[0]
  if (!clean) return '@'
  const parts = clean.split('.').filter(Boolean)
  if (parts.length <= 2) return '@'
  return parts.slice(0, -2).join('.')
}
