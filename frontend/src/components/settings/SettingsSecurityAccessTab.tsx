import { Button, Card, Chip, Input, Label } from '@heroui/react'
import { ChevronDown, Copy } from 'lucide-react'
import { api, copyText, fmtTime } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroCheckbox, HeroSelect } from '../UiPrimitives'
import { PanelTLSStatus } from './SettingsSystemTab'

export function SettingsSecurityAccessTab({
  settings,
  setSettings,
  saveSettings,
  currentPass,
  setCurrentPass,
  newPass,
  setNewPass,
  certs,
  tlsStatus,
  setTlsStatus,
  onOpenTlsIssue,
  onOpenTlsUpload,
  onOpenTlsReset,
  toast,
}: {
  settings: Record<string, string>
  setSettings: (next: Record<string, string>) => void
  saveSettings: (patch: Record<string, string>) => Promise<void>
  currentPass: string
  setCurrentPass: (v: string) => void
  newPass: string
  setNewPass: (v: string) => void
  certs: { id: string; primary_domain: string }[]
  tlsStatus: PanelTLSStatus | null
  setTlsStatus: (v: PanelTLSStatus | null) => void
  onOpenTlsIssue: () => void
  onOpenTlsUpload: () => void
  onOpenTlsReset: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const entranceSlug = (settings.entrance_code || '').trim().replace(/^\/+|\/+$/g, '')

  return (
    <div className="w-full grid grid-cols-1 lg:grid-cols-2 gap-4 pb-6">
      {/* Left: Entrance, Whitelist & Password */}
      <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 space-y-4 shadow-xs">
        <div className="space-y-3.5">
          <div className="font-semibold text-[13px]">{t('访问入口与白名单', 'Entrance & IP Whitelist')}</div>
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">
              {t('安全入口后缀 (默认 panel；留空关闭入口拦截)', 'Secret Entrance Slug (default: panel; blank disables)')}
            </Label>
            <Input
              className="mono h-8 w-full"
              placeholder="panel"
              value={settings.entrance_code || ''}
              onChange={(e) => setSettings({ ...settings, entrance_code: e.target.value })}
            />
            {entranceSlug && (
              <div className="mono text-[10.5px] text-[var(--text-subtle)] mt-1 break-all">
                /{entranceSlug} {t('或', 'or')} /entrance/{entranceSlug}
              </div>
            )}
          </div>
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">
              {t('IP 白名单 JSON (空数组 [] 表示不限制)', 'IP Whitelist JSON ([] = allow all)')}
            </Label>
            <Input
              className="mono h-8 w-full"
              value={settings.ip_whitelist || '[]'}
              onChange={(e) => setSettings({ ...settings, ip_whitelist: e.target.value })}
            />
          </div>
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">
              {t('可信反代 IP JSON (仅套了 Nginx/Caddy 时填写)', 'Trusted Proxies JSON (only behind Nginx/Caddy)')}
            </Label>
            <Input
              className="mono h-8 w-full"
              value={settings.trusted_proxies || '[]'}
              onChange={(e) => setSettings({ ...settings, trusted_proxies: e.target.value })}
            />
          </div>
          <Button
            size="sm"
            variant="primary"
            onPress={() =>
              void saveSettings({
                entrance_code: settings.entrance_code || '',
                ip_whitelist: settings.ip_whitelist || '[]',
                trusted_proxies: settings.trusted_proxies || '[]',
              })
            }
          >
            {t('保存安全策略', 'Save Security Policy')}
          </Button>
        </div>

        <div className="border-t border-[var(--border)] pt-4 space-y-2.5">
          <div className="font-semibold text-[13px]">{t('修改管理员密码', 'Change Admin Password')}</div>
          <Input
            type="password"
            className="mono h-8 w-full"
            placeholder={t('当前密码', 'Current Password')}
            value={currentPass}
            onChange={(e) => setCurrentPass(e.target.value)}
          />
          <div className="flex flex-col sm:flex-row gap-2">
            <Input
              type="password"
              className="mono h-8 w-full flex-1"
              placeholder={t('新密码 (>= 8 位)', 'New password (>= 8 chars)')}
              value={newPass}
              onChange={(e) => setNewPass(e.target.value)}
            />
            <Button
              size="sm"
              variant="outline"
              className="shrink-0"
              onPress={async () => {
                await api('/api/v1/settings/password', {
                  method: 'PUT',
                  body: JSON.stringify({ current_password: currentPass, new_password: newPass }),
                })
                toast(t('管理员密码已更新', 'Admin password updated'))
                setCurrentPass('')
                setNewPass('')
              }}
            >
              {t('更新密码', 'Update Password')}
            </Button>
          </div>
        </div>
      </Card>

      {/* Right: Panel HTTPS Certificate */}
      <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 space-y-4 shadow-xs">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="font-semibold text-[13px]">{t('面板 HTTPS 证书', 'Panel HTTPS Certificate')}</div>
          {tlsStatus && (
            <Chip size="sm" variant="soft" color={tlsStatus.self_signed ? 'default' : 'success'} className="mono text-[10.5px]">
              {tlsStatus.source === 'acme'
                ? "Let's Encrypt"
                : tlsStatus.source === 'custom_db'
                  ? t('数据库证书', 'DB Cert')
                  : tlsStatus.tls_enabled
                    ? t('自签名证书', 'Self-signed')
                    : t('HTTP (dev)', 'HTTP (dev)')}
            </Chip>
          )}
        </div>

        <div className="text-[12px] text-[var(--text-muted)] leading-relaxed">
          {t(
            '生产环境默认启用 HTTPS，支持一键签发 Let\'s Encrypt 域名/IP 证书或上传自定义 PEM 热重载。',
            'Production enforces HTTPS with one-click Let\'s Encrypt domain/IP certs and hot-reload PEM uploads.',
          )}
        </div>

        {tlsStatus && tlsStatus.tls_enabled && (
          <div className="panel-surface p-3.5 rounded-xl mono text-[11.5px] space-y-1.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="truncate">
                {t('签发者:', 'Issuer:')} {tlsStatus.issuer || '-'}
                {tlsStatus.not_after > 0 && ` · ${t('到期', 'Expires')} ${fmtTime(tlsStatus.not_after)} (${tlsStatus.days_left}d)`}
              </span>
              {(tlsStatus.auto_renew_enabled || tlsStatus.acme_renew_timer_active) && (
                <Chip size="sm" variant="soft" color="success" className="mono text-[10px]">
                  {t('自动续期', 'Auto-Renew')}
                </Chip>
              )}
            </div>
            {(tlsStatus.ip_addresses?.length > 0 || tlsStatus.dns_names?.length > 0) && (
              <div className="text-[var(--text-muted)] truncate">
                SAN: {[...(tlsStatus.ip_addresses || []), ...(tlsStatus.dns_names || [])].join(', ')}
              </div>
            )}
            {tlsStatus.fingerprint && (
              <div className="flex items-center justify-between gap-2 text-[var(--text-subtle)] pt-0.5">
                <span className="truncate">SHA-256: {tlsStatus.fingerprint}</span>
                <Button
                  size="sm"
                  variant="ghost"
                  className="shrink-0"
                  onPress={async () => {
                    await copyText(tlsStatus.fingerprint)
                    toast(t('已复制指纹', 'Fingerprint copied'))
                  }}
                >
                  <Copy className="w-3.5 h-3.5" />
                  <span>{t('复制', 'Copy')}</span>
                </Button>
              </div>
            )}
          </div>
        )}

        <div className="flex flex-wrap gap-2">
          <Button size="sm" variant="primary" onPress={onOpenTlsIssue}>
            {t("一键签发 Let's Encrypt 证书", "Issue Let's Encrypt Cert")}
          </Button>
          <Button size="sm" variant="outline" onPress={onOpenTlsUpload}>
            {t('上传 PEM 证书', 'Upload PEM')}
          </Button>
          {tlsStatus?.has_acme_file && (
            <>
              <Button
                size="sm"
                variant="outline"
                onPress={async () => {
                  await api('/api/v1/settings/tls/issue', { method: 'POST', nodeId: 'local', body: JSON.stringify({ mode: 'renew' }) })
                  toast(t('已发起后台续期任务，可在右上角任务流查看', 'Renewal task started'))
                }}
              >
                {t('立即续期', 'Renew Now')}
              </Button>
              <Button size="sm" variant="outline" onPress={onOpenTlsReset}>
                {t('恢复自签', 'Reset Self-Signed')}
              </Button>
            </>
          )}
        </div>

        <details className="group rounded-xl border border-[var(--border)] bg-[var(--surface)] overflow-hidden">
          <summary className="list-none cursor-pointer px-3.5 py-2.5 flex items-center justify-between gap-2 text-[12px] font-medium text-[var(--text-muted)] hover:text-[var(--text)] transition-colors">
            <span>{t('高级 TLS 绑定与开发选项', 'Advanced TLS Binding & Dev Options')}</span>
            <ChevronDown className="w-3.5 h-3.5 transition-transform group-open:rotate-180" />
          </summary>
          <div className="px-3.5 pb-3.5 pt-2.5 border-t border-[var(--border)] space-y-3">
            <HeroCheckbox
              checked={settings.panel_https === 'true'}
              onChange={(checked) => setSettings({ ...settings, panel_https: checked ? 'true' : 'false' })}
              label={t('本地开发也强制启用 HTTPS（紧急重置：panel reset-https）', 'Enforce HTTPS in dev (rescue: panel reset-https)')}
            />
            <div className="flex flex-col sm:flex-row gap-2">
              <div className="flex-1 min-w-0">
                <HeroSelect
                  size="sm"
                  value={settings.panel_https_cert_id || '__none__'}
                  onChange={(v) => setSettings({ ...settings, panel_https_cert_id: v === '__none__' ? '' : v })}
                  options={[
                    { value: '__none__', label: t('自动 / ACME 热重载证书', 'Auto / ACME Hot-Reload') },
                    ...certs.map((c) => ({ value: c.id, label: `${c.primary_domain} (${c.id})` })),
                  ]}
                />
              </div>
              <Button
                size="sm"
                variant="outline"
                className="shrink-0"
                onPress={async () => {
                  await saveSettings({
                    panel_https: settings.panel_https || 'false',
                    panel_https_cert_id: settings.panel_https_cert_id || '',
                  })
                  const fresh = await api<PanelTLSStatus>('/api/v1/settings/tls', { nodeId: 'local' }).catch(() => null)
                  if (fresh) setTlsStatus(fresh)
                }}
              >
                {t('保存 HTTPS 配置', 'Save HTTPS')}
              </Button>
            </div>
          </div>
        </details>
      </Card>
    </div>
  )
}
