import { useEffect, useState } from 'react'
import { Button, Input, Label } from '@heroui/react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroSelect, StatusDot, ViewportCard } from '../UiPrimitives'

interface StreamRule {
  id: string
  name: string
  listen_port: number
  protocol: string
  upstreams: { addr: string; weight?: number; backup?: boolean }[]
  lb_method: string
  enabled: boolean
}

export function StreamProxiesTab({ toast, isViewer }: { toast: (m: string, err?: boolean) => void; isViewer: boolean }) {
  const { t } = useI18n()
  const [items, setItems] = useState<StreamRule[]>([])
  const [name, setName] = useState('')
  const [port, setPort] = useState('15432')
  const [proto, setProto] = useState('tcp')
  const [upstream, setUpstream] = useState('127.0.0.1:5432')
  const [lb, setLb] = useState('round_robin')

  const load = async () => {
    const res = await api<StreamRule[]>('/api/v1/streams').catch(() => [])
    setItems(Array.isArray(res) ? res : [])
  }

  useEffect(() => {
    void load()
  }, [])

  return (
    <div className="space-y-4">
      {!isViewer && (
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-6 gap-2.5 items-end rounded-xl border border-[var(--border)] bg-[var(--surface)] p-3.5">
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('名称', 'Name')}</Label>
            <Input className="h-8 w-full" value={name} onChange={(e) => setName(e.target.value)} placeholder="pg-proxy" />
          </div>
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('监听端口', 'Listen Port')}</Label>
            <Input className="h-8 w-full mono" type="number" value={port} onChange={(e) => setPort(e.target.value)} />
          </div>
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('协议', 'Protocol')}</Label>
            <HeroSelect size="sm" value={proto} onChange={setProto} options={[{ value: 'tcp', label: 'TCP' }, { value: 'udp', label: 'UDP' }, { value: 'sni', label: 'SNI' }]} />
          </div>
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('后端地址 (逗号分隔)', 'Upstreams (csv)')}</Label>
            <Input className="h-8 w-full mono" value={upstream} onChange={(e) => setUpstream(e.target.value)} placeholder="10.0.0.2:5432" />
          </div>
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('调度', 'LB Method')}</Label>
            <HeroSelect size="sm" value={lb} onChange={setLb} options={[{ value: 'round_robin', label: 'Round Robin' }, { value: 'least_conn', label: 'Least Conn' }, { value: 'hash', label: 'IP Hash' }]} />
          </div>
          <Button
            size="sm"
            variant="primary"
            className="h-8"
            onPress={async () => {
              try {
                const upstreams = upstream
                  .split(',')
                  .map((s) => s.trim())
                  .filter(Boolean)
                  .map((addr) => ({ addr }))
                await api('/api/v1/streams', {
                  method: 'POST',
                  body: JSON.stringify({ name, listen_port: Number(port), protocol: proto, upstreams, lb_method: lb, enabled: true }),
                })
                setName('')
                toast(t('四层代理已创建', 'Stream proxy saved'))
                void load()
              } catch (e) {
                toast((e as Error).message, true)
              }
            }}
          >
            {t('新增', 'Add')}
          </Button>
        </div>
      )}

      <ViewportCard header={<span className="text-[13px] font-semibold">{t('Nginx 四层 Stream 代理（TCP / UDP / SNI）', 'Nginx L4 Stream Proxies')}</span>}>
        <div className="table-wrap">
        <table className="panel-table">
          <thead>
            <tr>
              <th>{t('名称', 'Name')}</th>
              <th>{t('端口 / 协议', 'Port / Proto')}</th>
              <th>{t('后端', 'Upstreams')}</th>
              <th>{t('调度', 'LB')}</th>
              <th>{t('状态', 'Status')}</th>
              <th className="text-right">{t('操作', 'Actions')}</th>
            </tr>
          </thead>
          <tbody>
            {items.length === 0 ? (
              <tr>
                <td colSpan={6} className="text-center text-[var(--text-subtle)] py-6">
                  {t('暂无四层代理规则', 'No L4 stream proxies yet')}
                </td>
              </tr>
            ) : (
              items.map((it) => (
                <tr key={it.id}>
                  <td className="font-medium">{it.name}</td>
                  <td className="mono text-[12px]">:{it.listen_port} / {it.protocol.toUpperCase()}</td>
                  <td className="mono text-[12px]">{(it.upstreams || []).map((u) => u.addr).join(', ')}</td>
                  <td className="mono text-[12px]">{it.lb_method}</td>
                  <td><StatusDot ok={it.enabled} /> {it.enabled ? t('启用', 'On') : t('停用', 'Off')}</td>
                  <td className="text-right space-x-1">
                    {!isViewer && (
                      <>
                        <Button size="sm" variant="outline" onPress={async () => { await api(`/api/v1/streams/${it.id}/toggle`, { method: 'POST' }); void load() }}>
                          {it.enabled ? t('停用', 'Off') : t('启用', 'On')}
                        </Button>
                        <Button size="sm" variant="danger-soft" onPress={async () => { await api(`/api/v1/streams/${it.id}`, { method: 'DELETE', headers: { 'X-Confirm-Action': 'true' } }); void load() }}>
                          {t('删除', 'Delete')}
                        </Button>
                      </>
                    )}
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
        </div>
      </ViewportCard>
    </div>
  )
}
