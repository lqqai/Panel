import { useEffect, useState } from 'react'
import { Button, Chip, Input, Label } from '@heroui/react'
import { Copy, Play, Plus, RefreshCw, Trash2 } from 'lucide-react'
import { api, copyText } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroSelect, HeroSwitch, Modal, StatusDot } from '../UiPrimitives'

interface WebhookItem {
  id: string
  node_id: string
  name: string
  container_name: string
  image_match: string
  has_secret: boolean
  strategy: string
  health_url: string
  health_timeout: number
  auto_rollback: boolean
  enabled: boolean
  last_triggered_at: number
  last_status: string
  last_message: string
  prev_digest: string
  webhook_url: string
}

export function RegistryWebhooksModal({
  open,
  onClose,
  toast,
  isViewer,
}: {
  open: boolean
  onClose: () => void
  toast: (m: string, err?: boolean) => void
  isViewer: boolean
}) {
  const { t } = useI18n()
  const [items, setItems] = useState<WebhookItem[]>([])
  const [loading, setLoading] = useState(false)
  const [name, setName] = useState('')
  const [containerName, setContainerName] = useState('')
  const [imageMatch, setImageMatch] = useState('')
  const [secret, setSecret] = useState('')
  const [strategy, setStrategy] = useState<'rolling' | 'blue_green'>('rolling')
  const [healthUrl, setHealthUrl] = useState('')
  const [healthTimeout, setHealthTimeout] = useState('30')
  const [autoRollback, setAutoRollback] = useState(true)
  const [saving, setSaving] = useState(false)

  const load = async () => {
    setLoading(true)
    try {
      const res = await api<WebhookItem[]>('/api/v1/docker/webhooks', { nodeId: 'local' })
      setItems(Array.isArray(res) ? res : [])
    } catch (e) {
      toast(e instanceof Error ? e.message : String(e), true)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    if (open) void load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open])

  if (!open) return null

  return (
    <Modal
      title={t('CI/CD 镜像 Webhook 与零停机更新', 'CI/CD Registry Webhooks')}
      onClose={onClose}
      widthClass="max-w-3xl"
    >
      <div className="space-y-4">
        <p className="text-[12px] text-[var(--text-muted)] leading-relaxed">
          {t(
            '支持 DockerHub、GHCR（HMAC X-Hub-Signature-256 验签）及通用 JSON Webhook 自动触发容器滚动/蓝绿健康检查切换，失败自动回滚至旧镜像 Digest。',
            'Supports DockerHub, GHCR (HMAC X-Hub-Signature-256), and generic JSON webhooks with rolling/blue-green health checks and automatic digest rollback.',
          )}
        </p>

        {!isViewer && (
          <div className="p-3.5 rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/50 space-y-3">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('规则名称', 'Rule Name')}</Label>
                <Input className="h-8 w-full" value={name} onChange={(e) => setName(e.target.value)} placeholder="api-prod" />
              </div>
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('目标容器名', 'Container Name')}</Label>
                <Input className="h-8 w-full mono" value={containerName} onChange={(e) => setContainerName(e.target.value)} placeholder="my-app" />
              </div>
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('镜像过滤关键字（可选）', 'Image Match Filter (Optional)')}</Label>
                <Input className="h-8 w-full mono" value={imageMatch} onChange={(e) => setImageMatch(e.target.value)} placeholder="ghcr.io/org/app:latest" />
              </div>
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('HMAC 密钥（可选）', 'Webhook Secret (Optional)')}</Label>
                <Input className="h-8 w-full mono" type="password" value={secret} onChange={(e) => setSecret(e.target.value)} placeholder="whsec_..." />
              </div>
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('更新策略', 'Update Strategy')}</Label>
                <HeroSelect
                  size="sm"
                  value={strategy}
                  onChange={(v) => setStrategy(v as 'rolling' | 'blue_green')}
                  options={[
                    { value: 'rolling', label: t('滚动更新 + 健康检查', 'Rolling + Health Check') },
                    { value: 'blue_green', label: t('蓝绿预检零停机切换', 'Blue/Green Zero-Downtime') },
                  ]}
                />
              </div>
              <div className="grid grid-cols-3 gap-2">
                <div className="col-span-2">
                  <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('健康检查 URL', 'Health URL')}</Label>
                  <Input className="h-8 w-full mono" value={healthUrl} onChange={(e) => setHealthUrl(e.target.value)} placeholder="http://127.0.0.1:8080/health" />
                </div>
                <div>
                  <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('超时(秒)', 'Timeout(s)')}</Label>
                  <Input className="h-8 w-full mono" type="number" value={healthTimeout} onChange={(e) => setHealthTimeout(e.target.value)} />
                </div>
              </div>
            </div>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <HeroSwitch
                checked={autoRollback}
                onChange={setAutoRollback}
                label={t('健康检查失败自动回滚到上一 Digest', 'Auto-rollback to previous digest on failure')}
              />
              <Button
                size="sm"
                variant="primary"
                isDisabled={saving || !name.trim() || !containerName.trim()}
                onPress={async () => {
                  setSaving(true)
                  try {
                    await api('/api/v1/docker/webhooks', {
                      method: 'POST',
                      nodeId: 'local',
                      body: JSON.stringify({
                        name: name.trim(),
                        container_name: containerName.trim(),
                        image_match: imageMatch.trim(),
                        secret: secret.trim(),
                        strategy,
                        health_url: healthUrl.trim(),
                        health_timeout: Number(healthTimeout) || 30,
                        auto_rollback: autoRollback,
                      }),
                    })
                    setName('')
                    setContainerName('')
                    setImageMatch('')
                    setSecret('')
                    setHealthUrl('')
                    toast(t('Webhook 已创建', 'Webhook created'))
                    await load()
                  } catch (e) {
                    toast(e instanceof Error ? e.message : String(e), true)
                  } finally {
                    setSaving(false)
                  }
                }}
              >
                <Plus className="w-3.5 h-3.5" />
                <span>{t('新建 Webhook', 'Add Webhook')}</span>
              </Button>
            </div>
          </div>
        )}

        <div className="flex items-center justify-between">
          <span className="text-[12px] font-medium text-[var(--text-muted)]">
            {t('已配置规则', 'Configured Webhooks')} ({items.length})
          </span>
          <Button size="sm" variant="outline" isDisabled={loading} onPress={() => void load()}>
            <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
            <span>{t('刷新', 'Refresh')}</span>
          </Button>
        </div>

        <div className="space-y-2 max-h-80 overflow-y-auto">
          {items.length === 0 && (
            <div className="py-8 text-center text-[12px] text-[var(--text-subtle)] border border-dashed border-[var(--border)] rounded-xl">
              {t('暂无镜像 Webhook 规则', 'No registry webhooks yet')}
            </div>
          )}
          {items.map((it) => {
            const fullUrl = typeof window !== 'undefined' ? `${window.location.origin}${it.webhook_url}` : it.webhook_url
            return (
              <div key={it.id} className="p-3 rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)] space-y-2">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-center gap-2 min-w-0">
                    <StatusDot ok={it.enabled && it.last_status !== 'failed'} warn={it.last_status === 'failed' || it.last_status === 'rolled_back'} />
                    <span className="text-[13px] font-semibold truncate">{it.name}</span>
                    <Chip size="sm" variant="soft" className="mono text-[10.5px]">{it.container_name}</Chip>
                    <Chip size="sm" variant="soft" className="text-[10.5px]">
                      {it.strategy === 'blue_green' ? t('蓝绿零停机', 'Blue/Green') : t('滚动更新', 'Rolling')}
                    </Chip>
                    {it.has_secret && (
                      <Chip size="sm" variant="soft" color="success" className="text-[10px]">HMAC</Chip>
                    )}
                  </div>
                  <div className="flex items-center gap-1.5">
                    <Button
                      size="sm"
                      variant="outline"
                      onPress={async () => {
                        await copyText(fullUrl)
                        toast(t('已复制 Webhook URL', 'Copied Webhook URL'))
                      }}
                    >
                      <Copy className="w-3.5 h-3.5" />
                      <span>{t('复制 URL', 'Copy URL')}</span>
                    </Button>
                    {!isViewer && (
                      <>
                        <Button
                          size="sm"
                          variant="outline"
                          onPress={async () => {
                            try {
                              await api(`/api/v1/docker/webhooks/${it.id}/trigger`, {
                                method: 'POST',
                                nodeId: 'local',
                                confirm: true,
                              })
                              toast(t('已触发更新任务', 'Upgrade triggered'))
                              setTimeout(() => void load(), 1500)
                            } catch (e) {
                              toast(e instanceof Error ? e.message : String(e), true)
                            }
                          }}
                        >
                          <Play className="w-3.5 h-3.5" />
                          <span>{t('触发', 'Trigger')}</span>
                        </Button>
                        <Button
                          size="sm"
                          variant="danger-soft"
                          isIconOnly
                          aria-label={t('删除', 'Delete')}
                          onPress={async () => {
                            await api(`/api/v1/docker/webhooks/${it.id}`, {
                              method: 'DELETE',
                              nodeId: 'local',
                              confirm: true,
                            })
                            toast(t('Webhook 已删除', 'Webhook deleted'))
                            await load()
                          }}
                        >
                          <Trash2 className="w-3.5 h-3.5" />
                        </Button>
                      </>
                    )}
                  </div>
                </div>
                <div className="mono text-[11px] text-[var(--text-subtle)] truncate">{fullUrl}</div>
                {(it.last_status || it.prev_digest) && (
                  <div className="flex flex-wrap items-center gap-3 text-[11px] mono text-[var(--text-muted)]">
                    {it.last_status && <span>{t('上次结果', 'Last')}: {it.last_status} {it.last_message ? `— ${it.last_message}` : ''}</span>}
                    {it.prev_digest && <span className="truncate max-w-[260px]">prev: {it.prev_digest}</span>}
                  </div>
                )}
              </div>
            )
          })}
        </div>
      </div>
    </Modal>
  )
}
