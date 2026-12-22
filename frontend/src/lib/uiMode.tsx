import React, { createContext, useCallback, useContext, useMemo, useState } from 'react'
import { NAV_META } from './navMeta'

export type UiMode = 'simple' | 'geek'

export interface NavPrefs {
  order: string[]
  hidden: string[]
}

export const UI_MODE_STORAGE_KEY = 'panel-ui-mode'
export const NAV_PREFS_KEY_PREFIX = 'panel-nav-prefs-'

export const SIMPLE_DEFAULT_NAVS: string[] = [
  'dashboard',
  'websites',
  'containers',
  'databases',
  'tools',
  'files',
  'backups',
  'settings',
]

export const LOCKED_NAVS = new Set<string>(['dashboard', 'settings'])

const ALL_NAV_KEYS = NAV_META.map((m) => m.key)

function storageKeyForMode(mode: UiMode): string {
  return `${NAV_PREFS_KEY_PREFIX}${mode}-v1`
}

export function loadUiMode(): UiMode {
  try {
    const raw = localStorage.getItem(UI_MODE_STORAGE_KEY)
    if (raw === 'geek' || raw === 'simple') return raw
  } catch {
    // ignore storage errors
  }
  return 'simple'
}

export function saveUiMode(mode: UiMode) {
  try {
    localStorage.setItem(UI_MODE_STORAGE_KEY, mode)
  } catch {
    // ignore storage errors
  }
}

export function defaultNavPrefs(mode: UiMode, allKeys: string[] = ALL_NAV_KEYS): NavPrefs {
  const known = new Set(allKeys)
  if (mode === 'simple') {
    const head = SIMPLE_DEFAULT_NAVS.filter((k) => known.has(k))
    const headSet = new Set(head)
    const rest = allKeys.filter((k) => !headSet.has(k))
    return {
      order: [...head, ...rest],
      hidden: rest.filter((k) => !LOCKED_NAVS.has(k)),
    }
  }
  return {
    order: [...allKeys],
    hidden: [],
  }
}

export function normalizeNavPrefs(raw: Partial<NavPrefs> | null | undefined, mode: UiMode, allKeys: string[] = ALL_NAV_KEYS): NavPrefs {
  const fallback = defaultNavPrefs(mode, allKeys)
  if (!raw || typeof raw !== 'object') return fallback
  const known = new Set(allKeys)
  const seen = new Set<string>()
  const order: string[] = []
  if (Array.isArray(raw.order)) {
    for (const k of raw.order) {
      if (typeof k === 'string' && known.has(k) && !seen.has(k)) {
        seen.add(k)
        order.push(k)
      }
    }
  }
  for (const k of allKeys) {
    if (!seen.has(k)) {
      seen.add(k)
      order.push(k)
    }
  }
  const hiddenSet = new Set<string>()
  if (Array.isArray(raw.hidden)) {
    for (const k of raw.hidden) {
      if (typeof k === 'string' && known.has(k) && !LOCKED_NAVS.has(k)) {
        hiddenSet.add(k)
      }
    }
  }
  return { order, hidden: Array.from(hiddenSet) }
}

export function loadNavPrefs(mode: UiMode, allKeys: string[] = ALL_NAV_KEYS): NavPrefs {
  try {
    const raw = localStorage.getItem(storageKeyForMode(mode))
    if (raw) {
      return normalizeNavPrefs(JSON.parse(raw) as Partial<NavPrefs>, mode, allKeys)
    }
  } catch {
    // ignore storage errors
  }
  return defaultNavPrefs(mode, allKeys)
}

export function saveNavPrefs(mode: UiMode, prefs: NavPrefs) {
  try {
    const cleaned: NavPrefs = {
      order: prefs.order,
      hidden: prefs.hidden.filter((k) => !LOCKED_NAVS.has(k)),
    }
    localStorage.setItem(storageKeyForMode(mode), JSON.stringify(cleaned))
  } catch {
    // ignore storage errors
  }
}

export function applyNavPrefs<T extends { key: string }>(items: T[], prefs: NavPrefs): T[] {
  const hiddenSet = new Set(prefs.hidden.filter((k) => !LOCKED_NAVS.has(k)))
  const idxMap = new Map<string, number>()
  prefs.order.forEach((k, i) => idxMap.set(k, i))
  return items
    .filter((it) => !hiddenSet.has(it.key))
    .slice()
    .sort((a, b) => {
      const ia = idxMap.has(a.key) ? (idxMap.get(a.key) as number) : Number.MAX_SAFE_INTEGER
      const ib = idxMap.has(b.key) ? (idxMap.get(b.key) as number) : Number.MAX_SAFE_INTEGER
      return ia - ib
    })
}

export function moveNavOrder(order: string[], key: string, delta: -1 | 1): string[] {
  const idx = order.indexOf(key)
  if (idx < 0) return order
  const target = idx + delta
  if (target < 0 || target >= order.length) return order
  const next = [...order]
  const tmp = next[idx]
  next[idx] = next[target]
  next[target] = tmp
  return next
}

export function reorderNavOrder(order: string[], fromKey: string, toKey: string): string[] {
  if (fromKey === toKey) return order
  const fromIdx = order.indexOf(fromKey)
  const toIdx = order.indexOf(toKey)
  if (fromIdx < 0 || toIdx < 0) return order
  const next = [...order]
  const [moved] = next.splice(fromIdx, 1)
  next.splice(toIdx, 0, moved)
  return next
}

export function toggleNavHidden(hidden: string[], key: string): string[] {
  if (LOCKED_NAVS.has(key)) return hidden
  const set = new Set(hidden)
  if (set.has(key)) set.delete(key)
  else set.add(key)
  return Array.from(set)
}

interface UiModeCtxValue {
  mode: UiMode
  isSimple: boolean
  isGeek: boolean
  setMode: (mode: UiMode) => void
  toggleMode: () => void
  navPrefs: NavPrefs
  setNavPrefs: (next: NavPrefs) => void
  resetNavPrefs: () => void
}

const DEFAULT_CTX: UiModeCtxValue = {
  mode: 'simple',
  isSimple: true,
  isGeek: false,
  setMode: () => {},
  toggleMode: () => {},
  navPrefs: defaultNavPrefs('simple'),
  setNavPrefs: () => {},
  resetNavPrefs: () => {},
}

const UiModeContext = createContext<UiModeCtxValue>(DEFAULT_CTX)

export function UiModeProvider({ children }: { children: React.ReactNode }) {
  const [mode, setModeState] = useState<UiMode>(() => loadUiMode())
  const [prefsByMode, setPrefsByMode] = useState<Record<UiMode, NavPrefs>>(() => ({
    simple: loadNavPrefs('simple'),
    geek: loadNavPrefs('geek'),
  }))

  const setMode = useCallback((next: UiMode) => {
    setModeState(next)
    saveUiMode(next)
  }, [])

  const toggleMode = useCallback(() => {
    setModeState((prev) => {
      const next: UiMode = prev === 'simple' ? 'geek' : 'simple'
      saveUiMode(next)
      return next
    })
  }, [])

  const setNavPrefs = useCallback(
    (next: NavPrefs) => {
      const normalized = normalizeNavPrefs(next, mode)
      saveNavPrefs(mode, normalized)
      setPrefsByMode((prev) => ({ ...prev, [mode]: normalized }))
    },
    [mode],
  )

  const resetNavPrefs = useCallback(() => {
    const fresh = defaultNavPrefs(mode)
    saveNavPrefs(mode, fresh)
    setPrefsByMode((prev) => ({ ...prev, [mode]: fresh }))
  }, [mode])

  const value = useMemo<UiModeCtxValue>(
    () => ({
      mode,
      isSimple: mode === 'simple',
      isGeek: mode === 'geek',
      setMode,
      toggleMode,
      navPrefs: prefsByMode[mode],
      setNavPrefs,
      resetNavPrefs,
    }),
    [mode, prefsByMode, setMode, toggleMode, setNavPrefs, resetNavPrefs],
  )

  return <UiModeContext.Provider value={value}>{children}</UiModeContext.Provider>
}

export function useUiMode(): UiModeCtxValue {
  return useContext(UiModeContext)
}
