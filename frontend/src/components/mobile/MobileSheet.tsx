import React from 'react'
import { X } from 'lucide-react'
import { useI18n } from '../../lib/i18n'

export function MobileSheet({
  open,
  title,
  subtitle,
  onClose,
  children,
}: {
  open: boolean
  title: string
  subtitle?: string
  onClose: () => void
  children: React.ReactNode
}) {
  const { t } = useI18n()
  if (!open) return null
  return (
    <div
      className="fixed inset-0 z-[70] flex items-end bg-black/45 backdrop-blur-[2px]"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose()
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label={title}
        className="w-full max-h-[85dvh] flex flex-col rounded-t-3xl bg-[var(--bg-elevated)] border-t border-[var(--border-strong)] shadow-2xl pb-safe overflow-hidden"
      >
        <div className="flex justify-center pt-2.5 pb-1 shrink-0">
          <span className="w-9 h-1 rounded-full bg-[var(--border-strong)]" />
        </div>
        <div className="px-5 py-3 border-b border-[var(--border)] flex items-center justify-between gap-3 shrink-0">
          <div className="min-w-0">
            <div className="text-[16px] font-semibold tracking-tight truncate">{title}</div>
            {subtitle && <div className="text-[12px] text-[var(--text-subtle)] truncate mt-0.5 mono">{subtitle}</div>}
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label={t('关闭', 'Close')}
            className="w-10 h-10 rounded-full bg-[var(--surface-2)] flex items-center justify-center text-[var(--text-muted)] shrink-0 cursor-pointer active:scale-95 transition-transform"
          >
            <X className="w-4 h-4" />
          </button>
        </div>
        <div className="flex-1 min-h-0 overflow-y-auto px-4 py-3">{children}</div>
      </div>
    </div>
  )
}

export function MobileSheetAction({
  icon,
  label,
  description,
  danger,
  disabled,
  onClick,
}: {
  icon: React.ReactNode
  label: string
  description?: string
  danger?: boolean
  disabled?: boolean
  onClick: () => void
}) {
  return (
    <button
      type="button"
      disabled={disabled}
      onClick={onClick}
      className={`w-full min-h-[50px] px-3.5 py-2.5 rounded-xl flex items-center gap-3.5 text-left transition-colors cursor-pointer disabled:opacity-40 ${
        danger
          ? 'text-red-600 dark:text-red-400 active:bg-red-500/10'
          : 'text-[var(--text)] active:bg-[var(--surface-hover)]'
      }`}
    >
      <span className={`w-8 h-8 rounded-lg flex items-center justify-center shrink-0 ${danger ? 'bg-red-500/10' : 'bg-[var(--surface-2)] text-[var(--text-muted)]'}`}>
        {icon}
      </span>
      <span className="flex-1 min-w-0">
        <span className="block text-[15px] font-medium leading-tight truncate">{label}</span>
        {description && <span className="block text-[12px] text-[var(--text-subtle)] truncate mt-0.5">{description}</span>}
      </span>
    </button>
  )
}
