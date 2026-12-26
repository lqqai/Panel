export interface ServerProfile {
  id: string
  name: string
  url: string // empty string = current origin
  entranceCode?: string
  token?: string
}

const PROFILES_KEY = 'panel_master_profiles_v1'
const ACTIVE_SERVER_KEY = 'panel_active_master_url'
const MOBILE_LOCK_KEY = 'panel_mobile_app_lock'

export function isNativeAppHost(): boolean {
  if (typeof window === 'undefined') return false
  const proto = (window.location.protocol || '').toLowerCase()
  const w = window as unknown as { Capacitor?: { isNativePlatform?: () => boolean } }
  return proto === 'capacitor:' || proto === 'ionic:' || Boolean(w.Capacitor?.isNativePlatform?.())
}

export function listServerProfiles(): ServerProfile[] {
  try {
    const raw = localStorage.getItem(PROFILES_KEY)
    const parsed = raw ? (JSON.parse(raw) as ServerProfile[]) : []
    return Array.isArray(parsed) ? parsed : []
  } catch {
    return []
  }
}

export function saveServerProfiles(list: ServerProfile[]) {
  try {
    localStorage.setItem(PROFILES_KEY, JSON.stringify(list))
  } catch {
    // ignore storage errors
  }
}

export function getActiveServerBase(): string {
  try {
    return (localStorage.getItem(ACTIVE_SERVER_KEY) || '').replace(/\/+$/, '')
  } catch {
    return ''
  }
}

export function setActiveServerBase(url: string) {
  const clean = (url || '').trim().replace(/\/+$/, '')
  try {
    if (!clean) localStorage.removeItem(ACTIVE_SERVER_KEY)
    else localStorage.setItem(ACTIVE_SERVER_KEY, clean)
  } catch {
    // ignore
  }
}

export function getActiveProfile(): ServerProfile | null {
  const base = getActiveServerBase()
  if (!base) return null
  return listServerProfiles().find((p) => p.url === base) || { id: 'custom', name: base, url: base }
}

export function setActiveProfileToken(token: string) {
  const base = getActiveServerBase()
  if (!base) return
  const list = listServerProfiles()
  let found = false
  const next = list.map((p) => {
    if (p.url === base) {
      found = true
      return { ...p, token }
    }
    return p
  })
  if (!found) {
    next.push({ id: `srv_${Date.now()}`, name: base, url: base, token })
  }
  saveServerProfiles(next)
}

export function clearActiveProfileToken() {
  const base = getActiveServerBase()
  if (!base) return
  saveServerProfiles(listServerProfiles().map((p) => (p.url === base ? { ...p, token: '' } : p)))
}

export function addServerProfile(name: string, url: string, entranceCode?: string): ServerProfile[] {
  const cleanUrl = url.trim().replace(/\/+$/, '')
  if (!cleanUrl) return listServerProfiles()
  const existing = listServerProfiles().find((p) => p.url === cleanUrl)
  const list = listServerProfiles().filter((p) => p.url !== cleanUrl)
  const next: ServerProfile[] = [
    ...list,
    {
      id: existing?.id || `srv_${Date.now()}`,
      name: name.trim() || cleanUrl,
      url: cleanUrl,
      entranceCode: entranceCode !== undefined ? entranceCode.trim() : existing?.entranceCode,
      token: existing?.token,
    },
  ]
  saveServerProfiles(next)
  return next
}

export function removeServerProfile(id: string): ServerProfile[] {
  const cur = getActiveServerBase()
  const list = listServerProfiles()
  const removed = list.find((p) => p.id === id)
  const next = list.filter((p) => p.id !== id)
  saveServerProfiles(next)
  if (removed && removed.url === cur) {
    setActiveServerBase('')
  }
  return next
}

export function isMobileAppLockEnabled(): boolean {
  try {
    return localStorage.getItem(MOBILE_LOCK_KEY) === '1'
  } catch {
    return false
  }
}

export function setMobileAppLockEnabled(enabled: boolean) {
  try {
    if (enabled) localStorage.setItem(MOBILE_LOCK_KEY, '1')
    else localStorage.removeItem(MOBILE_LOCK_KEY)
  } catch {
    // ignore
  }
}
