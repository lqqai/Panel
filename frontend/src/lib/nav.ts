import { useEffect, useState } from 'react'

export interface NormalizedRoute {
  navKey: string
  tab?: string
  subTab?: string
}

export function normalizeRoute(rawNav: string, rawTab?: string): NormalizedRoute {
  const nav = rawNav.trim()
  const tab = rawTab?.trim() || undefined

  switch (nav) {
    case 'logs':
      return { navKey: 'monitors', tab: 'logcenter', subTab: tab }
    case 'cloudflare':
      return { navKey: 'network', tab: 'cloudflare', subTab: tab }
    case 'tools':
      return { navKey: 'network', tab: 'tunnels', subTab: 'tools' }
    case 'processes':
      if (tab === 'journal' || tab === 'logs') {
        return { navKey: 'monitors', tab: 'logcenter', subTab: tab }
      }
      return { navKey: 'hostsys', tab: 'procs', subTab: tab }
    case 'disks':
      return { navKey: 'hostsys', tab: 'disks', subTab: tab }
    case 'backups':
      return { navKey: 'monitors', tab: 'backups', subTab: tab }
    case 'crons':
      return { navKey: 'monitors', tab: 'crons', subTab: tab }
    case 'audits':
      return { navKey: 'monitors', tab: 'security', subTab: tab }
    case 'runtimes':
      return { navKey: 'hostsys', tab: 'runtimes' }
    case 'deploys':
      return { navKey: 'containers', tab: 'deploy' }
    case 'ssh':
      if (tab === 'sshd') {
        return { navKey: 'monitors', tab: 'security', subTab: 'defense' }
      }
      if (tab === 'known') {
        return { navKey: 'ssh', tab: 'keys', subTab: 'known' }
      }
      return { navKey: 'ssh', tab }
    case 'network':
      if (tab === 'interfaces' || tab === 'routes' || tab === 'traffic') {
        return { navKey: 'network', tab: 'overview', subTab: tab }
      }
      if (tab === 'forward' || tab === 'multi_front') {
        return { navKey: 'network', tab: 'tunnels', subTab: 'forward' }
      }
      if (tab === 'zerotrust') {
        return { navKey: 'network', tab: 'tunnels', subTab: 'zerotrust' }
      }
      if (tab === 'tools' || tab === 'tunnels' || tab === 'utility' || tab === 'all' || tab === 'installed' || tab === 'available') {
        return { navKey: 'network', tab: 'tunnels', subTab: 'tools' }
      }
      if (tab === 'wg') {
        return { navKey: 'network', tab: 'mesh', subTab: 'wg' }
      }
      return { navKey: 'network', tab }
    case 'containers':
      if (tab === 'images' || tab === 'volumes' || tab === 'networks') {
        return { navKey: 'containers', tab: 'resources', subTab: tab }
      }
      return { navKey: 'containers', tab }
    case 'websites':
      if (tab === 'ddns') {
        return { navKey: 'websites', tab: 'dns', subTab: 'ddns' }
      }
      if (tab === 'domains' || tab === 'expiry') {
        return { navKey: 'websites', tab: 'dns', subTab: 'expiry' }
      }
      return { navKey: 'websites', tab }
    case 'nodes':
      if (tab === 'fleet') {
        return { navKey: 'nodes', tab: 'resources' }
      }
      if (tab === 'enroll') {
        return { navKey: 'nodes', tab: 'wall' }
      }
      return { navKey: 'nodes', tab }
    case 'databases':
      if (tab === 'postgresql' || tab === 'mysql' || tab === 'mariadb' || tab === 'redis') {
        return { navKey: 'databases', tab: 'instances', subTab: tab }
      }
      return { navKey: 'databases', tab }
    case 'monitors':
      if (tab === 'domains') {
        return { navKey: 'websites', tab: 'dns', subTab: 'expiry' }
      }
      if (tab === 'statuspage') {
        return { navKey: 'monitors', tab: 'uptime', subTab: 'statuspage' }
      }
      if (tab === 'rules' || tab === 'events' || tab === 'channels') {
        return { navKey: 'monitors', tab: 'alerts', subTab: tab }
      }
      if (tab === 'storages' || tab === 'snapshots' || tab === 'migration') {
        return { navKey: 'monitors', tab: 'backups', subTab: tab }
      }
      if (tab === 'history') {
        return { navKey: 'monitors', tab: 'crons' }
      }
      if (tab === 'cve' || tab === 'baseline' || tab === 'sshguard' || tab === 'blacklist' || tab === 'logs') {
        return { navKey: 'monitors', tab: 'security', subTab: tab }
      }
      return { navKey: 'monitors', tab }
    case 'hostsys':
      if (tab === 'logs' || tab === 'journal') {
        return { navKey: 'monitors', tab: 'logcenter', subTab: tab }
      }
      if (tab === 'tuning' || tab === 'identity' || tab === 'netfiles' || tab === 'packages' || tab === 'users' || tab === 'power') {
        return { navKey: 'hostsys', tab: 'system', subTab: tab }
      }
      return { navKey: 'hostsys', tab }
    case 'settings':
      if (tab === 'region') {
        return { navKey: 'settings', tab: 'general' }
      }
      if (tab === 'mfa' || tab === 'users') {
        return { navKey: 'settings', tab: 'sec', subTab: tab }
      }
      if (tab === 'extensions' || tab === 'marketplace') {
        return { navKey: 'settings', tab: 'plugins' }
      }
      return { navKey: 'settings', tab }
    default:
      return { navKey: nav, tab }
  }
}

export function parseTabFromHash<T extends string>(defaultTab: T, validTabs: readonly T[]): T {
  if (typeof window === 'undefined') return defaultTab
  const idx = window.location.hash.indexOf('?')
  if (idx < 0) return defaultTab
  const params = new URLSearchParams(window.location.hash.slice(idx + 1))
  const t = params.get('tab')
  if (t && (validTabs as readonly string[]).includes(t)) {
    return t as T
  }
  return defaultTab
}

export function useHashTab<T extends string>(defaultTab: T, validTabs: readonly T[]): [T, (next: T) => void] {
  const [tab, setTabState] = useState<T>(() => parseTabFromHash(defaultTab, validTabs))

  useEffect(() => {
    const sync = () => {
      const idx = window.location.hash.indexOf('?')
      if (idx >= 0) {
        const params = new URLSearchParams(window.location.hash.slice(idx + 1))
        const next = params.get('tab')
        if (next && (validTabs as readonly string[]).includes(next)) {
          setTabState(next as T)
        }
      }
    }
    const onCustom = (ev: Event) => {
      const detail = (ev as CustomEvent<{ tab?: string; subTab?: string }>).detail
      const next = detail?.tab
      if (next && (validTabs as readonly string[]).includes(next)) {
        setTabState(next as T)
      }
    }
    window.addEventListener('hashchange', sync)
    window.addEventListener('popstate', sync)
    window.addEventListener('panel:switch-tab', onCustom)
    return () => {
      window.removeEventListener('hashchange', sync)
      window.removeEventListener('popstate', sync)
      window.removeEventListener('panel:switch-tab', onCustom)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const setTab = (next: T) => {
    setTabState(next)
    if (typeof window !== 'undefined') {
      const base = window.location.hash.split('?')[0] || '#/'
      const nextHash = `${base}?tab=${encodeURIComponent(next)}`
      if (window.location.hash !== nextHash) {
        window.history.replaceState(null, '', nextHash)
      }
    }
  }

  return [tab, setTab]
}

export function parseSubTabFromHash<T extends string>(defaultSub: T, validSubs: readonly T[]): T {
  if (typeof window === 'undefined') return defaultSub
  const idx = window.location.hash.indexOf('?')
  if (idx < 0) return defaultSub
  const params = new URLSearchParams(window.location.hash.slice(idx + 1))
  const s = params.get('sub')
  if (s && (validSubs as readonly string[]).includes(s)) {
    return s as T
  }
  return defaultSub
}

export function useHashSubTab<T extends string>(defaultSub: T, validSubs: readonly T[]): [T, (next: T) => void] {
  const [sub, setSubState] = useState<T>(() => parseSubTabFromHash(defaultSub, validSubs))

  useEffect(() => {
    const sync = () => {
      const idx = window.location.hash.indexOf('?')
      if (idx >= 0) {
        const params = new URLSearchParams(window.location.hash.slice(idx + 1))
        const next = params.get('sub')
        if (next && (validSubs as readonly string[]).includes(next)) {
          setSubState(next as T)
        }
      }
    }
    const onCustom = (ev: Event) => {
      const next = (ev as CustomEvent<{ subTab?: string }>).detail?.subTab
      if (next && (validSubs as readonly string[]).includes(next)) {
        setSubState(next as T)
      }
    }
    window.addEventListener('hashchange', sync)
    window.addEventListener('popstate', sync)
    window.addEventListener('panel:switch-tab', onCustom)
    return () => {
      window.removeEventListener('hashchange', sync)
      window.removeEventListener('popstate', sync)
      window.removeEventListener('panel:switch-tab', onCustom)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const setSub = (next: T) => {
    setSubState(next)
    if (typeof window !== 'undefined') {
      const [base, qs = ''] = window.location.hash.split('?')
      const params = new URLSearchParams(qs)
      params.set('sub', next)
      const nextHash = `${base || '#/'}?${params.toString()}`
      if (window.location.hash !== nextHash) {
        window.history.replaceState(null, '', nextHash)
      }
    }
  }

  return [sub, setSub]
}

export interface SiteWizardPayload {
  name?: string
  port?: number
}

export function navigateTo(
  navKey: string,
  tab?: string,
  extra?: { filesPath?: string; openDockerRegistries?: boolean; openSiteWizard?: boolean | SiteWizardPayload },
) {
  const norm = normalizeRoute(navKey, tab)
  if (extra?.filesPath) {
    sessionStorage.setItem('panel:files-jump-path', extra.filesPath)
  }
  if (extra?.openDockerRegistries) {
    sessionStorage.setItem('panel:open-docker-registries', '1')
    if (typeof window !== 'undefined') {
      window.dispatchEvent(new CustomEvent('panel:open-docker-registries'))
    }
  }
  if (extra?.openSiteWizard) {
    const payload = typeof extra.openSiteWizard === 'object' ? extra.openSiteWizard : {}
    sessionStorage.setItem('panel:open-site-wizard', JSON.stringify(payload))
    if (typeof window !== 'undefined') {
      window.dispatchEvent(new CustomEvent('panel:open-site-wizard', { detail: payload }))
    }
  }
  const params = new URLSearchParams()
  if (norm.tab) params.set('tab', norm.tab)
  if (norm.subTab) params.set('sub', norm.subTab)
  const qs = params.toString()
  const hash = qs ? `#/${norm.navKey}?${qs}` : `#/${norm.navKey}`
  if (typeof window !== 'undefined') {
    window.history.pushState(null, '', hash)
    window.dispatchEvent(new HashChangeEvent('hashchange'))
    if (norm.tab || norm.subTab) {
      setTimeout(() => {
        if (typeof window === 'undefined') return
        window.dispatchEvent(
          new CustomEvent('panel:switch-tab', { detail: { navKey: norm.navKey, tab: norm.tab, subTab: norm.subTab } }),
        )
      }, 20)
    }
  }
}
