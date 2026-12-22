import { useEffect, useState } from 'react'
import { Button, Chip, Input, Label } from '@heroui/react'
import { RefreshCw, RotateCcw } from 'lucide-react'
import { api, fmtTime } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroSelect, Modal } from '../UiPrimitives'

export interface ContainerWatchPolicyItem {
  id?: string
  node_id: string
  container_name: string
  mode: 'off' | 'notify' | 'auto'
  last_checked_at: number
  last_status: string
  last_message: string
  rollback_image: string
}

export function ContainerWatchModal({
  containers,
  policies,
  intervalHours,
  onClose,
  onSaved,
  toast,
}: {
  containers: { id: string; name: string; image: string }[]
  policies: Record<string, ContainerWatchPolicyItem>
  intervalHours: number
  onClose: () => void
  onSaved: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const [interval, setIntervalVal] = useState(String(intervalHours || 24))
  const [savingName, setSavingName] = useState('')

  useEffect(() => {
    setIntervalVal(String(intervalHours || 24))
  }, [intervalHours])

  const saveInterval = async () => {
    const hrs = Math.max(1, Math.min(168, Number(interval) || 24))
    await api('/api/v1/docker/watch-policies', {
      method: 'PUT',
      nodeId: 'local',
      body: JSON.stringify({ interval_hours: hrs }),
    })
    toast(t('已保存自动检测周期（每 {h} 小时）', 'Check interval saved (every {h}h)', { h: hrs }))
    onSaved()
  }

  const updatePolicy = async (name: string, mode: 'off' | 'notify' | 'auto') => {
    setSavingName(name)
    try {
      await api('/api/v1/docker/watch-policies', {
        method: 'PUT',
        body: JSON.stringify({ container_name: name, mode }),
      })
      toast(t('已更新 {n} 的自动更新策略', 'Updated policy for {n}', { n: name }))
      onSaved()
    } finally {
      setSavingName('')
    }
  }

  return (
    <Modal title={t('容器自动更新策略（替代 Watchtower）', 'Container Auto-Update Policies')} onClose={onClose} widthClass="max-w-2xl">
      <div className="space-y-4">
        <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/60 p-3 flex flex-wrap items-center justify-between gap-3">
          <div className="text-[12px] text-[var(--text-muted)]">
            {t('开启自动升级的容器将在升级前自动打回滚标签，启动异常或健康检查失败时自动回滚。', 'Auto-upgraded containers tag previous images and auto-rollback if startup health check fails.')}
          </div>
          <div className="flex items-center gap-2 shrink-0">
            <Label className="text-[12px] text-[var(--text-muted)]">{t('检测间隔 (小时)', 'Interval (h)')}</Label>
            <Input
              type="number"
              min={1}
              max={168}
              className="mono h-8 w-20"
              value={interval}
              onChange={(e) => setIntervalVal(e.target.value)}
            />
            <Button size="sm" variant="outline" onPress={saveInterval}>
              {t('保存', 'Save')}
            </Button>
          </div>
        </div>

        <div className="space-y-2 max-h-[55vh] overflow-y-auto">
          {containers.length === 0 ? (
            <div className="py-10 text-center text-[12px] text-[var(--text-subtle)]">{t('暂无容器', 'No containers')}</div>
          ) : (
            containers.map((c) => {
              const p = policies[c.name]
              const mode = p?.mode || 'off'
              return (
                <div
                  key={c.id}
                  className="rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)] p-3 flex flex-wrap items-center justify-between gap-3 text-[12px]"
                >
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-semibold mono">{c.name}</span>
                      <span className="mono text-[11px] text-[var(--text-subtle)] truncate max-w-[220px]">{c.image}</span>
                      {p?.rollback_image && (
                        <Chip size="sm" variant="soft" className="text-[10.5px] h-5 inline-flex items-center gap-1">
                          <RotateCcw className="w-3 h-3" />
                          {t('可回滚', 'Rollback ready')}
                        </Chip>
                      )}
                    </div>
                    {p && p.last_checked_at > 0 && (
                      <div className="text-[11px] text-[var(--text-subtle)] mono flex items-center gap-1.5">
                        <RefreshCw className="w-3 h-3" />
                        <span>{fmtTime(p.last_checked_at)}</span>
                        {p.last_status && <span>· {p.last_status}</span>}
                        {p.last_message && <span className="truncate max-w-[240px]">· {p.last_message}</span>}
                      </div>
                    )}
                  </div>
                  <div className="w-40 shrink-0">
                    <HeroSelect
                      size="sm"
                      value={mode}
                      onChange={(v) => updatePolicy(c.name, v as 'off' | 'notify' | 'auto')}
                      options={[
                        { value: 'off', label: t('关闭', 'Off') },
                        { value: 'notify', label: t('仅检测通知', 'Notify Only') },
                        { value: 'auto', label: t('自动升级+回滚', 'Auto + Rollback') },
                      ]}
                      ariaLabel={`${c.name} watch mode`}
                    />
                    {savingName === c.name && (
                      <div className="text-[10px] text-[var(--text-subtle)] mt-0.5 text-right">{t('保存中...', 'Saving...')}</div>
                    )}
                  </div>
                </div>
              )
            })
          )}
        </div>
      </div>
    </Modal>
  )
}
