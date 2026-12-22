import { useEffect, useState } from 'react'
import { Button, Chip } from '@heroui/react'
import {
  AlertTriangle,
  ExternalLink,
  Globe,
  Lock,
  RefreshCw,
  RotateCw,
  ShieldCheck,
  Sparkles,
  Unlock,
} from 'lucide-react'
import { api, fmtTime, getCached } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroSwitch, HeroTabs } from '../UiPrimitives'
import { QuickHTTPSModal } from '../websites/WebsiteHealthSyncModals'

interface SiteItem {
  id: string
  name: string
  domains: string[]
  site_type: string
  root_dir: string
  proxy_target: string
  https_enabled: boolean
  enabled: boolean
}

interface HealthItem {
  site_id: string
  reachable: boolean
  latency_ms: number
  error?: string
  container_id?: string
  container_name?: string
}

interface CertItem {
  id: string
  primary_domain: string
  source: string
  issuer: string
  not_after: number
  auto_renew?: boolean
  renew_status: string
  renew_error?: string
}

interface DNSAcc {
  id: string
  name: string
  provider: string
}

export function MobileWebsitesScreen({
  activeNodeId,
  isViewer,
  onAskAI,
  toast,
}: {
  activeNodeId: string
  isViewer: boolean
  onAskAI?: (prompt: string) => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const [subTab, setSubTab] = useState<'sites' | 'certs'>('sites')
  const [sites, setSites] = useState<SiteItem[]>(
    () => getCached<{ items?: SiteItem[] }>('/api/v1/websites', activeNodeId)?.items || [],
  )
  const [healthMap, setHealthMap] = useState<Record<string, HealthItem>>({})
  const [certs, setCerts] = useState<CertItem[]>([])
  const [dnsAccounts, setDnsAccounts] = useState<DNSAcc[]>([])
  const [quickHttpsSite, setQuickHttpsSite] = useState<SiteItem | null>(null)

  const load = () => {
    api<{ items?: SiteItem[] }>('/api/v1/websites', { nodeId: activeNodeId, silentError: true })
      .then((res) => setSites(Array.isArray(res?.items) ? res.items : []))
      .catch(() => {})

    api<HealthItem[]>('/api/v1/websites/health', { nodeId: activeNodeId, silentError: true })
      .then((list) => {
        const mp: Record<string, HealthItem> = {}
        for (const it of list || []) {
          if (it.site_id) mp[it.site_id] = it
        }
        setHealthMap(mp)
      })
      .catch(() => {})

    if (!isViewer) {
      api<CertItem[]>('/api/v1/certs', { nodeId: activeNodeId, silentError: true })
        .then((list) => setCerts(list || []))
        .catch(() => {})
      api<DNSAcc[]>('/api/v1/dns/accounts', { nodeId: activeNodeId, silentError: true })
        .then((list) => setDnsAccounts(list || []))
        .catch(() => {})
    }
  }

  useEffect(() => {
    load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [activeNodeId])

  const quickHTTPS = async (s: SiteItem) => {
    if (!s.domains?.length) return
    const res = await api<{ mode: string; primary_domain?: string }>(`/api/v1/websites/${s.id}/quick-https`, {
      method: 'POST',
      nodeId: activeNodeId,
      body: JSON.stringify({ domain: s.domains[0], issue_if_missing: false }),
    })
    if (res.mode === 'bound') {
      toast(t('已自动匹配并绑定证书 {d}', 'Auto-bound cert {d}', { d: res.primary_domain || s.domains[0] }))
      load()
    } else {
      setQuickHttpsSite(s)
    }
  }

  return (
    <div className="space-y-4 pb-4">
      <HeroTabs
        fullWidth
        value={subTab}
        onChange={(k) => setSubTab(k as 'sites' | 'certs')}
        items={[
          { key: 'sites', label: `${t('站点', 'Sites')} (${sites.length})` },
          ...(!isViewer ? [{ key: 'certs', label: `${t('证书', 'Certs')} (${certs.length})` }] : []),
        ]}
      />

      {subTab === 'sites' && (
        <div className="space-y-2.5">
          {sites.length === 0 ? (
            <div className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] px-4 py-12 text-center text-[13.5px] text-[var(--text-subtle)]">
              {t('暂无网站', 'No websites')}
            </div>
          ) : (
            sites.map((s) => {
              const dom = s.domains?.[0] || s.name
              const url = s.domains?.[0] ? `${s.https_enabled ? 'https' : 'http'}://${s.domains[0]}` : ''
              const health = healthMap[s.id]
              const down = s.enabled && s.site_type === 'reverse_proxy' && health && !health.reachable

              return (
                <div
                  key={s.id}
                  className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] p-4 space-y-3"
                >
                  <div className="flex items-start justify-between gap-3">
                    <div className="flex items-center gap-3 min-w-0">
                      <span className="w-9 h-9 rounded-xl bg-[var(--surface-2)] flex items-center justify-center shrink-0">
                        <Globe className="w-4 h-4 text-[var(--text-muted)]" />
                      </span>
                      <div className="min-w-0">
                        <div className="text-[15px] font-semibold truncate">{dom}</div>
                        <div className="text-[11.5px] mono text-[var(--text-subtle)] truncate">
                          {s.site_type === 'static' ? s.root_dir : s.proxy_target}
                        </div>
                      </div>
                    </div>
                    {!isViewer && (
                      <HeroSwitch
                        ariaLabel={`${t('启用站点', 'Enable site')} ${dom}`}
                        checked={s.enabled}
                        onChange={async (v) => {
                          await api(`/api/v1/websites/${s.id}/toggle`, {
                            method: 'POST',
                            nodeId: activeNodeId,
                            body: JSON.stringify({ enabled: v }),
                          })
                          toast(v ? t('已启用 {d}', 'Enabled {d}', { d: dom }) : t('已停用 {d}', 'Disabled {d}', { d: dom }))
                          load()
                        }}
                      />
                    )}
                  </div>

                  <div className="flex flex-wrap items-center gap-1.5">
                    <Chip size="sm" variant="soft" color={s.https_enabled ? 'success' : 'warning'} className="h-5 text-[11px]">
                      {s.https_enabled ? <Lock className="w-3 h-3 mr-0.5" /> : <Unlock className="w-3 h-3 mr-0.5" />}
                      {s.https_enabled ? 'HTTPS' : 'HTTP'}
                    </Chip>
                    {down && (
                      <Chip size="sm" variant="soft" color="warning" className="h-5 text-[11px]">
                        <AlertTriangle className="w-3 h-3 mr-0.5" />
                        {t('上游不可达', 'Upstream Down')}
                      </Chip>
                    )}
                    {health?.reachable && (
                      <span className="text-[11px] mono text-[var(--text-subtle)]">{health.latency_ms}ms</span>
                    )}
                  </div>

                  <div className="flex flex-wrap items-center gap-2 pt-2 border-t border-[var(--border)]">
                    {url && (
                      <a
                        href={url}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="h-10 px-3.5 rounded-xl bg-[var(--surface-2)] text-[13px] font-medium inline-flex items-center gap-1.5"
                      >
                        {t('打开网站', 'Open')}
                        <ExternalLink className="w-3.5 h-3.5" />
                      </a>
                    )}
                    {!isViewer && !s.https_enabled && (
                      <Button size="sm" variant="primary" className="h-10 px-3.5 rounded-xl" onPress={() => quickHTTPS(s)}>
                        <ShieldCheck className="w-3.5 h-3.5" />
                        {t('开启 HTTPS', 'Enable HTTPS')}
                      </Button>
                    )}
                    {!isViewer && down && health?.container_id && (
                      <Button
                        size="sm"
                        variant="outline"
                        className="h-10 px-3.5 rounded-xl"
                        onPress={async () => {
                          await api(`/api/v1/docker/containers/${encodeURIComponent(health.container_id!)}/restart`, {
                            method: 'POST',
                            nodeId: activeNodeId,
                          })
                          toast(t('已重启关联容器', 'Restarted container'))
                          setTimeout(load, 1200)
                        }}
                      >
                        <RotateCw className="w-3.5 h-3.5" />
                        {t('重启容器', 'Restart')}
                      </Button>
                    )}
                    {!isViewer && down && onAskAI && (
                      <Button
                        size="sm"
                        variant="outline"
                        className="h-10 px-3.5 rounded-xl"
                        onPress={() =>
                          onAskAI(
                            t(
                              `网站 ${dom} 反代上游 ${s.proxy_target} 不可达，请帮我排查 502 原因。`,
                              `Site ${dom} upstream ${s.proxy_target} is unreachable. Diagnose 502.`,
                            ),
                          )
                        }
                      >
                        <Sparkles className="w-3.5 h-3.5" />
                        {t('AI 排查', 'AI Fix')}
                      </Button>
                    )}
                  </div>
                </div>
              )
            })
          )}
        </div>
      )}

      {subTab === 'certs' && !isViewer && (
        <div className="space-y-2.5">
          {certs.length === 0 ? (
            <div className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] px-4 py-12 text-center text-[13.5px] text-[var(--text-subtle)]">
              {t('暂无证书', 'No certificates')}
            </div>
          ) : (
            certs.map((c) => {
              const hasExp = c.not_after > 0
              const msLeft = hasExp ? c.not_after * 1000 - Date.now() : 0
              const expired = hasExp && msLeft <= 0
              const daysLeft = hasExp ? Math.ceil(msLeft / 86400000) : 0
              return (
                <div
                  key={c.id}
                  className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] p-4 space-y-3"
                >
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0">
                      <div className="text-[15px] font-semibold mono truncate">{c.primary_domain}</div>
                      <div className="text-[11.5px] text-[var(--text-subtle)] mono mt-0.5">
                        {c.source} · {c.issuer}
                      </div>
                    </div>
                    {hasExp && (
                      <Chip
                        size="sm"
                        variant="soft"
                        color={expired ? 'danger' : daysLeft <= 7 ? 'warning' : 'success'}
                        className="h-5 text-[11px] shrink-0"
                      >
                        {expired ? t('已过期', 'Expired') : t('剩 {d} 天', '{d}d left', { d: daysLeft })}
                      </Chip>
                    )}
                  </div>

                  {hasExp && (
                    <div className="text-[12px] mono text-[var(--text-muted)]">
                      {t('到期', 'Expires')}: {fmtTime(c.not_after)}
                    </div>
                  )}

                  {c.source === 'acme' && (
                    <div className="flex items-center justify-between gap-2 pt-2 border-t border-[var(--border)]">
                      <HeroSwitch
                        ariaLabel={`${t('自动续签', 'Auto-renew')} ${c.primary_domain}`}
                        checked={Boolean(c.auto_renew)}
                        label={t('倒数 7 天自动续签', 'Auto-renew (7d)')}
                        onChange={async (v) => {
                          await api(`/api/v1/certs/${c.id}/auto-renew`, {
                            method: 'PUT',
                            nodeId: activeNodeId,
                            body: JSON.stringify({ auto_renew: v }),
                          })
                          setCerts((prev) => prev.map((it) => (it.id === c.id ? { ...it, auto_renew: v } : it)))
                          toast(v ? t('已开启到期前 7 天自动续签', 'Enabled 7d auto-renew') : t('已关闭自动续签', 'Disabled auto-renew'))
                        }}
                      />
                      <Button
                        size="sm"
                        variant="outline"
                        className="h-10 px-3.5 rounded-xl"
                        onPress={async () => {
                          await api(`/api/v1/certs/${c.id}/renew`, { method: 'POST', nodeId: activeNodeId })
                          toast(t('已提交续签任务', 'Renewal started'))
                        }}
                      >
                        <RefreshCw className="w-3.5 h-3.5" />
                        {t('续签', 'Renew')}
                      </Button>
                    </div>
                  )}
                </div>
              )
            })
          )}
        </div>
      )}

      {quickHttpsSite && (
        <QuickHTTPSModal
          site={quickHttpsSite}
          dnsAccounts={dnsAccounts}
          onClose={() => setQuickHttpsSite(null)}
          onDone={load}
          toast={toast}
        />
      )}
    </div>
  )
}
