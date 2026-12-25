import { useCallback, useEffect, useState } from 'react'
import { Button, Chip, Input, Label, Spinner, TextArea } from '@heroui/react'
import { Pencil, RefreshCw, Trash2 } from 'lucide-react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroCheckbox, HeroSelect, HeroSwitch, LoadingCard, Modal, ViewportCard } from '../UiPrimitives'
import { CF_WAF_ACTIONS, CF_WAF_TEMPLATES, formatDiffSummary, planHasChanges } from './cfHelpers'
import type { CFLocalWAFRule, CFWAFPlan, CFWAFRule, CFWAFSource } from './cfTypes'

type ConfirmFn = (opts: { title: string; message: string; danger?: boolean; confirmText?: string; onConfirm: () => Promise<void> | void }) => void

export function CloudflareWAFPanel({
  accountId,
  zoneId,
  isViewer,
  toast,
  confirm,
}: {
  accountId: string
  zoneId: string
  isViewer: boolean
  toast: (m: string, err?: boolean) => void
  confirm: ConfirmFn
}) {
  const { t } = useI18n()
  const [sources, setSources] = useState<CFWAFSource[]>([])
  const [localRules, setLocalRules] = useState<CFLocalWAFRule[]>([])
  const [remoteRules, setRemoteRules] = useState<CFWAFRule[]>([])
  const [loading, setLoading] = useState(true)

  const [selectedSources, setSelectedSources] = useState<Record<string, boolean>>({ local: true, ip_blacklist: true, panel_waf: true })
  const [prune, setPrune] = useState(true)
  const [plan, setPlan] = useState<CFWAFPlan | null>(null)
  const [diffing, setDiffing] = useState(false)
  const [syncing, setSyncing] = useState(false)

  const [modalMode, setModalMode] = useState<'local' | 'remote' | null>(null)
  const [editId, setEditId] = useState<string | null>(null)
  const [rAction, setRAction] = useState('block')
  const [rExpr, setRExpr] = useState('')
  const [rDesc, setRDesc] = useState('')
  const [rEnabled, setREnabled] = useState(true)
  const [saving, setSaving] = useState(false)

  const zoneWAFBase = `/api/v1/cloudflare/accounts/${encodeURIComponent(accountId)}/zones/${encodeURIComponent(zoneId)}/waf`

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const [srcs, locals, rem] = await Promise.all([
        api<CFWAFSource[]>('/api/v1/cloudflare/waf/sources', { nodeId: 'local', silentError: true }),
        api<CFLocalWAFRule[]>('/api/v1/cloudflare/waf/local-rules', { nodeId: 'local', silentError: true }),
        api<{ rules: CFWAFRule[] }>(`${zoneWAFBase}/rules`, { nodeId: 'local', silentError: true }),
      ])
      setSources(Array.isArray(srcs) ? srcs : [])
      setLocalRules(Array.isArray(locals) ? locals : [])
      setRemoteRules(rem?.rules || [])
    } catch {
      // keep previous
    } finally {
      setLoading(false)
    }
  }, [zoneWAFBase])

  useEffect(() => {
    void load()
    setPlan(null)
  }, [load])

  const activeSources = Object.entries(selectedSources).filter(([, v]) => v).map(([k]) => k)

  const previewDiff = async () => {
    if (activeSources.length === 0) {
      toast(t('请至少勾选一个规则源', 'Select at least one rule source'), true)
      return
    }
    setDiffing(true)
    try {
      const res = await api<{ plan: CFWAFPlan }>(`${zoneWAFBase}/diff`, {
        method: 'POST',
        nodeId: 'local',
        body: JSON.stringify({ sources: activeSources, prune }),
      })
      setPlan(res.plan)
      toast(t('差异预览已生成：{s}', 'Diff ready: {s}', { s: formatDiffSummary(res.plan) }))
    } catch {
      // handled
    } finally {
      setDiffing(false)
    }
  }

  const applySync = () => {
    if (!plan || !planHasChanges(plan)) return
    confirm({
      title: t('确认同步 WAF 规则到 Cloudflare', 'Sync WAF Rules to Cloudflare'),
      message: t(
        '将对当前 Zone 应用变更 {s}。仅带 panel_ 前缀的托管规则会被清理，手动规则不受影响。',
        'Applies {s} to this zone. Only panel_ managed rules are pruned; manual rules stay untouched.',
        { s: formatDiffSummary(plan) },
      ),
      confirmText: t('确认同步', 'Sync Now'),
      onConfirm: async () => {
        setSyncing(true)
        try {
          await api(`${zoneWAFBase}/sync`, {
            method: 'POST',
            confirm: true,
            nodeId: 'local',
            body: JSON.stringify({ sources: activeSources, prune, plan_hash: plan.hash }),
          })
          toast(t('Cloudflare WAF 规则同步完成', 'WAF rules synced'))
          setPlan(null)
          await load()
        } catch {
          // re-preview if conflicted or failed
          void previewDiff()
        } finally {
          setSyncing(false)
        }
      },
    })
  }

  const openEditor = (mode: 'local' | 'remote', rule?: CFWAFRule | CFLocalWAFRule) => {
    setModalMode(mode)
    setEditId(rule?.id || null)
    setRAction(rule?.action || 'block')
    setRExpr(rule?.expression || '')
    setRDesc(rule?.description || '')
    setREnabled(rule ? rule.enabled : true)
  }

  const saveRule = async () => {
    if (!modalMode || !rExpr.trim()) {
      toast(t('请填写规则表达式', 'Rule expression is required'), true)
      return
    }
    setSaving(true)
    try {
      const body = JSON.stringify({ action: rAction, expression: rExpr.trim(), description: rDesc.trim(), enabled: rEnabled })
      if (modalMode === 'local') {
        await api(editId ? `/api/v1/cloudflare/waf/local-rules/${encodeURIComponent(editId)}` : '/api/v1/cloudflare/waf/local-rules', {
          method: editId ? 'PUT' : 'POST',
          confirm: true,
          nodeId: 'local',
          body,
        })
      } else {
        await api(editId ? `${zoneWAFBase}/rules/${encodeURIComponent(editId)}` : `${zoneWAFBase}/rules`, {
          method: editId ? 'PUT' : 'POST',
          confirm: true,
          nodeId: 'local',
          body,
        })
      }
      toast(t('规则已保存', 'Rule saved'))
      setModalMode(null)
      setPlan(null)
      await load()
    } catch {
      // handled
    } finally {
      setSaving(false)
    }
  }

  if (loading && localRules.length === 0 && remoteRules.length === 0) return <LoadingCard rows={5} />

  return (
    <div className="flex-1 min-h-0 flex flex-col gap-3 overflow-y-auto">
      <div className="panel-surface p-4 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 className="text-[13px] font-semibold">{t('差异预览与规则同步', 'Diff Preview & Rule Sync')}</h3>
            <p className="text-[11px] text-[var(--text-muted)]">
              {t('将面板侧规则源（本地规则 / IP 黑名单 / 本机 WAF）同步到 Cloudflare http_request_firewall_custom。', 'Sync panel rule sources to Cloudflare http_request_firewall_custom.')}
            </p>
          </div>
          <Button size="sm" variant="outline" isIconOnly aria-label={t('刷新', 'Refresh')} onPress={() => void load()}>
            <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
          </Button>
        </div>

        <div className="flex flex-wrap items-center gap-3">
          {sources.map((src) => (
            <HeroCheckbox
              key={src.name}
              checked={Boolean(selectedSources[src.name])}
              onChange={(v) => {
                setSelectedSources((p) => ({ ...p, [src.name]: v }))
                setPlan(null)
              }}
              label={
                <span className="text-[12px]">
                  {src.label} <span className="mono text-[10.5px] text-[var(--text-subtle)]">({src.rules.length})</span>
                </span>
              }
            />
          ))}
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
          <HeroCheckbox
            checked={prune}
            onChange={(v) => { setPrune(v); setPlan(null) }}
            label={<span className="text-[12px]">{t('清理云端已不存在的 panel_ 托管规则（不影响手动规则）', 'Prune removed panel_ managed rules')}</span>}
          />
          {!isViewer && (
            <div className="flex items-center gap-2">
              <Button size="sm" variant="outline" isDisabled={diffing} onPress={() => void previewDiff()}>
                {diffing && <Spinner size="sm" color="current" />}
                {t('预览差异', 'Preview Diff')}
              </Button>
              <Button size="sm" variant="primary" isDisabled={syncing || !planHasChanges(plan)} onPress={applySync}>
                {syncing && <Spinner size="sm" color="current" />}
                {t('确认同步', 'Apply Sync')}
              </Button>
            </div>
          )}
        </div>

        {plan && (
          <div className="rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)] p-3 space-y-2">
            <div className="flex flex-wrap items-center justify-between gap-2 text-[12px]">
              <span className="font-semibold mono tabular-nums">{formatDiffSummary(plan)}</span>
              <span className="mono text-[10.5px] text-[var(--text-subtle)]">hash: {plan.hash.slice(0, 12)}</span>
            </div>
            {plan.changes.filter((c) => c.op !== 'noop').length === 0 ? (
              <div className="text-[11.5px] text-[var(--text-muted)]">{t('云端与面板规则完全一致，无需同步。', 'Remote rules already match the selected sources.')}</div>
            ) : (
              <div className="space-y-1.5 max-h-[220px] overflow-y-auto">
                {plan.changes.filter((c) => c.op !== 'noop').map((c, idx) => {
                  const r = c.desired || c.remote
                  const color = c.op === 'create' ? 'success' : c.op === 'delete' ? 'danger' : 'warning'
                  return (
                    <div key={`${c.op}-${r?.ref || r?.id || idx}`} className="flex flex-wrap items-start gap-2 text-[11.5px] border-b border-[var(--border)] pb-1.5 last:border-b-0">
                      <Chip size="sm" variant="soft" color={color} className="px-1.5 mono uppercase text-[10px]">{c.op}</Chip>
                      <span className="font-medium">{r?.description || r?.ref}</span>
                      <span className="mono text-[10.5px] text-[var(--text-muted)] break-all">{r?.expression}</span>
                    </div>
                  )
                })}
              </div>
            )}
          </div>
        )}
      </div>

      <ViewportCard
        header={
          <div className="flex items-center justify-between gap-2 w-full">
            <span className="text-[12px] font-semibold">{t('面板本地 CF 规则', 'Panel Local CF Rules')} ({localRules.length})</span>
            {!isViewer && (
              <Button size="sm" variant="outline" onPress={() => openEditor('local')}>
                {t('+ 新建本地规则', '+ Local Rule')}
              </Button>
            )}
          </div>
        }
      >
        <div className="table-wrap">
          <table className="panel-table">
            <thead>
              <tr>
                <th>{t('描述', 'Description')}</th>
                <th>{t('动作', 'Action')}</th>
                <th>{t('表达式', 'Expression')}</th>
                <th>{t('启用', 'Enabled')}</th>
                {!isViewer && <th className="text-right">{t('操作', 'Actions')}</th>}
              </tr>
            </thead>
            <tbody>
              {localRules.length === 0 && (
                <tr>
                  <td colSpan={isViewer ? 4 : 5} className="text-center text-[var(--text-subtle)] py-6">{t('暂无本地规则', 'No local CF rules')}</td>
                </tr>
              )}
              {localRules.map((r) => (
                <tr key={r.id}>
                  <td className="text-[12px] font-medium">{r.description || '-'}</td>
                  <td><Chip size="sm" variant="soft" className="px-1.5 mono text-[10.5px]">{r.action}</Chip></td>
                  <td className="mono text-[11px] text-[var(--text-muted)] break-all max-w-[320px]">{r.expression}</td>
                  <td>
                    <HeroSwitch
                      aria-label={t('启用规则', 'Toggle rule')}
                      checked={r.enabled}
                      isDisabled={isViewer}
                      onChange={async (v) => {
                        await api(`/api/v1/cloudflare/waf/local-rules/${encodeURIComponent(r.id)}`, {
                          method: 'PUT',
                          confirm: true,
                          nodeId: 'local',
                          body: JSON.stringify({ ...r, enabled: v }),
                        })
                        setPlan(null)
                        await load()
                      }}
                    />
                  </td>
                  {!isViewer && (
                    <td className="text-right whitespace-nowrap">
                      <div className="inline-flex items-center gap-1">
                        <Button size="sm" variant="outline" isIconOnly aria-label={t('编辑', 'Edit')} onPress={() => openEditor('local', r)}>
                          <Pencil className="w-3.5 h-3.5" />
                        </Button>
                        <Button
                          size="sm"
                          variant="danger-soft"
                          isIconOnly
                          aria-label={t('删除', 'Delete')}
                          onPress={async () => {
                            await api(`/api/v1/cloudflare/waf/local-rules/${encodeURIComponent(r.id)}`, { method: 'DELETE', confirm: true, nodeId: 'local' })
                            setPlan(null)
                            await load()
                          }}
                        >
                          <Trash2 className="w-3.5 h-3.5" />
                        </Button>
                      </div>
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </ViewportCard>

      <ViewportCard
        header={
          <div className="flex items-center justify-between gap-2 w-full">
            <span className="text-[12px] font-semibold">{t('Cloudflare 云端自定义规则', 'Cloudflare Remote Rules')} ({remoteRules.length})</span>
            {!isViewer && (
              <Button size="sm" variant="outline" onPress={() => openEditor('remote')}>
                {t('+ 新建云端规则', '+ Remote Rule')}
              </Button>
            )}
          </div>
        }
      >
        <div className="table-wrap">
          <table className="panel-table">
            <thead>
              <tr>
                <th>{t('描述', 'Description')}</th>
                <th>{t('动作', 'Action')}</th>
                <th>{t('表达式', 'Expression')}</th>
                <th>{t('启用', 'Enabled')}</th>
                {!isViewer && <th className="text-right">{t('操作', 'Actions')}</th>}
              </tr>
            </thead>
            <tbody>
              {remoteRules.length === 0 && (
                <tr>
                  <td colSpan={isViewer ? 4 : 5} className="text-center text-[var(--text-subtle)] py-6">{t('云端暂无自定义规则', 'No remote custom rules')}</td>
                </tr>
              )}
              {remoteRules.map((r) => (
                <tr key={r.id || r.ref}>
                  <td>
                    <div className="text-[12px] font-medium">{r.description || '-'}</div>
                    {r.ref?.startsWith('panel_') && (
                      <Chip size="sm" variant="soft" className="px-1.5 mono text-[9.5px] mt-0.5">{t('托管', 'managed')}</Chip>
                    )}
                  </td>
                  <td><Chip size="sm" variant="soft" className="px-1.5 mono text-[10.5px]">{r.action}</Chip></td>
                  <td className="mono text-[11px] text-[var(--text-muted)] break-all max-w-[320px]">{r.expression}</td>
                  <td>
                    <HeroSwitch
                      aria-label={t('启用云端规则', 'Toggle remote rule')}
                      checked={r.enabled}
                      isDisabled={isViewer || !r.id}
                      onChange={async (v) => {
                        if (!r.id) return
                        await api(`${zoneWAFBase}/rules/${encodeURIComponent(r.id)}`, {
                          method: 'PUT',
                          confirm: true,
                          nodeId: 'local',
                          body: JSON.stringify({ enabled: v }),
                        })
                        await load()
                      }}
                    />
                  </td>
                  {!isViewer && (
                    <td className="text-right whitespace-nowrap">
                      {r.id && (
                        <div className="inline-flex items-center gap-1">
                          <Button size="sm" variant="outline" isIconOnly aria-label={t('编辑', 'Edit')} onPress={() => openEditor('remote', r)}>
                            <Pencil className="w-3.5 h-3.5" />
                          </Button>
                          <Button
                            size="sm"
                            variant="danger-soft"
                            isIconOnly
                            aria-label={t('删除', 'Delete')}
                            onPress={() =>
                              confirm({
                                title: t('删除云端 WAF 规则', 'Delete Remote WAF Rule'),
                                message: t('确定删除规则「{d}」？', 'Delete rule "{d}"?', { d: r.description || r.id || '' }),
                                danger: true,
                                confirmText: t('删除', 'Delete'),
                                onConfirm: async () => {
                                  await api(`${zoneWAFBase}/rules/${encodeURIComponent(r.id || '')}`, { method: 'DELETE', confirm: true, nodeId: 'local' })
                                  await load()
                                },
                              })
                            }
                          >
                            <Trash2 className="w-3.5 h-3.5" />
                          </Button>
                        </div>
                      )}
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </ViewportCard>

      {modalMode && (
        <Modal
          title={
            modalMode === 'local'
              ? editId ? t('编辑本地规则', 'Edit Local Rule') : t('新建本地规则', 'New Local Rule')
              : editId ? t('编辑云端规则', 'Edit Remote Rule') : t('新建云端规则', 'New Remote Rule')
          }
          onClose={() => !saving && setModalMode(null)}
          widthClass="max-w-lg"
        >
          <div className="space-y-3">
            <div className="space-y-1">
              <Label>{t('描述', 'Description')}</Label>
              <Input value={rDesc} onChange={(e) => setRDesc(e.target.value)} placeholder={t('例如：拦截恶意爬虫', 'e.g. Block bad bots')} className="w-full" />
            </div>
            <div className="space-y-1">
              <Label>{t('动作', 'Action')}</Label>
              <HeroSelect value={rAction} onChange={setRAction} options={CF_WAF_ACTIONS.map((a) => ({ value: a.value, label: t(a.zh, a.en) }))} />
            </div>
            <div className="space-y-1">
              <div className="flex flex-wrap items-center justify-between gap-1">
                <Label>{t('表达式 (Cloudflare Wirefilter)', 'Expression (Cloudflare Wirefilter)')}</Label>
                <div className="flex flex-wrap gap-1">
                  {CF_WAF_TEMPLATES.map((tpl) => (
                    <button
                      key={tpl.expr}
                      type="button"
                      className="text-[10.5px] px-1.5 py-0.5 rounded border border-[var(--border)] hover:bg-[var(--surface-2)] text-[var(--text-muted)]"
                      onClick={() => setRExpr(tpl.expr)}
                    >
                      {t(tpl.labelZh, tpl.labelEn)}
                    </button>
                  ))}
                </div>
              </div>
              <TextArea className="mono w-full min-h-[90px] text-[12px]" value={rExpr} onChange={(e) => setRExpr(e.target.value)} />
            </div>
            <HeroCheckbox
              checked={rEnabled}
              onChange={setREnabled}
              label={<span className="text-[12px]">{t('启用规则', 'Rule enabled')}</span>}
            />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" isDisabled={saving} onPress={() => setModalMode(null)}>{t('取消', 'Cancel')}</Button>
              <Button size="sm" variant="primary" isDisabled={saving} onPress={() => void saveRule()}>
                {saving && <Spinner size="sm" color="current" />}
                {t('保存', 'Save')}
              </Button>
            </div>
          </div>
        </Modal>
      )}
    </div>
  )
}
