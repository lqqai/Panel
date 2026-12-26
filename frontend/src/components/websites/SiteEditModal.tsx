import { useState } from 'react'
import { Button, Input, Label } from '@heroui/react'
import { ApiError, api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroCheckbox, HeroTabs, Modal } from '../UiPrimitives'

export interface EditableSiteOptions {
  listen_port?: number
  enable_ipv6?: boolean
  client_max_body_size?: string
  enable_gzip?: boolean
  security_headers?: boolean
  proxy_timeout_sec?: number
  auto_match_cert?: boolean
}

export interface EditableSite {
  id: string
  name: string
  domains: string[]
  site_type: string
  root_dir: string
  proxy_target: string
  websocket_enabled: boolean
  http3_enabled?: boolean
  conf_customized?: boolean
  options?: EditableSiteOptions
}

export function SiteEditModal({
  site,
  onClose,
  onSaved,
  toast,
}: {
  site: EditableSite
  onClose: () => void
  onSaved: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const [name, setName] = useState(site.name)
  const [domains, setDomains] = useState((site.domains || []).join(', '))
  const [siteType, setSiteType] = useState<'proxy' | 'static'>(site.site_type === 'static' ? 'static' : 'proxy')
  const [proxyTarget, setProxyTarget] = useState(site.proxy_target || '')
  const [rootDir, setRootDir] = useState(site.root_dir || '')
  const [wsEnabled, setWsEnabled] = useState(Boolean(site.websocket_enabled))
  const [http3Enabled, setHttp3Enabled] = useState(Boolean(site.http3_enabled))
  const [listenPort, setListenPort] = useState(String(site.options?.listen_port || 80))
  const [enableIPv6, setEnableIPv6] = useState(site.options?.enable_ipv6 !== false)
  const [maxBodySize, setMaxBodySize] = useState(site.options?.client_max_body_size || '50m')
  const [enableGzip, setEnableGzip] = useState(site.options?.enable_gzip !== false)
  const [secHeaders, setSecHeaders] = useState(site.options?.security_headers !== false)
  const [proxyTimeout, setProxyTimeout] = useState(String(site.options?.proxy_timeout_sec || 60))
  const [forceOverwrite, setForceOverwrite] = useState(false)
  const [customizedWarn, setCustomizedWarn] = useState(Boolean(site.conf_customized))
  const [saving, setSaving] = useState(false)

  const handleSave = async () => {
    setSaving(true)
    try {
      await api(`/api/v1/websites/${site.id}`, {
        method: 'PUT',
        body: JSON.stringify({
          name: name.trim(),
          domains: domains
            .split(/[,\s]+/)
            .map((s) => s.trim())
            .filter(Boolean),
          site_type: siteType,
          proxy_target: siteType === 'proxy' ? proxyTarget.trim() : '',
          root_dir: siteType === 'static' ? rootDir.trim() : '',
          websocket_enabled: wsEnabled,
          http3_enabled: http3Enabled,
          force_overwrite: forceOverwrite,
          options: {
            listen_port: Number(listenPort) || 80,
            enable_ipv6: enableIPv6,
            client_max_body_size: maxBodySize.trim() || '50m',
            enable_gzip: enableGzip,
            security_headers: secHeaders,
            proxy_timeout_sec: Number(proxyTimeout) || 60,
          },
        }),
      })
      toast(t('站点配置已更新并重载', 'Site updated & reloaded'))
      onSaved()
      onClose()
    } catch (e) {
      if (e instanceof ApiError && e.code === 40902) {
        setCustomizedWarn(true)
      }
    } finally {
      setSaving(false)
    }
  }

  return (
    <Modal title={`${t('编辑站点', 'Edit Site')} · ${site.name}`} onClose={onClose} widthClass="max-w-lg">
      <div className="space-y-3">
        {customizedWarn && (
          <div className="p-2.5 rounded-xl bg-amber-500/10 border border-amber-500/30 text-[11px] space-y-2">
            <div>
              {t(
                '检测到该站点主 .conf 文件已被手动修改。保存将基于表单重新渲染主配置（自动留存最近 5 版快照）；建议将自定义片段迁移至 panel-extra/*.extra.conf。',
                'This site main .conf was manually edited. Saving re-renders it (with snapshot backup). Consider moving custom snippets into panel-extra/*.extra.conf.',
              )}
            </div>
            <HeroCheckbox
              checked={forceOverwrite}
              onChange={setForceOverwrite}
              label={t('我已知晓，确认覆盖当前手改的主配置文件', 'I understand, overwrite customized main vhost')}
            />
          </div>
        )}
        <div>
          <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('站点名称', 'Site Name')}</Label>
          <Input className="mono h-8 w-full" value={name} onChange={(e) => setName(e.target.value)} />
        </div>
        <div>
          <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('域名列表 (逗号或空格分隔)', 'Domains')}</Label>
          <Input className="mono h-8 w-full" value={domains} onChange={(e) => setDomains(e.target.value)} />
        </div>
        <HeroTabs
          variant="secondary"
          value={siteType}
          onChange={(k) => setSiteType(k as 'proxy' | 'static')}
          items={[
            { key: 'proxy', label: t('反向代理', 'Reverse Proxy') },
            { key: 'static', label: t('静态站点', 'Static') },
          ]}
        />
        {siteType === 'proxy' ? (
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('上游反代地址', 'Proxy Target')}</Label>
            <Input className="mono h-8 w-full" placeholder="http://127.0.0.1:8080" value={proxyTarget} onChange={(e) => setProxyTarget(e.target.value)} />
          </div>
        ) : (
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('网站根目录', 'Root Directory')}</Label>
            <Input className="mono h-8 w-full" placeholder="/var/www/site" value={rootDir} onChange={(e) => setRootDir(e.target.value)} />
          </div>
        )}
        <div className="grid grid-cols-3 gap-2">
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('HTTP 监听端口', 'Listen Port')}</Label>
            <Input type="number" className="mono h-8 w-full" value={listenPort} onChange={(e) => setListenPort(e.target.value)} />
          </div>
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('最大上传体', 'Max Body Size')}</Label>
            <Input className="mono h-8 w-full" value={maxBodySize} onChange={(e) => setMaxBodySize(e.target.value)} />
          </div>
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('反代超时 (s)', 'Timeout (s)')}</Label>
            <Input type="number" className="mono h-8 w-full" value={proxyTimeout} onChange={(e) => setProxyTimeout(e.target.value)} />
          </div>
        </div>
        <div className="flex flex-wrap gap-4 pt-1">
          {siteType === 'proxy' && (
            <HeroCheckbox checked={wsEnabled} onChange={setWsEnabled} label="WebSocket" />
          )}
          <HeroCheckbox checked={enableIPv6} onChange={setEnableIPv6} label="IPv6" />
          <HeroCheckbox checked={enableGzip} onChange={setEnableGzip} label="Gzip" />
          <HeroCheckbox checked={secHeaders} onChange={setSecHeaders} label={t('安全响应头', 'Security Headers')} />
          <HeroCheckbox checked={http3Enabled} onChange={setHttp3Enabled} label={t('HTTP/3 (QUIC · 需 UDP 443)', 'HTTP/3 (QUIC)')} />
        </div>
        <div className="flex justify-end gap-2 pt-2">
          <Button size="sm" variant="outline" onPress={onClose}>
            {t('取消')}
          </Button>
          <Button
            size="sm"
            variant="primary"
            isDisabled={saving || (customizedWarn && !forceOverwrite)}
            onPress={handleSave}
          >
            {t('保存并重载', 'Save & Reload')}
          </Button>
        </div>
      </div>
    </Modal>
  )
}
