import { RefObject } from 'react'
import { Button } from '@heroui/react'
import { api, downloadURL, fmtBytes, fmtTime } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { navigateTo } from '../../lib/nav'
import { ViewportCard } from '../UiPrimitives'

export interface DockerImageItem {
  id: string
  tags: string[]
  size: number
  created: number
}

export interface DockerVolumeItem {
  name: string
  driver: string
  mountpoint: string
  created_at: string
  used_by: string[]
}

export interface DockerNetworkItem {
  id: string
  name: string
  driver: string
  scope: string
  subnet: string
  gateway: string
  internal: boolean
  containers: string[]
}

type ConfirmFn = (opts: { title: string; message: string; danger?: boolean; onConfirm: () => Promise<void> | void }) => void

export function DockerImagesTab({
  images,
  isViewer,
  imgImportRef,
  onOpenPull,
  onShowLogs,
  onReload,
  toast,
  confirm,
}: {
  images: DockerImageItem[]
  isViewer: boolean
  imgImportRef: RefObject<HTMLInputElement | null>
  onOpenPull: () => void
  onShowLogs: (title: string, text: string) => void
  onReload: () => void
  toast: (m: string, err?: boolean) => void
  confirm: ConfirmFn
}) {
  const { t } = useI18n()
  return (
    <ViewportCard
      header={
        <>
          <span className="font-semibold text-[12px]">{t('Docker 镜像管理', 'Docker Images')} ({images.length})</span>
          {!isViewer && (
            <div className="flex flex-wrap gap-1.5">
              <Button size="sm" variant="primary" onPress={onOpenPull}>
                {t('+ 拉取镜像', '+ Pull Image')}
              </Button>
              <Button size="sm" variant="outline" onPress={() => imgImportRef.current?.click()}>
                {t('导入 .tar', 'Import .tar')}
              </Button>
              <input
                ref={imgImportRef}
                type="file"
                accept=".tar,.tar.gz,.tgz"
                className="hidden"
                onChange={async (e) => {
                  const f = e.target.files?.[0]
                  if (!f) return
                  const fd = new FormData()
                  fd.append('file', f)
                  const res = await api<{ output: string }>('/api/v1/docker/images/import', { method: 'POST', body: fd })
                  toast(res?.output || t('镜像导入完成', 'Image imported'))
                  e.target.value = ''
                  onReload()
                }}
              />
              <Button
                size="sm"
                variant="outline"
                onPress={() => {
                  confirm({
                    title: t('清理无用 Docker 资源', 'Docker Prune'),
                    message: t('将清理所有停止的容器、未挂载网络、悬空镜像与构建缓存，确认执行？', 'Prune stopped containers, unused networks, dangling images and build cache?'),
                    danger: true,
                    onConfirm: async () => {
                      const res = await api<{ output: string }>('/api/v1/docker/prune', { method: 'POST', confirm: true })
                      toast(t('已完成无用资源清理', 'Pruned unused resources'))
                      if (res?.output) onShowLogs('Docker Prune', res.output)
                      onReload()
                    },
                  })
                }}
              >
                {t('清理悬空资源', 'Prune Unused')}
              </Button>
            </div>
          )}
        </>
      }
    >
      <div className="table-wrap">
        <table className="panel-table">
          <thead>
            <tr>
              <th>Tag</th>
              <th>Image ID</th>
              <th>{t('体积', 'Size')}</th>
              <th>{t('创建时间', 'Created')}</th>
              {!isViewer && <th className="text-right">{t('操作')}</th>}
            </tr>
          </thead>
          <tbody>
            {images.length === 0 && (
              <tr>
                <td colSpan={isViewer ? 4 : 5} className="text-center text-[var(--text-subtle)] py-12">
                  {t('暂无镜像', 'No images')}
                </td>
              </tr>
            )}
            {images.map((im) => {
              const primaryTag = (im.tags || []).find((tag) => tag && tag !== '<none>:<none>') || im.id
              return (
                <tr key={im.id}>
                  <td className="mono font-medium">{(im.tags && im.tags.join(', ')) || '<none>'}</td>
                  <td className="mono text-[var(--text-muted)]">{im.id.slice(0, 19)}</td>
                  <td className="mono">{fmtBytes(im.size)}</td>
                  <td className="mono text-[var(--text-muted)]">{fmtTime(im.created)}</td>
                  {!isViewer && (
                    <td className="text-right whitespace-nowrap">
                      <div className="inline-flex gap-1.5">
                        <Button
                          size="sm"
                          variant="outline"
                          onPress={() => window.open(downloadURL(`/api/v1/docker/images/export?ref=${encodeURIComponent(primaryTag)}`), '_blank', 'noopener,noreferrer')}
                        >
                          {t('导出', 'Export')}
                        </Button>
                        <Button
                          size="sm"
                          variant="outline"
                          onPress={() => {
                            confirm({
                              title: t('强制删除镜像', 'Remove Image'),
                              message: t('确认强制删除镜像 {tag}？', 'Force remove image {tag}?', { tag: primaryTag || im.id }),
                              danger: true,
                              onConfirm: async () => {
                                await api(`/api/v1/docker/images/${encodeURIComponent(im.id)}?force=1`, { method: 'DELETE', confirm: true })
                                toast(t('镜像已删除', 'Image removed'))
                                onReload()
                              },
                            })
                          }}
                        >
                          {t('删除')}
                        </Button>
                      </div>
                    </td>
                  )}
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
    </ViewportCard>
  )
}

export function DockerVolumesTab({
  volumes,
  isViewer,
  onOpenCreate,
  onReload,
  toast,
  confirm,
}: {
  volumes: DockerVolumeItem[]
  isViewer: boolean
  onOpenCreate: () => void
  onReload: () => void
  toast: (m: string, err?: boolean) => void
  confirm: ConfirmFn
}) {
  const { t } = useI18n()
  return (
    <ViewportCard
      header={
        <>
          <span className="font-semibold text-[12px]">{t('Docker 数据卷 (Volumes)', 'Docker Volumes')} ({volumes.length})</span>
          {!isViewer && (
            <Button size="sm" variant="primary" onPress={onOpenCreate}>
              {t('+ 创建数据卷', '+ Create Volume')}
            </Button>
          )}
        </>
      }
    >
      <div className="table-wrap">
        <table className="panel-table">
          <thead>
            <tr>
              <th>{t('卷名称', 'Name')}</th>
              <th>{t('驱动', 'Driver')}</th>
              <th>{t('宿主机挂载路径', 'Mountpoint')}</th>
              <th>{t('关联容器', 'Used By')}</th>
              {!isViewer && <th className="text-right">{t('操作')}</th>}
            </tr>
          </thead>
          <tbody>
            {volumes.length === 0 && (
              <tr>
                <td colSpan={isViewer ? 4 : 5} className="text-center text-[var(--text-subtle)] py-12">
                  {t('暂无数据卷', 'No Docker volumes')}
                </td>
              </tr>
            )}
            {volumes.map((v) => (
              <tr key={v.name}>
                <td className="mono font-medium">{v.name}</td>
                <td className="mono">{v.driver}</td>
                <td className="mono text-[11px] text-[var(--text-muted)] max-w-xs truncate" title={v.mountpoint}>{v.mountpoint}</td>
                <td className="mono text-[11px]">{(v.used_by && v.used_by.join(', ')) || '-'}</td>
                {!isViewer && (
                  <td className="text-right whitespace-nowrap">
                    <div className="inline-flex gap-1.5">
                      {v.mountpoint && (
                        <Button size="sm" variant="outline" onPress={() => navigateTo('files', undefined, { filesPath: v.mountpoint })}>
                          {t('浏览文件', 'Browse')}
                        </Button>
                      )}
                      <Button
                        size="sm"
                        variant="outline"
                        onPress={() => {
                          confirm({
                            title: t('删除数据卷', 'Remove Volume'),
                            message: t('确认删除数据卷 {name}？卷内持久化数据将不可恢复。', 'Delete volume {name}? Persistent data will be lost.', { name: v.name }),
                            danger: true,
                            onConfirm: async () => {
                              await api(`/api/v1/docker/volumes/${encodeURIComponent(v.name)}`, { method: 'DELETE', confirm: true })
                              toast(t('数据卷已删除', 'Volume removed'))
                              onReload()
                            },
                          })
                        }}
                      >
                        {t('删除')}
                      </Button>
                    </div>
                  </td>
                )}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </ViewportCard>
  )
}

export function DockerNetworksTab({
  networks,
  isViewer,
  onOpenCreate,
  onReload,
  toast,
  confirm,
}: {
  networks: DockerNetworkItem[]
  isViewer: boolean
  onOpenCreate: () => void
  onReload: () => void
  toast: (m: string, err?: boolean) => void
  confirm: ConfirmFn
}) {
  const { t } = useI18n()
  return (
    <ViewportCard
      header={
        <>
          <span className="font-semibold text-[12px]">{t('Docker 容器网络 (Networks)', 'Docker Networks')} ({networks.length})</span>
          {!isViewer && (
            <Button size="sm" variant="primary" onPress={onOpenCreate}>
              {t('+ 创建网络', '+ Create Network')}
            </Button>
          )}
        </>
      }
    >
      <div className="table-wrap">
        <table className="panel-table">
          <thead>
            <tr>
              <th>{t('网络名称', 'Name')}</th>
              <th>{t('驱动', 'Driver')}</th>
              <th>{t('子网 / 网关', 'Subnet / Gateway')}</th>
              <th>{t('接入容器', 'Containers')}</th>
              {!isViewer && <th className="text-right">{t('操作')}</th>}
            </tr>
          </thead>
          <tbody>
            {networks.map((n) => (
              <tr key={n.id}>
                <td className="mono font-medium">{n.name}</td>
                <td className="mono">{n.driver}</td>
                <td className="mono text-[11px] text-[var(--text-muted)]">{n.subnet ? `${n.subnet} (${n.gateway || '-'})` : '-'}</td>
                <td className="mono text-[11px]">{(n.containers && n.containers.join(', ')) || '-'}</td>
                {!isViewer && (
                  <td className="text-right">
                    {!['bridge', 'host', 'none'].includes(n.name) && (
                      <Button
                        size="sm"
                        variant="outline"
                        onPress={() => {
                          confirm({
                            title: t('删除 Docker 网络', 'Remove Network'),
                            message: t('确认删除网络 {name}？', 'Remove Docker network {name}?', { name: n.name }),
                            danger: true,
                            onConfirm: async () => {
                              await api(`/api/v1/docker/networks/${encodeURIComponent(n.id)}`, { method: 'DELETE', confirm: true })
                              toast(t('网络已删除', 'Network removed'))
                              onReload()
                            },
                          })
                        }}
                      >
                        {t('删除')}
                      </Button>
                    )}
                  </td>
                )}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </ViewportCard>
  )
}
