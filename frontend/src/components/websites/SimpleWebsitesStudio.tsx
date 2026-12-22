import { useEffect, useState } from 'react'
import { Button, Card, Input, Label, Spinner } from '@heroui/react'
import {
  ArrowLeft,
  ArrowRight,
  Box,
  CheckCircle2,
  Copy,
  ExternalLink,
  FolderOpen,
  Globe,
  Lock,
  Plus,
  ScrollText,
  Search,
  Settings2,
  ShieldCheck,
  Trash2,
  Unlock,
} from 'lucide-react'
import { api, copyText } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { navigateTo } from '../../lib/nav'
import {
  extractProxyPortLabel,
  guessAppSlug,
  parsePrimaryHostPort,
  splitDomainHostRecord,
} from '../../lib/simpleHelpers'
import { AppIcon } from '../containers/AppIcon'
import { HeroSwitch, Modal } from '../UiPrimitives'

export interface SimpleGallerySite {
  id: string
  name: string
  domains: string[]
  site_type: string
  root_dir: string
  proxy_target: string
  https_enabled: boolean
  enabled: boolean
}

interface WizardContainerItem {
  id: string
  name: string
  image: string
  state: string
  ports: string
}

export function SimpleWebsitesStudio({
  engineInstalled,
  sites,
  publicIP,
  isViewer,
  installingEngine,
  onInstallEngine,
  onToggleSite,
  onOpenSSL,
  onOpenLogs,
  onOpenEdit,
  onDeleteSite,
  onOpenCerts,
  onReload,
  onSwitchGeek,
  toast,
}: {
  engineInstalled: boolean
  sites: SimpleGallerySite[]
  publicIP: string
  isViewer: boolean
  installingEngine?: boolean
  onInstallEngine: () => void
  onToggleSite: (site: SimpleGallerySite, nextEnabled: boolean) => void
  onOpenSSL: (site: SimpleGallerySite) => void
  onOpenLogs: (site: SimpleGallerySite) => void
  onOpenEdit: (site: SimpleGallerySite) => void
  onDeleteSite: (site: SimpleGallerySite) => void
  onOpenCerts: () => void
  onReload: () => void
  onSwitchGeek: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const [query, setQuery] = useState('')
  const [wizardOpen, setWizardOpen] = useState(false)
  const [step, setStep] = useState<1 | 2 | 3>(1)
  const [kind, setKind] = useState<'proxy' | 'static'>('proxy')
  const [targetPort, setTargetPort] = useState('8080')
  const [domain, setDomain] = useState('')
  const [siteName, setSiteName] = useState('')
  const [containers, setContainers] = useState<WizardContainerItem[]>([])
  const [creating, setCreating] = useState(false)
  const [portsOpened, setPortsOpened] = useState(false)
  const [openingPorts, setOpeningPorts] = useState(false)
  const [createdSite, setCreatedSite] = useState<SimpleGallerySite | null>(null)

  const openWizardWith = (prefill?: { name?: string; port?: number }) => {
    setCreatedSite(null)
    setPortsOpened(false)
    setDomain('')
    setSiteName(prefill?.name || '')
    if (prefill?.port) {
      setKind('proxy')
      setTargetPort(String(prefill.port))
      setStep(2)
    } else {
      setKind('proxy')
      setTargetPort('8080')
      setStep(1)
    }
    setWizardOpen(true)
    api<{ items?: WizardContainerItem[] }>('/api/v1/docker/containers', { silentError: true })
      .then((res) => setContainers((res?.items || []).filter((c) => c.state === 'running')))
      .catch(() => {})
  }

  useEffect(() => {
    const checkPending = () => {
      try {
        const raw = sessionStorage.getItem('panel:open-site-wizard')
        if (!raw) return
        sessionStorage.removeItem('panel:open-site-wizard')
        const parsed = JSON.parse(raw) as { name?: string; port?: number }
        if (!isViewer) openWizardWith(parsed)
      } catch {
        // ignore
      }
    }
    checkPending()
    const onEv = (ev: Event) => {
      const detail = (ev as CustomEvent<{ name?: string; port?: number } | undefined>).detail
      try {
        sessionStorage.removeItem('panel:open-site-wizard')
      } catch {
        // ignore
      }
      if (!isViewer) openWizardWith(detail)
    }
    window.addEventListener('panel:open-site-wizard', onEv)
    return () => window.removeEventListener('panel:open-site-wizard', onEv)
  }, [isViewer])

  const filtered = sites.filter((s) => {
    const q = query.trim().toLowerCase()
    if (!q) return true
    return s.name.toLowerCase().includes(q) || (s.domains || []).some((d) => d.toLowerCase().includes(q))
  })

  const createSite = async () => {
    const cleanDomain = domain.trim().toLowerCase().replace(/^https?:\/\//, '').split('/')[0]
    if (!cleanDomain) {
      toast(t('请输入要绑定的域名', 'Please enter a domain'), true)
      return
    }
    const cleanName = (siteName || cleanDomain).replace(/[^a-zA-Z0-9._-]/g, '-').replace(/^-+|-+$/g, '') || 'site'
    const proxyURL = kind === 'proxy' ? `http://127.0.0.1:${Number(targetPort) || 80}` : ''
    const rootDir = kind === 'static' ? `/var/www/${cleanName}` : ''

    setCreating(true)
    try {
      const res = await api<SimpleGallerySite>('/api/v1/websites', {
        method: 'POST',
        body: JSON.stringify({
          name: cleanName,
          domains: [cleanDomain],
          site_type: kind === 'proxy' ? 'reverse_proxy' : 'static',
          proxy_target: proxyURL,
          root_dir: rootDir,
          listen_port: 80,
          websocket_enabled: true,
          gzip: true,
          http2: true,
          client_max_body_size: '100m',
          proxy_timeout_sec: 60,
        }),
      })
      const saved: SimpleGallerySite = res?.id
        ? res
        : {
            id: cleanName,
            name: cleanName,
            domains: [cleanDomain],
            site_type: kind === 'proxy' ? 'reverse_proxy' : 'static',
            proxy_target: proxyURL,
            root_dir: rootDir,
            https_enabled: false,
            enabled: true,
          }
      setCreatedSite(saved)
      setStep(3)
      onReload()
    } catch {
      // handled by api() toast
    } finally {
      setCreating(false)
    }
  }

  const allowWebPorts = async () => {
    setOpeningPorts(true)
    try {
      await api('/api/v1/firewall/rules', {
        method: 'POST',
        body: JSON.stringify({ action: 'allow', proto: 'tcp', port: '80', source: '', note: 'HTTP' }),
      })
      await api('/api/v1/firewall/rules', {
        method: 'POST',
        body: JSON.stringify({ action: 'allow', proto: 'tcp', port: '443', source: '', note: 'HTTPS' }),
      })
      setPortsOpened(true)
      toast(t('已放行 80 和 443 网站端口', 'Allowed ports 80 and 443'))
    } catch {
      // handled
    } finally {
      setOpeningPorts(false)
    }
  }

  return (
    <div className="flex-1 min-h-0 overflow-y-auto space-y-4 pr-0.5 pb-4">
      {/* Header Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex items-center gap-2.5">
          <h2 className="text-[17px] font-semibold">
            {t('我的网站', 'My Websites')}
            <span className="ml-2 text-[13px] font-normal text-[var(--text-subtle)]">{sites.length}</span>
          </h2>
          {sites.length > 0 && (
            <div className="relative">
              <Search className="w-3.5 h-3.5 absolute left-2.5 top-1/2 -translate-y-1/2 text-[var(--text-subtle)]" />
              <Input
                className="h-8 pl-8 w-44 sm:w-56"
                placeholder={t('搜索域名...', 'Search domain...')}
                value={query}
                onChange={(e) => setQuery(e.target.value)}
              />
            </div>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {!isViewer && (
            <Button size="sm" variant="outline" onPress={onOpenCerts}>
              <Lock className="w-3.5 h-3.5 mr-1" />
              {t('SSL 证书', 'SSL Certs')}
            </Button>
          )}
          <Button size="sm" variant="outline" onPress={onSwitchGeek}>
            {t('极客视图', 'Geek View')}
          </Button>
          {!isViewer && engineInstalled && (
            <Button size="sm" variant="primary" onPress={() => openWizardWith()}>
              <Plus className="w-3.5 h-3.5 mr-1" />
              {t('发布新网站', 'Launch Website')}
            </Button>
          )}
        </div>
      </div>

      {/* Engine Missing State */}
      {!engineInstalled ? (
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-8 text-center space-y-3">
          <div className="w-12 h-12 rounded-2xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center mx-auto">
            <Globe className="w-6 h-6" />
          </div>
          <div className="text-[16px] font-semibold">{t('还没开启建站服务', 'Web service not installed yet')}</div>
          <div className="text-[13px] text-[var(--text-muted)] max-w-md mx-auto">
            {t('建站服务负责把你的域名和 HTTPS 安全锁连接到网站或应用，点一下即可自动装好。', 'Install the web engine in one click to connect domains and free HTTPS certificates.')}
          </div>
          {!isViewer && (
            <div>
              <Button variant="primary" isDisabled={installingEngine} onPress={onInstallEngine}>
                {installingEngine && <Spinner size="sm" color="current" />}
                {installingEngine ? t('正在安装...', 'Installing...') : t('一键开启建站服务', 'Enable Web Service')}
              </Button>
            </div>
          )}
        </Card>
      ) : filtered.length === 0 ? (
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-8 text-center space-y-4">
          <div className="w-12 h-12 rounded-2xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center mx-auto">
            <Globe className="w-6 h-6" />
          </div>
          <div className="space-y-1">
            <div className="text-[16px] font-semibold">
              {query ? t('没找到匹配的网站', 'No matching website') : t('还没有发布任何网站', 'No websites launched yet')}
            </div>
            <div className="text-[13px] text-[var(--text-muted)]">
              {t('用 3 步向导轻松绑定域名、放行端口并开启免费 HTTPS', 'Use the 3-step wizard to bind a domain and enable free HTTPS')}
            </div>
          </div>
          <div className="flex flex-wrap justify-center gap-2">
            {!isViewer && (
              <Button variant="primary" onPress={() => openWizardWith()}>
                <Plus className="w-4 h-4 mr-1" />
                {t('开始建站', 'Launch First Website')}
              </Button>
            )}
            <Button variant="outline" onPress={() => navigateTo('containers', 'apps')}>
              {t('装 WordPress / Halo 博客 →', 'Install WordPress / Halo →')}
            </Button>
          </div>
        </Card>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-3.5">
          {filtered.map((s) => {
            const primaryDomain = s.domains?.[0] || s.name
            const url = s.domains?.[0] ? `${s.https_enabled ? 'https' : 'http'}://${s.domains[0]}` : null
            return (
              <Card
                key={s.id}
                className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-4 sm:p-5 space-y-3.5 shadow-xs transition-colors"
              >
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    {url ? (
                      <a
                        href={url}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="inline-flex items-center gap-1.5 text-[15px] font-semibold hover:underline max-w-full"
                      >
                        <span className="truncate">{primaryDomain}</span>
                        <ExternalLink className="w-3.5 h-3.5 shrink-0 text-[var(--text-subtle)]" />
                      </a>
                    ) : (
                      <div className="text-[15px] font-semibold truncate">{s.name}</div>
                    )}
                    <div className="text-[12px] text-[var(--text-muted)] mt-1 flex flex-wrap items-center gap-1.5">
                      {s.site_type === 'static' ? (
                        <>
                          <span>{t('静态网页', 'Static site')}</span>
                          {!isViewer && (
                            <button
                              type="button"
                              onClick={() => navigateTo('files', undefined, { filesPath: s.root_dir || `/var/www/${s.name}` })}
                              className="inline-flex items-center gap-0.5 text-[var(--text)] underline cursor-pointer"
                            >
                              <FolderOpen className="w-3 h-3" />
                              {t('传文件', 'Files')}
                            </button>
                          )}
                        </>
                      ) : (
                        <span>
                          {t('已连接本机服务 {p}', 'Connected {p}', { p: extractProxyPortLabel(s.proxy_target || '') })}
                        </span>
                      )}
                    </div>
                  </div>
                  {!isViewer && (
                    <HeroSwitch
                      checked={s.enabled}
                      onChange={(next) => onToggleSite(s, next)}
                    />
                  )}
                </div>

                <div>
                  {s.https_enabled ? (
                    <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg bg-emerald-500/12 border border-emerald-500/30 text-[12px] font-medium text-emerald-700 dark:text-emerald-300">
                      <Lock className="w-3.5 h-3.5" />
                      {t('HTTPS 安全锁已开启', 'HTTPS Enabled')}
                    </span>
                  ) : (
                    <Button
                      size="sm"
                      variant="outline"
                      isDisabled={isViewer}
                      onPress={() => onOpenSSL(s)}
                      className="border-amber-500/45 text-amber-700 dark:text-amber-300"
                    >
                      <Unlock className="w-3.5 h-3.5 mr-1" />
                      {t('一键开启免费 HTTPS', 'Enable Free HTTPS')}
                    </Button>
                  )}
                </div>

                <div className="flex items-center justify-between gap-2 pt-2 border-t border-[var(--border)]">
                  <div className="flex items-center gap-1.5">
                    <Button size="sm" variant="outline" onPress={() => onOpenLogs(s)}>
                      <ScrollText className="w-3.5 h-3.5 mr-1" />
                      {t('日志', 'Logs')}
                    </Button>
                    {!isViewer && (
                      <Button size="sm" variant="outline" onPress={() => onOpenEdit(s)}>
                        <Settings2 className="w-3.5 h-3.5 mr-1" />
                        {t('配置', 'Settings')}
                      </Button>
                    )}
                  </div>
                  {!isViewer && (
                    <Button size="sm" variant="outline" isIconOnly aria-label={t('删除网站', 'Delete site')} onPress={() => onDeleteSite(s)}>
                      <Trash2 className="w-3.5 h-3.5" />
                    </Button>
                  )}
                </div>
              </Card>
            )
          })}
        </div>
      )}

      {/* 3-Step Beginner Website Wizard */}
      {wizardOpen && (
        <Modal
          title={
            step === 1
              ? t('发布新网站 · 第 1/3 步：选方式', 'Launch Website · Step 1/3: Source')
              : step === 2
                ? t('发布新网站 · 第 2/3 步：填域名与解析', 'Launch Website · Step 2/3: Domain & DNS')
                : t('发布新网站 · 完成', 'Launch Website · Done')
          }
          onClose={() => setWizardOpen(false)}
          widthClass="max-w-xl"
        >
          <div className="space-y-4">
            {/* Step Progress Dots */}
            <div className="flex items-center gap-2 text-[11px] font-medium">
              {[1, 2, 3].map((n) => (
                <div
                  key={n}
                  className={`flex-1 h-1.5 rounded-full ${
                    n <= step ? 'bg-[var(--text)]' : 'bg-[var(--surface-2)]'
                  }`}
                />
              ))}
            </div>

            {step === 1 && (
              <div className="space-y-3">
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <button
                    type="button"
                    onClick={() => setKind('proxy')}
                    className={`text-left p-4 rounded-xl border transition-colors cursor-pointer space-y-1.5 ${
                      kind === 'proxy'
                        ? 'border-[var(--text)] bg-[var(--surface-2)]'
                        : 'border-[var(--border)] bg-[var(--bg-elevated)]'
                    }`}
                  >
                    <Box className="w-5 h-5" />
                    <div className="text-[14px] font-semibold">{t('给已装好的应用绑域名', 'Connect an Installed App')}</div>
                    <div className="text-[12px] text-[var(--text-muted)]">{t('自动识别 Emby / AList / Halo 等端口', 'Auto-detect running app ports')}</div>
                  </button>

                  <button
                    type="button"
                    onClick={() => setKind('static')}
                    className={`text-left p-4 rounded-xl border transition-colors cursor-pointer space-y-1.5 ${
                      kind === 'static'
                        ? 'border-[var(--text)] bg-[var(--surface-2)]'
                        : 'border-[var(--border)] bg-[var(--bg-elevated)]'
                    }`}
                  >
                    <Globe className="w-5 h-5" />
                    <div className="text-[14px] font-semibold">{t('发布静态网页 / 前端', 'Static HTML / Frontend')}</div>
                    <div className="text-[12px] text-[var(--text-muted)]">{t('建好后直接拖入网页文件即可访问', 'Upload HTML/dist files right after')}</div>
                  </button>
                </div>

                {kind === 'proxy' && (
                  <div className="panel-surface rounded-xl p-3 space-y-2.5">
                    {containers.length > 0 && (
                      <div className="space-y-1.5">
                        <div className="text-[12px] font-medium text-[var(--text-muted)]">
                          {t('点选正在运行的应用：', 'Pick a running app:')}
                        </div>
                        <div className="flex flex-wrap gap-2">
                          {containers.map((c) => {
                            const port = parsePrimaryHostPort(c.ports || '')
                            if (!port) return null
                            const selected = targetPort === String(port)
                            return (
                              <button
                                key={c.id}
                                type="button"
                                onClick={() => {
                                  setTargetPort(String(port))
                                  if (!siteName) setSiteName(c.name)
                                }}
                                className={`inline-flex items-center gap-2 px-2.5 py-1.5 rounded-xl border text-[12.5px] cursor-pointer ${
                                  selected
                                    ? 'border-[var(--text)] bg-[var(--bg-elevated)] font-semibold'
                                    : 'border-[var(--border)] hover:border-[var(--border-strong)]'
                                }`}
                              >
                                <AppIcon slug={guessAppSlug(c.name, c.image)} name={c.name} size="sm" />
                                <span>{c.name}</span>
                                <span className="mono text-[11px] text-[var(--text-subtle)]">:{port}</span>
                              </button>
                            )
                          })}
                        </div>
                      </div>
                    )}
                    <div>
                      <Label className="block text-[12px] text-[var(--text-muted)] mb-1">
                        {t('或者手动填本机端口', 'Or enter local port')}
                      </Label>
                      <Input
                        type="number"
                        className="mono h-9 w-40"
                        value={targetPort}
                        onChange={(e) => setTargetPort(e.target.value)}
                      />
                    </div>
                  </div>
                )}

                <div className="flex items-center justify-between pt-1">
                  <Button
                    size="sm"
                    variant="outline"
                    onPress={() => {
                      setWizardOpen(false)
                      navigateTo('containers', 'apps')
                    }}
                  >
                    {t('想装 WordPress / Halo？去应用商店 →', 'Install WordPress / Halo →')}
                  </Button>
                  <Button size="sm" variant="primary" onPress={() => setStep(2)}>
                    {t('下一步', 'Next')}
                    <ArrowRight className="w-3.5 h-3.5 ml-1" />
                  </Button>
                </div>
              </div>
            )}

            {step === 2 && (
              <div className="space-y-3.5">
                <div>
                  <Label className="block text-[12.5px] font-medium mb-1">
                    {t('你要绑定的域名', 'Your Domain')}
                  </Label>
                  <Input
                    className="mono h-10 w-full text-[14px]"
                    placeholder="blog.example.com"
                    autoFocus
                    value={domain}
                    onChange={(e) => setDomain(e.target.value)}
                  />
                </div>

                <div className="panel-surface rounded-xl border border-[var(--border)] p-3 space-y-2 text-[12.5px]">
                  <div className="font-semibold">{t('DNS 解析照着填（Cloudflare / 阿里云 / 腾讯云）', 'DNS Record Cheat Sheet')}</div>
                  <div className="grid grid-cols-3 gap-2 text-[12px] mono bg-[var(--bg-elevated)] border border-[var(--border)] rounded-lg p-2.5">
                    <div>
                      <div className="text-[10px] text-[var(--text-subtle)]">{t('记录类型', 'Type')}</div>
                      <div className="font-semibold">A</div>
                    </div>
                    <div>
                      <div className="text-[10px] text-[var(--text-subtle)]">{t('主机记录', 'Host')}</div>
                      <div className="font-semibold truncate">{splitDomainHostRecord(domain)}</div>
                    </div>
                    <div className="min-w-0">
                      <div className="text-[10px] text-[var(--text-subtle)]">{t('记录值 (IP)', 'Value')}</div>
                      <div className="font-semibold truncate">{publicIP || '-'}</div>
                    </div>
                  </div>
                  <div className="flex flex-wrap gap-2">
                    {publicIP && (
                      <Button
                        size="sm"
                        variant="outline"
                        onPress={async () => {
                          await copyText(publicIP)
                          toast(t('已复制服务器 IP', 'Server IP copied'))
                        }}
                      >
                        <Copy className="w-3.5 h-3.5 mr-1" />
                        {t('复制 IP', 'Copy IP')}
                      </Button>
                    )}
                    <Button
                      size="sm"
                      variant={portsOpened ? 'outline' : 'primary'}
                      isDisabled={openingPorts || portsOpened}
                      onPress={() => void allowWebPorts()}
                    >
                      <ShieldCheck className="w-3.5 h-3.5 mr-1" />
                      {portsOpened
                        ? t('✓ 80 / 443 已放行', '✓ 80 / 443 Allowed')
                        : openingPorts
                          ? t('放行中...', 'Opening...')
                          : t('一键放行网站端口 80/443', 'Allow Ports 80/443')}
                    </Button>
                  </div>
                </div>

                <div className="flex items-center justify-between pt-1">
                  <Button size="sm" variant="outline" onPress={() => setStep(1)}>
                    <ArrowLeft className="w-3.5 h-3.5 mr-1" />
                    {t('上一步', 'Back')}
                  </Button>
                  <Button
                    size="sm"
                    variant="primary"
                    isDisabled={creating || !domain.trim()}
                    onPress={() => void createSite()}
                  >
                    {creating && <Spinner size="sm" color="current" />}
                    {creating ? t('发布中...', 'Publishing...') : t('立即发布网站', 'Publish Website')}
                  </Button>
                </div>
              </div>
            )}

            {step === 3 && createdSite && (
              <div className="text-center space-y-4 py-2">
                <div className="w-12 h-12 rounded-2xl bg-emerald-500/15 border border-emerald-500/35 text-emerald-600 dark:text-emerald-400 flex items-center justify-center mx-auto">
                  <CheckCircle2 className="w-6 h-6" />
                </div>
                <div className="space-y-1">
                  <div className="text-[17px] font-semibold">{t('网站已发布！', 'Website Published!')}</div>
                  <div className="mono text-[13px] text-[var(--text-muted)]">
                    {createdSite.domains?.[0] || createdSite.name}
                  </div>
                </div>
                <div className="flex flex-wrap justify-center gap-2.5">
                  <Button
                    variant="primary"
                    onPress={() => {
                      const target = createdSite
                      setWizardOpen(false)
                      onOpenSSL(target)
                    }}
                  >
                    <Lock className="w-4 h-4 mr-1.5" />
                    {t('立即开启免费 HTTPS', 'Enable Free HTTPS')}
                  </Button>
                  {createdSite.site_type === 'static' && (
                    <Button
                      variant="outline"
                      onPress={() => {
                        setWizardOpen(false)
                        navigateTo('files', undefined, { filesPath: createdSite.root_dir || `/var/www/${createdSite.name}` })
                      }}
                    >
                      <FolderOpen className="w-4 h-4 mr-1.5" />
                      {t('去上传网页文件', 'Upload Files')}
                    </Button>
                  )}
                  <Button variant="outline" onPress={() => setWizardOpen(false)}>
                    {t('完成', 'Done')}
                  </Button>
                </div>
              </div>
            )}
          </div>
        </Modal>
      )}
    </div>
  )
}
