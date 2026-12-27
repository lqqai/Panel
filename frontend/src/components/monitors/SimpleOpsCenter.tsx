import { useEffect, useState } from 'react'
import { Button, Card, Chip } from '@heroui/react'
import { Activity, ArrowRight, Bell, ExternalLink, HardDrive, ShieldCheck } from 'lucide-react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { PageShell, PageToolbar } from '../UiPrimitives'

export function SimpleOpsCenter({
  toast,
  isViewer,
  onOpenTab,
  onSwitchGeek,
}: {
  toast: (m: string, err?: boolean) => void
  isViewer: boolean
  onOpenTab: (tab: 'uptime' | 'alerts' | 'backups' | 'security') => void
  onSwitchGeek: () => void
}) {
  const { t } = useI18n()
  const [summary, setSummary] = useState({ monitors: 0, alerts: 0, backups: 0 })

  useEffect(() => {
    Promise.all([
      api<unknown[]>('/api/v1/monitors/uptime', { nodeId: 'local', silentError: true }).catch(() => []),
      api<unknown[]>('/api/v1/monitors/events', { nodeId: 'local', silentError: true }).catch(() => []),
      api<unknown[]>('/api/v1/backups', { nodeId: 'local', silentError: true }).catch(() => []),
    ]).then(([m, a, b]) => {
      setSummary({
        monitors: Array.isArray(m) ? m.length : 0,
        alerts: Array.isArray(a) ? a.length : 0,
        backups: Array.isArray(b) ? b.length : 0,
      })
    })
  }, [])

  return (
    <PageShell>
      <PageToolbar>
        <div className="flex items-center gap-2">
          <Activity className="w-4 h-4" />
          <span className="text-[15px] font-semibold">{t('运维中心总览', 'Operations Overview')}</span>
        </div>
        <div className="flex items-center gap-2">
          <a
            href="/probe"
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1.5 h-8 px-3 rounded-xl border border-[var(--border)] text-[12px] hover:bg-[var(--surface-hover)]"
          >
            <span>{t('公开探针大屏', 'Probe Wall')}</span>
            <ExternalLink className="w-3 h-3" />
          </a>
          <Button size="sm" variant="outline" onPress={onSwitchGeek}>
            <span>{t('极客模式', 'Geek Mode')}</span>
            <ArrowRight className="w-3.5 h-3.5" />
          </Button>
        </div>
      </PageToolbar>

      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 flex flex-col justify-between gap-3 shadow-xs">
          <div className="flex items-center justify-between">
            <span className="inline-flex items-center gap-2 text-[14px] font-semibold"><Activity className="w-4 h-4" />{t('站点拨测与探针', 'Uptime & Probe Wall')}</span>
            <Chip size="sm" variant="soft" className="mono">{summary.monitors}</Chip>
          </div>
          <p className="text-[12px] text-[var(--text-muted)]">{t('管理 HTTP/TCP 监控项、公开状态页以及多 VPS 公开探针大屏。', 'Manage HTTP/TCP checks, status pages, and public multi-VPS probe wall.')}</p>
          <Button size="sm" variant="outline" onPress={() => onOpenTab('uptime')}>{t('查看详情', 'Open')}</Button>
        </Card>

        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 flex flex-col justify-between gap-3 shadow-xs">
          <div className="flex items-center justify-between">
            <span className="inline-flex items-center gap-2 text-[14px] font-semibold"><Bell className="w-4 h-4" />{t('告警与推送通道', 'Alerts & Channels')}</span>
            <Chip size="sm" variant="soft" className="mono">{summary.alerts}</Chip>
          </div>
          <p className="text-[12px] text-[var(--text-muted)]">{t('配置 Telegram / Bark / 企微 / 钉钉 / 飞书告警与静默规则。', 'Configure notification channels, alert rules, and silence schedules.')}</p>
          <Button size="sm" variant="outline" onPress={() => onOpenTab('alerts')}>{t('管理告警', 'Manage')}</Button>
        </Card>

        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 flex flex-col justify-between gap-3 shadow-xs">
          <div className="flex items-center justify-between">
            <span className="inline-flex items-center gap-2 text-[14px] font-semibold"><HardDrive className="w-4 h-4" />{t('备份与容灾', 'Backups & DR')}</span>
            <Chip size="sm" variant="soft" className="mono">{summary.backups}</Chip>
          </div>
          <p className="text-[12px] text-[var(--text-muted)]">{t('管理本地与 S3/R2 异地备份、增量去重仓库及主控端云端冷备策略。', 'Manage local/S3 backups, incremental repos, and master disaster recovery.')}</p>
          <div className="flex flex-wrap gap-2">
            {!isViewer && (
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  try {
                    await api('/api/v1/backups/run', { method: 'POST', nodeId: 'local', body: JSON.stringify({ category: 'panel', source_name: 'panel.db' }) })
                    toast(t('已启动面板备份任务', 'Backup task started'))
                  } catch (e) {
                    toast(e instanceof Error ? e.message : String(e), true)
                  }
                }}
              >
                {t('立即备份面板', 'Backup Now')}
              </Button>
            )}
            <Button size="sm" variant="outline" onPress={() => onOpenTab('backups')}>{t('管理备份', 'Open')}</Button>
          </div>
        </Card>

        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 flex flex-col justify-between gap-3 shadow-xs">
          <div className="flex items-center justify-between">
            <span className="inline-flex items-center gap-2 text-[14px] font-semibold"><ShieldCheck className="w-4 h-4" />{t('安全与审计', 'Security & Audits')}</span>
          </div>
          <p className="text-[12px] text-[var(--text-muted)]">{t('CVE 漏洞扫描、SSH 防爆破封禁与操作审计日志。', 'CVE scans, SSH brute-force defense, and audit logs.')}</p>
          <Button size="sm" variant="outline" onPress={() => onOpenTab('security')}>{t('查看安全中心', 'Open')}</Button>
        </Card>
      </div>
    </PageShell>
  )
}
