import { Button, Card, Chip, Input } from '@heroui/react'
import { api, fmtTime } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { isPasskeySupported, registerPasskey } from '../../lib/webauthn'
import { QrCodeSvg } from '../QrCodeSvg'
import { ConfirmOptions, HeroCheckbox, StatusDot, ViewportCard } from '../UiPrimitives'
import { APIKeyItem, ApiKeysCard } from './ApiKeysCard'

export interface SettingsSessionItem {
  id: string
  ip: string
  user_agent: string
  last_seen_at: number
  current: boolean
}

export interface SettingsPasskeyItem {
  id: string
  name: string
  alg: number
  created_at: number
  last_used_at: number
}

export function SettingsSecurityMfaTab({
  settings,
  setSettings,
  saveSettings,
  totpEnabled,
  totpSetup,
  setTotpSetup,
  totpCode,
  setTotpCode,
  setRecoveryCodes,
  onOpenDisable2fa,
  passkeys,
  pkName,
  setPkName,
  pkBusy,
  setPkBusy,
  apiKeys,
  sessions,
  onReload,
  onReloadMe,
  confirm,
  toast,
}: {
  settings: Record<string, string>
  setSettings: (next: Record<string, string>) => void
  saveSettings: (patch: Record<string, string>) => Promise<void>
  totpEnabled: boolean
  totpSetup: { secret: string; uri: string; qr_matrix?: boolean[][] } | null
  setTotpSetup: (v: { secret: string; uri: string; qr_matrix?: boolean[][] } | null) => void
  totpCode: string
  setTotpCode: (v: string) => void
  setRecoveryCodes: (v: string[]) => void
  onOpenDisable2fa: () => void
  passkeys: SettingsPasskeyItem[]
  pkName: string
  setPkName: (v: string) => void
  pkBusy: boolean
  setPkBusy: (v: boolean) => void
  apiKeys: APIKeyItem[]
  sessions: SettingsSessionItem[]
  onReload: () => void | Promise<void>
  onReloadMe: () => void
  confirm: (opts: ConfirmOptions) => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()

  return (
    <div className="w-full space-y-4 pb-6">
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 space-y-4 shadow-xs">
          <div className="space-y-3">
            <div className="flex items-center justify-between gap-2">
              <span className="font-semibold text-[13px]">{t('双因素认证 (TOTP 2FA)', 'Two-Factor Auth (TOTP 2FA)')}</span>
              <Chip size="sm" variant="soft" className="mono gap-1.5">
                <StatusDot ok={totpEnabled} />
                <span>{totpEnabled ? t('已启用', 'Enabled') : t('未开启', 'Disabled')}</span>
              </Chip>
            </div>
            {!totpEnabled ? (
              !totpSetup ? (
                <Button
                  size="sm"
                  variant="primary"
                  onPress={async () => {
                    const res = await api<{ secret: string; uri: string; qr_matrix?: boolean[][] }>('/api/v1/auth/2fa/setup', { method: 'POST' })
                    setTotpSetup(res)
                  }}
                >
                  {t('生成 TOTP 密钥绑定', 'Setup TOTP Secret')}
                </Button>
              ) : (
                <div className="space-y-2.5">
                  {totpSetup.qr_matrix && (
                    <div className="flex justify-center p-2.5 panel-surface rounded-xl">
                      <QrCodeSvg matrix={totpSetup.qr_matrix} size={160} alt="TOTP QR" />
                    </div>
                  )}
                  <div className="panel-surface p-2.5 mono text-[11px] break-all">
                    <div>Secret: <strong>{totpSetup.secret}</strong></div>
                    <div className="text-[var(--text-muted)] mt-1">URI: {totpSetup.uri}</div>
                  </div>
                  <div className="flex gap-2">
                    <Input className="mono h-8 w-full flex-1" placeholder={t('输入 6 位动态码验证', 'Enter 6-digit code')} value={totpCode} onChange={(e) => setTotpCode(e.target.value)} />
                    <Button
                      size="sm"
                      variant="primary"
                      className="shrink-0"
                      onPress={async () => {
                        const res = await api<{ recovery_codes?: string[] }>('/api/v1/auth/2fa/enable', {
                          method: 'POST',
                          body: JSON.stringify({ code: totpCode }),
                        })
                        toast(t('TOTP 2FA 已启用', 'TOTP 2FA enabled'))
                        setTotpSetup(null)
                        setTotpCode('')
                        if (res?.recovery_codes && res.recovery_codes.length > 0) {
                          setRecoveryCodes(res.recovery_codes)
                        }
                        onReloadMe()
                      }}
                    >
                      {t('激活', 'Activate')}
                    </Button>
                  </div>
                </div>
              )
            ) : (
              <Button size="sm" variant="outline" onPress={onOpenDisable2fa}>
                {t('停用 2FA', 'Disable 2FA')}
              </Button>
            )}
          </div>

          <div className="pt-3.5 border-t border-[var(--border)] space-y-2.5">
            <div className="flex items-center justify-between gap-2">
              <span className="font-semibold text-[12.5px]">{t('Passkey / Face ID / Touch ID', 'Passkeys / WebAuthn')}</span>
              <Chip size="sm" variant="soft" className="mono text-[10px]">{passkeys.length}</Chip>
            </div>
            {isPasskeySupported() ? (
              <div className="flex gap-2">
                <Input className="h-8 w-full flex-1" placeholder={t('设备名称，如 iPhone 16 Pro', 'Device name')} value={pkName} onChange={(e) => setPkName(e.target.value)} />
                <Button
                  size="sm"
                  variant="outline"
                  className="shrink-0"
                  isDisabled={pkBusy}
                  onPress={async () => {
                    setPkBusy(true)
                    try {
                      await registerPasskey(pkName)
                      toast(t('Passkey 绑定成功', 'Passkey registered'))
                      setPkName('')
                      void onReload()
                    } finally {
                      setPkBusy(false)
                    }
                  }}
                >
                  {t('添加 Passkey', 'Add Passkey')}
                </Button>
              </div>
            ) : (
              <div className="text-[11px] text-[var(--text-subtle)]">{t('当前环境不支持 WebAuthn（需 HTTPS 访问）', 'WebAuthn requires HTTPS')}</div>
            )}
            {passkeys.length > 0 && (
              <div className="space-y-1">
                {passkeys.map((pk) => (
                  <div key={pk.id} className="flex items-center justify-between text-[11.5px] border-b border-[var(--border)] py-1.5 last:border-none">
                    <span className="mono truncate">{pk.name}</span>
                    <Button
                      size="sm"
                      variant="outline"
                      onPress={() => {
                        confirm({
                          title: t('移除 Passkey', 'Remove Passkey'),
                          message: t('确认移除「{n}」？', 'Remove "{n}"?', { n: pk.name }),
                          danger: true,
                          onConfirm: async () => {
                            await api(`/api/v1/auth/passkeys/${pk.id}`, { method: 'DELETE', nodeId: 'local' })
                            void onReload()
                          },
                        })
                      }}
                    >
                      {t('移除', 'Remove')}
                    </Button>
                  </div>
                ))}
              </div>
            )}
          </div>

          <div className="pt-3.5 border-t border-[var(--border)] space-y-2">
            <HeroCheckbox
              checked={settings.login_notify_enabled !== 'false'}
              onChange={(checked) => {
                const next = checked ? 'true' : 'false'
                setSettings({ ...settings, login_notify_enabled: next })
                void saveSettings({ login_notify_enabled: next })
              }}
              label={t('新 IP / 异地登录与爆破封禁自动推送告警', 'Push alerts on new IP logins & brute-force bans')}
            />
            <HeroCheckbox
              checked={settings.ssh_record_enabled !== 'false'}
              onChange={(checked) => {
                const next = checked ? 'true' : 'false'
                setSettings({ ...settings, ssh_record_enabled: next })
                void saveSettings({ ssh_record_enabled: next })
              }}
              label={t('录制 WebSSH 会话供安全审计回放 (Asciicast v2)', 'Record WebSSH sessions for audit replay')}
            />
          </div>
        </Card>

        <ApiKeysCard apiKeys={apiKeys} toast={toast} onReload={() => void onReload()} />
      </div>

      <ViewportCard header={<span className="font-semibold text-[12.5px]">{t('活跃登录会话', 'Active Sessions')}</span>}>
        <div className="table-wrap">
          <table className="panel-table">
            <thead>
              <tr>
                <th>IP</th>
                <th>User-Agent</th>
                <th>{t('最近活动', 'Last Active')}</th>
                <th className="text-right">{t('操作', 'Actions')}</th>
              </tr>
            </thead>
            <tbody>
              {sessions.map((s) => (
                <tr key={s.id}>
                  <td className="mono">
                    {s.ip} {s.current && <Chip size="sm" variant="soft">{t('当前', 'Current')}</Chip>}
                  </td>
                  <td className="mono text-[11px] text-[var(--text-muted)] max-w-md truncate">{s.user_agent}</td>
                  <td className="mono text-[var(--text-muted)]">{fmtTime(s.last_seen_at)}</td>
                  <td className="text-right">
                    {!s.current && (
                      <Button
                        size="sm"
                        variant="outline"
                        onPress={() => {
                          confirm({
                            title: t('强制下线会话', 'Revoke Session'),
                            message: t('确认强制下线来自 {ip} 的登录会话？', 'Revoke active session from {ip}?', { ip: s.ip }),
                            danger: true,
                            onConfirm: async () => {
                              await api(`/api/v1/auth/sessions/${s.id}`, { method: 'DELETE' })
                              void onReload()
                            },
                          })
                        }}
                      >
                        {t('下线', 'Revoke')}
                      </Button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </ViewportCard>
    </div>
  )
}
