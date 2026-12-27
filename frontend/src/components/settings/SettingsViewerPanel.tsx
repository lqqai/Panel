import { Button, Chip, Input, Label } from '@heroui/react'
import { api, fmtTime } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { QrCodeSvg } from '../QrCodeSvg'
import { ConfirmOptions, StatusDot, ViewportCard } from '../UiPrimitives'
import { SettingsSessionItem } from './SettingsSecurityMfaTab'

export function SettingsViewerPanel({
  currentPass,
  setCurrentPass,
  newPass,
  setNewPass,
  totpEnabled,
  totpSetup,
  setTotpSetup,
  totpCode,
  setTotpCode,
  setRecoveryCodes,
  onOpenDisable2fa,
  sessions,
  onReload,
  onReloadMe,
  confirm,
  toast,
}: {
  currentPass: string
  setCurrentPass: (v: string) => void
  newPass: string
  setNewPass: (v: string) => void
  totpEnabled: boolean
  totpSetup: { secret: string; uri: string; qr_matrix?: boolean[][] } | null
  setTotpSetup: (v: { secret: string; uri: string; qr_matrix?: boolean[][] } | null) => void
  totpCode: string
  setTotpCode: (v: string) => void
  setRecoveryCodes: (v: string[]) => void
  onOpenDisable2fa: () => void
  sessions: SettingsSessionItem[]
  onReload: () => void | Promise<void>
  onReloadMe: () => void
  confirm: (opts: ConfirmOptions) => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()

  return (
    <div className="w-full grid grid-cols-1 lg:grid-cols-2 gap-4 pb-6">
      <ViewportCard
        header={<span className="font-semibold text-[12.5px]">{t('只读账户安全设置', 'Viewer Account Security')}</span>}
        bodyClassName="p-4 sm:p-5 space-y-4"
      >
        <div className="panel-surface p-3 text-[12px] text-[var(--text-muted)]">
          {t(
            '当前账号为只读权限（viewer）：可浏览主机监控与状态，不可修改系统设置或访问敏感凭据。',
            'Signed in as read-only viewer: system settings and sensitive credentials are restricted.',
          )}
        </div>
        <div className="space-y-2">
          <Label className="block text-[11px] text-[var(--text-muted)]">{t('修改当前账号密码', 'Change Password')}</Label>
          <Input
            type="password"
            className="mono h-8 w-full"
            placeholder={t('当前密码', 'Current Password')}
            value={currentPass}
            onChange={(e) => setCurrentPass(e.target.value)}
          />
          <div className="flex gap-2">
            <Input
              type="password"
              className="mono h-8 w-full flex-1"
              placeholder={t('新密码 (>= 8 位)', 'New password (>= 8 chars)')}
              value={newPass}
              onChange={(e) => setNewPass(e.target.value)}
            />
            <Button
              size="sm"
              variant="primary"
              className="shrink-0"
              onPress={async () => {
                await api('/api/v1/settings/password', {
                  method: 'PUT',
                  body: JSON.stringify({ current_password: currentPass, new_password: newPass }),
                })
                toast(t('密码已更新', 'Password updated'))
                setCurrentPass('')
                setNewPass('')
              }}
            >
              {t('更新密码', 'Update')}
            </Button>
          </div>
        </div>
        <div className="border-t border-[var(--border)] pt-3.5 space-y-2.5">
          <div className="flex items-center justify-between gap-2">
            <span className="font-semibold text-[12.5px]">{t('双因素认证 (TOTP 2FA)', 'Two-Factor Auth (TOTP 2FA)')}</span>
            <Chip size="sm" variant="soft" className="mono gap-1.5">
              <StatusDot ok={totpEnabled} />
              <span>{totpEnabled ? t('已启用', 'Enabled') : t('未开启', 'Disabled')}</span>
            </Chip>
          </div>
          {!totpEnabled ? (
            !totpSetup ? (
              <Button
                size="sm"
                variant="outline"
                onPress={async () => {
                  const res = await api<{ secret: string; uri: string; qr_matrix?: boolean[][] }>('/api/v1/auth/2fa/setup', { method: 'POST' })
                  setTotpSetup(res)
                }}
              >
                {t('生成 TOTP 密钥', 'Setup TOTP')}
              </Button>
            ) : (
              <div className="space-y-2">
                {totpSetup.qr_matrix && (
                  <div className="flex justify-center p-2 panel-surface rounded-xl">
                    <QrCodeSvg matrix={totpSetup.qr_matrix} size={150} alt="TOTP QR" />
                  </div>
                )}
                <div className="panel-surface p-2 mono text-[11px] break-all">Secret: {totpSetup.secret}</div>
                <div className="flex gap-2">
                  <Input
                    className="mono h-8 w-full flex-1"
                    placeholder={t('6 位动态码', '6-digit code')}
                    value={totpCode}
                    onChange={(e) => setTotpCode(e.target.value)}
                  />
                  <Button
                    size="sm"
                    variant="primary"
                    className="shrink-0"
                    onPress={async () => {
                      const res = await api<{ recovery_codes?: string[] }>('/api/v1/auth/2fa/enable', {
                        method: 'POST',
                        body: JSON.stringify({ code: totpCode }),
                      })
                      toast(t('2FA 已启用', '2FA enabled'))
                      setTotpSetup(null)
                      setTotpCode('')
                      if (res?.recovery_codes && res.recovery_codes.length > 0) {
                        setRecoveryCodes(res.recovery_codes)
                      }
                      onReloadMe()
                    }}
                  >
                    {t('激活', 'Enable')}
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
      </ViewportCard>

      <ViewportCard header={<span className="font-semibold text-[12.5px]">{t('活跃登录会话', 'Active Sessions')}</span>}>
        <div className="table-wrap">
          <table className="panel-table">
            <thead>
              <tr>
                <th>IP</th>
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
