import { useState } from 'react'
import { Button } from '@heroui/react'
import { RefreshCw } from 'lucide-react'
import { useI18n } from '../../lib/i18n'
import { HeroTabs } from '../UiPrimitives'
import { CostOverview } from './CostOverview'
import { CostRenewalCalendar } from './CostRenewalCalendar'
import { CostTrafficSection, CostWasteSection } from './CostTrafficWaste'

type Sub = 'overview' | 'calendar' | 'usage'

/** Fleet「成本报表」Tab：费用趋势与分摊、续费日历、流量对比与浪费提示。 */
export function CostReportTab({ toast, isViewer }: { toast: (m: string, err?: boolean) => void; isViewer: boolean }) {
  const { t } = useI18n()
  const [sub, setSub] = useState<Sub>('overview')
  const [reloadKey, setReloadKey] = useState(0)

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <HeroTabs
          variant="secondary"
          value={sub}
          onChange={(v) => setSub(v as Sub)}
          items={[
            { key: 'overview', label: t('费用概览', 'Overview') },
            { key: 'calendar', label: t('续费日历', 'Renewals') },
            { key: 'usage', label: t('流量与浪费', 'Usage & waste') },
          ]}
        />
        <Button size="sm" variant="outline" onPress={() => setReloadKey((k) => k + 1)}>
          <RefreshCw className="w-3.5 h-3.5 mr-1" />
          {t('刷新', 'Refresh')}
        </Button>
      </div>
      {sub === 'overview' && <CostOverview reloadKey={reloadKey} />}
      {sub === 'calendar' && <CostRenewalCalendar toast={toast} isViewer={isViewer} reloadKey={reloadKey} />}
      {sub === 'usage' && (
        <div className="space-y-4">
          <CostTrafficSection reloadKey={reloadKey} />
          <CostWasteSection toast={toast} isViewer={isViewer} reloadKey={reloadKey} />
        </div>
      )}
    </div>
  )
}
