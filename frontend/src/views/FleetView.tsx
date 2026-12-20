import { useEffect, useMemo, useState } from 'react'
import { Button, Card, Chip, Input, Label, TextArea } from '@heroui/react'
import { RefreshCw, Send } from 'lucide-react'
import { api, fmtTime } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { HeroCheckbox, HeroTabs, LoadingCard, StatusDot, useConfirmDialog } from '../components/UiPrimitives'
import { FleetBillingTab, FleetLatencyTab } from './FleetLatencyBilling'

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
}: {
  nodes: FleetNodeOpt[]
  toast: (m: string, err?: boolean) => void
  isViewer: boolean
}) {
  const { t } = useI18n()
  const { confirm, confirmDialog } = useConfirmDialog()
  const [sub, setSub] = useState<'containers' | 'websites' | 'certs' | 'alerts' | 'latency' | 'billing' | 'deploy'>('containers')
  const [loading, setLoading] = useState(false)
  const [q, setQ] = useState('')
  const [nodeFilter, setNodeFilter] = useState('')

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

  const loadSub = async (target = sub) => {
    if (target === 'deploy' || target === 'latency' || target === 'billing') return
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
        const qs = nodeFilter ? `?node_id=${encodeURIComponent(nodeFilter)}&limit=100` : '?limit=100'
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
    loadSub(sub)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sub, nodeFilter])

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

  const ql = q.trim().toLowerCase()
  const filteredContainers = containers.filter(
    (c) =>
      (!nodeFilter || c.node_id === nodeFilter) &&
      (!ql || c.name.toLowerCase().includes(ql) || c.image.toLowerCase().includes(ql) || c.node_name.toLowerCase().includes(ql)),
  )
  const filteredSites = websites.filter(
    (s) =>
      (!nodeFilter || s.node_id === nodeFilter) &&
      (!ql || s.name.toLowerCase().includes(ql) || (s.domains || []).join(',').toLowerCase().includes(ql) || s.node_name.toLowerCase().includes(ql)),
  )
  const filteredCerts = certs.filter(
    (c) => !ql || c.primary_domain.toLowerCase().includes(ql) || c.node_name.toLowerCase().includes(ql),
  )

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <HeroTabs
          value={sub}
          onChange={(v) => setSub(v as typeof sub)}
          items={[
            { key: 'containers', label: t('全部容器', 'Containers') },
            { key: 'websites', label: t('全部网站', 'Websites') },
            { key: 'certs', label: t('全部证书', 'Certs') },
            { key: 'alerts', label: t('全部告警', 'Alerts') },
            { key: 'latency', label: t('延迟曲线', 'Latency') },
            { key: 'billing', label: t('资产账单', 'Billing') },
            ...(!isViewer ? [{ key: 'deploy', label: t('批量下发 Compose', 'Batch Compose') }] : []),
          ]}
        />
        {sub !== 'deploy' && sub !== 'latency' && sub !== 'billing' && (
          <div className="flex flex-wrap items-center gap-2">
            <Input
              className="h-8 w-44 text-[12px]"
              placeholder={t('搜索名称/域名/节点...', 'Filter name/domain/node...')}
              value={q}
              onChange={(e) => setQ(e.target.value)}
            />
            {sub !== 'certs' && (
              <select
                className="h-8 rounded-lg border border-[var(--border)] bg-[var(--surface-2)] px-2 text-[12px]"
                value={nodeFilter}
                onChange={(e) => setNodeFilter(e.target.value)}
              >
                <option value="">{t('全部节点', 'All nodes')}</option>
                {nodes.map((n) => (
                  <option key={n.id} value={n.id}>{n.name}</option>
                ))}
              </select>
            )}
            <Button size="sm" variant="outline" onPress={() => loadSub(sub)}>
              <RefreshCw className="w-3.5 h-3.5" />
            </Button>
          </div>
        )}
      </div>

      {errs.length > 0 && (
        <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-[11px] text-amber-600 dark:text-amber-300">
          {t('部分节点获取失败：', 'Some nodes failed: ')}
          {errs.map((e) => `${e.node_name} (${e.error})`).join(' · ')}
        </div>
      )}

      {loading && <LoadingCard />}

      {!loading && sub === 'containers' && (
        <Card className="panel-card overflow-x-auto">
          <table className="w-full text-[12px]">
            <thead className="border-b border-[var(--border)] text-[11px] text-[var(--text-muted)]">
              <tr>
                <th className="text-left p-2.5">{t('节点', 'Node')}</th>
                <th className="text-left p-2.5">{t('容器', 'Container')}</th>
                <th className="text-left p-2.5 hidden sm:table-cell">{t('镜像', 'Image')}</th>
                <th className="text-left p-2.5">{t('状态', 'State')}</th>
                {!isViewer && <th className="text-right p-2.5">{t('操作', 'Actions')}</th>}
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border)]">
              {filteredContainers.map((c) => (
                <tr key={`${c.node_id}:${c.id}`}>
                  <td className="p-2.5 whitespace-nowrap">
                    <span className="font-medium">{c.node_name}</span>
                    {c.node_group && <span className="ml-1.5 text-[10px] text-[var(--text-muted)]">[{c.node_group}]</span>}
                  </td>
                  <td className="p-2.5 mono">{c.name}</td>
                  <td className="p-2.5 mono text-[11px] text-[var(--text-muted)] hidden sm:table-cell max-w-[240px] truncate">{c.image}</td>
                  <td className="p-2.5 whitespace-nowrap">
                    <span className="inline-flex items-center gap-1.5">
                      <StatusDot ok={c.state === 'running'} />
                      <span className="mono text-[11px]">{c.state}</span>
                    </span>
                  </td>
                  {!isViewer && (
                    <td className="p-2.5 text-right whitespace-nowrap space-x-1">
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
                <tr><td colSpan={5} className="p-6 text-center text-[var(--text-muted)]">{t('暂无容器数据', 'No containers')}</td></tr>
              )}
            </tbody>
          </table>
        </Card>
      )}

      {!loading && sub === 'websites' && (
        <Card className="panel-card overflow-x-auto">
          <table className="w-full text-[12px]">
            <thead className="border-b border-[var(--border)] text-[11px] text-[var(--text-muted)]">
              <tr>
                <th className="text-left p-2.5">{t('节点', 'Node')}</th>
                <th className="text-left p-2.5">{t('站点 / 域名', 'Site / Domains')}</th>
                <th className="text-left p-2.5">{t('类型', 'Type')}</th>
                <th className="text-left p-2.5">HTTPS</th>
                <th className="text-left p-2.5">{t('状态', 'Status')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border)]">
              {filteredSites.map((s) => (
                <tr key={`${s.node_id}:${s.id}`}>
                  <td className="p-2.5 font-medium whitespace-nowrap">{s.node_name}</td>
                  <td className="p-2.5">
                    <div className="font-medium">{s.name}</div>
                    <div className="mono text-[11px] text-[var(--text-muted)]">{(s.domains || []).join(', ')}</div>
                  </td>
                  <td className="p-2.5"><Chip size="sm" variant="soft">{s.site_type}</Chip></td>
                  <td className="p-2.5 mono text-[11px]">{s.https_enabled ? 'TLS' : 'HTTP'}</td>
                  <td className="p-2.5"><StatusDot ok={s.enabled} /> {s.status}</td>
                </tr>
              ))}
              {filteredSites.length === 0 && (
                <tr><td colSpan={5} className="p-6 text-center text-[var(--text-muted)]">{t('暂无网站数据', 'No websites')}</td></tr>
              )}
            </tbody>
          </table>
        </Card>
      )}

      {!loading && sub === 'certs' && (
        <Card className="panel-card overflow-x-auto">
          <table className="w-full text-[12px]">
            <thead className="border-b border-[var(--border)] text-[11px] text-[var(--text-muted)]">
              <tr>
                <th className="text-left p-2.5">{t('主域名', 'Domain')}</th>
                <th className="text-left p-2.5">{t('签发节点', 'Node')}</th>
                <th className="text-left p-2.5">{t('剩余天数', 'Days Left')}</th>
                <th className="text-left p-2.5 hidden sm:table-cell">{t('过期时间', 'Expires')}</th>
                <th className="text-left p-2.5">{t('自动续期', 'Auto Renew')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border)]">
              {filteredCerts.map((c) => (
                <tr key={c.id}>
                  <td className="p-2.5 mono font-medium">{c.primary_domain}</td>
                  <td className="p-2.5">{c.node_name}</td>
                  <td className="p-2.5">
                    <Chip size="sm" color={c.days_left <= 7 ? 'danger' : c.days_left <= 14 ? 'warning' : 'success'} variant="soft">
                      {c.days_left}d
                    </Chip>
                  </td>
                  <td className="p-2.5 mono text-[11px] hidden sm:table-cell">{fmtTime(c.not_after)}</td>
                  <td className="p-2.5 text-[11px]">{c.auto_renew ? t('开启', 'On') : t('关闭', 'Off')} · {c.renew_status}</td>
                </tr>
              ))}
              {filteredCerts.length === 0 && (
                <tr><td colSpan={5} className="p-6 text-center text-[var(--text-muted)]">{t('暂无证书数据', 'No certificates')}</td></tr>
              )}
            </tbody>
          </table>
        </Card>
      )}

      {!loading && sub === 'alerts' && (
        <div className="space-y-2">
          {alerts.map((a) => (
            <Card key={a.id} className="panel-card p-3 space-y-1">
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
            <Card className="panel-card p-6 text-center text-[12px] text-[var(--text-muted)]">{t('暂无告警事件', 'No alert events')}</Card>
          )}
        </div>
      )}

      {!loading && sub === 'latency' && <FleetLatencyTab toast={toast} isViewer={isViewer} />}
      {!loading && sub === 'billing' && <FleetBillingTab toast={toast} isViewer={isViewer} />}

      {sub === 'deploy' && !isViewer && (
        <Card className="panel-card p-4 space-y-3">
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
        </Card>
      )}
      {confirmDialog}
    </div>
  )
}
