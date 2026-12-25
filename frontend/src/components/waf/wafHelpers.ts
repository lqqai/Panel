import type {
  BanEntry,
  BanSource,
  EngineInfo,
  GeoStatus,
  IPHit,
  ManualBanPayload,
  ManualBanSource,
  UnbanItem,
  WAFSiteConfig,
} from './wafTypes'

// ---------------------------------------------------------------------------
// IP / CIDR parsing & validation (IPv4 + IPv6)
// ---------------------------------------------------------------------------

export interface ParsedIP {
  version: 4 | 6
  value: bigint
}

function parseIPv4Number(s: string): number | null {
  if (!/^\d{1,3}(\.\d{1,3}){3}$/.test(s)) return null
  let n = 0
  for (const part of s.split('.')) {
    if (part.length > 1 && part.startsWith('0')) return null
    const v = Number(part)
    if (v > 255) return null
    n = n * 256 + v
  }
  return n
}

function parseIPv6Value(input: string): bigint | null {
  if (!input.includes(':') || input.includes('%')) return null
  let str = input
  const lastColon = str.lastIndexOf(':')
  const tail = str.slice(lastColon + 1)
  if (tail.includes('.')) {
    const v4 = parseIPv4Number(tail)
    if (v4 === null) return null
    str = `${str.slice(0, lastColon + 1)}${Math.floor(v4 / 65536).toString(16)}:${(v4 % 65536).toString(16)}`
  }
  const dbl = str.split('::')
  if (dbl.length > 2) return null
  const groupsOf = (p: string) => (p === '' ? [] : p.split(':'))
  const head = groupsOf(dbl[0])
  let groups: string[]
  if (dbl.length === 1) {
    if (head.length !== 8) return null
    groups = head
  } else {
    const rest = groupsOf(dbl[1])
    if (head.length + rest.length > 7) return null
    groups = [...head, ...Array<string>(8 - head.length - rest.length).fill('0'), ...rest]
  }
  let value = 0n
  for (const g of groups) {
    if (!/^[0-9a-fA-F]{1,4}$/.test(g)) return null
    value = (value << 16n) | BigInt(parseInt(g, 16))
  }
  return value
}

export function parseIP(raw: string): ParsedIP | null {
  const s = raw.trim()
  if (!s) return null
  const v4 = parseIPv4Number(s)
  if (v4 !== null) return { version: 4, value: BigInt(v4) }
  const v6 = parseIPv6Value(s)
  if (v6 !== null) return { version: 6, value: v6 }
  return null
}

export interface ParsedCIDR extends ParsedIP {
  prefix: number
}

export function parseCIDR(raw: string): ParsedCIDR | null {
  const s = raw.trim()
  const idx = s.indexOf('/')
  if (idx <= 0 || s.indexOf('/', idx + 1) >= 0) return null
  const ip = parseIP(s.slice(0, idx))
  const prefixText = s.slice(idx + 1)
  if (!ip || !/^\d{1,3}$/.test(prefixText)) return null
  const prefix = Number(prefixText)
  if (prefix > (ip.version === 4 ? 32 : 128)) return null
  return { ...ip, prefix }
}

export const isValidIP = (s: string): boolean => parseIP(s) !== null
export const isValidCIDR = (s: string): boolean => parseCIDR(s) !== null
export const isValidIPOrCIDR = (s: string): boolean => isValidIP(s) || isValidCIDR(s)

/** True when `entry` (IP or CIDR) covers `ip`. */
export function entryCoversIP(entry: string, ip: string): boolean {
  const target = parseIP(ip)
  if (!target) return false
  const single = parseIP(entry)
  if (single) return single.version === target.version && single.value === target.value
  const cidr = parseCIDR(entry)
  if (!cidr || cidr.version !== target.version) return false
  const bits = cidr.version === 4 ? 32 : 128
  const shift = BigInt(bits - cidr.prefix)
  return cidr.value >> shift === target.value >> shift
}

export interface IPLineError {
  line: number // 1-based line number in the source text
  value: string
}

export interface ParsedIPList {
  items: string[] // valid, deduplicated, original order
  invalid: IPLineError[]
}

/** Parses a textarea (one IP/CIDR per line; commas also accepted) and reports invalid lines. */
export function parseIPListText(text: string): ParsedIPList {
  const items: string[] = []
  const invalid: IPLineError[] = []
  const seen = new Set<string>()
  text.split(/\r?\n/).forEach((rawLine, i) => {
    for (const part of rawLine.split(',')) {
      const v = part.trim()
      if (!v) continue
      if (!isValidIPOrCIDR(v)) {
        invalid.push({ line: i + 1, value: v })
        continue
      }
      const key = v.toLowerCase()
      if (seen.has(key)) continue
      seen.add(key)
      items.push(v)
    }
  })
  return { items, invalid }
}

/** First list entry that would cover the requester's own IP, or null. */
export function findSelfConflict(list: string[], requesterIP: string): string | null {
  if (!requesterIP || !isValidIP(requesterIP)) return null
  for (const entry of list) {
    if (entryCoversIP(entry.trim(), requesterIP)) return entry.trim()
  }
  return null
}

// ---------------------------------------------------------------------------
// Ban list: sources, remaining time, filtering, selection, export
// ---------------------------------------------------------------------------

export const BAN_SOURCES: BanSource[] = ['sshguard', 'fail2ban', 'crowdsec', 'manual', 'site']

export const BAN_SOURCE_LABELS: Record<BanSource, { zh: string; en: string }> = {
  sshguard: { zh: '面板 SSH 防护', en: 'Panel SSH Guard' },
  fail2ban: { zh: 'fail2ban', en: 'fail2ban' },
  crowdsec: { zh: 'CrowdSec', en: 'CrowdSec' },
  manual: { zh: '手动', en: 'Manual' },
  site: { zh: '站点规则', en: 'Site rule' },
}

export const MANUAL_BAN_SOURCES: ManualBanSource[] = ['manual', 'sshguard', 'fail2ban', 'crowdsec']

export type RemainState =
  | { kind: 'permanent' }
  | { kind: 'unknown' }
  | { kind: 'expired' }
  | { kind: 'left'; sec: number }

/** Remaining ban time as of `nowSec`; `fetchedAtSec` is when the list was loaded. */
export function remainingState(e: BanEntry, nowSec: number, fetchedAtSec: number): RemainState {
  if (e.permanent) return { kind: 'permanent' }
  if (e.expires_at > 0) {
    const left = e.expires_at - nowSec
    return left <= 0 ? { kind: 'expired' } : { kind: 'left', sec: left }
  }
  if (e.expiry_unknown) return { kind: 'unknown' }
  if (e.remaining_sec > 0) {
    const left = e.remaining_sec - Math.max(0, nowSec - fetchedAtSec)
    return left <= 0 ? { kind: 'expired' } : { kind: 'left', sec: left }
  }
  return { kind: 'unknown' }
}

export function formatDuration(totalSec: number, lang: 'zh' | 'en' = 'zh'): string {
  const sec = Math.max(0, Math.floor(totalSec))
  const d = Math.floor(sec / 86400)
  const h = Math.floor((sec % 86400) / 3600)
  const m = Math.floor((sec % 3600) / 60)
  const s = sec % 60
  if (lang === 'zh') {
    if (d > 0) return h > 0 ? `${d}天${h}小时` : `${d}天` // i18n-ignore: zh branch
    if (h > 0) return m > 0 ? `${h}小时${m}分` : `${h}小时` // i18n-ignore: zh branch
    if (m > 0) return `${m}分钟` // i18n-ignore: zh branch
    return `${s}秒` // i18n-ignore: zh branch
  }
  if (d > 0) return h > 0 ? `${d}d ${h}h` : `${d}d`
  if (h > 0) return m > 0 ? `${h}h ${m}m` : `${h}h`
  if (m > 0) return `${m}m`
  return `${s}s`
}

export function banKey(e: Pick<BanEntry, 'source' | 'ip' | 'jail' | 'site_id'>): string {
  return [e.source, e.ip, e.jail || '', e.site_id || ''].join('|')
}

export function toUnbanItem(e: BanEntry): UnbanItem {
  const item: UnbanItem = { source: e.source, ip: e.ip }
  if (e.jail) item.jail = e.jail
  if (e.site_id) item.site_id = e.site_id
  return item
}

export interface BanFilter {
  q: string
  sources: BanSource[] // empty = all sources
}

export function filterBans(items: BanEntry[], f: BanFilter): BanEntry[] {
  const q = f.q.trim().toLowerCase()
  return items.filter((e) => {
    if (f.sources.length > 0 && !f.sources.includes(e.source)) return false
    if (!q) return true
    const hay = [e.ip, e.country, e.reason, e.jail, e.site_name, e.source, BAN_SOURCE_LABELS[e.source]?.zh]
      .filter(Boolean)
      .join('\n')
      .toLowerCase()
    return hay.includes(q)
  })
}

export function countBySource(items: BanEntry[]): Record<BanSource, number> {
  const out: Record<BanSource, number> = { sshguard: 0, fail2ban: 0, crowdsec: 0, manual: 0, site: 0 }
  for (const e of items) if (e.source in out) out[e.source] += 1
  return out
}

export function toggleSource(sources: BanSource[], s: BanSource): BanSource[] {
  return sources.includes(s) ? sources.filter((x) => x !== s) : [...sources, s]
}

/** Keys of rows that can be selected (removable only). */
export function selectableKeys(items: BanEntry[]): string[] {
  return items.filter((e) => e.removable).map(banKey)
}

export function toggleKey(selected: ReadonlySet<string>, key: string): Set<string> {
  const next = new Set(selected)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  return next
}

export function toggleAll(selected: ReadonlySet<string>, keys: string[]): Set<string> {
  const allOn = keys.length > 0 && keys.every((k) => selected.has(k))
  const next = new Set(selected)
  for (const k of keys) {
    if (allOn) next.delete(k)
    else next.add(k)
  }
  return next
}

/** Drops selected keys that no longer exist among removable rows. */
export function pruneSelection(selected: ReadonlySet<string>, items: BanEntry[]): Set<string> {
  const valid = new Set(selectableKeys(items))
  return new Set([...selected].filter((k) => valid.has(k)))
}

export function selectedEntries(items: BanEntry[], selected: ReadonlySet<string>): BanEntry[] {
  return items.filter((e) => e.removable && selected.has(banKey(e)))
}

// ---- export ---------------------------------------------------------------

/** Escapes a CSV cell and neutralises spreadsheet formula injection (= + - @ prefix). */
export function csvCell(value: unknown): string {
  if (value === null || value === undefined) return ''
  let s = typeof value === 'string' ? value : String(value)
  if (typeof value === 'string' && /^[=+\-@\t\r]/.test(s)) s = `'${s}`
  if (/[",\n\r]/.test(s)) s = `"${s.replace(/"/g, '""')}"`
  return s
}

const isoOrEmpty = (sec: number) => (sec > 0 ? new Date(sec * 1000).toISOString() : '')

export const CSV_HEADER = [
  'source',
  'ip',
  'country',
  'reason',
  'created_at',
  'expires_at',
  'permanent',
  'jail',
  'site',
] as const

export function bansToCSV(items: BanEntry[]): string {
  const rows = items.map((e) =>
    [
      e.source,
      e.ip,
      e.country || '',
      e.reason,
      isoOrEmpty(e.created_at),
      e.permanent ? '' : isoOrEmpty(e.expires_at),
      e.permanent ? 'true' : 'false',
      e.jail || '',
      e.site_name || e.site_id || '',
    ]
      .map(csvCell)
      .join(','),
  )
  return [CSV_HEADER.join(','), ...rows].join('\r\n') + '\r\n'
}

export function bansToJSON(items: BanEntry[]): string {
  return JSON.stringify(items, null, 2)
}

export function exportFileName(ext: 'csv' | 'json', now: Date = new Date()): string {
  const p = (n: number) => String(n).padStart(2, '0')
  const stamp = `${now.getFullYear()}${p(now.getMonth() + 1)}${p(now.getDate())}-${p(now.getHours())}${p(now.getMinutes())}`
  return `ban-list-${stamp}.${ext}`
}

export function downloadTextFile(filename: string, content: string, mime: string): void {
  const blob = new Blob([content], { type: `${mime};charset=utf-8` })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

// ---- manual ban form --------------------------------------------------------

export interface BanForm {
  source: ManualBanSource
  ip: string
  hours: string
  reason: string
  jail: string
}

export type BanFormError = 'ip_required' | 'ip_invalid' | 'ip_self' | 'hours_invalid' | 'jail_required'

export function emptyBanForm(): BanForm {
  return { source: 'manual', ip: '', hours: '24', reason: '', jail: '' }
}

export function validateBanForm(
  form: BanForm,
  requesterIP = '',
): { errors: Partial<Record<'ip' | 'hours' | 'jail', BanFormError>>; payload?: ManualBanPayload } {
  const errors: Partial<Record<'ip' | 'hours' | 'jail', BanFormError>> = {}
  const ip = form.ip.trim()
  if (!ip) errors.ip = 'ip_required'
  else if (!isValidIPOrCIDR(ip)) errors.ip = 'ip_invalid'
  else if (requesterIP && entryCoversIP(ip, requesterIP)) errors.ip = 'ip_self'
  const hoursText = form.hours.trim()
  const hours = hoursText === '' ? NaN : Number(hoursText)
  if (!Number.isInteger(hours) || hours < 0 || hours > 24 * 3650) errors.hours = 'hours_invalid'
  if (form.source === 'fail2ban' && !form.jail.trim()) errors.jail = 'jail_required'
  if (Object.keys(errors).length > 0) return { errors }
  const payload: ManualBanPayload = { source: form.source, ip, hours }
  const reason = form.reason.trim()
  if (reason) payload.reason = reason
  if (form.source === 'fail2ban') payload.jail = form.jail.trim()
  return { errors, payload }
}

// ---------------------------------------------------------------------------
// Engines & hits
// ---------------------------------------------------------------------------

export type EngineState = 'missing' | 'stopped' | 'running'

export function engineState(info?: Pick<EngineInfo, 'installed' | 'running'> | null): EngineState {
  if (!info || !info.installed) return 'missing'
  return info.running ? 'running' : 'stopped'
}

export function findEngine(list: EngineInfo[] | undefined, name: EngineInfo['name']): EngineInfo | undefined {
  return (list || []).find((e) => e.name === name)
}

export const HIT_WINDOWS: { minutes: number; zh: string; en: string }[] = [
  { minutes: 15, zh: '15 分钟', en: '15 min' },
  { minutes: 60, zh: '1 小时', en: '1 hour' },
  { minutes: 360, zh: '6 小时', en: '6 hours' },
  { minutes: 1440, zh: '24 小时', en: '24 hours' },
]

export const HIT_STATUSES = ['403', '429', '444'] as const

export function hitCount(h: Pick<IPHit, 'by_status'>, status: string): number {
  return h.by_status?.[status] || 0
}

// ---------------------------------------------------------------------------
// Site WAF config
// ---------------------------------------------------------------------------

export function defaultWafConfig(): WAFSiteConfig {
  return {
    rate_limit: { enabled: false, rate: 10, unit: 's', burst: 20, nodelay: false, conn_limit: 0, status: 429 },
    geo: { mode: 'off', countries: [] },
    skip_global: false,
    deny_status: 403,
  }
}

export function normalizeCountryCode(c: string): string {
  return c.trim().toUpperCase()
}

export function normalizeCountries(list: readonly string[] | undefined | null): string[] {
  const out: string[] = []
  for (const raw of list || []) {
    const c = normalizeCountryCode(String(raw))
    if (/^[A-Z]{2}$/.test(c) && !out.includes(c)) out.push(c)
  }
  return out
}

const clampInt = (v: unknown, min: number, max: number, fallback: number): number => {
  const n = typeof v === 'number' ? v : Number(v)
  if (!Number.isFinite(n)) return fallback
  return Math.min(max, Math.max(min, Math.trunc(n)))
}

export const WAF_LIMITS = { rateMax: 100000, burstMax: 100000, connMax: 10000 } as const

/** Fills defaults and clamps fields of a (possibly partial / missing) backend payload. */
export function normalizeWafConfig(raw?: Partial<WAFSiteConfig> | null): WAFSiteConfig {
  const d = defaultWafConfig()
  const rl = raw?.rate_limit
  const geo = raw?.geo
  return {
    rate_limit: {
      enabled: !!rl?.enabled,
      rate: clampInt(rl?.rate, 1, WAF_LIMITS.rateMax, d.rate_limit.rate),
      unit: rl?.unit === 'm' ? 'm' : 's',
      burst: clampInt(rl?.burst, 0, WAF_LIMITS.burstMax, d.rate_limit.burst),
      nodelay: !!rl?.nodelay,
      conn_limit: clampInt(rl?.conn_limit, 0, WAF_LIMITS.connMax, 0),
      status: rl?.status === 503 ? 503 : 429,
    },
    geo: {
      mode: geo?.mode === 'block' || geo?.mode === 'allow' ? geo.mode : 'off',
      countries: normalizeCountries(geo?.countries),
    },
    skip_global: !!raw?.skip_global,
    deny_status: raw?.deny_status === 444 ? 444 : 403,
  }
}

/** Parses an integer text input; returns null when empty / invalid / out of range. */
export function parseIntInRange(text: string, min: number, max: number): number | null {
  const s = text.trim()
  if (!/^\d+$/.test(s)) return null
  const n = Number(s)
  return n >= min && n <= max ? n : null
}

export type WafConfigError = 'rate' | 'burst' | 'conn' | 'allow_empty'

export function validateWafConfig(cfg: WAFSiteConfig): WafConfigError[] {
  const errs: WafConfigError[] = []
  const rl = cfg.rate_limit
  if (rl.enabled) {
    if (!Number.isInteger(rl.rate) || rl.rate < 1 || rl.rate > WAF_LIMITS.rateMax) errs.push('rate')
    if (!Number.isInteger(rl.burst) || rl.burst < 0 || rl.burst > WAF_LIMITS.burstMax) errs.push('burst')
  }
  if (!Number.isInteger(rl.conn_limit) || rl.conn_limit < 0 || rl.conn_limit > WAF_LIMITS.connMax) errs.push('conn')
  if (cfg.geo.mode === 'allow' && cfg.geo.countries.length === 0) errs.push('allow_empty')
  return errs
}

export function wafConfigEqual(a?: Partial<WAFSiteConfig> | null, b?: Partial<WAFSiteConfig> | null): boolean {
  return JSON.stringify(normalizeWafConfig(a)) === JSON.stringify(normalizeWafConfig(b))
}

/** Full normalized waf object when it differs from the original, otherwise undefined (omit from PUT body). */
export function wafPayloadIfChanged(
  original: Partial<WAFSiteConfig> | null | undefined,
  current: Partial<WAFSiteConfig> | null | undefined,
): WAFSiteConfig | undefined {
  if (!current) return undefined
  return wafConfigEqual(original, current) ? undefined : normalizeWafConfig(current)
}

export function rateLimitSummary(cfg: WAFSiteConfig): string {
  const rl = cfg.rate_limit
  return `${rl.rate}r/${rl.unit}`
}

// ---- countries -------------------------------------------------------------

export interface CountryInfo {
  code: string
  zh: string
  en: string
}

export const COUNTRIES: CountryInfo[] = [
  { code: 'CN', zh: '中国大陆', en: 'China' },
  { code: 'HK', zh: '中国香港', en: 'Hong Kong' },
  { code: 'TW', zh: '中国台湾', en: 'Taiwan' },
  { code: 'MO', zh: '中国澳门', en: 'Macao' },
  { code: 'US', zh: '美国', en: 'United States' },
  { code: 'JP', zh: '日本', en: 'Japan' },
  { code: 'KR', zh: '韩国', en: 'South Korea' },
  { code: 'KP', zh: '朝鲜', en: 'North Korea' },
  { code: 'SG', zh: '新加坡', en: 'Singapore' },
  { code: 'RU', zh: '俄罗斯', en: 'Russia' },
  { code: 'DE', zh: '德国', en: 'Germany' },
  { code: 'FR', zh: '法国', en: 'France' },
  { code: 'GB', zh: '英国', en: 'United Kingdom' },
  { code: 'NL', zh: '荷兰', en: 'Netherlands' },
  { code: 'CA', zh: '加拿大', en: 'Canada' },
  { code: 'AU', zh: '澳大利亚', en: 'Australia' },
  { code: 'NZ', zh: '新西兰', en: 'New Zealand' },
  { code: 'IN', zh: '印度', en: 'India' },
  { code: 'BR', zh: '巴西', en: 'Brazil' },
  { code: 'ID', zh: '印度尼西亚', en: 'Indonesia' },
  { code: 'VN', zh: '越南', en: 'Vietnam' },
  { code: 'TH', zh: '泰国', en: 'Thailand' },
  { code: 'MY', zh: '马来西亚', en: 'Malaysia' },
  { code: 'PH', zh: '菲律宾', en: 'Philippines' },
  { code: 'KH', zh: '柬埔寨', en: 'Cambodia' },
  { code: 'MM', zh: '缅甸', en: 'Myanmar' },
  { code: 'LA', zh: '老挝', en: 'Laos' },
  { code: 'MN', zh: '蒙古', en: 'Mongolia' },
  { code: 'BD', zh: '孟加拉国', en: 'Bangladesh' },
  { code: 'PK', zh: '巴基斯坦', en: 'Pakistan' },
  { code: 'LK', zh: '斯里兰卡', en: 'Sri Lanka' },
  { code: 'NP', zh: '尼泊尔', en: 'Nepal' },
  { code: 'IR', zh: '伊朗', en: 'Iran' },
  { code: 'IQ', zh: '伊拉克', en: 'Iraq' },
  { code: 'IL', zh: '以色列', en: 'Israel' },
  { code: 'TR', zh: '土耳其', en: 'Turkey' },
  { code: 'SA', zh: '沙特阿拉伯', en: 'Saudi Arabia' },
  { code: 'AE', zh: '阿联酋', en: 'United Arab Emirates' },
  { code: 'KZ', zh: '哈萨克斯坦', en: 'Kazakhstan' },
  { code: 'UZ', zh: '乌兹别克斯坦', en: 'Uzbekistan' },
  { code: 'AZ', zh: '阿塞拜疆', en: 'Azerbaijan' },
  { code: 'GE', zh: '格鲁吉亚', en: 'Georgia' },
  { code: 'AM', zh: '亚美尼亚', en: 'Armenia' },
  { code: 'UA', zh: '乌克兰', en: 'Ukraine' },
  { code: 'BY', zh: '白俄罗斯', en: 'Belarus' },
  { code: 'MD', zh: '摩尔多瓦', en: 'Moldova' },
  { code: 'PL', zh: '波兰', en: 'Poland' },
  { code: 'CZ', zh: '捷克', en: 'Czechia' },
  { code: 'SK', zh: '斯洛伐克', en: 'Slovakia' },
  { code: 'HU', zh: '匈牙利', en: 'Hungary' },
  { code: 'RO', zh: '罗马尼亚', en: 'Romania' },
  { code: 'BG', zh: '保加利亚', en: 'Bulgaria' },
  { code: 'RS', zh: '塞尔维亚', en: 'Serbia' },
  { code: 'HR', zh: '克罗地亚', en: 'Croatia' },
  { code: 'SI', zh: '斯洛文尼亚', en: 'Slovenia' },
  { code: 'GR', zh: '希腊', en: 'Greece' },
  { code: 'IT', zh: '意大利', en: 'Italy' },
  { code: 'ES', zh: '西班牙', en: 'Spain' },
  { code: 'PT', zh: '葡萄牙', en: 'Portugal' },
  { code: 'CH', zh: '瑞士', en: 'Switzerland' },
  { code: 'AT', zh: '奥地利', en: 'Austria' },
  { code: 'BE', zh: '比利时', en: 'Belgium' },
  { code: 'LU', zh: '卢森堡', en: 'Luxembourg' },
  { code: 'IE', zh: '爱尔兰', en: 'Ireland' },
  { code: 'SE', zh: '瑞典', en: 'Sweden' },
  { code: 'NO', zh: '挪威', en: 'Norway' },
  { code: 'DK', zh: '丹麦', en: 'Denmark' },
  { code: 'FI', zh: '芬兰', en: 'Finland' },
  { code: 'EE', zh: '爱沙尼亚', en: 'Estonia' },
  { code: 'LV', zh: '拉脱维亚', en: 'Latvia' },
  { code: 'LT', zh: '立陶宛', en: 'Lithuania' },
  { code: 'EG', zh: '埃及', en: 'Egypt' },
  { code: 'ZA', zh: '南非', en: 'South Africa' },
  { code: 'NG', zh: '尼日利亚', en: 'Nigeria' },
  { code: 'MX', zh: '墨西哥', en: 'Mexico' },
  { code: 'AR', zh: '阿根廷', en: 'Argentina' },
  { code: 'CL', zh: '智利', en: 'Chile' },
  { code: 'CO', zh: '哥伦比亚', en: 'Colombia' },
  { code: 'PE', zh: '秘鲁', en: 'Peru' },
]

const COUNTRY_BY_CODE = new Map(COUNTRIES.map((c) => [c.code, c]))

export function countryName(code: string, lang: 'zh' | 'en'): string {
  const info = COUNTRY_BY_CODE.get(normalizeCountryCode(code))
  if (!info) return normalizeCountryCode(code)
  return lang === 'zh' ? info.zh : info.en
}

export function searchCountries(q: string, list: CountryInfo[] = COUNTRIES): CountryInfo[] {
  const s = q.trim().toLowerCase()
  if (!s) return list
  return list.filter((c) => c.code.toLowerCase() === s || c.code.toLowerCase().startsWith(s) || c.zh.includes(s) || c.en.toLowerCase().includes(s))
}

export type GeoCacheState = 'ok' | 'stale' | 'missing'

export function geoCacheState(code: string, geo: Pick<GeoStatus, 'countries' | 'stale'> | null | undefined): GeoCacheState {
  const c = normalizeCountryCode(code)
  const hit = (geo?.countries || []).find((x) => normalizeCountryCode(x.country) === c)
  if (!hit || !(hit.count > 0)) return 'missing'
  return (geo?.stale || []).map(normalizeCountryCode).includes(c) ? 'stale' : 'ok'
}

/** Countries used by the config (when geo is active) that have no cached CIDR data yet. */
export function missingGeoCountries(cfg: Pick<WAFSiteConfig, 'geo'>, geo: Pick<GeoStatus, 'countries' | 'stale'> | null | undefined): string[] {
  if (cfg.geo.mode === 'off') return []
  return cfg.geo.countries.filter((c) => geoCacheState(c, geo) === 'missing')
}

export function toggleCountry(list: readonly string[], code: string): string[] {
  const c = normalizeCountryCode(code)
  return list.includes(c) ? list.filter((x) => x !== c) : [...list, c]
}
