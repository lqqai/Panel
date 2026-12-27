import { useEffect, useState } from 'react'
import { Button, Chip, Input, Label, Spinner, TextArea } from '@heroui/react'
import { Globe } from 'lucide-react'
import { api, copyText, fmtTime, getActiveNodeId, getCached } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { StreamProxiesTab } from '../components/websites/StreamProxiesTab'
import { navigateTo, useHashSubTab, useHashTab } from '../lib/nav'
import { useUiMode } from '../lib/uiMode'
import { SimpleWebsitesStudio } from '../components/websites/SimpleWebsitesStudio'
import { AiAnalyzeButton } from '../components/AiAnalyzeButton'
import { EditableSiteOptions, SiteEditModal } from '../components/websites/SiteEditModal'
import { SiteDdnsModal, SiteDdnsTab } from '../components/websites/SiteDdnsSection'
import { WebsiteModals } from '../components/websites/WebsiteModals'
import {
  CertSyncNodesModal,
  DiscoverSitesModal,
  QuickHTTPSModal,
} from '../components/websites/WebsiteHealthSyncModals'
import { CloudflareExposeModal, CloudflarePurgeModal } from '../components/cloudflare/CloudflareSiteModals'
import {
  EmptyBox,
  HeroCheckbox,
  HeroSelect,
  HeroSwitch,
  HeroTabs,
  LoadingCard,
  Modal,
  PageShell,
  PageToolbar,
  StatusDot,
  ViewportCard,
  useConfirmDialog,
} from '../components/UiPrimitives'

interface Site {
  id: string
  name: string
  domains: string[]
  engine: string
  site_type: string
  root_dir: string
  proxy_target: string
  websocket_enabled: boolean
  https_enabled: boolean
  force_https: boolean
  http3_enabled?: boolean
  enabled: boolean
  status: string
  vhost_path?: string
  extra_conf?: string
  extra_conf_path?: string
  conf_customized?: boolean
  options?: EditableSiteOptions
}

interface CertItem {
  id: string
  primary_domain: string
  source: string
  challenge_type: string
  issuer: string
  not_after: number
  auto_renew?: boolean
  renew_status: string
  renew_error?: string
  sync_nodes?: string[]
}

interface WebsiteHealthItem {
  site_id: string
  target: string
  host_port?: number
  reachable: boolean
  latency_ms: number
  error?: string
  container_id?: string
  container_name?: string
  container_state?: string
}

interface DNSAcc {
  id: string
  name: string
  provider: string
  created_at: number
}

interface CatalogVer {
  version: string
  tag: string
  lts?: boolean
}

export function WebsitesView({
  toast,
  role = 'admin',
  onAskAI,
}: {
  toast: (m: string, err?: boolean) => void
  role?: 'admin' | 'viewer'
  onAskAI?: (prompt: string) => void
}) {
  const isViewer = role === 'viewer'
  const { isSimple, setMode } = useUiMode()
  const activeNodes = getCached<{ id: string; public_ip?: string }[]>('/api/v1/nodes', 'local') || []
  const activeNodeIP = activeNodes.find((n) => n.id === (getActiveNodeId() || 'local'))?.public_ip || ''
  const [allowingWebPorts, setAllowingWebPorts] = useState(false)
  const { lang, t } = useI18n()
  const { confirm, confirmDialog } = useConfirmDialog()
  type WebsitesResp = {
    engine_installed: boolean
    engine: string
    version: string
    block_unmatched_domains: boolean
    items: Site[]
  }
  const cachedWS = getCached<WebsitesResp>('/api/v1/websites')
  const cachedCerts = isViewer ? undefined : getCached<CertItem[]>('/api/v1/certs')
  const cachedDNS = isViewer ? undefined : getCached<DNSAcc[]>('/api/v1/dns/accounts')
  const cachedCat = getCached<{ versions: (string | CatalogVer)[] }>('/api/v1/catalog/versions?target=openresty')
  const initVers: CatalogVer[] = (cachedCat?.versions || []).map((v) =>
    typeof v === 'string' ? { version: v, tag: '' } : v,
  )

  const [tab, setTab] = useHashTab<'sites' | 'streams' | 'certs' | 'dns' | 'logs'>('sites', [
    'sites',
    'streams',
    'certs',
    'dns',
    'logs',
  ])
  const [dnsSubTab, setDnsSubTab] = useHashSubTab<'records' | 'ddns'>('records', ['records', 'ddns'])
  const [loaded, setLoaded] = useState(() => Boolean(cachedWS))
  const [engineInstalled, setEngineInstalled] = useState(() => cachedWS?.engine_installed ?? false)
  const [engine, setEngine] = useState(() => cachedWS?.engine ?? '')
  const [engineVer, setEngineVer] = useState(() => cachedWS?.version ?? '')
  const [blockUnmatched, setBlockUnmatched] = useState(() => cachedWS?.block_unmatched_domains ?? true)
  const [sites, setSites] = useState<Site[]>(() => cachedWS?.items || [])
  const [certs, setCerts] = useState<CertItem[]>(() => cachedCerts || [])
  const [dnsAccounts, setDnsAccounts] = useState<DNSAcc[]>(() => cachedDNS || [])
  const [cfExposeSite, setCfExposeSite] = useState<Site | null>(null)
  const [cfPurgeSite, setCfPurgeSite] = useState<Site | null>(null)

  // Site security modal
  const [secSite, setSecSite] = useState<Site | null>(null)
  const [secCfg, setSecCfg] = useState<{
    basic_auth_enabled: boolean
    basic_auth_user: string
    basic_auth_pass: string
    basic_auth_has_pass?: boolean
    ip_mode: 'off' | 'allow' | 'deny'
    ip_list: string[]
    redirect_enabled: boolean
    redirect_target: string
    redirect_code: number
    redirect_keep_uri: boolean
    hotlink_enabled: boolean
    hotlink_domains: string[]
    cache_enabled: boolean
  }>({
    basic_auth_enabled: false,
    basic_auth_user: 'admin',
    basic_auth_pass: '',
    ip_mode: 'off',
    ip_list: [],
    redirect_enabled: false,
    redirect_target: '',
    redirect_code: 301,
    redirect_keep_uri: true,
    hotlink_enabled: false,
    hotlink_domains: [],
    cache_enabled: false,
  })
  const [secIPsText, setSecIPsText] = useState('')
  const [secHotText, setSecHotText] = useState('')

  // Site logs state
  const [logSiteId, setLogSiteId] = useState('')
  const [logKind, setLogKind] = useState<'access' | 'error'>('access')
  const [logGrep, setLogGrep] = useState('')
  const [logText, setLogText] = useState('')
  const [logPath, setLogPath] = useState('')
  const [logStats, setLogStats] = useState<{
    total_requests: number
    status_2xx: number
    status_3xx: number
    status_4xx: number
    status_5xx: number
    total_bytes: number
    top_ips: { key: string; count: number }[]
    top_paths: { key: string; count: number }[]
  } | null>(null)
  const [zipSite, setZipSite] = useState<Site | null>(null)
  const [zipFile, setZipFile] = useState<File | null>(null)
  const [zipClean, setZipClean] = useState(true)
  const [zipUploading, setZipUploading] = useState(false)

  // DNS records management state
  const [selDnsId, setSelDnsId] = useState('')
  const [dnsZones, setDnsZones] = useState<{ id: string; name: string; status: string }[]>([])
  const [selDomain, setSelDomain] = useState('')
  const [dnsRecords, setDnsRecords] = useState<{ id: string; type: string; name: string; value: string; ttl: number; proxied: boolean }[]>([])
  const [recModal, setRecModal] = useState(false)
  const [recType, setRecType] = useState('A')
  const [recName, setRecName] = useState('@')
  const [recVal, setRecVal] = useState('')
  const [recTTL, setRecTTL] = useState('600')
  const [recProxied, setRecProxied] = useState(false)

  // DDNS tasks state
  interface DDNSTask {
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
  const [ddnsList, setDdnsList] = useState<DDNSTask[]>([])
  const [ddnsModal, setDdnsModal] = useState(false)
  const [ddnsEditId, setDdnsEditId] = useState('')
  const [ddnsName, setDdnsName] = useState('')
  const [ddnsAccId, setDdnsAccId] = useState('')
  const [ddnsDomain, setDdnsDomain] = useState('')
  const [ddnsRecName, setDdnsRecName] = useState('@')
  const [ddnsRecType, setDdnsRecType] = useState<'A' | 'AAAA'>('A')
  const [ddnsIPSource, setDdnsIPSource] = useState('public_v4')
  const [ddnsInterval, setDdnsInterval] = useState('300')
  const [ddnsTTL, setDdnsTTL] = useState('600')
  const [ddnsProxied, setDdnsProxied] = useState(false)

  // Installer
  const [installEngineChoice, setInstallEngineChoice] = useState<'openresty' | 'nginx'>('openresty')
  const [versions, setVersions] = useState<CatalogVer[]>(() => initVers)
  const [installVer, setInstallVer] = useState(() => initVers[0]?.version || '')
  const [installing, setInstalling] = useState(false)

  // Create site modal
  const [siteModal, setSiteModal] = useState(false)
  const [sName, setSName] = useState('')
  const [sDomains, setSDomains] = useState('')
  const [sType, setSType] = useState<'reverse_proxy' | 'static'>('reverse_proxy')
  const [sTarget, setSTarget] = useState('http://127.0.0.1:3000')
  const [sRoot, setSRoot] = useState('')
  const [sWS, setSWS] = useState(true)
  const [sPort, setSPort] = useState('80')
  const [sBodySize, setSBodySize] = useState('50m')
  const [sTimeout, setSTimeout] = useState('60')
  const [sIPv6, setSIPv6] = useState(true)
  const [sGzip, setSGzip] = useState(true)
  const [sSecHeaders, setSSecHeaders] = useState(true)
  const [sAutoCert, setSAutoCert] = useState(true)
  const [sForceHTTPS, setSForceHTTPS] = useState(false)
  const [sExtraConf, setSExtraConf] = useState('')
  const [sCustomConf, setSCustomConf] = useState('')
  const [sPreview, setSPreview] = useState<{
    vhost_path: string
    main_conf_path: string
    main_conf_has_include: boolean
    include_directive: string
    extra_conf_path: string
    matched_cert_domain?: string
  } | null>(null)
  const [sPreviewLoading, setSPreviewLoading] = useState(false)
  const [delSite, setDelSite] = useState<Site | null>(null)
  const [uninstallEngineConfirm, setUninstallEngineConfirm] = useState(false)

  // Site Conf Editor & SSL Binding modals
  const [confSite, setConfSite] = useState<Site | null>(null)
  const [confTab, setConfTab] = useState<'main' | 'extra'>('main')
  const [confPath, setConfPath] = useState('')
  const [confText, setConfText] = useState('')
  const [confExtraPath, setConfExtraPath] = useState('')
  const [confExtraText, setConfExtraText] = useState('')
  const [confIncludeDir, setConfIncludeDir] = useState('')
  const [snapsList, setSnapsList] = useState<{ id: string; content: string; created_at: number; created_by: string }[] | null>(null)

  const resetSiteDraft = () => {
    setSName('')
    setSDomains('')
    setSType('reverse_proxy')
    setSTarget('http://127.0.0.1:3000')
    setSRoot('')
    setSWS(true)
    setSPort('80')
    setSBodySize('50m')
    setSTimeout('60')
    setSIPv6(true)
    setSGzip(true)
    setSSecHeaders(true)
    setSAutoCert(true)
    setSForceHTTPS(false)
    setSExtraConf('')
    setSCustomConf('')
    setSPreview(null)
  }

  const buildSiteDraftPayload = () => ({
    name: sName.trim() || sDomains.split(',')[0]?.trim() || '',
    domains: sDomains.split(',').map((x) => x.trim()).filter(Boolean),
    engine: engine || 'openresty',
    site_type: sType,
    proxy_target: sTarget,
    root_dir: sRoot,
    websocket_enabled: sWS,
    force_https: sForceHTTPS,
    extra_conf: sExtraConf,
    conf: sCustomConf,
    options: {
      listen_port: Number(sPort) || 80,
      enable_ipv6: sIPv6,
      client_max_body_size: sBodySize.trim() || '50m',
      enable_gzip: sGzip,
      security_headers: sSecHeaders,
      proxy_timeout_sec: Number(sTimeout) || 60,
      auto_match_cert: sAutoCert,
    },
    enabled: true,
  })

  const [sslSite, setSslSite] = useState<Site | null>(null)
  const [sslCertId, setSslCertId] = useState('')
  const [sslHTTPS, setSslHTTPS] = useState(true)
  const [sslForce, setSslForce] = useState(true)

  // Cert modal (upload + ACME issue)
  const [certModal, setCertModal] = useState(false)
  const [cDomain, setCDomain] = useState('')
  const [cCertPEM, setCCertPEM] = useState('')
  const [cKeyPEM, setCKeyPEM] = useState('')

  const [acmeModal, setAcmeModal] = useState(false)
  const [aDomains, setADomains] = useState('')
  const [aChalType, setAChalType] = useState<'http-01' | 'dns-01'>('http-01')
  const [aNodeId, setANodeId] = useState(() => getActiveNodeId())
  const [aDnsId, setADnsId] = useState('')
  const [aEmail, setAEmail] = useState('')
  const [aAutoRenew, setAAutoRenew] = useState(true)
  const [editSite, setEditSite] = useState<Site | null>(null)
  const [nodes, setNodes] = useState<{ id: string; name: string; status: string; is_local?: boolean }[]>([])
  const [healthMap, setHealthMap] = useState<Record<string, WebsiteHealthItem>>({})
  const [discoverOpen, setDiscoverOpen] = useState(false)
  const [syncCertTarget, setSyncCertTarget] = useState<CertItem | null>(null)
  const [quickHttpsSite, setQuickHttpsSite] = useState<Site | null>(null)

  // DNS modal
  const [dnsModal, setDnsModal] = useState(false)
  const [dName, setDName] = useState('')
  const [dProvider, setDProvider] = useState('cloudflare')
  const [dCreds, setDCreds] = useState('{"api_token":""}')

  const load = async () => {
    try {
      const ws = await api<WebsitesResp>('/api/v1/websites')
      setEngineInstalled(ws.engine_installed)
      setEngine(ws.engine)
      setEngineVer(ws.version)
      setBlockUnmatched(ws.block_unmatched_domains)
      setSites(ws.items || [])
      if (ws.items && ws.items.length > 0 && !logSiteId) {
        setLogSiteId(ws.items[0].id)
      }
      setLoaded(true)

      api<WebsiteHealthItem[]>('/api/v1/websites/health', { silentError: true })
        .then((list) => {
          const mp: Record<string, WebsiteHealthItem> = {}
          for (const it of list || []) {
            if (it.site_id) mp[it.site_id] = it
          }
          setHealthMap(mp)
        })
        .catch(() => {})

      if (!isViewer) {
        api<CertItem[]>('/api/v1/certs', { silentError: true }).then((d) => setCerts(d || [])).catch(() => {})
        api<{ id: string; name: string; status: string; is_local?: boolean }[]>('/api/v1/nodes', { nodeId: 'local', silentError: true }).then((d) => setNodes(d || [])).catch(() => {})
        api<DNSAcc[]>('/api/v1/dns/accounts', { silentError: true }).then((d) => {
          setDnsAccounts(d || [])
          if (d && d.length > 0 && !selDnsId) setSelDnsId(d[0].id)
          if (d && d.length > 0 && !ddnsAccId) setDdnsAccId(d[0].id)
        }).catch(() => {})
        api<DDNSTask[]>('/api/v1/ddns', { nodeId: 'local', silentError: true }).then((d) => setDdnsList(d || [])).catch(() => {})
      }
    } catch (e) {
      setLoaded(true)
      toast(e instanceof Error ? e.message : String(e), true)
    }
  }

  const fetchVersions = async (eng: string, refresh = false) => {
    const res = await api<{ versions: (string | CatalogVer)[] }>(`/api/v1/catalog/versions?target=${eng}${refresh ? '&refresh=1' : ''}`)
    const list: CatalogVer[] = (res.versions || []).map((v) =>
      typeof v === 'string' ? { version: v, tag: '' } : v,
    )
    setVersions(list)
    if (list[0]) setInstallVer(list[0].version)
  }

  useEffect(() => {
    if (isViewer && (tab === 'certs' || tab === 'dns')) {
      setTab('sites')
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isViewer, tab])

  useEffect(() => {
    load()
    fetchVersions('openresty')
    const onNode = () => load()
    const onTaskDone = () => {
      setInstalling(false)
      load()
    }
    window.addEventListener('panel:node-changed', onNode)
    window.addEventListener('panel:task-finished', onTaskDone)
    return () => {
      window.removeEventListener('panel:node-changed', onNode)
      window.removeEventListener('panel:task-finished', onTaskDone)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  return (
    <PageShell>
      {isSimple && tab !== 'certs' && tab !== 'logs' ? (
        <SimpleWebsitesStudio
          engineInstalled={engineInstalled}
          sites={sites}
          publicIP={activeNodeIP}
          isViewer={isViewer}
          installingEngine={installing}
          onInstallEngine={async () => {
            setInstalling(true)
            try {
              await api('/api/v1/websites/engine/install', {
                method: 'POST',
                body: JSON.stringify({ engine: 'openresty', version: installVer || '' }),
              })
              toast(t('已发起建站服务安装任务', 'Web engine install started'))
            } catch {
              setInstalling(false)
            }
          }}
          onToggleSite={async (site, nextEnabled) => {
            await api(`/api/v1/websites/${site.id}/toggle`, {
              method: 'POST',
              body: JSON.stringify({ enabled: nextEnabled }),
            })
            toast(nextEnabled ? t('站点已启用', 'Site enabled') : t('站点已停用', 'Site disabled'))
            load()
          }}
          onOpenSSL={async (site) => {
            const full = sites.find((x) => x.id === site.id)
            if (!full) return
            if (!full.https_enabled && !isViewer && full.domains?.length > 0) {
              try {
                const res = await api<{ mode: string; primary_domain?: string }>(`/api/v1/websites/${full.id}/quick-https`, {
                  method: 'POST',
                  body: JSON.stringify({ domain: full.domains[0], issue_if_missing: false }),
                })
                if (res.mode === 'bound') {
                  toast(t('已自动匹配泛域名/已有证书 {d} 并开启 HTTPS', 'Auto-bound certificate {d}', { d: res.primary_domain || full.domains[0] }))
                  load()
                  return
                }
                setQuickHttpsSite(full)
                return
              } catch {
                // fall through to manual modal
              }
            }
            setSslSite(full)
          }}
          onOpenLogs={(site) => {
            setLogSiteId(site.id)
            setTab('logs')
          }}
          onOpenEdit={(site) => {
            const full = sites.find((x) => x.id === site.id)
            if (full) setEditSite(full)
          }}
          onDeleteSite={(site) => {
            const full = sites.find((x) => x.id === site.id)
            if (full) setDelSite(full)
          }}
          onOpenCerts={() => setTab('certs')}
          onReload={() => void load()}
          onSwitchGeek={() => setMode('geek')}
          toast={toast}
        />
      ) : (
        <>
      <PageToolbar>
        <HeroTabs
          value={tab}
          onChange={(k) => setTab(k as typeof tab)}
          items={[
            { key: 'sites', label: t('站点', 'Sites') },
            { key: 'streams', label: t('四层代理', 'L4 Stream') },
            ...(!isViewer
              ? [
                  { key: 'certs', label: t('证书', 'Certificates') },
                  { key: 'dns', label: t('DNS / DDNS', 'DNS / DDNS') },
                ]
              : []),
            { key: 'logs', label: t('日志', 'Logs') },
          ]}
        />

        <div className="flex flex-wrap items-center gap-2">
          {tab === 'sites' && engineInstalled && (
            <>
              <Chip size="sm" variant="soft" className="mono gap-1.5 px-2.5">
                <StatusDot ok />
                <span>{engine} {engineVer}</span>
              </Chip>
              {!isViewer && (
                <>
                  <div className="h-8 px-2.5 rounded-lg border border-[var(--border)] bg-[var(--bg-elevated)] flex items-center">
                    <HeroSwitch
                      checked={blockUnmatched}
                      onChange={async (checked) => {
                        await api('/api/v1/websites/default-block', {
                          method: 'POST',
                          body: JSON.stringify({ enabled: checked }),
                        })
                        setBlockUnmatched(checked)
                        toast(
                          checked
                            ? t('已开启 IP/未绑定域名 444 + ssl_reject_handshake 阻断', 'Enabled 444 & ssl_reject_handshake block for unmatched hosts/IPs')
                            : t('已关闭默认阻断', 'Default unmatched host blocking disabled'),
                        )
                      }}
                      label={t('阻断 IP 直访', 'Block Unbound')}
                    />
                  </div>
                  <Button
                    size="sm"
                    variant="outline"
                    onPress={async () => {
                      try {
                        const res = await api<{ output: string }>('/api/v1/websites/nginx/test', { method: 'POST' })
                        toast(res.output || t('nginx -t 语法检查通过', 'nginx -t syntax OK'))
                      } catch (e) {
                        if (onAskAI) {
                          onAskAI(
                            lang === 'en'
                              ? `nginx -t check failed. Diagnose and fix:\n${e instanceof Error ? e.message : String(e)}`
                              : `nginx -t 检查报错，请给出定位和修复方法：\n${e instanceof Error ? e.message : String(e)}`,
                          )
                        }
                      }
                    }}
                  >
                    {t('检测配置', 'Test Config')}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    onPress={async () => {
                      try {
                        await api('/api/v1/websites/nginx/reload', { method: 'POST' })
                        toast(t('已平滑重载 Web 引擎', 'Web engine reloaded'))
                      } catch {
                        // toast handled globally
                      }
                    }}
                  >
                    {t('重载', 'Reload')}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    isDisabled={installing}
                    onPress={() => setUninstallEngineConfirm(true)}
                  >
                    {t('引擎管理', 'Engine')}
                  </Button>
                </>
              )}
            </>
          )}

          {tab === 'sites' && loaded && engineInstalled && !isViewer && (
            <div className="flex flex-wrap items-center gap-2">
              <Button size="sm" variant="outline" onPress={() => setDiscoverOpen(true)}>
                {t('扫描站点', 'Scan Sites')}
              </Button>
              <Button
                size="sm"
                variant="primary"
                onPress={() => {
                  resetSiteDraft()
                  setSiteModal(true)
                }}
              >
                {t('+ 新建站点', '+ Add Site')}
              </Button>
            </div>
          )}
          {tab === 'streams' && (
        <div className="flex-1 min-h-0 overflow-y-auto">
          <StreamProxiesTab toast={toast} isViewer={isViewer} />
        </div>
      )}

      {tab === 'certs' && !isViewer && (
            <div className="flex flex-wrap items-center gap-2">
              <Button size="sm" variant="outline" onPress={() => setCertModal(true)}>
                {t('+ 上传 PEM', '+ Upload PEM')}
              </Button>
              <Button size="sm" variant="primary" onPress={() => { setANodeId(getActiveNodeId()); setAcmeModal(true) }}>
                {t('+ ACME 申请', '+ Issue ACME')}
              </Button>
            </div>
          )}
          {tab === 'dns' && dnsSubTab === 'records' && !isViewer && (
            <Button size="sm" variant="primary" onPress={() => setDnsModal(true)}>
              {t('+ 添加 DNS 凭据', '+ Add DNS Credential')}
            </Button>
          )}
          {tab === 'dns' && dnsSubTab === 'ddns' && !isViewer && (
            <div className="flex flex-wrap items-center gap-2">
              <Button
                size="sm"
                variant="outline"
                onPress={async () => {
                  const res = await api<{ ipv4: string; ipv6: string }>('/api/v1/ddns/detect-ip', { nodeId: 'local' })
                  toast(`IPv4: ${res.ipv4 || '-'} · IPv6: ${res.ipv6 || '-'}`)
                }}
              >
                {t('探测公网 IP', 'Detect Public IP')}
              </Button>
              <Button
                size="sm"
                variant="primary"
                onPress={() => {
                  setDdnsEditId('')
                  setDdnsName('')
                  setDdnsAccId(dnsAccounts[0]?.id || '')
                  setDdnsDomain('')
                  setDdnsRecName('@')
                  setDdnsRecType('A')
                  setDdnsIPSource('public_v4')
                  setDdnsInterval('300')
                  setDdnsTTL('600')
                  setDdnsProxied(false)
                  setDdnsModal(true)
                }}
              >
                {t('+ 新建 DDNS', '+ New DDNS')}
              </Button>
            </div>
          )}
        </div>
      </PageToolbar>

      {tab === 'sites' && !loaded && <LoadingCard rows={6} />}

      {tab === 'sites' && loaded && !engineInstalled && (
        <EmptyBox
          icon={<Globe className="w-5 h-5" />}
          title={t('Web 运行引擎尚未安装', 'Web Engine Not Installed')}
          description={t(
            '默认保持系统纯净，按需选择 OpenResty 或 Nginx，并从官网动态获取最新发行版本安装。',
            'Choose OpenResty or Nginx to fetch and install the latest upstream release.',
          )}
          action={
            !isViewer ? (
              <div className="flex flex-wrap items-center justify-center gap-2">
                <HeroSelect
                  className="w-full sm:w-40"
                  value={installEngineChoice}
                  onChange={(v) => {
                    const eng = v as 'openresty' | 'nginx'
                    setInstallEngineChoice(eng)
                    fetchVersions(eng)
                  }}
                  options={[
                    { value: 'openresty', label: 'OpenResty' },
                    { value: 'nginx', label: 'Nginx' },
                  ]}
                />
                <HeroSelect
                  className="w-full sm:w-44"
                  value={installVer}
                  onChange={setInstallVer}
                  options={versions.map((v) => ({
                    value: v.version,
                    label: `${v.version}${v.tag ? ` (${v.tag})` : ''}`,
                  }))}
                />
                <Button size="sm" variant="outline" onPress={() => fetchVersions(installEngineChoice, true)}>
                  {t('刷新版本', 'Refresh Versions')}
                </Button>
                <Button
                  size="sm"
                  variant="primary"
                  isDisabled={installing}
                  onPress={async () => {
                    setInstalling(true)
                    try {
                      await api('/api/v1/websites/engine/install', {
                        method: 'POST',
                        body: JSON.stringify({ engine: installEngineChoice, version: installVer }),
                      })
                      toast(t('已发起 {eng} {ver} 安装任务', 'Install started for {eng} {ver}', { eng: installEngineChoice, ver: installVer }))
                    } catch {
                      setInstalling(false)
                    }
                  }}
                >
                  {installing && <Spinner size="sm" color="current" />}
                  <span>{installing ? t('正在安装中...', 'Installing...') : t('安装所选引擎', 'Install Engine')}</span>
                </Button>
              </div>
            ) : undefined
          }
        />
      )}

      {tab === 'sites' && loaded && engineInstalled && (
        <ViewportCard>
          <div className="table-wrap">
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('名称')}</th>
                  <th>{t('域名', 'Domains')}</th>
                  <th>{t('类型')}</th>
                  <th>{t('源站 / 根目录', 'Upstream / Root')}</th>
                  <th>{t('状态')}</th>
                  <th className="text-right">{t('操作')}</th>
                </tr>
              </thead>
              <tbody>
                {sites.length === 0 && (
                  <tr>
                    <td colSpan={6} className="text-center text-[var(--text-subtle)] py-12 space-y-2.5">
                      <div>
                        {t('暂无站点，点击右上角「+ 新建站点」创建反向代理或静态站', 'No sites yet. Click "+ Add Site" to create a proxy or static site.')}
                      </div>
                      {isSimple && (
                        <div>
                          <Button size="sm" variant="outline" onPress={() => navigateTo('containers', 'apps')}>
                            {t('想建 WordPress / Halo 博客？去应用商店一键装 →', 'Want WordPress or Halo? Install from App Store →')}
                          </Button>
                        </div>
                      )}
                    </td>
                  </tr>
                )}
                {sites.map((s) => (
                  <tr key={s.id}>
                    <td className="mono font-medium">
                      <div className="flex items-center gap-1.5">
                        <span>{s.name}</span>
                        {s.conf_customized && (
                          <span className="px-1.5 py-0.5 text-[9px] uppercase rounded border border-amber-500/40 text-amber-600 dark:text-amber-400">
                            Custom
                          </span>
                        )}
                      </div>
                      {s.vhost_path && (
                        <div className="text-[10px] text-[var(--text-subtle)]">{s.vhost_path.split(/[/\\]/).pop()}</div>
                      )}
                    </td>
                    <td className="mono">{(s.domains || []).join(', ')}</td>
                    <td className="mono">{s.site_type === 'static' ? t('静态站点', 'Static') : t('反向代理', 'Reverse Proxy')}</td>
                    <td className="mono text-[var(--text-muted)]">
                      <div>{s.site_type === 'static' ? s.root_dir : s.proxy_target}</div>
                      {s.site_type === 'reverse_proxy' && healthMap[s.id]?.container_name && (
                        <div className="text-[10.5px] text-[var(--text-subtle)] mt-0.5">
                          ↳ {t('容器', 'Container')}: {healthMap[s.id].container_name} ({healthMap[s.id].container_state})
                        </div>
                      )}
                    </td>
                    <td className="mono">
                      {!s.enabled ? (
                        <>
                          <StatusDot ok={false} /> {t('已停用', 'Disabled')}
                        </>
                      ) : s.site_type === 'reverse_proxy' && healthMap[s.id] && !healthMap[s.id].reachable ? (
                        <div className="space-y-1">
                          <div className="inline-flex items-center gap-1.5 text-amber-600 dark:text-amber-400">
                            <StatusDot warn />
                            <span>{t('上游不可达', 'Upstream Down')}</span>
                          </div>
                          {!isViewer && (
                            <div className="flex flex-wrap gap-1">
                              {healthMap[s.id].container_id && (
                                <Button
                                  size="sm"
                                  variant="outline"
                                  onPress={async () => {
                                    await api(`/api/v1/docker/containers/${encodeURIComponent(healthMap[s.id].container_id!)}/restart`, { method: 'POST' })
                                    toast(t('已重启关联容器 {n}', 'Restarted {n}', { n: healthMap[s.id].container_name || '' }))
                                    setTimeout(() => void load(), 1200)
                                  }}
                                >
                                  {t('重启容器', 'Restart')}
                                </Button>
                              )}
                              {onAskAI && (
                                <Button
                                  size="sm"
                                  variant="outline"
                                  onPress={() =>
                                    onAskAI(
                                      t(
                                        `网站 ${s.domains?.[0] || s.name} 反代上游 ${s.proxy_target} 无法连接（${healthMap[s.id].error || '502'}），请帮我排查原因。`,
                                        `Site ${s.domains?.[0] || s.name} upstream ${s.proxy_target} is unreachable (${healthMap[s.id].error || '502'}). Diagnose.`,
                                      ),
                                    )
                                  }
                                >
                                  {t('AI 排查', 'AI Fix')}
                                </Button>
                              )}
                            </div>
                          )}
                        </div>
                      ) : (
                        <>
                          <StatusDot ok /> {t('已启用', 'Enabled')}
                          {healthMap[s.id]?.reachable && (
                            <span className="ml-1.5 text-[10px] text-[var(--text-subtle)]">{healthMap[s.id].latency_ms}ms</span>
                          )}
                        </>
                      )}
                    </td>
                    <td className="text-right whitespace-nowrap">
                      <div className="inline-flex items-center gap-1">
                        {!isViewer && (
                          <Button size="sm" variant="outline" onPress={() => setEditSite(s)}>
                            {t('编辑', 'Edit')}
                          </Button>
                        )}
                        {!isViewer && (
                          <Button
                            size="sm"
                            variant="outline"
                            onPress={async () => {
                              const cfg = await api<typeof secCfg>(`/api/v1/websites/${s.id}/security`)
                              setSecCfg(cfg)
                              setSecIPsText((cfg.ip_list || []).join('\n'))
                              setSecHotText((cfg.hotlink_domains || []).join(', '))
                              setSecSite(s)
                            }}
                          >
                            {t('防护', 'Guard')}
                          </Button>
                        )}
                        {!isViewer && (
                          <Button size="sm" variant="outline" onPress={() => setCfExposeSite(s)}>
                            Tunnel
                          </Button>
                        )}
                        {!isViewer && (
                          <Button size="sm" variant="outline" onPress={() => setCfPurgeSite(s)}>
                            {t('清缓存', 'Purge')}
                          </Button>
                        )}
                        {!isViewer && s.site_type === 'static' && (
                          <Button
                            size="sm"
                            variant="outline"
                            onPress={() => {
                              setZipSite(s)
                              setZipFile(null)
                              setZipClean(true)
                            }}
                          >
                            {t('部署 ZIP', 'Deploy ZIP')}
                          </Button>
                        )}
                        <Button
                          size="sm"
                          variant="outline"
                          onPress={async () => {
                            setLogSiteId(s.id)
                            setTab('logs')
                            const [res, st] = await Promise.all([
                              api<{ path: string; logs: string }>(`/api/v1/websites/${s.id}/logs?kind=access&lines=200`),
                              api<NonNullable<typeof logStats>>(`/api/v1/websites/${s.id}/logs/stats`, { silentError: true }).catch(() => null),
                            ])
                            setLogPath(res.path)
                            setLogText(res.logs)
                            setLogStats(st)
                          }}
                        >
                          {t('日志', 'Logs')}
                        </Button>
                        {!isViewer && (
                          <>
                            <Button
                              size="sm"
                              variant="outline"
                              onPress={async () => {
                                const res = await api<{
                                  path: string
                                  content: string
                                  extra_path?: string
                                  extra_content?: string
                                  include_directive?: string
                                }>(`/api/v1/websites/${s.id}/conf`)
                                setConfTab('main')
                                setConfPath(res.path)
                                setConfText(res.content)
                                setConfExtraPath(res.extra_path || '')
                                setConfExtraText(res.extra_content || '')
                                setConfIncludeDir(res.include_directive || '')
                                setSnapsList(null)
                                setConfSite(s)
                              }}
                            >
                              {t('配置')}
                            </Button>
                            <Button
                              size="sm"
                              variant="outline"
                              onPress={() => {
                                setSslSite(s)
                                setSslCertId(certs[0]?.id || '')
                                setSslHTTPS(true)
                                setSslForce(true)
                              }}
                            >
                              {s.https_enabled ? (s.http3_enabled ? 'HTTPS · H3 ✓' : 'HTTPS ✓') : 'SSL'}
                            </Button>
                            <Button
                              size="sm"
                              variant="outline"
                              onPress={async () => {
                                await api(`/api/v1/websites/${s.id}/toggle`, { method: 'POST' })
                                toast(t('已切换站点状态', 'Site status toggled'))
                                load()
                              }}
                            >
                              {s.enabled ? t('停用') : t('启用')}
                            </Button>
                            <Button size="sm" variant="outline" onPress={() => setDelSite(s)}>
                              {t('删除')}
                            </Button>
                          </>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </ViewportCard>
      )}

      {tab === 'logs' && (
        <ViewportCard
          bodyClassName="p-3 flex flex-col gap-2"
          header={
            <div className="flex flex-wrap items-center gap-2 w-full">
              <HeroSelect
                size="sm"
                className="w-44"
                value={logSiteId}
                onChange={setLogSiteId}
                options={sites.map((s) => ({ value: s.id, label: s.name }))}
              />
              <HeroTabs
                variant="secondary"
                value={logKind}
                onChange={(k) => setLogKind(k as 'access' | 'error')}
                items={[
                  { key: 'access', label: 'access.log' },
                  { key: 'error', label: 'error.log' },
                ]}
              />
              <Input
                className="mono h-7 w-44"
                placeholder={t('关键词过滤...', 'Grep...')}
                value={logGrep}
                onChange={(e) => setLogGrep(e.target.value)}
              />
              <Button
                size="sm"
                variant="primary"
                isDisabled={!logSiteId}
                onPress={async () => {
                  const res = await api<{ path: string; logs: string }>(
                    `/api/v1/websites/${logSiteId}/logs?kind=${logKind}&lines=300&grep=${encodeURIComponent(logGrep)}`,
                  )
                  setLogPath(res.path)
                  setLogText(res.logs)
                  if (logKind === 'access') {
                    const st = await api<NonNullable<typeof logStats>>(`/api/v1/websites/${logSiteId}/logs/stats`, { silentError: true }).catch(() => null)
                    setLogStats(st)
                  }
                }}
              >
                {t('查询日志', 'Load Logs')}
              </Button>
              {!isViewer && (
                <Button
                  size="sm"
                  variant="outline"
                  isDisabled={!logSiteId}
                  onPress={() => {
                    confirm({
                      title: t('清空站点日志', 'Clear Website Logs'),
                      message: t('确认清空当前所选站点的 {kind} 日志文件？', 'Truncate {kind} log file for selected website?', { kind: logKind }),
                      danger: true,
                      onConfirm: async () => {
                        await api(`/api/v1/websites/${logSiteId}/logs?kind=${logKind}`, { method: 'DELETE' })
                        setLogText('')
                        toast(t('日志已清空', 'Logs cleared'))
                      },
                    })
                  }}
                >
                  {t('清空', 'Clear')}
                </Button>
              )}
            </div>
          }
        >
          {logKind === 'access' && logStats && logStats.total_requests > 0 && (
            <div className="shrink-0 space-y-2 pb-1">
              <div className="grid grid-cols-2 sm:grid-cols-5 gap-2 mono text-[11px]">
                <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/60 px-3 py-1.5">
                  <div className="text-[10px] text-[var(--text-subtle)]">{t('总请求', 'Total')}</div>
                  <div className="font-semibold text-[13px]">{logStats.total_requests}</div>
                </div>
                <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/60 px-3 py-1.5">
                  <div className="text-[10px] text-emerald-600 dark:text-emerald-400">2xx</div>
                  <div className="font-semibold text-[13px]">{logStats.status_2xx}</div>
                </div>
                <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/60 px-3 py-1.5">
                  <div className="text-[10px] text-sky-600 dark:text-sky-400">3xx</div>
                  <div className="font-semibold text-[13px]">{logStats.status_3xx}</div>
                </div>
                <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/60 px-3 py-1.5">
                  <div className="text-[10px] text-amber-600 dark:text-amber-400">4xx</div>
                  <div className="font-semibold text-[13px]">{logStats.status_4xx}</div>
                </div>
                <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/60 px-3 py-1.5">
                  <div className="text-[10px] text-red-600 dark:text-red-400">5xx</div>
                  <div className="font-semibold text-[13px]">{logStats.status_5xx}</div>
                </div>
              </div>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 text-[11px] mono">
                <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/40 px-3 py-2 space-y-0.5">
                  <div className="text-[10px] text-[var(--text-subtle)]">{t('Top 5 IP', 'Top 5 IPs')}</div>
                  {logStats.top_ips.map((it) => (
                    <div key={it.key} className="flex justify-between gap-2"><span className="truncate">{it.key}</span><span className="text-[var(--text-muted)]">{it.count}</span></div>
                  ))}
                </div>
                <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/40 px-3 py-2 space-y-0.5">
                  <div className="text-[10px] text-[var(--text-subtle)]">{t('Top 5 URL', 'Top 5 Paths')}</div>
                  {logStats.top_paths.map((it) => (
                    <div key={it.key} className="flex justify-between gap-2"><span className="truncate">{it.key}</span><span className="text-[var(--text-muted)]">{it.count}</span></div>
                  ))}
                </div>
              </div>
            </div>
          )}
          {logPath && <div className="mono text-[11px] text-[var(--text-subtle)]">{logPath}</div>}
          <pre className="term-log-box flex-1 min-h-[280px] p-3 overflow-auto text-[11px] whitespace-pre-wrap">
            {logText || t('点击「查询日志」拉取当前站点运行日志', 'Click Load Logs to fetch site logs')}
          </pre>
          {!isViewer && logText && (
            <div className="flex justify-end pt-2">
              <AiAnalyzeButton
                scene="websites"
                prompt={t('请分析以下网站访问/错误日志中的异常状态码、502/超时或攻击特征：', 'Analyze anomalies, 502/timeout errors, or attack patterns in this website log:')}
                context={logText}
              />
            </div>
          )}
        </ViewportCard>
      )}

      {tab === 'streams' && (
        <div className="flex-1 min-h-0 overflow-y-auto">
          <StreamProxiesTab toast={toast} isViewer={isViewer} />
        </div>
      )}

      {tab === 'certs' && !isViewer && (!loaded ? <LoadingCard rows={5} /> : (
        <ViewportCard>
          <div className="table-wrap">
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('主域名', 'Primary Domain')}</th>
                  <th>{t('来源', 'Source')}</th>
                  <th>{t('颁发机构', 'Issuer')}</th>
                  <th>{t('验证方式', 'Challenge')}</th>
                  <th>{t('到期时间', 'Expires')}</th>
                  <th>{t('自动续签', 'Auto Renew')}</th>
                  <th>{t('多节点分发', 'Sync Nodes')}</th>
                  <th>{t('状态')}</th>
                  <th className="text-right">{t('操作')}</th>
                </tr>
              </thead>
              <tbody>
                {certs.length === 0 && (
                  <tr>
                    <td colSpan={9} className="text-center text-[var(--text-subtle)] py-12">
                      {t('暂无证书', 'No certificates')}
                    </td>
                  </tr>
                )}
                {certs.map((c) => {
                  const hasExpiry = c.not_after > 0
                  const msLeft = hasExpiry ? c.not_after * 1000 - Date.now() : 0
                  const isExpired = hasExpiry && msLeft <= 0
                  const daysLeft = hasExpiry ? Math.ceil(msLeft / 86400000) : 0
                  return (
                    <tr key={c.id}>
                      <td className="mono font-medium">{c.primary_domain}</td>
                      <td className="mono">{c.source}</td>
                      <td className="mono text-[var(--text-muted)]">{c.issuer}</td>
                      <td className="mono">{c.challenge_type}</td>
                      <td className="whitespace-nowrap">
                        {hasExpiry ? (
                          <div className="flex items-center gap-1.5">
                            <span className="mono text-[12px] text-[var(--text-muted)]">{fmtTime(c.not_after)}</span>
                            <Chip
                              size="sm"
                              variant="soft"
                              color={isExpired ? 'danger' : daysLeft <= 7 ? 'warning' : 'success'}
                              className="text-[11px] h-5 px-1.5"
                            >
                              {isExpired
                                ? t('已过期', 'Expired')
                                : t('剩 {d} 天', '{d}d left', { d: daysLeft })}
                            </Chip>
                          </div>
                        ) : (
                          <span className="text-[var(--text-subtle)]">-</span>
                        )}
                      </td>
                      <td className="whitespace-nowrap">
                        {c.source === 'acme' ? (
                          <div className="inline-flex items-center gap-2">
                            <HeroSwitch
                              checked={Boolean(c.auto_renew)}
                              onChange={async (v) => {
                                await api(`/api/v1/certs/${c.id}/auto-renew`, {
                                  method: 'PUT',
                                  body: JSON.stringify({ auto_renew: v }),
                                })
                                setCerts((prev) =>
                                  prev.map((item) => (item.id === c.id ? { ...item, auto_renew: v } : item)),
                                )
                                toast(
                                  v
                                    ? t('已开启到期前 7 天自动续签', 'Enabled 7-day auto-renew')
                                    : t('已关闭自动续签', 'Disabled auto-renew'),
                                )
                              }}
                            />
                            <span className="text-[11.5px] text-[var(--text-subtle)]">
                              {c.auto_renew ? t('到期前 7 天', '7d before') : t('已关闭', 'Off')}
                            </span>
                          </div>
                        ) : (
                          <span className="text-[var(--text-subtle)]">-</span>
                        )}
                      </td>
                      <td className="whitespace-nowrap">
                        <Button size="sm" variant="outline" onPress={() => setSyncCertTarget(c)}>
                          {(c.sync_nodes || []).includes('*')
                            ? t('全部节点', 'All Nodes')
                            : (c.sync_nodes || []).length > 0
                              ? t('{n} 台节点', '{n} node(s)', { n: (c.sync_nodes || []).length })
                              : t('配置分发', 'Sync')}
                        </Button>
                      </td>
                      <td className="mono">
                        <div>{c.renew_status || 'active'}</div>
                        {c.renew_error && (
                          <div className="text-[11px] text-red-500 max-w-[180px] truncate">{c.renew_error}</div>
                        )}
                      </td>
                      <td className="text-right whitespace-nowrap">
                        <div className="inline-flex items-center gap-1">
                          {c.source === 'acme' && (
                            <Button
                              size="sm"
                              variant="outline"
                              onPress={async () => {
                                await api(`/api/v1/certs/${c.id}/renew`, { method: 'POST' })
                                toast(t('已提交 {dom} 续签任务', 'Renewal submitted for {dom}', { dom: c.primary_domain }))
                              }}
                            >
                              {t('续签', 'Renew')}
                            </Button>
                          )}
                          <Button
                            size="sm"
                            variant="outline"
                            onPress={() => {
                              confirm({
                                title: t('删除 SSL 证书', 'Delete SSL Certificate'),
                                message: t('确认删除证书 ({domains})？已绑定站点可能需要重新配置证书。', 'Delete certificate ({domains})?', { domains: c.primary_domain }),
                                danger: true,
                                onConfirm: async () => {
                                  await api(`/api/v1/certs/${c.id}`, { method: 'DELETE', confirm: true })
                                  toast(t('已删除证书', 'Certificate deleted'))
                                  load()
                                },
                              })
                            }}
                          >
                            {t('删除')}
                          </Button>
                        </div>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        </ViewportCard>
      ))}

      {tab === 'dns' && !isViewer && (
        <div className="flex-1 min-h-0 flex flex-col gap-3">
          <div className="shrink-0">
            <HeroTabs
              variant="secondary"
              value={dnsSubTab}
              onChange={(k) => setDnsSubTab(k as typeof dnsSubTab)}
              items={[
                { key: 'records', label: t('DNS 解析与凭据', 'DNS Records') },
                { key: 'ddns', label: `DDNS (${ddnsList.length})` },
              ]}
            />
          </div>
          {dnsSubTab === 'ddns' ? (
            <SiteDdnsTab
              ddnsList={ddnsList}
              dnsAccounts={dnsAccounts}
              toast={toast}
              confirm={confirm}
              onReload={load}
              onEdit={(d) => {
                setDdnsEditId(d.id)
                setDdnsName(d.name)
                setDdnsAccId(d.dns_account_id)
                setDdnsDomain(d.domain)
                setDdnsRecName(d.record_name)
                setDdnsRecType(d.record_type)
                setDdnsIPSource(d.ip_source)
                setDdnsInterval(String(d.interval_sec))
                setDdnsTTL(String(d.ttl))
                setDdnsProxied(d.proxied)
                setDdnsModal(true)
              }}
            />
          ) : !loaded ? (
            <LoadingCard rows={5} />
          ) : (
        <div className="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-3 gap-3">
          <ViewportCard className="min-h-[240px] lg:min-h-0" header={<span className="font-semibold text-[12px]">{t('已配置 DNS 接口账号', 'DNS Provider Accounts')}</span>}>
            <div className="table-wrap">
              <table className="panel-table">
                <thead>
                  <tr>
                    <th>{t('名称')}</th>
                    <th>{t('服务商', 'Provider')}</th>
                    <th className="text-right">{t('操作')}</th>
                  </tr>
                </thead>
                <tbody>
                  {dnsAccounts.length === 0 && (
                    <tr>
                      <td colSpan={3} className="text-center text-[var(--text-subtle)] py-10">
                        {t('暂无 DNS 凭据 (支持 Cloudflare / DNSPod / 腾讯云 API 3.0 / 阿里云 / 华为云 / Porkbun / AWS Route 53)', 'No DNS accounts')}
                      </td>
                    </tr>
                  )}
                  {dnsAccounts.map((d) => (
                    <tr key={d.id} className={selDnsId === d.id ? 'bg-[var(--surface-2)]' : ''}>
                      <td className="font-medium">
                        <button
                          className="hover:underline cursor-pointer"
                          onClick={async () => {
                            setSelDnsId(d.id)
                            const zs = await api<{ id: string; name: string; status: string }[]>(`/api/v1/dns/accounts/${d.id}/zones`)
                            setDnsZones(zs || [])
                            if (zs && zs.length > 0) {
                              setSelDomain(zs[0].name)
                              const recs = await api<typeof dnsRecords>(`/api/v1/dns/accounts/${d.id}/records?domain=${encodeURIComponent(zs[0].name)}`)
                              setDnsRecords(recs || [])
                            }
                          }}
                        >
                          {d.name}
                        </button>
                      </td>
                      <td className="mono">{d.provider}</td>
                      <td className="text-right whitespace-nowrap">
                        <div className="inline-flex gap-1">
                          <Button
                            size="sm"
                            variant="outline"
                            onPress={async () => {
                              setSelDnsId(d.id)
                              const zs = await api<{ id: string; name: string; status: string }[]>(`/api/v1/dns/accounts/${d.id}/zones`)
                              setDnsZones(zs || [])
                              if (zs && zs.length > 0) {
                                setSelDomain(zs[0].name)
                                const recs = await api<typeof dnsRecords>(`/api/v1/dns/accounts/${d.id}/records?domain=${encodeURIComponent(zs[0].name)}`)
                                setDnsRecords(recs || [])
                              }
                            }}
                          >
                            {t('管理解析', 'Zones')}
                          </Button>
                          <Button
                            size="sm"
                            variant="outline"
                            onPress={() => {
                              confirm({
                                title: t('删除 DNS 服务商凭据', 'Delete DNS Account'),
                                message: t('确认删除 DNS 接口账号「{name}」？关联的 DDNS 或自动签发将无法使用。', 'Delete DNS account "{name}"?', { name: d.name }),
                                danger: true,
                                onConfirm: async () => {
                                  await api(`/api/v1/dns/accounts/${d.id}`, { method: 'DELETE' })
                                  toast(t('已删除 DNS 凭据', 'DNS credential deleted'))
                                  load()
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

          <ViewportCard
            className="lg:col-span-2 min-h-[280px] lg:min-h-0"
            header={
              <div className="flex flex-wrap items-center justify-between gap-2 w-full">
                <div className="flex items-center gap-2">
                  <span className="font-semibold text-[12px]">{t('域名 DNS 解析记录', 'DNS Records')}</span>
                  {dnsZones.length > 0 && (
                    <HeroSelect
                      size="sm"
                      className="w-44"
                      value={selDomain}
                      onChange={async (dom) => {
                        setSelDomain(dom)
                        if (selDnsId && dom) {
                          const recs = await api<typeof dnsRecords>(`/api/v1/dns/accounts/${selDnsId}/records?domain=${encodeURIComponent(dom)}`)
                          setDnsRecords(recs || [])
                        }
                      }}
                      options={dnsZones.map((z) => ({ value: z.name, label: z.name }))}
                    />
                  )}
                </div>
                {selDnsId && selDomain && (
                  <Button size="sm" variant="primary" onPress={() => setRecModal(true)}>
                    {t('+ 新增解析记录', '+ Add Record')}
                  </Button>
                )}
              </div>
            }
          >
            <div className="table-wrap">
              <table className="panel-table">
                <thead>
                  <tr>
                    <th>{t('类型')}</th>
                    <th>{t('主机记录', 'Name')}</th>
                    <th>{t('记录值', 'Value')}</th>
                    <th>TTL</th>
                    <th className="text-right">{t('操作')}</th>
                  </tr>
                </thead>
                <tbody>
                  {dnsRecords.length === 0 && (
                    <tr>
                      <td colSpan={5} className="text-center text-[var(--text-subtle)] py-12">
                        {t('在左侧点击「管理解析」拉取托管域名与 DNS 记录', 'Click Zones on an account to manage DNS records')}
                      </td>
                    </tr>
                  )}
                  {dnsRecords.map((r) => (
                    <tr key={r.id}>
                      <td className="mono font-semibold">{r.type}</td>
                      <td className="mono">{r.name}</td>
                      <td className="mono text-[var(--text-muted)] max-w-xs truncate" title={r.value}>{r.value}</td>
                      <td className="mono">{r.ttl}</td>
                      <td className="text-right">
                        <Button
                          size="sm"
                          variant="outline"
                          onPress={() => {
                            confirm({
                              title: t('删除 DNS 解析记录', 'Delete DNS Record'),
                              message: t('确认删除解析记录 {type} {name} → {val}？', 'Delete DNS record {type} {name} -> {val}?', {
                                type: r.type,
                                name: r.name,
                                val: r.value,
                              }),
                              danger: true,
                              onConfirm: async () => {
                                await api(`/api/v1/dns/accounts/${selDnsId}/records/${encodeURIComponent(r.id)}?domain=${encodeURIComponent(selDomain)}`, {
                                  method: 'DELETE',
                                })
                                toast(t('解析记录已删除', 'DNS record deleted'))
                                const recs = await api<typeof dnsRecords>(`/api/v1/dns/accounts/${selDnsId}/records?domain=${encodeURIComponent(selDomain)}`)
                                setDnsRecords(recs || [])
                              },
                            })
                          }}
                        >
                          {t('删除')}
                        </Button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </ViewportCard>
        </div>
          )}
        </div>
      )}

        </>
      )}

      {siteModal && (
        <Modal title={t('新建站点（自动补全 Nginx 子配置）', 'Add Site (Auto Nginx Sub-Config)')} onClose={() => setSiteModal(false)} widthClass="max-w-2xl">
          <div className="space-y-3">
            {isSimple && (
              <div className="panel-surface rounded-xl border border-[var(--border)] p-3 space-y-1.5 text-[12px]">
                <div className="font-semibold text-[12.5px]">{t('小白建站 3 步提醒', 'Quick 3-Step Website Guide')}</div>
                <div className="text-[var(--text-muted)] space-y-1 leading-relaxed">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span>{t('1. 先在域名商添加 A 记录指向服务器 IP：', '1. Point your domain A record to server IP:')}</span>
                    {activeNodeIP ? (
                      <>
                        <code className="mono px-1.5 py-0.5 rounded bg-[var(--bg-elevated)] border border-[var(--border)] text-[var(--text)]">
                          {activeNodeIP}
                        </code>
                        <Button
                          size="sm"
                          variant="outline"
                          onPress={async () => {
                            await copyText(activeNodeIP)
                            toast(t('已复制服务器 IP', 'Server IP copied'))
                          }}
                        >
                          {t('复制 IP', 'Copy IP')}
                        </Button>
                      </>
                    ) : (
                      <span>{t('（可在节点页查看公网 IP）', '(see Nodes page for public IP)')}</span>
                    )}
                  </div>
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span>{t('2. 确认安全组与防火墙已放行 80 / 443 端口：', '2. Ensure ports 80 / 443 are open:')}</span>
                    {!isViewer && (
                      <Button
                        size="sm"
                        variant="outline"
                        isDisabled={allowingWebPorts}
                        onPress={async () => {
                          setAllowingWebPorts(true)
                          try {
                            await api('/api/v1/firewall/rules', {
                              method: 'POST',
                              body: JSON.stringify({ action: 'allow', proto: 'tcp', port: '80', source: '', note: 'HTTP' }),
                            })
                            await api('/api/v1/firewall/rules', {
                              method: 'POST',
                              body: JSON.stringify({ action: 'allow', proto: 'tcp', port: '443', source: '', note: 'HTTPS' }),
                            })
                            toast(t('已放行 80/tcp 和 443/tcp', 'Allowed 80/tcp and 443/tcp'))
                          } finally {
                            setAllowingWebPorts(false)
                          }
                        }}
                      >
                        {allowingWebPorts ? t('放行中...', 'Opening...') : t('一键放行 80/443', 'Allow 80/443')}
                      </Button>
                    )}
                  </div>
                  <div>{t('3. 创建完成后，在站点列表点击「SSL 证书」即可一键开启免费 HTTPS。', '3. After creation, click SSL on the site row for free HTTPS.')}</div>
                </div>
              </div>
            )}
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('站点标识', 'Site Name')}</Label>
                <Input
                  className="mono h-8 w-full"
                  value={sName}
                  onChange={(e) => setSName(e.target.value)}
                  placeholder={sDomains.split(',')[0]?.trim() || 'api-gateway'}
                />
              </div>
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('绑定域名 (逗号分隔)', 'Domains (comma-separated)')}</Label>
                <Input className="mono h-8 w-full" value={sDomains} onChange={(e) => setSDomains(e.target.value)} placeholder="api.example.com" />
              </div>
            </div>
            <HeroTabs
              value={sType}
              onChange={(k) => setSType(k as typeof sType)}
              items={[
                { key: 'reverse_proxy', label: t('反向代理', 'Reverse Proxy') },
                { key: 'static', label: t('静态目录', 'Static Directory') },
              ]}
            />
            {sType === 'reverse_proxy' ? (
              <div className="space-y-2">
                <Input
                  className="mono h-8 w-full"
                  value={sTarget}
                  onChange={(e) => setSTarget(e.target.value)}
                  placeholder={t('http://127.0.0.1:3000 或 127.0.0.1:3000 或 :3000', 'http://127.0.0.1:3000 or :3000')}
                />
              </div>
            ) : (
              <Input
                className="mono h-8 w-full"
                value={sRoot}
                onChange={(e) => setSRoot(e.target.value)}
                placeholder={t('留空自动补全为 /var/www/<站点>', 'Leave blank for /var/www/<site>')}
              />
            )}

            <div className="panel-surface p-3 space-y-2.5">
              <div className="text-[11px] font-semibold">{t('自动补全选项', 'Auto-Completion Options')}</div>
              <div className="grid grid-cols-2 sm:grid-cols-3 gap-2">
                <div>
                  <Label className="block text-[10px] text-[var(--text-muted)] mb-1">{t('监听端口', 'Listen Port')}</Label>
                  <Input type="number" className="mono h-7 w-full" value={sPort} onChange={(e) => setSPort(e.target.value)} />
                </div>
                <div>
                  <Label className="block text-[10px] text-[var(--text-muted)] mb-1">{t('最大请求体', 'Max Body Size')}</Label>
                  <Input className="mono h-7 w-full" value={sBodySize} onChange={(e) => setSBodySize(e.target.value)} />
                </div>
                {sType === 'reverse_proxy' && (
                  <div>
                    <Label className="block text-[10px] text-[var(--text-muted)] mb-1">{t('代理超时 (秒)', 'Proxy Timeout (s)')}</Label>
                    <Input type="number" className="mono h-7 w-full" value={sTimeout} onChange={(e) => setSTimeout(e.target.value)} />
                  </div>
                )}
              </div>
              <div className="flex flex-wrap gap-x-4 gap-y-1.5 pt-0.5">
                <HeroCheckbox checked={sIPv6} onChange={setSIPv6} label="IPv6 ([::])" />
                {sType === 'reverse_proxy' && <HeroCheckbox checked={sWS} onChange={setSWS} label="WebSocket" />}
                <HeroCheckbox checked={sGzip} onChange={setSGzip} label={t('Gzip 压缩', 'Gzip')} />
                <HeroCheckbox checked={sSecHeaders} onChange={setSSecHeaders} label={t('安全响应头', 'Security Headers')} />
                <HeroCheckbox checked={sAutoCert} onChange={setSAutoCert} label={t('自动匹配已有 SSL 证书', 'Auto-match SSL Cert')} />
                <HeroCheckbox checked={sForceHTTPS} onChange={setSForceHTTPS} label={t('强制 HTTPS', 'Force HTTPS')} />
              </div>
            </div>

            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">
                {t('附加子配置片段 (可选，将写入独立 .extra.conf 并在 server 内 include)', 'Extra Sub-Config Snippet (optional, included via .extra.conf)')}
              </Label>
              <TextArea
                spellCheck={false}
                className="mono w-full min-h-[68px] text-[11px]"
                value={sExtraConf}
                onChange={(e) => setSExtraConf(e.target.value)}
                placeholder={'location /api/ {\n    proxy_pass http://127.0.0.1:4000;\n}'}
              />
            </div>

            <div className="space-y-2 border-t border-[var(--border)] pt-2.5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-[11px] font-semibold">{t('子配置预览 (conf.d/*.conf)', 'Sub-Config Preview (conf.d/*.conf)')}</span>
                <div className="flex items-center gap-1.5">
                  {sCustomConf && (
                    <Button
                      size="sm"
                      variant="outline"
                      onPress={() => {
                        setSCustomConf('')
                        setSPreview(null)
                      }}
                    >
                      {t('恢复自动生成', 'Reset Auto')}
                    </Button>
                  )}
                  <Button
                    size="sm"
                    variant="outline"
                    isDisabled={sPreviewLoading || !sDomains.trim()}
                    onPress={async () => {
                      setSPreviewLoading(true)
                      try {
                        const res = await api<
                          NonNullable<typeof sPreview> & { conf: string; extra_conf?: string }
                        >('/api/v1/websites/preview-conf', {
                          method: 'POST',
                          body: JSON.stringify({ ...buildSiteDraftPayload(), conf: '' }),
                        })
                        setSPreview(res)
                        setSCustomConf(res.conf)
                      } finally {
                        setSPreviewLoading(false)
                      }
                    }}
                  >
                    {sPreviewLoading ? t('生成中...', 'Generating...') : t('生成 / 刷新预览', 'Preview Sub-Config')}
                  </Button>
                </div>
              </div>

              {sPreview && (
                <div className="flex flex-wrap items-center gap-1.5 text-[10px] mono">
                  <Chip size="sm" variant="soft" className="mono">{sPreview.vhost_path}</Chip>
                  <Chip size="sm" variant="soft" color={sPreview.main_conf_has_include ? 'success' : 'warning'} className="mono">
                    {sPreview.main_conf_has_include
                      ? t('nginx.conf 已包含 include', 'nginx.conf has include')
                      : t('创建时自动写入 nginx.conf include', 'Will auto-inject include')}
                  </Chip>
                  {sPreview.matched_cert_domain && (
                    <Chip size="sm" variant="soft" color="success" className="mono">
                      {t('已匹配证书', 'Matched Cert')}: {sPreview.matched_cert_domain}
                    </Chip>
                  )}
                </div>
              )}

              {(sPreview || sCustomConf) && (
                <TextArea
                  spellCheck={false}
                  className="mono w-full min-h-[150px] text-[11px] leading-relaxed"
                  value={sCustomConf}
                  onChange={(e) => setSCustomConf(e.target.value)}
                />
              )}
            </div>

            <div className="flex justify-end gap-2 pt-2">
              <Button size="sm" variant="outline" onPress={() => setSiteModal(false)}>
                {t('取消')}
              </Button>
              <Button
                size="sm"
                variant="primary"
                isDisabled={!sDomains.trim()}
                onPress={async () => {
                  const created = await api<Site>('/api/v1/websites', {
                    method: 'POST',
                    body: JSON.stringify(buildSiteDraftPayload()),
                  })
                  const fname = created.vhost_path ? created.vhost_path.split(/[/\\]/).pop() : ''
                  toast(fname ? t('已生成子配置 {file}', 'Created sub-config {file}', { file: fname }) : t('站点配置已生成', 'Site created'))
                  setSiteModal(false)
                  resetSiteDraft()
                  load()
                }}
              >
                {t('保存并生效', 'Create & Apply')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      <WebsiteModals
        t={t}
        toast={toast}
        onReload={load}
        certs={certs}
        nodes={nodes}
        dnsAccounts={dnsAccounts}
        confSite={confSite}
        setConfSite={setConfSite}
        confPath={confPath}
        confExtraPath={confExtraPath}
        confIncludeDir={confIncludeDir}
        confTab={confTab}
        setConfTab={setConfTab}
        confText={confText}
        setConfText={setConfText}
        confExtraText={confExtraText}
        setConfExtraText={setConfExtraText}
        snapsList={snapsList}
        setSnapsList={setSnapsList}
        sslSite={sslSite}
        setSslSite={setSslSite}
        sslCertId={sslCertId}
        setSslCertId={setSslCertId}
        sslHTTPS={sslHTTPS}
        setSslHTTPS={setSslHTTPS}
        sslForce={sslForce}
        setSslForce={setSslForce}
        acmeModal={acmeModal}
        setAcmeModal={setAcmeModal}
        aDomains={aDomains}
        setADomains={setADomains}
        aChalType={aChalType}
        setAChalType={setAChalType}
        aNodeId={aNodeId}
        setANodeId={setANodeId}
        aDnsId={aDnsId}
        setADnsId={setADnsId}
        aEmail={aEmail}
        setAEmail={setAEmail}
        aAutoRenew={aAutoRenew}
        setAAutoRenew={setAAutoRenew}
        certModal={certModal}
        setCertModal={setCertModal}
        cDomain={cDomain}
        setCDomain={setCDomain}
        cCertPEM={cCertPEM}
        setCCertPEM={setCCertPEM}
        cKeyPEM={cKeyPEM}
        setCKeyPEM={setCKeyPEM}
        dnsModal={dnsModal}
        setDnsModal={setDnsModal}
        dName={dName}
        setDName={setDName}
        dProvider={dProvider}
        setDProvider={setDProvider}
        dCreds={dCreds}
        setDCreds={setDCreds}
        delSite={delSite}
        setDelSite={setDelSite}
        uninstallEngineConfirm={uninstallEngineConfirm}
        setUninstallEngineConfirm={setUninstallEngineConfirm}
        setInstalling={setInstalling}
        secSite={secSite}
        setSecSite={setSecSite}
        secCfg={secCfg}
        setSecCfg={setSecCfg}
        secIPsText={secIPsText}
        setSecIPsText={setSecIPsText}
        secHotText={secHotText}
        setSecHotText={setSecHotText}
        recModal={recModal}
        setRecModal={setRecModal}
        selDnsId={selDnsId}
        selDomain={selDomain}
        recType={recType}
        setRecType={setRecType}
        recName={recName}
        setRecName={setRecName}
        recVal={recVal}
        setRecVal={setRecVal}
        recTTL={recTTL}
        setRecTTL={setRecTTL}
        recProxied={recProxied}
        setRecProxied={setRecProxied}
        onReloadDnsRecords={async (dnsId, domain) => {
          const recs = await api<typeof dnsRecords>(`/api/v1/dns/accounts/${dnsId}/records?domain=${encodeURIComponent(domain)}`)
          setDnsRecords(recs || [])
        }}
      />



      {ddnsModal && (
        <SiteDdnsModal
          editId={ddnsEditId}
          name={ddnsName}
          accId={ddnsAccId}
          domain={ddnsDomain}
          recName={ddnsRecName}
          recType={ddnsRecType}
          ipSource={ddnsIPSource}
          interval={ddnsInterval}
          ttl={ddnsTTL}
          proxied={ddnsProxied}
          dnsAccounts={dnsAccounts}
          setName={setDdnsName}
          setAccId={setDdnsAccId}
          setDomain={setDdnsDomain}
          setRecName={setDdnsRecName}
          setRecType={setDdnsRecType}
          setIPSource={setDdnsIPSource}
          setInterval={setDdnsInterval}
          setTTL={setDdnsTTL}
          setProxied={setDdnsProxied}
          onClose={() => setDdnsModal(false)}
          onSaved={load}
          toast={toast}
        />
      )}
      {editSite && (
        <SiteEditModal
          site={editSite}
          onClose={() => setEditSite(null)}
          onSaved={load}
          toast={toast}
        />
      )}
      {discoverOpen && (
        <DiscoverSitesModal
          onClose={() => setDiscoverOpen(false)}
          onAdopted={load}
          toast={toast}
        />
      )}
      {syncCertTarget && (
        <CertSyncNodesModal
          cert={syncCertTarget}
          nodes={nodes}
          onClose={() => setSyncCertTarget(null)}
          onSaved={load}
          toast={toast}
        />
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
      {zipSite && (
        <Modal
          title={`${t('上传静态站点 ZIP 包', 'Deploy Static ZIP')} · ${zipSite.name}`}
          onClose={() => setZipSite(null)}
          widthClass="max-w-md"
        >
          <div className="space-y-3">
            <div
              onDragOver={(e) => e.preventDefault()}
              onDrop={(e) => {
                e.preventDefault()
                const f = e.dataTransfer.files?.[0]
                if (f) setZipFile(f)
              }}
              className="rounded-2xl border border-dashed border-[var(--border-strong)] bg-[var(--surface-2)]/50 p-6 text-center space-y-2"
            >
              <div className="text-[12px] text-[var(--text-muted)]">
                {zipFile ? zipFile.name : t('拖拽 dist.zip 到此处，或点击下方选择文件', 'Drop dist.zip here or choose file')}
              </div>
              <input
                type="file"
                accept=".zip"
                className="text-[11px] mx-auto"
                onChange={(e) => setZipFile(e.target.files?.[0] || null)}
              />
              <div className="text-[10.5px] text-[var(--text-subtle)]">
                {t('自动剥离单层 dist/ 顶级目录，内置防 ZipSlip 与软链接校验', 'Automatically unwraps a single top-level folder like dist/')}
              </div>
            </div>
            <HeroCheckbox
              checked={zipClean}
              onChange={setZipClean}
              label={t('解压前清空站点旧文件', 'Clear existing files before extract')}
            />
            <div className="flex justify-end gap-2 pt-1">
              <Button size="sm" variant="outline" onPress={() => setZipSite(null)}>{t('取消', 'Cancel')}</Button>
              <Button
                size="sm"
                variant="primary"
                isDisabled={!zipFile || zipUploading}
                onPress={async () => {
                  if (!zipFile) return
                  setZipUploading(true)
                  try {
                    const fd = new FormData()
                    fd.append('file', zipFile)
                    fd.append('clean', zipClean ? '1' : '0')
                    const res = await api<{ files: number }>(`/api/v1/websites/${zipSite.id}/deploy-zip`, {
                      method: 'POST',
                      body: fd,
                    })
                    toast(t('已部署 {n} 个静态文件', 'Deployed {n} static files', { n: res.files }))
                    setZipSite(null)
                  } finally {
                    setZipUploading(false)
                  }
                }}
              >
                {zipUploading ? t('解压部署中...', 'Deploying...') : t('上传并部署', 'Upload & Deploy')}
              </Button>
            </div>
          </div>
        </Modal>
      )}
      {cfExposeSite && (
        <CloudflareExposeModal
          site={cfExposeSite}
          onClose={() => setCfExposeSite(null)}
          toast={toast}
        />
      )}
      {cfPurgeSite && (
        <CloudflarePurgeModal
          site={cfPurgeSite}
          onClose={() => setCfPurgeSite(null)}
          toast={toast}
        />
      )}
      {confirmDialog}
    </PageShell>
  )
}
