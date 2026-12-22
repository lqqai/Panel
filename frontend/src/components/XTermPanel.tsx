import { useEffect, useRef, useState } from 'react'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import { Keyboard } from 'lucide-react'
import { wsURL } from '../lib/api'
import { useI18n } from '../lib/i18n'

export function XTermPanel({
  wsPath,
  skin = 'black',
  reconnectKey = 0,
  visible = true,
  className = '',
  initialInput = '',
  onInitialSent,
  onStatusChange,
  onSocketReady,
}: {
  wsPath: string
  skin?: 'white' | 'black'
  reconnectKey?: string | number
  visible?: boolean
  className?: string
  initialInput?: string
  onInitialSent?: () => void
  onStatusChange?: (status: 'connecting' | 'open' | 'closed') => void
  onSocketReady?: (send: (data: string) => void) => void
}) {
  const { t } = useI18n()
  const containerRef = useRef<HTMLDivElement>(null)
  const termRef = useRef<Terminal | null>(null)
  const sendRef = useRef<((data: string) => void) | null>(null)
  const syncSizeRef = useRef<(() => void) | null>(null)
  const skinRef = useRef(skin)
  skinRef.current = skin
  const initialRef = useRef(initialInput)
  initialRef.current = initialInput
  const onInitialRef = useRef(onInitialSent)
  onInitialRef.current = onInitialSent
  const onStatusRef = useRef(onStatusChange)
  onStatusRef.current = onStatusChange
  const onSocketReadyRef = useRef(onSocketReady)
  onSocketReadyRef.current = onSocketReady

  const [ctrlArmed, setCtrlArmed] = useState(false)
  const ctrlArmedRef = useRef(false)
  ctrlArmedRef.current = ctrlArmed
  const [barExpanded, setBarExpanded] = useState(false)

  useEffect(() => {
    const container = containerRef.current
    if (!container) return

    const term = new Terminal({
      cursorBlink: true,
      fontSize: 13,
      fontFamily: 'ui-monospace, "Cascadia Code", Consolas, monospace',
      theme: { background: '#141416', foreground: '#e4e4e7', cursor: '#e4e4e7' },
    })
    termRef.current = term
    const fit = new FitAddon()
    term.loadAddon(fit)
    term.open(container)
    fit.fit()
    window.requestAnimationFrame(() => syncSizeRef.current?.())

    onStatusRef.current?.('connecting')
    const ws = new WebSocket(wsURL(wsPath))
    ws.binaryType = 'arraybuffer'
    let disconnectedLogged = false
    const logDisconnect = () => {
      if (disconnectedLogged) return
      disconnectedLogged = true
      term.write('\r\n\x1b[90m[Terminal disconnected]\x1b[0m\r\n')
    }

    const sendRaw = (data: string) => {
      if (ws.readyState === WebSocket.OPEN) {
        ws.send(data)
      }
    }
    sendRef.current = sendRaw

    ws.onopen = () => {
      onStatusRef.current?.('open')
      onSocketReadyRef.current?.(sendRaw)
      window.requestAnimationFrame(() => syncSizeRef.current?.())
      ws.send(JSON.stringify({ type: 'resize', cols: term.cols, rows: term.rows }))
      if (initialRef.current) {
        ws.send(initialRef.current.replace(/[\r\n]+$/g, ''))
        onInitialRef.current?.()
      }
    }
    ws.onmessage = (ev) => {
      if (ev.data instanceof ArrayBuffer) {
        term.write(new Uint8Array(ev.data))
      } else {
        term.write(String(ev.data))
      }
    }
    ws.onclose = () => {
      logDisconnect()
      onStatusRef.current?.('closed')
    }
    ws.onerror = () => {
      logDisconnect()
      onStatusRef.current?.('closed')
    }

    const disp = term.onData((d) => {
      if (ctrlArmedRef.current && d.length === 1) {
        const code = d.toUpperCase().charCodeAt(0)
        if (code >= 64 && code <= 95) {
          sendRaw(String.fromCharCode(code - 64))
          setCtrlArmed(false)
          return
        }
        setCtrlArmed(false)
      }
      sendRaw(d)
    })

    const syncSize = () => {
      try {
        if (!container.offsetParent) return
        fit.fit()
        if (ws.readyState === WebSocket.OPEN) {
          ws.send(JSON.stringify({ type: 'resize', cols: term.cols, rows: term.rows }))
        }
      } catch {
        // ignore transient layout errors
      }
    }
    syncSizeRef.current = syncSize
    const ro = new ResizeObserver(syncSize)
    ro.observe(container)
    window.addEventListener('resize', syncSize)

    return () => {
      syncSizeRef.current = null
      sendRef.current = null
      disp.dispose()
      ro.disconnect()
      window.removeEventListener('resize', syncSize)
      if (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING) {
        ws.close()
      }
      termRef.current = null
      term.dispose()
    }
  }, [wsPath, reconnectKey])

  useEffect(() => {
    if (!visible) return
    const raf = window.requestAnimationFrame(() => {
      syncSizeRef.current?.()
      termRef.current?.focus()
    })
    return () => window.cancelAnimationFrame(raf)
  }, [visible])

  useEffect(() => {
    if (!termRef.current) return
    termRef.current.options.theme = { background: '#141416', foreground: '#e4e4e7', cursor: '#e4e4e7' }
  }, [skin])

  const sendSeq = (seq: string) => {
    sendRef.current?.(seq)
    termRef.current?.focus()
  }

  const pasteFromClipboard = async () => {
    try {
      const txt = await navigator.clipboard.readText()
      if (txt) sendSeq(txt)
    } catch {
      termRef.current?.focus()
    }
  }

  return (
    <div className={`relative flex flex-col w-full h-full min-h-[260px] ${className}`}>
      <div ref={containerRef} className="flex-1 min-h-0 w-full" />

      {/* Desktop tiny toggle button */}
      <button
        type="button"
        onClick={() => setBarExpanded((v) => !v)}
        aria-label={t('快捷按键栏', 'Shortcut keys')}
        className="hidden md:inline-flex items-center gap-1 absolute bottom-2 right-2 z-10 px-2 py-1 rounded-lg bg-[#1c1c1f]/90 border border-white/10 text-[#a1a1aa] hover:text-white text-[11px] font-mono cursor-pointer transition-colors"
      >
        <Keyboard className="w-3.5 h-3.5" />
      </button>

      {/* Mobile always-visible touch shortcut bar (toggleable on desktop) */}
      <div
        className={`${barExpanded ? 'flex' : 'flex md:hidden'} shrink-0 items-center gap-1 px-1.5 py-1.5 pb-safe bg-[#111113] border-t border-white/10 overflow-x-auto no-scrollbar`}
      >
        {[
          { label: 'ESC', onPress: () => sendSeq('\x1b') },
          { label: 'TAB', onPress: () => sendSeq('\t') },
        ].map((k) => (
          <button
            key={k.label}
            type="button"
            onClick={k.onPress}
            className="shrink-0 h-9 px-2 rounded-lg bg-[#1f1f23] active:bg-[#2e2e33] border border-white/10 text-[#e4e4e7] text-[11px] font-mono cursor-pointer"
          >
            {k.label}
          </button>
        ))}
        <button
          type="button"
          onClick={() => {
            setCtrlArmed((v) => !v)
            termRef.current?.focus()
          }}
          className={`shrink-0 h-9 px-2 rounded-lg border text-[11px] font-mono cursor-pointer transition-colors ${
            ctrlArmed
              ? 'bg-[#e4e4e7] text-[#0c0c0d] border-[#e4e4e7] font-semibold'
              : 'bg-[#1f1f23] text-[#e4e4e7] border-white/10'
          }`}
        >
          CTRL
        </button>
        <button
          type="button"
          onClick={() => sendSeq('\x03')}
          className="shrink-0 h-9 px-2 rounded-lg bg-[#1f1f23] active:bg-[#2e2e33] border border-white/10 text-[#fda4af] text-[11px] font-mono cursor-pointer"
        >
          ^C
        </button>
        {[
          { label: '↑', seq: '\x1b[A' },
          { label: '↓', seq: '\x1b[B' },
          { label: '←', seq: '\x1b[D' },
          { label: '→', seq: '\x1b[C' },
        ].map((k) => (
          <button
            key={k.label}
            type="button"
            onClick={() => sendSeq(k.seq)}
            className="flex-1 min-w-[28px] max-w-[36px] h-9 rounded-lg bg-[#1f1f23] active:bg-[#2e2e33] border border-white/10 text-[#e4e4e7] text-[13px] font-mono cursor-pointer flex items-center justify-center"
          >
            {k.label}
          </button>
        ))}
        <button
          type="button"
          onClick={pasteFromClipboard}
          className="shrink-0 h-9 px-2 rounded-lg bg-[#1f1f23] active:bg-[#2e2e33] border border-white/10 text-[#e4e4e7] text-[11px] font-mono cursor-pointer"
        >
          {t('粘贴', 'Paste')}
        </button>
      </div>
    </div>
  )
}
