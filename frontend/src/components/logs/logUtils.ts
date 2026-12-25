// Pure helpers for the unified log center (query building, deep links, rendering helpers).

export type LogLevel = 'debug' | 'info' | 'warn' | 'error'
export type LogSourceType = 'agent' | 'docker' | 'systemd' | 'nginx'

export interface LogEntry {
  ts: number // unix milliseconds
  level: string
  source: string
  type: string
  name: string
  message: string
  node_id?: string
  node_name?: string
}

export interface LogSource {
  id: string
  type: string
  name: string
  detail?: string
  state?: string
  size?: number
  default?: boolean
}

export interface LogNotice {
  code: string
  message: string
  source?: string
  node_id?: string
  node_name?: string
}

export interface LogSearchResult {
  supported?: boolean
  items: LogEntry[]
  total: number
  limit: number
  offset: number
  truncated: boolean
  queried?: string[]
  notices?: LogNotice[]
  errors?: { node_id: string; node_name: string; error: string }[]
}

export interface LogSourcesResult {
  supported?: boolean
  sources: LogSource[]
  notices?: LogNotice[]
}

export const LOG_TYPES: LogSourceType[] = ['agent', 'docker', 'systemd', 'nginx']
export const LOG_LEVELS: LogLevel[] = ['debug', 'info', 'warn', 'error']
export const LOG_RANGES = ['15m', '1h', '6h', '24h', '7d'] as const
export const FLEET_NODE = '*'
export const LOG_TAB = 'logcenter'

/** Server side limits (offset + limit) – keep in sync with internal/agentcore/logs. */
export const NODE_WINDOW = 2000
export const FLEET_WINDOW = 1000

export interface LogFilters {
  node: string // node id, or '*' for all online nodes
  types: string[]
  sources: string[]
  q: string
  level: '' | LogLevel // minimum severity
  range: string // preset from LOG_RANGES, 'custom' or ''
  from: number // unix seconds (custom range)
  to: number // unix seconds (custom range)
  pageSize: number
  page: number // 1-based
}

export function defaultFilters(node = 'local'): LogFilters {
  return { node, types: [], sources: [], q: '', level: '', range: '1h', from: 0, to: 0, pageSize: 100, page: 1 }
}

function isLevel(v: string | null | undefined): v is LogLevel {
  return !!v && (LOG_LEVELS as string[]).includes(v)
}

function csv(v: string | null | undefined): string[] {
  return (v || '')
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
}

export function maxPage(pageSize: number, fleet: boolean): number {
  const window = fleet ? FLEET_WINDOW : NODE_WINDOW
  return Math.max(1, Math.floor(window / Math.max(1, pageSize)))
}

/** Number of matched rows that can actually be paged through (server window). */
export function pageableTotal(total: number, pageSize: number, fleet: boolean): number {
  const cap = maxPage(pageSize, fleet) * Math.max(1, pageSize)
  return Math.max(0, Math.min(total, cap))
}

/** Builds the query string for /api/v1/logs/search and /api/v1/fleet/logs. */
export function buildLogSearchParams(f: LogFilters): URLSearchParams {
  const p = new URLSearchParams()
  if (f.sources.length > 0) p.set('source', f.sources.join(','))
  else if (f.types.length > 0) p.set('type', f.types.join(','))
  const q = f.q.trim()
  if (q) p.set('q', q.slice(0, 200))
  if (f.level) p.set('level', f.level)
  if (f.range === 'custom') {
    if (f.from > 0) p.set('from', String(Math.floor(f.from)))
    if (f.to > 0) p.set('to', String(Math.floor(f.to)))
  } else if (f.range && (LOG_RANGES as readonly string[]).includes(f.range)) {
    p.set('since', f.range)
  }
  const size = Math.max(1, Math.min(500, Math.floor(f.pageSize) || 100))
  p.set('limit', String(size))
  p.set('offset', String(Math.max(0, (Math.max(1, f.page) - 1) * size)))
  return p
}

export function logSearchPath(f: LogFilters): string {
  const base = f.node === FLEET_NODE ? '/api/v1/fleet/logs' : '/api/v1/logs/search'
  return `${base}?${buildLogSearchParams(f).toString()}`
}

/** Parses deep link parameters (the part after '?' of the location hash). */
export function parseLogLink(search: string): Partial<LogFilters> {
  const p = new URLSearchParams(search.startsWith('?') ? search.slice(1) : search)
  const out: Partial<LogFilters> = {}
  const node = p.get('node')?.trim()
  if (node) out.node = node
  const sources = csv(p.get('source'))
  if (sources.length) out.sources = sources
  const types = csv(p.get('type')).filter((t) => (LOG_TYPES as string[]).includes(t))
  if (types.length) out.types = types
  const q = p.get('q')
  if (q) out.q = q.slice(0, 200)
  const level = p.get('level')
  if (isLevel(level)) out.level = level
  const from = Number(p.get('from'))
  const to = Number(p.get('to'))
  if (Number.isFinite(from) && from > 0) out.from = Math.floor(from)
  if (Number.isFinite(to) && to > 0) out.to = Math.floor(to)
  if (out.from || out.to) out.range = 'custom'
  else {
    const range = p.get('range')
    if (range && (LOG_RANGES as readonly string[]).includes(range)) out.range = range
  }
  return out
}

export function hasLogLinkParams(search: string): boolean {
  return Object.keys(parseLogLink(search)).length > 0
}

/** Builds a '#/monitors?tab=logcenter&...' deep link from (partial) filters. */
export function buildLogLink(f: Partial<LogFilters>): string {
  const p = new URLSearchParams()
  p.set('tab', LOG_TAB)
  if (f.node) p.set('node', f.node)
  if (f.sources?.length) p.set('source', f.sources.join(','))
  if (f.types?.length) p.set('type', f.types.join(','))
  if (f.q?.trim()) p.set('q', f.q.trim())
  if (f.level) p.set('level', f.level)
  if (f.from && f.from > 0) p.set('from', String(Math.floor(f.from)))
  if (f.to && f.to > 0) p.set('to', String(Math.floor(f.to)))
  if (!f.from && !f.to && f.range && f.range !== 'custom') p.set('range', f.range)
  return `#/monitors?${p.toString()}`
}

export interface AlertLike {
  node_id?: string
  category?: string
  level?: string
  title?: string
  created_at?: number
}

/** "…容器异常退出: my-app" -> "my-app" */
export function extractContainerName(title: string): string {
  const m = title.trim().match(/[:：]\s*([A-Za-z0-9][A-Za-z0-9_.-]{0,127})\s*$/)
  return m ? m[1] : ''
}

/** Chooses log sources that are most relevant for an alert category. */
export function alertLogSources(ev: AlertLike): { sources?: string[]; types?: string[] } {
  const cat = (ev.category || '').toLowerCase()
  switch (cat) {
    case 'container': {
      const name = extractContainerName(ev.title || '')
      return name ? { sources: [`docker:${name}`] } : { types: ['docker'] }
    }
    case 'cert':
      return { types: ['nginx'] }
    case 'ssh_guard':
    case 'auth':
      return { sources: ['systemd:ssh.service', 'systemd:sshd.service', 'agent'] }
    case 'node':
    case 'backup':
    case 'deploy':
      return { types: ['agent'] }
    default:
      return {}
  }
}

export const ALERT_LOG_BEFORE_SEC = 15 * 60
export const ALERT_LOG_AFTER_SEC = 5 * 60

/** Deep link into the log center for an alert event (node + source + time window). */
export function buildAlertLogLink(ev: AlertLike, nowSec = Math.floor(Date.now() / 1000)): string {
  const filters: Partial<LogFilters> = {
    node: (ev.node_id || '').trim() || 'local',
    level: 'warn',
    ...alertLogSources(ev),
  }
  const at = ev.created_at && ev.created_at > 0 ? ev.created_at : 0
  if (at > 0) {
    filters.from = Math.max(1, at - ALERT_LOG_BEFORE_SEC)
    filters.to = Math.min(at + ALERT_LOG_AFTER_SEC, Math.max(nowSec, at))
  } else {
    filters.range = '1h'
  }
  return buildLogLink(filters)
}

export interface HighlightSegment {
  text: string
  hit: boolean
}

/** Splits text into plain / matching segments (case-insensitive substring, no regex). */
export function splitHighlight(text: string, keyword: string, maxSegments = 60): HighlightSegment[] {
  const kw = keyword.trim().toLowerCase()
  if (!kw || !text) return [{ text, hit: false }]
  const low = text.toLowerCase()
  if (low.length !== text.length) return [{ text, hit: false }] // case mapping changed length; skip highlighting
  const out: HighlightSegment[] = []
  let i = 0
  while (i < text.length && out.length < maxSegments) {
    const j = low.indexOf(kw, i)
    if (j < 0) break
    if (j > i) out.push({ text: text.slice(i, j), hit: false })
    out.push({ text: text.slice(j, j + kw.length), hit: true })
    i = j + kw.length
  }
  if (i < text.length) out.push({ text: text.slice(i), hit: false })
  return out.length ? out : [{ text, hit: false }]
}

const pad = (n: number, w = 2) => String(n).padStart(w, '0')

/** Local time `YYYY-MM-DD HH:mm:ss.SSS` for a unix-millisecond timestamp. */
export function formatLogTime(tsMs: number): string {
  if (!tsMs) return '-'
  const d = new Date(tsMs)
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}.${pad(d.getMilliseconds(), 3)}`
}

/** unix seconds -> value for <input type="datetime-local"> (local time). */
export function toDatetimeLocal(sec: number): string {
  if (!sec) return ''
  const d = new Date(sec * 1000)
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

/** <input type="datetime-local"> value -> unix seconds (0 when empty/invalid). */
export function fromDatetimeLocal(v: string): number {
  if (!v) return 0
  const ms = new Date(v).getTime()
  return Number.isFinite(ms) ? Math.floor(ms / 1000) : 0
}

export const NOTICE_TEXT: Record<string, [string, string]> = {
  unsupported_os: ['该节点不是 Linux，日志中心仅支持 Linux 节点', 'This node is not Linux; the log center only supports Linux nodes'], // i18n-ignore: bilingual tuple
  journalctl_missing: ['节点未提供 journalctl / systemd，无法读取系统日志', 'journalctl / systemd is not available on this node'], // i18n-ignore: bilingual tuple
  docker_unavailable: ['节点未安装或无法访问 Docker', 'Docker is not installed or not reachable on this node'], // i18n-ignore: bilingual tuple
  source_error: ['日志来源读取失败', 'Failed to read a log source'], // i18n-ignore: bilingual tuple
  source_not_found: ['日志文件不存在', 'Log file not found'], // i18n-ignore: bilingual tuple
  truncated: ['仅扫描了每个来源最新的部分日志，更早的记录可能未显示，请缩小时间范围', 'Only the newest lines of each source were scanned; narrow the time range for older entries'], // i18n-ignore: bilingual tuple
  restricted: ['当前角色无权读取该日志来源', 'Your role may not read this log source'], // i18n-ignore: bilingual tuple
}

export function noticeText(n: LogNotice, t: (zh: string, en: string) => string): string {
  const known = NOTICE_TEXT[n.code]
  const base = known ? t(known[0], known[1]) : n.message
  const extras = [n.node_name || n.node_id, n.source].filter(Boolean).join(' · ')
  const detail = known && n.code === 'source_error' && n.message ? `: ${n.message}` : ''
  return extras ? `${extras} — ${base}${detail}` : `${base}${detail}`
}

export function levelClass(level: string): string {
  switch (level) {
    case 'error':
      return 'text-red-500'
    case 'warn':
      return 'text-amber-500'
    case 'debug':
      return 'text-[var(--text-subtle)]'
    default:
      return 'text-[var(--text-muted)]'
  }
}
