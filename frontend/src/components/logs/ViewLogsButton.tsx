import { Button } from '@heroui/react'
import { ScrollText } from 'lucide-react'
import { useI18n } from '../../lib/i18n'
import { LOG_TAB, buildAlertLogLink, type AlertLike } from './logUtils'

/** Navigates to a log center deep link (e.g. '#/monitors?tab=logcenter&node=...'). */
export function openLogCenter(hash: string) {
  if (typeof window === 'undefined') return
  window.history.pushState(null, '', hash)
  window.dispatchEvent(new HashChangeEvent('hashchange'))
  setTimeout(() => {
    window.dispatchEvent(new CustomEvent('panel:switch-tab', { detail: { navKey: 'monitors', tab: LOG_TAB } }))
  }, 20)
}

/** "View logs" action for an alert event: opens the log center scoped to the alert's node, source and time window. */
export function ViewLogsButton({ event, className = '' }: { event: AlertLike; className?: string }) {
  const { t } = useI18n()
  return (
    <Button
      size="sm"
      variant="outline"
      className={className}
      aria-label={t('查看该告警对应的日志', 'View logs for this alert')}
      onPress={() => openLogCenter(buildAlertLogLink(event))}
    >
      <ScrollText className="w-3.5 h-3.5" />
      {t('查看日志', 'View Logs')}
    </Button>
  )
}
