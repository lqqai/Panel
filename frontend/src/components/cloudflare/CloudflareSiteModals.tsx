import { useEffect, useState } from 'react'
import { Button, Chip, Input, Label, Spinner } from '@heroui/react'
import { api, getActiveNodeId } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroCheckbox, HeroSelect, Modal } from '../UiPrimitives'
import { defaultServiceURL, matchZoneForHostname } from './cfHelpers'
import type { CFAccount, CFExposeResult, CFPurgeResult, CFTunnelView, CFZone } from './cfTypes'

export interface CFSiteTarget {
  id: string
  name: string
  domains: string[]
  proxy_target?: string
  https_enabled?: boolean
}

export function CloudflareExposeModal({
  site,
  onClose,
  toast,
}: {
  site: CFSiteTarget
  onClose: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const [accounts, setAccounts] = useState<CFAccount[]>([])
  const [accountId, setAccountId] = useState('')
  const [tunnels, setTunnels] = useState<CFTunnelView[]>([])
  const [tunnelMode, setTunnelMode] = useState<'new' | 'existing'>('new')
  const [tunnelId, setTunnelId] = useState('')
  const [tunnelName, setTunnelName] = useState(() => `site-${site.name}`.replace(/[^a-zA-Z0-9_-]/g, '-').slice(0, 48))
  const [hostname, setHostname] = useState(site.domains?.[0] || '')
  const [service, setService] = useState(() => defaultServiceURL(site.proxy_target, Boolean(site.https_enabled)))
  const [deploy, setDeploy] = useState(true)
  const [method, setMethod] = useState<'docker' | 'systemd'>('docker')
  const [overwriteDNS, setOverwriteDNS] = useState(false)
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<CFExposeResult | null>(null)

  useEffect(() => {
    api<CFAccount[]>('/api/v1/cloudflare/accounts', { nodeId: 'local', silentError: true })
      .then((list) => {
        const arr = Array.isArray(list) ? list : []
        setAccounts(arr)
        if (arr[0]?.id) setAccountId(arr[0].id)
      })
      .catch(() => {})
  }, [])

  useEffect(() => {
    if (!accountId) return
    api<CFTunnelView[]>(`/api/v1/cloudflare/accounts/${encodeURIComponent(accountId)}/tunnels`, { nodeId: 'local', silentError: true })
      .then((list) => {
        const arr = Array.isArray(list) ? list : []
        setTunnels(arr)
        if (arr.length > 0) {
          setTunnelId(arr[0].id)
          setTunnelMode('existing')
        } else {
          setTunnelMode('new')
        }
      })
      .catch(() => setTunnels([]))
  }, [accountId])

  const submit = async (forceOverwrite = overwriteDNS) => {
    if (!accountId) {
      toast(t('请先在「网络 → Cloudflare」添加账号', 'Add a Cloudflare account under Network → Cloudflare first'), true)
      return
    }
    if (!hostname.trim() || !service.trim()) {
      toast(t('请填写公开域名和回源服务地址', 'Hostname and service URL are required'), true)
      return
    }
    setBusy(true)
    try {
      const payload: Record<string, unknown> = {
        hostname: hostname.trim(),
        service: service.trim(),
        node_id: getActiveNodeId() || 'local',
        deploy,
        method,
        overwrite_dns: forceOverwrite,
      }
      if (tunnelMode === 'existing' && tunnelId) payload.tunnel_id = tunnelId
      else payload.tunnel_name = tunnelName.trim() || `site-${site.name}`

      const res = await api<CFExposeResult>(`/api/v1/cloudflare/accounts/${encodeURIComponent(accountId)}/expose`, {
        method: 'POST',
        confirm: true,
        nodeId: 'local',
        body: JSON.stringify(payload),
      })
      setResult(res)
      if (res.hostname?.dns_conflict) {
        toast(t('路由已配置，但存在同名 DNS 冲突', 'Ingress configured, DNS conflict detected'), true)
      } else {
        toast(t('已通过 Cloudflare Tunnel 暴露 {url}', 'Exposed via Tunnel: {url}', { url: res.url }))
      }
    } catch {
      // handled
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal title={`${t('通过 Cloudflare Tunnel 暴露', 'Expose via Cloudflare Tunnel')} · ${site.name}`} onClose={() => !busy && onClose()} widthClass="max-w-lg">
      <div className="space-y-3">
        {accounts.length === 0 ? (
          <p className="text-[12.5px] text-[var(--text-muted)]">
            {t('尚未配置 Cloudflare 账号。请先前往「网络 → Cloudflare」添加 API Token。', 'No Cloudflare account configured. Add an API token under Network → Cloudflare first.')}
          </p>
        ) : (
          <>
            <div className="space-y-1">
              <Label>{t('Cloudflare 账号', 'Cloudflare Account')}</Label>
              <HeroSelect value={accountId} onChange={setAccountId} options={accounts.map((a) => ({ value: a.id, label: `${a.name} (${a.token_hint})` }))} />
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
              <div className="space-y-1">
                <Label>{t('Tunnel 来源', 'Tunnel Mode')}</Label>
                <HeroSelect
                  value={tunnelMode}
                  onChange={(v) => setTunnelMode(v === 'existing' ? 'existing' : 'new')}
                  options={[
                    ...(tunnels.length > 0 ? [{ value: 'existing', label: t('复用已有 Tunnel', 'Existing Tunnel') }] : []),
                    { value: 'new', label: t('自动新建 Tunnel', 'Create New Tunnel') },
                  ]}
                />
              </div>
              <div className="space-y-1">
                <Label>{tunnelMode === 'existing' ? t('选择 Tunnel', 'Select Tunnel') : t('新 Tunnel 名称', 'New Tunnel Name')}</Label>
                {tunnelMode === 'existing' ? (
                  <HeroSelect value={tunnelId} onChange={setTunnelId} options={tunnels.map((tn) => ({ value: tn.id, label: `${tn.name} (${tn.status})` }))} />
                ) : (
                  <Input value={tunnelName} onChange={(e) => setTunnelName(e.target.value)} className="w-full" />
                )}
              </div>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
              <div className="space-y-1">
                <Label>{t('公开域名', 'Public Hostname')}</Label>
                <Input value={hostname} onChange={(e) => setHostname(e.target.value)} className="mono w-full" />
              </div>
              <div className="space-y-1">
                <Label>{t('本地服务地址', 'Local Service URL')}</Label>
                <Input value={service} onChange={(e) => setService(e.target.value)} className="mono w-full" />
              </div>
            </div>
            <div className="flex flex-wrap items-center gap-4">
              <HeroCheckbox
                checked={deploy}
                onChange={setDeploy}
                label={<span className="text-[12px]">{t('在当前节点部署 cloudflared', 'Deploy cloudflared on this node')}</span>}
              />
              {deploy && (
                <HeroSelect
                  className="w-36"
                  value={method}
                  onChange={(v) => setMethod(v === 'systemd' ? 'systemd' : 'docker')}
                  options={[
                    { value: 'docker', label: 'Docker' },
                    { value: 'systemd', label: 'systemd' },
                  ]}
                />
              )}
            </div>
            <HeroCheckbox
              checked={overwriteDNS}
              onChange={setOverwriteDNS}
              label={<span className="text-[12px]">{t('如存在同名 DNS 记录则自动覆盖为橙云 CNAME', 'Overwrite conflicting DNS record with proxied CNAME')}</span>}
            />

            {result && (
              <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)] p-3 space-y-2 text-[12px]">
                <div className="flex flex-wrap items-center gap-1.5">
                  {(result.steps || []).map((st) => (
                    <Chip key={st} size="sm" variant="soft" color="success" className="px-1.5 mono text-[10px]">
                      {st}
                    </Chip>
                  ))}
                </div>
                <div className="mono text-[11.5px]">{result.url}</div>
                {result.hostname?.dns_conflict && (
                  <div className="flex flex-wrap items-center justify-between gap-2 pt-1 text-[11.5px]">
                    <span className="text-amber-600 dark:text-amber-400">{result.hostname.dns_error}</span>
                    <Button size="sm" variant="primary" isDisabled={busy} onPress={() => void submit(true)}>
                      {t('覆盖 DNS 重试', 'Overwrite & Retry')}
                    </Button>
                  </div>
                )}
              </div>
            )}
          </>
        )}

        <div className="flex justify-end gap-2">
          <Button size="sm" variant="outline" isDisabled={busy} onPress={onClose}>{t('关闭', 'Close')}</Button>
          {accounts.length > 0 && (
            <Button size="sm" variant="primary" isDisabled={busy} onPress={() => void submit()}>
              {busy && <Spinner size="sm" color="current" />}
              {t('一键暴露', 'Expose Now')}
            </Button>
          )}
        </div>
      </div>
    </Modal>
  )
}

export function CloudflarePurgeModal({
  site,
  onClose,
  toast,
}: {
  site: CFSiteTarget
  onClose: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const [accounts, setAccounts] = useState<CFAccount[]>([])
  const [accountId, setAccountId] = useState('')
  const [zones, setZones] = useState<CFZone[]>([])
  const [zoneId, setZoneId] = useState('')
  const [scope, setScope] = useState<'hosts' | 'everything'>('hosts')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    api<CFAccount[]>('/api/v1/cloudflare/accounts', { nodeId: 'local', silentError: true })
      .then((list) => {
        const arr = Array.isArray(list) ? list : []
        setAccounts(arr)
        if (arr[0]?.id) setAccountId(arr[0].id)
      })
      .catch(() => {})
  }, [])

  useEffect(() => {
    if (!accountId) return
    api<CFZone[]>(`/api/v1/cloudflare/accounts/${encodeURIComponent(accountId)}/zones`, { nodeId: 'local', silentError: true })
      .then((list) => {
        const arr = Array.isArray(list) ? list : []
        setZones(arr)
        const matched = matchZoneForHostname(arr, site.domains?.[0] || '')
        setZoneId(matched?.id || arr[0]?.id || '')
      })
      .catch(() => setZones([]))
  }, [accountId, site.domains])

  const purge = async () => {
    if (!accountId || !zoneId) return
    setBusy(true)
    try {
      const payload = scope === 'everything' ? { everything: true } : { hosts: site.domains }
      const res = await api<CFPurgeResult>(
        `/api/v1/cloudflare/accounts/${encodeURIComponent(accountId)}/zones/${encodeURIComponent(zoneId)}/purge`,
        { method: 'POST', confirm: true, nodeId: 'local', body: JSON.stringify(payload) },
      )
      toast(t('已提交缓存清除（{n} 项）', 'Cache purge requested ({n})', { n: res.items || 1 }))
      onClose()
    } catch {
      // handled
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal title={`${t('清除 Cloudflare 缓存', 'Purge Cloudflare Cache')} · ${site.name}`} onClose={() => !busy && onClose()} widthClass="max-w-md">
      <div className="space-y-3">
        {accounts.length === 0 ? (
          <p className="text-[12.5px] text-[var(--text-muted)]">
            {t('尚未配置 Cloudflare 账号。请先前往「网络 → Cloudflare」添加 API Token。', 'No Cloudflare account configured.')}
          </p>
        ) : (
          <>
            <div className="space-y-1">
              <Label>{t('账号', 'Account')}</Label>
              <HeroSelect value={accountId} onChange={setAccountId} options={accounts.map((a) => ({ value: a.id, label: a.name }))} />
            </div>
            <div className="space-y-1">
              <Label>Zone</Label>
              <HeroSelect value={zoneId} onChange={setZoneId} options={zones.map((z) => ({ value: z.id, label: z.name }))} />
            </div>
            <div className="space-y-1">
              <Label>{t('清除范围', 'Scope')}</Label>
              <HeroSelect
                value={scope}
                onChange={(v) => setScope(v === 'everything' ? 'everything' : 'hosts')}
                options={[
                  { value: 'hosts', label: t('仅当前站点域名', 'Only site domains') },
                  { value: 'everything', label: t('整个 Zone 全部缓存', 'Purge entire zone') },
                ]}
              />
            </div>
            {scope === 'hosts' && (
              <div className="mono text-[11px] text-[var(--text-muted)] break-all">{(site.domains || []).join(', ')}</div>
            )}
          </>
        )}
        <div className="flex justify-end gap-2">
          <Button size="sm" variant="outline" isDisabled={busy} onPress={onClose}>{t('取消', 'Cancel')}</Button>
          {accounts.length > 0 && (
            <Button size="sm" variant="primary" isDisabled={busy || !zoneId} onPress={() => void purge()}>
              {busy && <Spinner size="sm" color="current" />}
              {t('立即清除', 'Purge')}
            </Button>
          )}
        </div>
      </div>
    </Modal>
  )
}
