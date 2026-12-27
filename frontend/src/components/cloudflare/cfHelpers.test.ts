import { describe, expect, it } from 'vitest'
import {
  buildCloudflareTokenURL,
  defaultServiceURL,
  formatDiffSummary,
  formatTTL,
  isProxiableType,
  matchZoneForHostname,
  parseLineList,
  planHasChanges,
  tunnelStatusTone,
  validateTTL,
} from './cfHelpers'

describe('cfHelpers', () => {
  it('parses and deduplicates multi-line and comma lists', () => {
    expect(parseLineList('https://a.com/1\n https://a.com/2 , https://a.com/1 \r\n\n')).toEqual([
      'https://a.com/1',
      'https://a.com/2',
    ])
  })

  it('detects proxy-capable DNS types', () => {
    expect(isProxiableType('a')).toBe(true)
    expect(isProxiableType('AAAA')).toBe(true)
    expect(isProxiableType('CNAME')).toBe(true)
    expect(isProxiableType('TXT')).toBe(false)
    expect(isProxiableType('MX')).toBe(false)
  })

  it('formats and validates TTL values', () => {
    expect(formatTTL(1, '自动')).toBe('自动')
    expect(formatTTL(60)).toBe('1m')
    expect(formatTTL(3600)).toBe('1h')
    expect(formatTTL(45)).toBe('45s')
    expect(validateTTL('1')).toBe(1)
    expect(validateTTL('300')).toBe(300)
    expect(validateTTL('15')).toBeNull()
    expect(validateTTL('999999')).toBeNull()
  })

  it('normalizes proxy targets for cloudflared ingress', () => {
    expect(defaultServiceURL('3000')).toBe('http://127.0.0.1:3000')
    expect(defaultServiceURL(':8080')).toBe('http://127.0.0.1:8080')
    expect(defaultServiceURL('https://10.0.0.2:443')).toBe('https://10.0.0.2:443')
    expect(defaultServiceURL('127.0.0.1:9000')).toBe('http://127.0.0.1:9000')
    expect(defaultServiceURL('', true)).toBe('https://127.0.0.1:443')
    expect(defaultServiceURL('', false)).toBe('http://127.0.0.1:80')
  })

  it('matches longest zone suffix for hostname', () => {
    const zones = [
      { id: '1', name: 'example.com', status: 'active' },
      { id: '2', name: 'sub.example.com', status: 'active' },
    ]
    expect(matchZoneForHostname(zones, 'app.sub.example.com')?.id).toBe('2')
    expect(matchZoneForHostname(zones, 'example.com')?.id).toBe('1')
    expect(matchZoneForHostname(zones, 'other.net')).toBeUndefined()
  })

  it('maps tunnel status tones and WAF diff summaries', () => {
    expect(tunnelStatusTone('healthy')).toBe('success')
    expect(tunnelStatusTone('degraded')).toBe('warning')
    expect(tunnelStatusTone('down')).toBe('danger')
    expect(tunnelStatusTone('inactive')).toBe('default')

    const plan = { changes: [], summary: { create: 2, update: 1, delete: 0, unchanged: 3 }, hash: 'abc' }
    expect(formatDiffSummary(plan)).toBe('+2 / ~1 / -0 / =3')
    expect(planHasChanges(plan)).toBe(true)
    expect(planHasChanges({ ...plan, summary: { create: 0, update: 0, delete: 0, unchanged: 3 } })).toBe(false)
  })

  it('builds a pre-filled Cloudflare API token creation URL with required permissions', () => {
    const raw = buildCloudflareTokenURL('My Panel')
    const url = new URL(raw)
    expect(url.origin).toBe('https://dash.cloudflare.com')
    expect(url.pathname).toBe('/profile/api-tokens')
    expect(url.searchParams.get('accountId')).toBe('*')
    expect(url.searchParams.get('zoneId')).toBe('all')
    expect(url.searchParams.get('name')).toBe('My Panel')
    const perms = JSON.parse(url.searchParams.get('permissionGroupKeys') || '[]') as { key: string; type: string }[]
    expect(perms).toEqual([
      { key: 'zone', type: 'read' },
      { key: 'dns', type: 'edit' },
      { key: 'argotunnel', type: 'edit' },
      { key: 'cache_purge', type: 'edit' },
      { key: 'zone_waf', type: 'edit' },
      { key: 'account_settings', type: 'read' },
    ])
  })
})
