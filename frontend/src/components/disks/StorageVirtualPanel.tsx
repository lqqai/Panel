import { useEffect, useState } from 'react'
import { Button, Input, Label } from '@heroui/react'
import { api, fmtBytes } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroCheckbox, StatusDot, ViewportCard } from '../UiPrimitives'

interface PoolItem {
  type: string
  name: string
  size_bytes: number
  free_bytes: number
  health: string
}

interface PVECluster {
  id: string
  name: string
  api_url: string
  token_id: string
}

export function StorageVirtualPanel({ toast, isViewer }: { toast: (m: string, err?: boolean) => void; isViewer: boolean }) {
  const { t } = useI18n()
  const [pools, setPools] = useState<PoolItem[]>([])
  const [clusters, setClusters] = useState<PVECluster[]>([])
  const [cName, setCName] = useState('')
  const [cUrl, setCUrl] = useState('')
  const [cTokId, setCTokId] = useState('')
  const [cSecret, setCSecret] = useState('')
  const [cInsecure, setCInsecure] = useState(true)

  const load = async () => {
    const [p, cl] = await Promise.all([
      api<{ pools: PoolItem[] }>('/api/v1/disks/pools').catch(() => ({ pools: [] })),
      api<PVECluster[]>('/api/v1/pve/clusters').catch(() => []),
    ])
    setPools(p?.pools || [])
    setClusters(Array.isArray(cl) ? cl : [])
  }

  useEffect(() => {
    void load()
  }, [])

  return (
    <div className="space-y-4">
      <ViewportCard header={<span className="text-[13px] font-semibold">{t('ZFS / Btrfs 存储池与快照', 'ZFS / Btrfs Pools & Snapshots')}</span>}>
        <div className="table-wrap">
        <table className="panel-table">
          <thead><tr><th>{t('类型', 'Type')}</th><th>{t('池名称', 'Pool')}</th><th>{t('容量/可用', 'Size / Free')}</th><th>{t('健康', 'Health')}</th></tr></thead>
          <tbody>
            {pools.length === 0 ? (
              <tr><td colSpan={4} className="text-center text-[var(--text-subtle)] py-6">{t('未检测到 ZFS / Btrfs 存储池', 'No ZFS / Btrfs pools detected')}</td></tr>
            ) : pools.map((p, i) => (
              <tr key={i}>
                <td className="mono uppercase text-[11px]">{p.type}</td>
                <td className="mono font-medium">{p.name}</td>
                <td className="mono text-[12px]">{p.size_bytes ? `${fmtBytes(p.size_bytes)} / ${fmtBytes(p.free_bytes)}` : '-'}</td>
                <td><StatusDot ok={p.health === 'ONLINE'} warn={p.health !== 'ONLINE'} /> {p.health}</td>
              </tr>
            ))}
          </tbody>
        </table>
        </div>
      </ViewportCard>

      {!isViewer && (
        <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4 space-y-3">
          <div className="text-[13px] font-semibold">{t('Proxmox VE / LXC 集群纳管', 'Proxmox VE / LXC Clusters')}</div>
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-2.5 items-end">
            <div><Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('名称', 'Name')}</Label><Input className="h-8 w-full" value={cName} onChange={(e) => setCName(e.target.value)} placeholder="home-pve" /></div>
            <div><Label className="block text-[11px] text-[var(--text-muted)] mb-1">API URL</Label><Input className="h-8 w-full mono" value={cUrl} onChange={(e) => setCUrl(e.target.value)} placeholder="https://10.0.0.2:8006" /></div>
            <div><Label className="block text-[11px] text-[var(--text-muted)] mb-1">Token ID</Label><Input className="h-8 w-full mono" value={cTokId} onChange={(e) => setCTokId(e.target.value)} placeholder="root@pam!panel" /></div>
            <div><Label className="block text-[11px] text-[var(--text-muted)] mb-1">Token Secret</Label><Input className="h-8 w-full mono" type="password" value={cSecret} onChange={(e) => setCSecret(e.target.value)} /></div>
          </div>
          <div className="flex items-center justify-between">
            <HeroCheckbox checked={cInsecure} onChange={setCInsecure} label={t('允许自签 TLS 证书', 'Allow self-signed TLS')} />
            <Button
              size="sm"
              variant="primary"
              onPress={async () => {
                if (!cName.trim() || !cUrl.trim() || !cTokId.trim()) return
                try {
                  await api('/api/v1/pve/clusters', {
                    method: 'POST',
                    body: JSON.stringify({ name: cName, api_url: cUrl, token_id: cTokId, token_secret: cSecret, insecure_tls: cInsecure }),
                  })
                  setCName('')
                  setCSecret('')
                  toast(t('PVE 集群已保存', 'PVE cluster saved'))
                  void load()
                } catch (e) {
                  toast((e as Error).message, true)
                }
              }}
            >
              {t('添加集群', 'Add Cluster')}
            </Button>
          </div>
          {clusters.length > 0 && (
            <div className="space-y-1.5">
              {clusters.map((cl) => (
                <div key={cl.id} className="flex items-center justify-between text-[12px] border border-[var(--border)] rounded-lg px-3 py-2">
                  <span><strong>{cl.name}</strong> <span className="mono text-[var(--text-subtle)]">{cl.api_url}</span></span>
                  <Button size="sm" variant="danger-soft" onPress={async () => { await api(`/api/v1/pve/clusters/${cl.id}`, { method: 'DELETE', confirm: true }); void load() }}>
                    {t('删除', 'Delete')}
                  </Button>
                </div>
              ))}
            </div>
          )}
        </div>
      )}
    </div>
  )
}
