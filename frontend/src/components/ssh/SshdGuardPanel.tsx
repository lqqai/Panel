import { useEffect, useState } from 'react'
import { Button, Input, Label } from '@heroui/react'
import { api, getCached } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroSelect, HeroTabs, ViewportCard } from '../UiPrimitives'

interface SSHDConfig {
  port: number
  permit_root: string
  auth_mode: 'both' | 'password_only' | 'key_only'
  password_auth: boolean
  pubkey_auth: boolean
  pubkey_ready: boolean
}

export function SshdGuardPanel({
  toast,
}: {
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const [sshd, setSshd] = useState<SSHDConfig>(
    () =>
      getCached<SSHDConfig>('/api/v1/ssh/sshd-config') || {
        port: 22,
        permit_root: 'yes',
        auth_mode: 'both',
        password_auth: true,
        pubkey_auth: true,
        pubkey_ready: true,
      },
  )

  const load = () => {
    api<SSHDConfig>('/api/v1/ssh/sshd-config', { silentError: true })
      .then((d) => {
        if (d) setSshd(d)
      })
      .catch(() => {})
  }

  useEffect(() => {
    load()
    const onNode = () => load()
    window.addEventListener('panel:node-changed', onNode)
    return () => window.removeEventListener('panel:node-changed', onNode)
  }, [])

  return (
    <ViewportCard
      header={<span className="text-[12px] font-semibold">{t('本机 sshd_config 防锁死配置', 'sshd_config Lockout Protection')}</span>}
      bodyClassName="p-4 sm:p-5"
    >
      <div className="max-w-xl space-y-4">
        <div>
          <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('SSH 监听端口', 'SSH Listen Port')}</Label>
          <Input
            type="number"
            className="mono h-8 w-full"
            value={String(sshd.port)}
            onChange={(e) => setSshd({ ...sshd, port: Number(e.target.value) })}
          />
        </div>
        <div>
          <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('SSH 登录认证方式', 'SSH Authentication Mode')}</Label>
          <HeroTabs
            variant="secondary"
            value={sshd.auth_mode}
            onChange={(k) => {
              const mode = k as SSHDConfig['auth_mode']
              const nextRoot =
                mode === 'password_only' && (sshd.permit_root === 'prohibit-password' || sshd.permit_root === 'without-password')
                  ? 'yes'
                  : sshd.permit_root
              setSshd({
                ...sshd,
                auth_mode: mode,
                password_auth: mode !== 'key_only',
                pubkey_auth: mode !== 'password_only',
                permit_root: nextRoot,
              })
            }}
            items={[
              { key: 'both', label: t('密码 + 密钥', 'Password + Key') },
              { key: 'password_only', label: t('仅密码', 'Password Only') },
              { key: 'key_only', label: t('仅密钥', 'Key Only') },
            ]}
          />
          <div className="text-[11px] text-[var(--text-muted)] mt-1.5">
            {sshd.auth_mode === 'both' && t('同时允许密码与公钥认证（兼顾便利与密钥免密）。', 'Allows both password and public key authentication.')}
            {sshd.auth_mode === 'password_only' && t('开启密码认证并关闭公钥认证（禁止 root 设为 prohibit-password）。', 'Enables password auth and disables public key auth.')}
            {sshd.auth_mode === 'key_only' && t('关闭密码认证，仅允许公钥登录（保存前强校验 authorized_keys 非空防锁死）。', 'Disables password auth; only authorized public keys permitted.')}
          </div>
        </div>
        <div>
          <Label className="block text-[11px] text-[var(--text-muted)] mb-1">PermitRootLogin</Label>
          <HeroSelect
            value={sshd.permit_root}
            onChange={(v) => setSshd({ ...sshd, permit_root: v })}
            options={[
              { value: 'yes', label: t('yes (允许 root 登录)', 'yes (Allow root)') },
              ...(sshd.auth_mode !== 'password_only'
                ? [{ value: 'prohibit-password', label: t('prohibit-password (root 仅允许公钥)', 'prohibit-password (Key only)') }]
                : []),
              { value: 'no', label: t('no (禁用 root)', 'no (Disable root)') },
            ]}
          />
        </div>
        <div className="mono text-[11px] text-[var(--text-muted)]">
          {t('当前 authorized_keys 就绪状态:', 'authorized_keys readiness:')}{' '}
          {sshd.pubkey_ready ? t('已存在公钥 ✓', 'Pubkey ready ✓') : t('未检测到公钥 [!] (切换仅密钥前请先授权公钥)', 'No pubkey detected [!]')}
        </div>
        <pre className="term-log-box p-2.5 text-[11px] leading-relaxed">{`# /etc/ssh/sshd_config.d/00-panel.conf
Port ${sshd.port}
PermitRootLogin ${sshd.permit_root}
PasswordAuthentication ${sshd.password_auth ? 'yes' : 'no'}
PubkeyAuthentication ${sshd.pubkey_auth ? 'yes' : 'no'}`}</pre>
        <Button
          size="sm"
          variant="primary"
          onPress={async () => {
            await api('/api/v1/ssh/sshd-config', { method: 'PUT', body: JSON.stringify(sshd) })
            toast(t('sshd 配置已保存并测试重载', 'sshd config saved and reloaded'))
            load()
          }}
        >
          {t('保存并应用 sshd 配置', 'Save & Apply sshd Config')}
        </Button>
      </div>
    </ViewportCard>
  )
}
