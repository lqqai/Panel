import { describe, expect, it } from 'vitest'
import { normalizeRoute } from '../../lib/nav'
import {
  FLEET_NODE,
  alertLogSources,
  buildAlertLogLink,
  buildLogLink,
  buildLogSearchParams,
  defaultFilters,
  extractContainerName,
  formatLogTime,
  fromDatetimeLocal,
  hasLogLinkParams,
  logSearchPath,
  maxPage,
  noticeText,
  pageableTotal,
  parseLogLink,
  splitHighlight,
  toDatetimeLocal,
} from './logUtils'

describe('buildLogSearchParams', () => {
  it('uses relative range, paging and trims the keyword', () => {
    const p = buildLogSearchParams({ ...defaultFilters(), q: '  timeout ', level: 'warn', range: '6h', pageSize: 50, page: 3 })
    expect(p.get('q')).toBe('timeout')
    expect(p.get('level')).toBe('warn')
    expect(p.get('since')).toBe('6h')
    expect(p.get('limit')).toBe('50')
    expect(p.get('offset')).toBe('100')
    expect(p.get('from')).toBeNull()
  })

  it('prefers explicit sources over types and uses absolute custom ranges', () => {
    const p = buildLogSearchParams({
      ...defaultFilters(),
      types: ['docker'],
      sources: ['docker:web', 'agent'],
      range: 'custom',
      from: 1700000000,
      to: 1700003600,
    })
    expect(p.get('source')).toBe('docker:web,agent')
    expect(p.get('type')).toBeNull()
    expect(p.get('from')).toBe('1700000000')
    expect(p.get('to')).toBe('1700003600')
    expect(p.get('since')).toBeNull()
  })

  it('falls back to types and clamps page size', () => {
    const p = buildLogSearchParams({ ...defaultFilters(), types: ['nginx', 'agent'], pageSize: 9999, page: 0 })
    expect(p.get('type')).toBe('nginx,agent')
    expect(p.get('limit')).toBe('500')
    expect(p.get('offset')).toBe('0')
  })

  it('picks the node or fleet endpoint', () => {
    expect(logSearchPath(defaultFilters('n1'))).toMatch(/^\/api\/v1\/logs\/search\?/)
    expect(logSearchPath(defaultFilters(FLEET_NODE))).toMatch(/^\/api\/v1\/fleet\/logs\?/)
  })
})

describe('paging helpers', () => {
  it('limits pages to the server window', () => {
    expect(maxPage(100, false)).toBe(20)
    expect(maxPage(100, true)).toBe(10)
    expect(maxPage(500, true)).toBe(2)
    expect(pageableTotal(99999, 100, true)).toBe(1000)
    expect(pageableTotal(42, 100, false)).toBe(42)
  })
})

describe('deep links', () => {
  it('round-trips filters through the hash', () => {
    const link = buildLogLink({ node: 'n1', sources: ['docker:web'], q: 'a&b', level: 'error', from: 100, to: 200 })
    expect(link.startsWith('#/monitors?tab=logcenter&')).toBe(true)
    const parsed = parseLogLink(link.slice(link.indexOf('?')))
    expect(parsed).toEqual({ node: 'n1', sources: ['docker:web'], q: 'a&b', level: 'error', from: 100, to: 200, range: 'custom' })
  })

  it('ignores invalid values', () => {
    const parsed = parseLogLink('?tab=logcenter&level=loud&type=docker,kernel&from=abc&range=3y')
    expect(parsed).toEqual({ types: ['docker'] })
    expect(hasLogLinkParams('?tab=logcenter')).toBe(false)
    expect(hasLogLinkParams('?tab=logcenter&node=local')).toBe(true)
  })

  it('keeps normalizeRoute compatible with the log tab', () => {
    expect(normalizeRoute('monitors', 'logcenter')).toEqual({ navKey: 'monitors', tab: 'logcenter' })
    expect(normalizeRoute('logs')).toEqual({ navKey: 'monitors', tab: 'logcenter', subTab: undefined })
    // legacy "logs" sub tab of the security hub must keep working
    expect(normalizeRoute('monitors', 'logs')).toEqual({ navKey: 'monitors', tab: 'security', subTab: 'logs' })
  })
})

describe('alert deep links', () => {
  it('extracts container names from alert titles', () => {
    expect(extractContainerName('[Panel Alert] 容器异常退出: my-app_1')).toBe('my-app_1')
    expect(extractContainerName('[Panel Alert] 节点 hk 容器异常退出：web.v2')).toBe('web.v2')
    expect(extractContainerName('[Panel Alert] CPU 过高')).toBe('')
  })

  it('maps categories to sources', () => {
    expect(alertLogSources({ category: 'container', title: 'x 容器异常退出: db' })).toEqual({ sources: ['docker:db'] })
    expect(alertLogSources({ category: 'container', title: 'x' })).toEqual({ types: ['docker'] })
    expect(alertLogSources({ category: 'cert' })).toEqual({ types: ['nginx'] })
    expect(alertLogSources({ category: 'node' })).toEqual({ types: ['agent'] })
    expect(alertLogSources({ category: 'threshold' })).toEqual({})
  })

  it('builds node + source + time window links', () => {
    const link = buildAlertLogLink(
      { node_id: 'n7', category: 'container', level: 'critical', title: '容器异常退出: web', created_at: 1_700_000_000 },
      1_700_000_100,
    )
    const parsed = parseLogLink(link.slice(link.indexOf('?')))
    expect(parsed.node).toBe('n7')
    expect(parsed.sources).toEqual(['docker:web'])
    expect(parsed.level).toBe('warn')
    expect(parsed.from).toBe(1_700_000_000 - 15 * 60)
    expect(parsed.to).toBe(1_700_000_100) // never beyond "now"
  })

  it('defaults to the local node and a relative range when the time is unknown', () => {
    const link = buildAlertLogLink({ category: 'threshold' })
    const parsed = parseLogLink(link.slice(link.indexOf('?')))
    expect(parsed.node).toBe('local')
    expect(parsed.range).toBe('1h')
    expect(parsed.from).toBeUndefined()
  })
})

describe('rendering helpers', () => {
  it('splits highlight segments case-insensitively', () => {
    expect(splitHighlight('Connection TIMEOUT: timeout', 'timeout')).toEqual([
      { text: 'Connection ', hit: false },
      { text: 'TIMEOUT', hit: true },
      { text: ': ', hit: false },
      { text: 'timeout', hit: true },
    ])
    expect(splitHighlight('abc', '')).toEqual([{ text: 'abc', hit: false }])
    expect(splitHighlight('abc', 'zzz')).toEqual([{ text: 'abc', hit: false }])
  })

  it('formats times and datetime-local values', () => {
    const ts = new Date(2026, 4, 1, 9, 8, 7, 6).getTime()
    expect(formatLogTime(ts)).toBe('2026-05-01 09:08:07.006')
    expect(formatLogTime(0)).toBe('-')
    const sec = Math.floor(new Date(2026, 4, 1, 9, 8, 0).getTime() / 1000)
    expect(toDatetimeLocal(sec)).toBe('2026-05-01T09:08')
    expect(fromDatetimeLocal('2026-05-01T09:08')).toBe(sec)
    expect(fromDatetimeLocal('')).toBe(0)
    expect(fromDatetimeLocal('nope')).toBe(0)
  })

  it('localizes notices', () => {
    const zh = (a: string) => a
    const en = (_a: string, b: string) => b
    expect(noticeText({ code: 'docker_unavailable', message: 'x', node_name: 'hk' }, zh)).toContain('hk — ')
    expect(noticeText({ code: 'truncated', message: 'x' }, en)).toMatch(/newest lines/)
    expect(noticeText({ code: 'weird', message: 'raw text' }, zh)).toBe('raw text')
  })
})
