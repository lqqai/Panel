import { useEffect, useRef, useState } from 'react'
import { Button, Input, Label } from '@heroui/react'
import { api, getActiveNodeId } from '../../lib/api'
import { getActiveProfile } from '../../lib/serverProfiles'
import { useI18n } from '../../lib/i18n'
import { HeroCheckbox, HeroSelect, Modal, StatusDot } from '../UiPrimitives'

export type LogExtMode = 'tail' | 'saved' | 'alerts'

interface SavedQuery {
  id: string
  name: string
  query_json: string
  created_by: string
  created_at: number
}

interface LogAlertRule {
  id: string
  name: string
  node_id: string
  pattern: string
  is_regex: boolean
  level_filter: string
  threshold_count: number
  window_sec: number
  enabled: boolean
}

export function LogExtensionsModal({
  mode,
  currentFilters,
  onApplyFilters,
  toast,
  onClose,
}: {
  mode: LogExtMode
  currentFilters: Record<string, unknown>
  onApplyFilters: (q: Record<string, unknown>) => void
  toast: (m: string, err?: boolean) => void
  onClose: () => void
}) {
  const { t } = useI18n()

  // Live Tail state
  const [srcType, setSrcType] = useState('docker')
  const [srcName, setSrcName] = useState('')
  const [tailLines, setTailLines] = useState<string[]>([])
  const [running, setRunning] = useState(false)
  const [paused, setPaused] = useState(false)
  const pausedRef = useRef(false)
  const wsRef = useRef<WebSocket | null>(null)
  const boxRef = useRef<HTMLPreElement | null>(null)

  useEffect(() => {
    pausedRef.current = paused
  }, [paused])

  useEffect(() => {
    return () => {
      if (wsRef.current) {
        wsRef.current.close()
        wsRef.current = null
      }
    }
  }, [])

  const startTail = () => {
    if (wsRef.current) wsRef.current.close()
    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    const params = new URLSearchParams({
      source_type: srcType,
      source: srcName.trim(),
      node_id: getActiveNodeId() || 'local',
    })
    const tok = getActiveProfile()?.token
    if (tok) params.set('token', tok)
    const ws = new WebSocket(`${proto}//${window.location.host}/ws/v1/logs/tail?${params.toString()}`)
    wsRef.current = ws
    setRunning(true)
    ws.onmessage = (ev) => {
      if (pausedRef.current) return
      let line = String(ev.data || '')
      try {
        const parsed = JSON.parse(line) as { level?: string; source?: string; message?: string; error?: string }
        if (parsed.error) {
          line = `[ERROR] ${parsed.error}`
        } else {
          line = `[${parsed.level || 'info'}] ${parsed.source || srcName}: ${parsed.message || ''}`
        }
      } catch {
        // raw line fallback
      }
      setTailLines((prev) => {
        const next = [...prev, line]
        return next.length > 500 ? next.slice(next.length - 500) : next
      })
      if (boxRef.current) {
        boxRef.current.scrollTop = boxRef.current.scrollHeight
      }
    }
    ws.onclose = () => {
      setRunning(false)
    }
    ws.onerror = () => {
      setRunning(false)
    }
  }

  const stopTail = () => {
    if (wsRef.current) {
      wsRef.current.close()
      wsRef.current = null
    }
    setRunning(false)
  }

  // Saved queries state
  const [saved, setSaved] = useState<SavedQuery[]>([])
  const [saveName, setSaveName] = useState('')

  // Alert rules state
  const [rules, setRules] = useState<LogAlertRule[]>([])
  const [rName, setRName] = useState('')
  const [rPattern, setRPattern] = useState('')
  const [rRegex, setRRegex] = useState(false)
  const [rLevel, setRLevel] = useState('error')
  const [rWin, setRWin] = useState('300')
  const [rThresh, setRThresh] = useState('5')

  const loadData = async () => {
    if (mode === 'saved') {
      const list = await api<SavedQuery[]>('/api/v1/logs/saved-queries').catch(() => [])
      setSaved(Array.isArray(list) ? list : [])
    } else if (mode === 'alerts') {
      const list = await api<LogAlertRule[]>('/api/v1/logs/alert-rules').catch(() => [])
      setRules(Array.isArray(list) ? list : [])
    }
  }

  useEffect(() => {
    void loadData()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [mode])

  const title =
    mode === 'tail'
      ? t('实时日志追踪（Live Tail）', 'Live Log Tail')
      : mode === 'saved'
        ? t('已保存的日志查询', 'Saved Log Queries')
        : t('日志关键字告警规则', 'Log Alert Rules')

  return (
    <Modal title={title} onClose={() => { stopTail(); onClose() }} widthClass="max-w-3xl">
      {mode === 'tail' && (
        <div className="space-y-3">
          <div className="flex flex-wrap items-end gap-2">
            <div className="w-36">
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('来源类型', 'Source Type')}</Label>
              <HeroSelect
                size="sm"
                value={srcType}
                onChange={setSrcType}
                options={[
                  { value: 'docker', label: 'Docker' },
                  { value: 'systemd', label: 'systemd' },
                  { value: 'nginx', label: 'Nginx' },
                  { value: 'agent', label: 'Agent' },
                ]}
              />
            </div>
            <div className="flex-1 min-w-[180px]">
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('来源名称 / 路径', 'Source Name / Path')}</Label>
              <Input
                className="h-8 w-full mono"
                value={srcName}
                onChange={(e) => setSrcName(e.target.value)}
                placeholder={srcType === 'nginx' ? '/var/log/nginx/error.log' : srcType === 'systemd' ? 'nginx.service' : 'my-container'}
              />
            </div>
            {!running ? (
              <Button size="sm" variant="primary" onPress={startTail}>{t('开始追踪', 'Start')}</Button>
            ) : (
              <Button size="sm" variant="danger-soft" onPress={stopTail}>{t('停止', 'Stop')}</Button>
            )}
            <Button size="sm" variant="outline" onPress={() => setPaused((p) => !p)}>
              {paused ? t('继续', 'Resume') : t('暂停', 'Pause')}
            </Button>
            <Button size="sm" variant="outline" onPress={() => setTailLines([])}>{t('清空', 'Clear')}</Button>
          </div>
          <div className="flex items-center gap-2 text-[11px] text-[var(--text-subtle)]">
            <StatusDot ok={running} warn={paused} />
            <span>{running ? (paused ? t('已暂停显示', 'Paused') : t('实时连接中', 'Streaming')) : t('未连接', 'Disconnected')}</span>
          </div>
          <pre
            ref={boxRef}
            className="term-log-box p-3 h-[340px] overflow-auto text-[11.5px] leading-relaxed whitespace-pre-wrap break-all"
          >
            {tailLines.length === 0 ? t('选择来源后点击「开始追踪」查看实时日志…', 'Select a source and click Start to stream logs…') : tailLines.join('\n')}
          </pre>
        </div>
      )}

      {mode === 'saved' && (
        <div className="space-y-3">
          <div className="flex gap-2 items-end">
            <div className="flex-1">
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('将当前筛选条件保存为', 'Save current filters as')}</Label>
              <Input className="h-8 w-full" value={saveName} onChange={(e) => setSaveName(e.target.value)} placeholder={t('例如：最近 1h 错误日志', 'e.g. Errors last 1h')} />
            </div>
            <Button
              size="sm"
              variant="primary"
              onPress={async () => {
                if (!saveName.trim()) return
                try {
                  await api('/api/v1/logs/saved-queries', {
                    method: 'POST',
                    body: JSON.stringify({ name: saveName.trim(), query_json: JSON.stringify(currentFilters) }),
                  })
                  setSaveName('')
                  toast(t('查询已保存', 'Query saved'))
                  void loadData()
                } catch (e) {
                  toast((e as Error).message, true)
                }
              }}
            >
              {t('保存当前', 'Save Current')}
            </Button>
          </div>
          <div className="max-h-72 overflow-auto border border-[var(--border)] rounded-xl table-wrap">
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('名称', 'Name')}</th>
                  <th>{t('条件', 'Filters')}</th>
                  <th className="text-right">{t('操作', 'Actions')}</th>
                </tr>
              </thead>
              <tbody>
                {saved.length === 0 ? (
                  <tr><td colSpan={3} className="text-center text-[var(--text-subtle)] py-6">{t('暂无保存的查询', 'No saved queries')}</td></tr>
                ) : saved.map((sq) => (
                  <tr key={sq.id}>
                    <td className="font-medium">{sq.name}</td>
                    <td className="mono text-[11px] text-[var(--text-subtle)] max-w-[300px] truncate">{sq.query_json}</td>
                    <td className="text-right space-x-1 whitespace-nowrap">
                      <Button
                        size="sm"
                        variant="outline"
                        onPress={() => {
                          try {
                            const parsed = JSON.parse(sq.query_json) as Record<string, unknown>
                            onApplyFilters(parsed)
                            toast(t('已加载查询：{name}', 'Loaded query: {name}', { name: sq.name }))
                            onClose()
                          } catch {
                            toast(t('查询条件解析失败', 'Invalid saved query'), true)
                          }
                        }}
                      >
                        {t('加载', 'Load')}
                      </Button>
                      <Button
                        size="sm"
                        variant="danger-soft"
                        onPress={async () => {
                          await api(`/api/v1/logs/saved-queries/${encodeURIComponent(sq.id)}`, { method: 'DELETE' })
                          void loadData()
                        }}
                      >
                        {t('删除', 'Delete')}
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {mode === 'alerts' && (
        <div className="space-y-3">
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-2.5 items-end rounded-xl border border-[var(--border)] bg-[var(--surface)] p-3.5">
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('规则名', 'Rule Name')}</Label>
              <Input className="h-8 w-full" value={rName} onChange={(e) => setRName(e.target.value)} placeholder="502 spike" />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('关键字/正则', 'Pattern')}</Label>
              <Input className="h-8 w-full mono" value={rPattern} onChange={(e) => setRPattern(e.target.value)} placeholder="OOM|502" />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('最低级别', 'Level')}</Label>
              <HeroSelect
                size="sm"
                value={rLevel}
                onChange={setRLevel}
                options={[
                  { value: '', label: t('全部', 'All') },
                  { value: 'warn', label: 'WARN' },
                  { value: 'error', label: 'ERROR' },
                ]}
              />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('窗口秒', 'Window s')}</Label>
              <Input className="h-8 w-full mono" type="number" value={rWin} onChange={(e) => setRWin(e.target.value)} />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('阈值次', 'Threshold')}</Label>
              <Input className="h-8 w-full mono" type="number" value={rThresh} onChange={(e) => setRThresh(e.target.value)} />
            </div>
            <Button
              size="sm"
              variant="primary"
              className="h-8"
              onPress={async () => {
                if (!rName.trim() || !rPattern.trim()) return
                try {
                  await api('/api/v1/logs/alert-rules', {
                    method: 'POST',
                    body: JSON.stringify({
                      name: rName.trim(),
                      node_id: getActiveNodeId() || 'local',
                      pattern: rPattern.trim(),
                      is_regex: rRegex,
                      level_filter: rLevel,
                      window_sec: Number(rWin) || 300,
                      threshold_count: Number(rThresh) || 1,
                    }),
                  })
                  setRName('')
                  setRPattern('')
                  toast(t('日志告警规则已添加', 'Log alert rule created'))
                  void loadData()
                } catch (e) {
                  toast((e as Error).message, true)
                }
              }}
            >
              {t('添加', 'Add')}
            </Button>
            <div className="md:col-span-6">
              <HeroCheckbox checked={rRegex} onChange={setRRegex} label={t('按正则表达式匹配', 'Use Regular Expression')} />
            </div>
          </div>

          <div className="max-h-64 overflow-auto border border-[var(--border)] rounded-xl table-wrap">
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('名称', 'Name')}</th>
                  <th>{t('关键字', 'Pattern')}</th>
                  <th>{t('条件', 'Trigger')}</th>
                  <th>{t('状态', 'Status')}</th>
                  <th className="text-right">{t('操作', 'Actions')}</th>
                </tr>
              </thead>
              <tbody>
                {rules.length === 0 ? (
                  <tr><td colSpan={5} className="text-center text-[var(--text-subtle)] py-6">{t('暂无日志告警规则', 'No log alert rules')}</td></tr>
                ) : rules.map((r) => (
                  <tr key={r.id}>
                    <td className="font-medium">{r.name}</td>
                    <td className="mono text-[12px]">{r.pattern}{r.is_regex ? ' (re)' : ''}</td>
                    <td className="mono text-[11px]">{r.window_sec}s ≥ {r.threshold_count}</td>
                    <td><StatusDot ok={r.enabled} /> {r.enabled ? t('启用', 'On') : t('停用', 'Off')}</td>
                    <td className="text-right">
                      <Button
                        size="sm"
                        variant="danger-soft"
                        onPress={async () => {
                          await api(`/api/v1/logs/alert-rules/${encodeURIComponent(r.id)}`, { method: 'DELETE' })
                          void loadData()
                        }}
                      >
                        {t('删除', 'Delete')}
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </Modal>
  )
}
