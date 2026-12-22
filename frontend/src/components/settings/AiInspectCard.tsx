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
  const enabled = settings.ai_inspect_enabled === 'true'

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
    <div className="space-y-3.5">
      <div className="flex items-start justify-between gap-3">
        <div className="space-y-0.5">
          <div className="text-[13px] font-medium">{t('定期 AI 自动巡检简报', 'Scheduled AI Inspection Report')}</div>
          <div className="text-[12px] text-[var(--text-subtle)] leading-relaxed">
            {t(
              '汇总在线率、到期 VPS/证书、高危 CVE、SSH 封禁与告警生成只读简报并推送',
              'Summarizes cluster health, expirations, CVEs, SSH bans & alerts',
            )}
          </div>
        </div>
        <HeroSwitch
          checked={enabled}
          onChange={(v) => onSaveSettings({ ai_inspect_enabled: v ? 'true' : 'false' })}
        />
      </div>

      {enabled && (
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 pt-1">
          <div className="space-y-1.5">
            <Label htmlFor="ai-inspect-schedule" className="text-[12px] text-[var(--text-muted)] font-medium block">
              {t('巡检频率', 'Schedule')}
            </Label>
            <HeroSelect
              ariaLabel={t('巡检频率', 'Schedule')}
              value={settings.ai_inspect_schedule || 'weekly'}
              onChange={(v) => onSaveSettings({ ai_inspect_schedule: v })}
              options={[
                { value: 'daily', label: t('每日', 'Daily') },
                { value: 'weekly', label: t('每周一', 'Weekly (Mon)') },
              ]}
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="ai-inspect-hour" className="text-[12px] text-[var(--text-muted)] font-medium block">
              {t('执行小时 (0-23)', 'Hour (0-23)')}
            </Label>
            <Input
              id="ai-inspect-hour"
              type="number"
              min={0}
              max={23}
              className="mono h-9 w-full"
              value={settings.ai_inspect_hour || '9'}
              onChange={(e) => onSaveSettings({ ai_inspect_hour: e.target.value })}
            />
          </div>
        </div>
      )}

      <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
        <span className="text-[11.5px] text-[var(--text-subtle)]">
          {latest.created_at
            ? `${t('上次巡检', 'Last run')}: ${fmtTime(latest.created_at)}`
            : t('尚未生成过巡检简报', 'No inspection report yet')}
        </span>
        <Button size="sm" variant="outline" isDisabled={running} onPress={runNow}>
          <Sparkles className="w-3.5 h-3.5" />
          {running ? t('生成中...', 'Running...') : t('立即巡检', 'Run Now')}
        </Button>
      </div>

      {latest.report && (
        <details className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/70 p-3">
          <summary className="cursor-pointer text-[12px] font-medium">
            {t('查看最新巡检简报', 'View Latest Report')} · {fmtTime(latest.created_at)}
          </summary>
          <div className="mt-2 text-[12px] whitespace-pre-wrap break-words leading-relaxed text-[var(--text-muted)]">
            {latest.report}
          </div>
        </details>
      )}
    </div>
  )
}
