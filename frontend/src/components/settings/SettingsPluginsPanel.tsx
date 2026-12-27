import { useEffect, useState } from 'react'
import { Button, Chip, Input, Label } from '@heroui/react'
import { Activity, Send, Trash2 } from 'lucide-react'
import { api } from '../../lib/api'
import { translateDynamic, useI18n } from '../../lib/i18n'
import { usePlugins } from '../../lib/plugins'
import { ToolPackMarketPanel } from '../tools/ToolPackMarketPanel'
import { HeroSwitch, HeroTabs, StatusDot, ViewportCard } from '../UiPrimitives'

interface BuiltinPluginItem {
  id: string
  name_zh: string
  name_en: string
  category: string
  description: string
  enabled: boolean
}

interface ExternalPluginItem {
  id: string
  name: string
  category: string
  endpoint_url: string
  webhook_events?: string[]
  last_ping_ok?: boolean
  last_ping_at?: number
  last_ping_ms?: number
  enabled: boolean
}

const DEFAULT_OFF_IDS = new Set(['orchestrator_k3s', 'orchestrator_swarm', 'storage_adv'])

export function SettingsPluginsPanel({ toast }: { toast: (m: string, err?: boolean) => void }) {
  const { lang, t } = useI18n()
  const { reloadPlugins } = usePlugins()
  const [subTab, setSubTab] = useState<'builtin' | 'market' | 'external'>('builtin')
  const [builtin, setBuiltin] = useState<BuiltinPluginItem[]>([])
  const [external, setExternal] = useState<ExternalPluginItem[]>([])
  const [name, setName] = useState('')
  const [url, setUrl] = useState('')
  const [secret, setSecret] = useState('')
  const [eventsText, setEventsText] = useState('backup.completed,container.upgraded,alert.fired')
  const [pingingId, setPingingId] = useState<string | null>(null)

  const load = async () => {
    const res = await api<{ builtin: BuiltinPluginItem[]; external: ExternalPluginItem[] }>('/api/v1/plugins', {
      nodeId: 'local',
    }).catch(() => null)
    if (res) {
      setBuiltin(res.builtin || [])
      setExternal(res.external || [])
    }
  }

  useEffect(() => {
    void load()
  }, [])

  return (
    <div className="space-y-4">
      <HeroTabs
        variant="secondary"
        value={subTab}
        onChange={(k) => setSubTab(k as typeof subTab)}
        items={[
          { key: 'builtin', label: t('内置模块开关', 'Built-in Modules') },
          { key: 'market', label: t('工具包市场 (14)', 'Tool-Pack Market (14)') },
          { key: 'external', label: t('外部扩展 (HTTP/Webhook)', 'External Extensions') },
        ]}
      />

      {subTab === 'builtin' && (
        <ViewportCard header={<span className="text-[13px] font-semibold">{t('模块与插件按需开关（实时控制导航与页签）', 'Module Switches (Live UI Gating)')}</span>}>
          <div className="p-4 grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-3">
            {builtin.map((p) => (
              <div key={p.id} className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-3.5 flex items-start justify-between gap-3">
                <div className="min-w-0">
                  <div className="flex items-center gap-1.5">
                    <span className="text-[13px] font-medium truncate">{t(p.name_zh, p.name_en)}</span>
                    {DEFAULT_OFF_IDS.has(p.id) && (
                      <Chip size="sm" variant="soft" className="text-[9.5px] h-4 px-1.5">{t('按需', 'Optional')}</Chip>
                    )}
                  </div>
                  <div className="text-[11px] text-[var(--text-subtle)] mt-1 leading-relaxed">{translateDynamic(lang, p.description)}</div>
                </div>
                <HeroSwitch
                  checked={p.enabled}
                  onChange={async (checked) => {
                    try {
                      await api(`/api/v1/plugins/${p.id}/toggle`, {
                        method: 'PUT',
                        nodeId: 'local',
                        body: JSON.stringify({ enabled: checked }),
                      })
                      await load()
                      await reloadPlugins()
                      toast(t('模块状态已更新并生效', 'Module state updated'))
                    } catch (e) {
                      toast((e as Error).message, true)
                    }
                  }}
                />
              </div>
            ))}
          </div>
        </ViewportCard>
      )}

      {subTab === 'market' && <ToolPackMarketPanel toast={toast} />}

      {subTab === 'external' && (
        <div className="rounded-2xl border border-[var(--border)] bg-[var(--bg-elevated)] p-4 sm:p-5 space-y-4 shadow-xs">
          <div className="space-y-1">
            <div className="text-[13.5px] font-semibold">{t('外部扩展插件（HTTP / HMAC Webhook）', 'External Extension Plugins')}</div>
            <div className="text-[11.5px] text-[var(--text-muted)]">
              {t('支持健康探测（/health）、HMAC-SHA256 签名事件派发（/events）及管理员安全代理转发。', 'Supports /health probes, HMAC-SHA256 signed /events dispatch, and admin SSRF-safe proxying.')}
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-2.5 items-end">
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('名称', 'Name')}</Label>
              <Input className="h-8 w-full" value={name} onChange={(e) => setName(e.target.value)} placeholder="custom-hook" />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('端点 URL', 'Endpoint URL')}</Label>
              <Input className="h-8 w-full mono" value={url} onChange={(e) => setUrl(e.target.value)} placeholder="https://ext.example.com" />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('HMAC 密钥（可选）', 'Secret (Optional)')}</Label>
              <Input className="h-8 w-full mono" type="password" value={secret} onChange={(e) => setSecret(e.target.value)} placeholder="whsec_..." />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('订阅事件（逗号分隔）', 'Events (comma-sep)')}</Label>
              <Input className="h-8 w-full mono" value={eventsText} onChange={(e) => setEventsText(e.target.value)} />
            </div>
          </div>
          <div className="flex justify-end">
            <Button
              size="sm"
              variant="primary"
              isDisabled={!name.trim() || !url.trim()}
              onPress={async () => {
                try {
                  const events = eventsText.split(',').map((s) => s.trim()).filter(Boolean)
                  await api('/api/v1/plugins/external', {
                    method: 'POST',
                    nodeId: 'local',
                    body: JSON.stringify({
                      name: name.trim(),
                      endpoint_url: url.trim(),
                      token: secret.trim(),
                      webhook_events: events,
                    }),
                  })
                  setName('')
                  setUrl('')
                  setSecret('')
                  toast(t('外部插件已注册', 'External plugin registered'))
                  void load()
                } catch (e) {
                  toast((e as Error).message, true)
                }
              }}
            >
              {t('注册扩展', 'Register')}
            </Button>
          </div>

          {external.length > 0 && (
            <div className="space-y-2 pt-2 border-t border-[var(--border)]">
              {external.map((ep) => (
                <div key={ep.id} className="flex flex-wrap items-center justify-between gap-2 text-[12px] border border-[var(--border)] rounded-xl px-3.5 py-2.5 bg-[var(--surface)]">
                  <div className="flex flex-wrap items-center gap-2 min-w-0">
                    <StatusDot ok={ep.enabled && ep.last_ping_ok !== false} warn={ep.last_ping_at ? !ep.last_ping_ok : false} />
                    <strong>{ep.name}</strong>
                    <span className="mono text-[11px] text-[var(--text-subtle)] truncate max-w-[260px]">{ep.endpoint_url}</span>
                    {ep.last_ping_at ? (
                      <Chip size="sm" variant="soft" color={ep.last_ping_ok ? 'success' : 'danger'} className="mono text-[10px] h-4 px-1.5">
                        {ep.last_ping_ok ? `${ep.last_ping_ms || 0}ms` : 'ERR'}
                      </Chip>
                    ) : null}
                  </div>
                  <div className="flex items-center gap-1.5">
                    <Button
                      size="sm"
                      variant="outline"
                      isDisabled={pingingId === ep.id}
                      onPress={async () => {
                        setPingingId(ep.id)
                        try {
                          const r = await api<{ ok: boolean; latency_ms: number; error?: string }>(`/api/v1/plugins/external/${ep.id}/ping`, {
                            method: 'POST',
                            nodeId: 'local',
                          })
                          toast(r.ok ? t('健康探测成功 ({ms}ms)', 'Ping OK ({ms}ms)', { ms: r.latency_ms }) : (r.error || 'Ping failed'), !r.ok)
                          void load()
                        } finally {
                          setPingingId(null)
                        }
                      }}
                    >
                      <Activity className="w-3.5 h-3.5" />
                      <span>Ping</span>
                    </Button>
                    <Button
                      size="sm"
                      variant="outline"
                      onPress={async () => {
                        try {
                          const r = await api<{ http_status: number }>(`/api/v1/plugins/external/${ep.id}/test-event`, {
                            method: 'POST',
                            nodeId: 'local',
                          })
                          toast(t('测试事件已发送 (HTTP {st})', 'Test event sent (HTTP {st})', { st: r.http_status }))
                        } catch (e) {
                          toast((e as Error).message, true)
                        }
                      }}
                    >
                      <Send className="w-3.5 h-3.5" />
                      <span>{t('测试事件', 'Test Event')}</span>
                    </Button>
                    <Button
                      size="sm"
                      variant="danger-soft"
                      isIconOnly
                      aria-label={t('删除', 'Delete')}
                      onPress={async () => {
                        await api(`/api/v1/plugins/external/${ep.id}`, { method: 'DELETE', nodeId: 'local', confirm: true })
                        void load()
                      }}
                    >
                      <Trash2 className="w-3.5 h-3.5" />
                    </Button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      )}
    </div>
  )
}
