import { useEffect, useMemo, useState } from 'react'
import { Button, Card, Input, Label } from '@heroui/react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroCheckbox, HeroSelect } from '../UiPrimitives'
import { TrafficBars } from './CostCharts'
import {
  RULE_FIELDS,
  RULE_TITLES,
  describeFinding,
  fmtCNY,
  type CostRules,
  type Severity,
  type TrafficRow,
  type WasteFinding,
} from './costUtils'

interface WasteResp {
  items: WasteFinding[]
  total_saving_cny: number
  median_cny_per_tb: number
  rules: CostRules
}

interface RulesResp {
  rules: CostRules
  defaults: CostRules
  all_rules: string[]
}

function SeverityMark({ s }: { s: Severity }) {
  const cls = s === 'high' ? 'bg-[var(--danger-text)]' : s === 'medium' ? 'bg-[var(--text)]' : 'bg-[var(--text-subtle)] opacity-60'
  return <span className={`inline-block w-2 h-2 rounded-full shrink-0 mt-1.5 ${cls}`} />
}

export function CostTrafficSection({ reloadKey }: { reloadKey: number }) {
  const { t } = useI18n()
  const [rows, setRows] = useState<TrafficRow[]>([])
  const [vendor, setVendor] = useState('__all__')

  useEffect(() => {
    let alive = true
    ;(async () => {
      try {
        const res = await api<{ items: TrafficRow[] }>('/api/v1/fleet/cost/traffic', { nodeId: 'local' })
        if (alive) setRows(res.items || [])
      } catch {
        // handled
      }
    })()
    return () => {
      alive = false
    }
  }, [reloadKey])

  const vendors = useMemo(() => Array.from(new Set(rows.map((r) => r.vendor).filter(Boolean))).sort(), [rows])
  const shown = vendor === '__all__' ? rows : rows.filter((r) => r.vendor === vendor)

  return (
    <Card className="panel-card p-4 space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="font-semibold text-[13px]">{t('流量用量与配额', 'Traffic usage vs quota')}</span>
        {vendors.length > 0 && (
          <HeroSelect
            size="sm"
            className="w-40"
            ariaLabel={t('按商家筛选', 'Filter by vendor')}
            value={vendor}
            onChange={setVendor}
            options={[{ value: '__all__', label: t('全部商家', 'All vendors') }, ...vendors.map((v) => ({ value: v, label: v }))]}
          />
        )}
      </div>
      {shown.length === 0 ? (
        <div className="text-center text-[12px] text-[var(--text-muted)] py-8">{t('暂无节点数据', 'No nodes yet')}</div>
      ) : (
        <TrafficBars rows={shown} />
      )}
    </Card>
  )
}

export function CostWasteSection({ toast, isViewer, reloadKey }: { toast: (m: string, err?: boolean) => void; isViewer: boolean; reloadKey: number }) {
  const { t } = useI18n()
  const [data, setData] = useState<WasteResp | null>(null)
  const [rulesInfo, setRulesInfo] = useState<RulesResp | null>(null)
  const [draft, setDraft] = useState<Record<string, string>>({})
  const [disabled, setDisabled] = useState<string[]>([])
  const [editing, setEditing] = useState(false)
  const [saving, setSaving] = useState(false)
  const [tick, setTick] = useState(0)

  useEffect(() => {
    let alive = true
    ;(async () => {
      try {
        const [w, r] = await Promise.all([
          api<WasteResp>('/api/v1/fleet/cost/waste', { nodeId: 'local' }),
          api<RulesResp>('/api/v1/fleet/cost/rules', { nodeId: 'local' }),
        ])
        if (!alive) return
        setData(w)
        setRulesInfo(r)
        const d: Record<string, string> = {}
        for (const f of RULE_FIELDS) d[f.key] = String(r.rules[f.key])
        setDraft(d)
        setDisabled(r.rules.disabled_rules || [])
      } catch {
        // handled
      }
    })()
    return () => {
      alive = false
    }
  }, [reloadKey, tick])

  const save = async () => {
    const body: Record<string, unknown> = { disabled_rules: disabled }
    for (const f of RULE_FIELDS) {
      const n = parseFloat(draft[f.key])
      if (Number.isFinite(n) && n > 0) body[f.key] = n
    }
    setSaving(true)
    try {
      await api('/api/v1/fleet/cost/rules', { method: 'PUT', nodeId: 'local', body: JSON.stringify(body) })
      toast(t('规则阈值已保存', 'Rule thresholds saved'))
      setEditing(false)
      setTick((x) => x + 1)
    } catch {
      // handled
    } finally {
      setSaving(false)
    }
  }

  const resetDefaults = () => {
    if (!rulesInfo) return
    const d: Record<string, string> = {}
    for (const f of RULE_FIELDS) d[f.key] = String(rulesInfo.defaults[f.key])
    setDraft(d)
    setDisabled([])
  }

  const items = data?.items || []
  const nodesAffected = new Set(items.map((i) => i.node_id)).size

  return (
    <Card className="panel-card p-4 space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <span className="font-semibold text-[13px]">{t('浪费提示与建议', 'Waste hints & suggestions')}</span>
          <div className="text-[11px] text-[var(--text-subtle)] tabular-nums mt-0.5">
            {t('{n} 条提示 · 涉及 {m} 台节点 · 潜在月节省 {s}', '{n} hints · {m} nodes · potential saving {s}/mo', {
              n: items.length,
              m: nodesAffected,
              s: fmtCNY(data?.total_saving_cny),
            })}
          </div>
        </div>
        <Button size="sm" variant="outline" onPress={() => setEditing((v) => !v)}>
          {t('规则阈值', 'Thresholds')}
        </Button>
      </div>

      {editing && rulesInfo && (
        <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/50 p-3 space-y-3">
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
            {RULE_FIELDS.map((f) => (
              <div key={f.key}>
                <Label className="text-[11px] text-[var(--text-muted)] block mb-1">{f.label(t)}</Label>
                <Input
                  type="number"
                  step={f.step}
                  min={0}
                  className="mono h-8 w-full"
                  disabled={isViewer}
                  value={draft[f.key] ?? ''}
                  onChange={(e) => setDraft({ ...draft, [f.key]: e.target.value })}
                />
              </div>
            ))}
          </div>
          <div>
            <div className="text-[11px] text-[var(--text-muted)] mb-1.5">{t('启用的规则', 'Enabled rules')}</div>
            <div className="flex flex-wrap gap-x-4 gap-y-2">
              {rulesInfo.all_rules.map((r) => (
                <HeroCheckbox
                  key={r}
                  checked={!disabled.includes(r)}
                  onChange={(on) => !isViewer && setDisabled((d) => (on ? d.filter((x) => x !== r) : [...d, r]))}
                  label={(RULE_TITLES[r] ? RULE_TITLES[r](t) : r)}
                />
              ))}
            </div>
          </div>
          <p className="text-[11px] text-[var(--text-subtle)] leading-relaxed">
            {t(
              '说明：闲置与离线判定基于最近一次上报的即时指标；低用量判定需要流量周期已过设定进度。当前面板未记录节点硬件规格，“单位性能成本”以闲置规则近似。',
              'Notes: idle/offline checks use the latest reported snapshot; low-traffic checks wait until the cycle has progressed. Hardware specs are not recorded, so unit performance cost is approximated by the idle rule.',
            )}
          </p>
          {!isViewer && (
            <div className="flex justify-end gap-1.5">
              <Button size="sm" variant="outline" onPress={resetDefaults}>
                {t('恢复默认', 'Reset defaults')}
              </Button>
              <Button size="sm" variant="primary" isDisabled={saving} onPress={save}>
                {t('保存', 'Save')}
              </Button>
            </div>
          )}
        </div>
      )}

      {items.length === 0 ? (
        <div className="text-center text-[12px] text-[var(--text-muted)] py-8">{t('当前没有触发任何规则，资产使用状况良好', 'No rules triggered — assets look healthy')}</div>
      ) : (
        <div>
          {items.map((f) => {
            const txt = describeFinding(f, t)
            return (
              <div key={`${f.node_id}-${f.rule}`} className="flex gap-2.5 py-2.5 border-t first:border-t-0 border-[var(--border)]">
                <SeverityMark s={f.severity} />
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-baseline justify-between gap-x-3">
                    <div className="text-[12.5px] font-medium">
                      {f.node_name} <span className="font-normal text-[var(--text-muted)]">· {txt.title}</span>
                    </div>
                    <div className="text-[11px] tabular-nums text-[var(--text-subtle)]">
                      {f.monthly_cny > 0 && <>{t('月费 {v}', 'Monthly {v}', { v: fmtCNY(f.monthly_cny) })}</>}
                      {f.potential_saving_cny > 0 && <span className="ml-2 text-[var(--text)]">{t('可省约 {v}/月', 'save ≈ {v}/mo', { v: fmtCNY(f.potential_saving_cny) })}</span>}
                    </div>
                  </div>
                  <div className="text-[12px] text-[var(--text-muted)] tabular-nums mt-0.5">{txt.detail}</div>
                  <div className="text-[11.5px] text-[var(--text-subtle)] mt-0.5">{t('建议：', 'Suggestion: ')}{txt.advice}</div>
                </div>
              </div>
            )
          })}
        </div>
      )}
    </Card>
  )
}
