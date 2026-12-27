import { useState } from 'react'
import { Button, Card, Chip, Input, Label, Spinner } from '@heroui/react'
import {
  ArrowUpCircle,
  ChevronRight,
  Globe,
  KeyRound,
  Lock,
  Moon,
  Puzzle,
  RefreshCw,
  ShieldCheck,
  Sparkles,
  Sun,
} from 'lucide-react'
import { AccentPreset } from '../../lib/accentTheme'
import { api } from '../../lib/api'
import { Lang, useI18n } from '../../lib/i18n'
import { LOCALE_LABELS } from '../../lib/locales/messages'
import { PanelLogo } from '../PanelLogo'
import { QrCodeSvg } from '../QrCodeSvg'
import { HeroSelect, Modal, StatusDot } from '../UiPrimitives'
import { AccentColorPicker } from './AccentColorPicker'
import { SystemUpdateStatus, SystemVersionInfo, UpdateProgressBlock } from './SettingsSystemTab'

export function SimpleSettingsHub({
  username,
  skin,
  onToggleSkin,
  accent = 'mono',
  customAccent = '#2563eb',
  onChangeAccent,
  networkRegion,
  onChangeRegion,
  entranceCode,
  onSaveEntrance,
  totpEnabled,
  totpSetup,
  setTotpSetup,
  totpCode,
  setTotpCode,
  setRecoveryCodes,
  onOpenDisable2fa,
  onReloadMe,
  tlsEnabled,
  tlsSelfSigned,
  tlsDaysLeft,
  onOpenTlsIssue,
  aiSummary,
  sysVer,
  updStatus,
  isUpdating,
  checkingUpdate,
  showDoneBanner,
  showErrorBanner,
  onCheckUpdate,
  onTriggerUpdate,
  onDismissDone,
  onDismissError,
  onOpenSubView,
  onSwitchGeek,
  toast,
}: {
  username: string
  skin: 'white' | 'black'
  onToggleSkin?: (s: 'white' | 'black') => void
  accent?: AccentPreset
  customAccent?: string
  onChangeAccent?: (preset: AccentPreset, customHex?: string) => void
  networkRegion: 'global' | 'cn'
  onChangeRegion: (region: 'global' | 'cn') => void | Promise<void>
  entranceCode: string
  onSaveEntrance: (slug: string) => Promise<void>
  totpEnabled: boolean
  totpSetup: { secret: string; uri: string; qr_matrix?: boolean[][] } | null
  setTotpSetup: (v: { secret: string; uri: string; qr_matrix?: boolean[][] } | null) => void
  totpCode: string
  setTotpCode: (v: string) => void
  setRecoveryCodes: (v: string[]) => void
  onOpenDisable2fa: () => void
  onReloadMe: () => void
  tlsEnabled?: boolean
  tlsSelfSigned?: boolean
  tlsDaysLeft?: number
  onOpenTlsIssue: () => void
  aiSummary: string
  sysVer: SystemVersionInfo | null
  updStatus: SystemUpdateStatus
  isUpdating: boolean
  checkingUpdate: boolean
  showDoneBanner: boolean
  showErrorBanner: boolean
  onCheckUpdate: () => void | Promise<void>
  onTriggerUpdate: () => void | Promise<void>
  onDismissDone: () => void
  onDismissError: () => void
  onOpenSubView: (view: 'ai' | 'plugins') => void
  onSwitchGeek: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { lang, setLang, t } = useI18n()

  const [pwdModal, setPwdModal] = useState(false)
  const [curPass, setCurPass] = useState('')
  const [newPass, setNewPass] = useState('')
  const [pwdBusy, setPwdBusy] = useState(false)

  const [twoFaModal, setTwoFaModal] = useState(false)
  const [entranceModal, setEntranceModal] = useState(false)
  const [slugDraft, setSlugDraft] = useState(entranceCode)
  const [slugBusy, setSlugBusy] = useState(false)

  const versionText = sysVer?.version || '—'
  const cleanEntrance = (entranceCode || '').trim().replace(/^\/+|\/+$/g, '')
  const langOptions = (['zh', 'zh-TW', 'en', 'ja'] as Lang[]).map((code) => ({
    value: code,
    label: LOCALE_LABELS[code],
  }))

  const statusChip = isUpdating ? (
    <Chip size="sm" variant="soft" className="mono gap-1.5">
      <Spinner size="sm" color="current" />
      <span>{t('正在升级', 'Updating')}</span>
    </Chip>
  ) : updStatus.status === 'failed' && showErrorBanner ? (
    <Chip size="sm" variant="soft" color="danger">
      {t('更新失败', 'Update Failed')}
    </Chip>
  ) : sysVer?.has_update && sysVer.latest_version ? (
    <Chip size="sm" variant="soft" color="warning">
      {t('有新版本 {v}', 'New {v}', { v: sysVer.latest_version })}
    </Chip>
  ) : sysVer?.latest_version ? (
    <Chip size="sm" variant="soft" color="success">
      {t('已是最新', 'Up to Date')}
    </Chip>
  ) : (
    <Chip size="sm" variant="soft">
      {t('运行正常', 'Running')}
    </Chip>
  )

  return (
    <div className="flex-1 min-h-0 overflow-y-auto px-0.5 pb-6">
      <div className="w-full space-y-4">
        {/* Header */}
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-[18px] font-semibold tracking-tight">{t('设置', 'Settings')}</h2>
            <p className="text-[12.5px] text-[var(--text-muted)] mt-0.5">
              {t('常用偏好、账号安全与系统更新，无需复杂菜单即可直接完成。', 'Preferences, security, and updates in one calm workspace.')}
            </p>
          </div>
          <Button size="sm" variant="outline" onPress={onSwitchGeek}>
            {t('极客设置', 'Geek Settings')}
          </Button>
        </div>

        {/* Card 1: Version & Update Hero Card */}
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 space-y-4 shadow-xs">
          <div className="flex flex-wrap items-center justify-between gap-4">
            <div className="flex items-center gap-3.5 min-w-0">
              <div className="shrink-0">
                <PanelLogo size={36} />
              </div>
              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-[15.5px] font-semibold">Panel</span>
                  <Chip size="sm" variant="soft" className="mono text-[11px]">
                    {versionText}
                  </Chip>
                  {statusChip}
                </div>
                <div className="mono text-[11.5px] text-[var(--text-subtle)] mt-0.5 truncate">
                  {[
                    sysVer?.commit && sysVer.commit !== 'dev' ? sysVer.commit : '',
                    sysVer ? `${sysVer.os}/${sysVer.arch}` : '',
                  ]
                    .filter(Boolean)
                    .join(' · ') || t('系统运行环境', 'System Runtime')}
                </div>
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2 shrink-0">
              <Button
                size="sm"
                variant="outline"
                isDisabled={checkingUpdate || isUpdating}
                onPress={() => void onCheckUpdate()}
              >
                {checkingUpdate ? <Spinner size="sm" color="current" /> : <RefreshCw className="w-3.5 h-3.5" />}
                <span>{t('检查更新', 'Check Update')}</span>
              </Button>
              <Button
                size="sm"
                variant={sysVer?.has_update ? 'primary' : 'outline'}
                isDisabled={isUpdating || !!sysVer?.in_container}
                onPress={() => void onTriggerUpdate()}
              >
                <ArrowUpCircle className="w-3.5 h-3.5" />
                <span>
                  {sysVer?.has_update && sysVer.latest_version
                    ? t('立即升级至 {v}', 'Upgrade to {v}', { v: sysVer.latest_version })
                    : t('立即更新', 'Update Now')}
                </span>
              </Button>
            </div>
          </div>

          {sysVer?.in_container && (
            <div className="panel-surface rounded-xl px-3.5 py-2 text-[11.5px] text-[var(--text-muted)] border border-[var(--border)]">
              {t('当前为 Docker 容器部署，请通过拉取最新镜像完成升级。', 'Running in Docker. Upgrade by pulling the latest image.')}
            </div>
          )}

          <UpdateProgressBlock
            updStatus={updStatus}
            isUpdating={isUpdating}
            showDoneBanner={showDoneBanner}
            showErrorBanner={showErrorBanner}
            disableRetry={!!sysVer?.in_container}
            onRetry={() => void onTriggerUpdate()}
            onDismissDone={onDismissDone}
            onDismissError={onDismissError}
          />
        </Card>

        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4 items-start">
        <div className="space-y-4">
        {/* Card 2: Appearance & Habits */}
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl overflow-hidden shadow-xs p-0">
          <div className="divide-y divide-[var(--border)]">
            <div className="px-5 py-3.5 flex flex-wrap items-center justify-between gap-3">
              <div>
                <div className="text-[13.5px] font-medium">{t('外观主题', 'Theme')}</div>
                <div className="text-[11.5px] text-[var(--text-muted)]">{t('选择舒适的浅白或深黑界面', 'Choose light or dark monochrome style')}</div>
              </div>
              <div className="inline-flex items-center p-0.5 rounded-xl border border-[var(--border)] bg-[var(--surface-2)]">
                <button
                  type="button"
                  onClick={() => onToggleSkin?.('white')}
                  className={`h-7 px-3 rounded-lg text-[12px] font-medium inline-flex items-center gap-1.5 cursor-pointer transition-colors ${
                    skin === 'white' ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] shadow-xs' : 'text-[var(--text-muted)] hover:text-[var(--text)]'
                  }`}
                >
                  <Sun className="w-3.5 h-3.5" />
                  <span>{t('浅白', 'Light')}</span>
                </button>
                <button
                  type="button"
                  onClick={() => onToggleSkin?.('black')}
                  className={`h-7 px-3 rounded-lg text-[12px] font-medium inline-flex items-center gap-1.5 cursor-pointer transition-colors ${
                    skin === 'black' ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] shadow-xs' : 'text-[var(--text-muted)] hover:text-[var(--text)]'
                  }`}
                >
                  <Moon className="w-3.5 h-3.5" />
                  <span>{t('深黑', 'Dark')}</span>
                </button>
              </div>
            </div>

            <div className="px-5 py-3.5 flex flex-wrap items-center justify-between gap-3">
              <div>
                <div className="text-[13.5px] font-medium">{t('主题色', 'Accent Color')}</div>
                <div className="text-[11.5px] text-[var(--text-muted)]">{t('默认经典黑白，支持预设或自定义配色', 'Monochrome by default; choose a preset or custom color')}</div>
              </div>
              <AccentColorPicker skin={skin} accent={accent} customAccent={customAccent} onChange={onChangeAccent} />
            </div>

            <div className="px-5 py-3.5 flex flex-wrap items-center justify-between gap-3">
              <div>
                <div className="text-[13.5px] font-medium">{t('界面语言', 'Language')}</div>
                <div className="text-[11.5px] text-[var(--text-muted)]">{t('立即切换界面显示语言', 'Switch display language immediately')}</div>
              </div>
              <div className="w-36">
                <HeroSelect size="sm" value={lang} onChange={(v) => setLang(v as Lang)} options={langOptions} />
              </div>
            </div>

            <div className="px-5 py-3.5 flex flex-wrap items-center justify-between gap-3">
              <div>
                <div className="text-[13.5px] font-medium">{t('下载加速区域', 'Download Mirror')}</div>
                <div className="text-[11.5px] text-[var(--text-muted)]">{t('影响应用镜像与依赖包的默认下载速度', 'Selects upstream mirrors for apps and packages')}</div>
              </div>
              <div className="inline-flex items-center p-0.5 rounded-xl border border-[var(--border)] bg-[var(--surface-2)]">
                <button
                  type="button"
                  onClick={() => void onChangeRegion('global')}
                  className={`h-7 px-3 rounded-lg text-[12px] font-medium cursor-pointer transition-colors ${
                    networkRegion !== 'cn' ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] shadow-xs' : 'text-[var(--text-muted)] hover:text-[var(--text)]'
                  }`}
                >
                  {t('国外直连', 'Global')}
                </button>
                <button
                  type="button"
                  onClick={() => void onChangeRegion('cn')}
                  className={`h-7 px-3 rounded-lg text-[12px] font-medium cursor-pointer transition-colors ${
                    networkRegion === 'cn' ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] shadow-xs' : 'text-[var(--text-muted)] hover:text-[var(--text)]'
                  }`}
                >
                  {t('国内加速', 'China CN')}
                </button>
              </div>
            </div>

            <div className="px-5 py-3.5 flex flex-wrap items-center justify-between gap-3">
              <div>
                <div className="text-[13.5px] font-medium">{t('操作模式', 'Interface Mode')}</div>
                <div className="text-[11.5px] text-[var(--text-muted)]">{t('当前为小白模式，可随时切换至完整极客视图', 'Currently in Simple Mode')}</div>
              </div>
              <Button size="sm" variant="outline" onPress={onSwitchGeek}>
                {t('切换极客模式', 'Switch to Geek')}
              </Button>
            </div>
          </div>
        </Card>

        {/* Card 4: AI Assistant & Extensions */}
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl overflow-hidden shadow-xs p-0">
          <div className="divide-y divide-[var(--border)]">
            <button
              type="button"
              onClick={() => onOpenSubView('ai')}
              className="w-full px-5 py-3.5 flex items-center justify-between gap-3 text-left cursor-pointer hover:bg-[var(--surface-hover)]/50 transition-colors"
            >
              <div className="flex items-center gap-3 min-w-0">
                <div className="w-8 h-8 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center shrink-0">
                  <Sparkles className="w-4 h-4 text-[var(--text-muted)]" />
                </div>
                <div className="min-w-0">
                  <div className="text-[13.5px] font-medium">{t('AI 运维助手', 'AI Assistant')}</div>
                  <div className="text-[11.5px] text-[var(--text-muted)] truncate">
                    {aiSummary || t('推荐使用 Cloudflare 免费 AI，每日免费额度', 'Cloudflare Free AI recommended')}
                  </div>
                </div>
              </div>
              <div className="flex items-center gap-1 text-[12px] text-[var(--text-muted)] shrink-0">
                <span>{t('配置', 'Configure')}</span>
                <ChevronRight className="w-4 h-4" />
              </div>
            </button>

            <button
              type="button"
              onClick={() => onOpenSubView('plugins')}
              className="w-full px-5 py-3.5 flex items-center justify-between gap-3 text-left cursor-pointer hover:bg-[var(--surface-hover)]/50 transition-colors"
            >
              <div className="flex items-center gap-3 min-w-0">
                <div className="w-8 h-8 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center shrink-0">
                  <Puzzle className="w-4 h-4 text-[var(--text-muted)]" />
                </div>
                <div className="min-w-0">
                  <div className="text-[13.5px] font-medium">{t('功能模块与工具包', 'Modules & Tool-Packs')}</div>
                  <div className="text-[11.5px] text-[var(--text-muted)] truncate">
                    {t('按需开关内置功能，浏览 14 个官方运维工具包', 'Toggle built-in modules and browse 14 official tool-packs')}
                  </div>
                </div>
              </div>
              <div className="flex items-center gap-1 text-[12px] text-[var(--text-muted)] shrink-0">
                <span>{t('管理', 'Manage')}</span>
                <ChevronRight className="w-4 h-4" />
              </div>
            </button>
          </div>
        </Card>
        </div>

        {/* Card 3: Account & Security (inline modals) */}
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl overflow-hidden shadow-xs p-0">
          <div className="divide-y divide-[var(--border)]">
            <div className="px-5 py-3.5 flex flex-wrap items-center justify-between gap-3">
              <div className="flex items-center gap-3 min-w-0">
                <div className="w-8 h-8 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center shrink-0">
                  <KeyRound className="w-4 h-4 text-[var(--text-muted)]" />
                </div>
                <div className="min-w-0">
                  <div className="text-[13.5px] font-medium">{t('登录密码', 'Login Password')}</div>
                  <div className="mono text-[11.5px] text-[var(--text-muted)] truncate">{username}</div>
                </div>
              </div>
              <Button
                size="sm"
                variant="outline"
                onPress={() => {
                  setCurPass('')
                  setNewPass('')
                  setPwdModal(true)
                }}
              >
                {t('修改密码', 'Change Password')}
              </Button>
            </div>

            <div className="px-5 py-3.5 flex flex-wrap items-center justify-between gap-3">
              <div className="flex items-center gap-3 min-w-0">
                <div className="w-8 h-8 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center shrink-0">
                  <ShieldCheck className="w-4 h-4 text-[var(--text-muted)]" />
                </div>
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="text-[13.5px] font-medium">{t('双因素认证 (2FA)', 'Two-Factor Auth (2FA)')}</span>
                    <Chip size="sm" variant="soft" className="mono gap-1 text-[10.5px] h-5">
                      <StatusDot ok={totpEnabled} />
                      <span>{totpEnabled ? t('已开启', 'On') : t('未开启', 'Off')}</span>
                    </Chip>
                  </div>
                  <div className="text-[11.5px] text-[var(--text-muted)]">
                    {t('登录时输入手机验证器动态码，防止密码泄露', 'Require a 6-digit code from your authenticator app')}
                  </div>
                </div>
              </div>
              <Button
                size="sm"
                variant="outline"
                onPress={() => {
                  if (totpEnabled) {
                    onOpenDisable2fa()
                  } else {
                    setTwoFaModal(true)
                  }
                }}
              >
                {totpEnabled ? t('管理 / 停用', 'Manage') : t('开启 2FA', 'Enable 2FA')}
              </Button>
            </div>

            <div className="px-5 py-3.5 flex flex-wrap items-center justify-between gap-3">
              <div className="flex items-center gap-3 min-w-0">
                <div className="w-8 h-8 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center shrink-0">
                  <Lock className="w-4 h-4 text-[var(--text-muted)]" />
                </div>
                <div className="min-w-0">
                  <div className="text-[13.5px] font-medium">{t('面板 HTTPS 证书', 'Panel HTTPS Certificate')}</div>
                  <div className="text-[11.5px] text-[var(--text-muted)]">
                    {tlsEnabled
                      ? tlsSelfSigned
                        ? t('自签加密中（可绑定域名签发正式证书）', 'Self-signed active (bind a domain for trusted TLS)')
                        : t('正式证书{d}', 'Trusted certificate{d}', {
                            d: tlsDaysLeft ? t(' · 剩 {n} 天', ' · {n}d left', { n: tlsDaysLeft }) : '',
                          })
                      : t('当前未启用 HTTPS 加密', 'HTTPS is currently disabled')}
                  </div>
                </div>
              </div>
              <Button size="sm" variant="outline" onPress={onOpenTlsIssue}>
                {t('签发正式证书', 'Issue Trusted Cert')}
              </Button>
            </div>

            <div className="px-5 py-3.5 flex flex-wrap items-center justify-between gap-3">
              <div className="flex items-center gap-3 min-w-0">
                <div className="w-8 h-8 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center shrink-0">
                  <Globe className="w-4 h-4 text-[var(--text-muted)]" />
                </div>
                <div className="min-w-0">
                  <div className="text-[13.5px] font-medium">{t('安全登录入口', 'Secret Login Entrance')}</div>
                  <div className="mono text-[11.5px] text-[var(--text-muted)]">
                    {cleanEntrance ? `/${cleanEntrance}` : t('未开启（直接访问根路径登录）', 'Disabled (direct root login)')}
                  </div>
                </div>
              </div>
              <Button
                size="sm"
                variant="outline"
                onPress={() => {
                  setSlugDraft(entranceCode || '')
                  setEntranceModal(true)
                }}
              >
                {t('修改入口', 'Edit Entrance')}
              </Button>
            </div>
          </div>
        </Card>
        </div>

        {/* Footer subtle Geek handoff */}
        <div className="flex flex-wrap items-center justify-between gap-2 px-1 text-[12px] text-[var(--text-subtle)]">
          <span>{t('需要 IP 白名单、API Token、多用户权限或离线更新？', 'Need IP whitelist, API tokens, RBAC, or offline updates?')}</span>
          <button
            type="button"
            onClick={onSwitchGeek}
            className="text-[var(--text-muted)] hover:text-[var(--text)] font-medium cursor-pointer transition-colors"
          >
            {t('切换至完整极客设置 →', 'Switch to full Geek Settings →')}
          </button>
        </div>
      </div>

      {/* Inline Password Modal */}
      {pwdModal && (
        <Modal title={t('修改登录密码', 'Change Login Password')} onClose={() => setPwdModal(false)} widthClass="max-w-sm">
          <div className="space-y-3">
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('当前密码', 'Current Password')}</Label>
              <Input
                type="password"
                className="mono h-8 w-full"
                placeholder={t('请输入当前密码', 'Enter current password')}
                value={curPass}
                onChange={(e) => setCurPass(e.target.value)}
              />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('新密码（至少 8 位）', 'New Password (min 8 chars)')}</Label>
              <Input
                type="password"
                className="mono h-8 w-full"
                placeholder={t('请输入新密码', 'Enter new password')}
                value={newPass}
                onChange={(e) => setNewPass(e.target.value)}
              />
            </div>
            <div className="flex justify-end gap-2 pt-1">
              <Button size="sm" variant="outline" onPress={() => setPwdModal(false)}>
                {t('取消', 'Cancel')}
              </Button>
              <Button
                size="sm"
                variant="primary"
                isDisabled={pwdBusy || !curPass || newPass.length < 8}
                onPress={async () => {
                  setPwdBusy(true)
                  try {
                    await api('/api/v1/settings/password', {
                      method: 'PUT',
                      body: JSON.stringify({ current_password: curPass, new_password: newPass }),
                    })
                    toast(t('登录密码已更新', 'Password updated'))
                    setPwdModal(false)
                  } finally {
                    setPwdBusy(false)
                  }
                }}
              >
                {t('保存密码', 'Save Password')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {/* Inline 2FA Setup Modal */}
      {twoFaModal && (
        <Modal title={t('开启双因素认证 (2FA)', 'Enable Two-Factor Auth (2FA)')} onClose={() => setTwoFaModal(false)} widthClass="max-w-sm">
          <div className="space-y-3">
            {!totpSetup ? (
              <>
                <p className="text-[12.5px] text-[var(--text-muted)] leading-relaxed">
                  {t('生成绑定二维码后，使用 Google Authenticator / 1Password 等验证器扫码即可启用。', 'Generate a QR code and scan it with your authenticator app to activate 2FA.')}
                </p>
                <div className="flex justify-end gap-2">
                  <Button size="sm" variant="outline" onPress={() => setTwoFaModal(false)}>
                    {t('取消', 'Cancel')}
                  </Button>
                  <Button
                    size="sm"
                    variant="primary"
                    onPress={async () => {
                      const res = await api<{ secret: string; uri: string; qr_matrix?: boolean[][] }>('/api/v1/auth/2fa/setup', { method: 'POST' })
                      setTotpSetup(res)
                    }}
                  >
                    {t('生成二维码', 'Generate QR')}
                  </Button>
                </div>
              </>
            ) : (
              <>
                {totpSetup.qr_matrix && (
                  <div className="flex justify-center p-2.5 panel-surface rounded-xl">
                    <QrCodeSvg matrix={totpSetup.qr_matrix} size={160} alt="TOTP QR" />
                  </div>
                )}
                <div className="panel-surface p-2.5 mono text-[11px] break-all">
                  {t('手动密钥:', 'Secret:')} <strong>{totpSetup.secret}</strong>
                </div>
                <div>
                  <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('输入 6 位动态验证码', '6-Digit Code')}</Label>
                  <Input
                    className="mono h-8 w-full"
                    placeholder="123456"
                    value={totpCode}
                    onChange={(e) => setTotpCode(e.target.value)}
                  />
                </div>
                <div className="flex justify-end gap-2 pt-1">
                  <Button size="sm" variant="outline" onPress={() => setTwoFaModal(false)}>
                    {t('取消', 'Cancel')}
                  </Button>
                  <Button
                    size="sm"
                    variant="primary"
                    isDisabled={totpCode.trim().length < 6}
                    onPress={async () => {
                      const res = await api<{ recovery_codes?: string[] }>('/api/v1/auth/2fa/enable', {
                        method: 'POST',
                        body: JSON.stringify({ code: totpCode }),
                      })
                      toast(t('2FA 已启用', '2FA enabled'))
                      setTotpSetup(null)
                      setTotpCode('')
                      setTwoFaModal(false)
                      if (res?.recovery_codes && res.recovery_codes.length > 0) {
                        setRecoveryCodes(res.recovery_codes)
                      }
                      onReloadMe()
                    }}
                  >
                    {t('验证并启用', 'Verify & Enable')}
                  </Button>
                </div>
              </>
            )}
          </div>
        </Modal>
      )}

      {/* Inline Secret Entrance Modal */}
      {entranceModal && (
        <Modal title={t('设置安全登录入口', 'Edit Secret Entrance')} onClose={() => setEntranceModal(false)} widthClass="max-w-sm">
          <div className="space-y-3">
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">
                {t('入口路径后缀（留空则关闭入口保护）', 'Entrance slug (leave blank to disable)')}
              </Label>
              <Input
                className="mono h-8 w-full"
                placeholder="panel"
                value={slugDraft}
                onChange={(e) => setSlugDraft(e.target.value)}
              />
              {slugDraft.trim() && (
                <div className="mono text-[10.5px] text-[var(--text-subtle)] mt-1 break-all">
                  /{slugDraft.trim().replace(/^\/+|\/+$/g, '')}
                </div>
              )}
            </div>
            <div className="flex justify-end gap-2 pt-1">
              <Button size="sm" variant="outline" onPress={() => setEntranceModal(false)}>
                {t('取消', 'Cancel')}
              </Button>
              <Button
                size="sm"
                variant="primary"
                isDisabled={slugBusy}
                onPress={async () => {
                  setSlugBusy(true)
                  try {
                    await onSaveEntrance(slugDraft.trim())
                    setEntranceModal(false)
                  } finally {
                    setSlugBusy(false)
                  }
                }}
              >
                {t('保存入口', 'Save')}
              </Button>
            </div>
          </div>
        </Modal>
      )}
    </div>
  )
}
