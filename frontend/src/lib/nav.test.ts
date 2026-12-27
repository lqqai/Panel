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
})
