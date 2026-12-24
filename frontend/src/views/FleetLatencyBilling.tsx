import { useEffect, useMemo, useState } from 'react'
import { Button, Card, Chip, Input, Label } from '@heroui/react'
import { Download, RefreshCw } from 'lucide-react'
import { api, fmtTime } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { HeroSelect } from '../components/UiPrimitives'
import { ZstaticInlineQuickFill } from '../components/monitors/ZstaticNodePicker'

interface PingTarget {
  name: string
  host: string
}

interface PingPoint {
  node_id: string
  node_name: string
  target_name: string
  target_host: string
  latency_ms: number
  loss_pct: number
  ts: number
}

const SERIES_COLORS = ['#2563eb', '#10b981', '#f59e0b', '#ef4444', '#8b5cf6', '#06b6d4', '#ec4899']

export function FleetLatencyTab({ toast, isViewer }: { toast: (m: string, err?: boolean) => void; isViewer: boolean }) {
  const { t } = useI18n()
  const [targets, setTargets] = useState<PingTarget[]>([])
  const [points, setPoints] = useState<PingPoint[]>([])
  const [selectedTarget, setSelectedTarget] = useState('')
  const [hours, setHours] = useState(24)
  const [probing, setProbing] = useState(false)
  const [targetEdit, setTargetEdit] = useState('')
  const [editing, setEditing] = useState(false)

  const load = async (tgt = selectedTarget, h = hours) => {
    try {
      const qs = new URLSearchParams({ hours: String(h) })
      if (tgt) qs.set('target', tgt)
      const res = await api<{ targets: PingTarget[]; points: PingPoint[] }>(`/api/v1/fleet/latency?${qs.toString()}`, { nodeId: 'local' })
      setTargets(res.targets || [])
      setPoints(res.points || [])
      if (!tgt && res.targets && res.targets.length > 0) {
        setSelectedTarget(res.targets[0].name)
      }
    } catch {
      // handled
    }
  }

  useEffect(() => {
    load(selectedTarget, hours)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedTarget, hours])

  const probeNow = async () => {
    setProbing(true)
    try {
      const res = await api<{ recorded: number }>('/api/v1/fleet/latency/probe', { method: 'POST', nodeId: 'local' })
      toast(t(`探测完成，新增 ${res.recorded} 条延迟记录`, `Probe finished: ${res.recorded} points`))
      load(selectedTarget, hours)
    } finally {
      setProbing(false)
    }
  }

  const saveTargets = async () => {
    const list: PingTarget[] = []
    for (const raw of targetEdit.split('\n')) {
      const ln = raw.trim()
      if (!ln) continue
      const [name, host] = ln.includes('=') ? ln.split('=', 2) : [ln, ln]
      if (host.trim()) list.push({ name: name.trim(), host: host.trim() })
    }
    await api('/api/v1/fleet/ping-targets', { method: 'PUT', nodeId: 'local', body: JSON.stringify({ targets: list }) })
    toast(t('探测目标已保存', 'Ping targets saved'))
    setEditing(false)
    load('', hours)
  }

  const filtered = useMemo(
    () => (selectedTarget ? points.filter((p) => p.target_name === selectedTarget) : points),
    [points, selectedTarget],
  )

  const byNode = useMemo(() => {
    const map = new Map<string, { name: string; pts: PingPoint[]; avgMs: number; avgLoss: number }>()
    for (const p of filtered) {
      let entry = map.get(p.node_id)
      if (!entry) {
        entry = { name: p.node_name, pts: [], avgMs: 0, avgLoss: 0 }
        map.set(p.node_id, entry)
      }
      entry.pts.push(p)
    }
    for (const entry of map.values()) {
      const okPts = entry.pts.filter((x) => x.latency_ms > 0)
      entry.avgMs = okPts.length ? okPts.reduce((s, x) => s + x.latency_ms, 0) / okPts.length : 0
      entry.avgLoss = entry.pts.length ? entry.pts.reduce((s, x) => s + x.loss_pct, 0) / entry.pts.length : 0
    }
    return Array.from(map.entries())
  }, [filtered])

  const chart = useMemo(() => {
    if (filtered.length === 0) return null
    const minTs = Math.min(...filtered.map((p) => p.ts))
    const maxTs = Math.max(...filtered.map((p) => p.ts))
    const maxMs = Math.max(20, ...filtered.map((p) => p.latency_ms))
    const w = 680
    const h = 180
    const pad = 24
    const xOf = (ts: number) => (maxTs === minTs ? w / 2 : pad + ((ts - minTs) / (maxTs - minTs)) * (w - pad * 2))
    const yOf = (ms: number) => h - pad - (Math.min(maxMs, Math.max(0, ms)) / maxMs) * (h - pad * 2)
    return { w, h, pad, maxMs, xOf, yOf }
  }, [filtered])

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          {targets.length > 0 && (
            <HeroSelect
              size="sm"
              className="w-56"
              ariaLabel={t('选择探测目标', 'Select ping target')}
              value={selectedTarget}
              onChange={setSelectedTarget}
              options={targets.map((tg) => ({ value: tg.name, label: `${tg.name} (${tg.host})` }))}
            />
          )}
          <HeroSelect
            size="sm"
            className="w-24"
            ariaLabel={t('时间范围', 'Time range')}
            value={String(hours)}
            onChange={(v) => setHours(Number(v) || 24)}
            options={[
              { value: '6', label: '6h' },
              { value: '24', label: '24h' },
              { value: '72', label: '3d' },
              { value: '168', label: '7d' },
            ]}
          />
        </div>
        {!isViewer && (
          <div className="flex gap-1.5">
            <Button
              size="sm"
              variant="outline"
              onPress={() => {
                setTargetEdit(targets.map((x) => `${x.name}=${x.host}`).join('\n'))
                setEditing((v) => !v)
              }}
            >
              {t('管理目标', 'Targets')}
            </Button>
            <Button size="sm" variant="primary" isDisabled={probing} onPress={probeNow}>
              <RefreshCw className={`w-3.5 h-3.5 mr-1 ${probing ? 'animate-spin' : ''}`} />
              {t('立即探测', 'Probe Now')}
            </Button>
          </div>
        )}
      </div>

      {editing && !isViewer && (
        <Card className="panel-card p-3 space-y-2.5">
          <ZstaticInlineQuickFill
            onPick={(picked) => {
              setTargetEdit((prev) => `${prev.trim() ? prev.trim() + '\n' : ''}${picked.name}=${picked.target}`)
            }}
          />
          <Label className="text-[11px]">{t('每行一个目标，格式：名称=IP/域名 或 域名:端口 (自动 TCPing)', 'One target per line: name=host or host:port (auto TCPing)')}</Label>
          <textarea
            className="w-full min-h-[80px] rounded-lg border border-[var(--border)] bg-[var(--surface-2)] p-2 mono text-[11px]"
            value={targetEdit}
            onChange={(e) => setTargetEdit(e.target.value)}
          />
          <div className="flex justify-end gap-1.5">
            <Button size="sm" variant="outline" onPress={() => setEditing(false)}>{t('取消', 'Cancel')}</Button>
            <Button size="sm" variant="primary" onPress={saveTargets}>{t('保存', 'Save')}</Button>
          </div>
        </Card>
      )}

      <Card className="panel-card p-4 space-y-3">
        {!chart ? (
          <div className="text-center text-[12px] text-[var(--text-muted)] py-10">
            {t('暂无延迟采样数据（后台每 3 分钟自动探测一次，也可点击「立即探测」）。', 'No latency samples yet. Background probe runs every 3 min.')}
          </div>
        ) : (
          <div className="overflow-x-auto">
            <svg viewBox={`0 0 ${chart.w} ${chart.h}`} className="w-full min-w-[420px] h-48">
              <line x1={chart.pad} y1={chart.h - chart.pad} x2={chart.w - chart.pad} y2={chart.h - chart.pad} stroke="var(--border)" />
              <line x1={chart.pad} y1={chart.pad} x2={chart.pad} y2={chart.h - chart.pad} stroke="var(--border)" />
              <text x={4} y={chart.pad + 4} fontSize={10} fill="var(--text-subtle)">{chart.maxMs.toFixed(0)}ms</text>
              <text x={4} y={chart.h - chart.pad} fontSize={10} fill="var(--text-subtle)">0</text>
              {byNode.map(([nid, entry], idx) => {
                const color = SERIES_COLORS[idx % SERIES_COLORS.length]
                const d = entry.pts
                  .map((p, i) => `${i === 0 ? 'M' : 'L'} ${chart.xOf(p.ts).toFixed(1)} ${chart.yOf(p.latency_ms).toFixed(1)}`)
                  .join(' ')
                return <path key={nid} d={d} fill="none" stroke={color} strokeWidth={2} />
              })}
            </svg>
          </div>
        )}
        <div className="flex flex-wrap gap-2">
          {byNode.map(([nid, entry], idx) => (
            <Chip key={nid} size="sm" variant="soft" className="mono text-[11px]">
              <span className="inline-block w-2 h-2 rounded-full mr-1" style={{ background: SERIES_COLORS[idx % SERIES_COLORS.length] }} />
              {entry.name}: {entry.avgMs.toFixed(1)}ms · {t('丢包', 'loss')} {entry.avgLoss.toFixed(1)}%
            </Chip>
          ))}
        </div>
      </Card>
    </div>
  )
}

export function FleetBillingTab({ toast, isViewer }: { toast: (m: string, err?: boolean) => void; isViewer: boolean }) {
  const { t } = useI18n()
  const [rates, setRates] = useState<Record<string, string>>({})
  const [expiring, setExpiring] = useState<
    { id: string; name: string; provider: string; node_group: string; expire_at: number; days_left: number; renew_price: number; currency: string; billing_cycle: string }[]
  >([])
  const [totals, setTotals] = useState<{ monthly: number; annual: number }>({ monthly: 0, annual: 0 })
  const [syncing, setSyncing] = useState(false)

  const load = async () => {
    try {
      const [fx, sum] = await Promise.all([
        api<{ rates: Record<string, number> }>('/api/v1/nodes/assets/fx-rates', { nodeId: 'local' }),
        api<{
          total_monthly_cny: number
          total_annual_cny: number
          expiring_nodes: typeof expiring
        }>('/api/v1/nodes/assets/summary', { nodeId: 'local' }),
      ])
      const strRates: Record<string, string> = {}
      for (const [k, v] of Object.entries(fx.rates || {})) strRates[k] = String(v)
      setRates(strRates)
      setExpiring(sum.expiring_nodes || [])
      setTotals({ monthly: sum.total_monthly_cny || 0, annual: sum.total_annual_cny || 0 })
    } catch {
      // handled
    }
  }

  useEffect(() => {
    load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const saveRates = async () => {
    const parsed: Record<string, number> = {}
    for (const [k, v] of Object.entries(rates)) {
      const n = parseFloat(v)
      if (Number.isFinite(n) && n > 0) parsed[k] = n
    }
    await api('/api/v1/nodes/assets/fx-rates', { method: 'PUT', nodeId: 'local', body: JSON.stringify({ rates: parsed }) })
    toast(t('汇率已保存并重算月费', 'FX rates saved'))
    load()
  }

  const syncRates = async () => {
    setSyncing(true)
    try {
      await api('/api/v1/nodes/assets/fx-rates/sync', { method: 'POST', nodeId: 'local' })
      toast(t('已同步最新实时汇率', 'Live FX rates synced'))
      load()
    } finally {
      setSyncing(false)
    }
  }

  return (
    <div className="space-y-3">
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
        <Card className="panel-card p-3.5">
          <div className="text-[11px] text-[var(--text-muted)]">{t('折算月费 (CNY)', 'Monthly (CNY)')}</div>
          <div className="text-[20px] font-semibold mono mt-1">¥{totals.monthly.toFixed(2)}</div>
        </Card>
        <Card className="panel-card p-3.5">
          <div className="text-[11px] text-[var(--text-muted)]">{t('折算年费 (CNY)', 'Annual (CNY)')}</div>
          <div className="text-[20px] font-semibold mono mt-1">¥{totals.annual.toFixed(2)}</div>
        </Card>
        <Card className="panel-card p-3.5 flex items-center justify-between">
          <div>
            <div className="text-[11px] text-[var(--text-muted)]">{t('导出资产报表', 'Export Billing')}</div>
            <div className="text-[12px] mt-1">{t('包含费用、到期、流量与分组', 'CSV with costs, expiry & quota')}</div>
          </div>
          <Button
            size="sm"
            variant="outline"
            onPress={() => {
              window.open('/api/v1/nodes/assets/export.csv', '_blank', 'noopener,noreferrer')
            }}
          >
            <Download className="w-3.5 h-3.5 mr-1" />
            CSV
          </Button>
        </Card>
      </div>

      {!isViewer && (
        <Card className="panel-card p-4 space-y-2.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="font-semibold text-[12px]">{t('折算汇率（1 外币 = ? CNY）', 'FX Rates (1 Unit → CNY)')}</span>
            <div className="flex gap-1.5">
              <Button size="sm" variant="outline" isDisabled={syncing} onPress={syncRates}>
                <RefreshCw className={`w-3.5 h-3.5 mr-1 ${syncing ? 'animate-spin' : ''}`} />
                {t('同步实时汇率', 'Sync Live FX')}
              </Button>
              <Button size="sm" variant="primary" onPress={saveRates}>{t('保存', 'Save')}</Button>
            </div>
          </div>
          <div className="grid grid-cols-2 sm:grid-cols-5 gap-2">
            {['USD', 'EUR', 'GBP', 'HKD', 'JPY'].map((cc) => (
              <div key={cc}>
                <Label className="text-[10px] text-[var(--text-subtle)] block mb-0.5">{cc}</Label>
                <Input
                  type="number"
                  step="0.001"
                  className="mono h-8 w-full"
                  value={rates[cc] || ''}
                  onChange={(e) => setRates({ ...rates, [cc]: e.target.value })}
                />
              </div>
            ))}
          </div>
        </Card>
      )}

      <Card className="panel-card p-4 space-y-2">
        <div className="font-semibold text-[12px]">{t('续费日历（即将到期 / 已过期）', 'Renewal Calendar')}</div>
        <div className="space-y-1.5">
          {expiring.map((n) => (
            <div key={n.id} className="panel-surface p-2.5 rounded-lg flex flex-wrap items-center justify-between gap-2 text-[12px]">
              <div className="flex items-center gap-2">
                <Chip size="sm" variant="soft" color={n.days_left < 0 ? 'danger' : n.days_left <= 7 ? 'warning' : 'default'} className="mono text-[10px]">
                  {n.days_left < 0 ? t(`超期 ${-n.days_left}d`, `-${-n.days_left}d`) : `${n.days_left}d`}
                </Chip>
                <span className="font-medium">{n.name}</span>
                {n.provider && <span className="text-[11px] text-[var(--text-muted)]">{n.provider}</span>}
              </div>
              <div className="mono text-[11px] text-[var(--text-muted)]">
                {fmtTime(n.expire_at).slice(0, 10)} · {n.renew_price} {n.currency}/{n.billing_cycle}
              </div>
            </div>
          ))}
          {expiring.length === 0 && (
            <div className="text-center text-[12px] text-[var(--text-muted)] py-6">
              {t('近期暂无需要续费的节点', 'No upcoming renewals')}
            </div>
          )}
        </div>
      </Card>
    </div>
  )
}
