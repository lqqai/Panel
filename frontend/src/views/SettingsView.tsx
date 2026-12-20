import { useEffect, useRef, useState } from 'react'
import { Button, Card, Chip, Input, Label } from '@heroui/react'
import { api, copyText, fmtBytes, fmtTime, getCached } from '../lib/api'
import {
  AI_PROVIDER_PRESETS,
  AIPresetKey,
  CLOUDFLARE_FREE_MODELS,
  DEFAULT_CF_AI_MODEL,
  buildCloudflareAIBaseURL,
  extractCloudflareAccountID,
  isCloudflareAIBaseURL,
} from '../lib/aiPresets'
import { useI18n } from '../lib/i18n'
import { navigateTo, useHashTab } from '../lib/nav'
import { QrCodeSvg } from '../components/QrCodeSvg'
import { SettingsUsersTab } from '../components/settings/SettingsUsersTab'
import { AccessControl } from '../components/settings/AccessControl'
import { AiInspectCard } from '../components/settings/AiInspectCard'
import {
  ACTIVE_UPDATE_STORAGE_KEY,
  PanelTLSStatus,
  SettingsAboutTab,
  SettingsSystemModals,
  SystemUpdateStatus,
  SystemVersionInfo,
} from '../components/settings/SettingsSystemTab'
import {
  HeroCheckbox,
  HeroSelect,
  HeroSwitch,
  HeroTabs,
  Modal,
  PageShell,
  PageToolbar,
  StatusDot,
  ViewportCard,
  useConfirmDialog,
} from '../components/UiPrimitives'

interface SessionItem {
  id: string
  ip: string
  user_agent: string
  last_seen_at: number
  current: boolean
}

interface APIKeyItem {
  id: string
  name: string
  token_prefix: string
  created_at: number
}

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

export function SettingsView({
  toast,
  totpEnabled,
  role = 'admin',
  onReloadMe,
}: {
  toast: (m: string, err?: boolean) => void
  totpEnabled: boolean
  role?: 'admin' | 'viewer'
  onReloadMe: () => void
}) {
  const isViewer = role === 'viewer'
  const { lang, setLang, t } = useI18n()
  const { confirm, confirmDialog } = useConfirmDialog()
  const [tab, setTab] = useHashTab<'region' | 'sec' | 'mfa' | 'users' | 'ai' | 'about'>('region', [
    'region',
    'sec',
    'mfa',
    'users',
    'ai',
    'about',
  ])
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
  const [sessions, setSessions] = useState<SessionItem[]>(() => getCached<SessionItem[]>('/api/v1/auth/sessions') || [])
  const [apiKeys, setApiKeys] = useState<APIKeyItem[]>(() => getCached<APIKeyItem[]>('/api/v1/auth/api-keys') || [])
  const [newApiToken, setNewApiToken] = useState('')
  const [keyName, setKeyName] = useState('github-actions')
  const [keyScope, setKeyScope] = useState('["*"]')
  const [keyAllowedIPs, setKeyAllowedIPs] = useState('[]')

  const [aiProviders, setAiProviders] = useState<AIProviderItem[]>(() => getCached<AIProviderItem[]>('/api/v1/ai/providers') || [])
  const [aiEditId, setAiEditId] = useState('')
  const [aiPreset, setAiPreset] = useState<AIPresetKey>('cloudflare')
  const [aiCfAccountId, setAiCfAccountId] = useState('')
  const [aiName, setAiName] = useState(AI_PROVIDER_PRESETS.cloudflare.name)
  const [aiBaseURL, setAiBaseURL] = useState(AI_PROVIDER_PRESETS.cloudflare.baseURL)
  const [aiKey, setAiKey] = useState('')
  const [aiModel, setAiModel] = useState(DEFAULT_CF_AI_MODEL)
  const [aiModelsList, setAiModelsList] = useState<string[]>([])

  const [certs, setCerts] = useState<{ id: string; primary_domain: string }[]>([])
  const updateUploadRef = useRef<HTMLInputElement>(null)
  const [sysVer, setSysVer] = useState<SystemVersionInfo | null>(null)
  const [updRepo, setUpdRepo] = useState('lqqai/Panel')
  const [updURL, setUpdURL] = useState('')
  const [updStatus, setUpdStatus] = useState<SystemUpdateStatus>({
    id: '',
    mode: '',
    status: 'idle',
    target: '',
    progress: 0,
    stage: '',
    log: '',
  })
  const [updLogOpen, setUpdLogOpen] = useState(false)
  const updPollRef = useRef<number | null>(null)
  const updRetryRef = useRef(0)
  const updRestartLoggedRef = useRef(false)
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

  const load = async () => {
    if (isViewer) {
      const sList = await api<SessionItem[]>('/api/v1/auth/sessions').catch(() => [])
      setSessions(sList || [])
      return
    }
    try {
      const [sMap, sList, kList, aiList, certList, sv, tlsRes, uList] = await Promise.all([
        api<Record<string, string>>('/api/v1/settings'),
        api<SessionItem[]>('/api/v1/auth/sessions'),
        api<APIKeyItem[]>('/api/v1/auth/api-keys'),
        api<AIProviderItem[]>('/api/v1/ai/providers'),
        api<{ id: string; primary_domain: string }[]>('/api/v1/certs').catch(() => []),
        api<{
          version: string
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
        }>('/api/v1/system/version').catch(() => null),
        api<PanelTLSStatus>('/api/v1/settings/tls', { nodeId: 'local' }).catch(() => null),
        api<UserAccount[]>('/api/v1/auth/users', { nodeId: 'local' }).catch(() => []),
      ])
      setSettings(sMap || {})
      setSessions(sList || [])
      setApiKeys(kList || [])
      setAiProviders(aiList || [])
      setCerts(certList || [])
      setTlsStatus(tlsRes)
      setUsers(uList || [])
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
    load()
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
    }
  }, [])

  const pollUpdateOnce = async () => {
    try {
      const res = await api<SystemUpdateStatus>('/api/v1/system/update/status', {
        nodeId: 'local',
        silentError: true,
      })
      updRetryRef.current = 0
      updRestartLoggedRef.current = false
      setUpdStatus(res)
      if (res.status === 'done') {
        stopUpdatePolling()
        try {
          sessionStorage.removeItem(ACTIVE_UPDATE_STORAGE_KEY)
        } catch {
          // ignore storage errors
        }
        setSysVer((prev) => {
          const next = prev
            ? {
                ...prev,
                version: res.version || prev.version,
                build_time: res.build_time || prev.build_time,
              }
            : prev
          if (next) {
            window.dispatchEvent(new CustomEvent('panel:version-updated', { detail: next }))
          }
          return next
        })
        toast(t('面板更新完成', 'Panel update completed'))
      } else if (res.status === 'failed') {
        stopUpdatePolling()
        try {
          sessionStorage.removeItem(ACTIVE_UPDATE_STORAGE_KEY)
        } catch {
          // ignore storage errors
        }
        toast(res.stage || t('面板更新失败', 'Panel update failed'), true)
      } else if (res.status === 'idle') {
        stopUpdatePolling()
        try {
          sessionStorage.removeItem(ACTIVE_UPDATE_STORAGE_KEY)
        } catch {
          // ignore storage errors
        }
      }
    } catch {
      updRetryRef.current += 1
      if (updRetryRef.current > 60) {
        stopUpdatePolling()
        try {
          sessionStorage.removeItem(ACTIVE_UPDATE_STORAGE_KEY)
        } catch {
          // ignore storage errors
        }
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
      const needRestartLine = !updRestartLoggedRef.current
      updRestartLoggedRef.current = true
      const targetLabel = sysVer?.is_agent ? 'panel-agent' : 'panel-server'
      setUpdStatus((prev) => ({
        ...prev,
        status: 'restarting',
        progress: Math.max(prev.progress, 78),
        stage: t('正在等待 {target} 重启恢复...', 'Waiting for {target} to restart...', { target: targetLabel }),
        log: needRestartLine
          ? `${prev.log}${prev.log.endsWith('\n') || !prev.log ? '' : '\n'}[Panel] waiting for server to come back online...\n`
          : prev.log,
      }))
    }
  }

  const startUpdatePolling = () => {
    stopUpdatePolling()
    updRetryRef.current = 0
    updRestartLoggedRef.current = false
    setUpdLogOpen(true)
    void pollUpdateOnce()
    updPollRef.current = window.setInterval(() => {
      void pollUpdateOnce()
    }, 1500)
  }

  useEffect(() => {
    if (tab !== 'about' || isViewer) return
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
        } else if (activeId && res.id === activeId && (res.status === 'done' || res.status === 'failed')) {
          setUpdLogOpen(true)
          try {
            sessionStorage.removeItem(ACTIVE_UPDATE_STORAGE_KEY)
          } catch {
            // ignore storage errors
          }
        }
      })
      .catch(() => {
        if (activeId) {
          startUpdatePolling()
        }
      })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tab, isViewer])

  const isUpdating = updStatus.status === 'uploading' || updStatus.status === 'running' || updStatus.status === 'restarting'

  const uploadOfflineBinary = (file: File) => {
    const fd = new FormData()
    fd.append('binary', file)
    setUpdLogOpen(true)
    setUpdStatus({
      id: '',
      mode: 'offline',
      status: 'uploading',
      target: file.name,
      progress: 0,
      stage: t('正在上传离线安装包 ({size})...', 'Uploading offline package ({size})...', { size: fmtBytes(file.size) }),
      log: `[Panel] Uploading ${file.name} (${fmtBytes(file.size)})...\n`,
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
        const targetLabel = sysVer?.is_agent ? 'panel-agent' : 'panel-server'
        setUpdStatus((prev) => ({
          ...prev,
          id: updId,
          status: 'running',
          progress: 65,
          stage: t('上传完成，正在校验并重启服务...', 'Uploaded; verifying and restarting...'),
          log: `${prev.log}[Panel] Upload complete. Verifying binary & restarting ${targetLabel}...\n`,
        }))
        toast(body?.data?.message || t('离线更新已写入并重启', 'Offline binary uploaded; restarting'))
        startUpdatePolling()
      } else {
        const errMsg = body?.message || xhr.statusText || t('离线更新上传失败', 'Offline upload failed')
        setUpdStatus((prev) => ({
          ...prev,
          status: 'failed',
          progress: 100,
          stage: errMsg,
          log: `${prev.log}[Panel] Upload failed: ${errMsg}\n`,
        }))
        toast(errMsg, true)
      }
    }
    xhr.onerror = () => {
      const errMsg = t('上传过程中网络中断', 'Network error during upload')
      setUpdStatus((prev) => ({
        ...prev,
        status: 'failed',
        progress: 100,
        stage: errMsg,
        log: `${prev.log}[Panel] ${errMsg}\n`,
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

  const isCN = settings.network_region === 'cn'

  if (isViewer) {
    return (
      <PageShell>
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
          <ViewportCard
            header={<span className="font-semibold text-[12px]">{t('只读账户安全设置', 'Viewer Account Security')}</span>}
            bodyClassName="p-4 sm:p-5 space-y-4"
          >
            <div className="panel-surface p-3 text-[12px] text-[var(--text-muted)]">
              {t('当前账号为只读权限（viewer）：可浏览主机监控与状态，不可修改系统设置或访问敏感凭据。', 'Signed in as read-only viewer: system settings and sensitive credentials are restricted.')}
            </div>
            <div className="space-y-2">
              <Label className="block text-[11px] text-[var(--text-muted)]">{t('修改当前账号密码', 'Change Password')}</Label>
              <div className="flex flex-col gap-2">
                <Input type="password" className="mono h-8 w-full" placeholder={t('当前密码', 'Current Password')} value={currentPass} onChange={(e) => setCurrentPass(e.target.value)} />
                <div className="flex gap-2">
                  <Input type="password" className="mono h-8 flex-1" placeholder={t('新密码 (>= 8位)', 'New password (>= 8 chars)')} value={newPass} onChange={(e) => setNewPass(e.target.value)} />
                  <Button
                    size="sm"
                    variant="primary"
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
            </div>
            <div className="border-t border-[var(--border)] pt-3 space-y-2">
              <div className="flex items-center justify-between">
                <span className="font-semibold text-[12px]">{t('双因素认证 (TOTP 2FA)', 'Two-Factor Auth (TOTP 2FA)')}</span>
                <Chip size="sm" variant="soft" className="mono gap-1.5">
                  <StatusDot ok={totpEnabled} />
                  <span>{totpEnabled ? t('已启用') : t('未开启', 'Disabled')}</span>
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
                      <Input className="mono h-8 flex-1" placeholder={t('6 位动态码', '6-digit code')} value={totpCode} onChange={(e) => setTotpCode(e.target.value)} />
                      <Button
                        size="sm"
                        variant="primary"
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
                <Button
                  size="sm"
                  variant="outline"
                  onPress={() => {
                    setDisable2faPass('')
                    setDisable2faCode('')
                    setDisable2faModal(true)
                  }}
                >
                  {t('停用 2FA', 'Disable 2FA')}
                </Button>
              )}
            </div>
          </ViewportCard>
          <ViewportCard header={<span className="font-semibold text-[12px]">{t('活跃登录会话', 'Active Sessions')}</span>}>
            <div className="table-wrap">
              <table className="panel-table">
                <thead>
                  <tr>
                    <th>IP</th>
                    <th>{t('最近活动', 'Last Active')}</th>
                    <th className="text-right">{t('操作')}</th>
                  </tr>
                </thead>
                <tbody>
                  {sessions.map((s) => (
                    <tr key={s.id}>
                      <td className="mono">{s.ip} {s.current && <Chip size="sm" variant="soft">{t('当前', 'Current')}</Chip>}</td>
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
                                  load()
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
        {confirmDialog}
      </PageShell>
    )
  }

  return (
    <PageShell>
      <PageToolbar>
        <HeroTabs
          value={tab}
          onChange={(k) => setTab(k as typeof tab)}
          items={[
            { key: 'region', label: t('区域节点与出站代理', 'Language, Region & Proxy') },
            { key: 'sec', label: t('安全入口与面板 HTTPS', 'Security & Panel HTTPS') },
            { key: 'mfa', label: t('2FA / 会话 / API Key', '2FA / Sessions / API Keys') },
            { key: 'users', label: t('用户与角色', 'Users & Roles') },
            { key: 'ai', label: t('AI 接口 (OpenAI 兼容)', 'AI Providers (OpenAI)') },
            { key: 'about', label: t('更新与关于', 'Updates & About') },
          ]}
        />
      </PageToolbar>

      {/* Network Region, Language & Proxy — Full-Width Full-Viewport Split */}
      {tab === 'region' && (
        <div className="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-2 gap-3">
          <ViewportCard
            className="min-h-[300px] lg:min-h-0"
            bodyClassName="p-4 sm:p-5 space-y-5"
            header={<span className="font-semibold text-[12px]">{t('界面语言与上游网络区域', 'Language & Network Mirror Region')}</span>}
          >
            <div>
              <div className="font-semibold text-[13px] mb-1">{t('界面语言 (默认简体中文)', 'Interface Language (Default: Chinese)')}</div>
              <div className="text-[12px] text-[var(--text-muted)] mb-2.5">
                {t('随时在简体中文与英文界面之间即时切换，自动保存至本地浏览器。', 'Switch instantaneously between Simplified Chinese and English.')}
              </div>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <Card
                  onClick={() => setLang('zh')}
                  className={`p-3.5 text-left cursor-pointer border rounded-xl shadow-none transition-colors ${
                    lang === 'zh' ? 'border-[var(--text)] bg-[var(--surface-2)]' : 'border-[var(--border)] bg-[var(--bg-elevated)]'
                  }`}
                >
                  <div className="font-semibold text-[13px] flex items-center justify-between">
                    <span>简体中文 [默认]</span>
                    <StatusDot ok={lang === 'zh'} />
                  </div>
                </Card>
                <Card
                  onClick={() => setLang('en')}
                  className={`p-3.5 text-left cursor-pointer border rounded-xl shadow-none transition-colors ${
                    lang === 'en' ? 'border-[var(--text)] bg-[var(--surface-2)]' : 'border-[var(--border)] bg-[var(--bg-elevated)]'
                  }`}
                >
                  <div className="font-semibold text-[13px] flex items-center justify-between">
                    <span>English</span>
                    <StatusDot ok={lang === 'en'} />
                  </div>
                </Card>
              </div>
            </div>

            <div className="border-t border-[var(--border)] pt-4">
              <div className="font-semibold text-[13px] mb-1">{t('全局网络镜像区域 (默认为国外直连)', 'Global Network Mirror Region (Default: Global)')}</div>
              <div className="text-[12px] text-[var(--text-muted)] mb-3">
                {t(
                  '切换「国内 CN」或「国外 Global」后，Docker Hub 镜像、Node.js、Python uv、Go GOPROXY 及软件安装器会自动联动切换上游加速节点。',
                  'Automatically configures Docker Hub, Node.js, Python uv, Go GOPROXY, and installers for Global direct or China accelerated mirrors.',
                )}
              </div>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <Card
                  onClick={() => saveSettings({ network_region: 'global', sync_docker_mirrors: syncDockerMirrors ? 'true' : 'false' })}
                  className={`p-3.5 text-left cursor-pointer border rounded-xl shadow-none transition-colors ${
                    !isCN ? 'border-[var(--text)] bg-[var(--surface-2)]' : 'border-[var(--border)] bg-[var(--bg-elevated)]'
                  }`}
                >
                  <div className="font-semibold text-[13px] flex items-center justify-between">
                    <span>{t('国外直连 Global [默认]', 'Global Direct [Default]')}</span>
                    <StatusDot ok={!isCN} />
                  </div>
                  <div className="mono text-[11px] text-[var(--text-muted)] mt-1">
                    Docker Official · npmjs · PyPI · proxy.golang.org
                  </div>
                </Card>

                <Card
                  onClick={() => saveSettings({ network_region: 'cn', sync_docker_mirrors: syncDockerMirrors ? 'true' : 'false' })}
                  className={`p-3.5 text-left cursor-pointer border rounded-xl shadow-none transition-colors ${
                    isCN ? 'border-[var(--text)] bg-[var(--surface-2)]' : 'border-[var(--border)] bg-[var(--bg-elevated)]'
                  }`}
                >
                  <div className="font-semibold text-[13px] flex items-center justify-between">
                    <span>{t('国内加速 CN', 'China Accelerated (CN)')}</span>
                    <StatusDot ok={isCN} />
                  </div>
                  <div className="mono text-[11px] text-[var(--text-muted)] mt-1">
                    npmmirror · Tsinghua PyPI · goproxy.cn · docker.1ms.run
                  </div>
                </Card>
              </div>
              <div className="mt-2.5">
                <HeroCheckbox
                  checked={syncDockerMirrors}
                  onChange={setSyncDockerMirrors}
                  label={t('切换区域时同步写入 Docker daemon 镜像加速配置 (会覆盖自定义 registry-mirrors)', 'Sync Docker daemon mirrors on region switch')}
                />
              </div>
            </div>
          </ViewportCard>

          <ViewportCard
            className="min-h-[300px] lg:min-h-0"
            bodyClassName="p-4 sm:p-5 space-y-5"
            header={<span className="font-semibold text-[12px]">{t('出站代理与生效源矩阵', 'Outbound Proxy & Active Mirror Matrix')}</span>}
          >
            <div className="space-y-2">
              <Label className="block font-semibold text-[12px]">{t('出站 HTTP / SOCKS5 代理 (用于 Telegram / OpenAI / OSV 请求)', 'Outbound HTTP / SOCKS5 Proxy (Telegram / OpenAI / OSV)')}</Label>
              <div className="flex flex-col sm:flex-row gap-2">
                <Input
                  className="mono h-8 flex-1"
                  placeholder={t('socks5://10.66.0.1:1080 或 http://127.0.0.1:7890 (留空直连)', 'socks5://10.66.0.1:1080 or http://127.0.0.1:7890 (empty = direct)')}
                  value={settings.outbound_proxy || ''}
                  onChange={(e) => setSettings({ ...settings, outbound_proxy: e.target.value })}
                />
                <Button size="sm" variant="primary" onPress={() => saveSettings({ outbound_proxy: settings.outbound_proxy || '' })}>
                  {t('保存代理', 'Save Proxy')}
                </Button>
              </div>
            </div>

            <div className="border-t border-[var(--border)] pt-4 space-y-2.5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="font-semibold text-[12px]">{t('当前区域自动绑定的上游源', 'Active Upstream Endpoints for Current Region')}</div>
                <Button size="sm" variant="outline" onPress={() => navigateTo('containers', undefined, { openDockerRegistries: true })}>
                  {t('Docker 仓库与镜像加速 →', 'Registries & Mirrors →')}
                </Button>
              </div>
              <div className="table-wrap border border-[var(--border)] rounded-xl overflow-hidden">
                <table className="panel-table">
                  <thead>
                    <tr>
                      <th>{t('组件', 'Component')}</th>
                      <th>{t('当前生效上游', 'Active Upstream')}</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr>
                      <td className="mono font-medium">Docker Registry</td>
                      <td className="mono text-[var(--text-muted)]">{isCN ? 'https://docker.1ms.run' : 'https://registry-1.docker.io'}</td>
                    </tr>
                    <tr>
                      <td className="mono font-medium">Node.js / npm</td>
                      <td className="mono text-[var(--text-muted)]">{isCN ? 'https://registry.npmmirror.com' : 'https://registry.npmjs.org'}</td>
                    </tr>
                    <tr>
                      <td className="mono font-medium">Python / uv PyPI</td>
                      <td className="mono text-[var(--text-muted)]">{isCN ? 'https://pypi.tuna.tsinghua.edu.cn/simple' : 'https://pypi.org/simple'}</td>
                    </tr>
                    <tr>
                      <td className="mono font-medium">Go GOPROXY</td>
                      <td className="mono text-[var(--text-muted)]">{isCN ? 'https://goproxy.cn,direct' : 'https://proxy.golang.org,direct'}</td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </div>
          </ViewportCard>
        </div>
      )}

      {/* Security Entrance & Migration — Full-Height 2-Column Split */}
      {tab === 'sec' && (
        <div className="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-2 gap-3">
          <ViewportCard
            className="min-h-[340px] lg:min-h-0"
            bodyClassName="p-4 sm:p-5 space-y-4"
            header={<span className="font-semibold text-[12px]">{t('隐藏入口、IP 白名单与改密', 'Secret Entrance, IP Whitelist & Password')}</span>}
          >
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">
                {t('安全入口后缀 (默认 panel，访问 /panel 或 /entrance/panel；留空关闭入口拦截)', 'Secret Entrance Slug (default: panel -> /panel or /entrance/panel; blank disables)')}
              </Label>
              <Input
                className="mono h-8 w-full"
                placeholder="panel"
                value={settings.entrance_code || ''}
                onChange={(e) => setSettings({ ...settings, entrance_code: e.target.value })}
              />
              {settings.entrance_code?.trim() && (
                <div className="mono text-[10px] text-[var(--text-subtle)] mt-1 break-all">
                  {t('当前入口预览:', 'Preview:')} /{settings.entrance_code.trim().replace(/^\/+|\/+$/g, '')} {t('或', 'or')} /entrance/{settings.entrance_code.trim().replace(/^\/+|\/+$/g, '')}
                </div>
              )}
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">
                {t('IP 白名单 JSON (如 ["1.2.3.4","10.66.0.0/24"]，空数组 [] 不限制)', 'IP Whitelist JSON (e.g. ["1.2.3.4","10.66.0.0/24"]; [] = allow all)')}
              </Label>
              <Input
                className="mono h-8 w-full"
                value={settings.ip_whitelist || '[]'}
                onChange={(e) => setSettings({ ...settings, ip_whitelist: e.target.value })}
              />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">
                {t('可信反代 IP JSON (如 ["127.0.0.1"]，仅当面板套了 Nginx/Caddy 时填写)', 'Trusted Proxies JSON (e.g. ["127.0.0.1"]; only set behind Nginx/Caddy)')}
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
                saveSettings({
                  entrance_code: settings.entrance_code || '',
                  ip_whitelist: settings.ip_whitelist || '[]',
                  trusted_proxies: settings.trusted_proxies || '[]',
                })
              }
            >
              {t('保存安全策略', 'Save Security Policy')}
            </Button>

            <div className="border-t border-[var(--border)] pt-3 space-y-2.5">
              <Label className="block text-[11px] text-[var(--text-muted)]">{t('数据保留策略与资产到期提醒', 'Data Retention & Asset Expiry')}</Label>
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-2">
                <div>
                  <Label className="block text-[10px] text-[var(--text-subtle)] mb-1">{t('指标保留(天)', 'Metrics (days)')}</Label>
                  <Input type="number" min={1} max={3650} className="mono h-8 w-full" value={settings.metrics_retention_days || '7'} onChange={(e) => setSettings({ ...settings, metrics_retention_days: e.target.value })} />
                </div>
                <div>
                  <Label className="block text-[10px] text-[var(--text-subtle)] mb-1">{t('审计保留(天)', 'Audits (days)')}</Label>
                  <Input type="number" min={1} max={3650} className="mono h-8 w-full" value={settings.audit_retention_days || '90'} onChange={(e) => setSettings({ ...settings, audit_retention_days: e.target.value })} />
                </div>
                <div>
                  <Label className="block text-[10px] text-[var(--text-subtle)] mb-1">{t('拨测历史(天)', 'Monitors (days)')}</Label>
                  <Input type="number" min={1} max={3650} className="mono h-8 w-full" value={settings.monitor_retention_days || '30'} onChange={(e) => setSettings({ ...settings, monitor_retention_days: e.target.value })} />
                </div>
                <div>
                  <Label className="block text-[10px] text-[var(--text-subtle)] mb-1">{t('节点到期提醒(天)', 'Expiry Warn (d)')}</Label>
                  <Input type="number" min={1} max={365} className="mono h-8 w-full" value={settings.alert_node_expire_days || '7'} onChange={(e) => setSettings({ ...settings, alert_node_expire_days: e.target.value })} />
                </div>
              </div>
              <Button
                size="sm"
                variant="outline"
                onPress={() =>
                  saveSettings({
                    metrics_retention_days: settings.metrics_retention_days || '7',
                    audit_retention_days: settings.audit_retention_days || '90',
                    monitor_retention_days: settings.monitor_retention_days || '30',
                    alert_node_expire_days: settings.alert_node_expire_days || '7',
                  })
                }
              >
                {t('保存保留策略', 'Save Retention Policy')}
              </Button>
            </div>

            <div className="border-t border-[var(--border)] pt-3 space-y-2">
              <Label className="block text-[11px] text-[var(--text-muted)]">{t('修改当前管理员密码', 'Change Admin Password')}</Label>
              <div className="flex flex-col gap-2">
                <Input type="password" className="mono h-8 w-full" placeholder={t('当前密码', 'Current Password')} value={currentPass} onChange={(e) => setCurrentPass(e.target.value)} />
                <div className="flex flex-col sm:flex-row gap-2">
                  <Input type="password" className="mono h-8 flex-1" placeholder={t('新密码 (>= 8位)', 'New password (>= 8 chars)')} value={newPass} onChange={(e) => setNewPass(e.target.value)} />
                  <Button
                    size="sm"
                    variant="outline"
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
            </div>

            <div className="border-t border-[var(--border)] pt-3 flex flex-wrap items-center justify-between gap-2 text-[11px] text-[var(--text-muted)]">
              <span>{t('IP 黑名单与 SSH 防爆破已收拢至「安全」；推送通道与告警规则已迁至「监控」。', 'IP Blacklist & SSH Guard moved to Security; Notifications moved to Monitors.')}</span>
              <div className="flex gap-2">
                <Button size="sm" variant="outline" onPress={() => navigateTo('audits', 'blacklist')}>
                  {t('黑名单 →', 'Blacklist →')}
                </Button>
                <Button size="sm" variant="outline" onPress={() => navigateTo('monitors', 'channels')}>
                  {t('告警推送 →', 'Monitors →')}
                </Button>
              </div>
            </div>
          </ViewportCard>

          <ViewportCard
            className="min-h-[340px] lg:min-h-0"
            bodyClassName="p-4 sm:p-5 space-y-4"
            header={<span className="font-semibold text-[12px]">{t('面板 HTTPS 与整机迁移入口', 'Panel HTTPS & Migration Shortcut')}</span>}
          >
            <div className="panel-surface p-3 flex flex-wrap items-center justify-between gap-2 text-[12px]">
              <span className="text-[var(--text-muted)]">
                {t('整机迁移、备份与历史配置快照已统一收拢至「备份」中心。', 'Full panel migration and snapshots are unified in Backups.')}
              </span>
              <Button size="sm" variant="outline" onPress={() => navigateTo('backups', 'migration')}>
                {t('整机迁移 →', 'Migration →')}
              </Button>
            </div>

            <div className="border-t border-[var(--border)] pt-3 space-y-2.5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="font-semibold text-[12px]">
                  {t('面板自身 HTTPS 配置 (:18888 / :19999 TLS)', 'Panel HTTPS (:18888 / :19999 TLS)')}
                </div>
                {tlsStatus && (
                  <Chip size="sm" variant="soft" color={tlsStatus.self_signed ? 'default' : 'success'} className="mono text-[10px]">
                    {tlsStatus.source === 'acme'
                      ? "Let's Encrypt / ACME"
                      : tlsStatus.source === 'custom_db'
                        ? t('数据库证书', 'DB Cert')
                        : tlsStatus.tls_enabled
                          ? t('自签名证书', 'Self-signed')
                          : t('HTTP (dev)', 'HTTP (dev)')}
                  </Chip>
                )}
              </div>
              <div className="text-[11px] text-[var(--text-muted)] leading-relaxed">
                {t(
                  'Linux 生产环境默认强制启用 HTTPS（支持 ACME 热重载 panel-acme.crt/.key 与一键签发 Let\'s Encrypt 域名/IP 证书；本地开发可用 PANEL_ALLOW_HTTP=1）。',
                  'Production Linux enforces HTTPS (supports hot-reload panel-acme.crt/.key and one-click Let\'s Encrypt domain/IP certs; PANEL_ALLOW_HTTP=1 for dev).',
                )}
              </div>
              {tlsStatus && tlsStatus.tls_enabled && (
                <div className="panel-surface p-2.5 mono text-[11px] space-y-1">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="truncate">
                      {t('签发者:', 'Issuer:')} {tlsStatus.issuer || '-'}
                      {tlsStatus.not_after > 0 && ` · ${t('到期', 'Expires')} ${fmtTime(tlsStatus.not_after)} (${tlsStatus.days_left}d)`}
                    </span>
                    {(tlsStatus.auto_renew_enabled || tlsStatus.acme_renew_timer_active) && (
                      <Chip size="sm" variant="soft" color="success" className="mono text-[10px]">
                        {t('自动续期替换: 已启用', 'Auto-Renew & Replace: ON')}
                      </Chip>
                    )}
                  </div>
                  {(tlsStatus.auto_renew_enabled || tlsStatus.acme_renew_timer_active) && (
                    <div className="text-[10px] text-[var(--text-subtle)]">
                      {t('到期前自动续期并热替换生效，无需重启面板。', 'Automatically renews before expiry and hot-swaps live without restart.')}
                    </div>
                  )}
                  {(tlsStatus.ip_addresses?.length > 0 || tlsStatus.dns_names?.length > 0) && (
                    <div className="text-[var(--text-muted)] truncate">
                      SAN: {[...(tlsStatus.ip_addresses || []), ...(tlsStatus.dns_names || [])].join(', ')}
                    </div>
                  )}
                  {tlsStatus.fingerprint && (
                    <div className="flex items-center justify-between gap-2 text-[var(--text-subtle)]">
                      <span className="truncate">SHA-256: {tlsStatus.fingerprint}</span>
                      <Button
                        size="sm"
                        variant="outline"
                        onPress={async () => {
                          await copyText(tlsStatus.fingerprint)
                          toast(t('已复制指纹', 'Fingerprint copied'))
                        }}
                      >
                        {t('复制', 'Copy')}
                      </Button>
                    </div>
                  )}
                </div>
              )}
              <div className="flex flex-wrap gap-2">
                <Button
                  size="sm"
                  variant="primary"
                  onPress={() => {
                    setTlsTarget((tlsStatus?.ip_addresses?.find((ip) => ip !== '127.0.0.1' && ip !== '::1') || ''))
                    setTlsIssueModal(true)
                  }}
                >
                  {t('一键签发 Let\'s Encrypt 证书', 'Issue Let\'s Encrypt Cert')}
                </Button>
                <Button size="sm" variant="outline" onPress={() => setTlsUploadModal(true)}>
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
                    <Button size="sm" variant="outline" onPress={() => setTlsResetConfirm(true)}>
                      {t('恢复自签', 'Reset Self-Signed')}
                    </Button>
                  </>
                )}
              </div>
              <HeroCheckbox
                checked={settings.panel_https === 'true'}
                onChange={(checked) => setSettings({ ...settings, panel_https: checked ? 'true' : 'false' })}
                label={t('本地开发也强制启用 HTTPS（紧急重置：panel reset-https）', 'Also enforce HTTPS in dev (rescue: panel reset-https)')}
              />
              <div className="flex flex-col sm:flex-row gap-2">
                <div className="flex-1 min-w-0">
                  <HeroSelect
                    value={settings.panel_https_cert_id || '__none__'}
                    onChange={(v) => setSettings({ ...settings, panel_https_cert_id: v === '__none__' ? '' : v })}
                    options={[
                      { value: '__none__', label: t('-- 使用自动 / ACME 热重载证书 --', '-- Use Auto / ACME Hot-Reload --') },
                      ...certs.map((c) => ({ value: c.id, label: `${c.primary_domain} (${c.id})` })),
                    ]}
                  />
                </div>
                <Button
                  size="sm"
                  variant="outline"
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
          </ViewportCard>
        </div>
      )}

      {/* 2FA, Sessions, API Keys — Full-Height Workspace */}
      {tab === 'mfa' && (
        <div className="flex-1 min-h-0 flex flex-col gap-3">
          <div className="shrink-0 grid grid-cols-1 lg:grid-cols-2 gap-3">
            <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 space-y-3 shadow-xs">
              <div className="flex items-center justify-between">
                <span className="font-semibold text-[13px]">{t('双因素认证 (TOTP 2FA)', 'Two-Factor Auth (TOTP 2FA)')}</span>
                <Chip size="sm" variant="soft" className="mono gap-1.5">
                  <StatusDot ok={totpEnabled} />
                  <span>{totpEnabled ? t('已启用') : t('未开启', 'Disabled')}</span>
                </Chip>
              </div>
              {!totpEnabled ? (
                <>
                  {!totpSetup ? (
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
                        <Input className="mono h-8 flex-1" placeholder={t('输入 6 位动态码验证', 'Enter 6-digit code')} value={totpCode} onChange={(e) => setTotpCode(e.target.value)} />
                        <Button
                          size="sm"
                          variant="primary"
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
                  )}
                </>
              ) : (
                <Button
                  size="sm"
                  variant="outline"
                  onPress={() => {
                    setDisable2faPass('')
                    setDisable2faCode('')
                    setDisable2faModal(true)
                  }}
                >
                  {t('停用 2FA', 'Disable 2FA')}
                </Button>
              )}
            </Card>

            <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 space-y-3 shadow-xs">
              <div className="font-semibold text-[13px]">{t('个人 API Key / CI/CD Token', 'Personal API Key / CI/CD Token')}</div>
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
                <Input className="mono h-8" placeholder={t('Token 备注名 e.g. github-actions', 'Token name e.g. github-actions')} value={keyName} onChange={(e) => setKeyName(e.target.value)} />
                <HeroSelect
                  size="sm"
                  value={keyScope}
                  onChange={setKeyScope}
                  options={[
                    { value: '["*"]', label: t('全部权限 (*)', 'Full Access (*)') },
                    { value: '["read"]', label: t('只读 (read)', 'Read-only (read)') },
                    { value: '["docker"]', label: t('仅容器 (docker)', 'Docker Only (docker)') },
                    { value: '["tools"]', label: t('仅工具 (tools)', 'Tools Only (tools)') },
                  ]}
                />
                <Input className="mono h-8" placeholder={t('允许 IP JSON []', 'Allowed IPs JSON []')} value={keyAllowedIPs} onChange={(e) => setKeyAllowedIPs(e.target.value)} />
              </div>
              <div className="flex justify-end">
                <Button
                  size="sm"
                  variant="primary"
                  onPress={async () => {
                    const res = await api<{ token: string }>('/api/v1/auth/api-keys', {
                      method: 'POST',
                      body: JSON.stringify({ name: keyName, scopes: keyScope, allowed_ips: keyAllowedIPs }),
                    })
                    setNewApiToken(res.token)
                    toast(t('API Key 已签发 (仅展示一次)', 'API Key issued (shown once)'))
                    load()
                  }}
                >
                  {t('签发 Token', 'Issue Token')}
                </Button>
              </div>
              {newApiToken && (
                <div className="panel-surface p-2 mono text-[11px] break-all">
                  {t('新 Token (请立即复制):', 'New Token (copy now):')} <strong>{newApiToken}</strong>
                </div>
              )}
              <div className="space-y-1">
                {apiKeys.map((k) => (
                  <div key={k.id} className="flex items-center justify-between mono text-[11px] border-b border-[var(--border)] py-1">
                    <span>
                      {k.name} ({k.token_prefix})
                    </span>
                    <Button
                      size="sm"
                      variant="outline"
                      onPress={() => {
                        confirm({
                          title: t('吊销 API Key', 'Revoke API Key'),
                          message: t('确认吊销 API Key「{name}」？使用该密钥的外部调用将立即失效。', 'Revoke API Key "{name}"?', { name: k.name }),
                          danger: true,
                          onConfirm: async () => {
                            await api(`/api/v1/auth/api-keys/${k.id}`, { method: 'DELETE' })
                            load()
                          },
                        })
                      }}
                    >
                      {t('吊销', 'Revoke')}
                    </Button>
                  </div>
                ))}
              </div>
            </Card>
          </div>

          <ViewportCard
            className="min-h-[200px]"
            header={<span className="font-semibold text-[12px]">{t('活跃登录会话', 'Active Sessions')}</span>}
          >
            <div className="table-wrap">
              <table className="panel-table">
                <thead>
                  <tr>
                    <th>IP</th>
                    <th>User-Agent</th>
                    <th>{t('最近活动', 'Last Active')}</th>
                    <th className="text-right">{t('操作')}</th>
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
                                  load()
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
      )}

      {/* Users & Roles (RBAC) */}
      {tab === 'users' && (
        <div className="flex-1 min-h-0 overflow-y-auto space-y-4">
          <SettingsUsersTab users={users} onReload={load} toast={toast} />
          <AccessControl users={users} onReload={load} toast={toast} />
        </div>
      )}

      {/* AI Providers — Full-Height 2-Column Split */}
      {tab === 'ai' && (
        <div className="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-2 gap-3">
          <ViewportCard
            className="min-h-[280px] lg:min-h-0"
            bodyClassName="p-4 sm:p-5 space-y-3"
            header={
              <div className="flex items-center justify-between gap-2 w-full">
                <span className="font-semibold text-[12px]">
                  {aiEditId
                    ? t('编辑 AI 接入源', 'Edit AI Provider')
                    : t('添加 / 更新 AI 接入源（默认 Cloudflare 免费 AI）', 'Add / Update AI Provider (Default: Cloudflare Free AI)')}
                </span>
                {aiEditId && (
                  <Button
                    size="sm"
                    variant="outline"
                    onPress={() => {
                      setAiEditId('')
                      setAiPreset('cloudflare')
                      setAiCfAccountId('')
                      setAiName(AI_PROVIDER_PRESETS.cloudflare.name)
                      setAiBaseURL(AI_PROVIDER_PRESETS.cloudflare.baseURL)
                      setAiModel(DEFAULT_CF_AI_MODEL)
                      setAiKey('')
                    }}
                  >
                    {t('取消编辑', 'Cancel')}
                  </Button>
                )}
              </div>
            }
          >
            <div className="flex flex-wrap gap-1.5">
              {(['cloudflare', 'openrouter', 'deepseek', 'custom'] as AIPresetKey[]).map((key) => {
                const preset = AI_PROVIDER_PRESETS[key]
                const active = aiPreset === key
                return (
                  <Button
                    key={key}
                    size="sm"
                    variant={active ? 'primary' : 'outline'}
                    onPress={() => {
                      setAiPreset(key)
                      setAiName(preset.name)
                      setAiModel(preset.model)
                      setAiModelsList([])
                      if (key === 'cloudflare') {
                        setAiBaseURL(buildCloudflareAIBaseURL(aiCfAccountId))
                      } else {
                        setAiBaseURL(preset.baseURL)
                      }
                    }}
                  >
                    {t(preset.labelZh, preset.labelEn)}
                  </Button>
                )
              })}
            </div>
            {aiPreset === 'cloudflare' && (
              <div className="panel-surface p-2.5 text-[11px] text-[var(--text-muted)] leading-relaxed">
                {t(
                  'Cloudflare Workers AI 每日提供 10,000 Neurons 免费额度（无需绑卡），默认使用 @cf/openai/gpt-oss-20b，可自由选择任意免费开源模型。填入 Account ID 与带 Workers AI Read/Edit 权限的 API Token 即可使用。',
                  'Cloudflare Workers AI includes 10,000 free Neurons/day. Defaults to @cf/openai/gpt-oss-20b and lets you switch any free open-weight model freely.',
                )}
              </div>
            )}
            <Input className="h-8 w-full" placeholder={t('名称 e.g. Cloudflare Workers AI', 'Name e.g. Cloudflare Workers AI')} value={aiName} onChange={(e) => setAiName(e.target.value)} />
            {aiPreset === 'cloudflare' && (
              <Input
                className="mono h-8 w-full"
                placeholder={t('Cloudflare Account ID（控制台右侧栏获取）', 'Cloudflare Account ID')}
                value={aiCfAccountId}
                onChange={(e) => {
                  const id = e.target.value.trim()
                  setAiCfAccountId(id)
                  setAiBaseURL(buildCloudflareAIBaseURL(id))
                }}
              />
            )}
            <Input
              className="mono h-8 w-full"
              placeholder="Base URL e.g. https://api.cloudflare.com/client/v4/accounts/{account_id}/ai/v1"
              value={aiBaseURL}
              onChange={(e) => {
                const v = e.target.value
                setAiBaseURL(v)
                if (isCloudflareAIBaseURL(v)) {
                  setAiCfAccountId(extractCloudflareAccountID(v))
                }
              }}
            />
            <Input
              type="password"
              className="mono h-8 w-full"
              placeholder={
                aiEditId
                  ? t('留空保持原 API Key / Token 不变', 'Leave blank to keep existing API Token')
                  : aiPreset === 'cloudflare'
                    ? 'Cloudflare Workers AI API Token'
                    : 'API Key'
              }
              value={aiKey}
              onChange={(e) => setAiKey(e.target.value)}
            />
            {(aiPreset === 'cloudflare' || isCloudflareAIBaseURL(aiBaseURL)) && (
              <HeroSelect
                ariaLabel={t('选择 Cloudflare 免费模型', 'Select Cloudflare Free Model')}
                value={
                  CLOUDFLARE_FREE_MODELS.some((m) => m.id === aiModel) || aiModelsList.includes(aiModel)
                    ? aiModel
                    : '__custom__'
                }
                onChange={(v) => {
                  if (v !== '__custom__') setAiModel(v)
                }}
                options={[
                  ...CLOUDFLARE_FREE_MODELS.map((m) => ({
                    value: m.id,
                    label: `${m.label} (${m.id}) · ${t(m.descZh, m.descEn)}`,
                  })),
                  ...aiModelsList
                    .filter((id) => !CLOUDFLARE_FREE_MODELS.some((m) => m.id === id))
                    .map((id) => ({ value: id, label: id })),
                  ...(!CLOUDFLARE_FREE_MODELS.some((m) => m.id === aiModel) && !aiModelsList.includes(aiModel)
                    ? [{ value: '__custom__', label: `${t('自定义模型', 'Custom')}: ${aiModel || '-'}` }]
                    : []),
                ]}
              />
            )}
            <div className="flex gap-2">
              <Input className="mono h-8 flex-1" placeholder={t('模型 ID e.g. @cf/openai/gpt-oss-20b', 'Model ID e.g. @cf/openai/gpt-oss-20b')} value={aiModel} onChange={(e) => setAiModel(e.target.value)} />
              <Button
                size="sm"
                variant="outline"
                onPress={async () => {
                  const res = await api<string[]>('/api/v1/ai/providers/models', {
                    method: 'POST',
                    body: JSON.stringify({
                      provider_id: aiEditId || undefined,
                      base_url: aiBaseURL.trim(),
                      api_key: aiKey.trim(),
                    }),
                  })
                  setAiModelsList(res || [])
                  toast(t('成功获取 {n} 个可用模型', 'Fetched {n} models', { n: (res || []).length }))
                }}
              >
                {aiPreset === 'cloudflare' || isCloudflareAIBaseURL(aiBaseURL)
                  ? t('拉取免费模型', 'Fetch CF Models')
                  : t('拉取 /models', 'Fetch /models')}
              </Button>
            </div>
            {aiModelsList.length > 0 && (
              <div className="flex flex-wrap gap-1.5 max-h-28 overflow-y-auto">
                {aiModelsList.slice(0, 24).map((m) => (
                  <button key={m} className="cursor-pointer" onClick={() => setAiModel(m)}>
                    <Chip size="sm" variant="soft" className="mono">
                      {m}
                    </Chip>
                  </button>
                ))}
              </div>
            )}
            <Button
              size="sm"
              variant="primary"
              onPress={async () => {
                if (aiBaseURL.includes('{account_id}')) {
                  toast(t('请先填写 Cloudflare Account ID', 'Please enter your Cloudflare Account ID'), true)
                  return
                }
                await api('/api/v1/ai/providers', {
                  method: 'POST',
                  body: JSON.stringify({
                    id: aiEditId || undefined,
                    name: aiName.trim() || AI_PROVIDER_PRESETS.cloudflare.name,
                    base_url: aiBaseURL.trim(),
                    api_key: aiKey.trim(),
                    model: aiModel.trim() || DEFAULT_CF_AI_MODEL,
                    is_default: true,
                    enabled: true,
                  }),
                })
                toast(t('AI 服务商已加密保存并设为默认', 'AI provider saved as default'))
                setAiKey('')
                setAiEditId('')
                window.dispatchEvent(new Event('panel:ai-providers-updated'))
                load()
              }}
            >
              {t('保存并设为默认 AI', 'Save Default Provider')}
            </Button>

            <div className="border-t border-[var(--border)] pt-3 space-y-2.5">
              <div className="text-[11px] font-medium text-[var(--text-muted)]">{t('AI 自动化与安全策略', 'AI Automation & Safety')}</div>
              <div className="flex items-center justify-between gap-3">
                <div className="text-[12px]">
                  <div>{t('告警触发后自动 AI 根因分析', 'Auto-analyze alerts with AI')}</div>
                  <div className="text-[11px] text-[var(--text-subtle)]">{t('异步分析并追加推送，内置去重与每小时 12 次限流', 'Async with dedupe & 12/hr rate limit')}</div>
                </div>
                <HeroSwitch
                  checked={settings.ai_alert_analysis === 'true'}
                  onChange={(v) => saveSettings({ ai_alert_analysis: v ? 'true' : 'false' })}
                />
              </div>
              <div className="flex items-center justify-between gap-3">
                <div className="text-[12px]">
                  <div>{t('允许 AI 助手执行高危命令', 'Allow dangerous AI commands')}</div>
                  <div className="text-[11px] text-[var(--text-subtle)]">{t('默认关闭；开启后仍需输入目标节点名二次确认并记录审计', 'Off by default; still requires node-name confirmation')}</div>
                </div>
                <HeroSwitch
                  checked={settings.ai_allow_dangerous_exec === 'true'}
                  onChange={(v) => saveSettings({ ai_allow_dangerous_exec: v ? 'true' : 'false' })}
                />
              </div>
              <AiInspectCard settings={settings} onSaveSettings={saveSettings} toast={toast} />
            </div>
          </ViewportCard>

          <ViewportCard
            className="min-h-[240px] lg:min-h-0"
            bodyClassName="p-4 sm:p-5 space-y-2.5"
            header={<span className="font-semibold text-[12px]">{t('已配置 AI 接入源', 'Configured AI Providers')}</span>}
          >
            {aiProviders.length === 0 && <div className="text-[12px] text-[var(--text-subtle)]">{t('尚未配置 AI 服务商', 'No AI providers configured')}</div>}
            {aiProviders.map((p) => (
              <div key={p.id} className="panel-surface p-3 flex items-center justify-between gap-2 text-[12px]">
                <div className="min-w-0">
                  <div className="font-semibold flex items-center gap-1.5">
                    <StatusDot ok={p.is_default} /> {p.name} <span className="mono text-[11px] text-[var(--text-muted)]">{p.model}</span>
                  </div>
                  <div className="mono text-[11px] text-[var(--text-subtle)] truncate">
                    {p.base_url} · {p.api_key}
                  </div>
                </div>
                <div className="flex items-center gap-1.5 shrink-0">
                  <Button
                    size="sm"
                    variant="outline"
                    onPress={() => {
                      setAiEditId(p.id)
                      setAiName(p.name)
                      setAiBaseURL(p.base_url)
                      setAiModel(p.model)
                      setAiKey('')
                      if (isCloudflareAIBaseURL(p.base_url)) {
                        setAiPreset('cloudflare')
                        setAiCfAccountId(extractCloudflareAccountID(p.base_url))
                      } else if (/openrouter\.ai/i.test(p.base_url)) {
                        setAiPreset('openrouter')
                      } else if (/deepseek\.com/i.test(p.base_url)) {
                        setAiPreset('deepseek')
                      } else {
                        setAiPreset('custom')
                      }
                    }}
                  >
                    {t('编辑', 'Edit')}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    onPress={() => {
                      confirm({
                        title: t('删除 AI Provider', 'Delete AI Provider'),
                        message: t('确认删除模型配置「{name}」？', 'Delete AI provider "{name}"?', { name: p.name }),
                        danger: true,
                        onConfirm: async () => {
                          await api(`/api/v1/ai/providers/${p.id}`, { method: 'DELETE' })
                          if (aiEditId === p.id) setAiEditId('')
                          window.dispatchEvent(new Event('panel:ai-providers-updated'))
                          load()
                        },
                      })
                    }}
                  >
                    {t('删除')}
                  </Button>
                </div>
              </div>
            ))}
          </ViewportCard>
        </div>
      )}

      {/* Updates, Version & CLI Rescue — Full-Height 2-Column Split */}
      {tab === 'about' && (
        <SettingsAboutTab
          sysVer={sysVer}
          setSysVer={setSysVer}
          updRepo={updRepo}
          setUpdRepo={setUpdRepo}
          updURL={updURL}
          setUpdURL={setUpdURL}
          updStatus={updStatus}
          setUpdStatus={setUpdStatus}
          updLogOpen={updLogOpen}
          setUpdLogOpen={setUpdLogOpen}
          isUpdating={isUpdating}
          updateUploadRef={updateUploadRef}
          startUpdatePolling={startUpdatePolling}
          uploadOfflineBinary={uploadOfflineBinary}
          setUninstallText={setUninstallText}
          setKeepData={setKeepData}
          setUninstallModal={setUninstallModal}
          toast={toast}
        />
      )}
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
              <Button size="sm" variant="outline" onPress={() => setDisable2faModal(false)}>{t('取消')}</Button>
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
      {confirmDialog}
    </PageShell>
  )
}
