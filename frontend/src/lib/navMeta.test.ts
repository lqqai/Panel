import { describe, expect, it } from 'vitest'
import { NAV_GROUPS, NAV_META, NAV_META_MAP } from './navMeta'

describe('navMeta single source of truth', () => {
  it('groups all nav items into at most 6 groups with concise bilingual labels', () => {
    expect(NAV_GROUPS.length).toBeLessThanOrEqual(6)
    const groupKeys = new Set(NAV_GROUPS.map((g) => g.key))
    for (const item of NAV_META) {
      expect(groupKeys.has(item.groupKey)).toBe(true)
      expect(item.labelZh.length).toBeGreaterThan(0)
      expect(item.labelZh.length).toBeLessThanOrEqual(3)
      expect(item.labelEn.length).toBeGreaterThan(0)
      expect(item.module.length).toBeGreaterThan(0)
    }
    expect(NAV_META_MAP.audits.labelEn).toBe('Audits')
    expect(NAV_META_MAP.processes.labelEn).toBe('Processes')
  })
})
