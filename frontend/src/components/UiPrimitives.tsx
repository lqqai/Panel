import React, { useCallback, useEffect, useRef, useState } from 'react'
import {
  Button,
  Card,
  Checkbox,
  Chip,
  Label,
  ListBox,
  Modal as HeroModal,
  ProgressBar,
  Select,
  Skeleton,
  Spinner,
  Switch,
  Tabs,
} from '@heroui/react'
import { X } from 'lucide-react'
import { useI18n } from '../lib/i18n'
import { PanelLogo } from './PanelLogo'

export function StatusDot({ ok, warn }: { ok?: boolean; warn?: boolean }) {
  return (
    <span
      className={`inline-block w-2 h-2 rounded-full shrink-0 ${
        warn ? 'bg-amber-500' : ok ? 'bg-emerald-500' : 'bg-[var(--text-subtle)]'
      }`}
    />
  )
}

export function StatusChip({ status }: { status: string }) {
  const s = status.toLowerCase()
  const isRunning = s === 'running'
  const isOk = s === 'done' || s === 'online' || s === 'active' || s === 'success' || s === 'ok'
  const isFail = s === 'failed' || s === 'offline' || s === 'error'
  const isWarn = s === 'cancelled' || s === 'partial' || s === 'degraded'
  const color = isFail ? 'danger' : isOk ? 'success' : isWarn ? 'warning' : 'default'
  return (
    <Chip size="sm" variant="soft" color={color} className="mono gap-1.5 px-2">
      {isRunning ? <Spinner size="sm" color="current" /> : <StatusDot ok={isOk} warn={isFail || isWarn} />}
      <span>{status}</span>
    </Chip>
  )
}

export function AutoScrollPre({
  text,
  className = 'max-h-44',
}: {
  text: string
  className?: string
}) {
  const ref = useRef<HTMLPreElement>(null)
  useEffect(() => {
    const el = ref.current
    if (el) {
      el.scrollTop = el.scrollHeight
    }
  }, [text])
  return (
    <pre
      ref={ref}
      className={`term-log-box p-2.5 overflow-auto whitespace-pre-wrap break-words ${className}`}
    >
      {text}
    </pre>
  )
}

export function PageShell({
  children,
  className = '',
}: {
  children: React.ReactNode
  className?: string
}) {
  return <div className={`md:h-full flex flex-col gap-4 min-h-0 ${className}`}>{children}</div>
}

export function PageToolbar({
  children,
  className = '',
}: {
  children: React.ReactNode
  className?: string
}) {
  return <div className={`shrink-0 flex flex-wrap items-center justify-between gap-3 ${className}`}>{children}</div>
}

export function HeroTabs({
  value,
  onChange,
  items,
  variant = 'primary',
  fullWidth = false,
  className = '',
}: {
  value: string
  onChange: (key: string) => void
  items: { key: string; label: React.ReactNode }[]
  variant?: 'primary' | 'secondary'
  fullWidth?: boolean
  className?: string
}) {
  const isSecondary = variant === 'secondary'
  return (
    <Tabs
      selectedKey={value}
      onSelectionChange={(k) => {
        if (k != null) onChange(String(k))
      }}
      className={`${fullWidth ? 'flex w-full' : 'inline-flex'} max-w-full overflow-x-auto no-scrollbar align-middle ${className}`}
    >
      <Tabs.List
        className={`${fullWidth ? 'flex w-full' : 'inline-flex w-max'} items-center flex-nowrap border border-[var(--border)] ${
          isSecondary ? 'bg-[var(--bg-elevated)] p-0.5 rounded-xl gap-0.5' : 'bg-[var(--surface-2)] p-1 rounded-2xl gap-1'
        }`}
      >
        {items.map((it) => {
          const selected = it.key === value
          return (
            <Tabs.Tab
              key={it.key}
              id={it.key}
              className={`${fullWidth ? 'flex-1 justify-center' : 'w-auto shrink-0 justify-center'} ${
                isSecondary ? 'h-7 px-3 text-[12px] rounded-lg' : 'h-8 px-3.5 text-[13px] rounded-xl'
              } relative font-medium whitespace-nowrap cursor-pointer inline-flex items-center gap-1.5 transition-colors select-none outline-none ${
                selected
                  ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] shadow-xs'
                  : 'bg-transparent text-[var(--text-muted)] hover:text-[var(--text)] hover:bg-[var(--surface-hover)]/80'
              }`}
            >
              {it.label}
            </Tabs.Tab>
          )
        })}
      </Tabs.List>
    </Tabs>
  )
}

export function ViewportCard({
  header,
  footer,
  children,
  className = '',
  bodyClassName = '',
}: {
  header?: React.ReactNode
  footer?: React.ReactNode
  children: React.ReactNode
  className?: string
  bodyClassName?: string
}) {
  return (
    <Card
      className={`flex-1 min-h-0 flex flex-col bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl overflow-hidden shadow-xs p-0 gap-0 ${className}`}
    >
      {header && (
        <div className="shrink-0 px-4 sm:px-5 py-3 border-b border-[var(--border)] bg-[var(--surface-2)]/60 flex flex-wrap items-center justify-between gap-2.5">
          {header}
        </div>
      )}
      <div className={`flex-1 min-h-0 overflow-auto ${bodyClassName}`}>{children}</div>
      {footer && (
        <div className="shrink-0 px-4 sm:px-5 py-3 border-t border-[var(--border)] bg-[var(--surface-2)]/40">
          {footer}
        </div>
      )}
    </Card>
  )
}

export function HeroSelect({
  value,
  onChange,
  options,
  placeholder,
  ariaLabel,
  className = '',
  size = 'md',
}: {
  value: string
  onChange: (val: string) => void
  options: { value: string; label: string }[]
  placeholder?: string
  ariaLabel?: string
  className?: string
  size?: 'sm' | 'md'
}) {
  const textCls = size === 'sm' ? 'text-[12px]' : 'text-[13px]'
  const triggerCls = size === 'sm' ? 'h-8 min-h-8 py-0 ps-3 pe-8' : 'h-9 min-h-9 py-0 ps-3.5 pe-8'
  const itemHeightCls = size === 'sm' ? 'min-h-8' : 'min-h-9'
  return (
    <Select
      aria-label={ariaLabel || placeholder || 'Select option'}
      placeholder={placeholder}
      selectedKey={value}
      onSelectionChange={(k) => {
        if (k != null) onChange(String(k))
      }}
      className={`min-w-0 ${className}`}
    >
      <Select.Trigger
        className={`w-full ${triggerCls} ${textCls} bg-[var(--field-background)] text-[var(--field-foreground)] border border-[var(--border)] rounded-xl flex items-center gap-2 cursor-pointer shadow-none`}
      >
        <Select.Value className={`${textCls} truncate text-left flex-1 min-w-0`} />
        <Select.Indicator className="shrink-0 opacity-70" />
      </Select.Trigger>
      <Select.Popover
        placement="bottom start"
        offset={4}
        className="z-[90] min-w-[var(--trigger-width)] max-w-[calc(100vw-1rem)] bg-[var(--bg-elevated)] border border-[var(--border-strong)] rounded-xl shadow-xl p-0"
      >
        <ListBox className="max-h-64 overflow-y-auto outline-none p-1.5">
          {options.map((opt) => (
            <ListBox.Item
              key={opt.value}
              id={opt.value}
              textValue={opt.label}
              className={`text-[13px] ${itemHeightCls} ps-3 pe-8 py-1.5 rounded-lg cursor-pointer flex items-center gap-2 hover:bg-[var(--surface-hover)] focus:bg-[var(--surface-hover)] data-[focused=true]:bg-[var(--surface-hover)] outline-none`}
            >
              <span className="truncate flex-1 min-w-0">{opt.label}</span>
              <ListBox.ItemIndicator />
            </ListBox.Item>
          ))}
        </ListBox>
      </Select.Popover>
    </Select>
  )
}

export function HeroSwitch({
  checked,
  onChange,
  label,
  ariaLabel,
  isDisabled,
  className = '',
}: {
  checked: boolean
  onChange: (checked: boolean) => void
  label?: React.ReactNode
  ariaLabel?: string
  isDisabled?: boolean
  className?: string
}) {
  return (
    <Switch
      isSelected={checked}
      onChange={onChange}
      isDisabled={isDisabled}
      aria-label={ariaLabel}
      size="sm"
      className={`cursor-pointer ${className}`}
    >
      <Switch.Content className="inline-flex flex-row items-center gap-2">
        <Switch.Control className="shrink-0">
          <Switch.Thumb />
        </Switch.Control>
        {label && <Label className="text-[13px] font-medium select-none cursor-pointer">{label}</Label>}
      </Switch.Content>
    </Switch>
  )
}

export function HeroCheckbox({
  checked,
  onChange,
  label,
  className = '',
}: {
  checked: boolean
  onChange: (checked: boolean) => void
  label?: React.ReactNode
  className?: string
}) {
  return (
    <Checkbox isSelected={checked} onChange={onChange} className={`cursor-pointer ${className}`}>
      <Checkbox.Content className="inline-flex flex-row items-center gap-2">
        <Checkbox.Control className="shrink-0 border border-[var(--border-strong)] bg-[var(--bg-elevated)]">
          <Checkbox.Indicator />
        </Checkbox.Control>
        {label && <Label className="text-[13px] select-none cursor-pointer">{label}</Label>}
      </Checkbox.Content>
    </Checkbox>
  )
}

const LOADING_TITLE_WIDTHS = ['w-28', 'w-36', 'w-24', 'w-40', 'w-32', 'w-28', 'w-36', 'w-24']
const LOADING_META_WIDTHS = ['w-20', 'w-16', 'w-24', 'w-20', 'w-14', 'w-24', 'w-16', 'w-20']
const LOADING_VAL_WIDTHS = ['w-16', 'w-24', 'w-20', 'w-28', 'w-16', 'w-20', 'w-24', 'w-14']
const LOADING_TERM_WIDTHS = ['w-2/5', 'w-3/5', 'w-1/2', 'w-4/5', 'w-2/3', 'w-1/3', 'w-3/4', 'w-1/2']

export function TopLoadingBar() {
  return (
    <div aria-hidden="true" className="panel-top-progress">
      <div className="panel-top-progress-bar" />
    </div>
  )
}

export function LoadingCard({
  rows = 6,
  className = '',
}: {
  rows?: number
  className?: string
}) {
  return (
    <ViewportCard
      className={className}
      bodyClassName="p-0"
      header={
        <>
          <div className="flex items-center gap-2.5">
            <Skeleton className="h-4 w-28 rounded-md" />
            <Skeleton className="h-4 w-12 rounded-full opacity-60" />
          </div>
          <Skeleton className="h-7 w-20 rounded-lg opacity-70" />
        </>
      }
    >
      <div data-loading-rows className="flex flex-col">
        <div className="px-4 sm:px-5 py-2.5 border-b border-[var(--border)] bg-[var(--surface-2)]/40 grid grid-cols-12 gap-3 items-center">
          <div className="col-span-8 sm:col-span-4">
            <Skeleton className="h-3 w-16 rounded" />
          </div>
          <div className="hidden sm:flex col-span-3">
            <Skeleton className="h-3 w-14 rounded" />
          </div>
          <div className="hidden md:flex col-span-3">
            <Skeleton className="h-3 w-20 rounded" />
          </div>
          <div className="col-span-4 sm:col-span-2 flex justify-end">
            <Skeleton className="h-3 w-10 rounded" />
          </div>
        </div>
        <div className="divide-y divide-[var(--border)]">
          {Array.from({ length: rows }).map((_, i) => (
            <div
              key={i}
              data-loading-row="true"
              className="px-4 sm:px-5 py-3.5 grid grid-cols-12 gap-3 items-center"
            >
              <div className="col-span-8 sm:col-span-4 flex items-center gap-2.5 min-w-0">
                <Skeleton className="h-2.5 w-2.5 rounded-full shrink-0 opacity-70" />
                <Skeleton className={`h-3.5 ${LOADING_TITLE_WIDTHS[i % LOADING_TITLE_WIDTHS.length]} max-w-full rounded-md`} />
              </div>
              <div className="hidden sm:flex col-span-3 items-center">
                <Skeleton className={`h-5 ${LOADING_META_WIDTHS[i % LOADING_META_WIDTHS.length]} rounded-full opacity-75`} />
              </div>
              <div className="hidden md:flex col-span-3 items-center">
                <Skeleton className={`h-3.5 ${LOADING_VAL_WIDTHS[i % LOADING_VAL_WIDTHS.length]} rounded-md opacity-70`} />
              </div>
              <div className="col-span-4 sm:col-span-2 flex justify-end">
                <Skeleton className="h-7 w-16 rounded-lg opacity-65" />
              </div>
            </div>
          ))}
        </div>
      </div>
    </ViewportCard>
  )
}

export function SubViewLoadingSkeleton({ rows = 6 }: { rows?: number }) {
  const { t } = useI18n()
  return (
    <div
      role="status"
      aria-busy="true"
      aria-label={t('内容加载中', 'Loading content')}
      className="flex-1 min-h-0 flex flex-col panel-skeleton-enter"
    >
      <TopLoadingBar />
      <span className="sr-only">{t('内容加载中', 'Loading content')}</span>
      <LoadingCard rows={rows} />
    </div>
  )
}

function ToolbarSkeleton({ tabs = 4 }: { tabs?: number }) {
  const tabWidths = ['w-16', 'w-14', 'w-18', 'w-14', 'w-16']
  return (
    <PageToolbar>
      <div className="inline-flex items-center gap-1 p-1 rounded-2xl bg-[var(--surface-2)] border border-[var(--border)] max-w-full overflow-hidden">
        {Array.from({ length: tabs }).map((_, i) => (
          <Skeleton
            key={i}
            className={`h-8 ${tabWidths[i % tabWidths.length]} rounded-xl ${i === 0 ? 'opacity-100' : 'opacity-55'}`}
          />
        ))}
      </div>
      <div className="flex items-center gap-2">
        <Skeleton className="h-8 w-20 rounded-xl opacity-70" />
        <Skeleton className="h-8 w-24 rounded-xl opacity-85" />
      </div>
    </PageToolbar>
  )
}

export function PageLoadingSkeleton({
  variant = 'table',
}: {
  variant?: 'table' | 'dashboard' | 'terminal' | 'split'
}) {
  const { t } = useI18n()
  return (
    <div
      role="status"
      aria-busy="true"
      aria-label={t('页面加载中', 'Loading view')}
      className="md:h-full flex flex-col min-h-0"
    >
      <TopLoadingBar />
      <span className="sr-only">{t('页面加载中', 'Loading view')}</span>
      <PageShell className="panel-skeleton-enter">
        {variant === 'dashboard' && (
          <>
            <div className="grid grid-cols-2 lg:grid-cols-4 gap-3 shrink-0">
              {Array.from({ length: 4 }).map((_, i) => (
                <Card
                  key={i}
                  className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 shadow-xs gap-2.5"
                >
                  <div className="flex items-center justify-between gap-2">
                    <Skeleton className="h-3 w-16 rounded opacity-70" />
                    <Skeleton className="h-6 w-6 rounded-lg opacity-60" />
                  </div>
                  <Skeleton className="h-7 w-24 rounded-md" />
                  <Skeleton className="h-2 w-full rounded-full opacity-55" />
                </Card>
              ))}
            </div>
            <div className="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-12 gap-4">
              <ViewportCard
                className="lg:col-span-8 min-h-[260px]"
                bodyClassName="p-5 flex flex-col justify-between gap-4"
                header={
                  <>
                    <Skeleton className="h-4 w-32 rounded-md" />
                    <Skeleton className="h-7 w-28 rounded-xl opacity-70" />
                  </>
                }
              >
                <Skeleton className="flex-1 min-h-[160px] w-full rounded-xl opacity-55" />
                <div className="flex items-center gap-4">
                  <Skeleton className="h-3 w-20 rounded opacity-60" />
                  <Skeleton className="h-3 w-20 rounded opacity-60" />
                  <Skeleton className="h-3 w-20 rounded opacity-60" />
                </div>
              </ViewportCard>
              <div className="lg:col-span-4 min-h-[260px] flex flex-col">
                <LoadingCard rows={5} />
              </div>
            </div>
          </>
        )}

        {variant === 'split' && (
          <>
            <ToolbarSkeleton tabs={3} />
            <div className="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-2 gap-4">
              <LoadingCard rows={6} />
              <LoadingCard rows={6} />
            </div>
          </>
        )}

        {variant === 'terminal' && (
          <>
            <ToolbarSkeleton tabs={3} />
            <ViewportCard
              className="min-h-[320px]"
              bodyClassName="p-5 space-y-3"
              header={
                <>
                  <div className="flex items-center gap-2">
                    <Skeleton className="h-7 w-28 rounded-lg" />
                    <Skeleton className="h-7 w-24 rounded-lg opacity-60" />
                  </div>
                  <Skeleton className="h-7 w-20 rounded-lg opacity-70" />
                </>
              }
            >
              {LOADING_TERM_WIDTHS.map((w, i) => (
                <div key={i} data-loading-row="true" className="flex items-center gap-2.5">
                  <Skeleton className="h-3.5 w-3.5 rounded shrink-0 opacity-60" />
                  <Skeleton className={`h-3.5 ${w} rounded-md opacity-75`} />
                </div>
              ))}
            </ViewportCard>
          </>
        )}

        {variant === 'table' && (
          <>
            <ToolbarSkeleton tabs={4} />
            <LoadingCard rows={6} />
          </>
        )}
      </PageShell>
    </div>
  )
}

export function AppBootSplash() {
  const { t } = useI18n()
  return (
    <div
      role="status"
      aria-busy="true"
      aria-label={t('正在初始化面板', 'Initializing Panel')}
      className="min-h-dvh w-full bg-[var(--bg)] text-[var(--text)] flex flex-col items-center justify-center gap-4 px-6 select-none panel-skeleton-enter"
    >
      <PanelLogo size={40} />
      <div className="text-[12px] font-semibold tracking-[0.24em] uppercase text-[var(--text)]">PANEL</div>
      <div className="panel-boot-track" aria-hidden="true">
        <div className="panel-boot-bar" />
      </div>
      <span className="sr-only">{t('正在初始化面板', 'Initializing Panel')}</span>
    </div>
  )
}

export function HeroProgress({
  value,
  ariaLabel,
  className = '',
}: {
  value: number
  ariaLabel: string
  className?: string
}) {
  const clamped = Math.max(0, Math.min(100, Number.isFinite(value) ? value : 0))
  const fillCls =
    clamped >= 92 ? 'bg-rose-500' : clamped >= 80 ? 'bg-amber-500' : 'bg-[var(--accent-bg)]'
  return (
    <ProgressBar value={clamped} aria-label={ariaLabel} size="sm" className={className}>
      <ProgressBar.Track className="h-2 bg-[var(--surface-2)] rounded-full overflow-hidden">
        <ProgressBar.Fill className={`h-full ${fillCls} rounded-full transition-all duration-300`} />
      </ProgressBar.Track>
    </ProgressBar>
  )
}

export function Modal({
  title,
  onClose,
  children,
  widthClass = 'max-w-2xl',
}: {
  title: string
  onClose: () => void
  children: React.ReactNode
  widthClass?: string
}) {
  const { t } = useI18n()
  return (
    <HeroModal>
      <HeroModal.Backdrop
        isOpen
        onOpenChange={(open) => {
          if (!open) onClose()
        }}
        variant="blur"
      >
        <HeroModal.Container placement="center" scroll="inside" className="w-full p-0 sm:p-4 items-end sm:items-center">
          <HeroModal.Dialog className={`w-full ${widthClass} p-0 gap-0 bg-[var(--bg-elevated)] text-[var(--text)] border-t sm:border border-[var(--border-strong)] rounded-t-3xl sm:rounded-2xl shadow-2xl overflow-hidden flex flex-col max-h-[92dvh] sm:max-h-[88vh] pb-safe sm:pb-0`}>
            <div className="sm:hidden flex justify-center pt-2 pb-1 shrink-0 bg-[var(--surface-2)]/70">
              <span className="w-9 h-1 rounded-full bg-[var(--border-strong)]" />
            </div>
            <HeroModal.Header className="flex flex-row items-center justify-between gap-3 shrink-0 w-full m-0 px-5 py-3.5 border-b border-[var(--border)] bg-[var(--surface-2)]/70 text-left">
              <HeroModal.Heading className="font-semibold text-[15px] leading-snug tracking-tight truncate flex-1 min-w-0 text-left">
                {title}
              </HeroModal.Heading>
              <Button
                size="sm"
                variant="ghost"
                isIconOnly
                onPress={onClose}
                aria-label={t('关闭', 'Close')}
                className="shrink-0 w-10 h-10 sm:w-8 sm:h-8 min-w-10 sm:min-w-8 rounded-xl text-[var(--text-muted)] hover:text-[var(--text)]"
              >
                <X className="w-4 h-4" />
              </Button>
            </HeroModal.Header>
            <HeroModal.Body className="m-0 p-5 overflow-y-auto flex-1 text-[var(--text)]">{children}</HeroModal.Body>
          </HeroModal.Dialog>
        </HeroModal.Container>
      </HeroModal.Backdrop>
    </HeroModal>
  )
}

export function ConfirmDialog({
  open,
  title,
  message,
  danger,
  confirmText,
  onConfirm,
  onCancel,
}: {
  open: boolean
  title: string
  message: string
  danger?: boolean
  confirmText?: string
  onConfirm: () => void
  onCancel: () => void
}) {
  const { t } = useI18n()
  if (!open) return null
  return (
    <Modal title={title} onClose={onCancel} widthClass="max-w-md">
      <p className="text-[13.5px] text-[var(--text-muted)] whitespace-pre-wrap mb-5 leading-relaxed">{message}</p>
      <div className="flex flex-wrap justify-end gap-2">
        <Button size="sm" variant="outline" onPress={onCancel}>
          {t('取消', 'Cancel')}
        </Button>
        <Button size="sm" variant={danger ? 'danger' : 'primary'} onPress={onConfirm}>
          {confirmText || t('确认执行', 'Confirm')}
        </Button>
      </div>
    </Modal>
  )
}

export interface ConfirmOptions {
  title: string
  message: string
  danger?: boolean
  confirmText?: string
  onConfirm: () => void | Promise<void>
}

export function useConfirmDialog() {
  const [pending, setPending] = useState<ConfirmOptions | null>(null)
  const confirm = useCallback((opts: ConfirmOptions) => {
    setPending(opts)
  }, [])
  const confirmDialog = (
    <ConfirmDialog
      open={!!pending}
      title={pending?.title || ''}
      message={pending?.message || ''}
      danger={pending?.danger}
      confirmText={pending?.confirmText}
      onCancel={() => setPending(null)}
      onConfirm={async () => {
        const fn = pending?.onConfirm
        setPending(null)
        if (fn) {
          await fn()
        }
      }}
    />
  )
  return { confirm, confirmDialog }
}

export function EmptyBox({
  title,
  description,
  action,
  icon,
  className = '',
}: {
  title: string
  description?: string
  action?: React.ReactNode
  icon?: React.ReactNode
  className?: string
}) {
  return (
    <Card
      className={`flex-1 min-h-[340px] bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-6 sm:p-10 flex flex-col items-center justify-center text-center gap-3.5 shadow-xs ${className}`}
    >
      {icon && (
        <div className="w-14 h-14 rounded-2xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center text-[var(--text)]">
          {icon}
        </div>
      )}
      <div className="text-[16px] font-semibold tracking-tight">{title}</div>
      {description && <div className="text-[13px] text-[var(--text-muted)] max-w-lg leading-relaxed">{description}</div>}
      {action && <div className="mt-2 w-full flex flex-wrap items-center justify-center gap-2">{action}</div>}
    </Card>
  )
}
