import { useEffect, useState } from 'react'
import { api, fmtBytes } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroTabs, Modal } from '../UiPrimitives'

interface MetricPt {
  ts: number
  cpu_pct: number
  mem_used_bytes: number
  mem_limit_bytes: number
  mem_pct: number
  net_rx_bytes: number
  net_tx_bytes: number
}

function MiniChart({
  title,
  points,
  getValue,
  maxHint,
  unit,
  color,
}: {
  title: string
  points: MetricPt[]
  getValue: (p: MetricPt) => number
  maxHint: number
  unit: string
  color: string
}) {
  const vals = points.map(getValue)
  const latest = vals.length > 0 ? vals[vals.length - 1] : 0
  const peak = vals.length > 0 ? Math.max(...vals) : 0
  const maxVal = Math.max(maxHint, peak, 1)
  const w = 560
  const h = 110
  const poly = points
    .map((p, i) => {
      const x = points.length <= 1 ? w : (i / (points.length - 1)) * w
      const y = h - (getValue(p) / maxVal) * (h - 10) - 5
      return `${x.toFixed(1)},${y.toFixed(1)}`
    })
    .join(' ')

  return (
    <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-3 space-y-2">
      <div className="flex items-center justify-between text-[12px]">
        <span className="font-semibold">{title}</span>
        <span className="mono text-[11px] text-[var(--text-muted)]">
          {latest.toFixed(1)}{unit} / peak {peak.toFixed(1)}{unit}
        </span>
      </div>
      <svg viewBox={`0 0 ${w} ${h}`} className="w-full h-[110px] overflow-visible">
        <line x1="0" y1={h - 5} x2={w} y2={h - 5} stroke="var(--border)" strokeWidth="1" />
        <line x1="0" y1={h / 2} x2={w} y2={h / 2} stroke="var(--border)" strokeDasharray="3 3" strokeWidth="1" />
        {points.length > 1 && <polyline fill="none" stroke={color} strokeWidth="2" points={poly} />}
      </svg>
    </div>
  )
}

export function ContainerMetricsModal({
  container,
  onClose,
}: {
  container: { id: string; name: string }
  onClose: () => void
}) {
  const { t } = useI18n()
  const [hours, setHours] = useState<'6' | '24' | '72'>('24')
  const [items, setItems] = useState<MetricPt[]>([])
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    setLoading(true)
    api<{ items: MetricPt[] }>(`/api/v1/docker/containers/${encodeURIComponent(container.id)}/metrics?hours=${hours}`, { silentError: true })
      .then((res) => setItems(Array.isArray(res?.items) ? res.items : []))
      .catch(() => setItems([]))
      .finally(() => setLoading(false))
  }, [container.id, hours])

  const last = items.length > 0 ? items[items.length - 1] : null

  return (
    <Modal title={`${container.name} · ${t('历史资源曲线', 'Resource History')}`} onClose={onClose} widthClass="max-w-2xl">
      <div className="space-y-3">
        <div className="flex items-center justify-between">
          <HeroTabs
            variant="secondary"
            value={hours}
            onChange={(k) => setHours(k as '6' | '24' | '72')}
            items={[
              { key: '6', label: '6h' },
              { key: '24', label: '24h' },
              { key: '72', label: '72h' },
            ]}
          />
          {last && (
            <span className="mono text-[11px] text-[var(--text-subtle)]">
              {fmtBytes(last.mem_used_bytes)} / {last.mem_limit_bytes > 0 ? fmtBytes(last.mem_limit_bytes) : '∞'}
            </span>
          )}
        </div>

        {loading ? (
          <div className="py-10 text-center text-[12px] text-[var(--text-subtle)]">{t('加载中...', 'Loading...')}</div>
        ) : items.length === 0 ? (
          <div className="py-10 text-center text-[12px] text-[var(--text-subtle)]">
            {t('暂无历史采样点（系统每 60 秒自动采集一次运行中容器指标）', 'No history samples yet (sampled every 60s for running containers).')}
          </div>
        ) : (
          <div className="space-y-3">
            <MiniChart title="CPU %" points={items} getValue={(p) => p.cpu_pct} maxHint={10} unit="%" color="var(--text)" />
            <MiniChart title={t('内存占比 %', 'Memory %')} points={items} getValue={(p) => p.mem_pct} maxHint={100} unit="%" color="#0ea5e9" />
          </div>
        )}
      </div>
    </Modal>
  )
}
