import { Check } from 'lucide-react'
import { ACCENT_PRESETS, AccentPreset } from '../../lib/accentTheme'
import { useI18n } from '../../lib/i18n'

export function AccentColorPicker({
  skin = 'white',
  accent = 'mono',
  customAccent = '#2563eb',
  onChange,
}: {
  skin?: 'white' | 'black'
  accent?: AccentPreset
  customAccent?: string
  onChange?: (preset: AccentPreset, customHex?: string) => void
}) {
  const { t } = useI18n()

  return (
    <div className="flex flex-wrap items-center gap-1.5" role="radiogroup" aria-label={t('主题色', 'Accent Color')}>
      {ACCENT_PRESETS.map((opt) => {
        const active = accent === opt.key
        const swatch = skin === 'black' ? opt.swatchDark : opt.swatchLight
        return (
          <button
            key={opt.key}
            type="button"
            role="radio"
            aria-checked={active}
            onClick={() => onChange?.(opt.key)}
            className={`h-7 px-2.5 rounded-full border text-[11.5px] inline-flex items-center gap-1.5 cursor-pointer transition-colors ${
              active
                ? 'border-[var(--accent-bg)] bg-[var(--accent-soft)] text-[var(--accent-soft-fg)] font-medium'
                : 'border-[var(--border)] bg-[var(--bg-elevated)] text-[var(--text-muted)] hover:text-[var(--text)] hover:border-[var(--border-strong)]'
            }`}
          >
            <span
              className="w-3 h-3 rounded-full shrink-0 border border-black/15 dark:border-white/20 inline-flex items-center justify-center"
              style={{ backgroundColor: swatch }}
            >
              {active && (
                <Check
                  className="w-2 h-2 stroke-[3]"
                  style={{ color: skin === 'black' && opt.key === 'mono' ? '#0c0c0d' : '#ffffff' }}
                />
              )}
            </span>
            <span>{t(opt.labelZh, opt.labelEn)}</span>
          </button>
        )
      })}
      <label
        className={`relative h-7 px-2.5 rounded-full border text-[11.5px] inline-flex items-center gap-1.5 cursor-pointer transition-colors ${
          accent === 'custom'
            ? 'border-[var(--accent-bg)] bg-[var(--accent-soft)] text-[var(--accent-soft-fg)] font-medium'
            : 'border-[var(--border)] bg-[var(--bg-elevated)] text-[var(--text-muted)] hover:text-[var(--text)] hover:border-[var(--border-strong)]'
        }`}
      >
        <span
          className="w-3 h-3 rounded-full shrink-0 border border-black/15 dark:border-white/20"
          style={{
            background:
              accent === 'custom'
                ? customAccent
                : 'conic-gradient(from 0deg, #ef4444, #f59e0b, #10b981, #3b82f6, #8b5cf6, #ef4444)',
          }}
        />
        <span>{t('自定义', 'Custom')}</span>
        <input
          type="color"
          aria-label={t('自定义主题色', 'Custom accent color')}
          value={customAccent}
          onChange={(e) => onChange?.('custom', e.target.value)}
          className="absolute inset-0 opacity-0 w-full h-full cursor-pointer"
        />
      </label>
    </div>
  )
}
