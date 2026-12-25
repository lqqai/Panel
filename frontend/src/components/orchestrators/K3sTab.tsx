import { useCallback, useEffect, useMemo, useState } from 'react'
import { Button, Chip, Input, Label, Spinner } from '@heroui/react'
import { Boxes, RefreshCw } from 'lucide-react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { useVisibilityInterval } from '../../hooks/useVisibilityInterval'
import { CodeEditor } from '../CodeEditor'
import { EmptyBox, HeroCheckbox, HeroSelect, HeroTabs, LoadingCard, Modal, ViewportCard } from '../UiPrimitives'
import { OrchestratorLogsModal } from './OrchestratorLogsModal'
import {
  filterRows,
  formatAge,
  isK8sNamespace,
  parseReplicaInput,
  podTone,
  replicaTone,
  runtimeReasonText,
  toneChipColor,
} from './orchestratorHelpers'
import type {
  K3sDeployment,
  K3sIngress,
  K3sKind,
  K3sNamespace,
  K3sNode,
  K3sOverview,
  K3sPod,
  K3sService,
  K3sStatus,
  Tone,
} from './orchestratorTypes'

type ConfirmFn = (opts: { title: string; message: string; danger?: boolean; confirmText?: string; onConfirm: () => Promise<void> | void }) => void

interface OverviewResp {
  available: boolean
  status?: K3sStatus
  overview?: K3sOverview
}

interface ResourcesResp<T> {
  available: boolean
  status?: K3sStatus
  kind: K3sKind
  namespace: string
  items: T[]
}

const DEFAULT_APPLY_YAML = `apiVersion: v1
kind: ConfigMap
metadata:
  name: demo-config
data:
  hello: world
`

function ToneChip({ tone, children }: { tone: Tone; children: React.ReactNode }) {
  return (
    <Chip size="sm" variant="soft" color={toneChipColor(tone)} className="px-2 mono">
      {children}
    </Chip>
  )
}

function MetricCard({ label, value, sub }: { label: string; value: string; sub?: string }) {
  return (
    <div className="panel-surface px-3 py-2.5">
      <div className="text-[11px] text-[var(--text-subtle)]">{label}</div>
      <div className="mt-0.5 text-[18px] font-semibold tabular-nums leading-tight">{value}</div>
      {sub && <div className="mt-0.5 text-[11px] text-[var(--text-muted)] tabular-nums">{sub}</div>}
    </div>
  )
}

export function K3sTab({
  isViewer,
  toast,
  confirm,
}: {
  isViewer: boolean
  toast: (m: string, err?: boolean) => void
  confirm: ConfirmFn
}) {
  const { t } = useI18n()
  const [kind, setKind] = useState<K3sKind>('pods')
  const [namespace, setNamespace] = useState('')
  const [query, setQuery] = useState('')
  const [loading, setLoading] = useState(true)
  const [available, setAvailable] = useState(true)
  const [status, setStatus] = useState<K3sStatus | null>(null)
  const [overview, setOverview] = useState<K3sOverview | null>(null)
  const [namespaces, setNamespaces] = useState<K3sNamespace[]>([])
  const [pods, setPods] = useState<K3sPod[]>([])
  const [deployments, setDeployments] = useState<K3sDeployment[]>([])
  const [services, setServices] = useState<K3sService[]>([])
  const [ingresses, setIngresses] = useState<K3sIngress[]>([])
  const [nodes, setNodes] = useState<K3sNode[]>([])
  const [busyKey, setBusyKey] = useState('')
  const [installing, setInstalling] = useState(false)

  const [scaleTarget, setScaleTarget] = useState<K3sDeployment | null>(null)
  const [scaleValue, setScaleValue] = useState('1')

  const [logTarget, setLogTarget] = useState<K3sPod | null>(null)
  const [logContainer, setLogContainer] = useState('')
  const [logPrevious, setLogPrevious] = useState(false)

  const [applyOpen, setApplyOpen] = useState(false)
  const [applyNs, setApplyNs] = useState('')
  const [applyYaml, setApplyYaml] = useState(DEFAULT_APPLY_YAML)
  const [applyBusy, setApplyBusy] = useState(false)
  const [dryRunOkKey, setDryRunOkKey] = useState('')
  const [dryRunOut, setDryRunOut] = useState('')
  const [applyOut, setApplyOut] = useState('')
  const [applyErr, setApplyErr] = useState('')

  const load = useCallback(async () => {
    try {
      const ov = await api<OverviewResp>('/api/v1/k3s/overview', { silentError: true })
      if (ov.status) setStatus(ov.status)
      if (ov.available === false) {
        setAvailable(false)
        setOverview(null)
        return
      }
      setAvailable(true)
      if (ov.overview) setOverview(ov.overview)

      const qs = new URLSearchParams({ kind })
      if (namespace && kind !== 'nodes' && kind !== 'namespaces') qs.set('namespace', namespace)

      const [res, nsRes] = await Promise.all([
        api<ResourcesResp<unknown>>(`/api/v1/k3s/resources?${qs.toString()}`, { silentError: true }),
        kind === 'namespaces'
          ? Promise.resolve(null)
          : api<ResourcesResp<K3sNamespace>>('/api/v1/k3s/resources?kind=namespaces', { silentError: true }),
      ])
      if (nsRes?.items) setNamespaces(nsRes.items)
      const items = (res.items || []) as never[]
      if (kind === 'pods') setPods(items)
      if (kind === 'deployments') setDeployments(items)
      if (kind === 'services') setServices(items)
      if (kind === 'ingresses') setIngresses(items)
      if (kind === 'nodes') setNodes(items)
      if (kind === 'namespaces') setNamespaces(items)
    } catch {
      // keep previous snapshot on transient errors
    } finally {
      setLoading(false)
    }
  }, [kind, namespace])

  useEffect(() => {
    setLoading(true)
    void load()
  }, [load])
  useVisibilityInterval(() => void load(), 8000, false)

  const runAction = async (key: string, fn: () => Promise<unknown>, okMsg: string) => {
    setBusyKey(key)
    try {
      await fn()
      toast(okMsg)
      await load()
    } catch {
      // api() surfaces error toast
    } finally {
      setBusyKey('')
    }
  }

  const submitScale = async () => {
    const n = parseReplicaInput(scaleValue)
    if (!scaleTarget || n === null) {
      toast(t('副本数应为 0-1000 的整数', 'Replicas must be an integer between 0 and 1000'), true)
      return
    }
    const target = scaleTarget
    setScaleTarget(null)
    await runAction(
      `scale:${target.namespace}/${target.name}`,
      () =>
        api(`/api/v1/k3s/deployments/${encodeURIComponent(target.namespace)}/${encodeURIComponent(target.name)}/scale`, {
          method: 'POST',
          body: JSON.stringify({ replicas: n }),
        }),
      t('{name} 已调整为 {n} 个副本', '{name} scaled to {n}', { name: `${target.namespace}/${target.name}`, n }),
    )
  }

  const applyKey = `${applyNs.trim()}\n${applyYaml}`
  const dryRunPassed = dryRunOkKey !== '' && dryRunOkKey === applyKey

  const runApply = async (dryRun: boolean) => {
    const ns = applyNs.trim()
    if (ns && !isK8sNamespace(ns)) {
      toast(t('命名空间格式无效（小写字母、数字与 -）', 'Invalid namespace (lowercase letters, digits, -)'), true)
      return
    }
    if (!applyYaml.trim()) {
      toast(t('请粘贴 YAML 清单', 'Paste a YAML manifest first'), true)
      return
    }
    setApplyBusy(true)
    setApplyErr('')
    if (dryRun) {
      setDryRunOkKey('')
      setDryRunOut('')
      setApplyOut('')
    }
    try {
      const res = await api<{ dry_run_output?: string; output?: string; applied?: boolean }>('/api/v1/k3s/apply', {
        method: 'POST',
        confirm: !dryRun,
        body: JSON.stringify({ yaml: applyYaml, namespace: ns, dry_run: dryRun }),
      })
      if (res?.dry_run_output) setDryRunOut(res.dry_run_output)
      if (dryRun) {
        setDryRunOkKey(applyKey)
        toast(t('服务端预检通过，可确认应用', 'Server dry-run passed — ready to apply'))
      } else {
        setApplyOut(res?.output || '')
        toast(t('YAML 已应用到集群', 'Manifest applied to cluster'))
        await load()
      }
    } catch (e) {
      setApplyErr(e instanceof Error ? e.message : String(e))
    } finally {
      setApplyBusy(false)
    }
  }

  const installK3s = () => {
    confirm({
      title: t('安装 K3s', 'Install K3s'),
      message: t(
        '将在当前节点下载并执行 K3s 官方安装脚本（国内区域自动启用 INSTALL_K3S_MIRROR=cn）。',
        'Downloads and runs the official K3s install script on this node (INSTALL_K3S_MIRROR=cn in the China region).',
      ),
      confirmText: t('开始安装', 'Install'),
      onConfirm: async () => {
        setInstalling(true)
        try {
          await api('/api/v1/k3s/install', { method: 'POST', confirm: true, body: JSON.stringify({}) })
          toast(t('已提交 K3s 安装任务，可在任务抽屉查看日志', 'K3s install task started — follow it in the Tasks drawer'))
        } catch {
          // handled by api()
        } finally {
          setInstalling(false)
        }
      },
    })
  }

  const nsOptions = useMemo(
    () => [
      { value: '', label: t('全部命名空间', 'All namespaces') },
      ...namespaces.map((n) => ({ value: n.name, label: n.name })),
    ],
    [namespaces, t],
  )

  const podRows = useMemo(() => filterRows(pods, query, (p) => [p.namespace, p.name, p.status, p.node, p.pod_ip]), [pods, query])
  const depRows = useMemo(() => filterRows(deployments, query, (d) => [d.namespace, d.name, ...(d.images || [])]), [deployments, query])
  const svcRows = useMemo(() => filterRows(services, query, (s) => [s.namespace, s.name, s.type, s.cluster_ip, s.ports]), [services, query])
  const ingRows = useMemo(() => filterRows(ingresses, query, (i) => [i.namespace, i.name, i.class, ...(i.hosts || []), i.address]), [ingresses, query])
  const nodeRows = useMemo(() => filterRows(nodes, query, (n) => [n.name, n.status, n.roles, n.internal_ip, n.version]), [nodes, query])
  const nsRows = useMemo(() => filterRows(namespaces, query, (n) => [n.name, n.status]), [namespaces, query])

  if (loading && !overview && !status) return <LoadingCard rows={5} />

  if (!available) {
    const canInstall = !isViewer && Boolean(status?.supported && !status?.installed)
    return (
      <EmptyBox
        icon={<Boxes className="w-5 h-5" />}
        title={t('K3s 当前不可用', 'K3s Not Available')}
        description={
          (status && runtimeReasonText(status.reason_code, t)) ||
          t('当前节点未检测到可用的 K3s 控制面或 kubeconfig。', 'No usable K3s control plane or kubeconfig was found on this node.')
        }
        action={
          canInstall ? (
            <Button size="sm" variant="primary" isDisabled={installing} onPress={installK3s}>
              {installing && <Spinner size="sm" color="current" />}
              {t('一键安装 K3s', 'Install K3s')}
            </Button>
          ) : undefined
        }
      />
    )
  }

  return (
    <div className="flex-1 min-h-0 flex flex-col gap-3">
      {overview && (
        <div className="shrink-0 grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-2">
          <MetricCard label={t('节点', 'Nodes')} value={`${overview.nodes_ready}/${overview.nodes}`} sub={t('就绪', 'ready')} />
          <MetricCard label={t('工作负载', 'Deployments')} value={`${overview.deployments_ready}/${overview.deployments}`} sub={t('就绪', 'ready')} />
          <MetricCard label="Pods" value={`${overview.pods_running}/${overview.pods}`} sub={t('运行中', 'running')} />
          <MetricCard label="Services" value={String(overview.services)} />
          <MetricCard label="Ingresses" value={String(overview.ingresses)} />
          <MetricCard label={t('命名空间', 'Namespaces')} value={String(overview.namespaces)} />
        </div>
      )}

      {overview && overview.problems && overview.problems.length > 0 && (
        <div className="shrink-0 rounded-xl border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-[12px] flex flex-wrap items-center gap-x-3 gap-y-1">
          <span className="font-semibold text-[var(--text)]">{t('异常 Pod', 'Unhealthy Pods')} ({overview.problems.length})</span>
          <span className="mono text-[11px] text-[var(--text-muted)] break-all">
            {overview.problems.slice(0, 4).map((p) => `${p.namespace}/${p.name} (${p.status})`).join(' · ')}
            {overview.problems.length > 4 ? ` +${overview.problems.length - 4}` : ''}
          </span>
        </div>
      )}

      <div className="shrink-0 flex flex-wrap items-center justify-between gap-2">
        <HeroTabs
          variant="secondary"
          value={kind}
          onChange={(k) => setKind(k as K3sKind)}
          items={[
            { key: 'pods', label: 'Pods' },
            { key: 'deployments', label: 'Deployments' },
            { key: 'services', label: 'Services' },
            { key: 'ingresses', label: 'Ingresses' },
            { key: 'nodes', label: t('节点', 'Nodes') },
            { key: 'namespaces', label: t('命名空间', 'Namespaces') },
          ]}
        />
        <div className="flex flex-wrap items-center gap-2">
          {kind !== 'nodes' && kind !== 'namespaces' && (
            <HeroSelect
              aria-label={t('命名空间', 'Namespace')}
              className="w-40"
              value={namespace}
              onChange={setNamespace}
              options={nsOptions}
            />
          )}
          <Input
            className="h-8 w-40"
            placeholder={t('搜索…', 'Search…')}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            aria-label={t('搜索', 'Search')}
          />
          <Button size="sm" variant="outline" isIconOnly aria-label={t('刷新', 'Refresh')} onPress={() => void load()}>
            <RefreshCw className="w-3.5 h-3.5" />
          </Button>
          {!isViewer && (
            <Button
              size="sm"
              variant="primary"
              onPress={() => {
                setApplyErr('')
                setDryRunOut('')
                setApplyOut('')
                setDryRunOkKey('')
                setApplyOpen(true)
              }}
            >
              {t('+ Apply YAML', '+ Apply YAML')}
            </Button>
          )}
        </div>
      </div>

      <ViewportCard
        header={
          <span className="font-semibold text-[12px]">
            {kind === 'pods' && `Pods (${podRows.length})`}
            {kind === 'deployments' && `Deployments (${depRows.length})`}
            {kind === 'services' && `Services (${svcRows.length})`}
            {kind === 'ingresses' && `Ingresses (${ingRows.length})`}
            {kind === 'nodes' && `${t('节点', 'Nodes')} (${nodeRows.length})`}
            {kind === 'namespaces' && `${t('命名空间', 'Namespaces')} (${nsRows.length})`}
            {status?.version && <span className="ml-2 font-normal mono text-[var(--text-muted)]">{status.version}</span>}
          </span>
        }
      >
        <div className="table-wrap">
          {kind === 'pods' && (
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('命名空间', 'Namespace')}</th>
                  <th>{t('名称', 'Name')}</th>
                  <th>{t('状态', 'Status')}</th>
                  <th>Ready</th>
                  <th>{t('重启', 'Restarts')}</th>
                  <th>Node / IP</th>
                  <th>{t('存活', 'Age')}</th>
                  <th className="text-right">{t('操作', 'Actions')}</th>
                </tr>
              </thead>
              <tbody>
                {podRows.length === 0 && (
                  <tr>
                    <td colSpan={8} className="text-center text-[var(--text-subtle)] py-12">{t('暂无 Pod', 'No pods')}</td>
                  </tr>
                )}
                {podRows.map((p) => (
                  <tr key={`${p.namespace}/${p.name}`}>
                    <td className="mono text-[11px]">{p.namespace}</td>
                    <td className="mono text-[12px] font-medium break-all">{p.name}</td>
                    <td><ToneChip tone={podTone(p.status)}>{p.status}</ToneChip></td>
                    <td className="mono text-[11px] tabular-nums">{p.ready}</td>
                    <td className="mono text-[11px] tabular-nums">{p.restarts}</td>
                    <td className="mono text-[11px] text-[var(--text-muted)]">
                      <div>{p.node || '-'}</div>
                      {p.pod_ip && <div>{p.pod_ip}</div>}
                    </td>
                    <td className="mono text-[11px] tabular-nums text-[var(--text-muted)]">{formatAge(p.created_at)}</td>
                    <td className="text-right whitespace-nowrap">
                      <div className="inline-flex items-center gap-1">
                        <Button
                          size="sm"
                          variant="outline"
                          onPress={() => {
                            setLogContainer(p.containers?.[0] || '')
                            setLogPrevious(false)
                            setLogTarget(p)
                          }}
                        >
                          {t('日志', 'Logs')}
                        </Button>
                        {!isViewer && (
                          <Button
                            size="sm"
                            variant="danger-soft"
                            isDisabled={busyKey === `del:${p.namespace}/${p.name}`}
                            onPress={() =>
                              confirm({
                                title: t('删除 Pod', 'Delete Pod'),
                                message: t(
                                  '确定删除 Pod {p}？若其受 Deployment/StatefulSet 管理，控制器将自动重建。',
                                  'Delete pod {p}? Controllers such as Deployment/StatefulSet will recreate it.',
                                  { p: `${p.namespace}/${p.name}` },
                                ),
                                danger: true,
                                confirmText: t('删除', 'Delete'),
                                onConfirm: () =>
                                  runAction(
                                    `del:${p.namespace}/${p.name}`,
                                    () =>
                                      api(`/api/v1/k3s/pods/${encodeURIComponent(p.namespace)}/${encodeURIComponent(p.name)}`, {
                                        method: 'DELETE',
                                        confirm: true,
                                      }),
                                    t('已请求删除 {p}', 'Deleted {p}', { p: `${p.namespace}/${p.name}` }),
                                  ),
                              })
                            }
                          >
                            {t('删除', 'Delete')}
                          </Button>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}

          {kind === 'deployments' && (
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('命名空间', 'Namespace')}</th>
                  <th>{t('名称', 'Name')}</th>
                  <th>{t('副本', 'Ready')}</th>
                  <th>{t('镜像', 'Images')}</th>
                  <th>{t('存活', 'Age')}</th>
                  {!isViewer && <th className="text-right">{t('操作', 'Actions')}</th>}
                </tr>
              </thead>
              <tbody>
                {depRows.length === 0 && (
                  <tr>
                    <td colSpan={isViewer ? 5 : 6} className="text-center text-[var(--text-subtle)] py-12">{t('暂无 Deployment', 'No deployments')}</td>
                  </tr>
                )}
                {depRows.map((d) => (
                  <tr key={`${d.namespace}/${d.name}`}>
                    <td className="mono text-[11px]">{d.namespace}</td>
                    <td className="mono text-[12px] font-medium">{d.name}</td>
                    <td>
                      <ToneChip tone={replicaTone(d.ready, d.replicas)}>
                        <span className="tabular-nums">{d.ready}/{d.replicas}</span>
                      </ToneChip>
                    </td>
                    <td className="mono text-[11px] text-[var(--text-muted)] max-w-[280px] truncate">{(d.images || []).join(', ') || '-'}</td>
                    <td className="mono text-[11px] tabular-nums text-[var(--text-muted)]">{formatAge(d.created_at)}</td>
                    {!isViewer && (
                      <td className="text-right whitespace-nowrap">
                        <div className="inline-flex items-center gap-1">
                          <Button
                            size="sm"
                            variant="outline"
                            onPress={() => {
                              setScaleValue(String(d.replicas))
                              setScaleTarget(d)
                            }}
                          >
                            {t('扩缩容', 'Scale')}
                          </Button>
                          <Button
                            size="sm"
                            variant="outline"
                            isDisabled={busyKey === `restart:${d.namespace}/${d.name}`}
                            onPress={() =>
                              confirm({
                                title: t('滚动重启 Deployment', 'Rollout Restart Deployment'),
                                message: t('将对 {d} 执行 kubectl rollout restart。', 'Runs kubectl rollout restart on {d}.', {
                                  d: `${d.namespace}/${d.name}`,
                                }),
                                confirmText: t('重启', 'Restart'),
                                onConfirm: () =>
                                  runAction(
                                    `restart:${d.namespace}/${d.name}`,
                                    () =>
                                      api(`/api/v1/k3s/deployments/${encodeURIComponent(d.namespace)}/${encodeURIComponent(d.name)}/restart`, {
                                        method: 'POST',
                                      }),
                                    t('已触发 {d} 滚动重启', 'Rollout restart triggered for {d}', { d: `${d.namespace}/${d.name}` }),
                                  ),
                              })
                            }
                          >
                            {t('重启', 'Restart')}
                          </Button>
                        </div>
                      </td>
                    )}
                  </tr>
                ))}
              </tbody>
            </table>
          )}

          {kind === 'services' && (
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('命名空间', 'Namespace')}</th>
                  <th>{t('名称', 'Name')}</th>
                  <th>{t('类型', 'Type')}</th>
                  <th>Cluster IP</th>
                  <th>External IP</th>
                  <th>{t('端口', 'Ports')}</th>
                  <th>{t('存活', 'Age')}</th>
                </tr>
              </thead>
              <tbody>
                {svcRows.length === 0 && (
                  <tr>
                    <td colSpan={7} className="text-center text-[var(--text-subtle)] py-12">{t('暂无 Service', 'No services')}</td>
                  </tr>
                )}
                {svcRows.map((s) => (
                  <tr key={`${s.namespace}/${s.name}`}>
                    <td className="mono text-[11px]">{s.namespace}</td>
                    <td className="mono text-[12px] font-medium">{s.name}</td>
                    <td className="mono text-[11px]">{s.type}</td>
                    <td className="mono text-[11px] tabular-nums">{s.cluster_ip || '-'}</td>
                    <td className="mono text-[11px] tabular-nums">{s.external_ip || '-'}</td>
                    <td className="mono text-[11px]">{s.ports || '-'}</td>
                    <td className="mono text-[11px] tabular-nums text-[var(--text-muted)]">{formatAge(s.created_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}

          {kind === 'ingresses' && (
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('命名空间', 'Namespace')}</th>
                  <th>{t('名称', 'Name')}</th>
                  <th>Class</th>
                  <th>Hosts</th>
                  <th>Paths</th>
                  <th>TLS</th>
                  <th>Address</th>
                </tr>
              </thead>
              <tbody>
                {ingRows.length === 0 && (
                  <tr>
                    <td colSpan={7} className="text-center text-[var(--text-subtle)] py-12">{t('暂无 Ingress', 'No ingresses')}</td>
                  </tr>
                )}
                {ingRows.map((i) => (
                  <tr key={`${i.namespace}/${i.name}`}>
                    <td className="mono text-[11px]">{i.namespace}</td>
                    <td className="mono text-[12px] font-medium">{i.name}</td>
                    <td className="mono text-[11px]">{i.class || '-'}</td>
                    <td className="mono text-[11px]">{(i.hosts || []).join(', ') || '*'}</td>
                    <td className="mono text-[11px] text-[var(--text-muted)]">{(i.paths || []).join(', ') || '/'}</td>
                    <td><ToneChip tone={i.tls ? 'ok' : 'muted'}>{i.tls ? 'TLS' : '-'}</ToneChip></td>
                    <td className="mono text-[11px] tabular-nums">{i.address || '-'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}

          {kind === 'nodes' && (
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('节点', 'Node')}</th>
                  <th>{t('状态', 'Status')}</th>
                  <th>{t('角色', 'Roles')}</th>
                  <th>{t('版本', 'Version')}</th>
                  <th>Internal IP</th>
                  <th>CPU / RAM</th>
                  <th>OS</th>
                </tr>
              </thead>
              <tbody>
                {nodeRows.length === 0 && (
                  <tr>
                    <td colSpan={7} className="text-center text-[var(--text-subtle)] py-12">{t('暂无节点', 'No nodes')}</td>
                  </tr>
                )}
                {nodeRows.map((n) => (
                  <tr key={n.name}>
                    <td className="mono text-[12px] font-medium">{n.name}</td>
                    <td><ToneChip tone={n.ready ? 'ok' : 'bad'}>{n.status}</ToneChip></td>
                    <td className="mono text-[11px]">{n.roles || '-'}</td>
                    <td className="mono text-[11px]">{n.version}</td>
                    <td className="mono text-[11px] tabular-nums">{n.internal_ip || '-'}</td>
                    <td className="mono text-[11px] tabular-nums">{n.cpu || '-'} / {n.memory || '-'}</td>
                    <td className="text-[11px] text-[var(--text-muted)]">{n.os || '-'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}

          {kind === 'namespaces' && (
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('命名空间', 'Namespace')}</th>
                  <th>{t('状态', 'Status')}</th>
                  <th>{t('存活', 'Age')}</th>
                </tr>
              </thead>
              <tbody>
                {nsRows.length === 0 && (
                  <tr>
                    <td colSpan={3} className="text-center text-[var(--text-subtle)] py-12">{t('暂无命名空间', 'No namespaces')}</td>
                  </tr>
                )}
                {nsRows.map((n) => (
                  <tr key={n.name}>
                    <td className="mono text-[12px] font-medium">{n.name}</td>
                    <td><ToneChip tone={n.status === 'Active' ? 'ok' : 'warn'}>{n.status}</ToneChip></td>
                    <td className="mono text-[11px] tabular-nums text-[var(--text-muted)]">{formatAge(n.created_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      </ViewportCard>

      {scaleTarget && (
        <Modal title={t('扩缩容 · {name}', 'Scale · {name}', { name: `${scaleTarget.namespace}/${scaleTarget.name}` })} onClose={() => setScaleTarget(null)} widthClass="max-w-sm">
          <div className="space-y-3">
            <div className="space-y-1">
              <Label>{t('副本数量 (0-1000)', 'Replicas (0-1000)')}</Label>
              <Input
                type="number"
                min={0}
                max={1000}
                value={scaleValue}
                onChange={(e) => setScaleValue(e.target.value)}
                className="mono tabular-nums"
              />
            </div>
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setScaleTarget(null)}>{t('取消', 'Cancel')}</Button>
              <Button size="sm" variant="primary" onPress={() => void submitScale()}>{t('应用', 'Apply')}</Button>
            </div>
          </div>
        </Modal>
      )}

      {logTarget && (
        <OrchestratorLogsModal
          title={`${t('Pod 日志', 'Pod Logs')} · ${logTarget.namespace}/${logTarget.name}`}
          deps={`${logContainer}:${logPrevious ? '1' : '0'}`}
          extra={
            <div className="flex flex-wrap items-center gap-2">
              {(logTarget.containers || []).length > 1 && (
                <HeroSelect
                  aria-label={t('容器', 'Container')}
                  className="w-40"
                  value={logContainer}
                  onChange={setLogContainer}
                  options={(logTarget.containers || []).map((c) => ({ value: c, label: c }))}
                />
              )}
              <HeroCheckbox
                checked={logPrevious}
                onChange={setLogPrevious}
                label={<span className="text-[12px]">{t('上一次容器实例', 'Previous instance')}</span>}
              />
            </div>
          }
          load={async (tail) => {
            const qs = new URLSearchParams({ tail: String(tail) })
            if (logContainer) qs.set('container', logContainer)
            if (logPrevious) qs.set('previous', '1')
            const res = await api<{ logs: string }>(
              `/api/v1/k3s/pods/${encodeURIComponent(logTarget.namespace)}/${encodeURIComponent(logTarget.name)}/logs?${qs.toString()}`,
            )
            return res?.logs || ''
          }}
          onClose={() => setLogTarget(null)}
        />
      )}

      {applyOpen && (
        <Modal title={t('Apply YAML（先服务端预检）', 'Apply YAML (Server Dry-Run First)')} onClose={() => !applyBusy && setApplyOpen(false)} widthClass="max-w-3xl">
          <div className="space-y-3">
            <div className="space-y-1">
              <Label>{t('命名空间（可选，覆盖未指定的清单）', 'Namespace (optional override)')}</Label>
              <Input
                value={applyNs}
                onChange={(e) => setApplyNs(e.target.value)}
                placeholder="default"
                className="mono w-full sm:w-64"
              />
            </div>
            <CodeEditor
              value={applyYaml}
              onChange={setApplyYaml}
              language="yaml"
              minHeightClass="min-h-[260px]"
            />
            {dryRunOut && (
              <div className="rounded-lg border border-emerald-500/30 bg-emerald-500/10 p-2.5">
                <div className="text-[11px] font-medium mb-1">{t('预检输出 (dry-run=server)', 'Dry-run output (server)')}</div>
                <pre className="mono text-[11px] whitespace-pre-wrap break-words">{dryRunOut}</pre>
              </div>
            )}
            {applyOut && (
              <div className="rounded-lg border border-[var(--border)] bg-[var(--surface-2)] p-2.5">
                <div className="text-[11px] font-medium mb-1">{t('应用输出', 'Apply output')}</div>
                <pre className="mono text-[11px] whitespace-pre-wrap break-words">{applyOut}</pre>
              </div>
            )}
            {applyErr && (
              <div className="rounded-lg border border-red-500/30 bg-red-500/10 p-2.5 mono text-[11px] text-[var(--danger-text)] whitespace-pre-wrap break-words">
                {applyErr}
              </div>
            )}
            <div className="flex flex-wrap items-center justify-end gap-2">
              <Button size="sm" variant="outline" isDisabled={applyBusy} onPress={() => setApplyOpen(false)}>
                {t('关闭', 'Close')}
              </Button>
              <Button size="sm" variant="outline" isDisabled={applyBusy} onPress={() => void runApply(true)}>
                {applyBusy && <Spinner size="sm" color="current" />}
                {t('服务端预检', 'Dry-Run Precheck')}
              </Button>
              <Button size="sm" variant="primary" isDisabled={applyBusy || !dryRunPassed} onPress={() => void runApply(false)}>
                {applyBusy && <Spinner size="sm" color="current" />}
                {t('确认应用', 'Apply')}
              </Button>
            </div>
          </div>
        </Modal>
      )}
    </div>
  )
}
