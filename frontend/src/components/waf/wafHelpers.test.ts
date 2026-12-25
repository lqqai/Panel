import { describe, expect, it } from 'vitest'
import {
  bansToCSV,
  bansToJSON,
  countBySource,
  countryName,
  csvCell,
  defaultWafConfig,
  emptyBanForm,
  engineState,
  entryCoversIP,
  filterBans,
  findSelfConflict,
  formatDuration,
  geoCacheState,
  hitCount,
  isValidCIDR,
  isValidIP,
  isValidIPOrCIDR,
  missingGeoCountries,
  normalizeWafConfig,
  parseIPListText,
  parseIntInRange,
  pruneSelection,
  remainingState,
  searchCountries,
  selectableKeys,
  selectedEntries,
  toUnbanItem,
  toggleAll,
  toggleCountry,
  toggleKey,
  toggleSource,
  validateBanForm,
  validateWafConfig,
  wafPayloadIfChanged,
  banKey,
} from './wafHelpers'
import type { BanEntry } from './wafTypes'

const mk = (o: Partial<BanEntry>): BanEntry => ({
  source: 'manual',
  ip: '1.2.3.4',
  reason: '',
  created_at: 0,
  expires_at: 0,
  remaining_sec: 0,
  permanent: false,
  removable: true,
  ...o,
})

describe('IP / CIDR validation', () => {
  it('validates IPv4 and IPv6', () => {
    expect(isValidIP('1.2.3.4')).toBe(true)
    expect(isValidIP('256.1.1.1')).toBe(false)
    expect(isValidIP('01.2.3.4')).toBe(false)
    expect(isValidIP('::1')).toBe(true)
    expect(isValidIP('2001:db8::8a2e:370:7334')).toBe(true)
    expect(isValidIP('::ffff:1.2.3.4')).toBe(true)
    expect(isValidIP('2001:db8:::1')).toBe(false)
    expect(isValidIP('1:2:3:4:5:6:7')).toBe(false)
    expect(isValidIP('fe80::1%eth0')).toBe(false)
    expect(isValidIP('abc')).toBe(false)
  })

  it('validates CIDR prefixes per family', () => {
    expect(isValidCIDR('10.0.0.0/8')).toBe(true)
    expect(isValidCIDR('10.0.0.0/33')).toBe(false)
    expect(isValidCIDR('2001:db8::/32')).toBe(true)
    expect(isValidCIDR('2001:db8::/129')).toBe(false)
    expect(isValidCIDR('10.0.0.0/')).toBe(false)
    expect(isValidCIDR('/8')).toBe(false)
    expect(isValidIPOrCIDR('1.1.1.1')).toBe(true)
    expect(isValidIPOrCIDR('1.1.1.1/24')).toBe(true)
  })

  it('checks coverage across v4/v6', () => {
    expect(entryCoversIP('10.0.0.0/8', '10.2.3.4')).toBe(true)
    expect(entryCoversIP('10.0.0.0/8', '11.0.0.1')).toBe(false)
    expect(entryCoversIP('1.2.3.4', '1.2.3.4')).toBe(true)
    expect(entryCoversIP('2001:db8::/32', '2001:db8:1::5')).toBe(true)
    expect(entryCoversIP('2001:db8::/32', '2001:db9::1')).toBe(false)
    expect(entryCoversIP('10.0.0.0/8', '::1')).toBe(false)
    expect(entryCoversIP('0.0.0.0/0', '8.8.8.8')).toBe(true)
  })

  it('parses list text, dedupes and reports invalid lines', () => {
    const r = parseIPListText('1.1.1.1\n\nfoo\n2001:db8::/32, 1.1.1.1\n10.0.0.0/40')
    expect(r.items).toEqual(['1.1.1.1', '2001:db8::/32'])
    expect(r.invalid).toEqual([
      { line: 3, value: 'foo' },
      { line: 5, value: '10.0.0.0/40' },
    ])
  })

  it('detects entries that would lock out the requester', () => {
    expect(findSelfConflict(['9.9.9.9', '10.0.0.0/8'], '10.1.1.1')).toBe('10.0.0.0/8')
    expect(findSelfConflict(['9.9.9.9'], '10.1.1.1')).toBeNull()
    expect(findSelfConflict(['10.0.0.0/8'], '')).toBeNull()
  })
})

describe('ban remaining time', () => {
  it('shows permanent only when permanent=true', () => {
    expect(remainingState(mk({ permanent: true }), 1000, 1000)).toEqual({ kind: 'permanent' })
    expect(remainingState(mk({ expiry_unknown: true }), 1000, 1000)).toEqual({ kind: 'unknown' })
    expect(remainingState(mk({}), 1000, 1000)).toEqual({ kind: 'unknown' })
  })

  it('counts down from expires_at or remaining_sec', () => {
    expect(remainingState(mk({ expires_at: 1600 }), 1000, 900)).toEqual({ kind: 'left', sec: 600 })
    expect(remainingState(mk({ expires_at: 900 }), 1000, 900)).toEqual({ kind: 'expired' })
    expect(remainingState(mk({ remaining_sec: 300 }), 1100, 1000)).toEqual({ kind: 'left', sec: 200 })
    expect(remainingState(mk({ remaining_sec: 50 }), 1100, 1000)).toEqual({ kind: 'expired' })
  })

  it('formats durations in both languages', () => {
    expect(formatDuration(59, 'zh')).toBe('59秒')
    expect(formatDuration(3600 * 5 + 60 * 12, 'zh')).toBe('5小时12分')
    expect(formatDuration(86400 * 2 + 3600 * 3, 'en')).toBe('2d 3h')
    expect(formatDuration(180, 'en')).toBe('3m')
    expect(formatDuration(-5, 'en')).toBe('0s')
  })
})

describe('ban list filtering / selection', () => {
  const items = [
    mk({ source: 'sshguard', ip: '1.1.1.1', reason: 'ssh brute', country: 'US' }),
    mk({ source: 'fail2ban', ip: '2.2.2.2', jail: 'sshd', reason: 'maxretry' }),
    mk({ source: 'site', ip: '3.3.3.0/24', site_id: 's1', site_name: 'blog.example.com', removable: false }),
    mk({ source: 'manual', ip: '4.4.4.4', reason: 'scanner' }),
  ]

  it('filters by source and search text', () => {
    expect(filterBans(items, { q: '', sources: [] })).toHaveLength(4)
    expect(filterBans(items, { q: '', sources: ['fail2ban', 'manual'] }).map((e) => e.ip)).toEqual(['2.2.2.2', '4.4.4.4'])
    expect(filterBans(items, { q: 'BLOG', sources: [] }).map((e) => e.ip)).toEqual(['3.3.3.0/24'])
    expect(filterBans(items, { q: 'sshd', sources: [] }).map((e) => e.ip)).toEqual(['2.2.2.2'])
    expect(filterBans(items, { q: 'us', sources: ['sshguard'] })).toHaveLength(1)
  })

  it('counts by source and toggles source chips', () => {
    expect(countBySource(items)).toEqual({ sshguard: 1, fail2ban: 1, crowdsec: 0, manual: 1, site: 1 })
    expect(toggleSource([], 'site')).toEqual(['site'])
    expect(toggleSource(['site'], 'site')).toEqual([])
  })

  it('only allows removable rows to be selected and prunes stale selections', () => {
    const keys = selectableKeys(items)
    expect(keys).toHaveLength(3)
    let sel = toggleAll(new Set(), keys)
    expect(sel.size).toBe(3)
    sel = toggleAll(sel, keys)
    expect(sel.size).toBe(0)
    sel = toggleKey(sel, keys[0])
    sel = toggleKey(sel, 'gone|9.9.9.9||')
    expect(pruneSelection(sel, items).size).toBe(1)
    expect(selectedEntries(items, sel).map((e) => e.ip)).toEqual(['1.1.1.1'])
  })

  it('builds unban payload items with jail / site id', () => {
    expect(toUnbanItem(items[1])).toEqual({ source: 'fail2ban', ip: '2.2.2.2', jail: 'sshd' })
    expect(toUnbanItem(items[2])).toEqual({ source: 'site', ip: '3.3.3.0/24', site_id: 's1' })
    expect(banKey(items[1])).toBe('fail2ban|2.2.2.2|sshd|')
  })
})

describe('export', () => {
  it('guards CSV cells against formula injection and escapes quotes', () => {
    expect(csvCell('=cmd|calc')).toBe("'=cmd|calc")
    expect(csvCell('+1')).toBe("'+1")
    expect(csvCell('-2')).toBe("'-2")
    expect(csvCell('@SUM(A1)')).toBe("'@SUM(A1)")
    expect(csvCell('a,b')).toBe('"a,b"')
    expect(csvCell('say "hi"')).toBe('"say ""hi"""')
    expect(csvCell(-5)).toBe('-5')
    expect(csvCell(undefined)).toBe('')
  })

  it('renders CSV and JSON', () => {
    const e = mk({ ip: '1.2.3.4', reason: '=evil()', created_at: 1700000000, expires_at: 1700003600, jail: 'sshd', site_name: 'a,b' })
    const csv = bansToCSV([e, mk({ permanent: true, ip: '5.5.5.5' })])
    const lines = csv.trim().split('\r\n')
    expect(lines[0]).toBe('source,ip,country,reason,created_at,expires_at,permanent,jail,site')
    expect(lines[1]).toBe("manual,1.2.3.4,,'=evil(),2023-11-14T22:13:20.000Z,2023-11-14T23:13:20.000Z,false,sshd,\"a,b\"")
    expect(lines[2]).toBe('manual,5.5.5.5,,,,,true,,')
    expect(JSON.parse(bansToJSON([e]))[0].ip).toBe('1.2.3.4')
  })
})

describe('manual ban form', () => {
  it('validates fields and builds payload', () => {
    const f = { ...emptyBanForm(), ip: '1.2.3.4', hours: '12', reason: ' scanner ' }
    expect(validateBanForm(f).payload).toEqual({ source: 'manual', ip: '1.2.3.4', hours: 12, reason: 'scanner' })
    expect(validateBanForm({ ...f, ip: '' }).errors.ip).toBe('ip_required')
    expect(validateBanForm({ ...f, ip: 'x.y' }).errors.ip).toBe('ip_invalid')
    expect(validateBanForm({ ...f, ip: '10.0.0.0/8' }, '10.1.1.1').errors.ip).toBe('ip_self')
    expect(validateBanForm({ ...f, hours: '-1' }).errors.hours).toBe('hours_invalid')
    expect(validateBanForm({ ...f, hours: '1.5' }).errors.hours).toBe('hours_invalid')
    expect(validateBanForm({ ...f, hours: '0' }).payload?.hours).toBe(0)
  })

  it('requires a jail for fail2ban', () => {
    const f = { ...emptyBanForm(), ip: '1.2.3.4', source: 'fail2ban' as const }
    expect(validateBanForm(f).errors.jail).toBe('jail_required')
    expect(validateBanForm({ ...f, jail: 'sshd' }).payload?.jail).toBe('sshd')
    expect(validateBanForm({ ...f, source: 'manual', jail: 'sshd' }).payload?.jail).toBeUndefined()
  })
})

describe('engines & hits', () => {
  it('derives engine state', () => {
    expect(engineState(undefined)).toBe('missing')
    expect(engineState({ installed: false, running: false })).toBe('missing')
    expect(engineState({ installed: true, running: false })).toBe('stopped')
    expect(engineState({ installed: true, running: true })).toBe('running')
  })

  it('reads per-status hit counts', () => {
    expect(hitCount({ by_status: { '403': 3 } }, '403')).toBe(3)
    expect(hitCount({ by_status: { '403': 3 } }, '444')).toBe(0)
  })
})

describe('site WAF config', () => {
  it('fills defaults and clamps invalid values', () => {
    expect(normalizeWafConfig(undefined)).toEqual(defaultWafConfig())
    const n = normalizeWafConfig({
      rate_limit: { enabled: true, rate: -5, unit: 'x' as 's', burst: 1e9, nodelay: true, conn_limit: 5, status: 500 as 429 },
      geo: { mode: 'weird' as 'off', countries: ['cn', 'CN', 'usa', ' us '] },
      deny_status: 500 as 403,
    })
    expect(n.rate_limit).toEqual({ enabled: true, rate: 1, unit: 's', burst: 100000, nodelay: true, conn_limit: 5, status: 429 })
    expect(n.geo).toEqual({ mode: 'off', countries: ['CN', 'US'] })
    expect(n.deny_status).toBe(403)
    expect(normalizeWafConfig({ deny_status: 444, rate_limit: { ...defaultWafConfig().rate_limit, status: 503 } }).rate_limit.status).toBe(503)
  })

  it('only emits waf payload when changed', () => {
    const orig = defaultWafConfig()
    expect(wafPayloadIfChanged(orig, defaultWafConfig())).toBeUndefined()
    expect(wafPayloadIfChanged(undefined, defaultWafConfig())).toBeUndefined()
    const cur = { ...orig, deny_status: 444 as const }
    expect(wafPayloadIfChanged(orig, cur)?.deny_status).toBe(444)
    expect(wafPayloadIfChanged(orig, undefined)).toBeUndefined()
  })

  it('validates config', () => {
    const cfg = defaultWafConfig()
    expect(validateWafConfig(cfg)).toEqual([])
    expect(validateWafConfig({ ...cfg, geo: { mode: 'allow', countries: [] } })).toEqual(['allow_empty'])
    expect(validateWafConfig({ ...cfg, geo: { mode: 'block', countries: [] } })).toEqual([])
    expect(validateWafConfig({ ...cfg, rate_limit: { ...cfg.rate_limit, enabled: true, rate: 0 } })).toEqual(['rate'])
  })

  it('parses ints in range', () => {
    expect(parseIntInRange('12', 1, 20)).toBe(12)
    expect(parseIntInRange('0', 1, 20)).toBeNull()
    expect(parseIntInRange('', 0, 20)).toBeNull()
    expect(parseIntInRange('1.5', 0, 20)).toBeNull()
    expect(parseIntInRange('21', 0, 20)).toBeNull()
  })
})

describe('countries & geo cache', () => {
  const geo = {
    countries: [
      { country: 'CN', count: 8000, fetched_at: 1, source: 'x' },
      { country: 'RU', count: 0, fetched_at: 1, source: 'x' },
      { country: 'US', count: 9000, fetched_at: 1, source: 'x' },
    ],
    stale: ['US'],
  }

  it('resolves names and searches by code / zh / en', () => {
    expect(countryName('cn', 'zh')).toBe('中国大陆')
    expect(countryName('US', 'en')).toBe('United States')
    expect(countryName('ZZ', 'en')).toBe('ZZ')
    expect(searchCountries('日本').map((c) => c.code)).toEqual(['JP'])
    expect(searchCountries('germ').map((c) => c.code)).toEqual(['DE'])
    expect(searchCountries('us')[0].code).toBe('US')
    expect(searchCountries('').length).toBeGreaterThan(50)
  })

  it('reports cache state and missing countries', () => {
    expect(geoCacheState('CN', geo)).toBe('ok')
    expect(geoCacheState('US', geo)).toBe('stale')
    expect(geoCacheState('RU', geo)).toBe('missing')
    expect(geoCacheState('JP', geo)).toBe('missing')
    expect(geoCacheState('JP', null)).toBe('missing')
    const cfg = { geo: { mode: 'block' as const, countries: ['CN', 'RU', 'JP'] } }
    expect(missingGeoCountries(cfg, geo)).toEqual(['RU', 'JP'])
    expect(missingGeoCountries({ geo: { mode: 'off', countries: ['RU'] } }, geo)).toEqual([])
    expect(toggleCountry(['CN'], 'us')).toEqual(['CN', 'US'])
    expect(toggleCountry(['CN', 'US'], 'cn')).toEqual(['US'])
  })
})
