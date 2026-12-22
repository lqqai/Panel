import { Plus, RotateCw, TerminalSquare, X } from 'lucide-react'
import { Button } from '@heroui/react'
import { useI18n } from '../../lib/i18n'
import { XTermPanel } from '../XTermPanel'
import { StatusDot, ViewportCard } from '../UiPrimitives'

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
}) {
  const { t } = useI18n()
  const activeSession = sessions.find((s) => s.key === activeKey) || sessions[0]

  return (
    <ViewportCard
      className="lg:col-span-3 min-h-[380px] lg:min-h-0"
      bodyClassName="flex flex-col overflow-hidden p-2"
      header={
        <div className="flex items-center gap-1.5 w-full min-w-0">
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
        <div className="relative flex-1 min-h-0 flex flex-col">
          {sessions.map((s) => {
            const isActive = activeSession?.key === s.key
            const wsPath = s.hostId
              ? `/ws/v1/ssh/terminal?host_id=${encodeURIComponent(s.hostId)}`
              : '/ws/v1/ssh/terminal'
            return (
              <div
                key={s.key}
                className={isActive ? 'flex-1 min-h-0 flex flex-col' : 'hidden'}
              >
                <XTermPanel
                  wsPath={wsPath}
                  skin={skin}
                  visible={isActive}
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
    </ViewportCard>
  )
}
