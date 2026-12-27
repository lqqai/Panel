import { useEffect, useState } from 'react'
import { Button, Card, Input, Label } from '@heroui/react'
import { Copy, ExternalLink, Radio, Save } from 'lucide-react'
import { api, copyText } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroSelect, HeroSwitch } from '../UiPrimitives'

interface ProbeWallConfig {
  enabled: boolean
  allow_embed: boolean
  title: string
  subtitle: string
  announcement: string
  theme: 'auto' | 'light' | 'dark'
  hide_offline: boolean
  show_latency: boolean
  show_traffic: boolean
  show_specs: boolean
  refresh_sec: number
  footer: string
}

export function ProbeWallConfigCard({
  toast,
  isViewer,
}: {
  toast: (m: string, err?: boolean) => void
  isViewer: boolean
}) {
  const { t } = useI18n()
  const [cfg, setCfg] = useState<ProbeWallConfig>({
    enabled: true,
    allow_embed: true,
    title: 'Panel Probe',
    subtitle: 'Real-time Multi-VPS Telemetry',
    announcement: '',
    theme: 'auto',
    hide_offline: false,
    show_latency: true,
    show_traffic: true,
    show_specs: true,
    refresh_sec: 5,
    footer: 'Powered by Panel',
  })
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    api<ProbeWallConfig>('/api/v1/probe-wall/config', { nodeId: 'local', silentError: true })
      .then((res) => {
        if (res) setCfg(res)
      })
      .catch(() => {})
  }, [])

  const origin = typeof window !== 'undefined' ? window.location.origin : ''
  const probeUrl = `${origin}/probe`
  const embedCode = `<iframe src="${probeUrl}?embed=1&theme=${cfg.theme === 'dark' ? 'dark' : 'light'}" width="100%" height="680" style="border:0;border-radius:16px;" loading="lazy"></iframe>`

  return (
    <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 sm:p-5 space-y-4 shadow-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Radio className="w-4 h-4" />
          <div>
            <div className="text-[14px] font-semibold">{t('公开多节点探针大屏 (/probe)', 'Public Probe Wall (/probe)')}</div>
            <div className="text-[11.5px] text-[var(--text-muted)]">
              {t('免登录只读展示地区国旗、延迟/丢包曲线、流量进度与实时负载（自动屏蔽 IP、账单与敏感信息）。', 'Login-free read-only telemetry wall with flags, latency sparks, traffic bars, and load (never leaks IPs or billing).')}
            </div>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            size="sm"
            variant="outline"
            onPress={async () => {
              await copyText(probeUrl)
              toast(t('已复制探针大屏地址', 'Copied probe wall URL'))
            }}
          >
            <Copy className="w-3.5 h-3.5" />
            <span>{t('复制链接', 'Copy URL')}</span>
          </Button>
          <Button
            size="sm"
            variant="outline"
            onPress={async () => {
              await copyText(embedCode)
              toast(t('已复制 iframe 嵌入代码', 'Copied iframe embed code'))
            }}
          >
            <Copy className="w-3.5 h-3.5" />
            <span>{t('复制嵌入代码', 'Copy Embed')}</span>
          </Button>
          <a
            href="/probe"
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1.5 h-8 px-3 rounded-xl bg-[var(--accent-bg)] text-[var(--accent-fg)] text-[12px] font-medium"
          >
            <span>{t('打开预览', 'Open')}</span>
            <ExternalLink className="w-3.5 h-3.5" />
          </a>
        </div>
      </div>

      {!isViewer && (
        <div className="space-y-3 pt-2 border-t border-[var(--border)]">
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-2.5">
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('大屏标题', 'Title')}</Label>
              <Input className="h-8 w-full" value={cfg.title} onChange={(e) => setCfg({ ...cfg, title: e.target.value })} />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('副标题', 'Subtitle')}</Label>
              <Input className="h-8 w-full" value={cfg.subtitle} onChange={(e) => setCfg({ ...cfg, subtitle: e.target.value })} />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('默认主题', 'Theme')}</Label>
              <HeroSelect
                size="sm"
                value={cfg.theme}
                onChange={(v) => setCfg({ ...cfg, theme: v as ProbeWallConfig['theme'] })}
                options={[
                  { value: 'auto', label: t('跟随系统 / 浅色', 'Auto / Light') },
                  { value: 'light', label: t('纯白浅色', 'Light') },
                  { value: 'dark', label: t('深炭黑', 'Dark') },
                ]}
              />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('刷新间隔 (秒)', 'Refresh (sec)')}</Label>
              <Input
                className="h-8 w-full mono"
                type="number"
                value={String(cfg.refresh_sec)}
                onChange={(e) => setCfg({ ...cfg, refresh_sec: Number(e.target.value) || 5 })}
              />
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('顶部公告（可选）', 'Announcement (Optional)')}</Label>
              <Input className="h-8 w-full" value={cfg.announcement} onChange={(e) => setCfg({ ...cfg, announcement: e.target.value })} />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('页脚文案', 'Footer Text')}</Label>
              <Input className="h-8 w-full" value={cfg.footer} onChange={(e) => setCfg({ ...cfg, footer: e.target.value })} />
            </div>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
            <div className="flex flex-wrap gap-4">
              <HeroSwitch checked={cfg.enabled} onChange={(v) => setCfg({ ...cfg, enabled: v })} label={t('启用大屏', 'Enabled')} />
              <HeroSwitch checked={cfg.allow_embed} onChange={(v) => setCfg({ ...cfg, allow_embed: v })} label={t('允许 iframe 嵌入', 'Allow iframe')} />
              <HeroSwitch checked={cfg.show_latency} onChange={(v) => setCfg({ ...cfg, show_latency: v })} label={t('延迟曲线', 'Latency')} />
              <HeroSwitch checked={cfg.show_traffic} onChange={(v) => setCfg({ ...cfg, show_traffic: v })} label={t('流量条', 'Traffic')} />
              <HeroSwitch checked={cfg.hide_offline} onChange={(v) => setCfg({ ...cfg, hide_offline: v })} label={t('隐藏离线', 'Hide Offline')} />
            </div>
            <Button
              size="sm"
              variant="primary"
              isDisabled={saving}
              onPress={async () => {
                setSaving(true)
                try {
                  await api('/api/v1/probe-wall/config', {
                    method: 'PUT',
                    nodeId: 'local',
                    body: JSON.stringify(cfg),
                  })
                  toast(t('探针大屏配置已保存', 'Probe wall config saved'))
                } catch (e) {
                  toast(e instanceof Error ? e.message : String(e), true)
                } finally {
                  setSaving(false)
                }
              }}
            >
              <Save className="w-3.5 h-3.5" />
              <span>{t('保存配置', 'Save Config')}</span>
            </Button>
          </div>
        </div>
      )}
    </Card>
  )
}
