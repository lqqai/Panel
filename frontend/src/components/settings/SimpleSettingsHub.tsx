import { Button, Card, Chip } from '@heroui/react'
import { KeyRound, Lock, RefreshCw, ShieldCheck, Sparkles, ArrowUpCircle } from 'lucide-react'
import { useI18n } from '../../lib/i18n'

export function SimpleSettingsHub({
  totpEnabled,
  tlsSelfSigned,
  tlsEnabled,
  tlsDaysLeft,
  aiSummary,
  version,
  commit,
  latestVersion,
  hasUpdate,
  onOpenTab,
  onCheckUpdate,
  onSwitchGeek,
}: {
  totpEnabled: boolean
  tlsEnabled?: boolean
  tlsSelfSigned?: boolean
  tlsDaysLeft?: number
  aiSummary: string
  version: string
  commit?: string
  latestVersion?: string
  hasUpdate?: boolean
  onOpenTab: (tab: 'sec' | 'mfa' | 'ai' | 'about') => void
  onCheckUpdate: () => void
  onSwitchGeek: () => void
}) {
  const { t } = useI18n()

  return (
    <div className="flex-1 min-h-0 overflow-y-auto space-y-5 pr-0.5 pb-4">
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div>
          <h2 className="text-[17px] font-semibold">{t('常用设置', 'Settings')}</h2>
          <p className="text-[12.5px] text-[var(--text-muted)] mt-0.5">
            {t('账号安全、HTTPS 证书、AI 助手与系统更新，一站式管理。', 'Security, HTTPS, AI assistant, and updates in one clean place.')}
          </p>
        </div>
        <Button size="sm" variant="outline" onPress={onSwitchGeek}>
          {t('全部设置 →', 'All Settings →')}
        </Button>
      </div>

      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        {/* Account & Security */}
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 space-y-3.5 shadow-xs">
          <div className="flex items-start justify-between gap-2">
            <div className="flex items-center gap-3">
              <div className="w-11 h-11 rounded-2xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center shrink-0">
                <ShieldCheck className="w-5 h-5" />
              </div>
              <div>
                <div className="text-[15px] font-semibold">{t('账号与登录安全', 'Account & Security')}</div>
                <div className="text-[12.5px] text-[var(--text-muted)] mt-0.5">{t('保护你的面板不被别人登录', 'Keep your panel safe from unauthorized logins')}</div>
              </div>
            </div>
            <Chip size="sm" variant="soft" color={totpEnabled ? 'success' : 'warning'}>
              {totpEnabled ? t('2FA 已开启', '2FA On') : t('2FA 未开启', '2FA Off')}
            </Chip>
          </div>
          <div className="flex flex-wrap gap-2 pt-1">
            <Button size="sm" variant="primary" onPress={() => onOpenTab('sec')}>
              <KeyRound className="w-3.5 h-3.5 mr-1" />
              {t('修改密码 / 入口', 'Password')}
            </Button>
            <Button size="sm" variant="outline" onPress={() => onOpenTab('mfa')}>
              {t('设置二次验证 (2FA)', 'Setup 2FA')}
            </Button>
          </div>
        </Card>

        {/* Panel HTTPS */}
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 space-y-3.5 shadow-xs">
          <div className="flex items-start justify-between gap-2">
            <div className="flex items-center gap-3">
              <div className="w-11 h-11 rounded-2xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center shrink-0">
                <Lock className="w-5 h-5" />
              </div>
              <div>
                <div className="text-[15px] font-semibold">{t('面板 HTTPS 证书', 'Panel HTTPS')}</div>
                <div className="text-[12.5px] text-[var(--text-muted)] mt-0.5">
                  {tlsEnabled
                    ? tlsSelfSigned
                      ? t('当前使用自签安全证书（已加密传输）', 'Using self-signed certificate')
                      : t('已启用正式 HTTPS 证书{d}', 'Trusted HTTPS active{d}', { d: tlsDaysLeft ? t(' · 剩 {n} 天', ' · {n}d left', { n: tlsDaysLeft }) : '' })
                    : t('当前未启用 HTTPS', 'HTTPS disabled')}
                </div>
              </div>
            </div>
            <Chip size="sm" variant="soft" color={tlsEnabled && !tlsSelfSigned ? 'success' : 'default'}>
              {tlsEnabled && !tlsSelfSigned ? t('正式证书', 'Trusted') : t('加密中', 'Self-signed')}
            </Chip>
          </div>
          <div className="pt-1">
            <Button size="sm" variant="outline" onPress={() => onOpenTab('sec')}>
              {t('管理面板证书', 'Manage HTTPS')}
            </Button>
          </div>
        </Card>

        {/* AI Ops Assistant */}
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 space-y-3.5 shadow-xs">
          <div className="flex items-start justify-between gap-2">
            <div className="flex items-center gap-3 min-w-0">
              <div className="w-11 h-11 rounded-2xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center shrink-0">
                <Sparkles className="w-5 h-5" />
              </div>
              <div className="min-w-0">
                <div className="text-[15px] font-semibold">{t('AI 运维助手', 'AI Assistant')}</div>
                <div className="text-[12.5px] text-[var(--text-muted)] mt-0.5 truncate">
                  {aiSummary || t('默认推荐 Cloudflare 免费 AI（每日免费额度）', 'Cloudflare Free AI recommended')}
                </div>
              </div>
            </div>
          </div>
          <div className="pt-1">
            <Button size="sm" variant="primary" onPress={() => onOpenTab('ai')}>
              {t('配置 / 切换免费模型', 'Configure AI')}
            </Button>
          </div>
        </Card>

        {/* Updates */}
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 space-y-3.5 shadow-xs">
          <div className="flex items-start justify-between gap-2">
            <div className="flex items-center gap-3">
              <div className="w-11 h-11 rounded-2xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center shrink-0">
                <ArrowUpCircle className="w-5 h-5" />
              </div>
              <div>
                <div className="text-[15px] font-semibold">{t('版本与一键更新', 'Updates & Version')}</div>
                <div className="mono text-[12px] text-[var(--text-muted)] mt-0.5">
                  {version}{commit && commit !== 'dev' ? ` · ${commit}` : ''}
                  {latestVersion && hasUpdate ? ` → ${latestVersion}` : ''}
                </div>
              </div>
            </div>
            {hasUpdate && (
              <Chip size="sm" variant="soft" color="warning">
                {t('有新版本', 'Update')}
              </Chip>
            )}
          </div>
          <div className="flex flex-wrap gap-2 pt-1">
            <Button size="sm" variant="outline" onPress={onCheckUpdate}>
              <RefreshCw className="w-3.5 h-3.5 mr-1" />
              {t('检查更新', 'Check Update')}
            </Button>
            <Button size="sm" variant={hasUpdate ? 'primary' : 'outline'} onPress={() => onOpenTab('about')}>
              {t('查看详情 / 升级', 'Open Updates')}
            </Button>
          </div>
        </Card>
      </div>
    </div>
  )
}
