import { Button, Card, Chip, Skeleton } from '@heroui/react'
import {
  ArrowDown,
  ArrowUp,
  Cpu,
  ExternalLink,
  Globe,
  HardDrive,
  Link2,
  Lock,
  MemoryStick,
  Network,
  Unlock,
} from 'lucide-react'
import { fmtBps, fmtBytes } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { navigateTo } from '../../lib/nav'
import {
  buildAppAccessURL,
  extractProxyPortLabel,
  guessAppSlug,
  parsePrimaryHostPort,
} from '../../lib/simpleHelpers'
import { AppIcon } from '../containers/AppIcon'
import { HeroProgress } from '../UiPrimitives'
import { NavKey } from '../Shell'

export interface SimpleSiteItem {
  id: string
  name: string
  domains: string[]
  site_type: string
  proxy_target?: string
  https_enabled: boolean
  enabled: boolean
}

export interface SimpleContainerItem {
  id: string
  name: string
  image: string
  state: string
  status: string
  ports: string
}

export interface SimpleTrafficSum {
  counted_bytes: number
  limit_bytes: number
  used_pct: number
  rx_bytes: number
  tx_bytes: number
  config?: { enabled: boolean; reset_day: number }
}

export function SimpleDashboard({
  cpuPct,
  cpuCores = 0,
  load1 = 0,
  memPct,
  memUsed,
  memTotal,
  diskPct,
  diskUsed,
  diskTotal,
  netRxBps = 0,
  netTxBps = 0,
  trafficSum,
  publicIP,
  sites,
  containers,
  servicesLoading = false,
  isViewer,
  onNavigate,
}: {
  cpuPct: number
  cpuCores?: number
  load1?: number
  memPct: number
  memUsed: number
  memTotal: number
  diskPct: number
  diskUsed: number
  diskTotal: number
  netRxBps?: number
  netTxBps?: number
  trafficSum?: SimpleTrafficSum | null
  publicIP: string
  sites: SimpleSiteItem[]
  containers: SimpleContainerItem[]
  summary: {
    containersRunning: number
    containersTotal: number
    sites: number
    fwOn: boolean
    crons: number
  }
  servicesLoading?: boolean
  metaLoaded?: boolean
  isViewer: boolean
  onNavigate: (nav: NavKey) => void
}) {
  const { t } = useI18n()

  const diskFree = Math.max(0, diskTotal - diskUsed)
  const memFree = Math.max(0, memTotal - memUsed)

  const cpuWarn = cpuPct >= 85
  const cpuFeel = cpuPct < 50 ? t('轻松', 'Easy') : cpuPct < 80 ? t('正常', 'OK') : t('偏忙', 'High')
  const runningApps = containers.filter((c) => c.state === 'running')
  const showSkeleton = servicesLoading && sites.length === 0 && runningApps.length === 0

  const quotaEnabled = (trafficSum?.limit_bytes || 0) > 0
  const trafficUsed = quotaEnabled
    ? trafficSum?.counted_bytes || 0
    : (trafficSum?.rx_bytes || 0) + (trafficSum?.tx_bytes || 0)

  return (
    <div className="flex-1 min-h-0 overflow-y-auto space-y-5 pr-0.5 pb-4">
      {/* 4 Live Monitoring Cards: CPU / Memory / Disk / Network */}
      <section className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3.5">
        {/* CPU */}
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 sm:p-5 space-y-2.5 shadow-xs">
          <div className="flex items-center justify-between gap-2 text-[12.5px] text-[var(--text-muted)]">
            <span className="flex items-center gap-2 font-medium">
              <span className="w-8 h-8 rounded-xl bg-blue-500/10 border border-blue-500/20 flex items-center justify-center text-blue-600 dark:text-blue-400">
                <Cpu className="w-4 h-4" />
              </span>
              CPU
            </span>
            <span className="flex items-center gap-1.5">
              {cpuCores > 0 && <span className="mono text-[11.5px]">{t('{n} 核', '{n}c', { n: cpuCores })}</span>}
              <Chip size="sm" variant="soft" color={cpuWarn ? 'warning' : 'default'} className="text-[11px] h-5 px-1.5">
                {cpuFeel}
              </Chip>
            </span>
          </div>
          <div className="text-[26px] font-semibold mono leading-none tracking-tight">{cpuPct.toFixed(1)}%</div>
          <HeroProgress value={cpuPct} ariaLabel="CPU Usage" />
          <div className="text-[12px] text-[var(--text-subtle)] mono">{t('负载', 'Load')} {load1.toFixed(2)}</div>
        </Card>

        {/* Memory */}
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 sm:p-5 space-y-2.5 shadow-xs">
          <div className="flex items-center justify-between gap-2 text-[12.5px] text-[var(--text-muted)]">
            <span className="flex items-center gap-2 font-medium">
              <span className="w-8 h-8 rounded-xl bg-indigo-500/10 border border-indigo-500/20 flex items-center justify-center text-indigo-600 dark:text-indigo-400">
                <MemoryStick className="w-4 h-4" />
              </span>
              {t('内存', 'Memory')}
            </span>
            <span className="mono text-[11.5px]">
              {memTotal > 0 ? t('剩 {v}', '{v} free', { v: fmtBytes(memFree) }) : '-'}
            </span>
          </div>
          <div className="text-[26px] font-semibold mono leading-none tracking-tight">{memPct.toFixed(1)}%</div>
          <HeroProgress value={memPct} ariaLabel="Memory Usage" />
          <div className="text-[12px] text-[var(--text-subtle)] mono">
            {fmtBytes(memUsed)} / {fmtBytes(memTotal)}
          </div>
        </Card>

        {/* Disk */}
        <Card
          onClick={() => navigateTo('hostsys', 'disks')}
          className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-4 sm:p-5 space-y-2.5 shadow-xs cursor-pointer transition-colors"
        >
          <div className="flex items-center justify-between gap-2 text-[12.5px] text-[var(--text-muted)]">
            <span className="flex items-center gap-2 font-medium">
              <span className="w-8 h-8 rounded-xl bg-sky-500/10 border border-sky-500/20 flex items-center justify-center text-sky-600 dark:text-sky-400">
                <HardDrive className="w-4 h-4" />
              </span>
              {t('硬盘', 'Disk')}
            </span>
            <span className="mono text-[11.5px]">
              {diskTotal > 0 ? t('剩 {v}', '{v} free', { v: fmtBytes(diskFree) }) : '-'}
            </span>
          </div>
          <div className="text-[26px] font-semibold mono leading-none tracking-tight">{diskPct.toFixed(1)}%</div>
          <HeroProgress value={diskPct} ariaLabel="Disk Usage" />
          <div className="text-[12px] text-[var(--text-subtle)] mono">
            {fmtBytes(diskUsed)} / {fmtBytes(diskTotal)}
          </div>
        </Card>

        {/* Network */}
        <Card
          onClick={() => navigateTo('network', 'overview')}
          className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-4 sm:p-5 space-y-2.5 shadow-xs cursor-pointer transition-colors"
        >
          <div className="flex items-center justify-between gap-2 text-[12.5px] text-[var(--text-muted)]">
            <span className="flex items-center gap-2 font-medium">
              <span className="w-8 h-8 rounded-xl bg-emerald-500/10 border border-emerald-500/20 flex items-center justify-center text-emerald-600 dark:text-emerald-400">
                <Network className="w-4 h-4" />
              </span>
              {t('网络', 'Network')}
            </span>
            <span className="mono text-[11.5px]">
              {quotaEnabled ? `${(trafficSum?.used_pct || 0).toFixed(0)}%` : t('本月流量', 'Monthly')}
            </span>
          </div>
          <div className="grid grid-cols-2 gap-2 pt-0.5">
            <div className="min-w-0">
              <div className="flex items-center gap-1 text-[11px] text-[var(--text-subtle)]">
                <ArrowDown className="w-3 h-3 text-emerald-500" />
                <span>{t('下行', 'RX')}</span>
              </div>
              <div className="text-[16px] font-semibold mono leading-tight truncate mt-0.5">{fmtBps(netRxBps)}</div>
            </div>
            <div className="min-w-0">
              <div className="flex items-center gap-1 text-[11px] text-[var(--text-subtle)]">
                <ArrowUp className="w-3 h-3 text-sky-500" />
                <span>{t('上行', 'TX')}</span>
              </div>
              <div className="text-[16px] font-semibold mono leading-tight truncate mt-0.5">{fmtBps(netTxBps)}</div>
            </div>
          </div>
          {quotaEnabled && (
            <HeroProgress value={Math.min(100, trafficSum?.used_pct || 0)} ariaLabel="Monthly Traffic Quota" />
          )}
          <div className="text-[12px] text-[var(--text-subtle)] mono truncate">
            {fmtBytes(trafficUsed)} / {quotaEnabled ? fmtBytes(trafficSum?.limit_bytes) : '∞'}
          </div>
        </Card>
      </section>

      {/* Unified Service Launchpad Grid */}
      <section className="space-y-2.5">
        <div className="flex items-center justify-between px-0.5">
          <div className="text-[14px] font-semibold">
            {t('运行中的服务', 'Running Services')}
            {!showSkeleton && (
              <span className="ml-2 text-[12px] font-normal text-[var(--text-subtle)]">
                {sites.length + runningApps.length}
              </span>
            )}
          </div>
          <div className="flex items-center gap-2">
            <Button size="sm" variant="outline" onPress={() => onNavigate('websites')}>
              {t('管理网站', 'Websites')}
            </Button>
            <Button size="sm" variant="outline" onPress={() => navigateTo('containers', 'containers')}>
              {t('管理应用', 'Apps')}
            </Button>
          </div>
        </div>

        {showSkeleton ? (
          <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-3 gap-3" data-testid="services-skeleton">
            {[0, 1, 2].map((idx) => (
              <Card
                key={idx}
                className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 space-y-3 shadow-xs"
              >
                <div className="flex items-center gap-3">
                  <Skeleton className="w-10 h-10 rounded-xl shrink-0" />
                  <div className="flex-1 space-y-2">
                    <Skeleton className="h-4 w-2/3 rounded-md" />
                    <Skeleton className="h-3 w-1/3 rounded-md" />
                  </div>
                </div>
                <div className="flex items-center justify-between pt-1">
                  <Skeleton className="h-4 w-20 rounded-md" />
                  <Skeleton className="h-7 w-16 rounded-lg" />
                </div>
              </Card>
            ))}
          </div>
        ) : sites.length === 0 && runningApps.length === 0 ? (
          <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-6 space-y-4">
            <div className="text-center space-y-1">
              <div className="text-[15px] font-semibold">{t('你的服务器桌面还是空的', 'Your server desktop is empty')}</div>
              <div className="text-[13px] text-[var(--text-muted)]">
                {t('挑一个热门项目开始你的第一站吧：', 'Pick a popular starter to launch right away:')}
              </div>
            </div>
            <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
              {[
                { slug: 'wordpress', name: t('WordPress 博客', 'WordPress Blog'), desc: t('经典建站首选', 'Classic CMS'), action: () => navigateTo('containers', 'apps') },
                { slug: 'halo', name: t('Halo 博客', 'Halo Blog'), desc: t('高颜值中文博客', 'Modern blog'), action: () => navigateTo('containers', 'apps') },
                { slug: 'alist', name: t('AList 网盘', 'AList Cloud Drive'), desc: t('挂载多云盘', 'Cloud drive hub'), action: () => navigateTo('containers', 'apps') },
                {
                  slug: 'nginx',
                  name: t('静态主页', 'Static Site'),
                  desc: t('上传 HTML 秒上线', 'Upload HTML site'),
                  action: () => navigateTo('websites', 'sites', { openSiteWizard: true }),
                },
              ].map((pick) => (
                <button
                  key={pick.slug}
                  type="button"
                  onClick={pick.action}
                  className="panel-surface rounded-xl p-3 border border-[var(--border)] hover:border-[var(--border-strong)] flex items-center gap-3 text-left cursor-pointer transition-colors"
                >
                  <AppIcon slug={pick.slug} name={pick.name} size="md" />
                  <div className="min-w-0">
                    <div className="text-[13px] font-semibold truncate">{pick.name}</div>
                    <div className="text-[11.5px] text-[var(--text-muted)] truncate">{pick.desc}</div>
                  </div>
                </button>
              ))}
            </div>
          </Card>
        ) : (
          <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-3 gap-3">
            {sites.map((s) => {
              const primaryDomain = s.domains?.[0] || s.name
              const url = s.domains?.[0] ? `${s.https_enabled ? 'https' : 'http'}://${s.domains[0]}` : null
              return (
                <Card
                  key={`site-${s.id}`}
                  className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-4 space-y-3 shadow-xs transition-colors"
                >
                  <div className="flex items-start justify-between gap-2">
                    <div className="flex items-center gap-3 min-w-0">
                      <div className="w-10 h-10 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center shrink-0">
                        <Globe className="w-5 h-5" />
                      </div>
                      <div className="min-w-0">
                        <div className="text-[14px] font-semibold truncate">{primaryDomain}</div>
                        <div className="text-[12px] text-[var(--text-muted)] flex items-center gap-1.5 mt-0.5">
                          <span className={`w-1.5 h-1.5 rounded-full ${s.enabled ? 'bg-emerald-500' : 'bg-[var(--text-subtle)]'}`} />
                          <span>
                            {s.site_type === 'static'
                              ? t('静态网站', 'Static site')
                              : t('应用反代 {p}', 'App {p}', { p: extractProxyPortLabel(s.proxy_target || '') })}
                          </span>
                        </div>
                      </div>
                    </div>
                    {s.https_enabled ? (
                      <Chip size="sm" variant="soft" color="success" className="shrink-0">
                        <Lock className="w-3 h-3 mr-0.5" />
                        HTTPS
                      </Chip>
                    ) : (
                      <Chip size="sm" variant="soft" color="warning" className="shrink-0">
                        <Unlock className="w-3 h-3 mr-0.5" />
                        HTTP
                      </Chip>
                    )}
                  </div>
                  <div className="flex items-center justify-between gap-2 pt-0.5">
                    {url ? (
                      <a
                        href={url}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="inline-flex items-center gap-1 text-[12.5px] font-medium hover:underline"
                      >
                        {t('打开网站', 'Open Site')}
                        <ExternalLink className="w-3.5 h-3.5" />
                      </a>
                    ) : (
                      <span className="text-[12px] text-[var(--text-subtle)]">-</span>
                    )}
                    <Button size="sm" variant="outline" onPress={() => onNavigate('websites')}>
                      {t('管理', 'Manage')}
                    </Button>
                  </div>
                </Card>
              )
            })}

            {runningApps.map((c) => {
              const hostPort = parsePrimaryHostPort(c.ports || '')
              const accessURL = buildAppAccessURL(publicIP, hostPort)
              return (
                <Card
                  key={`app-${c.id}`}
                  className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-4 space-y-3 shadow-xs transition-colors"
                >
                  <div className="flex items-start justify-between gap-2">
                    <div className="flex items-center gap-3 min-w-0">
                      <AppIcon slug={guessAppSlug(c.name, c.image)} name={c.name} size="md" />
                      <div className="min-w-0">
                        <div className="text-[14px] font-semibold truncate">{c.name}</div>
                        <div className="text-[12px] text-[var(--text-muted)] flex items-center gap-1.5 mt-0.5">
                          <span className="w-1.5 h-1.5 rounded-full bg-emerald-500" />
                          <span>{hostPort ? t('运行中 · 端口 {p}', 'Running · :{p}', { p: hostPort }) : t('运行中', 'Running')}</span>
                        </div>
                      </div>
                    </div>
                  </div>
                  <div className="flex items-center justify-between gap-2 pt-0.5">
                    {accessURL ? (
                      <a
                        href={accessURL}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="inline-flex items-center gap-1 text-[12.5px] font-medium hover:underline"
                      >
                        {t('打开 :{p}', 'Open :{p}', { p: hostPort || '' })}
                        <ExternalLink className="w-3.5 h-3.5" />
                      </a>
                    ) : (
                      <span className="text-[12px] text-[var(--text-subtle)]">{t('后台服务', 'Background')}</span>
                    )}
                    {hostPort && !isViewer ? (
                      <Button
                        size="sm"
                        variant="outline"
                        onPress={() => navigateTo('websites', 'sites', { openSiteWizard: { name: c.name, port: hostPort } })}
                      >
                        <Link2 className="w-3 h-3 mr-1" />
                        {t('绑域名', 'Bind Domain')}
                      </Button>
                    ) : (
                      <Button size="sm" variant="outline" onPress={() => navigateTo('containers', 'containers')}>
                        {t('管理', 'Manage')}
                      </Button>
                    )}
                  </div>
                </Card>
              )
            })}
          </div>
        )}
      </section>
    </div>
  )
}
