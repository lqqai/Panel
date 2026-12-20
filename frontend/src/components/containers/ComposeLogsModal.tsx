import { useEffect, useRef, useState } from 'react'
import { Button, Input } from '@heroui/react'
import { Sparkles } from 'lucide-react'
import { wsURL } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { AutoScrollPre, Modal } from '../UiPrimitives'

export function ComposeLogsModal({
  stackName,
  onClose,
  onAskAI,
}: {
  stackName: string
  onClose: () => void
  onAskAI?: (prompt: string) => void
}) {
  const { lang, t } = useI18n()
  const [logText, setLogText] = useState('')
  const [filter, setFilter] = useState('')
  const [paused, setPaused] = useState(false)
  const [status, setStatus] = useState<'connecting' | 'live' | 'closed'>('connecting')
  const pausedRef = useRef(paused)
  pausedRef.current = paused
  const bufRef = useRef('')

  useEffect(() => {
    setLogText('')
    bufRef.current = ''
    setStatus('connecting')
    const ws = new WebSocket(wsURL(`/ws/v1/docker/stacks/${encodeURIComponent(stackName)}/logs`))
    ws.onopen = () => setStatus('live')
    ws.onmessage = (ev) => {
      const chunk = String(ev.data || '')
      bufRef.current = (bufRef.current + chunk).slice(-128000)
      if (!pausedRef.current) {
        setLogText(bufRef.current)
      }
    }
    ws.onclose = () => setStatus('closed')
    ws.onerror = () => setStatus('closed')
    return () => ws.close()
  }, [stackName])

  const displayed = filter.trim()
    ? logText
        .split('\n')
        .filter((ln) => ln.toLowerCase().includes(filter.trim().toLowerCase()))
        .join('\n')
    : logText

  return (
    <Modal title={`${t('Compose 实时聚合日志', 'Compose Live Logs')} · ${stackName}`} onClose={onClose} widthClass="max-w-4xl">
      <div className="space-y-2.5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Input
              className="mono h-8 w-52"
              placeholder={t('关键字过滤...', 'Filter logs...')}
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
            />
            <span className="mono text-[11px] text-[var(--text-subtle)] uppercase">{status}</span>
          </div>
          <div className="flex items-center gap-1.5">
            <Button
              size="sm"
              variant="outline"
              onPress={() => {
                const next = !paused
                setPaused(next)
                if (!next) setLogText(bufRef.current)
              }}
            >
              {paused ? t('恢复滚动', 'Resume') : t('暂停', 'Pause')}
            </Button>
            <Button
              size="sm"
              variant="outline"
              onPress={() => {
                bufRef.current = ''
                setLogText('')
              }}
            >
              {t('清空', 'Clear')}
            </Button>
            {onAskAI && (
              <Button
                size="sm"
                variant="outline"
                onPress={() => {
                  onClose()
                  onAskAI(
                    lang === 'en'
                      ? `Analyze these Docker Compose stack "${stackName}" logs for errors:\n${logText.slice(-2500)}`
                      : `分析 Docker Compose 编排 "${stackName}" 的日志异常：\n${logText.slice(-2500)}`,
                  )
                }}
              >
                <Sparkles className="w-3 h-3" /> {t('AI 诊断', 'Ask AI')}
              </Button>
            )}
          </div>
        </div>
        <AutoScrollPre text={displayed || t('等待日志输出...', 'Waiting for logs...')} className="h-[62vh] text-[12px]" />
      </div>
    </Modal>
  )
}
