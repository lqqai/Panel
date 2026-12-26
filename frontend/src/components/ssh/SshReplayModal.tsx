import { useEffect, useRef, useState } from 'react'
import { Button } from '@heroui/react'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import { Download, Pause, Play } from 'lucide-react'
import { api, downloadURL } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { Modal } from '../UiPrimitives'

interface RecordingData {
  id: string
  target: string
  username: string
  cols: number
  rows: number
  duration_ms: number
  events: [number, string, string][]
}

export function SshReplayModal({
  recordingId,
  onClose,
}: {
  recordingId: string
  onClose: () => void
}) {
  const { t } = useI18n()
  const hostRef = useRef<HTMLDivElement | null>(null)
  const termRef = useRef<Terminal | null>(null)
  const timerRef = useRef<number | null>(null)
  const idxRef = useRef(0)
  const [data, setData] = useState<RecordingData | null>(null)
  const [playing, setPlaying] = useState(false)
  const [speed, setSpeed] = useState<1 | 2 | 4>(1)
  const [cursor, setCursor] = useState(0)

  useEffect(() => {
    let alive = true
    api<RecordingData>(`/api/v1/security/ssh-recordings/${recordingId}`, { nodeId: 'local' })
      .then((res) => {
        if (!alive) return
        setData(res)
      })
      .catch(() => {})
    return () => {
      alive = false
    }
  }, [recordingId])

  useEffect(() => {
    if (!hostRef.current || !data) return
    const term = new Terminal({
      convertEol: true,
      disableStdin: true,
      fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace',
      fontSize: 12,
      cols: data.cols || 80,
      rows: data.rows || 24,
      theme: { background: '#111214', foreground: '#e5e7eb' },
    })
    const fit = new FitAddon()
    term.loadAddon(fit)
    term.open(hostRef.current)
    fit.fit()
    termRef.current = term
    idxRef.current = 0
    setCursor(0)
    setPlaying(true)
    return () => {
      if (timerRef.current) window.clearTimeout(timerRef.current)
      term.dispose()
      termRef.current = null
    }
  }, [data])

  useEffect(() => {
    if (!playing || !data || !termRef.current) return
    const events = data.events || []
    const step = () => {
      const i = idxRef.current
      if (i >= events.length) {
        setPlaying(false)
        return
      }
      const ev = events[i]
      if (ev[1] === 'o' && typeof ev[2] === 'string') {
        termRef.current?.write(ev[2])
      }
      idxRef.current = i + 1
      setCursor(i + 1)
      if (i + 1 < events.length) {
        const nextDt = Math.max(0, (events[i + 1][0] - ev[0]) * 1000) / speed
        timerRef.current = window.setTimeout(step, Math.min(800, nextDt))
      } else {
        setPlaying(false)
      }
    }
    timerRef.current = window.setTimeout(step, 10)
    return () => {
      if (timerRef.current) window.clearTimeout(timerRef.current)
    }
  }, [playing, data, speed])

  const seekTo = (nextIdx: number) => {
    if (!data || !termRef.current) return
    if (timerRef.current) window.clearTimeout(timerRef.current)
    termRef.current.reset()
    for (let i = 0; i < nextIdx && i < data.events.length; i++) {
      const ev = data.events[i]
      if (ev[1] === 'o' && typeof ev[2] === 'string') {
        termRef.current.write(ev[2])
      }
    }
    idxRef.current = nextIdx
    setCursor(nextIdx)
  }

  const total = data?.events?.length || 0
  return (
    <Modal title={`${t('SSH 会话回放', 'SSH Session Replay')} · ${data?.target || ''}`} onClose={onClose} widthClass="max-w-4xl">
      <div className="space-y-3">
        <div ref={hostRef} className="h-[400px] w-full rounded-xl overflow-hidden bg-[#111214] p-2 border border-[var(--border)]" />
        <div className="flex flex-wrap items-center gap-2">
          <Button
            size="sm"
            variant="primary"
            onPress={() => {
              if (cursor >= total) seekTo(0)
              setPlaying((p) => !p)
            }}
          >
            {playing ? <Pause className="w-3.5 h-3.5" /> : <Play className="w-3.5 h-3.5" />}
            {playing ? t('暂停', 'Pause') : t('播放', 'Play')}
          </Button>
          <input
            type="range"
            min={0}
            max={Math.max(1, total)}
            value={cursor}
            onChange={(e) => seekTo(Number(e.target.value))}
            className="flex-1 min-w-[140px]"
          />
          <span className="mono text-[11px] text-[var(--text-muted)]">
            {cursor}/{total}
          </span>
          <div className="inline-flex rounded-lg border border-[var(--border)] overflow-hidden text-[11px] mono">
            {([1, 2, 4] as const).map((sp) => (
              <button
                key={sp}
                type="button"
                onClick={() => setSpeed(sp)}
                className={`px-2 h-7 cursor-pointer ${speed === sp ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)]' : 'text-[var(--text-muted)]'}`}
              >
                {sp}x
              </button>
            ))}
          </div>
          <a
            href={downloadURL(`/api/v1/security/ssh-recordings/${recordingId}?download=1`, 'local')}
            className="inline-flex items-center gap-1 h-8 px-2.5 rounded-lg border border-[var(--border)] text-[11px] hover:bg-[var(--surface-hover)]"
          >
            <Download className="w-3.5 h-3.5" />
            .cast
          </a>
        </div>
      </div>
    </Modal>
  )
}
