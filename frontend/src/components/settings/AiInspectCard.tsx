import { useEffect, useState } from 'react'
import { Button, Input, Label } from '@heroui/react'
import { Sparkles } from 'lucide-react'
import { api, fmtTime } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroSelect, HeroSwitch } from '../UiPrimitives'

export function AiInspectCard({
  settings,
  onSaveSettings,
  toast,
}: {
  settings: Record<string, string>
  onSaveSettings: (patch: Record<string, string>) => Promise<void>
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const [running, setRunning] = useState(false)
  const [latest, setLatest] = useState<{ report: string; created_at: number }>({ report: '', created_at: 0 })

  const loadLatest = () => {
    api<{ report: string; created_at: number }>('/api/v1/ai/inspect/latest', { nodeId: 'local', silentError: true })
      .then((d) => setLatest({ report: d.report || '', created_at: d.created_at || 0 }))
      .catch(() => {})
  }

  useEffect(() => {
    loadLatest()
  }, [])

  const runNow = async () => {
    setRunning(true)
    try {
      const res = await api<{ report: string; created_at: number }>('/api/v1/ai/inspect/run', { method: 'POST', nodeId: 'local' })
      setLatest({ report: res.report || '', created_at: res.created_at || 0 })
      toast(t('AI 巡检简报已生成并推送', 'AI inspection report generated'))
    } finally {
      setRunning(false)
    }
  }

  return (
    <div className="border-t border-[var(--border)] pt-3 space-y-2.5">
      <div className="flex items-center justify-between gap-3">
        <div className="text-[12px]">
          <div className="font-medium">{t('定期 AI 自动巡检简报', 'Scheduled AI Inspection Report')}</div>
          <div className="text-[11px] text-[var(--text-subtle)]">
            {t('汇总在线率、到期 VPS/证书、高危 CVE、SSH 封禁与告警生成只读简报并推送', 'Summarizes cluster health, expirations, CVEs, SSH bans & alerts')}
          </div>
        </div>
        <HeroSwitch
          checked={settings.ai_inspect_enabled === 'true'}
          onChange={(v) => onSaveSettings({ ai_inspect_enabled: v ? 'true' : 'false' })}
        />
      </div>
      <div className="grid grid-cols-2 sm:grid-cols-3 gap-2 items-end">
        <div>
          <Label className="text-[10px] text-[var(--text-subtle)] block mb-1">{t('巡检频率', 'Schedule')}</Label>
          <HeroSelect
            size="sm"
            value={settings.ai_inspect_schedule || 'weekly'}
            onChange={(v) => onSaveSettings({ ai_inspect_schedule: v })}
            options={[
              { value: 'daily', label: t('每日', 'Daily') },
              { value: 'weekly', label: t('每周一', 'Weekly (Mon)') },
            ]}
          />
        </div>
        <div>
          <Label className="text-[10px] text-[var(--text-subtle)] block mb-1">{t('执行小时 (0-23)', 'Hour (0-23)')}</Label>
          <Input
            type="number"
            min={0}
            max={23}
            className="mono h-8 w-full"
            value={settings.ai_inspect_hour || '9'}
            onChange={(e) => onSaveSettings({ ai_inspect_hour: e.target.value })}
          />
        </div>
        <Button size="sm" variant="outline" isDisabled={running} onPress={runNow}>
          <Sparkles className="w-3.5 h-3.5 mr-1" />
          {running ? t('生成中...', 'Running...') : t('立即巡检', 'Run Now')}
        </Button>
      </div>
      {latest.report && (
        <details className="rounded-lg border border-[var(--border)] bg-[var(--surface-2)] p-2.5">
          <summary className="cursor-pointer text-[11px] font-medium">
            {t('最新巡检简报', 'Latest Report')} · {fmtTime(latest.created_at)}
          </summary>
          <div className="mt-1.5 text-[11px] whitespace-pre-wrap break-words leading-relaxed text-[var(--text-muted)]">
            {latest.report}
          </div>
        </details>
      )}
    </div>
  )
}
