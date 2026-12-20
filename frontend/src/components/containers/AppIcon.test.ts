import { describe, expect, it } from 'vitest'
import { BUNDLED_APP_ICONS, resolveAppIconSrc } from './AppIcon'

describe('AppIcon resolution', () => {
  it('bundles all 32 official SVG icons', () => {
    expect(BUNDLED_APP_ICONS.size).toBe(32)
    for (const slug of BUNDLED_APP_ICONS) {
      expect(resolveAppIconSrc(slug, '📦')).toBe(`/app-icons/${slug}.svg`)
    }
  })

  it('prefers explicit local /app-icons/ paths and rejects arbitrary external URLs', () => {
    expect(resolveAppIconSrc('custom', '/app-icons/nginx.svg')).toBe('/app-icons/nginx.svg')
    expect(resolveAppIconSrc('unknown', 'https://evil.example/x.svg')).toBeNull()
    expect(resolveAppIconSrc('unknown', '📦')).toBeNull()
  })
})
