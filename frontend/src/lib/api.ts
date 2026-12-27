import { detectLang, translateErrorCode } from './i18n'
import { clearActiveProfileToken, getActiveProfile, getActiveServerBase, isNativeAppHost } from './serverProfiles'

function resolveApiUrl(path: string): string {
  const base = getActiveServerBase()
  if (!base || /^https?:\/\//i.test(path)) return path
  return `${base}${path.startsWith('/') ? '' : '/'}${path}`
}

export interface ApiEnvelope<T = unknown> {
  code: number
  data: T
  message: string
}

const NODE_STORAGE_KEY = 'panel_active_node_id'

function readStoredNodeId(): string {
  try {
    return localStorage.getItem(NODE_STORAGE_KEY) || 'local'
  } catch {
    return 'local'
  }
}

let activeNodeId = readStoredNodeId()
const responseCache = new Map<string, unknown>()
const inflightGets = new Map<string, Promise<unknown>>()

export function getActiveNodeId(): string {
  return activeNodeId
}

export function setActiveNodeId(id: string) {
  activeNodeId = id || 'local'
  try {
    localStorage.setItem(NODE_STORAGE_KEY, activeNodeId)
  } catch {
    // ignore storage errors
  }
}

export function getCached<T = unknown>(path: string, nodeId?: string): T | undefined {
  return responseCache.get(`${nodeId ?? activeNodeId}:${path}`) as T | undefined
}

export function clearApiCache() {
  responseCache.clear()
  inflightGets.clear()
}

export class ApiError extends Error {
  code: number
  status: number
  constructor(message: string, code = -1, status = 400) {
    super(message)
    this.code = code
    this.status = status
  }
}

export interface ApiOptions extends RequestInit {
  confirm?: boolean
  nodeId?: string
  raw?: boolean
  silentError?: boolean
}

export function sanitizeErrorMessage(raw: string, status?: number, statusText?: string): string {
  const s = (raw || '').trim()
  const isMarkup =
    /^<(!doctype|html|head|body|svg|div|script|style|\?xml)\b/i.test(s) ||
    /<(html|head|body|svg|style|script)\b/i.test(s) ||
    s.includes('data:image/') ||
    /[A-Za-z0-9+/]{120,}={0,2}/.test(s)

  if (isMarkup) {
    const titleMatch = s.match(/<title[^>]*>([^<]+)<\/title>/i)
    const title = titleMatch ? titleMatch[1].replace(/\s+/g, ' ').trim() : ''
    if (title && title.length <= 80 && !title.includes('data:')) {
      return status ? `${title} (HTTP ${status})` : title
    }
    if (status === 401) return '登录状态已过期，请重新登录'
    if (status === 403) return '访问被拒绝 (HTTP 403)'
    if (status === 404) return '接口不存在或安全入口已失效 (HTTP 404)'
    if (status === 502 || status === 503 || status === 504) {
      return `服务暂时不可用或正在重启 (HTTP ${status})`
    }
    if (status && status >= 400) {
      return `请求失败，服务返回了异常页面 (HTTP ${status}${statusText ? ` ${statusText}` : ''})`
    }
    return '会话已失效或接口返回了异常页面，请刷新或重新登录'
  }

  const collapsed = s.replace(/\s+/g, ' ').trim()
  if (!collapsed) {
    return status ? `请求失败 (HTTP ${status}${statusText ? ` ${statusText}` : ''})` : '请求失败'
  }
  return collapsed.length > 220 ? `${collapsed.slice(0, 220)}…` : collapsed
}

export async function api<T = unknown>(path: string, opts: ApiOptions = {}): Promise<T> {
  const method = (opts.method || 'GET').toUpperCase()
  const dedupeKey =
    method === 'GET' && !opts.raw && !opts.signal
      ? `${opts.nodeId ?? activeNodeId}:${path}:${opts.silentError ? 's' : 'e'}`
      : ''
  if (dedupeKey) {
    const existing = inflightGets.get(dedupeKey)
    if (existing) {
      return existing as Promise<T>
    }
  }

  const run = (async (): Promise<T> => {
    const headers = new Headers(opts.headers || {})
    if (!(opts.body instanceof FormData) && opts.body && !headers.has('Content-Type')) {
      headers.set('Content-Type', 'application/json')
    }
    headers.set('X-Node-ID', opts.nodeId ?? activeNodeId)
    headers.set('X-Requested-With', 'Panel')
    const activeProf = getActiveProfile()
    const mobileClient = isNativeAppHost() || Boolean(activeProf?.url)
    if (mobileClient) {
      headers.set('X-Panel-Client', 'mobile-app')
    }
    if (activeProf?.token && !headers.has('Authorization')) {
      headers.set('Authorization', `Bearer ${activeProf.token}`)
    }
    if (activeProf?.entranceCode && !headers.has('X-Entrance-Code')) {
      headers.set('X-Entrance-Code', activeProf.entranceCode)
    }
    if (opts.confirm) {
      headers.set('X-Confirm-Action', 'true')
    }
    const isAuthEndpoint = path.startsWith('/api/v1/auth/login') || path.startsWith('/api/v1/auth/2fa')

    try {
      const res = await fetch(resolveApiUrl(path), {
        cache: 'no-store',
        ...opts,
        headers,
        credentials: 'same-origin',
      })

      if (res.status === 401 && !isAuthEndpoint) {
        clearActiveProfileToken()
        window.dispatchEvent(new CustomEvent('panel:unauthorized'))
        throw new ApiError('登录状态已过期，请重新登录', 40101, 401)
      }

      if (opts.raw) {
        if (!res.ok) {
          throw new ApiError(sanitizeErrorMessage(await res.text(), res.status, res.statusText), res.status, res.status)
        }
        return res as unknown as T
      }

      const contentType = (res.headers.get('content-type') || '').toLowerCase()
      const text = await res.text()
      let parsed: ApiEnvelope<T> | null = null
      try {
        parsed = JSON.parse(text) as ApiEnvelope<T>
      } catch {
        if (!res.ok) {
          throw new ApiError(sanitizeErrorMessage(text, res.status, res.statusText), res.status, res.status)
        }
        if (path.startsWith('/api/') && (contentType.includes('text/html') || /^<(!doctype|html|svg)\b/i.test(text.trim()))) {
          if (!isAuthEndpoint) {
            window.dispatchEvent(new CustomEvent('panel:unauthorized'))
          }
          throw new ApiError(sanitizeErrorMessage(text, res.status, res.statusText), res.status, res.status)
        }
        return text as unknown as T
      }

      if (!res.ok || (parsed && parsed.code !== 0)) {
        const activeLang = detectLang()
        const errCode = parsed?.code ?? res.status
        const rawMsg = parsed?.message || res.statusText
        const displayMsg = activeLang !== 'zh' ? translateErrorCode(activeLang, errCode, rawMsg) : rawMsg
        throw new ApiError(
          sanitizeErrorMessage(displayMsg, res.status, res.statusText),
          errCode,
          res.status,
        )
      }

      const d = parsed.data as unknown as { id?: unknown } | null
      if (d && typeof d === 'object' && typeof d.id === 'string' && d.id.startsWith('tsk_')) {
        window.dispatchEvent(new CustomEvent('panel:task-started', { detail: parsed.data }))
      }

      if (method === 'GET' && !opts.raw) {
        responseCache.set(`${opts.nodeId ?? activeNodeId}:${path}`, parsed.data)
      }

      return parsed.data
    } catch (err) {
      const suppressUnauth = err instanceof ApiError && err.status === 401 && !isAuthEndpoint
      if (!opts.silentError && !suppressUnauth) {
        const rawMsg = err instanceof Error ? err.message : String(err)
        const msg = sanitizeErrorMessage(rawMsg)
        if (!path.startsWith('/api/v1/auth/me') || !msg.includes('authentication required')) {
          window.dispatchEvent(new CustomEvent('panel:api-error', { detail: msg }))
        }
      }
      throw err
    } finally {
      if (dedupeKey) {
        inflightGets.delete(dedupeKey)
      }
    }
  })()

  if (dedupeKey) {
    inflightGets.set(dedupeKey, run)
  }
  return run
}

export function wsURL(path: string, nodeId?: string): string {
  const base = getActiveServerBase()
  let host = window.location.host
  let proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  if (base) {
    try {
      const u = new URL(base)
      host = u.host
      proto = u.protocol === 'https:' ? 'wss:' : 'ws:'
    } catch {
      // fall back to current origin
    }
  }
  const nid = nodeId ?? activeNodeId
  const params: string[] = []
  if (nid && nid !== 'local') params.push(`node_id=${encodeURIComponent(nid)}`)
  const tok = getActiveProfile()?.token
  if (tok) params.push(`token=${encodeURIComponent(tok)}`)
  if (params.length === 0) return `${proto}//${host}${path}`
  const sep = path.includes('?') ? '&' : '?'
  return `${proto}//${host}${path}${sep}${params.join('&')}`
}

export function downloadURL(path: string, nodeId?: string): string {
  const nid = nodeId ?? activeNodeId
  let full = resolveApiUrl(path)
  if (nid && nid !== 'local' && !full.includes('node_id=')) {
    full = `${full}${full.includes('?') ? '&' : '?'}node_id=${encodeURIComponent(nid)}`
  }
  return full
}

export async function copyText(text: string): Promise<boolean> {
  if (window.isSecureContext && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      return true
    } catch {
      // fall through to legacy textarea copy
    }
  }
  const ta = document.createElement('textarea')
  ta.value = text
  ta.setAttribute('readonly', '')
  ta.style.position = 'fixed'
  ta.style.opacity = '0'
  document.body.appendChild(ta)
  ta.select()
  let ok: boolean
  try {
    ok = document.execCommand('copy')
  } finally {
    document.body.removeChild(ta)
  }
  return ok
}

export function fmtBytes(bytes?: number | null): string {
  const n = Number(bytes || 0)
  if (n <= 0) return '0 B'
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB']
  const i = Math.min(units.length - 1, Math.floor(Math.log(n) / Math.log(1024)))
  const v = n / Math.pow(1024, i)
  return `${v >= 100 || i === 0 ? v.toFixed(0) : v.toFixed(1)} ${units[i]}`
}

export function fmtBps(bps?: number | null): string {
  const n = Number(bps || 0)
  if (n < 1024) return `${Math.round(n)} B/s`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB/s`
  return `${(n / (1024 * 1024)).toFixed(2)} MB/s`
}

export function fmtTime(ts?: number | null): string {
  if (!ts) return '-'
  const d = new Date(ts * 1000)
  const pad = (x: number) => String(x).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
}

export async function streamAIChat(
  scene: string,
  context: string,
  messages: { role: string; content: string }[],
  onDelta: (chunk: string) => void,
  onDone: () => void,
  onError: (msg: string) => void,
  opts?: { providerId?: string; model?: string; signal?: AbortSignal },
) {
  try {
    const res = await fetch('/api/v1/ai/chat/stream', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'X-Node-ID': activeNodeId,
        'X-Requested-With': 'Panel',
      },
      credentials: 'same-origin',
      signal: opts?.signal,
      body: JSON.stringify({
        scene,
        context,
        messages,
        ...(opts?.providerId ? { provider_id: opts.providerId } : {}),
        ...(opts?.model ? { model: opts.model } : {}),
      }),
    })
    if (!res.ok || !res.body) {
      onError(await res.text())
      return
    }
    const reader = res.body.getReader()
    const dec = new TextDecoder()
    let buf = ''
    while (true) {
      const { value, done } = await reader.read()
      if (done) break
      buf += dec.decode(value, { stream: true })
      const lines = buf.split('\n')
      buf = lines.pop() || ''
      for (const rawLine of lines) {
        const line = rawLine.trim()
        if (!line.startsWith('data:')) continue
        const payload = line.slice(5).trim()
        if (payload === '[DONE]') {
          onDone()
          return
        }
        try {
          const obj = JSON.parse(payload)
          if (obj.error) {
            onError(obj.error.message || JSON.stringify(obj.error))
            return
          }
          const delta = obj.choices?.[0]?.delta?.content
          if (typeof delta === 'string') {
            onDelta(delta)
          }
        } catch {
          // ignore non-json comments
        }
      }
    }
    onDone()
  } catch (e) {
    if (e instanceof DOMException && e.name === 'AbortError') {
      return
    }
    onError(e instanceof Error ? e.message : String(e))
  }
}
