import { describe, expect, it } from 'vitest'
import { NAV_GROUPS, NAV_META, NAV_META_MAP } from './navMeta'
import { normalizeRoute } from './nav'

describe('navMeta and route normalization', () => {
  it('groups exactly 11 nav items into 4 balanced groups with concise bilingual labels', () => {
    expect(NAV_GROUPS.length).toBe(4)
    expect(NAV_META.length).toBe(11)
    expect(NAV_META_MAP.runtimes).toBeUndefined()
    const groupKeys = new Set(NAV_GROUPS.map((g) => g.key))
    for (const item of NAV_META) {
      expect(groupKeys.has(item.groupKey)).toBe(true)
      expect(item.labelZh.length).toBeGreaterThan(0)
      expect(item.labelZh.length).toBeLessThanOrEqual(3)
      expect(item.labelEn.length).toBeGreaterThan(0)
      expect(item.module.length).toBeGreaterThan(0)
    }
    expect(NAV_META_MAP.dashboard.labelZh).toBe('概览')
    expect(NAV_META_MAP.monitors.labelZh).toBe('运维')
    expect(NAV_META_MAP.hostsys.labelZh).toBe('主机')
    expect(NAV_META_MAP.ssh.labelZh).toBe('终端')
  })

  it('normalizes legacy routes and tabs cleanly into the 11-menu taxonomy', () => {
    expect(normalizeRoute('tools')).toEqual({ navKey: 'network', tab: 'tools', subTab: undefined })
    expect(normalizeRoute('tools', 'tunnels')).toEqual({ navKey: 'network', tab: 'tools', subTab: 'tunnels' })
    expect(normalizeRoute('processes')).toEqual({ navKey: 'hostsys', tab: 'procs', subTab: undefined })
    expect(normalizeRoute('processes', 'logs')).toEqual({ navKey: 'monitors', tab: 'logcenter', subTab: 'logs' })
    expect(normalizeRoute('hostsys', 'logs')).toEqual({ navKey: 'monitors', tab: 'logcenter', subTab: 'logs' })
    expect(normalizeRoute('disks', 'smart')).toEqual({ navKey: 'hostsys', tab: 'disks', subTab: 'smart' })
    expect(normalizeRoute('backups', 'migration')).toEqual({ navKey: 'monitors', tab: 'backups', subTab: 'migration' })
    expect(normalizeRoute('crons', 'history')).toEqual({ navKey: 'monitors', tab: 'crons', subTab: 'history' })
    expect(normalizeRoute('audits', 'blacklist')).toEqual({ navKey: 'monitors', tab: 'security', subTab: 'blacklist' })
    expect(normalizeRoute('runtimes', 'node')).toEqual({ navKey: 'hostsys', tab: 'runtimes' })
    expect(normalizeRoute('deploys')).toEqual({ navKey: 'containers', tab: 'deploy' })
    expect(normalizeRoute('ssh', 'sshd')).toEqual({ navKey: 'monitors', tab: 'security', subTab: 'defense' })
    expect(normalizeRoute('ssh', 'known')).toEqual({ navKey: 'ssh', tab: 'keys', subTab: 'known' })
    expect(normalizeRoute('websites', 'ddns')).toEqual({ navKey: 'websites', tab: 'dns', subTab: 'ddns' })
    expect(normalizeRoute('containers', 'images')).toEqual({ navKey: 'containers', tab: 'resources', subTab: 'images' })
    expect(normalizeRoute('network', 'multi_front')).toEqual({ navKey: 'network', tab: 'forward', subTab: 'multi_front' })
    expect(normalizeRoute('network', 'traffic')).toEqual({ navKey: 'network', tab: 'overview', subTab: 'traffic' })
    expect(normalizeRoute('databases', 'mysql')).toEqual({ navKey: 'databases', tab: 'instances', subTab: 'mysql' })
    expect(normalizeRoute('settings', 'mfa')).toEqual({ navKey: 'settings', tab: 'sec', subTab: 'mfa' })
    expect(normalizeRoute('settings', 'region')).toEqual({ navKey: 'settings', tab: 'general' })
  })
})
