import React, { useEffect, useRef, useState } from 'react'
import { Button, Chip, Spinner } from '@heroui/react'
import {
  Activity,
  AlertTriangle,
  Box,
  ChevronDown,
  ChevronLeft,
  Globe,
  LayoutDashboard,
  MoreHorizontal,
  Sparkles,
  X,
} from 'lucide-react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { isMobileAppLockEnabled } from '../../lib/serverProfiles'
import { isPasskeySupported, loginWithPasskey } from '../../lib/webauthn'
import { CountryFlag } from '../CountryFlag'
import { NavKey, NodeSummary } from '../Shell'
import { HeroProgress } from '../UiPrimitives'
import { MobileAppsScreen } from './MobileAppsScreen'
import { MobileMoreScreen } from './MobileMoreScreen'
import { MobileOpsScreen } from './MobileOpsScreen'
import { MobileOverviewScreen } from './MobileOverviewScreen'
import { MobileSheet } from './MobileSheet'
import { MobileWebsitesScreen } from './MobileWebsitesScreen'

type MobileTab = 'overview' | 'apps' | 'websites' | 'ops' | 'more'

export function MobileAppShell({
  activeNav,
  onSelectNav,
  skin,
  onToggleSkin,
  username,
  isViewer,
  nodes,
  currentNode,
  onSwitchNode,
  runningTasksCount,
  totalTasksCount,
  outdatedCount,
  masterVer,
  version,
  hasUpdate,
  latestVersion,
  showUpdateBanner = false,
  updatingPanel = false,
  updateProgress = 0,
  updateStage = '',
  onDismissUpdate,
  onGoUpdate,
  onOpenAI,
  onOpenTasks,
  onAskAI,
  onLogout,
  toast,
  children,
}: {
  activeNav: NavKey
  onSelectNav: (nav: NavKey) => void
  skin: 'white' | 'black'
  onToggleSkin: (s: 'white' | 'black') => void
  username: string
  isViewer: boolean
  nodes: NodeSummary[]
  currentNode: string
  onSwitchNode: (id: string) => void
  runningTasksCount: number
  totalTasksCount: number
  outdatedCount: number
  masterVer: string
  version: string
  hasUpdate: boolean
  latestVersion?: string
  showUpdateBanner?: boolean
  updatingPanel?: boolean
  updateProgress?: number
  updateStage?: string
  onDismissUpdate?: () => void
  onGoUpdate?: () => void
  onOpenAI: () => void
  onOpenTasks: () => void
  onAskAI?: (prompt: string) => void
  onLogout: () => void
  toast: (m: string, err?: boolean) => void
  children: React.ReactNode
}) {
  const { t } = useI18n()
  const [nodeSheetOpen, setNodeSheetOpen] = useState(false)
  const [inSubPage, setInSubPage] = useState(false)
  const [bannerDismissed, setBannerDismissed] = useState(false)
  const [upgrading, setUpgrading] = useState(false)
  const [locked, setLocked] = useState(() => isMobileAppLockEnabled() && isPasskeySupported())
  const [pullDist, setPullDist] = useState(0)
  const [refreshTick, setRefreshTick] = useState(0)
  const touchStartYRef = useRef<number | null>(null)
  const mainRef = useRef<HTMLElement | null>(null)
  const [mobileTab, setMobileTab] = useState<MobileTab>(() => {
    if (activeNav === 'containers') return 'apps'
    if (activeNav === 'websites') return 'websites'
    if (activeNav === 'monitors' || activeNav === 'nodes' || activeNav === 'ssh') return 'ops'
    if (activeNav === 'dashboard') return 'overview'
    return 'more'
  })
  const subPageNavRef = useRef<NavKey | null>(null)

  useEffect(() => {
    if (subPageNavRef.current === activeNav) {
      subPageNavRef.current = null
      setInSubPage(true)
      return
    }
    subPageNavRef.current = null
    if (activeNav === 'dashboard') {
      setMobileTab('overview')
      setInSubPage(false)
    } else if (activeNav === 'containers') {
      setMobileTab('apps')
      setInSubPage(false)
    } else if (activeNav === 'websites') {
      setMobileTab('websites')
      setInSubPage(false)
    } else if (activeNav === 'monitors' || activeNav === 'nodes' || activeNav === 'ssh') {
      setMobileTab('ops')
      setInSubPage(false)
    } else {
      setMobileTab('more')
      setInSubPage(true)
    }
  }, [activeNav])

  const activeNodeObj = nodes.find((n) => n.id === currentNode) || nodes[0]
  const offlineCount = nodes.filter((n) => !n.is_local && n.status !== 'online').length

  const switchTab = (next: MobileTab) => {
    subPageNavRef.current = null
    setInSubPage(false)
    setMobileTab(next)
    if (next === 'overview') onSelectNav('dashboard')
    else if (next === 'apps') onSelectNav('containers')
    else if (next === 'websites') onSelectNav('websites')
    else if (next === 'ops') onSelectNav('monitors')
  }

  const openSubPage = (nav: NavKey) => {
    subPageNavRef.current = nav
    setInSubPage(true)
    onSelectNav(nav)
  }

  const tabItems: { key: MobileTab; label: string; icon: React.ComponentType<{ className?: string }> }[] = [
    { key: 'overview', label: t('总览', 'Home'), icon: LayoutDashboard },
    { key: 'apps', label: t('应用', 'Apps'), icon: Box },
    { key: 'websites', label: t('网站', 'Sites'), icon: Globe },
    { key: 'ops', label: t('监控', 'Ops'), icon: Activity },
    { key: 'more', label: t('更多', 'More'), icon: MoreHorizontal },
  ]

  return (
    <div className="h-dvh flex flex-col bg-[var(--bg)] text-[var(--text)] overflow-hidden">
      {locked && (
        <div className="fixed inset-0 z-50 bg-[var(--bg)] flex flex-col items-center justify-center p-6 gap-4 text-center">
          <div className="text-[18px] font-semibold">{t('Panel 已锁定', 'Panel Locked')}</div>
          <div className="text-[12.5px] text-[var(--text-muted)]">{t('请使用 Face ID / Touch ID / Passkey 解锁继续操作', 'Authenticate with Passkey to unlock')}</div>
          <div className="flex items-center gap-2">
            <Button
              variant="primary"
              onPress={async () => {
                try {
                  await loginWithPasskey(username)
                  setLocked(false)
                } catch (err) {
                  toast(err instanceof Error ? err.message : String(err), true)
                }
              }}
            >
              {t('Passkey 解锁', 'Unlock with Passkey')}
            </Button>
            <Button variant="outline" onPress={onLogout}>
              {t('退出登录', 'Sign Out')}
            </Button>
          </div>
        </div>
      )}
      {/* iOS Top Navigation Bar */}
      <header className="relative z-30 shrink-0 pt-safe bg-[var(--bg-elevated)] border-b border-[var(--border)]">
        <div className="h-14 px-3.5 flex items-center justify-between gap-2">
          {inSubPage ? (
            <button
              type="button"
              onClick={() => setInSubPage(false)}
              className="h-10 px-2.5 -ml-1 rounded-xl flex items-center gap-1 text-[15px] font-medium active:bg-[var(--surface-hover)] cursor-pointer"
            >
              <ChevronLeft className="w-5 h-5" />
              <span>{t('返回', 'Back')}</span>
            </button>
          ) : (
            <button
              type="button"
              onClick={() => setNodeSheetOpen(true)}
              aria-label={t('切换管理节点', 'Switch node')}
              className="h-10 px-3 rounded-full bg-[var(--surface-2)] border border-[var(--border)] flex items-center gap-2 min-w-0 max-w-[215px] active:scale-[0.98] transition-transform cursor-pointer"
            >
              <span
                className={`w-2 h-2 rounded-full shrink-0 ${
                  activeNodeObj?.is_local || activeNodeObj?.status === 'online' ? 'bg-emerald-500' : 'bg-red-500'
                }`}
              />
              {activeNodeObj?.country_code && <CountryFlag code={activeNodeObj.country_code} />}
              <span className="text-[14px] font-semibold truncate">{activeNodeObj?.name || currentNode}</span>
              {offlineCount > 0 && <span className="w-2 h-2 rounded-full bg-amber-500 shrink-0" />}
              <ChevronDown className="w-3.5 h-3.5 text-[var(--text-subtle)] shrink-0" />
            </button>
          )}

          <div className="flex items-center gap-2 shrink-0">
            {!isViewer && (
              <Button
                size="sm"
                variant="outline"
                onPress={onOpenAI}
                aria-label="AI"
                className="h-10 px-3 rounded-full gap-1.5"
              >
                <Sparkles className="w-4 h-4" />
                <span className="text-[13px]">AI</span>
              </Button>
            )}
            <Button
              size="sm"
              variant="outline"
              onPress={onOpenTasks}
              aria-label={t('任务', 'Tasks')}
              className="h-10 px-3 rounded-full mono gap-1.5"
            >
              {runningTasksCount > 0 ? (
                <Spinner size="sm" color="current" />
              ) : (
                <span className="w-1.5 h-1.5 rounded-full bg-[var(--text-subtle)]" />
              )}
              <span className="text-[12.5px]">{runningTasksCount || totalTasksCount}</span>
            </Button>
          </div>
        </div>
      </header>

      {/* Mobile Panel Update Banner */}
      {!isViewer && (showUpdateBanner || updatingPanel) && (
        updatingPanel ? (
          <div className="shrink-0 px-3.5 py-2 bg-[var(--surface-2)] border-b border-[var(--border-strong)] space-y-1.5 text-[12px]">
            <div className="flex items-center justify-between gap-2">
              <span className="inline-flex items-center gap-1.5 min-w-0 truncate">
                <span className="inline-block w-2 h-2 rounded-full bg-[var(--text)] animate-pulse shrink-0" />
                <span className="truncate">{updateStage || t('正在升级...', 'Updating...')}</span>
              </span>
              <span className="mono text-[11px] text-[var(--text-muted)] shrink-0">{Math.round(updateProgress)}%</span>
            </div>
            <HeroProgress value={updateProgress} ariaLabel={t('系统升级进度', 'Panel upgrade progress')} />
          </div>
        ) : latestVersion ? (
          <div className="shrink-0 px-3.5 py-2 bg-[var(--surface-2)] border-b border-[var(--border-strong)] flex items-center justify-between gap-2 text-[12px]">
            <span className="inline-flex items-center gap-1.5 text-[var(--text)] min-w-0 truncate">
              <Sparkles className="w-3.5 h-3.5 shrink-0 text-emerald-500" />
              <span className="truncate">{t('发现新版本 {v}', 'Update available: {v}', { v: latestVersion })}</span>
            </span>
            <div className="flex items-center gap-1.5 shrink-0">
              <Button
                size="sm"
                variant="primary"
                className="h-8 px-2.5 rounded-lg text-[11.5px]"
                onPress={() => onGoUpdate?.()}
              >
                {t('立即升级', 'Upgrade')}
              </Button>
              {onDismissUpdate && (
                <button
                  type="button"
                  onClick={onDismissUpdate}
                  aria-label={t('忽略提示', 'Dismiss')}
                  className="w-8 h-8 rounded-lg flex items-center justify-center text-[var(--text-subtle)] cursor-pointer"
                >
                  <X className="w-3.5 h-3.5" />
                </button>
              )}
            </div>
          </div>
        ) : null
      )}

      {/* Outdated Agents Banner */}
      {!isViewer && !bannerDismissed && outdatedCount > 0 && (
        <div className="shrink-0 px-3.5 py-2 bg-amber-500/10 border-b border-amber-500/25 flex items-center justify-between gap-2 text-[12px]">
          <span className="inline-flex items-center gap-1.5 text-amber-700 dark:text-amber-300 min-w-0 truncate">
            <AlertTriangle className="w-3.5 h-3.5 shrink-0" />
            <span className="truncate">{t('{n} 台节点待同步升级', '{n} node(s) outdated', { n: outdatedCount })}</span>
          </span>
          <div className="flex items-center gap-1.5 shrink-0">
            <Button
              size="sm"
              variant="primary"
              isDisabled={upgrading}
              className="h-8 px-2.5 rounded-lg text-[11.5px]"
              onPress={async () => {
                setUpgrading(true)
                try {
                  await api('/api/v1/nodes/upgrade-all', {
                    method: 'POST',
                    nodeId: 'local',
                    confirm: true,
                    body: JSON.stringify({ only_outdated: true }),
                  })
                  toast(t('已发起落后节点升级 ({v})', 'Upgrading nodes to {v}', { v: masterVer }))
                  setBannerDismissed(true)
                } finally {
                  setUpgrading(false)
                }
              }}
            >
              {t('同步升级', 'Sync')}
            </Button>
            <button
              type="button"
              onClick={() => setBannerDismissed(true)}
              aria-label={t('忽略提示', 'Dismiss')}
              className="w-8 h-8 rounded-lg flex items-center justify-center text-[var(--text-subtle)] cursor-pointer"
            >
              <X className="w-3.5 h-3.5" />
            </button>
          </div>
        </div>
      )}

      {/* Main Content */}
      <main
        ref={mainRef}
        onTouchStart={(e) => {
          if ((mainRef.current?.scrollTop ?? 0) <= 0) {
            touchStartYRef.current = e.touches[0]?.clientY ?? null
          } else {
            touchStartYRef.current = null
          }
        }}
        onTouchMove={(e) => {
          if (touchStartYRef.current === null) return
          const dy = (e.touches[0]?.clientY ?? 0) - touchStartYRef.current
          if (dy > 0 && (mainRef.current?.scrollTop ?? 0) <= 0) {
            setPullDist(Math.min(72, dy * 0.55))
          } else {
            setPullDist(0)
          }
        }}
        onTouchEnd={() => {
          if (pullDist >= 48) {
            setRefreshTick((n) => n + 1)
            window.dispatchEvent(new CustomEvent('panel:mobile-refresh'))
            toast(t('已刷新当前视图', 'View refreshed'))
          }
          setPullDist(0)
          touchStartYRef.current = null
        }}
        className={`flex-1 min-h-0 px-3.5 pt-3.5 ${inSubPage ? 'overflow-y-auto' : mobileTab === 'ops' ? 'overflow-hidden flex flex-col' : 'overflow-y-auto'}`}
      >
        {pullDist > 12 && (
          <div className="flex items-center justify-center gap-1.5 text-[11px] text-[var(--text-subtle)] pb-2">
            <Spinner size="sm" color="current" />
            <span>{pullDist >= 48 ? t('松开刷新', 'Release to refresh') : t('下拉刷新', 'Pull to refresh')}</span>
          </div>
        )}
        <div key={refreshTick} className={inSubPage || mobileTab !== 'ops' ? 'min-h-full' : 'flex-1 min-h-0 flex flex-col'}>
        {inSubPage ? (
          <div className="min-h-full">{children}</div>
        ) : mobileTab === 'overview' ? (
          <MobileOverviewScreen
            activeNodeId={currentNode}
            publicIP={activeNodeObj?.public_ip || ''}
            onOpenApps={() => switchTab('apps')}
            onOpenWebsites={() => switchTab('websites')}
          />
        ) : mobileTab === 'apps' ? (
          <MobileAppsScreen activeNodeId={currentNode} isViewer={isViewer} toast={toast} />
        ) : mobileTab === 'websites' ? (
          <MobileWebsitesScreen activeNodeId={currentNode} isViewer={isViewer} onAskAI={onAskAI} toast={toast} />
        ) : mobileTab === 'ops' ? (
          <MobileOpsScreen
            nodes={nodes}
            currentNode={currentNode}
            onSelectNode={(id) => {
              onSwitchNode(id)
              toast(t('已切换节点', 'Node switched'))
            }}
            isViewer={isViewer}
            skin={skin}
            onAskAI={onAskAI}
            toast={toast}
          />
        ) : (
          <MobileMoreScreen
            username={username}
            isViewer={isViewer}
            skin={skin}
            onToggleSkin={onToggleSkin}
            version={version}
            hasUpdate={hasUpdate}
            onOpenSubNav={openSubPage}
            onLogout={onLogout}
            toast={toast}
          />
        )}
        </div>
      </main>

      {/* Native iOS 5-Tab Bar */}
      <nav className="relative z-30 shrink-0 bg-[var(--bg-elevated)] border-t border-[var(--border)] grid grid-cols-5 pt-1.5 pb-safe">
        {tabItems.map((it) => {
          const Icon = it.icon
          const active = !inSubPage ? mobileTab === it.key : it.key === 'more'
          return (
            <button
              key={it.key}
              type="button"
              onClick={() => switchTab(it.key)}
              className={`min-h-[48px] flex flex-col items-center justify-center gap-0.5 cursor-pointer transition-colors ${
                active ? 'text-[var(--text)] font-semibold' : 'text-[var(--text-subtle)]'
              }`}
            >
              <Icon className="w-[21px] h-[21px]" />
              <span className="text-[10.5px] leading-none">{it.label}</span>
            </button>
          )
        })}
      </nav>

      {/* iOS Bottom Sheet Node Switcher */}
      <MobileSheet
        open={nodeSheetOpen}
        title={t('选择服务器节点', 'Select Node')}
        subtitle={`${nodes.length} ${t('台节点', 'nodes')}${offlineCount > 0 ? ` · ${offlineCount} ${t('离线', 'offline')}` : ''}`}
        onClose={() => setNodeSheetOpen(false)}
      >
        <div className="space-y-2 pb-2">
          {nodes.map((n) => {
            const online = n.is_local || n.status === 'online'
            const selected = n.id === currentNode
            return (
              <button
                key={n.id}
                type="button"
                onClick={() => {
                  onSwitchNode(n.id)
                  setNodeSheetOpen(false)
                }}
                className={`w-full min-h-[60px] px-4 py-3 rounded-2xl border text-left flex items-center justify-between gap-3 cursor-pointer transition-colors ${
                  selected
                    ? 'bg-[var(--surface-2)] border-[var(--border-strong)]'
                    : 'bg-[var(--bg-elevated)] border-[var(--border)] active:bg-[var(--surface-hover)]'
                }`}
              >
                <div className="flex items-center gap-3 min-w-0">
                  <span className={`w-2.5 h-2.5 rounded-full shrink-0 ${online ? 'bg-emerald-500' : 'bg-red-500'}`} />
                  {n.country_code && <CountryFlag code={n.country_code} />}
                  <div className="min-w-0">
                    <div className="text-[15px] font-semibold truncate">{n.name}</div>
                    <div className="text-[12px] mono text-[var(--text-subtle)] mt-0.5">
                      {online ? `CPU ${(n.cpu_pct ?? 0).toFixed(0)}% · RAM ${(n.mem_pct ?? 0).toFixed(0)}%` : t('离线', 'offline')}
                      {(n.traffic_used_pct ?? 0) > 0 ? ` · ${t('流量', 'TRF')} ${(n.traffic_used_pct ?? 0).toFixed(0)}%` : ''}
                    </div>
                  </div>
                </div>
                {typeof n.days_to_expire === 'number' && n.days_to_expire <= 7 && (
                  <Chip size="sm" variant="soft" color={n.days_to_expire < 0 ? 'danger' : 'warning'} className="h-5 text-[10.5px] shrink-0">
                    {n.days_to_expire < 0 ? t('已过期', 'Exp') : `${n.days_to_expire}d`}
                  </Chip>
                )}
              </button>
            )
          })}
        </div>
      </MobileSheet>
    </div>
  )
}
