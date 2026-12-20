import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  ApiError,
  api,
  clearApiCache,
  downloadURL,
  getCached,
  sanitizeErrorMessage,
  setActiveNodeId,
  wsURL,
} from './api'

describe('sanitizeErrorMessage', () => {
  it('cleans HTML error pages into concise messages', () => {
    expect(sanitizeErrorMessage('<!doctype html><html><body>502 Bad Gateway</body></html>', 502)).toContain('HTTP 502')
    expect(sanitizeErrorMessage('<html><title>Nginx Error</title></html>', 500)).toBe('Nginx Error (HTTP 500)')
    expect(sanitizeErrorMessage('<html><body>Unauthorized</body></html>', 401)).toContain('登录状态已过期')
  })

  it('truncates excessively long plain messages', () => {
    const out = sanitizeErrorMessage('connection error: '.repeat(25))
    expect(out.length).toBeLessThanOrEqual(225)
    expect(out.endsWith('…')).toBe(true)
  })
})

describe('api helper', () => {
  const fetchMock = vi.fn()

  beforeEach(() => {
    clearApiCache()
    setActiveNodeId('local')
    localStorage.clear()
    vi.stubGlobal('fetch', fetchMock)
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    fetchMock.mockReset()
  })

  it('dispatches panel:unauthorized on HTTP 401', async () => {
    const handler = vi.fn()
    window.addEventListener('panel:unauthorized', handler)
    fetchMock.mockResolvedValueOnce(new Response('Unauthorized', { status: 401 }))
    await expect(api('/api/v1/nodes', { silentError: true })).rejects.toBeInstanceOf(ApiError)
    expect(handler).toHaveBeenCalledTimes(1)
    window.removeEventListener('panel:unauthorized', handler)
  })

  it('treats HTML 200 responses on /api/ paths as expired sessions', async () => {
    const handler = vi.fn()
    window.addEventListener('panel:unauthorized', handler)
    fetchMock.mockResolvedValueOnce(
      new Response('<!DOCTYPE html><html><body>Login</body></html>', {
        status: 200,
        headers: { 'Content-Type': 'text/html' },
      }),
    )
    await expect(api('/api/v1/nodes', { silentError: true })).rejects.toBeInstanceOf(ApiError)
    expect(handler).toHaveBeenCalledTimes(1)
    window.removeEventListener('panel:unauthorized', handler)
  })

  it('attaches X-Confirm-Action and X-Node-ID headers and caches GET responses', async () => {
    fetchMock.mockResolvedValueOnce(
      new Response(JSON.stringify({ code: 0, data: { ok: true }, message: 'ok' }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }),
    )
    const data = await api<{ ok: boolean }>('/api/v1/demo', { confirm: true, nodeId: 'node_hk' })
    expect(data).toEqual({ ok: true })
    const [, init] = fetchMock.mock.calls[0]
    const hdrs = init.headers as Headers
    expect(hdrs.get('X-Confirm-Action')).toBe('true')
    expect(hdrs.get('X-Node-ID')).toBe('node_hk')
    expect(getCached('/api/v1/demo', 'node_hk')).toEqual({ ok: true })
    clearApiCache()
    expect(getCached('/api/v1/demo', 'node_hk')).toBeUndefined()
  })

  it('translates error codes when lang=en', async () => {
    localStorage.setItem('panel-lang', 'en')
    fetchMock.mockResolvedValueOnce(
      new Response(JSON.stringify({ code: 40304, data: null, message: '无权限' }), {
        status: 403,
        headers: { 'Content-Type': 'application/json' },
      }),
    )
    await expect(api('/api/v1/settings', { silentError: true })).rejects.toThrow(/permission/i)
  })

  it('builds wsURL and downloadURL with node_id for remote nodes', () => {
    setActiveNodeId('node_sg')
    expect(wsURL('/ws/v1/metrics/live')).toContain('node_id=node_sg')
    expect(downloadURL('/api/v1/files/download?path=/a')).toContain('&node_id=node_sg')
    expect(downloadURL('/api/v1/files/download', 'local')).toBe('/api/v1/files/download')
  })
})
