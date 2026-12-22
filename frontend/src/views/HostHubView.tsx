import { Suspense, lazy, useEffect } from 'react'
import { Spinner } from '@heroui/react'
import { useI18n } from '../lib/i18n'
import { useHashTab } from '../lib/nav'
import { HeroTabs, PageShell, PageToolbar } from '../components/UiPrimitives'

const ProcessesView = lazy(() => import('./ProcessesView').then((m) => ({ default: m.ProcessesView })))
const DisksView = lazy(() => import('./DisksView').then((m) => ({ default: m.DisksView })))
const HostSystemView = lazy(() => import('./HostSystemView').then((m) => ({ default: m.HostSystemView })))

export function HostHubView({
  toast,
  role = 'admin',
}: {
  toast: (m: string, err?: boolean) => void
  role?: 'admin' | 'viewer'
}) {
  const { t } = useI18n()
  const isViewer = role === 'viewer'
  const [tab, setTab] = useHashTab<'procs' | 'disks' | 'system' | 'logs'>('procs', [
    'procs',
    'disks',
    'system',
    'logs',
  ])

  useEffect(() => {
    if (isViewer && tab === 'system') {
      setTab('procs')
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isViewer, tab])

  const fallback = (
    <div className="flex items-center gap-2 mono text-[12px] text-[var(--text-subtle)] p-6">
      <Spinner size="sm" color="current" />
      <span>{t('加载中...', 'Loading...')}</span>
    </div>
  )

  return (
    <PageShell>
      <PageToolbar>
        <HeroTabs
          value={tab}
          onChange={(k) => setTab(k as typeof tab)}
          items={[
            { key: 'procs', label: t('进程与服务', 'Processes') },
            { key: 'disks', label: t('磁盘与挂载', 'Disks') },
            ...(!isViewer ? [{ key: 'system', label: t('系统与内核', 'System') }] : []),
            { key: 'logs', label: t('日志中心', 'Logs') },
          ]}
        />
      </PageToolbar>

      <Suspense fallback={fallback}>
        {tab === 'procs' && <ProcessesView toast={toast} role={role} embeddedMode="procs" />}
        {tab === 'disks' && <DisksView toast={toast} role={role} embedded />}
        {tab === 'system' && !isViewer && <HostSystemView toast={toast} embedded />}
        {tab === 'logs' && <ProcessesView toast={toast} role={role} embeddedMode="logs" />}
      </Suspense>
    </PageShell>
  )
}
