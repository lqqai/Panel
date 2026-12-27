import type { CFWAFPlan, CFZone } from './cfTypes'

export const CF_DNS_TYPES = ['A', 'AAAA', 'CNAME', 'TXT', 'MX', 'SRV', 'CAA', 'NS'] as const

export const CF_WAF_ACTIONS = [
  { value: 'block', zh: '拦截 (Block)', en: 'Block' },
  { value: 'managed_challenge', zh: '托管质询 (Managed)', en: 'Managed Challenge' },
  { value: 'js_challenge', zh: 'JS 质询', en: 'JS Challenge' },
  { value: 'challenge', zh: '交互质询', en: 'Challenge' },
] as const

export const CF_WAF_TEMPLATES = [
  { labelZh: '按 IP 拦截', labelEn: 'By IP', expr: 'ip.src in {198.51.100.1 203.0.113.0/24}' },
  { labelZh: '按国家/地区', labelEn: 'By Country', expr: 'ip.src.country in {"RU" "KP"}' },
  { labelZh: '管理后台路径', labelEn: 'Admin Path', expr: '(http.request.uri.path contains "/wp-admin")' },
  { labelZh: '空 User-Agent', labelEn: 'Empty UA', expr: '(http.user_agent eq "")' },
] as const

/** Splits multi-line or comma-separated purge inputs into a deduplicated, trimmed array. */
export function parseLineList(raw: string): string[] {
  const seen = new Set<string>()
  const out: string[] = []
  for (const part of raw.split(/[\r\n,]+/)) {
    const s = part.trim()
    if (!s || seen.has(s)) continue
    seen.add(s)
    out.push(s)
  }
  return out
}

export function isProxiableType(type: string): boolean {
  const t = type.trim().toUpperCase()
  return t === 'A' || t === 'AAAA' || t === 'CNAME'
}

export function formatTTL(ttl: number, autoLabel = 'Auto'): string {
  if (!ttl || ttl <= 1) return autoLabel
  if (ttl % 3600 === 0) return `${ttl / 3600}h`
  if (ttl % 60 === 0) return `${ttl / 60}m`
  return `${ttl}s`
}

/** Validates Cloudflare TTL: 1 (auto) or 30..86400 seconds. */
export function validateTTL(raw: string): number | null {
  const s = raw.trim()
  if (!/^\d{1,6}$/.test(s)) return null
  const n = Number(s)
  if (n === 1 || (n >= 30 && n <= 86400)) return n
  return null
}

/** Normalizes a site proxy target (e.g. "3000" or ":8080") into a full URL for cloudflared ingress. */
export function defaultServiceURL(proxyTarget?: string, httpsEnabled = false): string {
  const raw = (proxyTarget || '').trim()
  if (/^https?:\/\//i.test(raw) || /^tcp:\/\//i.test(raw)) return raw
  if (/^:\d+$/.test(raw)) return `http://127.0.0.1${raw}`
  if (/^\d+$/.test(raw)) return `http://127.0.0.1:${raw}`
  if (/^[\w.-]+:\d+/.test(raw)) return `http://${raw}`
  return httpsEnabled ? 'https://127.0.0.1:443' : 'http://127.0.0.1:80'
}

/** Picks the longest matching Cloudflare zone for a hostname. */
export function matchZoneForHostname(zones: CFZone[], hostname: string): CFZone | undefined {
  const h = hostname.trim().toLowerCase().replace(/\.$/, '')
  if (!h) return undefined
  let best: CFZone | undefined
  for (const z of zones) {
    const name = z.name.toLowerCase().replace(/\.$/, '')
    if (h === name || h.endsWith(`.${name}`)) {
      if (!best || name.length > best.name.length) best = z
    }
  }
  return best
}

export function tunnelStatusTone(status: string): 'success' | 'warning' | 'danger' | 'default' {
  const s = (status || '').toLowerCase()
  if (s === 'healthy') return 'success'
  if (s === 'degraded') return 'warning'
  if (s === 'down') return 'danger'
  return 'default'
}

export function formatDiffSummary(plan: CFWAFPlan | null | undefined): string {
  if (!plan) return ''
  const { create, update, delete: del, unchanged } = plan.summary
  return `+${create} / ~${update} / -${del} / =${unchanged}`
}

export function planHasChanges(plan: CFWAFPlan | null | undefined): boolean {
  if (!plan) return false
  return plan.summary.create > 0 || plan.summary.update > 0 || plan.summary.delete > 0
}

export const CLOUDFLARE_TOKEN_PERMISSIONS = [
  { key: 'zone', type: 'read' },
  { key: 'dns', type: 'edit' },
  { key: 'argotunnel', type: 'edit' },
  { key: 'cache_purge', type: 'edit' },
  { key: 'zone_waf', type: 'edit' },
  { key: 'account_settings', type: 'read' },
] as const

export function buildCloudflareTokenURL(tokenName = 'Panel'): string {
  const perms = encodeURIComponent(JSON.stringify(CLOUDFLARE_TOKEN_PERMISSIONS))
  const name = encodeURIComponent(tokenName.trim() || 'Panel')
  return `https://dash.cloudflare.com/profile/api-tokens?permissionGroupKeys=${perms}&accountId=*&zoneId=all&name=${name}`
}
