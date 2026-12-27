import { describe, expect, it } from 'vitest'
import { normalizeRoute } from './nav'

describe('normalizeRoute network 8->5 consolidation', () => {
  it('maps legacy forward, tools, zerotrust, and wg routes cleanly', () => {
    expect(normalizeRoute('network', 'forward')).toEqual({ navKey: 'network', tab: 'tunnels', subTab: 'forward' })
    expect(normalizeRoute('network', 'multi_front')).toEqual({ navKey: 'network', tab: 'tunnels', subTab: 'forward' })
    expect(normalizeRoute('network', 'zerotrust')).toEqual({ navKey: 'network', tab: 'tunnels', subTab: 'zerotrust' })
    expect(normalizeRoute('network', 'tools')).toEqual({ navKey: 'network', tab: 'tunnels', subTab: 'tools' })
    expect(normalizeRoute('tools')).toEqual({ navKey: 'network', tab: 'tunnels', subTab: 'tools' })
    expect(normalizeRoute('network', 'wg')).toEqual({ navKey: 'network', tab: 'mesh', subTab: 'wg' })
    expect(normalizeRoute('network', 'cloudflare')).toEqual({ navKey: 'network', tab: 'cloudflare', subTab: undefined })
    expect(normalizeRoute('network', 'firewall')).toEqual({ navKey: 'network', tab: 'firewall', subTab: undefined })
  })

  it('normalizes settings plugin aliases to the dedicated plugins tab', () => {
    expect(normalizeRoute('settings', 'plugins')).toEqual({ navKey: 'settings', tab: 'plugins', subTab: undefined })
    expect(normalizeRoute('settings', 'marketplace')).toEqual({ navKey: 'settings', tab: 'plugins', subTab: undefined })
    expect(normalizeRoute('settings', 'extensions')).toEqual({ navKey: 'settings', tab: 'plugins', subTab: undefined })
  })

  it('normalizes domain expiry routes into Websites -> Domains & DNS', () => {
    expect(normalizeRoute('monitors', 'domains')).toEqual({ navKey: 'websites', tab: 'dns', subTab: 'expiry' })
    expect(normalizeRoute('websites', 'expiry')).toEqual({ navKey: 'websites', tab: 'dns', subTab: 'expiry' })
  })
})
