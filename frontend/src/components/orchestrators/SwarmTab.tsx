import { useCallback, useEffect, useMemo, useState } from 'react'
import { Button, Chip, Input, Label, Spinner, TextArea } from '@heroui/react'
import { RefreshCw, Layers } from 'lucide-react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { useVisibilityInterval } from '../../hooks/useVisibilityInterval'
import { EmptyBox, HeroCheckbox, HeroTabs, LoadingCard, Modal, ViewportCard } from '../UiPrimitives'
import { OrchestratorLogsModal } from './OrchestratorLogsModal'
import {
  filterRows,
  isStackName,
  parseEnvLines,
  parseReplicaInput,
  replicaTone,
  runtimeReasonText,
  swarmNodeTone,
  swarmStateText,
  taskTone,
  toneChipColor,
  updateStateTone,
} from './orchestratorHelpers'
import type { SwarmNode, SwarmService, SwarmStack, SwarmStatus, SwarmTask, Tone } from './orchestratorTypes'

type Sub = 'services' | 'nodes' | 'tasks' | 'stacks'
type ConfirmFn = (opts: { title: string; message: string; danger?: boolean; confirmText?: string; onConfirm: () => Promise<void> | void }) => void
interface ListResp<T> {
  available: boolean
  items: T[]
  status?: SwarmStatus
}

const DEFAULT_STACK_YAML = `version: "3.8"
services:
  web:
    image: nginx:alpine
    ports:
      - "8080:80"
    deploy:
      replicas: 2
`

function ToneChip({ tone, children }: { tone: Tone; children: React.ReactNode }) {
  return (
    <Chip size="sm" variant="soft" color={toneChipColor(tone)} className="px-2 mono">
      {children}
    </Chip>
  )
}

export function SwarmTab({
  isViewer,
  toast,
  confirm,
}: {
  isViewer: boolean
  toast: (m: string, err?: boolean) => void
  confirm: ConfirmFn
}) {
  const { t } = useI18n()
  const [sub, setSub] = useState<Sub>('services')
  const [loading, setLoading] = useState(true)
  const [available, setAvailable] = useState(true)
  const [status, setStatus] = useState<SwarmStatus | null>(null)
  const [services, setServices] = useState<SwarmService[]>([])
  const [nodes, setNodes] = useState<SwarmNode[]>([])
  const [tasks, setTasks] = useState<SwarmTask[]>([])
  const [stacks, setStacks] = useState<SwarmStack[]>([])
  const [query, setQuery] = useState('')
  const [taskService, setTaskService] = useState('')
  const [busyKey, setBusyKey] = useState('')

  const [scaleTarget, setScaleTarget] = useState<SwarmService | null>(null)
  const [scaleValue, setScaleValue] = useState('1')
  const [logsTarget, setLogsTarget] = useState<string | null>(null)

  const [deployOpen, setDeployOpen] = useState(false)
  const [stackName, setStackName] = useState('')
  const [stackYaml, setStackYaml] = useState(DEFAULT_STACK_YAML)
  const [stackEnv, setStackEnv] = useState('')
  const [stackPrune, setStackPrune] = useState(false)
  const [stackAuth, setStackAuth] = useState(false)
  const [deploying, setDeploying] = useState(false)
  const [deployOut, setDeployOut] = useState('')

  const load = useCallback(async () => {
    try {
      let path = '/api/v1/swarm/services'
      if (sub === 'nodes') path = '/api/v1/swarm/nodes'
      if (sub === 'tasks') path = '/api/v1/swarm/tasks' + (taskService ? `?service=${encodeURIComponent(taskService)}` : '')
      if (sub === 'stacks') path = '/api/v1/swarm/stacks'
      const res = await api<ListResp<unknown>>(path, { silentError: true })
      setAvailable(res.available !== false)
      if (res.status) setStatus(res.status)
      const items = (res.items || []) as never[]
      if (sub === 'services') setServices(items)
      if (sub === 'nodes') setNodes(items)
      if (sub === 'tasks') setTasks(items)
      if (sub === 'stacks') setStacks(items)
    } catch {
      // transient; keep the last rows
    } finally {
      setLoading(false)
    }
  }, [sub, taskService])

  useEffect(() => {
    setLoading(true)
    void load()
  }, [load])
  useVisibilityInterval(() => void load(), 8000, false)

  const run = async (key: string, fn: () => Promise<unknown>, okMsg: string) => {
    setBusyKey(key)
    try {
      await fn()
      toast(okMsg)
      await load()
    } catch {
      // api() already surfaced the error
    } finally {
      setBusyKey('')
    }
  }

  const svcPath = (name: string) => `/api/v1/swarm/services/${encodeURIComponent(name)}`

  const submitScale = async () => {
    const n = parseReplicaInput(scaleValue)
    if (!scaleTarget || n === null) {
      toast(t('副本数应为 0-1000 的整数', 'Replicas must be an integer between 0 and 1000'), true)
      return
    }
    const name = scaleTarget.name
    setScaleTarget(null)
    await run(`scale:${name}`, () => api(`${svcPath(name)}/scale`, { method: 'POST', body: JSON.stringify({ replicas: n }) }), t('{name} 已调整为 {n} 个副本', '{name} scaled to {n}', { name, n }))
  }

  const submitDeploy = async () => {
    if (!isStackName(stackName)) {
      toast(t('栈名称仅支持字母、数字、- 与 _', 'Stack name allows letters, digits, - and _ only'), true)
      return
    }
    const { env, invalid } = parseEnvLines(stackEnv)
    if (invalid.length > 0) {
      toast(t('环境变量格式应为 KEY=VALUE：{k}', 'Env lines must be KEY=VALUE: {k}', { k: invalid[0] }), true)
      return
    }
    setDeploying(true)
    setDeployOut('')
    try {
      const res = await api<{ output?: string }>('/api/v1/swarm/stacks', {
        method: 'POST',
        confirm: true,
        body: JSON.stringify({ name: stackName.trim(), compose_yaml: stackYaml, env, prune: stackPrune, with_registry_auth: stackAuth }),
      })
      setDeployOut(res?.output || '')
      toast(t('栈 {name} 已部署', 'Stack {name} deployed', { name: stackName.trim() }))
      setSub('services')
      await load()
    } catch {
      // api() already surfaced the error
    } finally {
      setDeploying(false)
    }
  }

  const serviceRows = useMemo(() => filterRows(services, query, (s) => [s.name, s.image, s.stack || '', s.mode]), [services, query])
  const nodeRows = useMemo(() => filterRows(nodes, query, (n) => [n.hostname, n.status, n.manager_status]), [nodes, query])
  const taskRows = useMemo(() => filterRows(tasks, query, (x) => [x.name, x.node, x.image, x.current_state]), [tasks, query])

  const tabs = (
    <HeroTabs
      variant="secondary"
      value={sub}
      onChange={(k) => setSub(k as Sub)}
      items={[
        { key: 'services', label: t('服务', 'Services') },
        { key: 'nodes', label: t('节点', 'Nodes') },
        { key: 'tasks', label: t('任务', 'Tasks') },
        { key: 'stacks', label: t('栈', 'Stacks') },
      ]}
    />
  )

  if (loading && !status && services.length === 0 && nodes.length === 0) return <LoadingCard rows={5} />

  if (!available) {
    return (
      <EmptyBox
        icon={<Layers className="w-5 h-5" />}
        title={t('当前节点不是可用的 Swarm 管理节点', 'This node is not an active Swarm manager')}
        description={
          (status && runtimeReasonText(status.reason_code, t)) ||
          t('Swarm 仅可在 manager 节点上查看与管理；请到「运行时」面板查看状态与初始化命令。', 'Swarm can only be viewed and managed from a manager node. Open the Runtime panel for its state and setup commands.')
        }
      />
    )
  }

  const toolbar = (
    <div className="flex flex-wrap items-center gap-2">
      <Input className="h-8 w-44" placeholder={t('搜索…', 'Search…')} value={query} onChange={(e) => setQuery(e.target.value)} aria-label={t('搜索', 'Search')} />
      <Button size="sm" variant="outline" isIconOnly aria-label={t('刷新', 'Refresh')} onPress={() => void load()}>
        <RefreshCw className="w-3.5 h-3.5" />
      </Button>
      {!isViewer && (
        <Button
          size="sm"
          variant="primary"
          onPress={() => {
            setDeployOut('')
            setDeployOpen(true)
          }}
        >
          {t('+ 部署栈', '+ Deploy Stack')}
        </Button>
      )}
    </div>
  )

  return (
    <div className="flex-1 min-h-0 flex flex-col gap-3">
      <div className="shrink-0 flex flex-wrap items-center justify-between gap-3">
        {tabs}
        {toolbar}
      </div>

      <ViewportCard
        header={
          <span className="font-semibold text-[12px]">
            {sub === 'services' && `${t('Swarm 服务', 'Swarm Services')} (${serviceRows.length})`}
            {sub === 'nodes' && `${t('Swarm 节点', 'Swarm Nodes')} (${nodeRows.length})`}
            {sub === 'tasks' && `${t('Swarm 任务', 'Swarm Tasks')} (${taskRows.length})`}
            {sub === 'stacks' && `${t('Stack', 'Stacks')} (${stacks.length})`}
            {status && sub === 'services' && (
              <span className="ml-2 font-normal text-[var(--text-muted)]">{swarmStateText(status.state, t)}</span>
            )}
          </span>
        }
      >
        <div className="table-wrap">
          {sub === 'services' && (
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('服务', 'Service')}</th>
                  <th>{t('模式', 'Mode')}</th>
                  <th>{t('副本', 'Replicas')}</th>
                  <th>{t('镜像', 'Image')}</th>
                  <th>{t('端口', 'Ports')}</th>
                  <th>{t('更新', 'Update')}</th>
                  {!isViewer && <th className="text-right">{t('操作', 'Actions')}</th>}
                </tr>
              </thead>
              <tbody>
                {serviceRows.length === 0 && (
                  <tr>
                    <td colSpan={isViewer ? 6 : 7} className="text-center text-[var(--text-subtle)] py-12">
                      {t('暂无服务', 'No services')}
                    </td>
                  </tr>
                )}
                {serviceRows.map((s) => {
                  const global = s.mode.startsWith('global')
                  return (
                    <tr key={s.id}>
                      <td>
                        <div className="mono font-medium">{s.name}</div>
                        {s.stack && <div className="text-[11px] text-[var(--text-muted)]">stack: {s.stack}</div>}
                      </td>
                      <td className="mono text-[var(--text-muted)]">{s.mode}</td>
                      <td>
                        <ToneChip tone={global && s.desired === 0 ? 'ok' : replicaTone(s.running, s.desired)}>{s.replicas}</ToneChip>
                      </td>
                      <td className="mono text-[var(--text-muted)] max-w-[260px] truncate" title={s.image}>{s.image}</td>
                      <td className="mono text-[12px]">
                        {s.ports && s.ports.length > 0
                          ? s.ports.map((p) => `${p.published_port || '-'}→${p.target_port}/${p.protocol}`).join(', ')
                          : s.ports_text || '-'}
                      </td>
                      <td>
                        {s.update_state ? (
                          <span title={s.update_message}>
                            <ToneChip tone={updateStateTone(s.update_state)}>{s.update_state}</ToneChip>
                          </span>
                        ) : (
                          <span className="text-[var(--text-subtle)]">-</span>
                        )}
                      </td>
                      {!isViewer && (
                        <td className="text-right whitespace-nowrap">
                          <div className="inline-flex gap-1.5">
                            <Button size="sm" variant="outline" onPress={() => { setTaskService(s.name); setSub('tasks') }}>
                              {t('任务', 'Tasks')}
                            </Button>
                            <Button size="sm" variant="outline" onPress={() => setLogsTarget(s.name)}>
                              {t('日志', 'Logs')}
                            </Button>
                            <Button
                              size="sm"
                              variant="outline"
                              isDisabled={global}
                              onPress={() => {
                                setScaleValue(String(s.desired))
                                setScaleTarget(s)
                              }}
                            >
                              {t('扩缩容', 'Scale')}
                            </Button>
                            <Button
                              size="sm"
                              variant="outline"
                              isDisabled={busyKey === `restart:${s.name}`}
                              onPress={() =>
                                confirm({
                                  title: t('强制重启服务', 'Force-restart service'),
                                  message: t('将对 {name} 执行 service update --force，任务会按更新策略滚动重建。', 'Runs service update --force on {name}; tasks are recreated following the update policy.', { name: s.name }),
                                  confirmText: t('确认重启', 'Restart'),
                                  onConfirm: () => run(`restart:${s.name}`, () => api(`${svcPath(s.name)}/restart`, { method: 'POST' }), t('已触发 {name} 滚动重启', 'Rolling restart triggered for {name}', { name: s.name })),
                                })
                              }
                            >
                              {busyKey === `restart:${s.name}` && <Spinner size="sm" color="current" />}
                              {t('重启', 'Restart')}
                            </Button>
                            <Button
                              size="sm"
                              variant="outline"
                              className="text-[var(--danger-text)]"
                              onPress={() =>
                                confirm({
                                  title: t('删除服务', 'Remove service'),
                                  message: t('确认删除服务 {name}？其全部任务将被终止。', 'Remove service {name}? All of its tasks will be stopped.', { name: s.name }),
                                  danger: true,
                                  confirmText: t('确认删除', 'Remove'),
                                  onConfirm: () => run(`rm:${s.name}`, () => api(svcPath(s.name), { method: 'DELETE', confirm: true }), t('已删除 {name}', 'Removed {name}', { name: s.name })),
                                })
                              }
                            >
                              {t('删除', 'Delete')}
                            </Button>
                          </div>
                        </td>
                      )}
                    </tr>
                  )
                })}
              </tbody>
            </table>
          )}

          {sub === 'nodes' && (
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('主机名', 'Hostname')}</th>
                  <th>{t('状态', 'Status')}</th>
                  <th>{t('可用性', 'Availability')}</th>
                  <th>{t('管理角色', 'Manager')}</th>
                  <th>{t('引擎', 'Engine')}</th>
                </tr>
              </thead>
              <tbody>
                {nodeRows.length === 0 && (
                  <tr>
                    <td colSpan={5} className="text-center text-[var(--text-subtle)] py-12">{t('暂无节点', 'No nodes')}</td>
                  </tr>
                )}
                {nodeRows.map((n) => (
                  <tr key={n.id}>
                    <td className="mono font-medium">
                      {n.hostname}
                      {n.self && <span className="ml-2 text-[11px] text-[var(--text-muted)]">{t('本机', 'self')}</span>}
                    </td>
                    <td><ToneChip tone={swarmNodeTone(n.status, n.availability)}>{n.status}</ToneChip></td>
                    <td className="mono text-[var(--text-muted)]">{n.availability}</td>
                    <td className="mono">{n.manager_status || '-'}</td>
                    <td className="mono tabular-nums text-[var(--text-muted)]">{n.engine_version}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}

          {sub === 'tasks' && (
            <>
              {taskService && (
                <div className="px-4 py-2 text-[12px] flex items-center gap-2 border-b border-[var(--border)]">
                  <span className="text-[var(--text-muted)]">{t('服务筛选', 'Service filter')}:</span>
                  <span className="mono">{taskService}</span>
                  <Button size="sm" variant="outline" onPress={() => setTaskService('')}>{t('清除', 'Clear')}</Button>
                </div>
              )}
              <table className="panel-table">
                <thead>
                  <tr>
                    <th>{t('任务', 'Task')}</th>
                    <th>{t('节点', 'Node')}</th>
                    <th>{t('期望', 'Desired')}</th>
                    <th>{t('当前', 'Current')}</th>
                    <th>{t('镜像', 'Image')}</th>
                  </tr>
                </thead>
                <tbody>
                  {taskRows.length === 0 && (
                    <tr>
                      <td colSpan={5} className="text-center text-[var(--text-subtle)] py-12">{t('暂无任务', 'No tasks')}</td>
                    </tr>
                  )}
                  {taskRows.map((x) => (
                    <tr key={x.id}>
                      <td className="mono font-medium">{x.name}</td>
                      <td className="mono text-[var(--text-muted)]">{x.node}</td>
                      <td className="mono text-[var(--text-muted)]">{x.desired_state}</td>
                      <td>
                        <div title={x.error}>
                          <ToneChip tone={taskTone(x.current_state, x.desired_state)}>{x.current_state}</ToneChip>
                        </div>
                        {x.error && <div className="text-[11px] text-[var(--danger-text)] mt-0.5 max-w-[320px] truncate">{x.error}</div>}
                      </td>
                      <td className="mono text-[var(--text-muted)] max-w-[240px] truncate" title={x.image}>{x.image}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </>
          )}

          {sub === 'stacks' && (
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('栈', 'Stack')}</th>
                  <th>{t('服务数', 'Services')}</th>
                  <th>{t('编排器', 'Orchestrator')}</th>
                  {!isViewer && <th className="text-right">{t('操作', 'Actions')}</th>}
                </tr>
              </thead>
              <tbody>
                {stacks.length === 0 && (
                  <tr>
                    <td colSpan={isViewer ? 3 : 4} className="text-center text-[var(--text-subtle)] py-12">{t('暂无 Stack', 'No stacks')}</td>
                  </tr>
                )}
                {stacks.map((s) => (
                  <tr key={s.name}>
                    <td className="mono font-medium">{s.name}</td>
                    <td className="tabular-nums">{s.services}</td>
                    <td className="mono text-[var(--text-muted)]">{s.orchestrator}</td>
                    {!isViewer && (
                      <td className="text-right whitespace-nowrap">
                        <Button
                          size="sm"
                          variant="outline"
                          className="text-[var(--danger-text)]"
                          onPress={() =>
                            confirm({
                              title: t('移除 Stack', 'Remove stack'),
                              message: t('将执行 docker stack rm {name}，其全部服务与网络会被删除。', 'Runs docker stack rm {name}; all of its services and networks are removed.', { name: s.name }),
                              danger: true,
                              confirmText: t('确认移除', 'Remove'),
                              onConfirm: () => run(`stack:${s.name}`, () => api(`/api/v1/swarm/stacks/${encodeURIComponent(s.name)}`, { method: 'DELETE', confirm: true }), t('已移除 Stack {name}', 'Removed stack {name}', { name: s.name })),
                            })
                          }
                        >
                          {t('移除', 'Remove')}
                        </Button>
                      </td>
                    )}
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      </ViewportCard>

      {scaleTarget && (
        <Modal title={`${t('扩缩容', 'Scale')} · ${scaleTarget.name}`} onClose={() => setScaleTarget(null)} widthClass="max-w-sm">
          <div className="space-y-3">
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('副本数 (0-1000)', 'Replicas (0-1000)')}</Label>
              <Input
                className="mono h-9 w-full tabular-nums"
                inputMode="numeric"
                value={scaleValue}
                onChange={(e) => setScaleValue(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') void submitScale()
                }}
              />
              {scaleValue.trim() === '0' && (
                <p className="text-[11.5px] text-[var(--text-muted)] mt-1.5">{t('缩至 0 会停止该服务的全部任务。', 'Scaling to 0 stops every task of this service.')}</p>
              )}
            </div>
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setScaleTarget(null)}>{t('取消', 'Cancel')}</Button>
              <Button size="sm" variant="primary" isDisabled={parseReplicaInput(scaleValue) === null} onPress={() => void submitScale()}>
                {t('应用', 'Apply')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {logsTarget && (
        <OrchestratorLogsModal
          title={`${t('服务日志', 'Service Logs')} · ${logsTarget}`}
          onClose={() => setLogsTarget(null)}
          load={async (tail) => {
            const res = await api<{ logs: string }>(`${svcPath(logsTarget)}/logs?tail=${tail}`, { silentError: true })
            return res?.logs || ''
          }}
        />
      )}

      {deployOpen && (
        <Modal title={t('部署 Stack', 'Deploy Stack')} onClose={() => setDeployOpen(false)} widthClass="max-w-3xl">
          <div className="space-y-3">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('Stack 名称 *', 'Stack name *')}</Label>
                <Input className="mono h-8 w-full" placeholder="web" value={stackName} onChange={(e) => setStackName(e.target.value)} />
              </div>
              <div className="flex flex-wrap items-end gap-4 pb-1 text-[12px]">
                <HeroCheckbox checked={stackPrune} onChange={setStackPrune} label={t('清理已移除的服务 (--prune)', 'Prune removed services (--prune)')} />
                <HeroCheckbox checked={stackAuth} onChange={setStackAuth} label={t('下发仓库凭据', 'Registry auth')} />
              </div>
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('Compose 文件（v3 / Compose Spec）', 'Compose file (v3 / Compose Spec)')}</Label>
              <TextArea className="mono w-full min-h-[220px] text-[12px]" value={stackYaml} onChange={(e) => setStackYaml(e.target.value)} spellCheck={false} />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('变量替换（KEY=VALUE，每行一个，可选）', 'Variable substitution (KEY=VALUE per line, optional)')}</Label>
              <TextArea className="mono w-full min-h-[64px] text-[12px]" value={stackEnv} onChange={(e) => setStackEnv(e.target.value)} spellCheck={false} />
            </div>
            {deployOut && <pre className="mono text-[11.5px] whitespace-pre-wrap rounded-lg border border-[var(--border)] bg-[var(--surface-2)] p-2.5 max-h-40 overflow-auto">{deployOut}</pre>}
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setDeployOpen(false)}>{t('关闭', 'Close')}</Button>
              <Button
                size="sm"
                variant="primary"
                isDisabled={deploying || !stackYaml.trim() || !stackName.trim()}
                onPress={() =>
                  confirm({
                    title: t('部署 Stack', 'Deploy stack'),
                    message: t('将在集群上执行 docker stack deploy {name}。', 'Runs docker stack deploy {name} on the cluster.', { name: stackName.trim() }),
                    confirmText: t('确认部署', 'Deploy'),
                    onConfirm: () => submitDeploy(),
                  })
                }
              >
                {deploying && <Spinner size="sm" color="current" />}
                {t('部署', 'Deploy')}
              </Button>
            </div>
          </div>
        </Modal>
      )}
    </div>
  )
}
