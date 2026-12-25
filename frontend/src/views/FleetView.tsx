import { useEffect, useMemo, useState } from 'react'
import { Button, Card, Chip, Input, Label, TextArea } from '@heroui/react'
import { RefreshCw, Send } from 'lucide-react'
import { api, fmtTime } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { HeroCheckbox, HeroSelect, HeroTabs, LoadingCard, StatusDot, ViewportCard, useConfirmDialog } from '../components/UiPrimitives'
import { FleetBillingTab, FleetLatencyTab } from './FleetLatencyBilling'
import { CostReportTab } from '../components/cost/CostReportTab'

interface FleetNodeOpt {
  id: string
  name: string
  node_group?: string
  status: string
  is_local?: boolean
}

interface FleetContainer {
  node_id: string
  node_name: string
  node_group?: string
  id: string
  name: string
  image: string
  state: string
  status: string
  ports: string
}

interface FleetSite {
  node_id: string
  node_name: string
  id: string
  name: string
  domains?: string[]
  site_type: string
  proxy_target?: string
  https_enabled: boolean
  enabled: boolean
  status: string
}

interface FleetCert {
  id: string
  primary_domain: string
  domains?: string[]
  source: string
  node_id: string
  node_name: string
  issuer: string
  not_after: number
  days_left: number
  auto_renew: boolean
  renew_status: string
}

interface FleetAlert {
  id: number
  node_id: string
  node_name: string
  category: string
  level: string
  title: string
  message: string
  ai_analysis?: string
  created_at: number
}

interface NodeErr {
  node_id: string
  node_name: string
  error: string
}

export function FleetView({
  nodes,
  toast,
  isViewer,
  mode = 'resources',
}: {
  nodes: FleetNodeOpt[]
  toast: (m: string, err?: boolean) => void
  isViewer: boolean
  mode?: 'resources' | 'analytics' | 'deploy'
}) {
  const { t } = useI18n()
  const { confirm, confirmDialog } = useConfirmDialog()
  const [resSub, setResSub] = useState<'containers' | 'websites' | 'certs' | 'alerts'>('containers')
  const [anaSub, setAnaSub] = useState<'latency' | 'billing' | 'cost'>('latency')
  const [loading, setLoading] = useState(false)
  const [q, setQ] = useState('')
  const [nodeFilter, setNodeFilter] = useState('__all__')

  const [containers, setContainers] = useState<FleetContainer[]>([])
  const [websites, setWebsites] = useState<FleetSite[]>([])
  const [certs, setCerts] = useState<FleetCert[]>([])
  const [alerts, setAlerts] = useState<FleetAlert[]>([])
  const [errs, setErrs] = useState<NodeErr[]>([])

  // Batch compose deploy state
  const [selNodes, setSelNodes] = useState<Record<string, boolean>>({ local: true })
  const [stackName, setStackName] = useState('')
  const [composeYaml, setComposeYaml] = useState('services:\n  app:\n    image: nginx:alpine\n    restart: unless-stopped\n')
  const [composeEnv, setComposeEnv] = useState('')
  const [deploying, setDeploying] = useState(false)

  const groups = useMemo(() => {
    const s = new Set<string>()
    for (const n of nodes) {
      if (n.node_group) s.add(n.node_group)
    }
    return Array.from(s)
  }, [nodes])

  const loadSub = async (target = resSub) => {
    if (mode !== 'resources') return
    setLoading(true)
    setErrs([])
    try {
      if (target === 'containers') {
        const res = await api<{ items: FleetContainer[]; errors?: NodeErr[] }>('/api/v1/fleet/containers', { nodeId: 'local' })
        setContainers(res.items || [])
        setErrs(res.errors || [])
      } else if (target === 'websites') {
        const res = await api<{ items: FleetSite[]; errors?: NodeErr[] }>('/api/v1/fleet/websites', { nodeId: 'local' })
        setWebsites(res.items || [])
        setErrs(res.errors || [])
      } else if (target === 'certs') {
        const res = await api<{ items: FleetCert[] }>('/api/v1/fleet/certs', { nodeId: 'local' })
        setCerts(res.items || [])
      } else if (target === 'alerts') {
        const nf = nodeFilter === '__all__' ? '' : nodeFilter
        const qs = nf ? `?node_id=${encodeURIComponent(nf)}&limit=100` : '?limit=100'
        const res = await api<{ items: FleetAlert[] }>(`/api/v1/fleet/alerts${qs}`, { nodeId: 'local' })
        setAlerts(res.items || [])
      }
    } catch {
      // handled by toast
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    if (mode === 'resources') {
      loadSub(resSub)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [mode, resSub, nodeFilter])

  const doContainerAct = async (c: FleetContainer, action: 'start' | 'stop' | 'restart') => {
    try {
      await api(`/api/v1/docker/containers/${encodeURIComponent(c.id)}/${action}`, {
        method: 'POST',
        nodeId: c.node_id,
      })
      toast(t(`已对 ${c.node_name}/${c.name} 执行 ${action}`, `Executed ${action} on ${c.node_name}/${c.name}`))
      loadSub('containers')
    } catch {
      // handled
    }
  }

  const doFleetDeploy = async () => {
    const ids = Object.entries(selNodes).filter(([, v]) => v).map(([k]) => k)
    if (ids.length === 0 || !stackName.trim() || !composeYaml.trim()) {
      toast(t('请选择至少一台节点并填写栈名与 Compose YAML', 'Select at least one node and fill stack name & YAML'), true)
      return
    }
    confirm({
      title: t('确认跨节点下发 Compose', 'Confirm Fleet Compose Deploy'),
      message: t(`即将向 ${ids.length} 台节点下发并启动栈「${stackName.trim()}」。`, `Deploy stack "${stackName.trim()}" to ${ids.length} node(s)?`),
      onConfirm: async () => {
        setDeploying(true)
        try {
          await api('/api/v1/fleet/compose-deploy', {
            method: 'POST',
            nodeId: 'local',
            confirm: true,
            body: JSON.stringify({
              node_ids: ids,
              name: stackName.trim(),
              compose_yaml: composeYaml,
              env: composeEnv,
            }),
          })
          toast(t('跨节点部署任务已启动，可在任务抽屉查看实时日志', 'Fleet deploy task started; check Tasks drawer for logs'))
        } finally {
          setDeploying(false)
        }
      },
    })
  }

  const nf = nodeFilter === '__all__' ? '' : nodeFilter
  const ql = q.trim().toLowerCase()
  const filteredContainers = containers.filter(
    (c) =>
      (!nf || c.node_id === nf) &&
      (!ql || c.name.toLowerCase().includes(ql) || c.image.toLowerCase().includes(ql) || c.node_name.toLowerCase().includes(ql)),
  )
  const filteredSites = websites.filter(
    (s) =>
      (!nf || s.node_id === nf) &&
      (!ql || s.name.toLowerCase().includes(ql) || (s.domains || []).join(',').toLowerCase().includes(ql) || s.node_name.toLowerCase().includes(ql)),
  )
  const filteredCerts = certs.filter(
    (c) => !ql || c.primary_domain.toLowerCase().includes(ql) || c.node_name.toLowerCase().includes(ql),
  )

  if (mode === 'analytics') {
    return (
      <div className="space-y-3">
        <HeroTabs
          variant="secondary"
          value={anaSub}
          onChange={(v) => setAnaSub(v as typeof anaSub)}
          items={[
            { key: 'latency', label: t('延迟曲线', 'Latency') },
            { key: 'billing', label: t('资产账单', 'Billing') },
            { key: 'cost', label: t('成本报表', 'Cost Report') },
          ]}
        />
        {anaSub === 'latency' && <FleetLatencyTab toast={toast} isViewer={isViewer} />}
        {anaSub === 'billing' && <FleetBillingTab toast={toast} isViewer={isViewer} />}
        {anaSub === 'cost' && <CostReportTab toast={toast} isViewer={isViewer} />}
      </div>
    )
  }

  if (mode === 'deploy' && !isViewer) {
    return (
      <>
        <ViewportCard
          header={<span className="font-semibold text-[12px]">{t('批量下发 Compose 栈到多台节点', 'Batch Compose Deploy')}</span>}
          bodyClassName="p-4 space-y-3.5"
        >
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="text-[11px] text-[var(--text-muted)] mr-1">{t('按分组快选：', 'Select group:')}</span>
            <Button
              size="sm"
              variant="outline"
              onPress={() => {
                const next: Record<string, boolean> = {}
                for (const n of nodes) if (n.is_local || n.status === 'online') next[n.id] = true
                setSelNodes(next)
              }}
            >
              {t('全部在线', 'All Online')}
            </Button>
            {groups.map((g) => (
              <Button
                key={g}
                size="sm"
                variant="outline"
                onPress={() => {
                  const next = { ...selNodes }
                  for (const n of nodes) if (n.node_group === g) next[n.id] = true
                  setSelNodes(next)
                }}
              >
                + {g}
              </Button>
            ))}
            <Button size="sm" variant="outline" onPress={() => setSelNodes({})}>{t('清空', 'Clear')}</Button>
          </div>
          <div className="flex flex-wrap gap-3">
            {nodes.map((n) => (
              <HeroCheckbox
                key={n.id}
                checked={Boolean(selNodes[n.id])}
                onChange={(v) => setSelNodes((prev) => ({ ...prev, [n.id]: v }))}
                label={`${n.name}${n.node_group ? ` (${n.node_group})` : ''}`}
              />
            ))}
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <Label className="text-[11px] mb-1 block">{t('Compose 栈名称', 'Stack Name')}</Label>
              <Input className="mono h-8 w-full" placeholder="my-agent-stack" value={stackName} onChange={(e) => setStackName(e.target.value)} />
            </div>
          </div>
          <div>
            <Label className="text-[11px] mb-1 block">docker-compose.yml</Label>
            <TextArea className="mono text-[11px] w-full min-h-[160px]" value={composeYaml} onChange={(e) => setComposeYaml(e.target.value)} />
          </div>
          <div>
            <Label className="text-[11px] mb-1 block">.env ({t('可选', 'optional')})</Label>
            <TextArea className="mono text-[11px] w-full min-h-[70px]" value={composeEnv} onChange={(e) => setComposeEnv(e.target.value)} />
          </div>
          <div className="flex justify-end">
            <Button size="sm" variant="primary" isDisabled={deploying} onPress={doFleetDeploy}>
              <Send className="w-3.5 h-3.5 mr-1" />
              {t('批量下发并启动', 'Deploy to Selected Nodes')}
            </Button>
          </div>
        </ViewportCard>
        {confirmDialog}
      </>
    )
  }

  return (
    <div className="flex-1 min-h-0 flex flex-col gap-3">
      {errs.length > 0 && (
        <div className="shrink-0 rounded-xl border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-[11px] text-amber-600 dark:text-amber-300">
          {t('部分节点获取失败：', 'Some nodes failed: ')}
          {errs.map((e) => `${e.node_name} (${e.error})`).join(' · ')}
        </div>
      )}

      <ViewportCard
        header={
          <div className="flex flex-wrap items-center justify-between gap-2 w-full">
            <HeroTabs
              variant="secondary"
              value={resSub}
              onChange={(v) => setResSub(v as typeof resSub)}
              items={[
                { key: 'containers', label: t('容器', 'Containers') },
                { key: 'websites', label: t('网站', 'Websites') },
                { key: 'certs', label: t('证书', 'Certs') },
                { key: 'alerts', label: t('告警', 'Alerts') },
              ]}
            />
            <div className="flex flex-wrap items-center gap-2">
              <Input
                className="h-8 w-44 text-[12px]"
                placeholder={t('搜索名称/域名/节点...', 'Filter name/domain/node...')}
                value={q}
                onChange={(e) => setQ(e.target.value)}
              />
              {resSub !== 'certs' && (
                <HeroSelect
                  size="sm"
                  className="w-36"
                  ariaLabel={t('节点筛选', 'Filter node')}
                  value={nodeFilter}
                  onChange={setNodeFilter}
                  options={[
                    { value: '__all__', label: t('全部节点', 'All nodes') },
                    ...nodes.map((n) => ({ value: n.id, label: n.name })),
                  ]}
                />
              )}
              <Button size="sm" variant="outline" isIconOnly aria-label={t('刷新', 'Refresh')} onPress={() => loadSub(resSub)}>
                <RefreshCw className="w-3.5 h-3.5" />
              </Button>
            </div>
          </div>
        }
        bodyClassName={resSub === 'alerts' ? 'p-4 space-y-2' : ''}
      >
        {loading && (
          <div className="p-4">
            <LoadingCard rows={5} />
          </div>
        )}

        {!loading && resSub === 'containers' && (
          <div className="table-wrap">
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('节点', 'Node')}</th>
                  <th>{t('容器', 'Container')}</th>
                  <th className="hidden sm:table-cell">{t('镜像', 'Image')}</th>
                  <th>{t('状态', 'State')}</th>
                  {!isViewer && <th className="text-right">{t('操作', 'Actions')}</th>}
                </tr>
              </thead>
              <tbody>
                {filteredContainers.map((c) => (
                  <tr key={`${c.node_id}:${c.id}`}>
                    <td className="whitespace-nowrap">
                      <span className="font-medium">{c.node_name}</span>
                      {c.node_group && <span className="ml-1.5 text-[10px] text-[var(--text-muted)]">[{c.node_group}]</span>}
                    </td>
                    <td className="mono">{c.name}</td>
                    <td className="mono text-[11px] text-[var(--text-muted)] hidden sm:table-cell max-w-[240px] truncate">{c.image}</td>
                    <td className="whitespace-nowrap">
                      <span className="inline-flex items-center gap-1.5">
                        <StatusDot ok={c.state === 'running'} />
                        <span className="mono text-[11px]">{c.state}</span>
                      </span>
                    </td>
                    {!isViewer && (
                      <td className="text-right whitespace-nowrap space-x-1">
                        {c.state === 'running' ? (
                          <Button size="sm" variant="outline" onPress={() => doContainerAct(c, 'stop')}>{t('停止', 'Stop')}</Button>
                        ) : (
                          <Button size="sm" variant="outline" onPress={() => doContainerAct(c, 'start')}>{t('启动', 'Start')}</Button>
                        )}
                        <Button size="sm" variant="outline" onPress={() => doContainerAct(c, 'restart')}>{t('重启', 'Restart')}</Button>
                      </td>
                    )}
                  </tr>
                ))}
                {filteredContainers.length === 0 && (
                  <tr><td colSpan={5} className="p-8 text-center text-[var(--text-muted)]">{t('暂无容器数据', 'No containers')}</td></tr>
                )}
              </tbody>
            </table>
          </div>
        )}

        {!loading && resSub === 'websites' && (
          <div className="table-wrap">
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('节点', 'Node')}</th>
                  <th>{t('站点 / 域名', 'Site / Domains')}</th>
                  <th>{t('类型', 'Type')}</th>
                  <th>HTTPS</th>
                  <th>{t('状态', 'Status')}</th>
                </tr>
              </thead>
              <tbody>
                {filteredSites.map((s) => (
                  <tr key={`${s.node_id}:${s.id}`}>
                    <td className="font-medium whitespace-nowrap">{s.node_name}</td>
                    <td>
                      <div className="font-medium">{s.name}</div>
                      <div className="mono text-[11px] text-[var(--text-muted)]">{(s.domains || []).join(', ')}</div>
                    </td>
                    <td><Chip size="sm" variant="soft">{s.site_type}</Chip></td>
                    <td className="mono text-[11px]">{s.https_enabled ? 'TLS' : 'HTTP'}</td>
                    <td><span className="inline-flex items-center gap-1.5"><StatusDot ok={s.enabled} /> {s.status}</span></td>
                  </tr>
                ))}
                {filteredSites.length === 0 && (
                  <tr><td colSpan={5} className="p-8 text-center text-[var(--text-muted)]">{t('暂无网站数据', 'No websites')}</td></tr>
                )}
              </tbody>
            </table>
          </div>
        )}

        {!loading && resSub === 'certs' && (
          <div className="table-wrap">
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('主域名', 'Domain')}</th>
                  <th>{t('签发节点', 'Node')}</th>
                  <th>{t('剩余天数', 'Days Left')}</th>
                  <th className="hidden sm:table-cell">{t('过期时间', 'Expires')}</th>
                  <th>{t('自动续期', 'Auto Renew')}</th>
                </tr>
              </thead>
              <tbody>
                {filteredCerts.map((c) => (
                  <tr key={c.id}>
                    <td className="mono font-medium">{c.primary_domain}</td>
                    <td>{c.node_name}</td>
                    <td>
                      <Chip size="sm" color={c.days_left <= 7 ? 'danger' : c.days_left <= 14 ? 'warning' : 'success'} variant="soft">
                        {c.days_left}d
                      </Chip>
                    </td>
                    <td className="mono text-[11px] hidden sm:table-cell">{fmtTime(c.not_after)}</td>
                    <td className="text-[11px]">{c.auto_renew ? t('开启', 'On') : t('关闭', 'Off')} · {c.renew_status}</td>
                  </tr>
                ))}
                {filteredCerts.length === 0 && (
                  <tr><td colSpan={5} className="p-8 text-center text-[var(--text-muted)]">{t('暂无证书数据', 'No certificates')}</td></tr>
                )}
              </tbody>
            </table>
          </div>
        )}

        {!loading && resSub === 'alerts' && (
          <>
            {alerts.map((a) => (
              <Card key={a.id} className="panel-surface p-3 space-y-1 shadow-none">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-center gap-2 min-w-0">
                    <Chip size="sm" variant="soft" color={a.level === 'critical' ? 'danger' : a.level === 'recovery' ? 'success' : 'warning'}>
                      {a.level}
                    </Chip>
                    <span className="text-[11px] mono text-[var(--text-muted)]">{a.node_name}</span>
                    <span className="font-medium text-[12px] truncate">{a.title}</span>
                  </div>
                  <span className="mono text-[11px] text-[var(--text-muted)]">{fmtTime(a.created_at)}</span>
                </div>
                <div className="text-[11px] text-[var(--text-muted)] whitespace-pre-wrap break-words">{a.message}</div>
              </Card>
            ))}
            {alerts.length === 0 && (
              <div className="p-8 text-center text-[12px] text-[var(--text-muted)]">{t('暂无告警事件', 'No alert events')}</div>
            )}
          </>
        )}
      </ViewportCard>
      {confirmDialog}
    </div>
  )
}
