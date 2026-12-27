import { useEffect, useState } from 'react'
import { Button, Chip, Input, Label, TextArea } from '@heroui/react'
import { ExternalLink, RefreshCw, Settings2 } from 'lucide-react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroTabs, Modal, StatusDot, ViewportCard } from '../UiPrimitives'

export interface MarketToolPack {
  id: string
  kind: 'tool-pack' | 'compose-app' | 'service-extension'
  name: { zh: string; en: string }
  description: { zh: string; en: string }
  version: string
  category: string
  trust: string
  author: string
  license: string
  homepage?: string
  tags?: string[]
  builtin_handler?: string
  installed: boolean
  install_status?: string
  ui?: {
    fields?: {
      key: string
      label_zh: string
      label_en?: string
      type: string
      default?: string
      options?: string[]
    }[]
  }
}

export function ToolPackMarketPanel({
  toast,
  isViewer = false,
  compact = false,
}: {
  toast: (m: string, err?: boolean) => void
  isViewer?: boolean
  compact?: boolean
}) {
  const { lang, t } = useI18n()
  const [items, setItems] = useState<MarketToolPack[]>([])
  const [sources, setSources] = useState<string[]>([])
  const [cat, setCat] = useState('all')
  const [syncing, setSyncing] = useState(false)
  const [srcModal, setSrcModal] = useState(false)
  const [srcText, setSrcText] = useState('')
  const [installTarget, setInstallTarget] = useState<MarketToolPack | null>(null)
  const [formVals, setFormVals] = useState<Record<string, string>>({})

  const load = async () => {
    try {
      const res = await api<{ items: MarketToolPack[]; sources: string[] }>('/api/v1/plugins/market', {
        nodeId: 'local',
        silentError: true,
      })
      if (res) {
        setItems(res.items || [])
        setSources(res.sources || [])
      }
    } catch {
      // ignore
    }
  }

  useEffect(() => {
    void load()
  }, [])

  const filtered = items.filter((it) => cat === 'all' || it.category === cat)
  const pickName = (m: { zh: string; en: string }) => (lang === 'en' ? m.en : m.zh)

  const openInstall = (item: MarketToolPack) => {
    const init: Record<string, string> = {}
    for (const f of item.ui?.fields || []) {
      init[f.key] = f.default || ''
    }
    setFormVals(init)
    setInstallTarget(item)
  }

  const runAction = async (id: string, action: string) => {
    try {
      await api(`/api/v1/plugins/market/${encodeURIComponent(id)}/action`, {
        method: 'POST',
        nodeId: 'local',
        confirm: true,
        body: JSON.stringify({ action }),
      })
      toast(t('操作已执行: {act}', 'Action done: {act}', { act: action }))
      await load()
    } catch (e) {
      toast(e instanceof Error ? e.message : String(e), true)
    }
  }

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <HeroTabs
          variant="secondary"
          value={cat}
          onChange={setCat}
          items={[
            { key: 'all', label: `${t('全部', 'All')} (${items.length})` },
            { key: 'diag', label: t('网络诊断', 'Diagnostics') },
            { key: 'tunnel', label: t('穿透组网', 'Tunnels & Mesh') },
            { key: 'security', label: t('Web 安全', 'Web Security') },
            { key: 'storage', label: t('磁盘防扫', 'Disk & Defense') },
          ]}
        />
        <div className="flex items-center gap-2">
          {!isViewer && (
            <>
              <Button
                size="sm"
                variant="outline"
                onPress={() => {
                  setSrcText(sources.join('\n'))
                  setSrcModal(true)
                }}
              >
                <Settings2 className="w-3.5 h-3.5" />
                <span>{t('市场源', 'Sources')}</span>
              </Button>
              <Button
                size="sm"
                variant="primary"
                isDisabled={syncing}
                onPress={async () => {
                  setSyncing(true)
                  try {
                    const res = await api<{ items: MarketToolPack[]; synced: number }>('/api/v1/plugins/market/sync', {
                      method: 'POST',
                      nodeId: 'local',
                    })
                    setItems(res.items || [])
                    toast(t('已同步 {n} 款工具包索引', 'Synced {n} manifests', { n: res.synced }))
                  } catch (e) {
                    toast(e instanceof Error ? e.message : String(e), true)
                  } finally {
                    setSyncing(false)
                  }
                }}
              >
                <RefreshCw className={`w-3.5 h-3.5 ${syncing ? 'animate-spin' : ''}`} />
                <span>{t('同步市场', 'Sync')}</span>
              </Button>
            </>
          )}
        </div>
      </div>

      <ViewportCard
        header={
          <div className="flex items-center justify-between gap-2 w-full">
            <span className="text-[12.5px] font-semibold">
              {t('官方工具包与插件市场', 'Official Tool-Pack Marketplace')}
            </span>
            <a
              href="https://github.com/lqqai/panel-marketplace"
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1 text-[11px] mono text-[var(--text-subtle)] hover:text-[var(--text)]"
            >
              <span>lqqai/panel-marketplace</span>
              <ExternalLink className="w-3 h-3" />
            </a>
          </div>
        }
        bodyClassName={compact ? 'p-3' : 'p-4'}
      >
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-3">
          {filtered.map((it) => (
            <div
              key={it.id}
              className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-3.5 flex flex-col justify-between gap-3"
            >
              <div className="space-y-1.5">
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <div className="text-[13.5px] font-semibold truncate">{pickName(it.name)}</div>
                    <div className="mono text-[10.5px] text-[var(--text-subtle)] flex items-center gap-1.5">
                      <span>v{it.version}</span>
                      <span>·</span>
                      <span>{it.kind}</span>
                    </div>
                  </div>
                  <div className="flex items-center gap-1.5 shrink-0">
                    <Chip size="sm" variant="soft" color={it.trust === 'official' ? 'success' : 'default'} className="text-[10px] h-4 px-1.5">
                      {it.trust === 'official' ? t('官方', 'Official') : t('第三方', '3rd-Party')}
                    </Chip>
                    {it.installed && <StatusDot ok={it.install_status !== 'stopped'} warn={it.install_status === 'stopped'} />}
                  </div>
                </div>
                <p className="text-[11.5px] text-[var(--text-muted)] leading-relaxed line-clamp-2">
                  {pickName(it.description)}
                </p>
              </div>
              <div className="flex items-center justify-between gap-2 pt-2 border-t border-[var(--border)]">
                <span className="mono text-[10.5px] text-[var(--text-subtle)] truncate">{it.author}</span>
                {!isViewer && (
                  <div className="flex items-center gap-1.5">
                    {it.installed ? (
                      <>
                        {it.install_status === 'stopped' ? (
                          <Button size="sm" variant="outline" onPress={() => void runAction(it.id, 'start')}>
                            {t('启用', 'Start')}
                          </Button>
                        ) : (
                          <Button size="sm" variant="outline" onPress={() => void runAction(it.id, 'stop')}>
                            {t('停用', 'Stop')}
                          </Button>
                        )}
                        <Button size="sm" variant="danger-soft" onPress={() => void runAction(it.id, 'uninstall')}>
                          {t('卸载', 'Remove')}
                        </Button>
                      </>
                    ) : (
                      <Button size="sm" variant="primary" onPress={() => openInstall(it)}>
                        {t('安装配置', 'Install')}
                      </Button>
                    )}
                  </div>
                )}
              </div>
            </div>
          ))}
        </div>
      </ViewportCard>

      {srcModal && (
        <Modal title={t('插件市场源 URL（每行一个）', 'Marketplace Index URLs (one per line)')} onClose={() => setSrcModal(false)} widthClass="max-w-lg">
          <div className="space-y-3">
            <TextArea
              className="mono w-full min-h-[120px] text-[12px]"
              value={srcText}
              onChange={(e) => setSrcText(e.target.value)}
              placeholder="https://raw.githubusercontent.com/lqqai/panel-marketplace/main/index.json"
            />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setSrcModal(false)}>{t('取消', 'Cancel')}</Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  try {
                    const list = srcText.split(/\r?\n/).map((s) => s.trim()).filter(Boolean)
                    const res = await api<{ sources: string[] }>('/api/v1/plugins/market/sources', {
                      method: 'PUT',
                      nodeId: 'local',
                      body: JSON.stringify({ sources: list }),
                    })
                    setSources(res.sources || [])
                    setSrcModal(false)
                    toast(t('市场源已保存', 'Sources saved'))
                  } catch (e) {
                    toast(e instanceof Error ? e.message : String(e), true)
                  }
                }}
              >
                {t('保存', 'Save')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {installTarget && (
        <Modal
          title={`${t('安装工具包', 'Install Tool-Pack')}: ${pickName(installTarget.name)}`}
          onClose={() => setInstallTarget(null)}
          widthClass="max-w-md"
        >
          <div className="space-y-3">
            <p className="text-[12px] text-[var(--text-muted)]">{pickName(installTarget.description)}</p>
            {(installTarget.ui?.fields || []).map((f) => (
              <div key={f.key}>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">
                  {lang === 'en' ? (f.label_en || f.label_zh) : f.label_zh}
                </Label>
                <Input
                  className="h-8 w-full mono"
                  type={f.type === 'password' ? 'password' : 'text'}
                  value={formVals[f.key] || ''}
                  onChange={(e) => setFormVals((prev) => ({ ...prev, [f.key]: e.target.value }))}
                />
              </div>
            ))}
            <div className="flex justify-end gap-2 pt-2">
              <Button size="sm" variant="outline" onPress={() => setInstallTarget(null)}>{t('取消', 'Cancel')}</Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  try {
                    await api(`/api/v1/plugins/market/${encodeURIComponent(installTarget.id)}/install`, {
                      method: 'POST',
                      nodeId: 'local',
                      confirm: true,
                      body: JSON.stringify({ config: formVals }),
                    })
                    toast(t('已安装并保存配置', 'Installed successfully'))
                    setInstallTarget(null)
                    await load()
                  } catch (e) {
                    toast(e instanceof Error ? e.message : String(e), true)
                  }
                }}
              >
                {t('确认安装', 'Install')}
              </Button>
            </div>
          </div>
        </Modal>
      )}
    </div>
  )
}
