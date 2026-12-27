export type AccentPreset = 'mono' | 'blue' | 'indigo' | 'emerald' | 'amber' | 'rose' | 'custom'

export interface AccentPresetOption {
  key: Exclude<AccentPreset, 'custom'>
  labelZh: string
  labelEn: string
  swatchLight: string
  swatchDark: string
}

export const ACCENT_PRESETS: AccentPresetOption[] = [
  { key: 'mono', labelZh: '经典黑白', labelEn: 'Mono', swatchLight: '#0b0b0c', swatchDark: '#f4f4f5' },
  { key: 'blue', labelZh: '钴蓝', labelEn: 'Cobalt', swatchLight: '#2563eb', swatchDark: '#3b82f6' },
  { key: 'indigo', labelZh: '靛紫', labelEn: 'Indigo', swatchLight: '#4f46e5', swatchDark: '#6366f1' },
  { key: 'emerald', labelZh: '翡翠', labelEn: 'Emerald', swatchLight: '#047857', swatchDark: '#10b981' },
  { key: 'amber', labelZh: '琥珀', labelEn: 'Amber', swatchLight: '#b45309', swatchDark: '#f59e0b' },
  { key: 'rose', labelZh: '玫红', labelEn: 'Rose', swatchLight: '#e11d48', swatchDark: '#f43f5e' },
]

export const ACCENT_STORAGE_KEY = 'panel-accent'
export const CUSTOM_ACCENT_STORAGE_KEY = 'panel-accent-custom'
export const DEFAULT_CUSTOM_ACCENT = '#2563eb'

const VALID_PRESETS = new Set<AccentPreset>(['mono', 'blue', 'indigo', 'emerald', 'amber', 'rose', 'custom'])

const MANAGED_VARS = [
  '--accent',
  '--accent-bg',
  '--accent-fg',
  '--accent-foreground',
  '--accent-soft',
  '--accent-soft-fg',
  '--accent-border',
  '--segment',
  '--segment-foreground',
  '--focus',
  '--link',
  '--chart-1',
  '--chart-3',
] as const

export function isValidHex(hex: string): boolean {
  return /^#[0-9a-fA-F]{6}$/.test((hex || '').trim())
}

export function loadAccentTheme(): AccentPreset {
  if (typeof window === 'undefined') return 'mono'
  try {
    const raw = (localStorage.getItem(ACCENT_STORAGE_KEY) || '').trim() as AccentPreset
    return VALID_PRESETS.has(raw) ? raw : 'mono'
  } catch {
    return 'mono'
  }
}

export function loadCustomAccentHex(): string {
  if (typeof window === 'undefined') return DEFAULT_CUSTOM_ACCENT
  try {
    const raw = (localStorage.getItem(CUSTOM_ACCENT_STORAGE_KEY) || '').trim()
    return isValidHex(raw) ? raw.toLowerCase() : DEFAULT_CUSTOM_ACCENT
  } catch {
    return DEFAULT_CUSTOM_ACCENT
  }
}

export function saveAccentTheme(preset: AccentPreset, customHex?: string): void {
  if (typeof window === 'undefined') return
  try {
    localStorage.setItem(ACCENT_STORAGE_KEY, preset)
    if (customHex && isValidHex(customHex)) {
      localStorage.setItem(CUSTOM_ACCENT_STORAGE_KEY, customHex.trim().toLowerCase())
    }
  } catch {
    // ignore storage errors
  }
}

function hexToRgb(hex: string): [number, number, number] {
  const clean = hex.trim().slice(1)
  return [
    parseInt(clean.slice(0, 2), 16),
    parseInt(clean.slice(2, 4), 16),
    parseInt(clean.slice(4, 6), 16),
  ]
}

export function contrastForegroundForHex(hex: string): '#0c0c0d' | '#ffffff' {
  const [r, g, b] = hexToRgb(hex)
  return (0.299 * r + 0.587 * g + 0.114 * b) / 255 > 0.62 ? '#0c0c0d' : '#ffffff'
}

export function applyAccentTheme(preset: AccentPreset, customHex?: string): void {
  if (typeof document === 'undefined') return
  const html = document.documentElement
  html.setAttribute('data-accent', preset)

  const hex = (customHex || loadCustomAccentHex()).trim().toLowerCase()
  if (preset === 'custom' && isValidHex(hex)) {
    const [r, g, b] = hexToRgb(hex)
    const fg = contrastForegroundForHex(hex)
    const soft = `rgba(${r}, ${g}, ${b}, 0.14)`
    const border = `rgba(${r}, ${g}, ${b}, 0.28)`
    const values: Record<(typeof MANAGED_VARS)[number], string> = {
      '--accent': hex,
      '--accent-bg': hex,
      '--accent-fg': fg,
      '--accent-foreground': fg,
      '--accent-soft': soft,
      '--accent-soft-fg': hex,
      '--accent-border': border,
      '--segment': hex,
      '--segment-foreground': fg,
      '--focus': hex,
      '--link': hex,
      '--chart-1': hex,
      '--chart-3': hex,
    }
    for (const k of MANAGED_VARS) {
      html.style.setProperty(k, values[k])
    }
    return
  }

  for (const k of MANAGED_VARS) {
    html.style.removeProperty(k)
  }
}
