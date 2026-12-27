import { Suspense, lazy } from 'react'
import { useI18n } from '../lib/i18n'
import { useHashTab } from '../lib/nav'
import { useUiMode } from '../lib/uiMode'
import { HeroTabs, PageShell, PageToolbar, SubViewLoadingSkeleton } from '../components/UiPrimitives'
import { SimpleOpsCenter } from '../components/monitors/SimpleOpsCenter'

const MonitorsView = lazy(() => import('./MonitorsView').then((m) => ({ default: m.MonitorsView })))
const BackupsView = lazy(() => import('./BackupsView').then((m) => ({ default: m.BackupsView })))
const CronsView = lazy(() => import('./CronsView').then((m) => ({ default: m.CronsView })))
const AuditsView = lazy(() => import('./AuditsView').then((m) => ({ default: m.AuditsView })))
const LogCenter = lazy(() => import('../components/logs/LogCenter').then((m) => ({ default: m.LogCenter })))
const AutomationDomainsPanel = lazy(() =>
  import('../components/monitors/AutomationDomainsPanel').then((m) => ({ default: m.AutomationDomainsPanel })),
)

export function OpsHubView({
  toast,
  role = 'admin',
  onAskAI,
}: {
  toast: (m: string, err?: boolean) => void
  role?: 'admin' | 'viewer'
  onAskAI?: (prompt: string) => void
}) {
  const { t } = useI18n()
  const { isSimple, setMode } = useUiMode()
  const [tab, setTab] = useHashTab<'uptime' | 'alerts' | 'automation' | 'domains' | 'logcenter' | 'backups' | 'crons' | 'security'>('uptime', [
    'uptime',
    'alerts',
    'automation',
    'domains',
    'logcenter',
    'backups',
    'crons',
    'security',
  ])

  if (isSimple) {
    return (
      <SimpleOpsCenter
        toast={toast}
        isViewer={role === 'viewer'}
        onOpenTab={(next) => {
          setMode('geek')
          setTab(next)
        }}
        onSwitchGeek={() => setMode('geek')}
      />
    )
  }

  return (
    <PageShell>
      <PageToolbar>
        <HeroTabs
          value={tab}
          onChange={(k) => setTab(k as typeof tab)}
          items={[
            { key: 'uptime', label: t('监控状态', 'Uptime') },
            { key: 'alerts', label: t('告警通知', 'Alerts') },
            { key: 'automation', label: t('自动化剧本', 'Automation') },
            { key: 'domains', label: t('域名到期', 'Domains') },
            { key: 'logcenter', label: t('日志中心', 'Logs') },
            { key: 'backups', label: t('备份快照', 'Backups') },
            { key: 'crons', label: t('计划任务', 'Crons') },
            { key: 'security', label: t('安全审计', 'Security') },
          ]}
        />
      </PageToolbar>

      <Suspense fallback={<SubViewLoadingSkeleton />}>
        {tab === 'uptime' && <MonitorsView toast={toast} role={role} embeddedGroup="uptime" />}
        {tab === 'alerts' && <MonitorsView toast={toast} role={role} embeddedGroup="alerts" />}
        {tab === 'automation' && <AutomationDomainsPanel mode="automation" toast={toast} isViewer={role === 'viewer'} />}
        {tab === 'domains' && <AutomationDomainsPanel mode="domains" toast={toast} isViewer={role === 'viewer'} />}
        {tab === 'logcenter' && <LogCenter toast={toast} role={role} />}
        {tab === 'backups' && <BackupsView toast={toast} role={role} embedded />}
        {tab === 'crons' && <CronsView toast={toast} role={role} embedded />}
        {tab === 'security' && <AuditsView toast={toast} role={role} onAskAI={onAskAI} embedded />}
      </Suspense>
    </PageShell>
  )
}
