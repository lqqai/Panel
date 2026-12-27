import { Suspense, lazy, useEffect, useState } from 'react'
import { useI18n } from '../lib/i18n'
import { navigateTo, useHashTab } from '../lib/nav'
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

type OpsRawTab = 'uptime' | 'alerts' | 'automation' | 'domains' | 'logcenter' | 'backups' | 'crons' | 'security'
type OpsGroupTab = 'uptime' | 'backups' | 'crons' | 'security' | 'logcenter'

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
  const isViewer = role === 'viewer'
  const { isSimple, setMode } = useUiMode()
  const [rawTab, setRawTab] = useHashTab<OpsRawTab>('uptime', [
    'uptime',
    'alerts',
    'automation',
    'domains',
    'logcenter',
    'backups',
    'crons',
    'security',
  ])

  const [taskSub, setTaskSub] = useState<'crons' | 'automation'>(rawTab === 'automation' ? 'automation' : 'crons')
  const [logKind, setLogKind] = useState<'system' | 'audit' | 'recordings'>('system')

  useEffect(() => {
    if (rawTab === 'domains') {
      navigateTo('websites', 'dns')
      window.setTimeout(() => {
        window.dispatchEvent(new CustomEvent('panel:switch-tab', { detail: { navKey: 'websites', tab: 'dns', subTab: 'expiry' } }))
      }, 30)
    } else if (rawTab === 'automation') {
      setTaskSub('automation')
    } else if (rawTab === 'crons') {
      setTaskSub('crons')
    }
  }, [rawTab])

  useEffect(() => {
    if (isViewer && logKind === 'recordings') {
      setLogKind('system')
    }
  }, [isViewer, logKind])

  const activeTab: OpsGroupTab =
    rawTab === 'alerts'
      ? 'uptime'
      : rawTab === 'automation'
        ? 'crons'
        : rawTab === 'domains'
          ? 'uptime'
          : rawTab

  if (isSimple) {
    return (
      <SimpleOpsCenter
        toast={toast}
        isViewer={isViewer}
        onOpenTab={(next) => {
          setMode('geek')
          setRawTab(next)
        }}
        onSwitchGeek={() => setMode('geek')}
      />
    )
  }

  return (
    <PageShell>
      <PageToolbar>
        <div className="flex flex-wrap items-center gap-2">
          <HeroTabs
            value={activeTab}
            onChange={(k) => {
              const next = k as OpsGroupTab
              setRawTab(next)
              if (next === 'crons') setTaskSub('crons')
            }}
            items={[
              { key: 'uptime', label: t('监控与告警', 'Monitors & Alerts') },
              { key: 'backups', label: t('备份与容灾', 'Backups & DR') },
              { key: 'crons', label: t('任务与自动化', 'Tasks & Auto') },
              { key: 'security', label: t('安全防护', 'Security') },
              { key: 'logcenter', label: t('日志与审计', 'Logs & Audits') },
            ]}
          />
          {activeTab === 'crons' && (
            <HeroTabs
              variant="secondary"
              value={taskSub}
              onChange={(k) => setTaskSub(k as typeof taskSub)}
              items={[
                { key: 'crons', label: t('计划任务', 'Cron Jobs') },
                { key: 'automation', label: t('自动化规则', 'Automation Rules') },
              ]}
            />
          )}
          {activeTab === 'logcenter' && (
            <HeroTabs
              variant="secondary"
              value={logKind}
              onChange={(k) => setLogKind(k as typeof logKind)}
              items={[
                { key: 'system', label: t('系统日志', 'System Logs') },
                { key: 'audit', label: t('API 审计', 'API Audits') },
                ...(!isViewer ? [{ key: 'recordings', label: t('SSH 录像', 'SSH Replay') }] : []),
              ]}
            />
          )}
        </div>
      </PageToolbar>

      <Suspense fallback={<SubViewLoadingSkeleton />}>
        {activeTab === 'uptime' && (
          <MonitorsView
            toast={toast}
            role={role}
            embeddedGroup="all"
            initialSub={rawTab === 'alerts' ? 'rules' : undefined}
          />
        )}
        {activeTab === 'backups' && <BackupsView toast={toast} role={role} embedded />}
        {activeTab === 'crons' && taskSub === 'crons' && <CronsView toast={toast} role={role} embedded />}
        {activeTab === 'crons' && taskSub === 'automation' && (
          <AutomationDomainsPanel mode="automation" toast={toast} isViewer={isViewer} />
        )}
        {activeTab === 'security' && (
          <AuditsView toast={toast} role={role} onAskAI={onAskAI} embedded embeddedMode="security" />
        )}
        {activeTab === 'logcenter' && logKind === 'system' && <LogCenter toast={toast} role={role} />}
        {activeTab === 'logcenter' && logKind !== 'system' && (
          <AuditsView
            toast={toast}
            role={role}
            onAskAI={onAskAI}
            embedded
            embeddedMode="audit"
            auditKind={logKind === 'recordings' ? 'recordings' : 'audit'}
          />
        )}
      </Suspense>
    </PageShell>
  )
}
