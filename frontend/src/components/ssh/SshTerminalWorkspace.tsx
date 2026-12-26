import { useState } from 'react'
import { FolderOpen, Plus, Radio, RotateCw, Send, TerminalSquare, X } from 'lucide-react'
import { Button, Input } from '@heroui/react'
import { useI18n } from '../../lib/i18n'
import { XTermPanel } from '../XTermPanel'
import { StatusDot, ViewportCard } from '../UiPrimitives'
import { SshSftpDrawer } from './SshSftpDrawer'

export interface SshTermSession {
  key: string
  hostId: string | null
  title: string
  subtitle: string
  status: 'connecting' | 'open' | 'closed'
  reconnectTick: number
}

export function SshTerminalWorkspace({
  sessions,
  activeKey,
  skin,
  pendingInput,
  onClearPendingInput,
  onSelect,
  onClose,
  onNewLocal,
  onReconnect,
  onStatusChange,
  onSocketReady,
  onBroadcast,
  toast,
}: {
  sessions: SshTermSession[]
  activeKey: string
  skin: 'white' | 'black'
  pendingInput: string
  onClearPendingInput: () => void
  onSelect: (key: string) => void
  onClose: (key: string) => void
  onNewLocal: () => void
  onReconnect: (key: string) => void
  onStatusChange: (key: string, status: 'connecting' | 'open' | 'closed') => void
  onSocketReady: (key: string, send: (data: string) => void) => void
  onBroadcast?: (data: string) => void
  toast?: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const activeSession = sessions.find((s) => s.key === activeKey) || sessions[0]
  const [splitLayout, setSplitLayout] = useState<1 | 2 | 4>(1)
  const [broadcastOn, setBroadcastOn] = useState(false)
  const [broadcastCmd, setBroadcastCmd] = useState('')
  const [sftpOpen, setSftpOpen] = useState(false)

  const visibleKeys = new Set(
    splitLayout === 1
      ? activeSession ? [activeSession.key] : []
      : sessions.slice(0, splitLayout).map((s) => s.key),
  )

  const sendBroadcast = (raw: string) => {
    if (!onBroadcast) return
    onBroadcast(raw)
  }

  return (
    <div className="lg:col-span-3 min-h-[380px] lg:min-h-0 flex flex-col lg:flex-row gap-2.5">
      <ViewportCard
        className="flex-1 min-w-0 min-h-[380px] lg:min-h-0"
        bodyClassName="flex flex-col overflow-hidden p-2 gap-2"
        header={
          <div className="flex flex-wrap items-center gap-1.5 w-full min-w-0">
            <div className="flex items-center gap-1 overflow-x-auto min-w-0 flex-1 pb-0.5">
              {sessions.map((s) => {
                const isActive = activeSession?.key === s.key
                return (
                  <div
                    key={s.key}
                    onClick={() => onSelect(s.key)}
                    className={`group flex items-center gap-1.5 px-2.5 h-7 rounded-lg border text-[11px] mono shrink-0 cursor-pointer transition-colors ${
                      isActive
                        ? 'border-[var(--text)] bg-[var(--surface-2)] text-[var(--text)] font-medium'
                        : 'border-[var(--border)] text-[var(--text-muted)] hover:border-[var(--border-strong)] hover:text-[var(--text)]'
                    }`}
                    title={s.subtitle}
                  >
                    <StatusDot ok={s.status === 'open'} warn={s.status === 'connecting'} />
                    <span className="truncate max-w-[140px]">{s.title}</span>
                    {sessions.length > 1 && (
                      <button
                        type="button"
                        aria-label={t('关闭标签', 'Close tab')}
                        onClick={(e) => {
                          e.stopPropagation()
                          onClose(s.key)
                        }}
                        className="rounded p-0.5 hover:bg-[var(--bg-elevated)] text-[var(--text-subtle)] hover:text-[var(--text)]"
                      >
                        <X className="w-3 h-3" />
                      </button>
                    )}
                  </div>
                )
              })}
            </div>
            <div className="flex items-center gap-1 shrink-0">
              {sessions.length > 1 && (
                <div className="inline-flex rounded-lg border border-[var(--border)] overflow-hidden text-[10.5px] mono">
                  {([1, 2, 4] as const).map((n) => (
                    <button
                      key={n}
                      type="button"
                      onClick={() => setSplitLayout(n)}
                      className={`px-2 h-7 cursor-pointer ${
                        splitLayout === n
                          ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)]'
                          : 'text-[var(--text-muted)] hover:bg-[var(--surface-hover)]'
                      }`}
                    >
                      {n === 1 ? '1' : n === 2 ? '1×2' : '2×2'}
                    </button>
                  ))}
                </div>
              )}
              {sessions.length > 1 && onBroadcast && (
                <Button
                  size="sm"
                  variant={broadcastOn ? 'primary' : 'outline'}
                  aria-label={t('多机群发同步', 'Broadcast input')}
                  onPress={() => setBroadcastOn((v) => !v)}
                >
                  <Radio className="w-3.5 h-3.5" />
                  <span className="hidden sm:inline">{t('群发', 'Sync')}</span>
                </Button>
              )}
              {toast && (
                <Button
                  size="sm"
                  variant={sftpOpen ? 'primary' : 'outline'}
                  aria-label={t('SFTP 文件抽屉', 'SFTP Drawer')}
                  onPress={() => setSftpOpen((v) => !v)}
                >
                  <FolderOpen className="w-3.5 h-3.5" />
                  <span className="hidden sm:inline">SFTP</span>
                </Button>
              )}
              <Button
                size="sm"
                variant="outline"
                isIconOnly
                aria-label={t('新建本机终端标签', 'New local terminal tab')}
                onPress={onNewLocal}
              >
                <Plus className="w-3.5 h-3.5" />
              </Button>
              {activeSession && (
                <Button
                  size="sm"
                  variant="outline"
                  isIconOnly
                  aria-label={t('重连当前标签', 'Reconnect active tab')}
                  onPress={() => onReconnect(activeSession.key)}
                >
                  <RotateCw className="w-3.5 h-3.5" />
                </Button>
              )}
            </div>
          </div>
        }
      >
        {sessions.length === 0 ? (
          <div className="flex-1 flex flex-col items-center justify-center gap-2 text-[var(--text-muted)] text-[12px]">
            <TerminalSquare className="w-6 h-6" />
            <span>{t('点击左侧主机或右上角 + 打开终端标签', 'Select a host or click + to open a terminal tab')}</span>
          </div>
        ) : (
          <div
            className={
              splitLayout > 1
                ? 'relative flex-1 min-h-0 grid grid-cols-1 md:grid-cols-2 gap-2'
                : 'relative flex-1 min-h-0 flex flex-col'
            }
          >
            {sessions.map((s) => {
              const isVisible = visibleKeys.has(s.key)
              const isActive = activeSession?.key === s.key
              const wsPath = s.hostId
                ? `/ws/v1/ssh/terminal?host_id=${encodeURIComponent(s.hostId)}`
                : '/ws/v1/ssh/terminal'
              return (
                <div
                  key={s.key}
                  onClick={() => onSelect(s.key)}
                  className={
                    isVisible
                      ? `min-h-0 flex flex-col ${
                          splitLayout > 1
                            ? `rounded-xl border p-1 ${isActive ? 'border-[var(--text)]' : 'border-[var(--border)]'}`
                            : 'flex-1'
                        }`
                      : 'hidden'
                  }
                >
                  {splitLayout > 1 && (
                    <div className="px-1.5 pb-1 flex items-center justify-between text-[10px] mono text-[var(--text-muted)]">
                      <span className="inline-flex items-center gap-1 truncate">
                        <StatusDot ok={s.status === 'open'} warn={s.status === 'connecting'} />
                        {s.title}
                      </span>
                      <span className="truncate text-[var(--text-subtle)]">{s.subtitle}</span>
                    </div>
                  )}
                  <XTermPanel
                    wsPath={wsPath}
                    skin={skin}
                    visible={isVisible}
                    reconnectKey={`${s.reconnectTick}-${s.hostId || 'local'}`}
                    initialInput={isActive ? pendingInput : ''}
                    onInitialSent={isActive ? onClearPendingInput : undefined}
                    onStatusChange={(st) => onStatusChange(s.key, st)}
                    onSocketReady={(send) => onSocketReady(s.key, send)}
                    className="flex-1 min-h-0"
                  />
                </div>
              )
            })}
          </div>
        )}

        {broadcastOn && sessions.length > 1 && onBroadcast && (
          <form
            className="shrink-0 flex items-center gap-2 pt-1 border-t border-[var(--border)]"
            onSubmit={(e) => {
              e.preventDefault()
              if (!broadcastCmd.trim()) return
              sendBroadcast(broadcastCmd + '\r')
              setBroadcastCmd('')
            }}
          >
            <span className="text-[10.5px] mono text-[var(--text-muted)] shrink-0">
              {t('群发至 {n} 台:', 'Sync ({n}):', { n: sessions.filter((s) => s.status === 'open').length })}
            </span>
            <Input
              className="mono h-7 flex-1 text-[11px]"
              placeholder={t('输入命令回车同步发送至全部已连接终端...', 'Command to broadcast to all open terminals...')}
              value={broadcastCmd}
              onChange={(e) => setBroadcastCmd(e.target.value)}
            />
            <Button size="sm" variant="outline" onPress={() => sendBroadcast('\x03')}>
              Ctrl+C
            </Button>
            <Button size="sm" variant="primary" type="submit">
              <Send className="w-3 h-3" />
              {t('发送', 'Send')}
            </Button>
          </form>
        )}
      </ViewportCard>

      {sftpOpen && toast && (
        <SshSftpDrawer onClose={() => setSftpOpen(false)} toast={toast} />
      )}
    </div>
  )
}
