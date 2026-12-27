import { Button } from '@heroui/react'
import { api, copyText } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { ConfirmOptions, StatusDot, ViewportCard } from '../UiPrimitives'
import { ProbeWallConfigCard } from './ProbeWallConfigCard'

export interface StatusPageRow {
  id: string
  slug: string
  title: string
  description: string
  monitor_ids: string[]
  node_ids?: string[]
  enabled: boolean
  show_targets: boolean
  show_nodes?: boolean
  show_latency?: boolean
}

export function StatusPagesAndProbeTab<T extends StatusPageRow>(p: {
  statusPages: T[]
  isViewer: boolean
  onEdit: (sp: T) => void
  onReload: () => void
  confirm: (opts: ConfirmOptions) => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  return (
    <div className="flex-1 min-h-0 flex flex-col gap-4">
      <ProbeWallConfigCard toast={p.toast} isViewer={p.isViewer} />
      <ViewportCard>
        <div className="table-wrap">
          <table className="panel-table">
            <thead>
              <tr>
                <th>{t('状态页标题', 'Title')}</th>
                <th>{t('公开路径', 'Public URL')}</th>
                <th>{t('关联拨测项', 'Monitors')}</th>
                <th>{t('节点探针', 'Node Probes')}</th>
                <th>{t('显示目标地址', 'Show Targets')}</th>
                <th>{t('状态')}</th>
                <th className="text-right">{t('操作')}</th>
              </tr>
            </thead>
            <tbody>
              {p.statusPages.length === 0 && (
                <tr>
                  <td colSpan={7} className="text-center text-[var(--text-subtle)] py-12">
                    {t('暂无公开状态页，点击右上角创建免登录状态页面 (/status/slug)', 'No public status pages yet')}
                  </td>
                </tr>
              )}
              {p.statusPages.map((sp) => {
                const pubPath = `/status/${sp.slug}`
                return (
                  <tr key={sp.id}>
                    <td>
                      <div className="font-medium">{sp.title}</div>
                      {sp.description && <div className="text-[11px] text-[var(--text-subtle)]">{sp.description}</div>}
                    </td>
                    <td className="mono">
                      <a href={pubPath} target="_blank" rel="noopener noreferrer" className="underline hover:text-[var(--text)]">
                        {pubPath}
                      </a>
                    </td>
                    <td className="mono">{(sp.monitor_ids || []).length}</td>
                    <td className="mono">
                      {sp.show_nodes === false
                        ? t('隐藏', 'Hidden')
                        : (sp.node_ids || []).length > 0
                          ? `${(sp.node_ids || []).length}`
                          : t('全部', 'All')}
                    </td>
                    <td className="mono">{sp.show_targets ? t('是', 'Yes') : t('隐藏', 'Hidden')}</td>
                    <td className="mono">
                      <StatusDot ok={sp.enabled} /> {sp.enabled ? t('已启用') : t('停用', 'Disabled')}
                    </td>
                    <td className="text-right whitespace-nowrap">
                      <div className="inline-flex items-center gap-1">
                        <Button size="sm" variant="outline" onPress={() => window.open(pubPath, '_blank', 'noopener,noreferrer')}>
                          {t('访问', 'Open')}
                        </Button>
                        <Button
                          size="sm"
                          variant="outline"
                          onPress={async () => {
                            await copyText(`${window.location.origin}${pubPath}`)
                            p.toast(t('已复制状态页地址', 'Status page URL copied'))
                          }}
                        >
                          {t('复制链接', 'Copy Link')}
                        </Button>
                        {!p.isViewer && (
                          <>
                            <Button size="sm" variant="outline" onPress={() => p.onEdit(sp)}>
                              {t('编辑', 'Edit')}
                            </Button>
                            <Button
                              size="sm"
                              variant="outline"
                              onPress={() => {
                                p.confirm({
                                  title: t('删除公开状态页', 'Delete Status Page'),
                                  message: t('确认删除状态页「{title}」？', 'Delete status page "{title}"?', { title: sp.title }),
                                  danger: true,
                                  onConfirm: async () => {
                                    await api(`/api/v1/monitors/status-pages/${sp.id}`, { method: 'DELETE', nodeId: 'local' })
                                    p.toast(t('状态页已删除', 'Status page deleted'))
                                    p.onReload()
                                  },
                                })
                              }}
                            >
                              {t('删除')}
                            </Button>
                          </>
                        )}
                      </div>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      </ViewportCard>
    </div>
  )
}
