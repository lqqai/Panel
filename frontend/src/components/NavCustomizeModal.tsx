import React, { useState } from 'react'
import { Button, Chip } from '@heroui/react'
import { ArrowDown, ArrowUp, Eye, EyeOff, GripVertical, Lock, RotateCcw } from 'lucide-react'
import { useI18n } from '../lib/i18n'
import {
  LOCKED_NAVS,
  NavPrefs,
  UiMode,
  moveNavOrder,
  reorderNavOrder,
  toggleNavHidden,
} from '../lib/uiMode'
import { Modal } from './UiPrimitives'

export interface CustomizableNavItem {
  key: string
  label: string
  labelEn: string
  icon: React.ComponentType<{ className?: string }>
}

export function NavCustomizeModal({
  open,
  onClose,
  mode,
  allItems,
  prefs,
  onChange,
  onReset,
}: {
  open: boolean
  onClose: () => void
  mode: UiMode
  allItems: CustomizableNavItem[]
  prefs: NavPrefs
  onChange: (next: NavPrefs) => void
  onReset: () => void
}) {
  const { t } = useI18n()
  const [dragKey, setDragKey] = useState<string | null>(null)
  const [overKey, setOverKey] = useState<string | null>(null)

  if (!open) return null

  const itemMap = new Map(allItems.map((it) => [it.key, it]))
  const orderedKeys = [
    ...prefs.order.filter((k) => itemMap.has(k)),
    ...allItems.map((it) => it.key).filter((k) => !prefs.order.includes(k)),
  ]
  const hiddenSet = new Set(prefs.hidden)
  const visibleCount = orderedKeys.filter((k) => !hiddenSet.has(k) || LOCKED_NAVS.has(k)).length

  return (
    <Modal title={t('自定义左侧菜单', 'Customize Sidebar Menu')} onClose={onClose} widthClass="max-w-lg">
      <div className="space-y-3">
        <div className="panel-surface rounded-xl p-2.5 flex flex-wrap items-center justify-between gap-2 text-[12px]">
          <div className="flex items-center gap-2">
            <Chip size="sm" variant="soft">
              {mode === 'simple' ? t('小白模式', 'Simple Mode') : t('极客模式', 'Geek Mode')}
            </Chip>
            <span className="text-[var(--text-muted)]">
              {t('已显示 {v} / {total} 项 · 拖拽或点箭头排序', 'Showing {v} / {total} · Drag or use arrows', {
                v: visibleCount,
                total: orderedKeys.length,
              })}
            </span>
          </div>
          <Button size="sm" variant="outline" onPress={onReset}>
            <RotateCcw className="w-3.5 h-3.5 mr-1" />
            {t('恢复默认', 'Reset')}
          </Button>
        </div>

        <div className="max-h-[58vh] overflow-y-auto space-y-1.5 pr-1">
          {orderedKeys.map((key, idx) => {
            const item = itemMap.get(key)
            if (!item) return null
            const Icon = item.icon
            const locked = LOCKED_NAVS.has(key)
            const hidden = !locked && hiddenSet.has(key)
            const isOver = overKey === key && dragKey !== null && dragKey !== key

            return (
              <div
                key={key}
                draggable
                onDragStart={() => setDragKey(key)}
                onDragOver={(e) => {
                  e.preventDefault()
                  if (overKey !== key) setOverKey(key)
                }}
                onDragLeave={() => {
                  if (overKey === key) setOverKey(null)
                }}
                onDrop={(e) => {
                  e.preventDefault()
                  if (dragKey && dragKey !== key) {
                    onChange({
                      ...prefs,
                      order: reorderNavOrder(orderedKeys, dragKey, key),
                    })
                  }
                  setDragKey(null)
                  setOverKey(null)
                }}
                onDragEnd={() => {
                  setDragKey(null)
                  setOverKey(null)
                }}
                className={`flex items-center justify-between gap-2 px-2.5 py-2 rounded-xl border transition-colors ${
                  isOver
                    ? 'border-[var(--text)] bg-[var(--surface-2)]'
                    : hidden
                      ? 'border-[var(--border)] bg-[var(--bg)] opacity-60'
                      : 'border-[var(--border)] bg-[var(--bg-elevated)]'
                }`}
              >
                <div className="flex items-center gap-2.5 min-w-0">
                  <GripVertical className="w-4 h-4 text-[var(--text-subtle)] shrink-0 cursor-grab active:cursor-grabbing" />
                  <Icon className="w-4 h-4 shrink-0" />
                  <span className="text-[13.5px] font-medium truncate">{t(item.label, item.labelEn)}</span>
                  {locked && (
                    <span className="inline-flex items-center gap-0.5 text-[10px] text-[var(--text-subtle)]">
                      <Lock className="w-3 h-3" />
                      {t('锁定', 'Locked')}
                    </span>
                  )}
                </div>

                <div className="flex items-center gap-1 shrink-0">
                  <Button
                    size="sm"
                    variant="outline"
                    isIconOnly
                    isDisabled={idx === 0}
                    aria-label={t('上移', 'Move up')}
                    onPress={() => onChange({ ...prefs, order: moveNavOrder(orderedKeys, key, -1) })}
                  >
                    <ArrowUp className="w-3.5 h-3.5" />
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    isIconOnly
                    isDisabled={idx === orderedKeys.length - 1}
                    aria-label={t('下移', 'Move down')}
                    onPress={() => onChange({ ...prefs, order: moveNavOrder(orderedKeys, key, 1) })}
                  >
                    <ArrowDown className="w-3.5 h-3.5" />
                  </Button>
                  <Button
                    size="sm"
                    variant={hidden ? 'outline' : 'primary'}
                    isDisabled={locked}
                    aria-label={hidden ? t('显示菜单', 'Show menu item') : t('隐藏菜单', 'Hide menu item')}
                    onPress={() => onChange({ ...prefs, hidden: toggleNavHidden(prefs.hidden, key) })}
                  >
                    {hidden ? <EyeOff className="w-3.5 h-3.5 mr-1" /> : <Eye className="w-3.5 h-3.5 mr-1" />}
                    {hidden ? t('隐藏', 'Hidden') : t('显示', 'Shown')}
                  </Button>
                </div>
              </div>
            )
          })}
        </div>

        <div className="flex items-center justify-between pt-1 text-[11px] text-[var(--text-subtle)]">
          <span>{t('小白模式与极客模式的菜单顺序/显隐独立保存。', 'Order and visibility are saved separately for Simple and Geek modes.')}</span>
          <Button size="sm" variant="primary" onPress={onClose}>
            {t('完成', 'Done')}
          </Button>
        </div>
      </div>
    </Modal>
  )
}
