export interface ServerProfile {
  id: string
  name: string
  url: string // empty string = current origin
}

const PROFILES_KEY = 'panel_master_profiles_v1'
const ACTIVE_SERVER_KEY = 'panel_active_master_url'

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

export function addServerProfile(name: string, url: string): ServerProfile[] {
  const cleanUrl = url.trim().replace(/\/+$/, '')
  if (!cleanUrl) return listServerProfiles()
  const list = listServerProfiles().filter((p) => p.url !== cleanUrl)
  const next: ServerProfile[] = [
    ...list,
    { id: `srv_${Date.now()}`, name: name.trim() || cleanUrl, url: cleanUrl },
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
