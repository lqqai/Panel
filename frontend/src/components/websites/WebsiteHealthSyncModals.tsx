import { useEffect, useState } from 'react'
import { Button, Chip, Input, Label } from '@heroui/react'
import { FolderSearch, Import, ShieldCheck } from 'lucide-react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroCheckbox, HeroSelect, Modal, StatusDot } from '../UiPrimitives'

export interface DiscoveredSiteItem {
  vhost_path: string
  name: string
  domains: string[]
  site_type: string
  proxy_target: string
  root_dir: string
  https_enabled: boolean
  listen_port: number
  managed: boolean
}

export function DiscoverSitesModal({
  onClose,
  onAdopted,
  toast,
}: {
  onClose: () => void
  onAdopted: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const [items, setItems] = useState<DiscoveredSiteItem[]>([])
  const [loading, setLoading] = useState(true)
  const [adopting, setAdopting] = useState('')

  const scan = async () => {
    setLoading(true)
    try {
      const res = await api<DiscoveredSiteItem[]>('/api/v1/websites/discovered')
      setItems(res || [])
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    scan()
  }, [])

  const adopt = async (it: DiscoveredSiteItem) => {
    setAdopting(it.vhost_path)
    try {
      await api('/api/v1/websites/adopt', {
        method: 'POST',
        body: JSON.stringify({ vhost_path: it.vhost_path }),
      })
      toast(t('已纳管站点 {name}（保留原配置文件不变）', 'Adopted {name} (file preserved)', { name: it.name }))
      setItems((prev) => prev.map((x) => (x.vhost_path === it.vhost_path ? { ...x, managed: true } : x)))
      onAdopted()
    } finally {
      setAdopting('')
    }
  }

  return (
    <Modal title={t('扫描并纳管已有 Nginx 站点', 'Scan & Adopt Existing Nginx Sites')} onClose={onClose} widthClass="max-w-2xl">
      <div className="space-y-3">
        <div className="flex items-center justify-between gap-2 text-[12px] text-[var(--text-muted)]">
          <span>
            {t(
              '自动扫描 /etc/nginx/conf.d、sites-enabled 与 OpenResty conf.d 中的已有配置，纳管后不覆盖原文件。',
              'Scans standard Nginx/OpenResty config directories without overwriting existing files.',
            )}
          </span>
          <Button size="sm" variant="outline" isDisabled={loading} onPress={scan}>
            <FolderSearch className="w-3.5 h-3.5" />
            {t('重新扫描', 'Rescan')}
          </Button>
        </div>

        {loading ? (
          <div className="py-10 text-center text-[12px] text-[var(--text-subtle)]">{t('正在扫描...', 'Scanning...')}</div>
        ) : items.length === 0 ? (
          <div className="py-10 text-center text-[12px] text-[var(--text-subtle)]">
            {t('未检测到可纳管的外部 Nginx 配置', 'No unmanaged Nginx site configs found')}
          </div>
        ) : (
          <div className="space-y-2 max-h-[55vh] overflow-y-auto">
            {items.map((it) => (
              <div
                key={it.vhost_path}
                className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/60 p-3 flex flex-wrap items-center justify-between gap-3 text-[12px]"
              >
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <StatusDot ok={it.managed} />
                    <span className="font-semibold mono">{it.name}</span>
                    {it.https_enabled && (
                      <Chip size="sm" variant="soft" color="success" className="text-[10.5px] h-5">
                        HTTPS
                      </Chip>
                    )}
                    <Chip size="sm" variant="soft" className="text-[10.5px] h-5 mono">
                      {it.site_type === 'reverse_proxy' ? it.proxy_target || 'proxy' : it.root_dir || 'static'}
                    </Chip>
                  </div>
                  <div className="mono text-[11px] text-[var(--text-subtle)] truncate">{it.vhost_path}</div>
                </div>
                {it.managed ? (
                  <Chip size="sm" variant="soft" color="success" className="text-[11px]">
                    {t('已纳管', 'Managed')}
                  </Chip>
                ) : (
                  <Button
                    size="sm"
                    variant="primary"
                    isDisabled={adopting === it.vhost_path}
                    onPress={() => adopt(it)}
                  >
                    <Import className="w-3.5 h-3.5" />
                    {t('一键纳管', 'Adopt')}
                  </Button>
                )}
              </div>
            ))}
          </div>
        )}
      </div>
    </Modal>
  )
}

export function CertSyncNodesModal({
  cert,
  nodes,
  onClose,
  onSaved,
  toast,
}: {
  cert: { id: string; primary_domain: string; sync_nodes?: string[] }
  nodes: { id: string; name: string; status: string; is_local?: boolean }[]
  onClose: () => void
  onSaved: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const remoteNodes = nodes.filter((n) => !n.is_local)
  const initial = cert.sync_nodes || []
  const [syncAll, setSyncAll] = useState(initial.includes('*'))
  const [selected, setSelected] = useState<string[]>(initial.filter((x) => x !== '*'))
  const [syncNow, setSyncNow] = useState(true)
  const [saving, setSaving] = useState(false)

  const toggleNode = (id: string, checked: boolean) => {
    setSelected((prev) => (checked ? Array.from(new Set([...prev, id])) : prev.filter((x) => x !== id)))
  }

  const save = async () => {
    setSaving(true)
    try {
      const sync_nodes = syncAll ? ['*'] : selected
      const res = await api<{ synced: number }>(`/api/v1/certs/${cert.id}/sync-nodes`, {
        method: 'PUT',
        nodeId: 'local',
        body: JSON.stringify({ sync_nodes, sync_now: syncNow }),
      })
      toast(
        syncNow
          ? t('已保存策略并同步至 {n} 台在线节点', 'Policy saved & synced to {n} online node(s)', { n: res?.synced ?? 0 })
          : t('多节点自动分发策略已保存', 'Multi-node sync policy saved'),
      )
      onSaved()
      onClose()
    } finally {
      setSaving(false)
    }
  }

  return (
    <Modal title={`${t('多节点自动同步分发', 'Multi-Node Cert Sync')} · ${cert.primary_domain}`} onClose={onClose} widthClass="max-w-lg">
      <div className="space-y-4">
        <p className="text-[12px] text-[var(--text-muted)] leading-relaxed">
          {t(
            '配置后，每次倒数 7 天自动续签完成或节点重连时，主控将自动推送最新证书并热重载 Nginx/OpenResty。',
            'Automatically pushes renewed certificates and reloads Nginx/OpenResty across selected nodes.',
          )}
        </p>

        <HeroCheckbox
          checked={syncAll}
          onChange={setSyncAll}
          label={t('自动同步到全部在线节点 (*)', 'Sync to all online nodes (*)')}
        />

        {!syncAll && (
          <div className="space-y-2 rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/50 p-3 max-h-52 overflow-y-auto">
            {remoteNodes.length === 0 ? (
              <div className="text-[12px] text-[var(--text-subtle)]">{t('暂无远程节点', 'No remote nodes')}</div>
            ) : (
              remoteNodes.map((n) => (
                <div key={n.id} className="flex items-center justify-between gap-2">
                  <HeroCheckbox
                    checked={selected.includes(n.id)}
                    onChange={(v) => toggleNode(n.id, v)}
                    label={
                      <span className="inline-flex items-center gap-1.5 text-[12.5px]">
                        <StatusDot ok={n.status === 'online'} />
                        <span>{n.name}</span>
                      </span>
                    }
                  />
                  <span className="mono text-[11px] text-[var(--text-subtle)]">{n.status}</span>
                </div>
              ))
            )}
          </div>
        )}

        <HeroCheckbox
          checked={syncNow}
          onChange={setSyncNow}
          label={t('保存后立即同步一次到在线节点', 'Push immediately after saving')}
        />

        <div className="flex justify-end gap-2 pt-2 border-t border-[var(--border)]">
          <Button size="sm" variant="outline" onPress={onClose}>
            {t('取消', 'Cancel')}
          </Button>
          <Button size="sm" variant="primary" isDisabled={saving} onPress={save}>
            {saving ? t('同步中...', 'Syncing...') : t('保存策略', 'Save Policy')}
          </Button>
        </div>
      </div>
    </Modal>
  )
}

export function QuickHTTPSModal({
  site,
  dnsAccounts,
  onClose,
  onDone,
  toast,
}: {
  site: { id: string; name: string; domains: string[] }
  dnsAccounts: { id: string; name: string; provider: string }[]
  onClose: () => void
  onDone: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const domain = site.domains?.[0] || site.name
  const [chal, setChal] = useState<'http-01' | 'dns-01'>(dnsAccounts.length > 0 ? 'dns-01' : 'http-01')
  const [dnsId, setDnsId] = useState(dnsAccounts[0]?.id || '')
  const [email, setEmail] = useState('')
  const [submitting, setSubmitting] = useState(false)

  const submit = async () => {
    setSubmitting(true)
    try {
      const res = await api<{ mode: string; primary_domain?: string }>(`/api/v1/websites/${site.id}/quick-https`, {
        method: 'POST',
        body: JSON.stringify({
          domain,
          issue_if_missing: true,
          challenge_type: chal,
          dns_account_id: chal === 'dns-01' ? dnsId : '',
          email: email.trim(),
        }),
      })
      if (res.mode === 'bound') {
        toast(t('已自动匹配并绑定证书 {d}', 'Auto-matched and bound {d}', { d: res.primary_domain || domain }))
      } else {
        toast(t('已发起一键签发并自动绑定 HTTPS 任务，请查看任务抽屉', 'Started ACME issue + auto-bind task'))
      }
      onDone()
      onClose()
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Modal title={`${t('一键开启 HTTPS', 'Quick Enable HTTPS')} · ${domain}`} onClose={onClose} widthClass="max-w-md">
      <div className="space-y-3.5">
        <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/70 p-3 text-[12px] text-[var(--text-muted)] leading-relaxed flex items-start gap-2">
          <ShieldCheck className="w-4 h-4 shrink-0 mt-0.5 text-emerald-500" />
          <span>
            {t(
              '未检测到匹配的现有/泛域名证书。选择验证方式后将自动申请、绑定到本站点并开启强制 HTTPS，且到期前 7 天自动续签。',
              'No matching certificate found. Select a challenge method to issue, bind, enable force-HTTPS, and auto-renew 7 days before expiry.',
            )}
          </span>
        </div>

        <div className="space-y-1.5">
          <Label className="text-[12px] font-medium block">{t('验证方式', 'Challenge')}</Label>
          <HeroSelect
            value={chal}
            onChange={(v) => setChal(v as 'http-01' | 'dns-01')}
            options={[
              { value: 'dns-01', label: t('DNS-01（推荐，无需开放 80）', 'DNS-01 (Recommended)') },
              { value: 'http-01', label: t('HTTP-01（需域名已解析且放行 80）', 'HTTP-01 (Requires port 80)') },
            ]}
          />
        </div>

        {chal === 'dns-01' && (
          <div className="space-y-1.5">
            <Label className="text-[12px] font-medium block">{t('DNS API 账号', 'DNS Account')}</Label>
            <HeroSelect
              value={dnsId || '__none__'}
              onChange={(v) => setDnsId(v === '__none__' ? '' : v)}
              options={[
                { value: '__none__', label: t('请选择...', 'Select...') },
                ...dnsAccounts.map((d) => ({ value: d.id, label: `${d.name} (${d.provider})` })),
              ]}
            />
          </div>
        )}

        <div className="space-y-1.5">
          <Label className="text-[12px] font-medium block">{t('联系邮箱（可选）', 'Email (optional)')}</Label>
          <Input className="mono h-9 w-full" placeholder="ops@example.com" value={email} onChange={(e) => setEmail(e.target.value)} />
        </div>

        <div className="flex justify-end gap-2 pt-2 border-t border-[var(--border)]">
          <Button size="sm" variant="outline" onPress={onClose}>
            {t('取消', 'Cancel')}
          </Button>
          <Button size="sm" variant="primary" isDisabled={submitting || (chal === 'dns-01' && !dnsId)} onPress={submit}>
            {submitting ? t('处理中...', 'Working...') : t('立即签发并开启 HTTPS', 'Issue & Enable HTTPS')}
          </Button>
        </div>
      </div>
    </Modal>
  )
}
