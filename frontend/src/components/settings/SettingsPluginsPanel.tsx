import { useEffect, useState } from 'react'
import { Button, Input, Label } from '@heroui/react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { usePlugins } from '../../lib/plugins'
import { HeroSwitch, StatusDot, ViewportCard } from '../UiPrimitives'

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
  enabled: boolean
}

export function SettingsPluginsPanel({ toast }: { toast: (m: string, err?: boolean) => void }) {
  const { lang, t } = useI18n()
  const { reloadPlugins } = usePlugins()
  const [builtin, setBuiltin] = useState<BuiltinPluginItem[]>([])
  const [external, setExternal] = useState<ExternalPluginItem[]>([])
  const [name, setName] = useState('')
  const [url, setUrl] = useState('')

  const load = async () => {
    const res = await api<{ builtin: BuiltinPluginItem[]; external: ExternalPluginItem[] }>('/api/v1/plugins').catch(() => null)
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
      <ViewportCard header={<span className="text-[13px] font-semibold">{t('模块与插件按需开关', 'Module & Plugin Switches')}</span>}>
        <div className="p-4 grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-3">
          {builtin.map((p) => (
            <div key={p.id} className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-3 flex items-start justify-between gap-3">
              <div className="min-w-0">
                <div className="text-[13px] font-medium truncate">{lang === 'en' || lang === 'ja' ? p.name_en : p.name_zh}</div>
                <div className="text-[11px] text-[var(--text-subtle)] mt-0.5">{p.description}</div>
              </div>
              <HeroSwitch
                checked={p.enabled}
                onChange={async (checked) => {
                  try {
                    await api(`/api/v1/plugins/${p.id}/toggle`, {
                      method: 'PUT',
                      body: JSON.stringify({ enabled: checked }),
                    })
                    await load()
                    await reloadPlugins()
                    toast(t('模块状态已更新', 'Module state updated'))
                  } catch (e) {
                    toast((e as Error).message, true)
                  }
                }}
              />
            </div>
          ))}
        </div>
      </ViewportCard>

      <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4 space-y-3">
        <div className="text-[13px] font-semibold">{t('外部扩展插件（HTTP / Webhook）', 'External Extension Plugins')}</div>
        <div className="flex flex-wrap gap-2 items-end">
          <div className="w-48">
            <Label className="text-[11px]">{t('名称', 'Name')}</Label>
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="custom-hook" />
          </div>
          <div className="flex-1 min-w-[220px]">
            <Label className="text-[11px]">{t('端点 URL', 'Endpoint URL')}</Label>
            <Input value={url} onChange={(e) => setUrl(e.target.value)} placeholder="https://ext.example.com/hook" />
          </div>
          <Button
            size="sm"
            variant="primary"
            onPress={async () => {
              if (!name.trim() || !url.trim()) return
              try {
                await api('/api/v1/plugins/external', {
                  method: 'POST',
                  body: JSON.stringify({ name: name.trim(), endpoint_url: url.trim() }),
                })
                setName('')
                setUrl('')
                toast(t('外部插件已注册', 'External plugin added'))
                void load()
              } catch (e) {
                toast((e as Error).message, true)
              }
            }}
          >
            {t('注册', 'Register')}
          </Button>
        </div>
        {external.length > 0 && (
          <div className="space-y-1.5 pt-1">
            {external.map((ep) => (
              <div key={ep.id} className="flex items-center justify-between text-[12px] border border-[var(--border)] rounded-lg px-3 py-2">
                <span className="inline-flex items-center gap-2">
                  <StatusDot ok={ep.enabled} />
                  <strong>{ep.name}</strong>
                  <span className="mono text-[var(--text-subtle)]">{ep.endpoint_url}</span>
                </span>
                <Button
                  size="sm"
                  variant="danger-soft"
                  onPress={async () => {
                    await api(`/api/v1/plugins/external/${ep.id}`, { method: 'DELETE', confirm: true })
                    void load()
                  }}
                >
                  {t('删除', 'Delete')}
                </Button>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  )
}
