// @vitest-environment jsdom
import { beforeEach, describe, expect, it } from 'vitest'
import {
  ACCENT_STORAGE_KEY,
  CUSTOM_ACCENT_STORAGE_KEY,
  DEFAULT_CUSTOM_ACCENT,
  applyAccentTheme,
  contrastForegroundForHex,
  isValidHex,
  loadAccentTheme,
  loadCustomAccentHex,
  saveAccentTheme,
} from './accentTheme'

describe('accentTheme', () => {
  beforeEach(() => {
    localStorage.clear()
    document.documentElement.removeAttribute('data-accent')
    document.documentElement.removeAttribute('style')
  })

  it('defaults to mono and validates hex values', () => {
    expect(loadAccentTheme()).toBe('mono')
    expect(loadCustomAccentHex()).toBe(DEFAULT_CUSTOM_ACCENT)
    expect(isValidHex('#2563eb')).toBe(true)
    expect(isValidHex('#ABC123')).toBe(true)
    expect(isValidHex('#fff')).toBe(false)
    expect(isValidHex('blue')).toBe(false)
  })

  it('persists preset and custom hex', () => {
    saveAccentTheme('emerald')
    expect(loadAccentTheme()).toBe('emerald')
    expect(localStorage.getItem(ACCENT_STORAGE_KEY)).toBe('emerald')

    saveAccentTheme('custom', '#0EA5E9')
    expect(loadAccentTheme()).toBe('custom')
    expect(loadCustomAccentHex()).toBe('#0ea5e9')
    expect(localStorage.getItem(CUSTOM_ACCENT_STORAGE_KEY)).toBe('#0ea5e9')
  })

  it('computes high-contrast foreground for light and dark custom hex', () => {
    expect(contrastForegroundForHex('#111827')).toBe('#ffffff')
    expect(contrastForegroundForHex('#2563eb')).toBe('#ffffff')
    expect(contrastForegroundForHex('#facc15')).toBe('#0c0c0d')
    expect(contrastForegroundForHex('#f4f4f5')).toBe('#0c0c0d')
  })

  it('applies custom inline CSS vars and clears them when switching back to mono', () => {
    applyAccentTheme('custom', '#facc15')
    const html = document.documentElement
    expect(html.getAttribute('data-accent')).toBe('custom')
    expect(html.style.getPropertyValue('--accent-bg')).toBe('#facc15')
    expect(html.style.getPropertyValue('--accent-fg')).toBe('#0c0c0d')
    expect(html.style.getPropertyValue('--accent-soft')).toBe('rgba(250, 204, 21, 0.14)')

    applyAccentTheme('mono')
    expect(html.getAttribute('data-accent')).toBe('mono')
    expect(html.style.getPropertyValue('--accent-bg')).toBe('')
    expect(html.style.getPropertyValue('--accent-fg')).toBe('')
    expect(html.style.getPropertyValue('--chart-1')).toBe('')
  })
})
