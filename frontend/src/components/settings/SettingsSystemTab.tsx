import React from 'react'
import { Button, Chip, Input, Label, TextArea } from '@heroui/react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import {
  AutoScrollPre,
  ConfirmDialog,
  HeroCheckbox,
  HeroProgress,
  HeroSelect,
  Modal,
  StatusDot,
  ViewportCard,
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

export function SettingsAboutTab({
  sysVer,
  setSysVer,
  updRepo,
  setUpdRepo,
  updURL,
  setUpdURL,
  updStatus,
  setUpdStatus,
  updLogOpen,
  setUpdLogOpen,
  isUpdating,
  updateUploadRef,
  startUpdatePolling,
  uploadOfflineBinary,
  setUninstallText,
  setKeepData,
  setUninstallModal,
  toast,
}: {
  sysVer: SystemVersionInfo | null
  setSysVer: (v: SystemVersionInfo | null) => void
  updRepo: string
  setUpdRepo: (v: string) => void
  updURL: string
  setUpdURL: (v: string) => void
  updStatus: SystemUpdateStatus
  setUpdStatus: (v: SystemUpdateStatus) => void
  updLogOpen: boolean
  setUpdLogOpen: (v: boolean) => void
  isUpdating: boolean
  updateUploadRef: React.RefObject<HTMLInputElement | null>
  startUpdatePolling: () => void
  uploadOfflineBinary: (f: File) => void
  setUninstallText: (v: string) => void
  setKeepData: (v: boolean) => void
  setUninstallModal: (v: boolean) => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  return (
    <div className="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-2 gap-3">
      <ViewportCard
        className="min-h-[300px] lg:min-h-0"
        bodyClassName="p-4 sm:p-5 space-y-4"
        header={<span className="font-semibold text-[12px]">{t('系统版本与更新', 'Version & Updates')}</span>}
      >
        <div className="flex items-start justify-between gap-2">
          <div className="space-y-1">
            <div className="font-semibold text-[13px]">{t('Panel 运行版本与在线升级', 'Panel Version & Upgrade')}</div>
            <div className="mono text-[11px] text-[var(--text-muted)] flex flex-wrap items-center gap-1.5">
              <span>
                {t('当前:', 'Current:')} {sysVer?.version || 'v1.0.10'}
                {sysVer?.commit && sysVer.commit !== 'dev' ? ` (${sysVer.commit})` : ''} ({sysVer?.os || 'linux'}/{sysVer?.arch || 'amd64'})
                {sysVer?.build_time && ` · ${sysVer.build_time}`}
              </span>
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
            {sysVer?.latest_version && (
              <div className="mono text-[11px] text-[var(--text-muted)] flex items-center gap-1.5">
                <span>Latest: {sysVer.latest_version}</span>
                {sysVer.release_url && (
                  <a href={sysVer.release_url} target="_blank" rel="noopener noreferrer" className="underline hover:text-[var(--text)]">
                    Release →
                  </a>
                )}
              </div>
            )}
          </div>
          <Button
            size="sm"
            variant="outline"
            onPress={async () => {
              const res = await api<SystemVersionInfo>('/api/v1/system/version?check=1')
              if (res) {
                setSysVer(res)
                window.dispatchEvent(new CustomEvent('panel:version-updated', { detail: res }))
                toast(
                  res.latest_version
                    ? res.has_update
                      ? t('发现新版本 {v}', 'Update available: {v}', { v: res.latest_version })
                      : t('已是最新版本 ({v})', 'Up to date ({v})', { v: res.latest_version })
                    : t('未检测到新 Release', 'No new release detected'),
                )
              }
            }}
          >
            {t('检查更新', 'Check Update')}
          </Button>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
          <Input className="mono h-8 w-full" placeholder={t('GitHub 仓库 (lqqai/Panel)', 'GitHub Repo (lqqai/Panel)')} value={updRepo} onChange={(e) => setUpdRepo(e.target.value)} />
          <Input className="mono h-8 w-full" placeholder={t('或自定义二进制 / .gz 直链 URL (可选)', 'Custom binary / .gz URL (optional)')} value={updURL} onChange={(e) => setUpdURL(e.target.value)} />
        </div>

        {sysVer?.in_container && (
          <div className="panel-surface rounded-lg px-3 py-2 text-[11px] text-[var(--text-muted)] border border-[var(--border)]">
            {t(
              '当前运行在容器（非 systemd）环境中，请通过拉取或重建 Docker 镜像更新：',
              'Running inside a container (non-systemd). Update by pulling or rebuilding the Docker image: ',
            )}{' '}
            <code className="mono text-[var(--text)]">docker compose pull && docker compose up -d</code>
          </div>
        )}

        <div className="flex flex-wrap items-center gap-2">
          <Button
            size="sm"
            variant="primary"
            isDisabled={isUpdating || !!sysVer?.in_container}
            onPress={async () => {
              try {
                const res = await api<{ id?: string; message: string }>('/api/v1/system/update', {
                  method: 'POST',
                  confirm: true,
                  nodeId: 'local',
                  body: JSON.stringify({ repo: updRepo.trim(), url: updURL.trim() }),
                })
                if (res.id) {
                  try {
                    sessionStorage.setItem(ACTIVE_UPDATE_STORAGE_KEY, res.id)
                  } catch {
                    // ignore storage errors
                  }
                }
                setUpdStatus({
                  id: res.id || '',
                  mode: 'online',
                  status: 'running',
                  target: updURL.trim() || updRepo.trim(),
                  progress: 12,
                  stage: t('正在初始化更新任务...', 'Initializing update...'),
                  log: `[Panel] Online update requested (${updURL.trim() || updRepo.trim()})...\n`,
                })
                toast(res.message || t('已触发后台一键更新', 'Online update triggered'))
                startUpdatePolling()
              } catch {
                // api() already shows error toast
              }
            }}
          >
            {t('一键在线更新', 'Online Update')}
          </Button>
          <Button
            size="sm"
            variant="outline"
            isDisabled={isUpdating || !!sysVer?.in_container}
            onPress={() => updateUploadRef.current?.click()}
          >
            {t('上传二进制离线更新', 'Upload Offline Binary')}
          </Button>
          {!updLogOpen && !isUpdating && (updStatus.status === 'done' || updStatus.status === 'failed') && (
            <Button size="sm" variant="ghost" onPress={() => setUpdLogOpen(true)}>
              {t('查看上次更新日志', 'View Last Update Log')}
            </Button>
          )}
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

        {(updLogOpen || isUpdating) && (
          <div className="panel-surface rounded-xl p-3 space-y-2.5">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2 min-w-0">
                <StatusDot ok={updStatus.status === 'done'} warn={updStatus.status === 'failed' || updStatus.status === 'restarting'} />
                <span className="text-[12px] font-medium truncate">
                  {updStatus.stage ||
                    (isUpdating
                      ? t('正在执行更新...', 'Updating...')
                      : updStatus.status === 'done'
                        ? t('更新完成', 'Update completed')
                        : t('更新失败', 'Update failed'))}
                </span>
              </div>
              <div className="flex items-center gap-2 shrink-0">
                <span className="mono text-[11px] text-[var(--text-muted)]">{Math.round(updStatus.progress)}%</span>
                {updStatus.status === 'done' && (
                  <Button size="sm" variant="outline" onPress={() => window.location.reload()}>
                    {t('刷新页面', 'Reload')}
                  </Button>
                )}
                {!isUpdating && (
                  <Button size="sm" variant="ghost" onPress={() => setUpdLogOpen(false)}>
                    {t('收起', 'Hide')}
                  </Button>
                )}
              </div>
            </div>
            <HeroProgress value={updStatus.progress} ariaLabel={t('系统更新进度', 'System update progress')} />
            <AutoScrollPre text={updStatus.log || t('等待日志输出...', 'Waiting for log output...')} className="h-48" />
          </div>
        )}

        <div className="border-t border-[var(--border)] pt-4 flex items-center justify-between gap-2">
          <div className="text-[11px] text-[var(--text-muted)]">
            {t('卸载将清理 Panel 服务与托管规则，保留业务容器、网站与数据目录（可选）。', 'Uninstall removes Panel service and managed rules while preserving apps and sites.')}
          </div>
          <Button
            size="sm"
            variant="danger"
            className="shrink-0"
            onPress={() => {
              setUninstallText('')
              setKeepData(false)
              setUninstallModal(true)
            }}
          >
            {t('一键卸载面板', 'Uninstall Panel')}
          </Button>
        </div>
      </ViewportCard>

      <ViewportCard
        className="min-h-[240px] lg:min-h-0"
        bodyClassName="p-4 sm:p-5 space-y-3"
        header={<span className="font-semibold text-[12px]">{t('命令行救援与生命周期', 'CLI Rescue & Lifecycle')}</span>}
      >
        <div className="panel-surface p-3.5 mono text-[11px] space-y-1.5">
          <div className="font-semibold">{t('命令行救援与生命周期 (/usr/local/bin/panel):', 'CLI Rescue & Lifecycle (/usr/local/bin/panel):')}</div>
          <div>panel info | version · {t('查看版本、端口与入口', 'inspect version, ports & entrance')}</div>
          <div>panel update [--url ...] · {t('一键升级（失败自动回滚）', 'upgrade with auto-rollback')}</div>
          <div>panel uninstall [--keep-data] · {t('清理卸载（保留业务容器/站点）', 'uninstall cleanly (keeps apps/sites)')}</div>
          <div>panel reset-password / reset-2fa / reset-blacklist [ip] / reset-entrance [code]</div>
          <div>panel reset-whitelist / reset-https · {t('紧急重置白名单与自签证书', 'reset whitelist and HTTPS cert')}</div>
        </div>
      </ViewportCard>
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
                {t('取消')}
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
                {t('取消')}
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
                {t('取消')}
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
