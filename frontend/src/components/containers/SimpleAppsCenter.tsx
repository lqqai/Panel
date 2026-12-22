import { useState } from 'react'
import { Button, Card, Chip, Input, Spinner } from '@heroui/react'
import {
  ExternalLink,
  Link2,
  Package,
  Play,
  RefreshCw,
  RotateCw,
  ScrollText,
  Search,
  Square,
  Store,
  Trash2,
  UploadCloud,
} from 'lucide-react'
import { useI18n } from '../../lib/i18n'
import { navigateTo } from '../../lib/nav'
import { buildAppAccessURL, guessAppSlug, parsePrimaryHostPort } from '../../lib/simpleHelpers'
import { AppIcon } from './AppIcon'
import { ContainerItem, ContainerUpdateItem } from './containerHelpers'

export function SimpleAppsCenter({
  containers,
  updateMap,
  publicIP,
  isViewer,
  checkingUpdates,
  upgradingId,
  onCheckUpdates,
  onOpenStore,
  onUpgrade,
  onStart,
  onStop,
  onRestart,
  onLogs,
  onDelete,
  onSwitchGeek,
}: {
  containers: ContainerItem[]
  updateMap: Record<string, ContainerUpdateItem>
  publicIP: string
  isViewer: boolean
  checkingUpdates: boolean
  upgradingId: string
  onCheckUpdates: () => void
  onOpenStore: () => void
  onUpgrade: (c: ContainerItem) => void
  onStart: (c: ContainerItem) => void
  onStop: (c: ContainerItem) => void
  onRestart: (c: ContainerItem) => void
  onLogs: (c: ContainerItem) => void
  onDelete: (c: ContainerItem) => void
  onSwitchGeek: () => void
}) {
  const { t } = useI18n()
  const [query, setQuery] = useState('')

  const filtered = containers.filter((c) => {
    const q = query.trim().toLowerCase()
    if (!q) return true
    return c.name.toLowerCase().includes(q) || c.image.toLowerCase().includes(q)
  })

  return (
    <div className="flex-1 min-h-0 overflow-y-auto space-y-4 pr-0.5 pb-4">
      {/* Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex items-center gap-2.5">
          <h2 className="text-[17px] font-semibold">
            {t('我的应用', 'My Apps')}
            <span className="ml-2 text-[13px] font-normal text-[var(--text-subtle)]">{containers.length}</span>
          </h2>
          {containers.length > 0 && (
            <div className="relative">
              <Search className="w-3.5 h-3.5 absolute left-2.5 top-1/2 -translate-y-1/2 text-[var(--text-subtle)]" />
              <Input
                className="h-8 pl-8 w-44 sm:w-56"
                placeholder={t('搜索应用...', 'Search apps...')}
                value={query}
                onChange={(e) => setQuery(e.target.value)}
              />
            </div>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {!isViewer && containers.length > 0 && (
            <Button size="sm" variant="outline" isDisabled={checkingUpdates} onPress={onCheckUpdates}>
              {checkingUpdates ? <Spinner size="sm" color="current" /> : <RefreshCw className="w-3.5 h-3.5 mr-1" />}
              {checkingUpdates ? t('检查中...', 'Checking...') : t('检查更新', 'Check Updates')}
            </Button>
          )}
          <Button size="sm" variant="outline" onPress={onSwitchGeek}>
            {t('极客视图', 'Geek View')}
          </Button>
          <Button size="sm" variant="primary" onPress={onOpenStore}>
            <Store className="w-3.5 h-3.5 mr-1" />
            {t('去应用商店装软件', 'App Store')}
          </Button>
        </div>
      </div>

      {filtered.length === 0 ? (
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-6 sm:p-8 space-y-5">
          <div className="text-center space-y-1">
            <Package className="w-8 h-8 mx-auto text-[var(--text-muted)]" />
            <div className="text-[16px] font-semibold">
              {query ? t('没找到匹配的应用', 'No matching app') : t('还没有安装任何应用', 'No apps installed yet')}
            </div>
            <div className="text-[13px] text-[var(--text-muted)]">
              {t('点下面任意卡片，即可在应用商店一键安装：', 'Jump into the App Store to install popular apps in one click:')}
            </div>
          </div>
          <div className="grid grid-cols-2 md:grid-cols-3 gap-3">
            {[
              { slug: 'wordpress', name: 'WordPress', desc: t('经典博客与企业官网', 'Classic CMS & blog') },
              { slug: 'halo', name: 'Halo', desc: t('高颜值中文博客系统', 'Modern blog engine') },
              { slug: 'alist', name: 'AList', desc: t('多云盘统一文件列表', 'Cloud drive portal') },
              { slug: 'vaultwarden', name: 'Vaultwarden', desc: t('私人密码保险箱', 'Password manager') },
              { slug: 'uptime-kuma', name: 'Uptime Kuma', desc: t('网站掉线监控提醒', 'Uptime monitor') },
              { slug: 'qbittorrent', name: 'qBittorrent', desc: t('轻量 BT/PT 下载器', 'Torrent downloader') },
            ].map((item) => (
              <button
                key={item.slug}
                type="button"
                onClick={onOpenStore}
                className="panel-surface rounded-xl p-3 border border-[var(--border)] hover:border-[var(--border-strong)] flex items-center gap-3 text-left cursor-pointer transition-colors"
              >
                <AppIcon slug={item.slug} name={item.name} size="md" />
                <div className="min-w-0">
                  <div className="text-[13.5px] font-semibold truncate">{item.name}</div>
                  <div className="text-[11.5px] text-[var(--text-muted)] truncate">{item.desc}</div>
                </div>
              </button>
            ))}
          </div>
        </Card>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-3.5">
          {filtered.map((c) => {
            const running = c.state === 'running'
            const hostPort = parsePrimaryHostPort(c.ports || '')
            const accessURL = running ? buildAppAccessURL(publicIP, hostPort) : null
            const upd = updateMap[c.id]
            const statusText = running
              ? t('运行中', 'Running')
              : c.state === 'restarting'
                ? t('启动中', 'Starting')
                : c.state === 'paused'
                  ? t('已暂停', 'Paused')
                  : t('已停止', 'Stopped')

            return (
              <Card
                key={c.id}
                className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-4 sm:p-5 space-y-3.5 shadow-xs transition-colors"
              >
                <div className="flex items-start justify-between gap-2">
                  <div className="flex items-center gap-3 min-w-0">
                    <AppIcon slug={guessAppSlug(c.name, c.image)} name={c.name} size="md" />
                    <div className="min-w-0">
                      <div className="text-[15px] font-semibold truncate">{c.name}</div>
                      <div className="text-[12px] text-[var(--text-muted)] flex items-center gap-1.5 mt-0.5">
                        <span
                          className={`w-2 h-2 rounded-full shrink-0 ${
                            running
                              ? 'bg-emerald-500'
                              : c.state === 'restarting'
                                ? 'bg-amber-500'
                                : 'bg-[var(--text-subtle)]'
                          }`}
                        />
                        <span>{statusText}</span>
                        {hostPort && <span className="mono text-[11px] text-[var(--text-subtle)]">:{hostPort}</span>}
                      </div>
                    </div>
                  </div>
                  {upd?.status === 'update_available' && !isViewer && (
                    <Button
                      size="sm"
                      variant="primary"
                      isDisabled={upgradingId === c.id}
                      onPress={() => onUpgrade(c)}
                    >
                      {upgradingId === c.id ? <Spinner size="sm" color="current" /> : <UploadCloud className="w-3 h-3 mr-1" />}
                      {t('有新版', 'Update')}
                    </Button>
                  )}
                  {upd?.status === 'up_to_date' && (
                    <Chip size="sm" variant="soft" color="success" className="text-[10px]">
                      {t('最新', 'Latest')}
                    </Chip>
                  )}
                </div>

                {/* Primary Open / Bind Domain Bar */}
                <div className="flex flex-wrap items-center gap-2">
                  {accessURL ? (
                    <a
                      href={accessURL}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg bg-[var(--accent-bg)] text-[var(--accent-fg)] text-[12px] font-medium hover:opacity-90 transition-opacity"
                    >
                      {t('打开应用', 'Open App')}
                      <ExternalLink className="w-3 h-3" />
                    </a>
                  ) : (
                    <span className="text-[12px] text-[var(--text-subtle)]">
                      {running ? t('无直接网页端口', 'Background service') : t('启动后可访问', 'Start to access')}
                    </span>
                  )}
                  {hostPort && !isViewer && (
                    <Button
                      size="sm"
                      variant="outline"
                      onPress={() => navigateTo('websites', 'sites', { openSiteWizard: { name: c.name, port: hostPort } })}
                    >
                      <Link2 className="w-3 h-3 mr-1" />
                      {t('绑域名', 'Bind Domain')}
                    </Button>
                  )}
                </div>

                {/* Clean Action Footer */}
                <div className="flex items-center justify-between gap-2 pt-2 border-t border-[var(--border)]">
                  <div className="flex items-center gap-1.5">
                    {!isViewer && (
                      running ? (
                        <Button size="sm" variant="outline" onPress={() => onStop(c)}>
                          <Square className="w-3 h-3 mr-1" />
                          {t('停止', 'Stop')}
                        </Button>
                      ) : (
                        <Button size="sm" variant="outline" onPress={() => onStart(c)}>
                          <Play className="w-3 h-3 mr-1" />
                          {t('启动', 'Start')}
                        </Button>
                      )
                    )}
                    {!isViewer && (
                      <Button size="sm" variant="outline" isIconOnly aria-label={t('重启', 'Restart')} onPress={() => onRestart(c)}>
                        <RotateCw className="w-3.5 h-3.5" />
                      </Button>
                    )}
                    <Button size="sm" variant="outline" onPress={() => onLogs(c)}>
                      <ScrollText className="w-3.5 h-3.5 mr-1" />
                      {t('日志', 'Logs')}
                    </Button>
                  </div>
                  {!isViewer && (
                    <Button size="sm" variant="outline" isIconOnly aria-label={t('删除应用', 'Delete app')} onPress={() => onDelete(c)}>
                      <Trash2 className="w-3.5 h-3.5" />
                    </Button>
                  )}
                </div>
              </Card>
            )
          })}
        </div>
      )}
    </div>
  )
}
