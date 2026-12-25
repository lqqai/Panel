import { useCallback, useEffect, useState } from 'react'
import { Button, Chip, Input, Label, Spinner } from '@heroui/react'
import { Cloud, CloudOff, Pencil, RefreshCw, Trash2 } from 'lucide-react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroCheckbox, HeroSelect, HeroSwitch, LoadingCard, Modal, ViewportCard } from '../UiPrimitives'
import { CF_DNS_TYPES, formatTTL, isProxiableType, validateTTL } from './cfHelpers'
import type { CFDNSListResp, CFDNSRecord } from './cfTypes'

type ConfirmFn = (opts: { title: string; message: string; danger?: boolean; confirmText?: string; onConfirm: () => Promise<void> | void }) => void

export function CloudflareDNSPanel({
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
  const [records, setRecords] = useState<CFDNSRecord[]>([])
  const [total, setTotal] = useState(0)
  const [loading, setLoading] = useState(true)
  const [search, setSearch] = useState('')
  const [typeFilter, setTypeFilter] = useState('')
  const [proxiedFilter, setProxiedFilter] = useState('')
  const [selected, setSelected] = useState<Record<string, boolean>>({})
  const [batchBusy, setBatchBusy] = useState(false)

  const [editOpen, setEditOpen] = useState(false)
  const [editId, setEditId] = useState<string | null>(null)
  const [fType, setFType] = useState('A')
  const [fName, setFName] = useState('')
  const [fContent, setFContent] = useState('')
  const [fProxied, setFProxied] = useState(true)
  const [fTTL, setFTTL] = useState('1')
  const [fPriority, setFPriority] = useState('10')
  const [fComment, setFComment] = useState('')
  const [saving, setSaving] = useState(false)

  const [batchModal, setBatchModal] = useState<'ttl' | 'comment' | null>(null)
  const [batchValue, setBatchValue] = useState('')

  const base = `/api/v1/cloudflare/accounts/${encodeURIComponent(accountId)}/zones/${encodeURIComponent(zoneId)}/dns`

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const qs = new URLSearchParams()
      if (search.trim()) qs.set('search', search.trim())
      if (typeFilter) qs.set('type', typeFilter)
      if (proxiedFilter) qs.set('proxied', proxiedFilter)
      const q = qs.toString()
      const res = await api<CFDNSListResp>(`${base}${q ? `?${q}` : ''}`, { nodeId: 'local', silentError: true })
      setRecords(res?.records || [])
      setTotal(res?.total || 0)
      setSelected({})
    } catch {
      setRecords([])
    } finally {
      setLoading(false)
    }
  }, [base, search, typeFilter, proxiedFilter])

  useEffect(() => {
    void load()
  }, [load])

  const selectedIds = Object.entries(selected).filter(([, v]) => v).map(([k]) => k)
  const allChecked = records.length > 0 && selectedIds.length === records.length

  const openCreate = () => {
    setEditId(null)
    setFType('A')
    setFName('')
    setFContent('')
    setFProxied(true)
    setFTTL('1')
    setFPriority('10')
    setFComment('')
    setEditOpen(true)
  }

  const openEdit = (r: CFDNSRecord) => {
    setEditId(r.id)
    setFType(r.type)
    setFName(r.name)
    setFContent(r.content)
    setFProxied(Boolean(r.proxied))
    setFTTL(String(r.ttl || 1))
    setFPriority(String(r.priority ?? 10))
    setFComment(r.comment || '')
    setEditOpen(true)
  }

  const saveRecord = async () => {
    const ttl = validateTTL(fTTL)
    if (ttl === null) {
      toast(t('TTL 须为 1（自动）或 30-86400', 'TTL must be 1 (auto) or 30-86400'), true)
      return
    }
    if (!fName.trim() || !fContent.trim()) {
      toast(t('请填写记录名称和内容', 'Name and content are required'), true)
      return
    }
    const proxiable = isProxiableType(fType)
    const body: Record<string, unknown> = {
      type: fType,
      name: fName.trim(),
      content: fContent.trim(),
      ttl: proxiable && fProxied ? 1 : ttl,
      comment: fComment.trim(),
    }
    if (proxiable) body.proxied = fProxied
    if (fType === 'MX' || fType === 'SRV') body.priority = Number(fPriority) || 10

    setSaving(true)
    try {
      await api(editId ? `${base}/${encodeURIComponent(editId)}` : base, {
        method: editId ? 'PUT' : 'POST',
        confirm: true,
        nodeId: 'local',
        body: JSON.stringify(body),
      })
      toast(editId ? t('DNS 记录已更新', 'DNS record updated') : t('DNS 记录已创建', 'DNS record created'))
      setEditOpen(false)
      await load()
    } catch {
      // handled
    } finally {
      setSaving(false)
    }
  }

  const toggleProxied = async (r: CFDNSRecord, next: boolean) => {
    try {
      await api(`${base}/${encodeURIComponent(r.id)}`, {
        method: 'PUT',
        confirm: true,
        nodeId: 'local',
        body: JSON.stringify({ type: r.type, proxied: next }),
      })
      toast(next ? t('已开启橙云代理', 'Proxy enabled') : t('已切换为仅 DNS', 'Set to DNS only'))
      await load()
    } catch {
      // handled
    }
  }

  const runBatch = async (payload: Record<string, unknown>, okMsg: string) => {
    if (selectedIds.length === 0) return
    setBatchBusy(true)
    try {
      await api(`${base}/batch`, {
        method: 'POST',
        confirm: true,
        nodeId: 'local',
        body: JSON.stringify({ ids: selectedIds, ...payload }),
      })
      toast(okMsg)
      setBatchModal(null)
      await load()
    } catch {
      // handled
    } finally {
      setBatchBusy(false)
    }
  }

  return (
    <div className="flex-1 min-h-0 flex flex-col gap-3">
      <div className="shrink-0 flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <Input
            className="h-8 w-44"
            placeholder={t('搜索名称 / 内容 / 备注…', 'Search name / content…')}
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            aria-label={t('搜索 DNS', 'Search DNS')}
          />
          <HeroSelect
            aria-label={t('类型筛选', 'Record type')}
            className="w-28"
            value={typeFilter}
            onChange={setTypeFilter}
            options={[{ value: '', label: t('全部类型', 'All types') }, ...CF_DNS_TYPES.map((tp) => ({ value: tp, label: tp }))]}
          />
          <HeroSelect
            aria-label={t('代理筛选', 'Proxy filter')}
            className="w-32"
            value={proxiedFilter}
            onChange={setProxiedFilter}
            options={[
              { value: '', label: t('全部状态', 'All proxy') },
              { value: 'true', label: t('已代理（橙云）', 'Proxied') },
              { value: 'false', label: t('仅 DNS', 'DNS only') },
            ]}
          />
        </div>
        <div className="flex items-center gap-2">
          <Button size="sm" variant="outline" isIconOnly aria-label={t('刷新', 'Refresh')} onPress={() => void load()}>
            <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
          </Button>
          {!isViewer && (
            <Button size="sm" variant="primary" onPress={openCreate}>
              {t('+ 添加记录', '+ Add Record')}
            </Button>
          )}
        </div>
      </div>

      {!isViewer && selectedIds.length > 0 && (
        <div className="shrink-0 panel-surface px-3 py-2 flex flex-wrap items-center justify-between gap-2">
          <span className="text-[12px] font-medium tabular-nums">
            {t('已选 {n} 条记录', '{n} selected', { n: selectedIds.length })}
          </span>
          <div className="flex flex-wrap items-center gap-1.5">
            <Button size="sm" variant="outline" isDisabled={batchBusy} onPress={() => void runBatch({ action: 'set_proxied', proxied: true }, t('已批量开启代理', 'Enabled proxy in batch'))}>
              <Cloud className="w-3.5 h-3.5 mr-1" />
              {t('开代理', 'Proxy On')}
            </Button>
            <Button size="sm" variant="outline" isDisabled={batchBusy} onPress={() => void runBatch({ action: 'set_proxied', proxied: false }, t('已批量关闭代理', 'Disabled proxy in batch'))}>
              <CloudOff className="w-3.5 h-3.5 mr-1" />
              {t('仅 DNS', 'DNS Only')}
            </Button>
            <Button size="sm" variant="outline" isDisabled={batchBusy} onPress={() => { setBatchValue('300'); setBatchModal('ttl') }}>
              {t('改 TTL', 'Set TTL')}
            </Button>
            <Button size="sm" variant="outline" isDisabled={batchBusy} onPress={() => { setBatchValue(''); setBatchModal('comment') }}>
              {t('改备注', 'Set Comment')}
            </Button>
            <Button
              size="sm"
              variant="danger-soft"
              isDisabled={batchBusy}
              onPress={() =>
                confirm({
                  title: t('批量删除 DNS 记录', 'Batch Delete DNS Records'),
                  message: t('确定删除选中的 {n} 条 DNS 记录？此操作不可撤销。', 'Delete {n} selected DNS records?', { n: selectedIds.length }),
                  danger: true,
                  confirmText: t('删除', 'Delete'),
                  onConfirm: () => runBatch({ action: 'delete' }, t('已批量删除 {n} 条记录', 'Deleted {n} records', { n: selectedIds.length })),
                })
              }
            >
              {t('批量删除', 'Delete')}
            </Button>
          </div>
        </div>
      )}

      {loading && records.length === 0 ? (
        <LoadingCard rows={5} />
      ) : (
        <ViewportCard header={<span className="text-[12px] font-semibold tabular-nums">{t('DNS 记录', 'DNS Records')} ({records.length}/{total})</span>}>
          <div className="table-wrap">
            <table className="panel-table">
              <thead>
                <tr>
                  {!isViewer && (
                    <th className="w-8">
                      <HeroCheckbox
                        checked={allChecked}
                        onChange={(v) => {
                          const next: Record<string, boolean> = {}
                          if (v) records.forEach((r) => { next[r.id] = true })
                          setSelected(next)
                        }}
                      />
                    </th>
                  )}
                  <th>{t('类型', 'Type')}</th>
                  <th>{t('名称', 'Name')}</th>
                  <th>{t('内容', 'Content')}</th>
                  <th>{t('代理', 'Proxy')}</th>
                  <th>TTL</th>
                  <th>{t('备注', 'Comment')}</th>
                  {!isViewer && <th className="text-right">{t('操作', 'Actions')}</th>}
                </tr>
              </thead>
              <tbody>
                {records.length === 0 && (
                  <tr>
                    <td colSpan={isViewer ? 6 : 8} className="text-center text-[var(--text-subtle)] py-10">
                      {t('暂无匹配记录', 'No matching DNS records')}
                    </td>
                  </tr>
                )}
                {records.map((r) => {
                  const proxiable = isProxiableType(r.type)
                  return (
                    <tr key={r.id}>
                      {!isViewer && (
                        <td>
                          <HeroCheckbox
                            checked={Boolean(selected[r.id])}
                            onChange={(v) => setSelected((prev) => ({ ...prev, [r.id]: v }))}
                          />
                        </td>
                      )}
                      <td>
                        <Chip size="sm" variant="soft" className="px-2 mono text-[10.5px]">{r.type}</Chip>
                      </td>
                      <td className="mono text-[11.5px] break-all">{r.name}</td>
                      <td className="mono text-[11.5px] text-[var(--text-muted)] max-w-[260px] truncate" title={r.content}>{r.content}</td>
                      <td>
                        {proxiable ? (
                          <div className="flex items-center gap-1.5">
                            {!isViewer ? (
                              <HeroSwitch
                                aria-label={t('切换代理状态', 'Toggle proxy')}
                                checked={Boolean(r.proxied)}
                                onChange={(v) => void toggleProxied(r, v)}
                              />
                            ) : (
                              <Chip size="sm" variant="soft" color={r.proxied ? 'warning' : 'default'} className="px-1.5 text-[10px]">
                                {r.proxied ? t('橙云', 'Proxied') : t('灰云', 'DNS')}
                              </Chip>
                            )}
                          </div>
                        ) : (
                          <span className="text-[11px] text-[var(--text-subtle)]">-</span>
                        )}
                      </td>
                      <td className="mono text-[11px] tabular-nums">{formatTTL(r.ttl, t('自动', 'Auto'))}</td>
                      <td className="text-[11px] text-[var(--text-muted)] max-w-[180px] truncate" title={r.comment}>{r.comment || '-'}</td>
                      {!isViewer && (
                        <td className="text-right whitespace-nowrap">
                          <div className="inline-flex items-center gap-1">
                            <Button size="sm" variant="outline" isIconOnly aria-label={t('编辑', 'Edit')} onPress={() => openEdit(r)}>
                              <Pencil className="w-3.5 h-3.5" />
                            </Button>
                            <Button
                              size="sm"
                              variant="danger-soft"
                              isIconOnly
                              aria-label={t('删除', 'Delete')}
                              onPress={() =>
                                confirm({
                                  title: t('删除 DNS 记录', 'Delete DNS Record'),
                                  message: t('确定删除 {type} {name}？', 'Delete {type} {name}?', { type: r.type, name: r.name }),
                                  danger: true,
                                  confirmText: t('删除', 'Delete'),
                                  onConfirm: async () => {
                                    await api(`${base}/${encodeURIComponent(r.id)}`, { method: 'DELETE', confirm: true, nodeId: 'local' })
                                    toast(t('记录已删除', 'Record deleted'))
                                    await load()
                                  },
                                })
                              }
                            >
                              <Trash2 className="w-3.5 h-3.5" />
                            </Button>
                          </div>
                        </td>
                      )}
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        </ViewportCard>
      )}

      {editOpen && (
        <Modal title={editId ? t('编辑 DNS 记录', 'Edit DNS Record') : t('添加 DNS 记录', 'Add DNS Record')} onClose={() => !saving && setEditOpen(false)} widthClass="max-w-lg">
          <div className="space-y-3">
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
              <div className="space-y-1">
                <Label>{t('类型', 'Type')}</Label>
                <HeroSelect value={fType} onChange={setFType} options={CF_DNS_TYPES.map((tp) => ({ value: tp, label: tp }))} />
              </div>
              <div className="space-y-1 sm:col-span-2">
                <Label>{t('名称', 'Name')}</Label>
                <Input value={fName} onChange={(e) => setFName(e.target.value)} placeholder="@ / www" className="mono w-full" />
              </div>
            </div>
            <div className="space-y-1">
              <Label>{t('内容', 'Content')}</Label>
              <Input value={fContent} onChange={(e) => setFContent(e.target.value)} placeholder="1.2.3.4" className="mono w-full" />
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
              <div className="space-y-1">
                <Label>{t('TTL（1 为自动，或 30-86400）', 'TTL (1 = auto, or 30-86400)')}</Label>
                <Input value={fTTL} onChange={(e) => setFTTL(e.target.value)} disabled={isProxiableType(fType) && fProxied} className="mono tabular-nums w-full" />
              </div>
              {(fType === 'MX' || fType === 'SRV') && (
                <div className="space-y-1">
                  <Label>{t('优先级', 'Priority')}</Label>
                  <Input type="number" value={fPriority} onChange={(e) => setFPriority(e.target.value)} className="mono tabular-nums w-full" />
                </div>
              )}
            </div>
            {isProxiableType(fType) && (
              <HeroCheckbox
                checked={fProxied}
                onChange={setFProxied}
                label={<span className="text-[12px]">{t('通过 Cloudflare 代理（橙云，TTL 自动）', 'Proxy through Cloudflare (orange cloud)')}</span>}
              />
            )}
            <div className="space-y-1">
              <Label>{t('备注（可选）', 'Comment (optional)')}</Label>
              <Input value={fComment} onChange={(e) => setFComment(e.target.value)} placeholder={t('用途说明', 'Note')} className="w-full" />
            </div>
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" isDisabled={saving} onPress={() => setEditOpen(false)}>{t('取消', 'Cancel')}</Button>
              <Button size="sm" variant="primary" isDisabled={saving} onPress={() => void saveRecord()}>
                {saving && <Spinner size="sm" color="current" />}
                {t('保存', 'Save')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {batchModal && (
        <Modal
          title={batchModal === 'ttl' ? t('批量修改 TTL', 'Batch Set TTL') : t('批量修改备注', 'Batch Set Comment')}
          onClose={() => !batchBusy && setBatchModal(null)}
          widthClass="max-w-sm"
        >
          <div className="space-y-3">
            <div className="space-y-1">
              <Label>{batchModal === 'ttl' ? t('新 TTL（1=自动，或 30-86400）', 'New TTL (1=auto, or 30-86400)') : t('新备注（留空清除）', 'New comment')}</Label>
              <Input value={batchValue} onChange={(e) => setBatchValue(e.target.value)} className={batchModal === 'ttl' ? 'mono tabular-nums w-full' : 'w-full'} />
            </div>
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" isDisabled={batchBusy} onPress={() => setBatchModal(null)}>{t('取消', 'Cancel')}</Button>
              <Button
                size="sm"
                variant="primary"
                isDisabled={batchBusy}
                onPress={() => {
                  if (batchModal === 'ttl') {
                    const ttl = validateTTL(batchValue)
                    if (ttl === null) {
                      toast(t('TTL 须为 1 或 30-86400', 'TTL must be 1 or 30-86400'), true)
                      return
                    }
                    void runBatch({ action: 'set_ttl', ttl }, t('已批量更新 TTL', 'TTL updated in batch'))
                  } else {
                    void runBatch({ action: 'set_comment', comment: batchValue.trim() }, t('已批量更新备注', 'Comments updated in batch'))
                  }
                }}
              >
                {t('应用', 'Apply')}
              </Button>
            </div>
          </div>
        </Modal>
      )}
    </div>
  )
}
