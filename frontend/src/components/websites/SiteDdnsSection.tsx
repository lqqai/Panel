import { Button, Input } from '@heroui/react'
import { api, fmtTime } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroSelect, HeroSwitch, Modal, StatusDot, ViewportCard } from '../UiPrimitives'

export interface DDNSTaskItem {
  id: string
  name: string
  dns_account_id: string
  domain: string
  record_name: string
  record_type: 'A' | 'AAAA'
  ip_source: string
  interval_sec: number
  ttl: number
  proxied: boolean
  enabled: boolean
  last_ip: string
  last_status: string
  last_error: string
  last_run_at: number
}

export interface DDNSAccountRef {
  id: string
  name: string
  provider: string
}

export function SiteDdnsTab({
  ddnsList,
  dnsAccounts,
  toast,
  confirm,
  onReload,
  onEdit,
}: {
  ddnsList: DDNSTaskItem[]
  dnsAccounts: DDNSAccountRef[]
  toast: (m: string, err?: boolean) => void
  confirm: (opts: { title: string; message: string; danger?: boolean; onConfirm: () => Promise<void> | void }) => void
  onReload: () => void
  onEdit: (d: DDNSTaskItem) => void
}) {
  const { t } = useI18n()
  return (
    <ViewportCard>
      <div className="table-wrap">
        <table className="panel-table">
          <thead>
            <tr>
              <th>{t('名称')}</th>
              <th>{t('域名记录', 'Record')}</th>
              <th>{t('类型')}</th>
              <th>{t('IP 来源', 'IP Source')}</th>
              <th>{t('最近 IP', 'Last IP')}</th>
              <th>{t('周期', 'Interval')}</th>
              <th>{t('状态')}</th>
              <th>{t('最近同步', 'Last Sync')}</th>
              <th className="text-right">{t('操作')}</th>
            </tr>
          </thead>
          <tbody>
            {ddnsList.length === 0 && (
              <tr>
                <td colSpan={9} className="text-center text-[var(--text-subtle)] py-12">
                  {dnsAccounts.length === 0
                    ? t('请先在「DNS 解析与接口」添加 DNS API 凭据', 'Add a DNS provider account in DNS tab first')
                    : t('暂无 DDNS 动态域名任务', 'No DDNS tasks yet')}
                </td>
              </tr>
            )}
            {ddnsList.map((d) => (
              <tr key={d.id}>
                <td className="font-medium">{d.name}</td>
                <td className="mono">{d.record_name === '@' ? d.domain : `${d.record_name}.${d.domain}`}</td>
                <td className="mono">{d.record_type}</td>
                <td className="mono text-[var(--text-muted)]">{d.ip_source}</td>
                <td className="mono">{d.last_ip || '-'}</td>
                <td className="mono">{d.interval_sec}s</td>
                <td className="mono" title={d.last_error || ''}>
                  <StatusDot ok={d.enabled && d.last_status === 'ok'} warn={d.enabled && d.last_status === 'error'} />{' '}
                  {!d.enabled ? t('已暂停', 'Paused') : d.last_status}
                </td>
                <td className="mono text-[var(--text-muted)]">{fmtTime(d.last_run_at)}</td>
                <td className="text-right whitespace-nowrap">
                  <div className="inline-flex items-center gap-1">
                    <Button
                      size="sm"
                      variant="primary"
                      onPress={async () => {
                        const updated = await api<DDNSTaskItem>(`/api/v1/ddns/${d.id}/run`, { method: 'POST', nodeId: 'local' })
                        if (updated.last_status === 'error') {
                          toast(updated.last_error || t('DDNS 同步失败', 'DDNS sync failed'), true)
                        } else {
                          toast(t('DDNS 已同步: {ip}', 'DDNS synced: {ip}', { ip: updated.last_ip }))
                        }
                        onReload()
                      }}
                    >
                      {t('立即同步', 'Sync Now')}
                    </Button>
                    <Button size="sm" variant="outline" onPress={() => onEdit(d)}>
                      {t('编辑', 'Edit')}
                    </Button>
                    <Button
                      size="sm"
                      variant="outline"
                      onPress={async () => {
                        await api(`/api/v1/ddns/${d.id}/toggle`, { method: 'POST', nodeId: 'local' })
                        onReload()
                      }}
                    >
                      {d.enabled ? t('暂停') : t('启用')}
                    </Button>
                    <Button
                      size="sm"
                      variant="outline"
                      onPress={() => {
                        confirm({
                          title: t('删除 DDNS 任务', 'Delete DDNS Task'),
                          message: t('确认删除 DDNS 动态域名任务 {rec}.{dom}？', 'Delete DDNS task {rec}.{dom}?', { rec: d.record_name, dom: d.domain }),
                          danger: true,
                          onConfirm: async () => {
                            await api(`/api/v1/ddns/${d.id}`, { method: 'DELETE', nodeId: 'local' })
                            toast(t('已删除 DDNS 任务', 'DDNS task deleted'))
                            onReload()
                          },
                        })
                      }}
                    >
                      {t('删除')}
                    </Button>
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </ViewportCard>
  )
}

export function SiteDdnsModal({
  editId,
  name,
  accId,
  domain,
  recName,
  recType,
  ipSource,
  interval,
  ttl,
  proxied,
  dnsAccounts,
  setName,
  setAccId,
  setDomain,
  setRecName,
  setRecType,
  setIPSource,
  setInterval,
  setTTL,
  setProxied,
  onClose,
  onSaved,
  toast,
}: {
  editId: string
  name: string
  accId: string
  domain: string
  recName: string
  recType: 'A' | 'AAAA'
  ipSource: string
  interval: string
  ttl: string
  proxied: boolean
  dnsAccounts: DDNSAccountRef[]
  setName: (v: string) => void
  setAccId: (v: string) => void
  setDomain: (v: string) => void
  setRecName: (v: string) => void
  setRecType: (v: 'A' | 'AAAA') => void
  setIPSource: (v: string) => void
  setInterval: (v: string) => void
  setTTL: (v: string) => void
  setProxied: (v: boolean) => void
  onClose: () => void
  onSaved: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  return (
    <Modal title={editId ? t('编辑 DDNS 任务', 'Edit DDNS Task') : t('新建 DDNS 动态域名任务', 'New DDNS Task')} onClose={onClose} widthClass="max-w-md">
      <div className="space-y-3">
        <Input className="h-8 w-full" placeholder={t('任务名称 e.g. 家宽入口', 'Name e.g. Home Gateway')} value={name} onChange={(e) => setName(e.target.value)} />
        <HeroSelect
          value={accId}
          onChange={setAccId}
          options={dnsAccounts.map((a) => ({ value: a.id, label: `${a.name} (${a.provider})` }))}
        />
        <div className="grid grid-cols-2 gap-2">
          <Input className="mono h-8 w-full" placeholder={t('主域名 example.com', 'Domain example.com')} value={domain} onChange={(e) => setDomain(e.target.value)} />
          <Input className="mono h-8 w-full" placeholder={t('主机记录 @ / ddns', 'Subdomain @ / ddns')} value={recName} onChange={(e) => setRecName(e.target.value)} />
        </div>
        <div className="grid grid-cols-2 gap-2">
          <HeroSelect
            value={recType}
            onChange={(v) => {
              const next = v as 'A' | 'AAAA'
              setRecType(next)
              setIPSource(next === 'AAAA' ? 'public_v6' : 'public_v4')
            }}
            options={[
              { value: 'A', label: 'A (IPv4)' },
              { value: 'AAAA', label: 'AAAA (IPv6)' },
            ]}
          />
          <HeroSelect
            value={ipSource}
            onChange={setIPSource}
            options={[
              { value: 'public_v4', label: t('本机公网 IPv4', 'Public IPv4') },
              { value: 'public_v6', label: t('本机公网 IPv6', 'Public IPv6') },
            ]}
          />
        </div>
        <div className="grid grid-cols-2 gap-2">
          <Input type="number" className="mono h-8 w-full" placeholder={t('间隔秒数 (300)', 'Interval sec (300)')} value={interval} onChange={(e) => setInterval(e.target.value)} />
          <Input type="number" className="mono h-8 w-full" placeholder="TTL (600)" value={ttl} onChange={(e) => setTTL(e.target.value)} />
        </div>
        <HeroSwitch checked={proxied} onChange={setProxied} label={t('Cloudflare CDN 代理', 'Cloudflare Proxied')} />
        <Button
          size="sm"
          variant="primary"
          fullWidth
          isDisabled={!name.trim() || !accId || !domain.trim()}
          onPress={async () => {
            await api('/api/v1/ddns', {
              method: 'POST',
              nodeId: 'local',
              body: JSON.stringify({
                id: editId,
                name: name.trim(),
                dns_account_id: accId,
                domain: domain.trim(),
                record_name: recName.trim() || '@',
                record_type: recType,
                ip_source: ipSource,
                interval_sec: Number(interval) || 300,
                ttl: Number(ttl) || 600,
                proxied,
                enabled: true,
              }),
            })
            toast(t('DDNS 任务已保存', 'DDNS task saved'))
            onClose()
            onSaved()
          }}
        >
          {t('保存 DDNS 任务', 'Save DDNS Task')}
        </Button>
      </div>
    </Modal>
  )
}
