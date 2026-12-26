import { useCallback, useEffect, useState } from 'react'
import { Button, Chip, Input, Label } from '@heroui/react'
import { Copy, Link2, Trash2 } from 'lucide-react'
import { api, copyText, fmtBytes, fmtTime, getActiveNodeId } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroSelect, HeroTabs, Modal, useConfirmDialog } from '../UiPrimitives'

interface FileShareItem {
  id: string
  token: string
  node_id: string
  file_path: string
  file_name: string
  size_bytes: number
  has_password: boolean
  max_downloads: number
  download_count: number
  expires_at: number
  created_at: number
  share_url: string
}

export function FileShareModal({
  initialPath,
  onClose,
  toast,
}: {
  initialPath?: string
  onClose: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const { confirm, confirmDialog } = useConfirmDialog()
  const [tab, setTab] = useState<'create' | 'list'>(initialPath ? 'create' : 'list')
  const [path, setPath] = useState(initialPath || '')
  const [password, setPassword] = useState('')
  const [expiresHours, setExpiresHours] = useState('24')
  const [maxDownloads, setMaxDownloads] = useState('0')
  const [createdURL, setCreatedURL] = useState('')
  const [items, setItems] = useState<FileShareItem[]>([])
  const [busy, setBusy] = useState(false)

  const loadList = useCallback(async () => {
    const res = await api<FileShareItem[]>('/api/v1/files/shares', { nodeId: 'local' })
    setItems(res || [])
  }, [])

  useEffect(() => {
    void loadList()
  }, [loadList])

  const create = async () => {
    if (!path.trim()) return
    setBusy(true)
    try {
      const res = await api<FileShareItem>('/api/v1/files/shares', {
        method: 'POST',
        nodeId: 'local',
        body: JSON.stringify({
          node_id: getActiveNodeId(),
          path: path.trim(),
          password: password.trim(),
          expires_hours: Number(expiresHours) || 0,
          max_downloads: Math.max(0, Math.trunc(Number(maxDownloads) || 0)),
        }),
      })
      const fullURL = `${window.location.origin}${res.share_url}`
      setCreatedURL(fullURL)
      await copyText(fullURL)
      toast(t('已生成临时外链并复制到剪贴板', 'Share link created & copied'))
      void loadList()
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal title={t('文件临时外链分享', 'Temporary File Shares')} onClose={onClose} widthClass="max-w-2xl">
      <div className="space-y-3">
        <HeroTabs
          variant="secondary"
          value={tab}
          onChange={(k) => setTab(k as 'create' | 'list')}
          items={[
            { key: 'create', label: t('创建外链', 'Create Link') },
            { key: 'list', label: `${t('已创建分享', 'Active Shares')} (${items.length})` },
          ]}
        />

        {tab === 'create' ? (
          <div className="space-y-3">
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('文件路径', 'File Path')}</Label>
              <Input className="mono h-8 w-full" value={path} onChange={(e) => setPath(e.target.value)} placeholder="/root/backup.tar.gz" />
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('有效期', 'Expiration')}</Label>
                <HeroSelect
                  size="sm"
                  value={expiresHours}
                  onChange={setExpiresHours}
                  options={[
                    { value: '1', label: t('1 小时', '1 hour') },
                    { value: '24', label: t('24 小时', '24 hours') },
                    { value: '168', label: t('7 天', '7 days') },
                    { value: '720', label: t('30 天', '30 days') },
                    { value: '0', label: t('永不过期', 'Never') },
                  ]}
                />
              </div>
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('最大下载次数 (0=不限)', 'Max Downloads (0=∞)')}</Label>
                <Input type="number" min={0} className="mono h-8 w-full" value={maxDownloads} onChange={(e) => setMaxDownloads(e.target.value)} />
              </div>
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('提取码（可选）', 'Passcode (optional)')}</Label>
                <Input className="mono h-8 w-full" value={password} onChange={(e) => setPassword(e.target.value)} placeholder={t('留空免密下载', 'Leave blank for open')} />
              </div>
            </div>
            <div className="flex justify-end">
              <Button size="sm" variant="primary" isDisabled={busy || !path.trim()} onPress={() => void create()}>
                <Link2 className="w-3.5 h-3.5" />
                {t('生成分享链接', 'Generate Link')}
              </Button>
            </div>
            {createdURL && (
              <div className="panel-surface p-2.5 rounded-xl flex items-center justify-between gap-2 text-[11px] mono border border-[var(--border-strong)]">
                <span className="truncate select-all">{createdURL}</span>
                <Button size="sm" variant="outline" isIconOnly aria-label={t('复制链接', 'Copy URL')} onPress={async () => { await copyText(createdURL); toast(t('已复制', 'Copied')) }}>
                  <Copy className="w-3.5 h-3.5" />
                </Button>
              </div>
            )}
          </div>
        ) : (
          <div className="max-h-72 overflow-y-auto divide-y divide-[var(--border)] border border-[var(--border)] rounded-xl">
            {items.length === 0 && (
              <div className="py-10 text-center text-[12px] text-[var(--text-subtle)]">{t('暂无分享链接', 'No share links yet')}</div>
            )}
            {items.map((it) => {
              const fullURL = `${window.location.origin}${it.share_url}`
              const expired = it.expires_at > 0 && it.expires_at * 1000 < Date.now()
              const exhausted = it.max_downloads > 0 && it.download_count >= it.max_downloads
              return (
                <div key={it.id} className="p-3 flex flex-wrap items-center justify-between gap-2 text-[11px]">
                  <div className="min-w-0 space-y-0.5">
                    <div className="flex flex-wrap items-center gap-1.5 font-medium">
                      <span className="truncate max-w-[240px]">{it.file_name}</span>
                      {it.has_password && <Chip size="sm" variant="soft" className="text-[10px] h-4">{t('加密', 'PWD')}</Chip>}
                      {(expired || exhausted) && (
                        <Chip size="sm" variant="soft" color="danger" className="text-[10px] h-4">
                          {expired ? t('已过期', 'Expired') : t('已达上限', 'Maxed')}
                        </Chip>
                      )}
                    </div>
                    <div className="mono text-[10.5px] text-[var(--text-subtle)] truncate">
                      {it.node_id} · {it.size_bytes ? fmtBytes(it.size_bytes) : '-'} · {t('下载', 'DL')} {it.download_count}/{it.max_downloads || '∞'} · {it.expires_at ? fmtTime(it.expires_at) : t('永久', 'Never')}
                    </div>
                  </div>
                  <div className="flex items-center gap-1.5 shrink-0">
                    <Button size="sm" variant="outline" isIconOnly aria-label={t('复制链接', 'Copy')} onPress={async () => { await copyText(fullURL); toast(t('已复制分享链接', 'Link copied')) }}>
                      <Copy className="w-3.5 h-3.5" />
                    </Button>
                    <Button
                      size="sm"
                      variant="outline"
                      isIconOnly
                      aria-label={t('撤销分享', 'Revoke')}
                      onPress={() => {
                        confirm({
                          title: t('撤销外链', 'Revoke Share Link'),
                          message: t('确认撤销「{n}」的分享链接？', 'Revoke share link for "{n}"?', { n: it.file_name }),
                          danger: true,
                          onConfirm: async () => {
                            await api(`/api/v1/files/shares/${it.id}`, { method: 'DELETE', nodeId: 'local' })
                            toast(t('已撤销', 'Revoked'))
                            void loadList()
                          },
                        })
                      }}
                    >
                      <Trash2 className="w-3.5 h-3.5" />
                    </Button>
                  </div>
                </div>
              )
            })}
          </div>
        )}
      </div>
      {confirmDialog}
    </Modal>
  )
}
