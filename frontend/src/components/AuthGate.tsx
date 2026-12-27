import React, { useEffect, useState } from 'react'
import { Button, Card, Input, Label, Spinner } from '@heroui/react'
import { Fingerprint, Languages, Lock, Moon, Server, ShieldCheck, Sun, Trash2 } from 'lucide-react'
import { ApiError, api } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { isPasskeySupported, loginWithPasskey } from '../lib/webauthn'
import {
  ServerProfile,
  addServerProfile,
  getActiveServerBase,
  listServerProfiles,
  removeServerProfile,
  setActiveProfileToken,
  setActiveServerBase,
} from '../lib/serverProfiles'
import { PanelLogo } from './PanelLogo'

export function AuthGate({
  onAuthenticated,
}: {
  onAuthenticated: () => void
}) {
  const { lang, toggleLang, t } = useI18n()
  const [skin, setSkin] = useState<'white' | 'black'>(() =>
    typeof window !== 'undefined' && localStorage.getItem('panel-skin') === 'black' ? 'black' : 'white',
  )
  const toggleSkin = () => {
    const next = skin === 'white' ? 'black' : 'white'
    setSkin(next)
    localStorage.setItem('panel-skin', next)
    const html = document.documentElement
    html.setAttribute('data-skin', next)
    html.setAttribute('data-theme', next === 'black' ? 'dark' : 'light')
    html.classList.toggle('dark', next === 'black')
  }
  const [username, setUsername] = useState('admin')
  const [password, setPassword] = useState('')
  const [mfaTicket, setMfaTicket] = useState('')
  const [totpCode, setTotpCode] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [demoInfo, setDemoInfo] = useState<{ enabled: boolean; username?: string; password?: string; note?: string } | null>(null)
  const [ssoProviders, setSsoProviders] = useState<{ id: string; name: string; protocol: string }[]>([])
  const [serverOpen, setServerOpen] = useState(false)
  const [profiles, setProfiles] = useState<ServerProfile[]>(() => listServerProfiles())
  const [activeServer, setActiveServer] = useState(() => getActiveServerBase())
  const [srvName, setSrvName] = useState('')
  const [srvUrl, setSrvUrl] = useState('')
  const [srvEnt, setSrvEnt] = useState('')
  const passkeyOK = isPasskeySupported()

  useEffect(() => {
    api<{ enabled: boolean; username?: string; password?: string; note?: string }>('/api/v1/public/demo-info', { silentError: true })
      .then((d) => {
        if (d?.enabled) {
          setDemoInfo(d)
          setUsername(d.username || 'demo')
        }
      })
      .catch(() => {})
    api<{ id: string; name: string; protocol: string }[]>('/api/v1/auth/sso/providers', { silentError: true })
      .then((list) => {
        if (Array.isArray(list)) setSsoProviders(list)
      })
      .catch(() => {})
  }, [])

  const handleDemoLogin = async () => {
    if (!demoInfo?.enabled) return
    const u = demoInfo.username || 'demo'
    const p = demoInfo.password || ''
    setUsername(u)
    setPassword(p)
    setError('')
    setLoading(true)
    try {
      await api('/api/v1/auth/login', {
        method: 'POST',
        body: JSON.stringify({ username: u, password: p }),
      })
      onAuthenticated()
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
    } finally {
      setLoading(false)
    }
  }

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault()
    setError('')
    setLoading(true)
    try {
      const res = await api<{ require_2fa: boolean; mfa_ticket?: string; session_token?: string }>('/api/v1/auth/login', {
        method: 'POST',
        body: JSON.stringify({ username, password }),
      })
      if (res.session_token) setActiveProfileToken(res.session_token)
      if (res.require_2fa && res.mfa_ticket) {
        setMfaTicket(res.mfa_ticket)
      } else {
        onAuthenticated()
      }
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) {
        setError(t('安全入口已失效或已变更，请通过正确的安全入口路径重新访问', 'Entrance expired or changed. Please reopen using the valid entrance URL.'))
      } else {
        setError(err instanceof Error ? err.message : String(err))
      }
    } finally {
      setLoading(false)
    }
  }

  const handleVerify2FA = async (e: React.FormEvent) => {
    e.preventDefault()
    setError('')
    setLoading(true)
    try {
      const vRes = await api<{ session_token?: string }>('/api/v1/auth/2fa/verify', {
        method: 'POST',
        body: JSON.stringify({ mfa_ticket: mfaTicket, code: totpCode }),
      })
      if (vRes?.session_token) setActiveProfileToken(vRes.session_token)
      onAuthenticated()
    } catch (err) {
      if (err instanceof ApiError && err.status === 404) {
        setError(t('安全入口已失效或已变更，请通过正确的安全入口路径重新访问', 'Entrance expired or changed. Please reopen using the valid entrance URL.'))
      } else {
        setError(err instanceof Error ? err.message : String(err))
      }
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="min-h-dvh flex items-center justify-center bg-[var(--bg)] text-[var(--text)] p-4">
      <Card className="w-full max-w-[420px] bg-[var(--bg-elevated)] border border-[var(--border-strong)] rounded-3xl p-7 sm:p-8 shadow-2xl gap-6">
        <Card.Header className="flex flex-row items-center justify-between gap-2 border-b border-[var(--border)] pb-4 px-0 pt-0">
          <div className="flex items-center gap-3 min-w-0">
            <PanelLogo size={40} />
            <div className="min-w-0">
              <div className="font-semibold tracking-wider text-[16px] leading-tight">PANEL</div>
              <div className="text-[12px] text-[var(--text-muted)] truncate">{t('服务器运维控制台', 'Server Operations Console')}</div>
            </div>
          </div>
          <div className="flex items-center gap-1.5 shrink-0">
            <Button
              size="sm"
              variant="outline"
              isIconOnly
              onPress={toggleSkin}
              className="h-8 w-8 min-w-8"
              aria-label={skin === 'white' ? t('切换深色主题', 'Dark mode') : t('切换浅色主题', 'Light mode')}
            >
              {skin === 'white' ? <Moon className="w-4 h-4" /> : <Sun className="w-4 h-4" />}
            </Button>
            <Button
              size="sm"
              variant="outline"
              onPress={toggleLang}
              className="mono h-8 px-2.5 text-[11.5px]"
              aria-label={t('切换语言', 'Switch language')}
            >
              <Languages className="w-3.5 h-3.5" />
              <span>{lang === 'zh' ? 'EN' : '中文'}</span>
            </Button>
          </div>
        </Card.Header>
        {demoInfo?.enabled && !mfaTicket && (
          <div className="rounded-xl border border-[var(--border-strong)] bg-[var(--surface-2)] p-2.5 flex items-center justify-between gap-2 text-[11px]">
            <span className="text-[var(--text-muted)]">{demoInfo.note || t('只读演示沙箱已启用，已屏蔽写操作与敏感数据。', 'Read-only demo sandbox enabled.')}</span>
            <Button
              size="sm"
              variant="primary"
              isDisabled={loading}
              onPress={() => { void handleDemoLogin() }}
              className="shrink-0"
            >
              {t('一键登录演示', 'Enter Demo')}
            </Button>
          </div>
        )}

        <Card.Content className="p-0">
          {!mfaTicket ? (
            <form onSubmit={handleLogin} className="space-y-4">
              <div className="space-y-1.5">
                <Label className="block text-[12.5px] font-medium text-[var(--text-muted)]">{t('用户名', 'Username')}</Label>
                <Input
                  className="mono h-10 w-full rounded-xl text-[13.5px]"
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  autoFocus
                  required
                />
              </div>
              <div className="space-y-1.5">
                <Label className="block text-[12.5px] font-medium text-[var(--text-muted)]">{t('密码', 'Password')}</Label>
                <Input
                  type="password"
                  className="mono h-10 w-full rounded-xl text-[13.5px]"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  required
                />
              </div>
              {error && (
                <div className="p-2.5 rounded-lg border text-[11px] mono break-words" style={{ background: 'var(--danger-bg)', borderColor: 'var(--danger-border)', color: 'var(--danger-text)' }}>
                  {error}
                </div>
              )}
              <Button type="submit" variant="primary" fullWidth isDisabled={loading} className="h-10 rounded-xl font-medium text-[14px]">
                {loading ? <Spinner size="sm" color="current" /> : <Lock className="w-3.5 h-3.5" />}
                <span>{loading ? t('正在验证...', 'Authenticating...') : t('登录面板', 'Sign In')}</span>
              </Button>
              {passkeyOK && (
                <Button
                  type="button"
                  variant="outline"
                  fullWidth
                  isDisabled={loading}
                  className="h-9 rounded-xl text-[12.5px]"
                  onPress={async () => {
                    setError('')
                    setLoading(true)
                    try {
                      await loginWithPasskey(username)
                      onAuthenticated()
                    } catch (err) {
                      setError(err instanceof Error ? err.message : String(err))
                    } finally {
                      setLoading(false)
                    }
                  }}
                >
                  <Fingerprint className="w-4 h-4" />
                  <span>{t('使用 Passkey / Face ID 登录', 'Sign in with Passkey')}</span>
                </Button>
              )}
              <div className="pt-1 border-t border-[var(--border)]">
                <button
                  type="button"
                  onClick={() => setServerOpen((v) => !v)}
                  className="w-full flex items-center justify-between text-[11px] text-[var(--text-muted)] hover:text-[var(--text)] cursor-pointer py-1"
                >
                  <span className="inline-flex items-center gap-1.5">
                    <Server className="w-3.5 h-3.5" />
                    {t('切换主控服务器', 'Switch Master Server')}
                  </span>
                  <span className="mono truncate max-w-[180px]">{activeServer || t('当前域名', 'Current origin')}</span>
                </button>
                {ssoProviders.length > 0 && (
                  <div className="space-y-1.5 pb-2">
                    {ssoProviders.map((sp) => (
                      <Button
                        key={sp.id}
                        type="button"
                        variant="outline"
                        size="sm"
                        className="w-full"
                        onPress={() => {
                          if (sp.protocol === 'oidc') {
                            window.location.href = `/api/v1/auth/sso/${sp.id}/login`
                          }
                        }}
                      >
                        {t('使用 {name} 登录 ({proto})', 'Sign in with {name} ({proto})', { name: sp.name, proto: sp.protocol.toUpperCase() })}
                      </Button>
                    ))}
                  </div>
                )}
                {serverOpen && (
                  <div className="mt-2 space-y-2 rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/50 p-2.5 text-[11px]">
                    <div
                      onClick={() => {
                        setActiveServerBase('')
                        setActiveServer('')
                        window.location.reload()
                      }}
                      className={`px-2 py-1 rounded-lg cursor-pointer mono ${!activeServer ? 'bg-[var(--bg-elevated)] font-semibold' : 'hover:bg-[var(--surface-hover)]'}`}
                    >
                      {t('默认（当前站点）', 'Default (current origin)')}
                    </div>
                    {profiles.map((pr) => (
                      <div key={pr.id} className="flex items-center justify-between gap-1">
                        <button
                          type="button"
                          onClick={() => {
                            setActiveServerBase(pr.url)
                            setActiveServer(pr.url)
                            window.location.reload()
                          }}
                          className={`flex-1 text-left px-2 py-1 rounded-lg truncate cursor-pointer mono ${activeServer === pr.url ? 'bg-[var(--bg-elevated)] font-semibold' : 'hover:bg-[var(--surface-hover)]'}`}
                        >
                          {pr.name} ({pr.url})
                        </button>
                        <button
                          type="button"
                          aria-label={t('移除服务器', 'Remove server')}
                          onClick={() => setProfiles(removeServerProfile(pr.id))}
                          className="p-1 text-[var(--text-subtle)] hover:text-red-500 cursor-pointer"
                        >
                          <Trash2 className="w-3 h-3" />
                        </button>
                      </div>
                    ))}
                    <div className="space-y-1.5 pt-1">
                      <div className="flex gap-1.5">
                        <Input className="h-7 flex-1 text-[11px]" placeholder={t('名称', 'Name')} value={srvName} onChange={(e) => setSrvName(e.target.value)} />
                        <Input className="mono h-7 flex-[2] text-[11px]" placeholder="https://panel.example.com" value={srvUrl} onChange={(e) => setSrvUrl(e.target.value)} />
                      </div>
                      <div className="flex gap-1.5">
                        <Input className="mono h-7 flex-1 text-[11px]" placeholder={t('安全入口码（可选，如 panel）', 'Entrance code (optional)')} value={srvEnt} onChange={(e) => setSrvEnt(e.target.value)} />
                        <Button
                          size="sm"
                          variant="outline"
                          onPress={() => {
                            if (!srvUrl.trim()) return
                            setProfiles(addServerProfile(srvName, srvUrl, srvEnt))
                            setSrvName('')
                            setSrvUrl('')
                            setSrvEnt('')
                          }}
                        >
                          {t('添加', 'Add')}
                        </Button>
                      </div>
                    </div>
                  </div>
                )}
              </div>
            </form>
          ) : (
            <form onSubmit={handleVerify2FA} className="space-y-4">
              <div className="flex items-center gap-2 text-[12px] text-[var(--text-muted)]">
                <ShieldCheck className="w-4 h-4 text-[var(--text)]" />
                <span>{t('输入 6 位动态验证码或备用恢复码', 'Enter 6-digit TOTP code or recovery code')}</span>
              </div>
              <Input
                className="mono h-10 w-full text-center text-[15px] tracking-[0.2em]"
                placeholder="000000 / XXXX-XXXX"
                maxLength={16}
                value={totpCode}
                onChange={(e) => setTotpCode(e.target.value)}
                autoFocus
                required
              />
              {error && (
                <div className="p-2.5 rounded-lg border text-[11px] mono break-words" style={{ background: 'var(--danger-bg)', borderColor: 'var(--danger-border)', color: 'var(--danger-text)' }}>
                  {error}
                </div>
              )}
              <div className="flex gap-2">
                <Button
                  type="button"
                  variant="outline"
                  className="flex-1 h-9"
                  onPress={() => {
                    setMfaTicket('')
                    setTotpCode('')
                    setError('')
                  }}
                >
                  {t('返回', 'Back')}
                </Button>
                <Button type="submit" variant="primary" className="flex-1 h-9" isDisabled={loading}>
                  {loading ? t('验证中...', 'Verifying...') : t('验证 2FA', 'Verify 2FA')}
                </Button>
              </div>
            </form>
          )}
        </Card.Content>
      </Card>
    </div>
  )
}
