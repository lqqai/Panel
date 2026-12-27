import { Suspense, lazy, useEffect, useRef, useState } from 'react'
import { AccentPreset, applyAccentTheme, loadAccentTheme, loadCustomAccentHex, saveAccentTheme } from './lib/accentTheme'
import { api, clearApiCache, sanitizeErrorMessage } from './lib/api'
import { translateDynamic, useI18n } from './lib/i18n'
import { AuthGate } from './components/AuthGate'
import { ErrorBoundary } from './components/ErrorBoundary'
import { AppBootSplash, PageLoadingSkeleton } from './components/UiPrimitives'
import { normalizeRoute } from './lib/nav'
import { PermProvider } from './lib/perm'
import { PluginsProvider } from './lib/plugins'
import { UiModeProvider } from './lib/uiMode'
import { NAV_ITEMS, NavKey, Shell } from './components/Shell'

function retryImport<T>(importer: () => Promise<T>): Promise<T> {
  return importer().catch(
    () =>
      new Promise<T>((resolve, reject) => {
        window.setTimeout(() => {
          importer().then(resolve).catch(reject)
        }, 300)
      }),
  )
}

const DashboardView = lazy(() => retryImport(() => import('./views/DashboardView').then((m) => ({ default: m.DashboardView }))))
const NodesView = lazy(() => retryImport(() => import('./views/NodesView').then((m) => ({ default: m.NodesView }))))
const ContainersView = lazy(() => retryImport(() => import('./views/ContainersView').then((m) => ({ default: m.ContainersView }))))
const WebsitesView = lazy(() => retryImport(() => import('./views/WebsitesView').then((m) => ({ default: m.WebsitesView }))))
const DatabasesView = lazy(() => retryImport(() => import('./views/DatabasesView').then((m) => ({ default: m.DatabasesView }))))
const FilesView = lazy(() => retryImport(() => import('./views/FilesView').then((m) => ({ default: m.FilesView }))))
const NetworkView = lazy(() => retryImport(() => import('./views/NetworkView').then((m) => ({ default: m.NetworkView }))))
const SshView = lazy(() => retryImport(() => import('./views/SshView').then((m) => ({ default: m.SshView }))))
const HostHubView = lazy(() => retryImport(() => import('./views/HostHubView').then((m) => ({ default: m.HostHubView }))))
const OpsHubView = lazy(() => retryImport(() => import('./views/OpsHubView').then((m) => ({ default: m.OpsHubView }))))
const SettingsView = lazy(() => retryImport(() => import('./views/SettingsView').then((m) => ({ default: m.SettingsView }))))

const VIEW_PRELOADERS: Record<NavKey, () => Promise<unknown>> = {
  dashboard: () => import('./views/DashboardView'),
  nodes: () => import('./views/NodesView'),
  containers: () => import('./views/ContainersView'),
  websites: () => import('./views/WebsitesView'),
  databases: () => import('./views/DatabasesView'),
  files: () => import('./views/FilesView'),
  network: () => import('./views/NetworkView'),
  ssh: () => import('./views/SshView'),
  hostsys: () => import('./views/HostHubView'),
  monitors: () => import('./views/OpsHubView'),
  settings: () => import('./views/SettingsView'),
}

const preloadedNavs = new Set<NavKey>()

function preloadNavView(nav: NavKey) {
  if (preloadedNavs.has(nav)) return
  preloadedNavs.add(nav)
  VIEW_PRELOADERS[nav]().catch(() => {
    preloadedNavs.delete(nav)
  })
}

function skeletonVariantForNav(nav: NavKey): 'table' | 'dashboard' | 'terminal' | 'split' {
  if (nav === 'dashboard') return 'dashboard'
  if (nav === 'files') return 'split'
  if (nav === 'ssh') return 'terminal'
  return 'table'
}

interface MeData {
  user_id: string
  username: string
  role?: string
  is_admin?: boolean
  permissions?: Record<string, string[]>
  node_grants?: string[]
  container_grants?: Record<string, string[]>
  totp_enabled: boolean
  settings: Record<string, string>
}

const VALID_NAVS = new Set<string>(NAV_ITEMS.map((i) => i.key))

function parseNavFromHash(): NavKey {
  if (typeof window === 'undefined') return 'dashboard'
  const raw = window.location.hash.replace(/^#\/?/, '')
  const [navPart, qsPart = ''] = raw.split('?')
  const cleanNav = navPart.trim()
  const rawTab = new URLSearchParams(qsPart).get('tab') || undefined
  const norm = normalizeRoute(cleanNav, rawTab)
  if (norm.navKey !== cleanNav || (rawTab && norm.tab !== rawTab)) {
    const params = new URLSearchParams(qsPart)
    if (norm.tab) params.set('tab', norm.tab)
    else params.delete('tab')
    if (norm.subTab) params.set('sub', norm.subTab)
    const qs = params.toString()
    const nextHash = qs ? `#/${norm.navKey}?${qs}` : `#/${norm.navKey}`
    if (window.location.hash !== nextHash) {
      window.history.replaceState(null, '', nextHash)
    }
  }
  if (VALID_NAVS.has(norm.navKey)) return norm.navKey as NavKey
  return 'dashboard'
}

export default function App() {
  const { lang, t } = useI18n()
  const langRef = useRef(lang)
  langRef.current = lang
  const [skin, setSkin] = useState<'white' | 'black'>(() => (localStorage.getItem('panel-skin') === 'black' ? 'black' : 'white'))
  const [accent, setAccent] = useState<AccentPreset>(() => loadAccentTheme())
  const [customAccent, setCustomAccent] = useState<string>(() => loadCustomAccentHex())
  const [authed, setAuthed] = useState<boolean | null>(null)
  const authedRef = useRef<boolean | null>(authed)
  authedRef.current = authed
  const lastToastRef = useRef<{ msg: string; at: number }>({ msg: '', at: 0 })
  const [me, setMe] = useState<MeData | null>(null)
  const [activeNav, setActiveNav] = useState<NavKey>(() => parseNavFromHash())
  const [toasts, setToasts] = useState<{ id: number; msg: string; isErr?: boolean }[]>([])
  const [aiPrompt, setAiPrompt] = useState<string>('')

  const navigate = (nav: NavKey) => {
    setActiveNav(nav)
    if (typeof window !== 'undefined') {
      const nextHash = `#/${nav}`
      if (window.location.hash !== nextHash) {
        window.history.pushState(null, '', nextHash)
      }
    }
  }

  useEffect(() => {
    const onHash = () => setActiveNav(parseNavFromHash())
    window.addEventListener('hashchange', onHash)
    window.addEventListener('popstate', onHash)
    return () => {
      window.removeEventListener('hashchange', onHash)
      window.removeEventListener('popstate', onHash)
    }
  }, [])

  useEffect(() => {
    if (me?.role === 'viewer' && (activeNav === 'ssh' || activeNav === 'files')) {
      navigate('dashboard')
    }
  }, [me?.role, activeNav])

  useEffect(() => {
    const html = document.documentElement
    html.setAttribute('data-skin', skin)
    html.setAttribute('data-theme', skin === 'black' ? 'dark' : 'light')
    html.classList.toggle('dark', skin === 'black')
    localStorage.setItem('panel-skin', skin)
  }, [skin])

  useEffect(() => {
    saveAccentTheme(accent, customAccent)
    applyAccentTheme(accent, customAccent)
  }, [accent, customAccent])

  const toast = (msg: string, isErr = false) => {
    const clean = isErr ? sanitizeErrorMessage(msg) : msg
    if (
      isErr &&
      authedRef.current === false &&
      (clean.includes('authentication required') || clean.includes('登录状态已过期') || clean.includes('Session expired'))
    ) {
      return
    }
    const translated = translateDynamic(langRef.current, clean)
    const now = Date.now()
    if (lastToastRef.current.msg === translated && now - lastToastRef.current.at < 1500) {
      return
    }
    lastToastRef.current = { msg: translated, at: now }
    const id = now + Math.random()
    setToasts((prev) => [...prev.slice(-3), { id, msg: translated, isErr }])
    setTimeout(() => {
      setToasts((prev) => prev.filter((t) => t.id !== id))
    }, 3400)
  }

  const checkSession = async () => {
    try {
      const d = await api<MeData>('/api/v1/auth/me', { nodeId: 'local', silentError: true })
      setMe(d)
      setAuthed(true)
    } catch {
      setAuthed(false)
    }
  }

  useEffect(() => {
    checkSession()
    const onUnauth = () => {
      const wasAuthed = authedRef.current === true
      authedRef.current = false
      clearApiCache()
      setAuthed(false)
      setMe(null)
      if (wasAuthed) {
        const msg = translateDynamic(langRef.current, '登录状态已过期，请重新登录')
        const now = Date.now()
        lastToastRef.current = { msg, at: now }
        const id = now + Math.random()
        setToasts([{ id, msg, isErr: true }])
        setTimeout(() => {
          setToasts((prev) => prev.filter((t) => t.id !== id))
        }, 3400)
      }
    }
    const onApiErr = (ev: Event) => {
      const msg = (ev as CustomEvent<string>).detail || t('请求失败', 'Request failed')
      toast(msg, true)
    }
    window.addEventListener('panel:unauthorized', onUnauth)
    window.addEventListener('panel:api-error', onApiErr)
    return () => {
      window.removeEventListener('panel:unauthorized', onUnauth)
      window.removeEventListener('panel:api-error', onApiErr)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const handleLogout = async () => {
    try {
      await api('/api/v1/auth/logout', { method: 'POST' })
    } finally {
      clearApiCache()
      setAuthed(false)
      setMe(null)
    }
  }

  const userRole: 'admin' | 'viewer' = me?.role === 'admin' ? 'admin' : 'viewer'

  return (
    <UiModeProvider>
    <PermProvider
      role={me?.role || userRole}
      isAdmin={me?.is_admin ?? me?.role === 'admin'}
      permissions={me?.permissions}
      nodeGrants={me?.node_grants}
      containerGrants={me?.container_grants}
    >
      <PluginsProvider enabled={authed === true}>
      {authed === null ? (
        <AppBootSplash />
      ) : !authed ? (
        <AuthGate onAuthenticated={checkSession} />
      ) : (
        <Shell
          activeNav={activeNav}
          onSelectNav={navigate}
          onPrefetchNav={preloadNavView}
          skin={skin}
          onToggleSkin={setSkin}
          username={me?.username || 'admin'}
          role={userRole}
          onLogout={handleLogout}
          notifyToast={toast}
          aiExternalPrompt={aiPrompt}
          onClearAiPrompt={() => setAiPrompt('')}
          onTriggerAI={setAiPrompt}
        >
          <ErrorBoundary key={activeNav}>
            <Suspense fallback={<PageLoadingSkeleton variant={skeletonVariantForNav(activeNav)} />}>
              {activeNav === 'dashboard' && (
                <DashboardView
                  skin={skin}
                  role={userRole}
                  onNavigate={navigate}
                />
              )}
              {activeNav === 'nodes' && <NodesView toast={toast} role={userRole} onOpenTerminal={() => navigate('ssh')} />}
              {activeNav === 'containers' && (
                <ContainersView
                  toast={toast}
                  skin={skin}
                  role={userRole}
                  onAskAI={userRole === 'viewer' ? undefined : setAiPrompt}
                />
              )}
              {activeNav === 'websites' && (
                <WebsitesView
                  toast={toast}
                  role={userRole}
                  onAskAI={userRole === 'viewer' ? undefined : setAiPrompt}
                />
              )}
              {activeNav === 'databases' && <DatabasesView toast={toast} role={userRole} />}
              {activeNav === 'files' && <FilesView toast={toast} skin={skin} />}
              {activeNav === 'network' && <NetworkView toast={toast} role={userRole} />}
              {activeNav === 'ssh' && <SshView toast={toast} skin={skin} onAskAI={setAiPrompt} />}
              {activeNav === 'hostsys' && <HostHubView toast={toast} role={userRole} />}
              {activeNav === 'monitors' && (
                <OpsHubView
                  toast={toast}
                  role={userRole}
                  onAskAI={userRole === 'viewer' ? undefined : setAiPrompt}
                />
              )}
              {activeNav === 'settings' && (
                <SettingsView
                  toast={toast}
                  totpEnabled={!!me?.totp_enabled}
                  role={userRole}
                  username={me?.username || 'admin'}
                  skin={skin}
                  onToggleSkin={setSkin}
                  accent={accent}
                  customAccent={customAccent}
                  onChangeAccent={(next, hex) => {
                    setAccent(next)
                    if (hex) setCustomAccent(hex)
                  }}
                  onReloadMe={checkSession}
                />
              )}
            </Suspense>
          </ErrorBoundary>
        </Shell>
      )}

      </PluginsProvider>
      {/* HeroUI Monochrome Toast Stack */}
      <div className="fixed bottom-4 right-4 z-[80] flex flex-col items-end gap-2 max-w-[min(92vw,420px)] pointer-events-none">
        {toasts.map((t) => (
          <div
            key={t.id}
            className="pointer-events-auto max-w-full px-3.5 py-2.5 rounded-xl border text-[12px] mono shadow-lg backdrop-blur-md break-words whitespace-pre-wrap line-clamp-4 overflow-hidden"
            style={{
              background: t.isErr ? 'var(--danger-bg)' : 'var(--accent-bg)',
              color: t.isErr ? 'var(--danger-text)' : 'var(--accent-fg)',
              borderColor: t.isErr ? 'var(--danger-border)' : 'var(--border-strong)',
            }}
          >
            {t.msg}
          </div>
        ))}
      </div>
    </PermProvider>
    </UiModeProvider>
  )
}
