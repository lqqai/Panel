import { useEffect, useState } from 'react'
import { Button } from '@heroui/react'
import { Copy, RefreshCw } from 'lucide-react'
import { copyText } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { AutoScrollPre, Modal } from '../UiPrimitives'

/** Read-only log viewer shared by Swarm services and K3s pods. */
export function OrchestratorLogsModal({
  title,
  load,
  onClose,
  extra,
  deps = '',
}: {
  title: string
  load: (tail: number) => Promise<string>
  onClose: () => void
  extra?: React.ReactNode
  /** Changing this string re-fetches (e.g. selected container). */
  deps?: string
}) {
  const { t } = useI18n()
  const [tail, setTail] = useState(200)
  const [text, setText] = useState('')
  const [busy, setBusy] = useState(true)
  const [err, setErr] = useState('')

  const refresh = async () => {
    setBusy(true)
    setErr('')
    try {
      setText(await load(tail))
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }

  useEffect(() => {
    void refresh()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tail, deps])

  return (
    <Modal title={title} onClose={onClose} widthClass="max-w-4xl">
      <div className="space-y-2.5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            {extra}
            {[100, 200, 500, 1000].map((n) => (
              <Button key={n} size="sm" variant={tail === n ? 'primary' : 'outline'} onPress={() => setTail(n)}>
                <span className="tabular-nums">{n}</span>
              </Button>
            ))}
          </div>
          <div className="flex items-center gap-2">
            <Button size="sm" variant="outline" isIconOnly aria-label={t('刷新', 'Refresh')} isDisabled={busy} onPress={() => void refresh()}>
              <RefreshCw className={`w-3.5 h-3.5 ${busy ? 'animate-spin' : ''}`} />
            </Button>
            <Button size="sm" variant="outline" isIconOnly aria-label={t('复制', 'Copy')} onPress={() => void copyText(text)}>
              <Copy className="w-3.5 h-3.5" />
            </Button>
          </div>
        </div>
        {err ? (
          <div className="text-[12px] text-[var(--danger-text)] mono whitespace-pre-wrap break-words">{err}</div>
        ) : (
          <AutoScrollPre text={text || (busy ? t('加载中…', 'Loading…') : t('（无日志）', '(no logs)'))} className="max-h-[60vh] min-h-[240px]" />
        )}
      </div>
    </Modal>
  )
}
