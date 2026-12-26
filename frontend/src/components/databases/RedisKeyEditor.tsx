import { useState } from 'react'
import { Button, Chip, Input, Label, TextArea } from '@heroui/react'
import { Plus, Trash2 } from 'lucide-react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { useConfirmDialog } from '../UiPrimitives'

interface RedisKeyDetail {
  key: string
  type: string
  ttl: number
  value: string
}

export function RedisKeyEditor({
  serverId,
  keys,
  isViewer,
  toast,
  onReload,
}: {
  serverId: string
  keys: string[]
  isViewer: boolean
  toast: (m: string, err?: boolean) => void
  onReload: () => void
}) {
  const { t } = useI18n()
  const { confirm, confirmDialog } = useConfirmDialog()
  const [selected, setSelected] = useState<RedisKeyDetail | null>(null)
  const [editVal, setEditVal] = useState('')
  const [editTTL, setEditTTL] = useState('-1')
  const [loadingKey, setLoadingKey] = useState(false)
  const [adding, setAdding] = useState(false)
  const [newKey, setNewKey] = useState('')
  const [newVal, setNewVal] = useState('')
  const [newTTL, setNewTTL] = useState('-1')

  const openKey = async (key: string) => {
    if (isViewer) return
    setLoadingKey(true)
    try {
      const res = await api<RedisKeyDetail>(`/api/v1/databases/servers/${serverId}/redis/key?key=${encodeURIComponent(key)}`)
      setSelected(res)
      setEditVal(res.value || '')
      setEditTTL(String(res.ttl ?? -1))
      setAdding(false)
    } finally {
      setLoadingKey(false)
    }
  }

  const saveValue = async () => {
    if (!selected) return
    const ttlNum = Number(editTTL)
    await api(`/api/v1/databases/servers/${serverId}/redis/key`, {
      method: 'PUT',
      body: JSON.stringify({
        key: selected.key,
        value: editVal,
        ttl: Number.isFinite(ttlNum) ? Math.trunc(ttlNum) : -1,
      }),
    })
    toast(t('已保存 Key: {k}', 'Saved key: {k}', { k: selected.key }))
    void openKey(selected.key)
  }

  const saveTTLOnly = async () => {
    if (!selected) return
    const ttlNum = Number(editTTL)
    await api(`/api/v1/databases/servers/${serverId}/redis/key`, {
      method: 'PUT',
      body: JSON.stringify({
        key: selected.key,
        expire_only: true,
        ttl: Number.isFinite(ttlNum) ? Math.trunc(ttlNum) : -1,
      }),
    })
    toast(t('已更新 TTL', 'TTL updated'))
    void openKey(selected.key)
  }

  const deleteKey = (key: string) => {
    confirm({
      title: t('删除 Redis Key', 'Delete Redis Key'),
      message: t('确认删除 Key「{k}」？', 'Delete key "{k}"?', { k: key }),
      danger: true,
      onConfirm: async () => {
        await api(`/api/v1/databases/servers/${serverId}/redis/key?key=${encodeURIComponent(key)}`, { method: 'DELETE' })
        toast(t('已删除 Key: {k}', 'Deleted key: {k}', { k: key }))
        if (selected?.key === key) setSelected(null)
        onReload()
      },
    })
  }

  const createKey = async () => {
    const k = newKey.trim()
    if (!k) return
    const ttlNum = Number(newTTL)
    await api(`/api/v1/databases/servers/${serverId}/redis/key`, {
      method: 'PUT',
      body: JSON.stringify({
        key: k,
        value: newVal,
        ttl: Number.isFinite(ttlNum) ? Math.trunc(ttlNum) : -1,
      }),
    })
    toast(t('已新增 Key: {k}', 'Created key: {k}', { k }))
    setNewKey('')
    setNewVal('')
    setNewTTL('-1')
    setAdding(false)
    onReload()
    void openKey(k)
  }

  return (
    <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
      <div className="border border-[var(--border)] rounded-xl overflow-hidden flex flex-col">
        <div className="px-3 py-2 bg-[var(--surface-2)] border-b border-[var(--border)] flex items-center justify-between gap-2">
          <span className="text-[11px] font-medium text-[var(--text-muted)] mono">Keys ({keys.length})</span>
          {!isViewer && (
            <Button size="sm" variant="outline" onPress={() => { setAdding(true); setSelected(null) }}>
              <Plus className="w-3 h-3" />
              {t('新增 Key', 'New Key')}
            </Button>
          )}
        </div>
        <div className="max-h-72 overflow-y-auto divide-y divide-[var(--border)]">
          {keys.length === 0 && (
            <div className="p-4 text-center text-[11px] text-[var(--text-subtle)]">{t('无匹配 Key', 'No keys found')}</div>
          )}
          {keys.map((k) => (
            <div
              key={k}
              onClick={() => void openKey(k)}
              className={`px-3 py-1.5 flex items-center justify-between gap-2 text-[11px] mono cursor-pointer hover:bg-[var(--surface-hover)] ${
                selected?.key === k ? 'bg-[var(--surface-2)] font-semibold' : ''
              }`}
            >
              <span className="truncate">{k}</span>
              {!isViewer && (
                <button
                  type="button"
                  aria-label={t('删除 Key', 'Delete key')}
                  onClick={(e) => { e.stopPropagation(); deleteKey(k) }}
                  className="text-[var(--text-subtle)] hover:text-red-500 p-0.5 cursor-pointer"
                >
                  <Trash2 className="w-3 h-3" />
                </button>
              )}
            </div>
          ))}
        </div>
      </div>

      <div className="border border-[var(--border)] rounded-xl p-3 bg-[var(--surface-2)]/40 space-y-2.5">
        {adding && !isViewer ? (
          <>
            <div className="text-[12px] font-semibold">{t('新增字符串 Key', 'Create String Key')}</div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">Key</Label>
              <Input className="mono h-8 w-full" value={newKey} onChange={(e) => setNewKey(e.target.value)} placeholder="cache:foo" />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('TTL (秒，-1 永不过期)', 'TTL (s, -1 persistent)')}</Label>
              <Input type="number" className="mono h-8 w-full" value={newTTL} onChange={(e) => setNewTTL(e.target.value)} />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">Value</Label>
              <TextArea className="mono text-[11px] min-h-[110px] w-full" value={newVal} onChange={(e) => setNewVal(e.target.value)} />
            </div>
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setAdding(false)}>{t('取消', 'Cancel')}</Button>
              <Button size="sm" variant="primary" isDisabled={!newKey.trim()} onPress={() => void createKey()}>{t('创建', 'Create')}</Button>
            </div>
          </>
        ) : selected ? (
          <>
            <div className="flex items-center justify-between gap-2">
              <span className="mono text-[12px] font-semibold truncate">{selected.key}</span>
              <Chip size="sm" variant="soft" className="mono uppercase text-[10px]">{selected.type}</Chip>
            </div>
            <div className="flex items-end gap-2">
              <div className="flex-1">
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('TTL (秒，-1 永久)', 'TTL (s, -1 persist)')}</Label>
                <Input type="number" className="mono h-8 w-full" value={editTTL} onChange={(e) => setEditTTL(e.target.value)} />
              </div>
              <Button size="sm" variant="outline" onPress={() => void saveTTLOnly()}>{t('仅改 TTL', 'Set TTL')}</Button>
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">Value</Label>
              <TextArea
                className="mono text-[11px] min-h-[120px] w-full"
                value={editVal}
                readOnly={selected.type !== 'string'}
                onChange={(e) => setEditVal(e.target.value)}
              />
            </div>
            <div className="flex justify-between gap-2">
              <Button size="sm" variant="outline" onPress={() => deleteKey(selected.key)}>
                <Trash2 className="w-3.5 h-3.5" />
                {t('删除', 'Delete')}
              </Button>
              {selected.type === 'string' && (
                <Button size="sm" variant="primary" onPress={() => void saveValue()}>{t('保存值', 'Save Value')}</Button>
              )}
            </div>
          </>
        ) : (
          <div className="h-full flex items-center justify-center text-[11px] text-[var(--text-subtle)] py-12">
            {loadingKey
              ? t('读取中...', 'Loading...')
              : isViewer
                ? t('只读角色不支持查看 Redis Value', 'Viewer role cannot inspect Redis values')
                : t('点击左侧任意 Key 查看/编辑值与 TTL', 'Select a key to view/edit value and TTL')}
          </div>
        )}
      </div>
      {confirmDialog}
    </div>
  )
}
