import { useEffect, useState } from 'react'
import { Button, Chip, Input, Spinner } from '@heroui/react'
import {
  ArrowUpCircle,
  ExternalLink,
  MoreHorizontal,
  Play,
  RefreshCw,
  RotateCcw,
  RotateCw,
  ScrollText,
  Search,
  Square,
  Trash2,
} from 'lucide-react'
import { api, getCached } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { guessAppSlug, parsePrimaryHostPort } from '../../lib/simpleHelpers'
import { AppIcon } from '../containers/AppIcon'
import { ContainerItem, ContainerStatItem, ContainerUpdateItem } from '../containers/containerHelpers'
import { Modal, useConfirmDialog } from '../UiPrimitives'
import { MobileSheet, MobileSheetAction } from './MobileSheet'

interface SiteRef {
  id: string
  name: string
  domains: string[]
  proxy_target?: string
  https_enabled: boolean
}

interface WatchPolicy {
  container_name: string
  mode: 'off' | 'notify' | 'auto'
  rollback_image?: string
}

export function MobileAppsScreen({
  activeNodeId,
  isViewer,
  toast,
}: {
  activeNodeId: string
  isViewer: boolean
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const { confirm, confirmDialog } = useConfirmDialog()
  const [containers, setContainers] = useState<ContainerItem[]>(
    () => getCached<{ items?: ContainerItem[] }>('/api/v1/docker/containers', activeNodeId)?.items || [],
  )
  const [statsMap, setStatsMap] = useState<Record<string, ContainerStatItem>>({})
  const [updateMap, setUpdateMap] = useState<Record<string, ContainerUpdateItem>>({})
  const [policies, setPolicies] = useState<Record<string, WatchPolicy>>({})
  const [sites, setSites] = useState<SiteRef[]>([])
  const [query, setQuery] = useState('')
  const [checking, setChecking] = useState(false)
  const [busyId, setBusyId] = useState('')
  const [sheetTarget, setSheetTarget] = useState<ContainerItem | null>(null)
  const [logsModal, setLogsModal] = useState<{ name: string; text: string } | null>(null)

  const load = async () => {
    const res = await api<{ items?: ContainerItem[] }>('/api/v1/docker/containers', {
      nodeId: activeNodeId,
      silentError: true,
    }).catch(() => ({ items: [] }))
    setContainers(Array.isArray(res?.items) ? res.items : [])

    api<ContainerStatItem[]>('/api/v1/docker/stats', { nodeId: activeNodeId, silentError: true })
      .then((list) => {
        const mp: Record<string, ContainerStatItem> = {}
        for (const s of list || []) {
          if (s.id) mp[s.id] = s
          if (s.name) mp[s.name] = s
        }
        setStatsMap(mp)
      })
      .catch(() => {})

    api<{ items?: SiteRef[] }>('/api/v1/websites', { nodeId: activeNodeId, silentError: true })
      .then((r) => setSites(Array.isArray(r?.items) ? r.items : []))
      .catch(() => {})

    if (!isViewer) {
      api<{ items?: WatchPolicy[] }>('/api/v1/docker/watch-policies', { nodeId: activeNodeId, silentError: true })
        .then((r) => {
          const mp: Record<string, WatchPolicy> = {}
          for (const p of r?.items || []) mp[p.container_name] = p
          setPolicies(mp)
        })
        .catch(() => {})
    }
  }

  useEffect(() => {
    load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [activeNodeId])

  const act = async (c: ContainerItem, action: 'start' | 'stop' | 'restart') => {
    setBusyId(c.id)
    try {
      await api(`/api/v1/docker/containers/${encodeURIComponent(c.id)}/${action}`, {
        method: 'POST',
        nodeId: activeNodeId,
      })
      toast(
        action === 'start'
          ? t('已启动 {n}', 'Started {n}', { n: c.name })
          : action === 'stop'
            ? t('已停止 {n}', 'Stopped {n}', { n: c.name })
            : t('已重启 {n}', 'Restarted {n}', { n: c.name }),
      )
      await load()
    } finally {
      setBusyId('')
    }
  }

  const checkUpdates = async () => {
    setChecking(true)
    try {
      const res = await api<{ items?: ContainerUpdateItem[] }>('/api/v1/docker/containers/check-updates', {
        method: 'POST',
        nodeId: activeNodeId,
      })
      const mp: Record<string, ContainerUpdateItem> = {}
      let count = 0
      for (const it of res?.items || []) {
        mp[it.container_id] = it
        if (it.update_available) count++
      }
      setUpdateMap(mp)
      toast(count > 0 ? t('发现 {n} 个应用有新版本', '{n} update(s) available', { n: count }) : t('全部应用已是最新', 'All up to date'))
    } finally {
      setChecking(false)
    }
  }

  const filtered = containers.filter((c) => {
    const q = query.trim().toLowerCase()
    if (!q) return true
    return c.name.toLowerCase().includes(q) || c.image.toLowerCase().includes(q)
  })

  const activePolicy = sheetTarget ? policies[sheetTarget.name] : undefined
  const activeUpd = sheetTarget ? updateMap[sheetTarget.id] : undefined

  return (
    <div className="space-y-3.5 pb-4">
      <div className="flex items-center gap-2">
        <div className="relative flex-1">
          <Search className="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-[var(--text-subtle)] pointer-events-none" />
          <Input
            className="h-11 pl-9 w-full rounded-xl"
            placeholder={t('搜索容器 / 镜像...', 'Search apps...')}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
        </div>
        {!isViewer && (
          <Button
            variant="outline"
            isDisabled={checking || containers.length === 0}
            aria-label={t('检查镜像更新', 'Check image updates')}
            onPress={checkUpdates}
            className="h-11 px-3.5 rounded-xl shrink-0"
          >
            {checking ? <Spinner size="sm" color="current" /> : <RefreshCw className="w-4 h-4" />}
          </Button>
        )}
      </div>

      {filtered.length === 0 ? (
        <div className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] px-4 py-12 text-center text-[13.5px] text-[var(--text-subtle)]">
          {t('暂无匹配容器', 'No matching containers')}
        </div>
      ) : (
        <div className="space-y-2.5">
          {filtered.map((c) => {
            const running = c.state === 'running'
            const st = statsMap[c.name] || statsMap[c.id] || statsMap[c.id.slice(0, 12)]
            const upd = updateMap[c.id]
            const wp = policies[c.name]
            const hostPort = parsePrimaryHostPort(c.ports || '')
            const boundSite = hostPort ? sites.find((s) => (s.proxy_target || '').includes(`:${hostPort}`)) : undefined

            return (
              <div
                key={c.id}
                className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] p-4 flex items-center gap-3"
              >
                <AppIcon slug={guessAppSlug(c.name, c.image)} name={c.name} size="md" />
                <div className="flex-1 min-w-0 space-y-1">
                  <div className="flex items-center gap-1.5 min-w-0">
                    <span className={`w-2 h-2 rounded-full shrink-0 ${running ? 'bg-emerald-500' : 'bg-[var(--text-subtle)]'}`} />
                    <span className="text-[15px] font-semibold truncate">{c.name}</span>
                  </div>
                  <div className="flex flex-wrap items-center gap-1.5 text-[11.5px] mono text-[var(--text-subtle)]">
                    <span>{running ? t('运行中', 'Running') : t('已停止', 'Stopped')}</span>
                    {running && st && <span>· {st.cpu_perc} · {st.mem_perc}</span>}
                    {!running && hostPort && <span>· :{hostPort}</span>}
                  </div>
                  {(boundSite || upd?.update_available || wp?.mode === 'auto') && (
                    <div className="flex flex-wrap items-center gap-1.5 pt-0.5">
                      {boundSite?.domains?.[0] && (
                        <a
                          href={`${boundSite.https_enabled ? 'https' : 'http'}://${boundSite.domains[0]}`}
                          target="_blank"
                          rel="noopener noreferrer"
                          className="inline-flex items-center gap-1 text-[11.5px] text-[var(--text-muted)] underline"
                        >
                          {boundSite.domains[0]}
                          <ExternalLink className="w-2.5 h-2.5" />
                        </a>
                      )}
                      {upd?.update_available && (
                        <Chip size="sm" variant="soft" color="warning" className="h-5 text-[10.5px]">
                          {t('有新版本', 'Update')}
                        </Chip>
                      )}
                      {wp?.mode === 'auto' && (
                        <Chip size="sm" variant="soft" color="success" className="h-5 text-[10.5px]">
                          {t('自动更新', 'Auto')}
                        </Chip>
                      )}
                    </div>
                  )}
                </div>

                {!isViewer && (
                  <div className="flex items-center gap-1.5 shrink-0">
                    <Button
                      size="sm"
                      variant="outline"
                      isDisabled={busyId === c.id}
                      aria-label={running ? t('停止容器', 'Stop container') : t('启动容器', 'Start container')}
                      onPress={() => act(c, running ? 'stop' : 'start')}
                      className="h-10 px-3 rounded-xl"
                    >
                      {running ? <Square className="w-3.5 h-3.5" /> : <Play className="w-3.5 h-3.5" />}
                    </Button>
                    <Button
                      size="sm"
                      variant="outline"
                      isIconOnly
                      aria-label={t('更多操作', 'More actions')}
                      onPress={() => setSheetTarget(c)}
                      className="h-10 w-10 min-w-10 rounded-xl"
                    >
                      <MoreHorizontal className="w-4 h-4" />
                    </Button>
                  </div>
                )}
              </div>
            )
          })}
        </div>
      )}

      <MobileSheet
        open={!!sheetTarget}
        title={sheetTarget?.name || ''}
        subtitle={sheetTarget?.image}
        onClose={() => setSheetTarget(null)}
      >
        {sheetTarget && (
          <div className="space-y-1">
            <MobileSheetAction
              icon={<RotateCw className="w-4 h-4" />}
              label={t('重启容器', 'Restart Container')}
              onClick={() => {
                const target = sheetTarget
                setSheetTarget(null)
                void act(target, 'restart')
              }}
            />
            <MobileSheetAction
              icon={<ScrollText className="w-4 h-4" />}
              label={t('查看实时日志', 'View Recent Logs')}
              onClick={async () => {
                const target = sheetTarget
                setSheetTarget(null)
                const res = await api<{ logs?: string }>(`/api/v1/docker/containers/${encodeURIComponent(target.id)}/logs?tail=120`, {
                  nodeId: activeNodeId,
                }).catch(() => ({ logs: '' }))
                setLogsModal({ name: target.name, text: res?.logs || '' })
              }}
            />
            {activeUpd?.update_available && (
              <MobileSheetAction
                icon={<ArrowUpCircle className="w-4 h-4" />}
                label={t('拉取新镜像并升级', 'Pull & Upgrade')}
                description={t('启动失败自动回滚旧版本', 'Auto-rollback on startup failure')}
                onClick={async () => {
                  const target = sheetTarget
                  setSheetTarget(null)
                  const res = await api<{ rolled_back?: boolean; reason?: string }>(
                    `/api/v1/docker/containers/${encodeURIComponent(target.id)}/upgrade`,
                    { method: 'POST', nodeId: activeNodeId, confirm: true },
                  )
                  toast(
                    res?.rolled_back
                      ? t('启动异常已自动回滚：{r}', 'Auto-rolled back: {r}', { r: res.reason || '' })
                      : t('已升级 {n}', 'Upgraded {n}', { n: target.name }),
                    Boolean(res?.rolled_back),
                  )
                  void load()
                }}
              />
            )}
            {activePolicy?.rollback_image && (
              <MobileSheetAction
                icon={<RotateCcw className="w-4 h-4" />}
                label={t('回滚到上一个镜像', 'Rollback Previous Image')}
                description={activePolicy.rollback_image}
                onClick={() => {
                  const target = sheetTarget
                  const rbImg = activePolicy.rollback_image!
                  setSheetTarget(null)
                  confirm({
                    title: t('回滚容器', 'Rollback Container'),
                    message: t('确认回滚 {n} 至 {img}？', 'Rollback {n} to {img}?', { n: target.name, img: rbImg }),
                    danger: true,
                    onConfirm: async () => {
                      await api(`/api/v1/docker/containers/${encodeURIComponent(target.id)}/rollback`, {
                        method: 'POST',
                        nodeId: activeNodeId,
                        confirm: true,
                        body: JSON.stringify({ rollback_image: rbImg }),
                      })
                      toast(t('已回滚 {n}', 'Rolled back {n}', { n: target.name }))
                      void load()
                    },
                  })
                }}
              />
            )}
            <MobileSheetAction
              icon={<RefreshCw className="w-4 h-4" />}
              label={
                activePolicy?.mode === 'auto'
                  ? t('关闭自动更新', 'Disable Auto-Update')
                  : t('开启自动更新（失败回滚）', 'Enable Auto-Update')
              }
              onClick={async () => {
                const target = sheetTarget
                const nextMode = activePolicy?.mode === 'auto' ? 'off' : 'auto'
                setSheetTarget(null)
                await api('/api/v1/docker/watch-policies', {
                  method: 'PUT',
                  nodeId: activeNodeId,
                  body: JSON.stringify({ container_name: target.name, mode: nextMode }),
                })
                toast(
                  nextMode === 'auto'
                    ? t('已为 {n} 开启自动更新', 'Auto-update enabled for {n}', { n: target.name })
                    : t('已关闭 {n} 自动更新', 'Auto-update disabled for {n}', { n: target.name }),
                )
                void load()
              }}
            />
            <MobileSheetAction
              danger
              icon={<Trash2 className="w-4 h-4" />}
              label={t('删除容器', 'Delete Container')}
              onClick={() => {
                const target = sheetTarget
                setSheetTarget(null)
                confirm({
                  title: t('删除容器', 'Delete Container'),
                  message: t('确认强制删除容器 {n}？', 'Delete container {n}?', { n: target.name }),
                  danger: true,
                  onConfirm: async () => {
                    await api(`/api/v1/docker/containers/${encodeURIComponent(target.id)}?force=1`, {
                      method: 'DELETE',
                      nodeId: activeNodeId,
                      confirm: true,
                    })
                    toast(t('已删除 {n}', 'Deleted {n}', { n: target.name }))
                    void load()
                  },
                })
              }}
            />
          </div>
        )}
      </MobileSheet>

      {logsModal && (
        <Modal title={`${t('日志', 'Logs')} · ${logsModal.name}`} onClose={() => setLogsModal(null)} widthClass="max-w-xl">
          <pre className="term-log-box p-3 text-[11.5px] max-h-[60dvh] overflow-auto whitespace-pre-wrap break-words">
            {logsModal.text || t('暂无日志输出', 'No log output')}
          </pre>
        </Modal>
      )}
      {confirmDialog}
    </div>
  )
}
