import { useEffect, useState } from 'react'
import { Button, Chip } from '@heroui/react'
import { BellOff, Check, RotateCw, Sparkles } from 'lucide-react'
import { api, fmtTime } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { CountryFlag } from '../CountryFlag'
import { NodeSummary } from '../Shell'
import { HeroProgress, HeroTabs } from '../UiPrimitives'
import { XTermPanel } from '../XTermPanel'

interface AlertEventLite {
  id: number
  node_id: string
  level: string
  title: string
  message: string
  created_at: number
}

interface MonitorLite {
  id: string
  name: string
  monitor_type: string
  last_status: string
  last_latency_ms: number
}

export function MobileOpsScreen({
  nodes,
  currentNode,
  onSelectNode,
  isViewer,
  skin,
  onAskAI,
  toast,
}: {
  nodes: NodeSummary[]
  currentNode: string
  onSelectNode: (id: string) => void
  isViewer: boolean
  skin: 'white' | 'black'
  onAskAI?: (prompt: string) => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const [subTab, setSubTab] = useState<'nodes' | 'alerts' | 'ssh'>('nodes')
  const [events, setEvents] = useState<AlertEventLite[]>([])
  const [monitors, setMonitors] = useState<MonitorLite[]>([])
  const [muting, setMuting] = useState(false)
  const [termStatus, setTermStatus] = useState<'connecting' | 'open' | 'closed'>('connecting')
  const [termTick, setTermTick] = useState(0)

  useEffect(() => {
    setTermStatus('connecting')
  }, [currentNode, termTick])

  useEffect(() => {
    if (subTab !== 'alerts') return
    api<AlertEventLite[]>('/api/v1/monitors/events?limit=30', { nodeId: 'local', silentError: true })
      .then((list) => setEvents(list || []))
      .catch(() => {})
    api<MonitorLite[]>('/api/v1/monitors/uptime', { nodeId: 'local', silentError: true })
      .then((list) => setMonitors(list || []))
      .catch(() => {})
  }, [subTab])

  return (
    <div className="flex flex-col h-full min-h-0 gap-3.5 pb-2">
      <div className="shrink-0">
        <HeroTabs
          fullWidth
          value={subTab}
          onChange={(k) => setSubTab(k as 'nodes' | 'alerts' | 'ssh')}
          items={[
            { key: 'nodes', label: `${t('节点', 'Nodes')} (${nodes.length})` },
            { key: 'alerts', label: t('告警', 'Alerts') },
            ...(!isViewer ? [{ key: 'ssh', label: t('终端', 'SSH') }] : []),
          ]}
        />
      </div>

      {subTab === 'nodes' && (
        <div className="flex-1 overflow-y-auto space-y-2.5 pb-4">
          {nodes.map((n) => {
            const online = n.is_local || n.status === 'online'
            const active = n.id === currentNode
            return (
              <div
                key={n.id}
                className={`rounded-2xl bg-[var(--bg-elevated)] border p-4 space-y-3 ${
                  active ? 'border-[var(--border-strong)]' : 'border-[var(--border)]'
                }`}
              >
                <div className="flex items-center justify-between gap-2">
                  <div className="flex items-center gap-2 min-w-0">
                    <span className={`w-2.5 h-2.5 rounded-full shrink-0 ${online ? 'bg-emerald-500' : 'bg-red-500'}`} />
                    {n.country_code && <CountryFlag code={n.country_code} />}
                    <span className="text-[15px] font-semibold truncate">{n.name}</span>
                  </div>
                  <div className="flex items-center gap-1.5 shrink-0">
                    {n.is_local && <Chip size="sm" variant="soft" className="h-5 text-[10px]">MASTER</Chip>}
                    {active && <Chip size="sm" variant="soft" color="success" className="h-5 text-[10px]">{t('当前', 'Active')}</Chip>}
                  </div>
                </div>

                {online && (
                  <div className="grid grid-cols-2 gap-3 text-[11.5px] mono">
                    <div className="space-y-1">
                      <div className="flex justify-between text-[var(--text-subtle)]">
                        <span>CPU</span>
                        <span>{(n.cpu_pct ?? 0).toFixed(1)}%</span>
                      </div>
                      <HeroProgress value={n.cpu_pct ?? 0} ariaLabel={`${n.name} CPU`} />
                    </div>
                    <div className="space-y-1">
                      <div className="flex justify-between text-[var(--text-subtle)]">
                        <span>RAM</span>
                        <span>{(n.mem_pct ?? 0).toFixed(1)}%</span>
                      </div>
                      <HeroProgress value={n.mem_pct ?? 0} ariaLabel={`${n.name} RAM`} />
                    </div>
                  </div>
                )}

                <div className="flex items-center justify-between gap-2 pt-2 border-t border-[var(--border)]">
                  <span className="mono text-[11.5px] text-[var(--text-subtle)] truncate">
                    {n.agent_version || '-'}
                  </span>
                  <Button
                    size="sm"
                    variant={active ? 'outline' : 'primary'}
                    isDisabled={active}
                    className="h-9 px-3.5 rounded-xl shrink-0"
                    onPress={() => onSelectNode(n.id)}
                  >
                    {active ? <Check className="w-3.5 h-3.5" /> : null}
                    {active ? t('管理中', 'Selected') : t('切换到此节点', 'Switch')}
                  </Button>
                </div>
              </div>
            )
          })}
        </div>
      )}

      {subTab === 'alerts' && (
        <div className="flex-1 overflow-y-auto space-y-3 pb-4">
          {!isViewer && (
            <Button
              size="sm"
              variant="outline"
              isDisabled={muting}
              className="w-full h-11 rounded-xl justify-center"
              onPress={async () => {
                setMuting(true)
                try {
                  await api('/api/v1/monitors/silences', {
                    method: 'POST',
                    nodeId: 'local',
                    body: JSON.stringify({ node_id: currentNode, duration_minutes: 60, reason: 'mobile-mute' }),
                  })
                  toast(t('已为当前节点开启 1 小时免打扰', 'Muted current node for 1 hour'))
                } finally {
                  setMuting(false)
                }
              }}
            >
              <BellOff className="w-4 h-4" />
              {t('当前节点免打扰 1 小时', 'Mute This Node for 1h')}
            </Button>
          )}

          {monitors.length > 0 && (
            <div className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] divide-y divide-[var(--border)] overflow-hidden">
              {monitors.map((m) => (
                <div key={m.id} className="min-h-[50px] px-4 py-2.5 flex items-center justify-between gap-2 text-[13.5px]">
                  <div className="flex items-center gap-2.5 min-w-0">
                    <span className={`w-2 h-2 rounded-full shrink-0 ${m.last_status === 'up' ? 'bg-emerald-500' : 'bg-red-500'}`} />
                    <span className="font-medium truncate">{m.name}</span>
                  </div>
                  <span className="mono text-[12px] text-[var(--text-subtle)] shrink-0">{m.last_latency_ms}ms</span>
                </div>
              ))}
            </div>
          )}

          <div className="space-y-2">
            {events.length === 0 ? (
              <div className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] px-4 py-10 text-center text-[13px] text-[var(--text-subtle)]">
                {t('暂无告警事件', 'No alert events')}
              </div>
            ) : (
              events.map((ev) => (
                <div key={ev.id} className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] p-4 space-y-2">
                  <div className="flex items-center justify-between gap-2 text-[11px] mono text-[var(--text-subtle)]">
                    <span className={ev.level === 'recovery' ? 'text-emerald-600 dark:text-emerald-400' : 'text-amber-600 dark:text-amber-400'}>
                      {ev.level.toUpperCase()} · {ev.node_id}
                    </span>
                    <span>{fmtTime(ev.created_at).slice(5, 16)}</span>
                  </div>
                  <div className="text-[14px] font-semibold">{ev.title}</div>
                  <div className="text-[12.5px] text-[var(--text-muted)] break-words leading-relaxed">{ev.message}</div>
                  {!isViewer && ev.level !== 'recovery' && onAskAI && (
                    <Button
                      size="sm"
                      variant="outline"
                      className="h-9 px-3 rounded-xl"
                      onPress={() => onAskAI(t(`请分析这条告警原因并给出处理建议：${ev.title}\n${ev.message}`, `Analyze alert: ${ev.title}\n${ev.message}`))}
                    >
                      <Sparkles className="w-3.5 h-3.5" />
                      {t('AI 分析', 'AI Analyze')}
                    </Button>
                  )}
                </div>
              ))
            )}
          </div>
        </div>
      )}

      {subTab === 'ssh' && !isViewer && (
        <div className="flex-1 min-h-0 flex flex-col rounded-2xl overflow-hidden border border-[var(--border)] bg-[#141416]">
          <div className="shrink-0 h-9 px-3 bg-[#18181b] border-b border-white/10 flex items-center justify-between gap-2 text-[11.5px] text-[#e4e4e7]">
            <span className="inline-flex items-center gap-2 min-w-0">
              <span
                className={`w-2 h-2 rounded-full shrink-0 ${
                  termStatus === 'open'
                    ? 'bg-emerald-500'
                    : termStatus === 'connecting'
                      ? 'bg-amber-500'
                      : 'bg-red-500'
                }`}
              />
              <span className="truncate font-mono">
                {termStatus === 'open'
                  ? t('已连接', 'Connected')
                  : termStatus === 'connecting'
                    ? t('连接中...', 'Connecting...')
                    : t('已断开', 'Disconnected')}
                {' · '}
                {nodes.find((n) => n.id === currentNode)?.name || currentNode}
              </span>
            </span>
            <button
              type="button"
              onClick={() => setTermTick((v) => v + 1)}
              className="shrink-0 h-6 px-2 rounded-md bg-white/10 hover:bg-white/15 active:bg-white/20 text-[#e4e4e7] text-[11px] inline-flex items-center gap-1 cursor-pointer"
            >
              <RotateCw className="w-3 h-3" />
              {t('重连', 'Reconnect')}
            </button>
          </div>
          <XTermPanel
            wsPath="/ws/v1/ssh/terminal"
            skin={skin}
            reconnectKey={`${currentNode}-${termTick}`}
            onStatusChange={setTermStatus}
            className="flex-1 min-h-0"
          />
        </div>
      )}
    </div>
  )
}
