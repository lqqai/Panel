import { useEffect, useState } from 'react'
import { Button, Card, Chip } from '@heroui/react'
import { CheckCircle2, Circle, Sparkles, X } from 'lucide-react'
import { api } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { navigateTo } from '../lib/nav'
import { HeroProgress } from './UiPrimitives'

interface OnboardingStep {
  key: string
  done: boolean
  optional: boolean
  admin_only: boolean
}

interface OnboardingStatus {
  dismissed: boolean
  steps: OnboardingStep[]
  completed: number
  total: number
}

const STEP_META: Record<string, { zh: string; en: string; nav: string; tab?: string }> = {
  password_changed: { zh: '修改初始密码', en: 'Change default password', nav: 'settings', tab: 'sec' },
  totp_enabled: { zh: '开启 2FA 双因素验证', en: 'Enable 2FA (TOTP)', nav: 'settings', tab: 'mfa' },
  notify_channels: { zh: '配置告警推送通道', en: 'Configure notification channel', nav: 'monitors', tab: 'channels' },
  remote_nodes: { zh: '接入第二台 VPS 节点', en: 'Enroll a second VPS node', nav: 'nodes', tab: 'enroll' },
  backup_jobs: { zh: '设置自动备份计划', en: 'Create automated backup job', nav: 'crons' },
  https_trusted: { zh: '配置域名 HTTPS 证书（可选）', en: 'Configure trusted HTTPS cert (optional)', nav: 'settings', tab: 'sec' },
}

export function OnboardingChecklist() {
  const { t } = useI18n()
  const [status, setStatus] = useState<OnboardingStatus | null>(null)

  const load = async () => {
    try {
      const res = await api<OnboardingStatus>('/api/v1/onboarding/status', { nodeId: 'local', silentError: true })
      setStatus(res)
    } catch {
      // silent
    }
  }

  useEffect(() => {
    load()
    const onShow = () => load()
    window.addEventListener('panel:onboarding-refresh', onShow)
    return () => window.removeEventListener('panel:onboarding-refresh', onShow)
  }, [])

  if (!status || status.dismissed || status.total === 0) return null
  const pct = Math.round((status.completed / status.total) * 100)

  const dismiss = async () => {
    await api('/api/v1/onboarding/dismiss', {
      method: 'POST',
      nodeId: 'local',
      body: JSON.stringify({ dismissed: true }),
      silentError: true,
    }).catch(() => {})
    setStatus({ ...status, dismissed: true })
  }

  return (
    <Card className="panel-card p-4 space-y-3 border-[var(--border-strong)]">
      <div className="flex items-start justify-between gap-2">
        <div className="space-y-0.5">
          <div className="flex items-center gap-2 font-semibold text-[13px]">
            <Sparkles className="w-4 h-4" />
            <span>{t('新手引导 · 快速完成基础配置', 'Getting Started Checklist')}</span>
            <Chip size="sm" variant="soft" className="mono text-[10px]">
              {status.completed}/{status.total}
            </Chip>
          </div>
          <div className="text-[11px] text-[var(--text-muted)]">
            {t('每项状态由系统自动检测，点击即可直达对应设置页。', 'Auto-detected from live panel state. Click any step to configure.')}
          </div>
        </div>
        <Button size="sm" variant="outline" isIconOnly onPress={dismiss} aria-label={t('不再显示', 'Dismiss')}>
          <X className="w-3.5 h-3.5" />
        </Button>
      </div>
      <HeroProgress value={pct} ariaLabel="Onboarding progress" />
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-2">
        {status.steps.map((s) => {
          const meta = STEP_META[s.key] || { zh: s.key, en: s.key, nav: 'dashboard' }
          return (
            <button
              key={s.key}
              type="button"
              onClick={() => navigateTo(meta.nav, meta.tab)}
              className={`text-left rounded-xl border p-2.5 flex items-center gap-2 text-[12px] transition-colors cursor-pointer ${
                s.done
                  ? 'border-[var(--border)] bg-[var(--surface-2)]/60 text-[var(--text-muted)] line-through'
                  : 'border-[var(--border-strong)] bg-[var(--bg-elevated)] hover:bg-[var(--surface-2)]'
              }`}
            >
              {s.done ? (
                <CheckCircle2 className="w-4 h-4 text-emerald-500 shrink-0" />
              ) : (
                <Circle className="w-4 h-4 text-[var(--text-subtle)] shrink-0" />
              )}
              <span className="truncate">{t(meta.zh, meta.en)}</span>
            </button>
          )
        })}
      </div>
    </Card>
  )
}
