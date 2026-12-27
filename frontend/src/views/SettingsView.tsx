import { useEffect, useRef, useState } from 'react'
import { Button, Input } from '@heroui/react'
import { AccentPreset } from '../lib/accentTheme'
import { api, copyText, fmtBytes, getCached } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { useUiMode } from '../lib/uiMode'
import { useHashSubTab, useHashTab } from '../lib/nav'
import { usePlugins } from '../lib/plugins'
import { SettingsUsersTab } from '../components/settings/SettingsUsersTab'
import { SettingsAiTab } from '../components/settings/SettingsAiTab'
import { SettingsEnterprisePanel } from '../components/settings/SettingsEnterprisePanel'
import { SettingsPluginsPanel } from '../components/settings/SettingsPluginsPanel'
import { AiInfraPanel } from '../components/settings/AiInfraPanel'
import { SettingsGeneralTab } from '../components/settings/SettingsGeneralTab'
import { SettingsSecurityAccessTab } from '../components/settings/SettingsSecurityAccessTab'
import {
  SettingsPasskeyItem,
  SettingsSecurityMfaTab,
  SettingsSessionItem,
} from '../components/settings/SettingsSecurityMfaTab'
import { SettingsViewerPanel } from '../components/settings/SettingsViewerPanel'
import { SimpleSettingsHub } from '../components/settings/SimpleSettingsHub'
import { AccessControl } from '../components/settings/AccessControl'
import { APIKeyItem } from '../components/settings/ApiKeysCard'
import {
  ACTIVE_UPDATE_STORAGE_KEY,
  PanelTLSStatus,
  SettingsAboutTab,
  SettingsSystemModals,
  SystemUpdateStatus,
  SystemVersionInfo,
} from '../components/settings/SettingsSystemTab'
import { HeroTabs, Modal, PageShell, PageToolbar, useConfirmDialog } from '../components/UiPrimitives'

interface AIProviderItem {
  id: string
  name: string
  base_url: string
  api_key: string
  model: string
  is_default: boolean
}

interface UserAccount {
  id: string
  username: string
  role: 'admin' | 'viewer'
  totp_enabled: boolean
  last_login_at: number
  last_login_ip: string
  created_at: number
}

const IDLE_UPDATE_STATUS: SystemUpdateStatus = {
  id: '',
  mode: '',
  status: 'idle',
  target: '',
  progress: 0,
  stage: '',
  log: '',
}

export function SettingsView({
  toast,
  totpEnabled,
  role = 'admin',
  username = 'admin',
  skin = 'white',
  onToggleSkin,
  accent = 'mono',
  customAccent = '#2563eb',
  onChangeAccent,
  onReloadMe,
}: {
  toast: (m: string, err?: boolean) => void
  totpEnabled: boolean
  role?: 'admin' | 'viewer'
  username?: string
  skin?: 'white' | 'black'
  onToggleSkin?: (s: 'white' | 'black') => void
  accent?: AccentPreset
  customAccent?: string
  onChangeAccent?: (preset: AccentPreset, customHex?: string) => void
  onReloadMe: () => void
}) {
  const isViewer = role === 'viewer'
  const { t } = useI18n()
  const { isSimple, setMode } = useUiMode()
  const { isEnabled: isPluginEnabled } = usePlugins()
  const { confirm, confirmDialog } = useConfirmDialog()

  const [tab, setTab] = useHashTab<'general' | 'sec' | 'ai' | 'plugins' | 'about'>('general', [
    'general',
    'sec',
    'ai',
    'plugins',
    'about',
  ])
  const [secSub, setSecSub] = useHashSubTab<'entrance' | 'mfa' | 'users'>('entrance', ['entrance', 'mfa', 'users'])
  const [aiSub, setAiSub] = useState<'providers' | 'mcp' | 'infra'>('providers')
  const [simpleSubView, setSimpleSubView] = useState<null | 'ai' | 'plugins'>(() => {
    if (typeof window === 'undefined') return null
    const qs = window.location.hash.split('?')[1] || ''
    const raw = new URLSearchParams(qs).get('tab')
    if (raw === 'ai' || raw === 'plugins') return raw
    return null
  })

  const [settings, setSettings] = useState<Record<string, string>>(() => getCached<Record<string, string>>('/api/v1/settings') || {})
  const [currentPass, setCurrentPass] = useState('')
  const [newPass, setNewPass] = useState('')
  const [totpSetup, setTotpSetup] = useState<{ secret: string; uri: string; qr_matrix?: boolean[][] } | null>(null)
  const [totpCode, setTotpCode] = useState('')
  const [recoveryCodes, setRecoveryCodes] = useState<string[]>([])
  const [disable2faModal, setDisable2faModal] = useState(false)
  const [disable2faPass, setDisable2faPass] = useState('')
  const [disable2faCode, setDisable2faCode] = useState('')
  const [syncDockerMirrors, setSyncDockerMirrors] = useState(false)
  const [sessions, setSessions] = useState<SettingsSessionItem[]>(() => getCached<SettingsSessionItem[]>('/api/v1/auth/sessions') || [])
  const [apiKeys, setApiKeys] = useState<APIKeyItem[]>(() => getCached<APIKeyItem[]>('/api/v1/auth/api-keys') || [])
  const [passkeys, setPasskeys] = useState<SettingsPasskeyItem[]>([])
  const [pkName, setPkName] = useState('')
  const [pkBusy, setPkBusy] = useState(false)
  const [aiProviders, setAiProviders] = useState<AIProviderItem[]>(() => getCached<AIProviderItem[]>('/api/v1/ai/providers') || [])
  const [certs, setCerts] = useState<{ id: string; primary_domain: string }[]>([])

  const updateUploadRef = useRef<HTMLInputElement>(null)
  const [sysVer, setSysVer] = useState<SystemVersionInfo | null>(null)
  const [updRepo, setUpdRepo] = useState('lqqai/Panel')
  const [updURL, setUpdURL] = useState('')
  const [updStatus, setUpdStatus] = useState<SystemUpdateStatus>(IDLE_UPDATE_STATUS)
  const [checkingUpdate, setCheckingUpdate] = useState(false)
  const [showDoneBanner, setShowDoneBanner] = useState(false)
  const [showErrorBanner, setShowErrorBanner] = useState(false)
  const updPollRef = useRef<number | null>(null)
  const updRetryRef = useRef(0)
  const autoReloadRef = useRef<number | null>(null)

  const [uninstallModal, setUninstallModal] = useState(false)
  const [keepData, setKeepData] = useState(false)
  const [uninstallText, setUninstallText] = useState('')

  const [tlsStatus, setTlsStatus] = useState<PanelTLSStatus | null>(null)
  const [tlsIssueModal, setTlsIssueModal] = useState(false)
  const [tlsTarget, setTlsTarget] = useState('')
  const [tlsMode, setTlsMode] = useState<'webroot' | 'standalone'>('webroot')
  const [tlsWebroot, setTlsWebroot] = useState('/usr/share/nginx/html')
  const [tlsEmail, setTlsEmail] = useState('')
  const [tlsUploadModal, setTlsUploadModal] = useState(false)
  const [tlsCertPEM, setTlsCertPEM] = useState('')
  const [tlsKeyPEM, setTlsKeyPEM] = useState('')
  const [tlsResetConfirm, setTlsResetConfirm] = useState(false)

  const [users, setUsers] = useState<UserAccount[]>([])

  const aiInfraEnabled = isPluginEnabled('ai_infra')
  useEffect(() => {
    if (!aiInfraEnabled && aiSub === 'infra') {
      setAiSub('providers')
    }
  }, [aiInfraEnabled, aiSub])

  useEffect(() => {
    if (!isSimple) return
    const syncSimple = () => {
      const qs = window.location.hash.split('?')[1] || ''
      const next = new URLSearchParams(qs).get('tab')
      if (next === 'ai' || next === 'plugins') {
        setSimpleSubView(next)
      } else if (!next) {
        setSimpleSubView(null)
      }
    }
    window.addEventListener('hashchange', syncSimple)
    window.addEventListener('popstate', syncSimple)
    return () => {
      window.removeEventListener('hashchange', syncSimple)
      window.removeEventListener('popstate', syncSimple)
    }
  }, [isSimple])

  const load = async () => {
    if (isViewer) {
      const sList = await api<SettingsSessionItem[]>('/api/v1/auth/sessions').catch(() => [])
      setSessions(sList || [])
      return
    }
    try {
      const [sMap, sList, kList, aiList, certList, sv, tlsRes, uList, pkList] = await Promise.all([
        api<Record<string, string>>('/api/v1/settings'),
        api<SettingsSessionItem[]>('/api/v1/auth/sessions'),
        api<APIKeyItem[]>('/api/v1/auth/api-keys'),
        api<AIProviderItem[]>('/api/v1/ai/providers'),
        api<{ id: string; primary_domain: string }[]>('/api/v1/certs').catch(() => []),
        api<SystemVersionInfo>('/api/v1/system/version').catch(() => null),
        api<PanelTLSStatus>('/api/v1/settings/tls', { nodeId: 'local' }).catch(() => null),
        api<UserAccount[]>('/api/v1/auth/users', { nodeId: 'local' }).catch(() => []),
        api<SettingsPasskeyItem[]>('/api/v1/auth/passkeys', { nodeId: 'local', silentError: true }).catch(() => []),
      ])
      setSettings(sMap || {})
      setSessions(sList || [])
      setApiKeys(kList || [])
      setAiProviders(aiList || [])
      setCerts(certList || [])
      setTlsStatus(tlsRes)
      setUsers(uList || [])
      setPasskeys(pkList || [])
      if (sv) {
        setSysVer(sv)
        setUpdRepo(sv.update_repo || 'lqqai/Panel')
        setUpdURL(sv.update_url || '')
      }
    } catch (e) {
      toast(e instanceof Error ? e.message : String(e), true)
    }
  }

  useEffect(() => {
    void load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const stopUpdatePolling = () => {
    if (updPollRef.current !== null) {
      window.clearInterval(updPollRef.current)
      updPollRef.current = null
    }
  }

  useEffect(() => {
    return () => {
      stopUpdatePolling()
      if (autoReloadRef.current !== null) {
        window.clearTimeout(autoReloadRef.current)
        autoReloadRef.current = null
      }
    }
  }, [])

  const clearStoredUpdateId = () => {
    try {
      sessionStorage.removeItem(ACTIVE_UPDATE_STORAGE_KEY)
    } catch {
      // ignore storage errors
    }
  }

  const refreshVersionAfterDone = async (res: SystemUpdateStatus) => {
    setSysVer((prev) => {
      const next = prev
        ? {
            ...prev,
            version: res.version || prev.version,
            build_time: res.build_time || prev.build_time,
            has_update: false,
          }
        : prev
      if (next) {
        window.dispatchEvent(new CustomEvent('panel:version-updated', { detail: next }))
      }
      return next
    })
    const fresh = await api<SystemVersionInfo>('/api/v1/system/version', { silentError: true }).catch(() => null)
    if (fresh) {
      setSysVer({ ...fresh, has_update: false })
      window.dispatchEvent(new CustomEvent('panel:version-updated', { detail: fresh }))
    }
  }

  const pollUpdateOnce = async () => {
    try {
      const res = await api<SystemUpdateStatus>('/api/v1/system/update/status', {
        nodeId: 'local',
        silentError: true,
      })
      updRetryRef.current = 0
      setUpdStatus(res)
      if (res.status === 'done') {
        stopUpdatePolling()
        clearStoredUpdateId()
        setShowErrorBanner(false)
        setShowDoneBanner(true)
        await refreshVersionAfterDone(res)
        toast(t('面板更新完成，正在自动刷新页面...', 'Panel updated, reloading page...'))
        if (autoReloadRef.current === null) {
          autoReloadRef.current = window.setTimeout(() => {
            window.location.reload()
          }, 1000)
        }
      } else if (res.status === 'failed') {
        stopUpdatePolling()
        clearStoredUpdateId()
        setShowDoneBanner(false)
        setShowErrorBanner(true)
        toast(res.stage || t('面板更新失败', 'Panel update failed'), true)
      } else if (res.status === 'idle') {
        stopUpdatePolling()
        clearStoredUpdateId()
      }
    } catch {
      updRetryRef.current += 1
      if (updRetryRef.current > 60) {
        stopUpdatePolling()
        clearStoredUpdateId()
        setShowDoneBanner(false)
        setShowErrorBanner(true)
        setUpdStatus((prev) => ({
          ...prev,
          status: 'failed',
          progress: 100,
          stage: t('等待服务重启超时，请检查 SSH 或服务日志', 'Timed out waiting for server restart'),
          log: `${prev.log}${prev.log.endsWith('\n') || !prev.log ? '' : '\n'}[Panel] timed out waiting for server to come back online.\n`,
        }))
        toast(t('等待服务重启超时', 'Timed out waiting for server restart'), true)
        return
      }
      const targetLabel = sysVer?.is_agent ? 'panel-agent' : 'panel-server'
      setUpdStatus((prev) => ({
        ...prev,
        status: 'restarting',
        progress: Math.max(prev.progress, 78),
        stage: t('正在等待 {target} 重启恢复...', 'Waiting for {target} to restart...', { target: targetLabel }),
      }))
    }
  }

  const startUpdatePolling = () => {
    stopUpdatePolling()
    updRetryRef.current = 0
    void pollUpdateOnce()
    updPollRef.current = window.setInterval(() => {
      void pollUpdateOnce()
    }, 1500)
  }

  useEffect(() => {
    const viewingUpdates = !isViewer && (tab === 'about' || (isSimple && simpleSubView === null))
    if (!viewingUpdates) return
    let activeId = ''
    try {
      activeId = sessionStorage.getItem(ACTIVE_UPDATE_STORAGE_KEY) || ''
    } catch {
      activeId = ''
    }
    void api<SystemUpdateStatus>('/api/v1/system/update/status', {
      nodeId: 'local',
      silentError: true,
    })
      .then((res) => {
        if (!res) return
        setUpdStatus(res)
        if (res.status === 'running') {
          startUpdatePolling()
        } else if (activeId && res.id === activeId && res.status === 'done') {
          setShowDoneBanner(true)
          clearStoredUpdateId()
        } else if (res.status === 'failed' && activeId && res.id === activeId) {
          setShowErrorBanner(true)
          clearStoredUpdateId()
        }
      })
      .catch(() => {
        if (activeId) {
          startUpdatePolling()
        }
      })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tab, isViewer, isSimple, simpleSubView])

  const isUpdating = updStatus.status === 'uploading' || updStatus.status === 'running' || updStatus.status === 'restarting'

  const checkUpdate = async () => {
    setCheckingUpdate(true)
    try {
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
    } finally {
      setCheckingUpdate(false)
    }
  }

  const triggerOnlineUpdate = async () => {
    setShowDoneBanner(false)
    setShowErrorBanner(false)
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
        log: '',
      })
      startUpdatePolling()
    } catch (e) {
      const errMsg = e instanceof Error ? e.message : String(e)
      setShowErrorBanner(true)
      setUpdStatus((prev) => ({
        ...prev,
        status: 'failed',
        progress: 100,
        stage: errMsg || t('发起更新失败', 'Failed to start update'),
        log: errMsg ? `[Panel] ${errMsg}\n` : prev.log,
      }))
    }
  }

  const uploadOfflineBinary = (file: File) => {
    const fd = new FormData()
    fd.append('binary', file)
    setShowDoneBanner(false)
    setShowErrorBanner(false)
    setUpdStatus({
      id: '',
      mode: 'offline',
      status: 'uploading',
      target: file.name,
      progress: 0,
      stage: t('正在上传离线安装包 ({size})...', 'Uploading offline package ({size})...', { size: fmtBytes(file.size) }),
      log: '',
    })
    const xhr = new XMLHttpRequest()
    xhr.open('POST', '/api/v1/system/update/upload', true)
    xhr.withCredentials = true
    xhr.setRequestHeader('X-Confirm-Action', 'true')
    xhr.setRequestHeader('X-Node-ID', 'local')
    xhr.setRequestHeader('X-Requested-With', 'Panel')
    xhr.upload.onprogress = (ev) => {
      if (!ev.lengthComputable || ev.total <= 0) return
      const pct = Math.min(100, Math.round((ev.loaded / ev.total) * 100))
      const mapped = Math.min(60, Math.round(pct * 0.6))
      setUpdStatus((prev) => ({
        ...prev,
        status: 'uploading',
        progress: mapped,
        stage: t('正在上传离线安装包 ({pct}%) · {loaded}/{total}', 'Uploading ({pct}%) · {loaded}/{total}', {
          pct,
          loaded: fmtBytes(ev.loaded),
          total: fmtBytes(ev.total),
        }),
      }))
    }
    xhr.onload = () => {
      let body: { code?: number; message?: string; data?: { id?: string; message?: string } } | null
      try {
        body = JSON.parse(xhr.responseText || '{}')
      } catch {
        body = null
      }
      if (xhr.status >= 200 && xhr.status < 300 && (!body || body.code === 0 || body.code === undefined)) {
        const updId = body?.data?.id || ''
        if (updId) {
          try {
            sessionStorage.setItem(ACTIVE_UPDATE_STORAGE_KEY, updId)
          } catch {
            // ignore storage errors
          }
        }
        setUpdStatus((prev) => ({
          ...prev,
          id: updId,
          status: 'running',
          progress: 65,
          stage: t('上传完成，正在校验并重启服务...', 'Uploaded; verifying and restarting...'),
        }))
        startUpdatePolling()
      } else {
        const errMsg = body?.message || xhr.statusText || t('离线更新上传失败', 'Offline upload failed')
        setShowErrorBanner(true)
        setUpdStatus((prev) => ({
          ...prev,
          status: 'failed',
          progress: 100,
          stage: errMsg,
          log: `[Panel] Upload failed: ${errMsg}\n`,
        }))
        toast(errMsg, true)
      }
    }
    xhr.onerror = () => {
      const errMsg = t('上传过程中网络中断', 'Network error during upload')
      setShowErrorBanner(true)
      setUpdStatus((prev) => ({
        ...prev,
        status: 'failed',
        progress: 100,
        stage: errMsg,
        log: `[Panel] ${errMsg}\n`,
      }))
      toast(errMsg, true)
    }
    xhr.send(fd)
  }

  const saveSettings = async (patch: Record<string, string>) => {
    await api('/api/v1/settings', { method: 'PUT', body: JSON.stringify(patch) })
    setSettings((prev) => ({ ...prev, ...patch }))
    toast(t('配置已保存', 'Settings saved'))
  }

  const openTlsIssue = () => {
    setTlsTarget(tlsStatus?.ip_addresses?.find((ip) => ip !== '127.0.0.1' && ip !== '::1') || '')
    setTlsIssueModal(true)
  }

  const twoFaModals = (
    <>
      {recoveryCodes.length > 0 && (
        <Modal title={t('2FA 备用恢复码', '2FA Recovery Codes')} onClose={() => setRecoveryCodes([])} widthClass="max-w-md">
          <div className="space-y-3">
            <p className="text-[12px] text-[var(--text-muted)]">
              {t('请妥善保存以下一次性恢复码，当丢失验证器设备时可用于应急登录：', 'Save these one-time recovery codes safely in case you lose your authenticator device:')}
            </p>
            <div className="grid grid-cols-2 gap-2 p-3 panel-surface rounded-xl mono text-[12px]">
              {recoveryCodes.map((c) => (
                <div key={c} className="font-semibold text-center">{c}</div>
              ))}
            </div>
            <div className="flex justify-end gap-2">
              <Button
                size="sm"
                variant="outline"
                onPress={async () => {
                  await copyText(recoveryCodes.join('\n'))
                  toast(t('已复制恢复码', 'Recovery codes copied'))
                }}
              >
                {t('复制全部', 'Copy All')}
              </Button>
              <Button size="sm" variant="primary" onPress={() => setRecoveryCodes([])}>
                {t('已保存', 'Saved')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {disable2faModal && (
        <Modal title={t('停用 2FA 验证', 'Disable 2FA Verification')} onClose={() => setDisable2faModal(false)} widthClass="max-w-sm">
          <div className="space-y-3">
            <Input
              type="password"
              className="mono h-8 w-full"
              placeholder={t('当前密码', 'Current Password')}
              value={disable2faPass}
              onChange={(e) => setDisable2faPass(e.target.value)}
            />
            <Input
              className="mono h-8 w-full"
              placeholder={t('6 位动态码或备用恢复码', '6-digit TOTP or recovery code')}
              value={disable2faCode}
              onChange={(e) => setDisable2faCode(e.target.value)}
            />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setDisable2faModal(false)}>
                {t('取消', 'Cancel')}
              </Button>
              <Button
                size="sm"
                variant="danger"
                onPress={async () => {
                  await api('/api/v1/auth/2fa/disable', {
                    method: 'POST',
                    body: JSON.stringify({ current_password: disable2faPass, code: disable2faCode }),
                  })
                  toast(t('2FA 已关闭', '2FA disabled'))
                  setDisable2faModal(false)
                  onReloadMe()
                }}
              >
                {t('确认停用', 'Confirm Disable')}
              </Button>
            </div>
          </div>
        </Modal>
      )}
    </>
  )

  if (isViewer) {
    return (
      <PageShell>
        <div className="flex-1 min-h-0 overflow-y-auto">
          <SettingsViewerPanel
            currentPass={currentPass}
            setCurrentPass={setCurrentPass}
            newPass={newPass}
            setNewPass={setNewPass}
            totpEnabled={totpEnabled}
            totpSetup={totpSetup}
            setTotpSetup={setTotpSetup}
            totpCode={totpCode}
            setTotpCode={setTotpCode}
            setRecoveryCodes={setRecoveryCodes}
            onOpenDisable2fa={() => {
              setDisable2faPass('')
              setDisable2faCode('')
              setDisable2faModal(true)
            }}
            sessions={sessions}
            onReload={load}
            onReloadMe={onReloadMe}
            confirm={confirm}
            toast={toast}
          />
        </div>
        {twoFaModals}
        {confirmDialog}
      </PageShell>
    )
  }

  const defaultAI = aiProviders.find((p) => p.is_default) || aiProviders[0]

  const openSimpleSubView = (next: 'ai' | 'plugins') => {
    setSimpleSubView(next)
    if (typeof window !== 'undefined') {
      window.history.replaceState(null, '', `#/settings?tab=${next}`)
    }
  }

  const closeSimpleSubView = () => {
    setSimpleSubView(null)
    if (typeof window !== 'undefined') {
      window.history.replaceState(null, '', '#/settings')
    }
  }

  const systemModals = (
    <SettingsSystemModals
      uninstallModal={uninstallModal}
      setUninstallModal={setUninstallModal}
      keepData={keepData}
      setKeepData={setKeepData}
      uninstallText={uninstallText}
      setUninstallText={setUninstallText}
      tlsIssueModal={tlsIssueModal}
      setTlsIssueModal={setTlsIssueModal}
      tlsTarget={tlsTarget}
      setTlsTarget={setTlsTarget}
      tlsMode={tlsMode}
      setTlsMode={setTlsMode}
      tlsWebroot={tlsWebroot}
      setTlsWebroot={setTlsWebroot}
      tlsEmail={tlsEmail}
      setTlsEmail={setTlsEmail}
      tlsUploadModal={tlsUploadModal}
      setTlsUploadModal={setTlsUploadModal}
      tlsCertPEM={tlsCertPEM}
      setTlsCertPEM={setTlsCertPEM}
      tlsKeyPEM={tlsKeyPEM}
      setTlsKeyPEM={setTlsKeyPEM}
      tlsResetConfirm={tlsResetConfirm}
      setTlsResetConfirm={setTlsResetConfirm}
      setTlsStatus={setTlsStatus}
      toast={toast}
    />
  )

  // Simple Mode: self-contained hub + clean single-purpose AI / Plugins sub-views
  if (isSimple) {
    if (simpleSubView === 'ai' || simpleSubView === 'plugins') {
      return (
        <PageShell>
          <PageToolbar>
            <div className="flex items-center gap-2.5">
              <Button size="sm" variant="outline" onPress={closeSimpleSubView}>
                ← {t('返回设置', 'Back to Settings')}
              </Button>
              <span className="text-[14px] font-semibold">
                {simpleSubView === 'ai'
                  ? t('AI 运维助手', 'AI Assistant')
                  : t('功能模块与工具包', 'Modules & Tool-Packs')}
              </span>
            </div>
          </PageToolbar>
          <div className="flex-1 min-h-0 overflow-y-auto pb-6">
            {simpleSubView === 'ai' ? (
              <SettingsAiTab
                settings={settings}
                saveSettings={saveSettings}
                aiProviders={aiProviders}
                onReload={load}
                confirm={confirm}
                toast={toast}
              />
            ) : (
              <SettingsPluginsPanel toast={toast} />
            )}
          </div>
          {systemModals}
          {twoFaModals}
          {confirmDialog}
        </PageShell>
      )
    }

    return (
      <PageShell>
        <SimpleSettingsHub
          username={username}
          skin={skin}
          onToggleSkin={onToggleSkin}
          accent={accent}
          customAccent={customAccent}
          onChangeAccent={onChangeAccent}
          networkRegion={settings.network_region === 'cn' ? 'cn' : 'global'}
          onChangeRegion={(region) => saveSettings({ network_region: region })}
          entranceCode={settings.entrance_code || ''}
          onSaveEntrance={(slug) => saveSettings({ entrance_code: slug })}
          totpEnabled={totpEnabled}
          totpSetup={totpSetup}
          setTotpSetup={setTotpSetup}
          totpCode={totpCode}
          setTotpCode={setTotpCode}
          setRecoveryCodes={setRecoveryCodes}
          onOpenDisable2fa={() => {
            setDisable2faPass('')
            setDisable2faCode('')
            setDisable2faModal(true)
          }}
          onReloadMe={onReloadMe}
          tlsEnabled={tlsStatus?.tls_enabled}
          tlsSelfSigned={tlsStatus?.self_signed}
          tlsDaysLeft={tlsStatus?.days_left}
          onOpenTlsIssue={openTlsIssue}
          aiSummary={defaultAI ? `${defaultAI.name} · ${defaultAI.model}` : ''}
          sysVer={sysVer}
          updStatus={updStatus}
          isUpdating={isUpdating}
          checkingUpdate={checkingUpdate}
          showDoneBanner={showDoneBanner}
          showErrorBanner={showErrorBanner}
          onCheckUpdate={checkUpdate}
          onTriggerUpdate={triggerOnlineUpdate}
          onDismissDone={() => setShowDoneBanner(false)}
          onDismissError={() => setShowErrorBanner(false)}
          onOpenSubView={openSimpleSubView}
          onSwitchGeek={() => {
            setSimpleSubView(null)
            setMode('geek')
          }}
          toast={toast}
        />
        {systemModals}
        {twoFaModals}
        {confirmDialog}
      </PageShell>
    )
  }

  // Geek Mode: Clean 5-tab IA
  return (
    <PageShell>
      <PageToolbar>
        <div className="flex flex-wrap items-center gap-2">
          <HeroTabs
            value={tab}
            onChange={(k) => setTab(k as typeof tab)}
            items={[
              { key: 'general', label: t('常规', 'General') },
              { key: 'sec', label: t('安全', 'Security') },
              { key: 'ai', label: t('AI 与 MCP', 'AI & MCP') },
              { key: 'plugins', label: t('插件与市场', 'Plugins') },
              { key: 'about', label: t('更新与关于', 'Updates & About') },
            ]}
          />
          {tab === 'sec' && (
            <HeroTabs
              variant="secondary"
              value={secSub}
              onChange={(k) => setSecSub(k as typeof secSub)}
              items={[
                { key: 'entrance', label: t('入口与证书', 'Entrance & TLS') },
                { key: 'mfa', label: t('认证与令牌', 'Auth & Tokens') },
                { key: 'users', label: t('用户与权限', 'Users & RBAC') },
              ]}
            />
          )}
          {tab === 'ai' && (
            <HeroTabs
              variant="secondary"
              value={aiSub}
              onChange={(k) => setAiSub(k as typeof aiSub)}
              items={[
                { key: 'providers', label: t('模型与巡检', 'Models & Inspect') },
                { key: 'mcp', label: 'MCP' },
                ...(aiInfraEnabled ? [{ key: 'infra', label: t('本地 AI 网关', 'Local AI Gateway') }] : []),
              ]}
            />
          )}
        </div>
      </PageToolbar>

      <div className="flex-1 min-h-0 overflow-y-auto">
        {tab === 'general' && (
          <SettingsGeneralTab
            settings={settings}
            setSettings={setSettings}
            saveSettings={saveSettings}
            syncDockerMirrors={syncDockerMirrors}
            setSyncDockerMirrors={setSyncDockerMirrors}
            skin={skin}
            onToggleSkin={onToggleSkin}
            accent={accent}
            customAccent={customAccent}
            onChangeAccent={onChangeAccent}
          />
        )}

        {tab === 'sec' && secSub === 'entrance' && (
          <SettingsSecurityAccessTab
            settings={settings}
            setSettings={setSettings}
            saveSettings={saveSettings}
            currentPass={currentPass}
            setCurrentPass={setCurrentPass}
            newPass={newPass}
            setNewPass={setNewPass}
            certs={certs}
            tlsStatus={tlsStatus}
            setTlsStatus={setTlsStatus}
            onOpenTlsIssue={openTlsIssue}
            onOpenTlsUpload={() => setTlsUploadModal(true)}
            onOpenTlsReset={() => setTlsResetConfirm(true)}
            toast={toast}
          />
        )}

        {tab === 'sec' && secSub === 'mfa' && (
          <SettingsSecurityMfaTab
            settings={settings}
            setSettings={setSettings}
            saveSettings={saveSettings}
            totpEnabled={totpEnabled}
            totpSetup={totpSetup}
            setTotpSetup={setTotpSetup}
            totpCode={totpCode}
            setTotpCode={setTotpCode}
            setRecoveryCodes={setRecoveryCodes}
            onOpenDisable2fa={() => {
              setDisable2faPass('')
              setDisable2faCode('')
              setDisable2faModal(true)
            }}
            passkeys={passkeys}
            pkName={pkName}
            setPkName={setPkName}
            pkBusy={pkBusy}
            setPkBusy={setPkBusy}
            apiKeys={apiKeys}
            sessions={sessions}
            onReload={load}
            onReloadMe={onReloadMe}
            confirm={confirm}
            toast={toast}
          />
        )}

        {tab === 'sec' && secSub === 'users' && (
          <div className="w-full space-y-4 pb-6">
            <SettingsUsersTab users={users} onReload={load} toast={toast} />
            <AccessControl users={users} onReload={load} toast={toast} />
            <SettingsEnterprisePanel mode="sso" toast={toast} />
          </div>
        )}

        {tab === 'ai' && (
          <div className="w-full space-y-4 pb-6">
            {aiSub === 'providers' && (
              <SettingsAiTab
                settings={settings}
                saveSettings={saveSettings}
                aiProviders={aiProviders}
                onReload={load}
                confirm={confirm}
                toast={toast}
              />
            )}
            {aiSub === 'mcp' && <SettingsEnterprisePanel mode="ai-extra" toast={toast} />}
            {aiSub === 'infra' && aiInfraEnabled && <AiInfraPanel toast={toast} />}
          </div>
        )}

        {tab === 'plugins' && (
          <div className="w-full pb-6">
            <SettingsPluginsPanel toast={toast} />
          </div>
        )}

        {tab === 'about' && (
          <SettingsAboutTab
            sysVer={sysVer}
            updRepo={updRepo}
            setUpdRepo={setUpdRepo}
            updURL={updURL}
            setUpdURL={setUpdURL}
            updStatus={updStatus}
            isUpdating={isUpdating}
            checkingUpdate={checkingUpdate}
            showDoneBanner={showDoneBanner}
            showErrorBanner={showErrorBanner}
            onCheckUpdate={checkUpdate}
            onTriggerUpdate={triggerOnlineUpdate}
            onDismissDone={() => setShowDoneBanner(false)}
            onDismissError={() => setShowErrorBanner(false)}
            updateUploadRef={updateUploadRef}
            uploadOfflineBinary={uploadOfflineBinary}
            setUninstallText={setUninstallText}
            setKeepData={setKeepData}
            setUninstallModal={setUninstallModal}
            toast={toast}
          />
        )}
      </div>

      {systemModals}
      {twoFaModals}
      {confirmDialog}
    </PageShell>
  )
}
