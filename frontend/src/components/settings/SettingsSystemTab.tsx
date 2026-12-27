import React, { useState } from 'react'
import { Button, Card, Chip, Input, Label, Spinner, TextArea } from '@heroui/react'
import {
  AlertTriangle,
  ArrowUpCircle,
  CheckCircle2,
  ChevronDown,
  Copy,
  ExternalLink,
  RefreshCw,
  Terminal,
  Trash2,
  Upload,
} from 'lucide-react'
import { api, copyText } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { PanelLogo } from '../PanelLogo'
import {
  AutoScrollPre,
  ConfirmDialog,
  HeroCheckbox,
  HeroProgress,
  HeroSelect,
  Modal,
} from '../UiPrimitives'

export interface PanelTLSStatus {
  tls_enabled: boolean
  source: string
  self_signed: boolean
  fingerprint: string
  subject: string
  issuer: string
  dns_names: string[]
  ip_addresses: string[]
  not_before: number
  not_after: number
  days_left: number
  has_acme_file: boolean
  acme_renew_timer_active: boolean
  auto_renew_enabled?: boolean
  panel_https_cert_id: string
}

export interface SystemUpdateStatus {
  id: string
  mode: string
  status: 'idle' | 'uploading' | 'running' | 'restarting' | 'done' | 'failed'
  target: string
  progress: number
  stage: string
  log: string
  version?: string
  build_time?: string
  started_at?: number
  finished_at?: number
}

export interface SystemVersionInfo {
  version: string
  commit?: string
  build_time: string
  os: string
  arch: string
  mode?: 'server' | 'agent'
  is_agent?: boolean
  service_name?: string
  in_container?: boolean
  update_repo: string
  update_url: string
  latest_version?: string
  release_url?: string
  has_update?: boolean
  tls_enabled?: boolean
  tls_self_signed?: boolean
  tls_fingerprint?: string
}

export const ACTIVE_UPDATE_STORAGE_KEY = 'panel:active-update-id'

const UPDATE_ERROR_HINT_RE = /(error|failed|rolling back|timed out|invalid|refused|exit(?:ed)?|denied|not found|unreachable)/i

export function extractUpdateErrorSummary(updStatus: SystemUpdateStatus): string {
  const lines = (updStatus.log || '')
    .split(/\r?\n/)
    .map((l) => l.trim())
    .filter(Boolean)
  for (let i = lines.length - 1; i >= 0; i--) {
    if (UPDATE_ERROR_HINT_RE.test(lines[i])) {
      const cleaned = lines[i].replace(/^\[Panel\]\s*/i, '').trim()
      if (cleaned) {
        return cleaned.length > 180 ? `${cleaned.slice(0, 180)}…` : cleaned
      }
    }
  }
  return updStatus.stage || ''
}

export function UpdateProgressBlock({
  updStatus,
  isUpdating,
  showDoneBanner,
  showErrorBanner,
  onRetry,
  onDismissDone,
  onDismissError,
  disableRetry = false,
}: {
  updStatus: SystemUpdateStatus
  isUpdating: boolean
  showDoneBanner: boolean
  showErrorBanner: boolean
  onRetry?: () => void
  onDismissDone: () => void
  onDismissError: () => void
  disableRetry?: boolean
}) {
  const { t } = useI18n()
  const [logExpanded, setLogExpanded] = useState(false)

  if (isUpdating) {
    const pct = Math.max(0, Math.min(100, Math.round(updStatus.progress || 0)))
    const stageText =
      updStatus.stage ||
      (updStatus.status === 'uploading'
        ? t('正在上传安装包...', 'Uploading package...')
        : updStatus.status === 'restarting'
          ? t('正在等待服务平滑重启...', 'Waiting for service restart...')
          : t('正在准备并执行更新...', 'Preparing and applying update...'))
    return (
      <div className="panel-surface rounded-xl px-4 py-3.5 space-y-2.5" role="status" aria-live="polite">
        <div className="flex items-center justify-between gap-3">
          <div className="flex items-center gap-2 min-w-0">
            <span className="inline-block w-2 h-2 rounded-full bg-[var(--text)] animate-pulse shrink-0" />
            <span className="text-[12.5px] font-medium truncate">{stageText}</span>
          </div>
          <span className="mono text-[12px] text-[var(--text-muted)] shrink-0">{pct}%</span>
        </div>
        <HeroProgress value={pct} ariaLabel={t('系统更新进度', 'System update progress')} />
      </div>
    )
  }

  if (updStatus.status === 'done' && showDoneBanner) {
    return (
      <div
        className="rounded-xl border border-[var(--border-strong)] bg-[var(--surface-2)] px-4 py-3 flex flex-wrap items-center justify-between gap-3"
        role="status"
      >
        <div className="flex items-center gap-2.5 min-w-0">
          <CheckCircle2 className="w-4 h-4 text-emerald-600 dark:text-emerald-400 shrink-0" />
          <span className="text-[12.5px] font-medium">
            {t('更新完成，刷新页面即可启用新版本。', 'Update completed. Reload the page to use the new version.')}
          </span>
        </div>
        <div className="flex items-center gap-2 shrink-0">
          <Button size="sm" variant="primary" onPress={() => window.location.reload()}>
            {t('刷新页面', 'Reload Page')}
          </Button>
          <Button size="sm" variant="ghost" onPress={onDismissDone}>
            {t('关闭', 'Close')}
          </Button>
        </div>
      </div>
    )
  }

  if (updStatus.status === 'failed' && showErrorBanner) {
    const summary = extractUpdateErrorSummary(updStatus)
    const hasLog = Boolean(updStatus.log && updStatus.log.trim().length > 0)
    return (
      <div
        className="rounded-xl border px-4 py-3.5 space-y-3"
        style={{
          background: 'var(--danger-bg)',
          borderColor: 'var(--danger-border)',
          color: 'var(--danger-text)',
        }}
        role="alert"
      >
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="flex items-start gap-2.5 min-w-0 flex-1">
            <AlertTriangle className="w-4 h-4 shrink-0 mt-0.5" />
            <div className="min-w-0 space-y-0.5">
              <div className="text-[13px] font-semibold">
                {updStatus.stage || t('更新失败', 'Update failed')}
              </div>
              {summary && summary !== updStatus.stage && (
                <div className="mono text-[11.5px] opacity-90 break-words">{summary}</div>
              )}
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-1.5 shrink-0">
            {onRetry && (
              <Button size="sm" variant="outline" isDisabled={disableRetry} onPress={onRetry}>
                {t('重试更新', 'Retry')}
              </Button>
            )}
            {hasLog && (
              <Button size="sm" variant="ghost" onPress={() => setLogExpanded((prev) => !prev)}>
                {logExpanded ? t('收起错误日志', 'Hide Error Log') : t('查看错误日志', 'View Error Log')}
              </Button>
            )}
            <Button size="sm" variant="ghost" onPress={onDismissError}>
              {t('忽略', 'Dismiss')}
            </Button>
          </div>
        </div>
        {hasLog && logExpanded && (
          <AutoScrollPre text={updStatus.log} className="h-44" />
        )}
      </div>
    )
  }

  return null
}

const CLI_RESCUE_ITEMS: { cmd: string; descZh: string; descEn: string }[] = [
  { cmd: 'panel info', descZh: '查看当前版本、监听端口与安全入口', descEn: 'Inspect version, ports & entrance' },
  { cmd: 'panel update', descZh: '命令行一键升级（失败自动回滚）', descEn: 'Upgrade via CLI (auto-rollback)' },
  { cmd: 'panel reset-password', descZh: '紧急重置管理员密码', descEn: 'Reset administrator password' },
  { cmd: 'panel reset-2fa', descZh: '紧急关闭双因素认证 (2FA)', descEn: 'Disable two-factor auth (2FA)' },
  { cmd: 'panel reset-https', descZh: '紧急重置 IP 白名单与自签证书', descEn: 'Reset whitelist and self-signed TLS' },
]

export function SettingsAboutTab({
  sysVer,
  updRepo,
  setUpdRepo,
  updURL,
  setUpdURL,
  updStatus,
  isUpdating,
  checkingUpdate,
  showDoneBanner,
  showErrorBanner,
  onCheckUpdate,
  onTriggerUpdate,
  onDismissDone,
  onDismissError,
  updateUploadRef,
  uploadOfflineBinary,
  setUninstallText,
  setKeepData,
  setUninstallModal,
  toast,
}: {
  sysVer: SystemVersionInfo | null
  updRepo: string
  setUpdRepo: (v: string) => void
  updURL: string
  setUpdURL: (v: string) => void
  updStatus: SystemUpdateStatus
  isUpdating: boolean
  checkingUpdate: boolean
  showDoneBanner: boolean
  showErrorBanner: boolean
  onCheckUpdate: () => void | Promise<void>
  onTriggerUpdate: () => void | Promise<void>
  onDismissDone: () => void
  onDismissError: () => void
  updateUploadRef: React.RefObject<HTMLInputElement | null>
  uploadOfflineBinary: (f: File) => void
  setUninstallText: (v: string) => void
  setKeepData: (v: boolean) => void
  setUninstallModal: (v: boolean) => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()

  const versionText = sysVer?.version || '—'
  const metaParts = [
    sysVer?.commit && sysVer.commit !== 'dev' ? sysVer.commit : '',
    sysVer ? `${sysVer.os}/${sysVer.arch}` : '',
    sysVer?.build_time || '',
  ].filter(Boolean)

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
      {t('发现新版本 {v}', 'Update {v}', { v: sysVer.latest_version })}
    </Chip>
  ) : sysVer?.latest_version ? (
    <Chip size="sm" variant="soft" color="success">
      {t('已是最新版本', 'Up to Date')}
    </Chip>
  ) : (
    <Chip size="sm" variant="soft">
      {t('运行正常', 'Running')}
    </Chip>
  )

  return (
    <div className="w-full space-y-4 pb-6">
      {/* Hero Version & Update Card */}
      <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 sm:p-6 space-y-4 shadow-xs">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex items-center gap-3.5 min-w-0">
            <div className="shrink-0">
              <PanelLogo size={40} />
            </div>
            <div className="min-w-0 space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <h2 className="text-[17px] font-semibold tracking-tight leading-none">Panel</h2>
                <Chip size="sm" variant="soft" className="mono text-[11px]">
                  {versionText}
                </Chip>
                {statusChip}
                {sysVer?.is_agent && (
                  <Chip size="sm" variant="soft" className="text-[10px] mono">
                    Agent · {sysVer.service_name || 'panel-agent'}
                  </Chip>
                )}
                {sysVer?.in_container && (
                  <Chip size="sm" variant="soft" className="text-[10px] mono">
                    Docker
                  </Chip>
                )}
              </div>
              {metaParts.length > 0 && (
                <div className="mono text-[11.5px] text-[var(--text-subtle)] truncate">
                  {metaParts.join(' · ')}
                </div>
              )}
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2 shrink-0">
            {sysVer?.release_url && (
              <a
                href={sysVer.release_url}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1 text-[12px] text-[var(--text-muted)] hover:text-[var(--text)] px-2 py-1 transition-colors"
              >
                <span>{t('发布说明', 'Release Notes')}</span>
                <ExternalLink className="w-3 h-3" />
              </a>
            )}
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
          <div className="panel-surface rounded-xl px-3.5 py-2.5 text-[12px] text-[var(--text-muted)] border border-[var(--border)]">
            {t(
              '当前运行在 Docker 容器中，请通过更新镜像升级：',
              'Running inside Docker. Upgrade by pulling or rebuilding the image: ',
            )}
            <code className="mono text-[var(--text)]">docker compose pull && docker compose up -d</code>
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
      {/* Collapsed Advanced Update & Offline Package */}
      <details className="group bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl shadow-xs overflow-hidden">
        <summary className="list-none cursor-pointer px-5 py-3.5 flex items-center justify-between gap-2 text-[13px] font-medium hover:bg-[var(--surface-hover)]/40 transition-colors">
          <div className="flex items-center gap-2">
            <Upload className="w-4 h-4 text-[var(--text-muted)]" />
            <span>{t('高级更新与离线安装包', 'Advanced Update & Offline Package')}</span>
          </div>
          <ChevronDown className="w-4 h-4 text-[var(--text-subtle)] transition-transform group-open:rotate-180" />
        </summary>
        <div className="px-5 pb-5 pt-3 border-t border-[var(--border)] space-y-4">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">
                {t('GitHub 仓库 (owner/repo)', 'GitHub Repository (owner/repo)')}
              </Label>
              <Input
                className="mono h-8 w-full"
                placeholder="lqqai/Panel"
                value={updRepo}
                onChange={(e) => setUpdRepo(e.target.value)}
              />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">
                {t('自定义二进制 / .gz 直链 (可选)', 'Custom binary / .gz URL (optional)')}
              </Label>
              <Input
                className="mono h-8 w-full"
                placeholder="https://example.com/panel-server-linux-amd64.gz"
                value={updURL}
                onChange={(e) => setUpdURL(e.target.value)}
              />
            </div>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
            <span className="text-[11.5px] text-[var(--text-muted)]">
              {t(
                '升级前自动备份数据库并校验架构与签名，健康检查失败将自动回滚。',
                'Automatically backs up the DB, validates the binary, and rolls back if health checks fail.',
              )}
            </span>
            <Button
              size="sm"
              variant="outline"
              isDisabled={isUpdating || !!sysVer?.in_container}
              onPress={() => updateUploadRef.current?.click()}
            >
              <Upload className="w-3.5 h-3.5" />
              <span>{t('上传离线安装包', 'Upload Offline Binary')}</span>
            </Button>
          </div>
          <input
            ref={updateUploadRef}
            type="file"
            className="hidden"
            onChange={(e) => {
              const f = e.target.files?.[0]
              if (!f) return
              uploadOfflineBinary(f)
              e.target.value = ''
            }}
          />
        </div>
      </details>

      {/* Collapsed CLI Rescue Cheatsheet */}
      <details className="group bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl shadow-xs overflow-hidden">
        <summary className="list-none cursor-pointer px-5 py-3.5 flex items-center justify-between gap-2 text-[13px] font-medium hover:bg-[var(--surface-hover)]/40 transition-colors">
          <div className="flex items-center gap-2">
            <Terminal className="w-4 h-4 text-[var(--text-muted)]" />
            <span>{t('命令行救援速查 (/usr/local/bin/panel)', 'CLI Rescue Cheatsheet (/usr/local/bin/panel)')}</span>
          </div>
          <ChevronDown className="w-4 h-4 text-[var(--text-subtle)] transition-transform group-open:rotate-180" />
        </summary>
        <div className="divide-y divide-[var(--border)] border-t border-[var(--border)]">
          {CLI_RESCUE_ITEMS.map((item) => (
            <div key={item.cmd} className="px-5 py-3 flex flex-wrap items-center justify-between gap-2.5">
              <div className="min-w-0 space-y-0.5">
                <code className="mono text-[12px] font-medium text-[var(--text)]">{item.cmd}</code>
                <div className="text-[11.5px] text-[var(--text-muted)]">{t(item.descZh, item.descEn)}</div>
              </div>
              <Button
                size="sm"
                variant="outline"
                onPress={async () => {
                  await copyText(item.cmd)
                  toast(t('已复制命令', 'Command copied'))
                }}
              >
                <Copy className="w-3.5 h-3.5" />
                <span>{t('复制', 'Copy')}</span>
              </Button>
            </div>
          ))}
        </div>
      </details>
      </div>

      {/* Restrained Danger Zone */}
      <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl px-5 py-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3 shadow-xs">
        <div className="space-y-0.5">
          <div className="text-[13px] font-semibold text-[var(--danger-text)]">{t('卸载 Panel', 'Uninstall Panel')}</div>
          <div className="text-[12px] text-[var(--text-muted)]">
            {t(
              '清理面板服务与托管规则，业务容器、网站与数据目录可选择保留。',
              'Removes Panel service and managed rules while letting you keep apps, sites, and data.',
            )}
          </div>
        </div>
        <Button
          size="sm"
          variant="danger-soft"
          className="shrink-0"
          onPress={() => {
            setUninstallText('')
            setKeepData(false)
            setUninstallModal(true)
          }}
        >
          <Trash2 className="w-3.5 h-3.5" />
          <span>{t('卸载面板', 'Uninstall')}</span>
        </Button>
      </Card>
    </div>
  )
}

export function SettingsSystemModals({
  uninstallModal,
  setUninstallModal,
  keepData,
  setKeepData,
  uninstallText,
  setUninstallText,
  tlsIssueModal,
  setTlsIssueModal,
  tlsTarget,
  setTlsTarget,
  tlsMode,
  setTlsMode,
  tlsWebroot,
  setTlsWebroot,
  tlsEmail,
  setTlsEmail,
  tlsUploadModal,
  setTlsUploadModal,
  tlsCertPEM,
  setTlsCertPEM,
  tlsKeyPEM,
  setTlsKeyPEM,
  tlsResetConfirm,
  setTlsResetConfirm,
  setTlsStatus,
  toast,
}: {
  uninstallModal: boolean
  setUninstallModal: (v: boolean) => void
  keepData: boolean
  setKeepData: (v: boolean) => void
  uninstallText: string
  setUninstallText: (v: string) => void
  tlsIssueModal: boolean
  setTlsIssueModal: (v: boolean) => void
  tlsTarget: string
  setTlsTarget: (v: string) => void
  tlsMode: 'webroot' | 'standalone'
  setTlsMode: (v: 'webroot' | 'standalone') => void
  tlsWebroot: string
  setTlsWebroot: (v: string) => void
  tlsEmail: string
  setTlsEmail: (v: string) => void
  tlsUploadModal: boolean
  setTlsUploadModal: (v: boolean) => void
  tlsCertPEM: string
  setTlsCertPEM: (v: string) => void
  tlsKeyPEM: string
  setTlsKeyPEM: (v: string) => void
  tlsResetConfirm: boolean
  setTlsResetConfirm: (v: boolean) => void
  setTlsStatus: (v: PanelTLSStatus | null) => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  return (
    <>
      {uninstallModal && (
        <Modal title={t('高危操作 · 一键卸载 Panel', 'Danger · Uninstall Panel')} onClose={() => setUninstallModal(false)} widthClass="max-w-md">
          <div className="space-y-3">
            <div className="text-[12px] text-[var(--text-muted)] space-y-1">
              <div>
                •{' '}
                {t(
                  '将停止并删除 panel-server / panel-agent systemd 服务、二进制文件及面板托管的 nftables 规则。',
                  'Stops and removes panel-server / panel-agent systemd services, binaries, and panel nftables rules.',
                )}
              </div>
              <div>
                •{' '}
                {t(
                  '不会删除您的 Docker 容器、Nginx/OpenResty 站点配置及服务器业务文件。',
                  'Will NOT remove your Docker containers, Nginx/OpenResty configs, or application data.',
                )}
              </div>
            </div>
            <HeroCheckbox
              checked={keepData}
              onChange={setKeepData}
              label={
                <span>
                  {t('保留数据目录', 'Keep data directory')} (<span className="mono">/opt/panel/data</span>)
                </span>
              }
            />
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">
                {t('请输入', 'Type')} <span className="mono font-semibold">UNINSTALL</span> {t('以确认执行', 'to confirm')}
              </Label>
              <Input className="mono h-8 w-full" placeholder="UNINSTALL" value={uninstallText} onChange={(e) => setUninstallText(e.target.value)} />
            </div>
            <div className="flex justify-end gap-2 pt-2">
              <Button size="sm" variant="outline" onPress={() => setUninstallModal(false)}>
                {t('取消', 'Cancel')}
              </Button>
              <Button
                size="sm"
                variant="danger"
                isDisabled={uninstallText !== 'UNINSTALL'}
                onPress={async () => {
                  const res = await api<{ message: string }>('/api/v1/system/uninstall', {
                    method: 'POST',
                    confirm: true,
                    body: JSON.stringify({ confirm_text: uninstallText, keep_data: keepData }),
                  })
                  toast(res.message || t('面板正在卸载', 'Uninstalling panel...'))
                  setUninstallModal(false)
                }}
              >
                {t('确认一键卸载', 'Confirm Uninstall')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {tlsIssueModal && (
        <Modal title={t("一键签发面板 Let's Encrypt 证书", "Issue Panel Let's Encrypt Cert")} onClose={() => setTlsIssueModal(false)} widthClass="max-w-md">
          <div className="space-y-3">
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('域名或公网 IP（IP 自动签发短期证书）', 'Domain or Public IP')}</Label>
              <Input className="mono h-8 w-full" placeholder="e.g. panel.example.com or 203.0.113.10" value={tlsTarget} onChange={(e) => setTlsTarget(e.target.value)} />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('HTTP-01 验证模式', 'HTTP-01 Mode')}</Label>
              <HeroSelect
                value={tlsMode}
                onChange={(v) => setTlsMode(v as typeof tlsMode)}
                options={[
                  { value: 'webroot', label: t('Webroot (80端口已有 Nginx/网站服务)', 'Webroot (existing Nginx on :80)') },
                  { value: 'standalone', label: t('Standalone (临时占用本机 80 端口)', 'Standalone (uses port 80)') },
                ]}
              />
            </div>
            {tlsMode === 'webroot' && (
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('Webroot 路径', 'Webroot Path')}</Label>
                <Input className="mono h-8 w-full" value={tlsWebroot} onChange={(e) => setTlsWebroot(e.target.value)} />
              </div>
            )}
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('通知邮箱 (可选)', 'Email (optional)')}</Label>
              <Input className="mono h-8 w-full" placeholder="admin@example.com" value={tlsEmail} onChange={(e) => setTlsEmail(e.target.value)} />
            </div>
            <div className="flex justify-end gap-2 pt-1">
              <Button size="sm" variant="outline" onPress={() => setTlsIssueModal(false)}>
                {t('取消', 'Cancel')}
              </Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  await api('/api/v1/settings/tls/issue', {
                    method: 'POST',
                    nodeId: 'local',
                    body: JSON.stringify({ target: tlsTarget.trim(), mode: tlsMode, webroot: tlsWebroot.trim(), email: tlsEmail.trim() }),
                  })
                  toast(t('已发起证书签发任务，请在右上角任务流查看进度', 'Certificate issuance task started'))
                  setTlsIssueModal(false)
                }}
              >
                {t('开始签发', 'Issue')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {tlsUploadModal && (
        <Modal title={t('上传面板自定义 PEM 证书', 'Upload Custom Panel PEM Cert')} onClose={() => setTlsUploadModal(false)} widthClass="max-w-lg">
          <div className="space-y-3">
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">Certificate / Fullchain PEM</Label>
              <TextArea className="mono w-full min-h-[120px] text-[11px]" placeholder="-----BEGIN CERTIFICATE-----" value={tlsCertPEM} onChange={(e) => setTlsCertPEM(e.target.value)} />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">Private Key PEM</Label>
              <TextArea className="mono w-full min-h-[120px] text-[11px]" placeholder="-----BEGIN PRIVATE KEY-----" value={tlsKeyPEM} onChange={(e) => setTlsKeyPEM(e.target.value)} />
            </div>
            <div className="flex justify-end gap-2 pt-1">
              <Button size="sm" variant="outline" onPress={() => setTlsUploadModal(false)}>
                {t('取消', 'Cancel')}
              </Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  const res = await api<PanelTLSStatus>('/api/v1/settings/tls/upload', {
                    method: 'POST',
                    nodeId: 'local',
                    body: JSON.stringify({ cert_pem: tlsCertPEM, key_pem: tlsKeyPEM }),
                  })
                  setTlsStatus(res)
                  toast(t('PEM 证书已热加载生效', 'PEM certificate uploaded and active'))
                  setTlsUploadModal(false)
                  setTlsCertPEM('')
                  setTlsKeyPEM('')
                }}
              >
                {t('校验并热加载', 'Validate & Activate')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      <ConfirmDialog
        open={tlsResetConfirm}
        danger
        title={t('恢复面板自签名证书', 'Reset to Self-Signed TLS')}
        message={t('确认删除 panel-acme.crt/.key 并回退到自动生成的自签名 HTTPS 证书？', 'Remove panel-acme.crt/.key and fall back to self-signed TLS?')}
        onCancel={() => setTlsResetConfirm(false)}
        onConfirm={async () => {
          const res = await api<PanelTLSStatus>('/api/v1/settings/tls/custom', { method: 'DELETE', nodeId: 'local', confirm: true })
          setTlsStatus(res)
          toast(t('已恢复为自签名 HTTPS 证书', 'Reverted to self-signed TLS'))
          setTlsResetConfirm(false)
        }}
      />
    </>
  )
}
