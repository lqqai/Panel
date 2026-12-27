import { Suspense, lazy, useEffect, useMemo, useState } from 'react'
import { Button, Card, Chip, Input, Label, TextArea } from '@heroui/react'
import { ArrowUpCircle, Download, HardDrive, RefreshCw, Settings2, Trash2 } from 'lucide-react'
import { api, copyText, fmtTime, getActiveNodeId } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { HeroCheckbox, HeroSelect, HeroSwitch, HeroTabs, LoadingCard, Modal, StatusDot, useConfirmDialog } from '../components/UiPrimitives'
import { AppIcon } from '../components/containers/AppIcon'

const ToolPackMarketPanel = lazy(() =>
  import('../components/tools/ToolPackMarketPanel').then((m) => ({ default: m.ToolPackMarketPanel })),
)

interface AppField {
  key: string
  label_zh: string
  label_en?: string
  type: 'text' | 'password' | 'number' | 'port' | 'select' | 'bool' | 'path'
  default?: string
  required?: boolean
  options?: string[]
  random?: boolean
  pattern?: string
  help_zh?: string
  help_en?: string
}

interface StoreTemplate {
  id: string
  slug: string
  name: string
  category: string
  version: string
  description?: string
  icon?: string
  homepage?: string
  tags?: string[]
  compose_yaml: string
  fields?: AppField[]
  post_install?: string
  backup_paths?: string[]
  is_builtin?: boolean
  source_url?: string
  requires_db?: string
}

interface InstalledApp {
  id: string
  node_id: string
  name: string
  template_slug: string
  template_name: string
  icon?: string
  version: string
  latest_version?: string
  update_available?: boolean
  work_dir: string
  status: string
  post_install?: string
  updated_at: number
}

export function AppStore({
  toast,
  isViewer,
}: {
  toast: (m: string, err?: boolean) => void
  isViewer: boolean
}) {
  const { lang, t } = useI18n()
  const { confirm, confirmDialog } = useConfirmDialog()
  const [sub, setSub] = useState<'market' | 'installed' | 'toolpacks'>('market')
  const [loading, setLoading] = useState(true)
  const [templates, setTemplates] = useState<StoreTemplate[]>([])
  const [installed, setInstalled] = useState<InstalledApp[]>([])
  const [search, setSearch] = useState('')
  const [category, setCategory] = useState('__all__')
  const [syncing, setSyncing] = useState(false)

  // Sources modal
  const [srcModal, setSrcModal] = useState(false)
  const [sourcesText, setSourcesText] = useState('')

  // Import compose modal
  const [importModal, setImportModal] = useState(false)
  const [impName, setImpName] = useState('')
  const [impCategory, setImpCategory] = useState('')
  const [impYaml, setImpYaml] = useState('')

  // Install modal
  const [installTpl, setInstallTpl] = useState<StoreTemplate | null>(null)
  const [instName, setInstName] = useState('')
  const [instVals, setInstVals] = useState<Record<string, string>>({})
  const [instDomain, setInstDomain] = useState('')
  const [instAutoSSL, setInstAutoSSL] = useState(false)
  const [showYaml, setShowYaml] = useState(false)
  const [customYaml, setCustomYaml] = useState('')
  const [installing, setInstalling] = useState(false)
  const [installDone, setInstallDone] = useState<{ secrets: Record<string, string>; note: string } | null>(null)

  // Uninstall modal
  const [uninstallTarget, setUninstallTarget] = useState<InstalledApp | null>(null)
  const [keepData, setKeepData] = useState(true)

  const load = async () => {
    setLoading(true)
    try {
      const [tpls, inst] = await Promise.all([
        api<StoreTemplate[]>('/api/v1/apps/templates', { nodeId: 'local' }),
        api<InstalledApp[]>('/api/v1/apps/installed', { nodeId: 'local', silentError: true }).catch(() => []),
      ])
      setTemplates(tpls || [])
      setInstalled(inst || [])
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    load()
    const onDone = () => load()
    window.addEventListener('panel:task-finished', onDone)
    return () => window.removeEventListener('panel:task-finished', onDone)
  }, [])

  const categories = useMemo(
    () => Array.from(new Set(templates.map((x) => x.category).filter(Boolean))),
    [templates],
  )

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase()
    return templates.filter(
      (x) =>
        (category === '__all__' || x.category === category) &&
        (!q ||
          x.name.toLowerCase().includes(q) ||
          x.slug.toLowerCase().includes(q) ||
          (x.description || '').toLowerCase().includes(q) ||
          (x.tags || []).some((tg) => tg.toLowerCase().includes(q))),
    )
  }, [templates, category, search])

  const openInstall = (tpl: StoreTemplate) => {
    setInstallTpl(tpl)
    setInstName(`${tpl.slug}-1`)
    const init: Record<string, string> = {}
    for (const f of tpl.fields || []) {
      if (f.default) init[f.key] = f.default
    }
    setInstVals(init)
    setInstDomain('')
    setInstAutoSSL(false)
    setCustomYaml(tpl.compose_yaml)
    setShowYaml(false)
    setInstallDone(null)
  }

  const doSync = async () => {
    setSyncing(true)
    try {
      const res = await api<{ imported: number; updated: number; rejected: number; errors?: string[] }>(
        '/api/v1/apps/templates/sync',
        { method: 'POST', nodeId: 'local', body: '{}' },
      )
      toast(
        t(
          `同步完成：新增 ${res.imported}，更新 ${res.updated}${res.rejected ? `，拒绝 ${res.rejected}` : ''}`,
          `Synced: +${res.imported}, updated ${res.updated}${res.rejected ? `, rejected ${res.rejected}` : ''}`,
        ),
      )
      load()
    } finally {
      setSyncing(false)
    }
  }

  const openSources = async () => {
    const res = await api<{ sources: string[] }>('/api/v1/apps/sources', { nodeId: 'local' })
    setSourcesText((res.sources || []).join('\n'))
    setSrcModal(true)
  }

  const saveSources = async () => {
    const list = sourcesText.split('\n').map((s) => s.trim()).filter(Boolean)
    await api('/api/v1/apps/sources', {
      method: 'PUT',
      nodeId: 'local',
      body: JSON.stringify({ sources: list }),
    })
    toast(t('模板仓库源已保存', 'App store sources saved'))
    setSrcModal(false)
  }

  const doInstall = async () => {
    if (!installTpl) return
    setInstalling(true)
    try {
      const res = await api<{ generated_secrets?: Record<string, string>; post_install?: string }>(
        '/api/v1/apps/install',
        {
          method: 'POST',
          nodeId: 'local',
          body: JSON.stringify({
            slug: installTpl.slug,
            name: instName.trim(),
            node_id: getActiveNodeId(),
            values: instVals,
            compose_yaml: showYaml ? customYaml : '',
            domain: instDomain.trim(),
            auto_ssl: instAutoSSL,
          }),
        },
      )
      toast(t('部署任务已启动，可在右上角任务抽屉查看实时日志', 'Install task started; view logs in Tasks drawer'))
      const secrets = res.generated_secrets || {}
      if (Object.keys(secrets).length > 0 || res.post_install) {
        setInstallDone({ secrets, note: res.post_install || '' })
      } else {
        setInstallTpl(null)
      }
      load()
    } finally {
      setInstalling(false)
    }
  }

  const appAct = async (a: InstalledApp, action: 'start' | 'stop' | 'restart' | 'pull') => {
    await api(`/api/v1/apps/installed/${encodeURIComponent(a.id)}/${action}`, { method: 'POST', nodeId: 'local' })
    toast(t(`已发送 ${action} 指令`, `Sent ${action}`))
    load()
  }

  const upgradeApp = (a: InstalledApp) => {
    confirm({
      title: t('一键升级应用', 'Upgrade App'),
      message: t(
        `将 ${a.name} 从 ${a.version} 升级至 ${a.latest_version}。系统会先自动备份数据目录，失败时自动回滚旧版本编排。`,
        `Upgrade ${a.name} from ${a.version} to ${a.latest_version}? A pre-upgrade backup is created automatically with rollback on failure.`,
      ),
      onConfirm: async () => {
        await api(`/api/v1/apps/installed/${encodeURIComponent(a.id)}/upgrade`, {
          method: 'POST',
          nodeId: 'local',
          confirm: true,
        })
        toast(t('升级任务已启动', 'Upgrade task started'))
      },
    })
  }

  const backupApp = async (a: InstalledApp) => {
    await api(`/api/v1/apps/installed/${encodeURIComponent(a.id)}/backup`, {
      method: 'POST',
      nodeId: 'local',
      body: JSON.stringify({}),
    })
    toast(t('备份任务已启动，完成后可在「备份与恢复」查看', 'Backup started; check Backups view'))
  }

  const doUninstall = async () => {
    if (!uninstallTarget) return
    await api(`/api/v1/apps/installed/${encodeURIComponent(uninstallTarget.id)}?keep_data=${keepData ? '1' : '0'}`, {
      method: 'DELETE',
      nodeId: 'local',
      confirm: true,
    })
    toast(t('应用已卸载', 'App uninstalled'))
    setUninstallTarget(null)
    load()
  }

  const upgradableCount = installed.filter((a) => a.update_available).length

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <HeroTabs
          value={sub}
          onChange={(v) => setSub(v as typeof sub)}
          items={[
            { key: 'market', label: t(`应用市场 (${templates.length})`, `Store (${templates.length})`) },
            {
              key: 'installed',
              label: t(
                `已安装 (${installed.length})${upgradableCount > 0 ? ` · ${upgradableCount} 可升级` : ''}`,
                `Installed (${installed.length})${upgradableCount > 0 ? ` · ${upgradableCount} updates` : ''}`,
              ),
            },
            { key: 'toolpacks', label: t('运维工具包 (14)', 'Tool-Packs (14)') },
          ]}
        />
        <div className="flex flex-wrap items-center gap-2">
          {sub === 'market' && (
            <>
              <Input
                className="h-8 w-44 text-[12px]"
                placeholder={t('搜索应用 / 标签...', 'Search apps / tags...')}
                value={search}
                onChange={(e) => setSearch(e.target.value)}
              />
              <HeroSelect
                size="sm"
                className="w-36"
                value={category}
                onChange={setCategory}
                options={[
                  { value: '__all__', label: t('全部分类', 'All Categories') },
                  ...categories.map((c) => ({ value: c, label: c })),
                ]}
              />
            </>
          )}
          {!isViewer && sub !== 'toolpacks' && (
            <>
              <Button size="sm" variant="outline" onPress={() => { setImpName(''); setImpCategory(''); setImpYaml(''); setImportModal(true) }}>
                {t('导入模板', 'Import')}
              </Button>
              <Button size="sm" variant="outline" onPress={openSources}>
                <Settings2 className="w-3.5 h-3.5 mr-1" />
                {t('模板源', 'Sources')}
              </Button>
              <Button size="sm" variant="outline" isDisabled={syncing} onPress={doSync}>
                <RefreshCw className={`w-3.5 h-3.5 mr-1 ${syncing ? 'animate-spin' : ''}`} />
                {t('同步仓库', 'Sync')}
              </Button>
            </>
          )}
        </div>
      </div>

      {sub === 'toolpacks' && (
        <Suspense fallback={<LoadingCard rows={4} />}>
          <ToolPackMarketPanel toast={toast} isViewer={isViewer} />
        </Suspense>
      )}

      {loading && sub !== 'toolpacks' && <LoadingCard />}

      {!loading && sub === 'market' && (
        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-3.5">
          {filtered.map((tpl) => (
            <Card key={tpl.slug} className="panel-card p-5 flex flex-col justify-between gap-3.5 hover:border-[var(--border-strong)] transition-colors">
              <div className="space-y-2">
                <div className="flex items-start justify-between gap-2">
                  <div className="flex items-center gap-3 min-w-0">
                    <AppIcon slug={tpl.slug} icon={tpl.icon} name={tpl.name} size="lg" />
                    <div className="min-w-0">
                      <div className="font-semibold text-[15px] truncate">{tpl.name}</div>
                      <div className="text-[11px] mono text-[var(--text-muted)]">{tpl.category} · v{tpl.version}</div>
                    </div>
                  </div>
                  {tpl.is_builtin && <Chip size="sm" variant="soft" className="text-[10.5px] shrink-0">{t('内置', 'Builtin')}</Chip>}
                </div>
                <p className="text-[12.5px] text-[var(--text-muted)] leading-relaxed line-clamp-2">{tpl.description || tpl.slug}</p>
                {(tpl.tags || []).length > 0 && (
                  <div className="flex flex-wrap gap-1 pt-0.5">
                    {tpl.tags!.map((tg) => (
                      <Chip key={tg} size="sm" variant="soft" className="mono text-[10px]">#{tg}</Chip>
                    ))}
                  </div>
                )}
              </div>
              <div className="flex items-center justify-between pt-2 border-t border-[var(--border)]">
                {tpl.homepage ? (
                  <a href={tpl.homepage} target="_blank" rel="noreferrer" className="text-[11px] text-[var(--text-muted)] hover:underline">
                    {t('官网', 'Homepage')} ↗
                  </a>
                ) : <span />}
                {!isViewer && (
                  <Button size="sm" variant="primary" onPress={() => openInstall(tpl)}>
                    <Download className="w-3.5 h-3.5 mr-1" />
                    {t('安装', 'Install')}
                  </Button>
                )}
              </div>
            </Card>
          ))}
          {filtered.length === 0 && (
            <div className="col-span-full text-center text-[12px] text-[var(--text-muted)] py-10">
              {t('没有匹配的应用模板', 'No matching templates')}
            </div>
          )}
        </div>
      )}

      {!loading && sub === 'installed' && (
        <div className="space-y-2">
          {installed.map((a) => (
            <Card key={a.id} className="panel-card p-3.5 flex flex-wrap items-center justify-between gap-3">
              <div className="flex items-center gap-2.5 min-w-0">
                <AppIcon slug={a.template_slug} icon={a.icon} name={a.template_name || a.name} size="lg" />
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-semibold text-[15px]">{a.name}</span>
                    <Chip size="sm" variant="soft" className="mono text-[10px]">{a.node_id}</Chip>
                    <Chip size="sm" variant="soft" className="mono text-[10px]">v{a.version}</Chip>
                    {a.update_available && (
                      <Chip size="sm" color="warning" variant="soft" className="mono text-[10px]">
                        <ArrowUpCircle className="w-3 h-3 inline mr-0.5" />
                        {t(`可升级至 v${a.latest_version}`, `Update v${a.latest_version}`)}
                      </Chip>
                    )}
                  </div>
                  <div className="text-[11px] mono text-[var(--text-muted)] truncate">
                    <StatusDot ok={a.status === 'running'} /> {a.status} · {a.template_name} · {fmtTime(a.updated_at)}
                  </div>
                </div>
              </div>
              {!isViewer && (
                <div className="flex flex-wrap items-center gap-1.5">
                  {a.update_available && (
                    <Button size="sm" variant="primary" onPress={() => upgradeApp(a)}>
                      <ArrowUpCircle className="w-3.5 h-3.5 mr-1" />
                      {t('升级', 'Upgrade')}
                    </Button>
                  )}
                  <Button size="sm" variant="outline" onPress={() => appAct(a, a.status === 'running' ? 'restart' : 'start')}>
                    {a.status === 'running' ? t('重启', 'Restart') : t('启动', 'Start')}
                  </Button>
                  {a.status === 'running' && (
                    <Button size="sm" variant="outline" onPress={() => appAct(a, 'stop')}>{t('停止', 'Stop')}</Button>
                  )}
                  <Button size="sm" variant="outline" onPress={() => backupApp(a)}>
                    <HardDrive className="w-3.5 h-3.5 mr-1" />
                    {t('备份', 'Backup')}
                  </Button>
                  <Button size="sm" variant="outline" className="text-red-500" onPress={() => { setKeepData(true); setUninstallTarget(a) }}>
                    <Trash2 className="w-3.5 h-3.5" />
                  </Button>
                </div>
              )}
            </Card>
          ))}
          {installed.length === 0 && (
            <Card className="panel-card p-8 text-center text-[12px] text-[var(--text-muted)]">
              {t('尚未通过应用商店安装应用', 'No apps installed from the store yet')}
            </Card>
          )}
        </div>
      )}

      {installTpl && (
        <Modal
          title={`${installTpl.icon || '📦'} ${t('安装', 'Install')} ${installTpl.name} (v${installTpl.version})`}
          onClose={() => setInstallTpl(null)}
          widthClass="max-w-lg"
        >
          {installDone ? (
            <div className="space-y-3">
              <div className="text-[12px] font-medium text-emerald-600 dark:text-emerald-400">
                {t('部署任务已启动！请妥善保存以下自动生成的凭据：', 'Deployment started! Save these generated secrets:')}
              </div>
              {Object.entries(installDone.secrets).map(([k, v]) => (
                <div key={k} className="flex items-center justify-between gap-2 panel-surface p-2 rounded-lg text-[11px] mono">
                  <span className="truncate">{k}={v}</span>
                  <Button size="sm" variant="outline" onPress={() => { copyText(v); toast(t('已复制', 'Copied')) }}>
                    {t('复制', 'Copy')}
                  </Button>
                </div>
              ))}
              {installDone.note && (
                <div className="panel-surface p-2.5 text-[11px] text-[var(--text-muted)] leading-relaxed">{installDone.note}</div>
              )}
              <Button size="sm" variant="primary" fullWidth onPress={() => setInstallTpl(null)}>{t('完成', 'Done')}</Button>
            </div>
          ) : (
            <div className="space-y-3">
              <div>
                <Label className="text-[11px] mb-1 block">{t('实例名称', 'Instance Name')} *</Label>
                <Input className="mono h-8 w-full" value={instName} onChange={(e) => setInstName(e.target.value)} />
              </div>
              {(installTpl.fields || []).map((f) => (
                <div key={f.key}>
                  <Label className="text-[11px] mb-1 block">
                    {lang === 'en' ? f.label_en || f.label_zh : f.label_zh}
                    {f.required && <span className="text-red-500 ml-0.5">*</span>}
                    {f.random && <span className="text-[10px] text-[var(--text-subtle)] ml-1">({t('留空自动随机生成', 'blank = auto-generate')})</span>}
                  </Label>
                  {f.type === 'select' ? (
                    <HeroSelect
                      value={instVals[f.key] ?? f.default ?? ''}
                      onChange={(v) => setInstVals({ ...instVals, [f.key]: v })}
                      options={(f.options || []).map((o) => ({ value: o, label: o }))}
                    />
                  ) : f.type === 'bool' ? (
                    <HeroSwitch
                      checked={(instVals[f.key] ?? f.default ?? 'false') === 'true'}
                      onChange={(v) => setInstVals({ ...instVals, [f.key]: v ? 'true' : 'false' })}
                      label={instVals[f.key] ?? f.default ?? 'false'}
                    />
                  ) : (
                    <Input
                      type={f.type === 'password' ? 'password' : f.type === 'port' || f.type === 'number' ? 'number' : 'text'}
                      className="mono h-8 w-full"
                      placeholder={f.default || f.key}
                      value={instVals[f.key] ?? ''}
                      onChange={(e) => setInstVals({ ...instVals, [f.key]: e.target.value })}
                    />
                  )}
                  {(f.help_zh || f.help_en) && (
                    <div className="text-[10px] text-[var(--text-subtle)] mt-0.5">{lang === 'en' ? f.help_en || f.help_zh : f.help_zh}</div>
                  )}
                </div>
              ))}
              <div className="pt-2 border-t border-[var(--border)] space-y-2">
                <Label className="text-[11px] block">{t('可选：自动创建反向代理域名与 HTTPS 证书', 'Optional: Auto Reverse Proxy & HTTPS')}</Label>
                <Input
                  className="mono h-8 w-full"
                  placeholder={t('域名（如 app.example.com，留空跳过）', 'Domain (e.g. app.example.com, optional)')}
                  value={instDomain}
                  onChange={(e) => setInstDomain(e.target.value)}
                />
                {instDomain.trim() && (
                  <HeroCheckbox
                    checked={instAutoSSL}
                    onChange={setInstAutoSSL}
                    label={t('自动通过 HTTP-01 申请 Let\'s Encrypt 证书并强制 HTTPS', 'Auto-issue Let\'s Encrypt cert (HTTP-01) & force HTTPS')}
                  />
                )}
              </div>
              <div className="pt-1 border-t border-[var(--border)]">
                <button
                  type="button"
                  className="text-[11px] text-[var(--text-muted)] hover:underline cursor-pointer"
                  onClick={() => setShowYaml((v) => !v)}
                >
                  {showYaml ? '▾ ' : '▸ '}
                  {t('高级：查看 / 编辑 Compose YAML', 'Advanced: View / Edit Compose YAML')}
                </button>
                {showYaml && (
                  <TextArea
                    className="mono text-[11px] w-full min-h-[160px] mt-2"
                    value={customYaml}
                    onChange={(e) => setCustomYaml(e.target.value)}
                  />
                )}
              </div>
              <div className="text-[11px] text-[var(--text-subtle)]">
                {t('将部署到当前节点：', 'Target node: ')}<span className="mono">{getActiveNodeId()}</span>
              </div>
              <Button size="sm" variant="primary" fullWidth isDisabled={installing} onPress={doInstall}>
                {installing ? t('提交中...', 'Deploying...') : t('立即安装并启动', 'Install & Start')}
              </Button>
            </div>
          )}
        </Modal>
      )}

      {importModal && (
        <Modal title={t('导入 Compose / CasaOS / 1Panel 模板', 'Import Compose / CasaOS / 1Panel Template')} onClose={() => setImportModal(false)} widthClass="max-w-lg">
          <div className="space-y-3">
            <div className="text-[11px] text-[var(--text-muted)]">
              {t('自动识别 ${VAR:-default} 占位符与端口/密码特征，生成可表单安装的自定义模板。', 'Automatically parses ${VAR:-default} placeholders into typed form fields.')}
            </div>
            <div className="grid grid-cols-2 gap-2">
              <Input className="h-8 w-full" placeholder={t('应用名称（可选）', 'App Name (optional)')} value={impName} onChange={(e) => setImpName(e.target.value)} />
              <Input className="h-8 w-full" placeholder={t('分类（可选）', 'Category (optional)')} value={impCategory} onChange={(e) => setImpCategory(e.target.value)} />
            </div>
            <TextArea
              className="mono text-[11px] w-full min-h-[180px]"
              placeholder="services:\n  app:\n    image: ..."
              value={impYaml}
              onChange={(e) => setImpYaml(e.target.value)}
            />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setImportModal(false)}>{t('取消', 'Cancel')}</Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  await api('/api/v1/apps/templates/import-compose', {
                    method: 'POST',
                    nodeId: 'local',
                    body: JSON.stringify({ name: impName, category: impCategory, compose_yaml: impYaml }),
                  })
                  toast(t('模板已导入到应用市场', 'Template imported'))
                  setImportModal(false)
                  load()
                }}
              >
                {t('解析并导入', 'Parse & Import')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {srcModal && (
        <Modal title={t('管理远程模板仓库源', 'Manage App Store Sources')} onClose={() => setSrcModal(false)} widthClass="max-w-lg">
          <div className="space-y-3">
            <div className="text-[11px] text-[var(--text-muted)]">
              {t('每行一个 index.json 地址，支持官方仓库与社区自建源。', 'One index.json URL per line. Supports official and community feeds.')}
            </div>
            <TextArea className="mono text-[11px] w-full min-h-[120px]" value={sourcesText} onChange={(e) => setSourcesText(e.target.value)} />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setSrcModal(false)}>{t('取消', 'Cancel')}</Button>
              <Button size="sm" variant="primary" onPress={saveSources}>{t('保存', 'Save')}</Button>
            </div>
          </div>
        </Modal>
      )}

      {uninstallTarget && (
        <Modal title={t(`卸载 ${uninstallTarget.name}`, `Uninstall ${uninstallTarget.name}`)} onClose={() => setUninstallTarget(null)} widthClass="max-w-md">
          <div className="space-y-3">
            <div className="text-[12px]">{t('确认停止并移除该应用实例？', 'Stop and remove this app instance?')}</div>
            <HeroCheckbox
              checked={keepData}
              onChange={setKeepData}
              label={t('保留数据目录（推荐，方便重装或恢复）', 'Keep data directory (recommended)')}
            />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setUninstallTarget(null)}>{t('取消', 'Cancel')}</Button>
              <Button size="sm" variant="danger" onPress={doUninstall}>{t('确认卸载', 'Uninstall')}</Button>
            </div>
          </div>
        </Modal>
      )}
      {confirmDialog}
    </div>
  )
}
