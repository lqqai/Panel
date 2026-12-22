import { beforeEach, describe, expect, it } from 'vitest'
import {
  LOCKED_NAVS,
  SIMPLE_DEFAULT_NAVS,
  applyNavPrefs,
  defaultNavPrefs,
  loadNavPrefs,
  moveNavOrder,
  reorderNavOrder,
  saveNavPrefs,
  toggleNavHidden,
} from './uiMode'

describe('uiMode and customizable nav prefs', () => {
  const allKeys = ['dashboard', 'nodes', 'containers', 'websites', 'databases', 'network', 'files', 'ssh', 'hostsys', 'monitors', 'settings']

  beforeEach(() => {
    localStorage.clear()
  })

  it('defaults simple mode to 7 beginner-friendly menus and geek mode to all 11', () => {
    const simple = defaultNavPrefs('simple', allKeys)
    expect(SIMPLE_DEFAULT_NAVS.length).toBe(7)
    expect(simple.order.slice(0, SIMPLE_DEFAULT_NAVS.length)).toEqual(SIMPLE_DEFAULT_NAVS)
    expect(simple.hidden).toEqual(['nodes', 'ssh', 'hostsys', 'monitors'])
    for (const locked of LOCKED_NAVS) {
      expect(simple.hidden).not.toContain(locked)
    }

    const geek = defaultNavPrefs('geek', allKeys)
    expect(geek.order).toEqual(allKeys)
    expect(geek.hidden).toEqual([])
  })

  it('reorders, moves, toggles visibility, and protects locked nav items', () => {
    const items = allKeys.map((k) => ({ key: k }))
    const moved = moveNavOrder(['dashboard', 'websites', 'containers', 'settings'], 'containers', -1)
    expect(moved).toEqual(['dashboard', 'containers', 'websites', 'settings'])

    const dragged = reorderNavOrder(moved, 'websites', 'dashboard')
    expect(dragged).toEqual(['websites', 'dashboard', 'containers', 'settings'])

    const h1 = toggleNavHidden([], 'dashboard')
    expect(h1).toEqual([])
    const h2 = toggleNavHidden(h1, 'websites')
    expect(h2).toEqual(['websites'])
    const h3 = toggleNavHidden(h2, 'websites')
    expect(h3).toEqual([])

    const prefs = { order: ['websites', 'dashboard', 'containers'], hidden: ['nodes', 'settings'] }
    const out = applyNavPrefs(items, prefs).map((x) => x.key)
    expect(out[0]).toBe('websites')
    expect(out[1]).toBe('dashboard')
    expect(out[2]).toBe('containers')
    expect(out).not.toContain('nodes')
    expect(out).toContain('settings')
  })

  it('persists prefs per mode safely in localStorage', () => {
    saveNavPrefs('simple', { order: ['dashboard', 'websites'], hidden: ['nodes', 'dashboard'] })
    const loaded = loadNavPrefs('simple', allKeys)
    expect(loaded.order[0]).toBe('dashboard')
    expect(loaded.order[1]).toBe('websites')
    expect(loaded.order.length).toBe(allKeys.length)
    expect(loaded.hidden).toEqual(['nodes'])
  })
})
