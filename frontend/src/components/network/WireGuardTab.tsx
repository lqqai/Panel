import { Button, Card, Chip } from '@heroui/react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { StatusDot, ViewportCard } from '../UiPrimitives'

export interface WgConfigRef {
  interface: string
  cidr: string
  listen_port: number
  mtu: number
  enabled: boolean
}

export interface WgPeerRef {
  id: string
  peer_type: string
  name: string
  overlay_ip: string
  public_key: string
  endpoint: string
}

export function WireGuardTab({
  wgCfg,
  wgPeers,
  isViewer,
  onExportConf,
  onReload,
  toast,
  confirm,
}: {
  wgCfg: WgConfigRef | null
  wgPeers: WgPeerRef[]
  isViewer: boolean
  onExportConf: (res: { conf: string; qr_matrix?: boolean[][] }) => void
  onReload: () => void
  toast: (m: string, err?: boolean) => void
  confirm: (opts: { title: string; message: string; danger?: boolean; onConfirm: () => Promise<void> | void }) => void
}) {
  const { t } = useI18n()
  return (
    <div className="flex-1 min-h-0 flex flex-col gap-3">
      <Card className="shrink-0 bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-3.5 flex flex-row flex-wrap items-center justify-between gap-2 text-[12px] mono shadow-xs">
        <div className="flex flex-wrap items-center gap-4">
          <span>
            {t('接口:', 'Interface:')} <strong>{wgCfg?.interface || 'wg0'}</strong>
          </span>
          <span>{t('内网段:', 'CIDR:')} {wgCfg?.cidr || '10.66.0.0/24'}</span>
          <span>{t('UDP 监听:', 'UDP Port:')} :{wgCfg?.listen_port || 51820}</span>
          <span>MTU: {wgCfg?.mtu || 1420}</span>
        </div>
        <Chip size="sm" variant="soft" className="mono gap-1.5">
          <StatusDot ok={wgCfg?.enabled} />
          <span>{wgCfg?.enabled ? t('Mesh 已激活', 'Mesh Active') : t('未激活', 'Inactive')}</span>
        </Chip>
      </Card>

      <ViewportCard>
        <div className="table-wrap">
          <table className="panel-table">
            <thead>
              <tr>
                <th>{t('Peer 名称', 'Peer Name')}</th>
                <th>{t('类型')}</th>
                <th>{t('虚拟内网 IP', 'Overlay IP')}</th>
                <th>{t('公网 Endpoint', 'Endpoint')}</th>
                <th>{t('公钥', 'Public Key')}</th>
                {!isViewer && <th className="text-right">{t('操作')}</th>}
              </tr>
            </thead>
            <tbody>
              {wgPeers.length === 0 && (
                <tr>
                  <td colSpan={isViewer ? 5 : 6} className="text-center text-[var(--text-subtle)] py-12">
                    {t('暂无 WireGuard Peer', 'No WireGuard peers')}
                  </td>
                </tr>
              )}
              {wgPeers.map((p) => (
                <tr key={p.id}>
                  <td className="mono font-medium">{p.name}</td>
                  <td className="mono">{p.peer_type}</td>
                  <td className="mono font-semibold">{p.overlay_ip}</td>
                  <td className="mono text-[var(--text-muted)]">{p.endpoint || 'NAT / Relay'}</td>
                  <td className="mono text-[11px] text-[var(--text-subtle)]">{p.public_key.slice(0, 18)}...</td>
                  {!isViewer && (
                    <td className="text-right whitespace-nowrap">
                      <div className="inline-flex items-center gap-1">
                        {p.peer_type === 'client' && (
                          <Button
                            size="sm"
                            variant="primary"
                            onPress={async () => {
                              const res = await api<{ conf: string; qr_matrix?: boolean[][] }>(`/api/v1/wg/clients/${p.id}/export`)
                              onExportConf(res)
                            }}
                          >
                            {t('导出 .conf', 'Export .conf')}
                          </Button>
                        )}
                        {p.peer_type !== 'node' && (
                          <Button
                            size="sm"
                            variant="outline"
                            onPress={() => {
                              confirm({
                                title: t('移除 WireGuard 客户端', 'Remove WireGuard Peer'),
                                message: t('确认移除客户端「{name}」({ip})？该客户端将无法继续接入 wg0 Mesh。', 'Remove WireGuard peer "{name}" ({ip})?', { name: p.name, ip: p.overlay_ip }),
                                danger: true,
                                onConfirm: async () => {
                                  await api(`/api/v1/wg/clients/${p.id}`, { method: 'DELETE' })
                                  toast(t('已移除 Peer', 'Peer removed'))
                                  onReload()
                                },
                              })
                            }}
                          >
                            {t('移除')}
                          </Button>
                        )}
                      </div>
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </ViewportCard>
    </div>
  )
}
