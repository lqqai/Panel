import { useCallback, useEffect, useState } from 'react'
import { Button, Chip, Input, Label, Spinner } from '@heroui/react'
import { RefreshCw, Route, Server, Trash2 } from 'lucide-react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { EmptyBox, HeroCheckbox, HeroSelect, LoadingCard, Modal, ViewportCard } from '../UiPrimitives'
import { tunnelStatusTone } from './cfHelpers'
import type { CFHostnameResult, CFIngressRule, CFTunnelView } from './cfTypes'

type ConfirmFn = (opts: { title: string; message: string; danger?: boolean; confirmText?: string; onConfirm: () => Promise<void> | void }) => void

interface NodeOpt {
  id: string
  name: string
  status?: string
  is_local?: boolean
}

export function CloudflareTunnelsPanel({
  accountId,
  isViewer,
  toast,
  confirm,
}: {
  accountId: string
  isViewer: boolean
  toast: (m: string, err?: boolean) => void
  confirm: ConfirmFn
}) {
  const { t } = useI18n()
  const [tunnels, setTunnels] = useState<CFTunnelView[]>([])
  const [loading, setLoading] = useState(true)
  const [nodes, setNodes] = useState<NodeOpt[]>([{ id: 'local', name: t('本机 (Master)', 'Local (Master)'), status: 'online', is_local: true }])

  const [createOpen, setCreateOpen] = useState(false)
  const [newName, setNewName] = useState('')
  const [creating, setCreating] = useState(false)

  const [delTarget, setDelTarget] = useState<CFTunnelView | null>(null)
  const [purgeDNS, setPurgeDNS] = useState(true)
  const [deleting, setDeleting] = useState(false)

  const [routeTunnel, setRouteTunnel] = useState<CFTunnelView | null>(null)
  const [ingress, setIngress] = useState<CFIngressRule[]>([])
  const [loadingCfg, setLoadingCfg] = useState(false)
  const [hHost, setHHost] = useState('')
  const [hPath, setHPath] = useState('')
  const [hService, setHService] = useState('http://127.0.0.1:80')
  const [hHostHeader, setHHostHeader] = useState('')
  const [hNoTLS, setHNoTLS] = useState(false)
  const [hCreateDNS, setHCreateDNS] = useState(true)
  const [hOverwriteDNS, setHOverwriteDNS] = useState(false)
  const [hConflictMsg, setHConflictMsg] = useState('')
  const [savingHost, setSavingHost] = useState(false)

  const [deployTunnel, setDeployTunnel] = useState<CFTunnelView | null>(null)
  const [deployNode, setDeployNode] = useState('local')
  const [deployMethod, setDeployMethod] = useState<'systemd' | 'docker'>('docker')
  const [deploying, setDeploying] = useState(false)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const list = await api<CFTunnelView[]>(`/api/v1/cloudflare/accounts/${encodeURIComponent(accountId)}/tunnels`, {
        nodeId: 'local',
        silentError: true,
      })
      setTunnels(Array.isArray(list) ? list : [])
    } catch {
      setTunnels([])
    } finally {
      setLoading(false)
    }
  }, [accountId])

  useEffect(() => {
    void load()
    api<NodeOpt[]>('/api/v1/nodes', { nodeId: 'local', silentError: true })
      .then((list) => {
        if (Array.isArray(list) && list.length > 0) setNodes(list)
      })
      .catch(() => {})
  }, [load])

  const openRoutes = async (tun: CFTunnelView) => {
    setRouteTunnel(tun)
    setHHost('')
    setHPath('')
    setHService('http://127.0.0.1:80')
    setHHostHeader('')
    setHNoTLS(false)
    setHCreateDNS(true)
    setHOverwriteDNS(false)
    setHConflictMsg('')
    setLoadingCfg(true)
    try {
      const res = await api<{ ingress: CFIngressRule[] }>(
        `/api/v1/cloudflare/accounts/${encodeURIComponent(accountId)}/tunnels/${encodeURIComponent(tun.id)}/config`,
        { nodeId: 'local' },
      )
      setIngress(res?.ingress || [])
    } catch {
      setIngress([])
    } finally {
      setLoadingCfg(false)
    }
  }

  const createTunnel = async () => {
    const name = newName.trim()
    if (!name) {
      toast(t('请输入 Tunnel 名称', 'Enter a tunnel name'), true)
      return
    }
    setCreating(true)
    try {
      await api(`/api/v1/cloudflare/accounts/${encodeURIComponent(accountId)}/tunnels`, {
        method: 'POST',
        confirm: true,
        nodeId: 'local',
        body: JSON.stringify({ name }),
      })
      toast(t('Tunnel {name} 已创建', 'Tunnel {name} created', { name }))
      setCreateOpen(false)
      setNewName('')
      await load()
    } catch {
      // handled by api()
    } finally {
      setCreating(false)
    }
  }

  const doDeleteTunnel = async () => {
    if (!delTarget) return
    setDeleting(true)
    try {
      const qs = purgeDNS ? '?purge_dns=1' : ''
      const res = await api<{ dns_removed?: number }>(
        `/api/v1/cloudflare/accounts/${encodeURIComponent(accountId)}/tunnels/${encodeURIComponent(delTarget.id)}${qs}`,
        { method: 'DELETE', confirm: true, nodeId: 'local' },
      )
      toast(
        t('已删除 Tunnel {name}{dns}', 'Deleted tunnel {name}{dns}', {
          name: delTarget.name,
          dns: res?.dns_removed ? t(`（已清理 ${res.dns_removed} 条 CNAME）`, ` (${res.dns_removed} CNAME removed)`) : '',
        }),
      )
      setDelTarget(null)
      await load()
    } catch {
      // handled by api()
    } finally {
      setDeleting(false)
    }
  }

  const addHostname = async (overwrite = hOverwriteDNS) => {
    if (!routeTunnel) return
    const host = hHost.trim()
    const svc = hService.trim()
    if (!host || !svc) {
      toast(t('请填写公开域名与本地服务地址', 'Hostname and service URL are required'), true)
      return
    }
    setSavingHost(true)
    setHConflictMsg('')
    try {
      const res = await api<CFHostnameResult>(
        `/api/v1/cloudflare/accounts/${encodeURIComponent(accountId)}/tunnels/${encodeURIComponent(routeTunnel.id)}/hostnames`,
        {
          method: 'POST',
          confirm: true,
          nodeId: 'local',
          body: JSON.stringify({
            hostname: host,
            path: hPath.trim(),
            service: svc,
            http_host_header: hHostHeader.trim(),
            no_tls_verify: hNoTLS,
            create_dns: hCreateDNS,
            overwrite_dns: overwrite,
          }),
        },
      )
      setIngress(res.ingress || [])
      if (res.dns_conflict) {
        setHConflictMsg(
          res.dns_error ||
            t('存在同名 DNS 记录冲突，勾选覆盖或点击下方按钮重试。', 'A conflicting DNS record exists. Enable overwrite and retry.'),
        )
        toast(t('路由已保存，但 DNS 存在冲突', 'Ingress saved, DNS conflict detected'), true)
      } else if (res.dns_error) {
        toast(t('路由已保存，但 DNS 警告：{err}', 'Ingress saved with DNS warning: {err}', { err: res.dns_error }), true)
      } else {
        toast(t('已添加路由 {host}', 'Added hostname {host}', { host }))
        setHHost('')
        setHPath('')
        setHOverwriteDNS(false)
      }
    } catch {
      // handled
    } finally {
      setSavingHost(false)
    }
  }

  const removeHostname = (rule: CFIngressRule) => {
    if (!routeTunnel || !rule.hostname) return
    confirm({
      title: t('移除路由规则', 'Remove Hostname'),
      message: t('将移除 {host} 的 Ingress 规则及指向该 Tunnel 的 CNAME 记录。', 'Removes ingress for {host} and its tunnel CNAME record.', {
        host: rule.hostname,
      }),
      danger: true,
      confirmText: t('移除', 'Remove'),
      onConfirm: async () => {
        const qs = new URLSearchParams({ hostname: rule.hostname || '', delete_dns: '1' })
        if (rule.path) qs.set('path', rule.path)
        const res = await api<{ ingress: CFIngressRule[] }>(
          `/api/v1/cloudflare/accounts/${encodeURIComponent(accountId)}/tunnels/${encodeURIComponent(routeTunnel.id)}/hostnames?${qs.toString()}`,
          { method: 'DELETE', confirm: true, nodeId: 'local' },
        )
        setIngress(res?.ingress || [])
        toast(t('已移除 {host}', 'Removed {host}', { host: rule.hostname || '' }))
      },
    })
  }

  const submitDeploy = async () => {
    if (!deployTunnel) return
    setDeploying(true)
    try {
      await api(
        `/api/v1/cloudflare/accounts/${encodeURIComponent(accountId)}/tunnels/${encodeURIComponent(deployTunnel.id)}/deploy`,
        {
          method: 'POST',
          confirm: true,
          nodeId: 'local',
          body: JSON.stringify({ node_id: deployNode, method: deployMethod }),
        },
      )
      toast(t('已下发 cloudflared 部署任务（请在任务抽屉查看进度）', 'cloudflared deploy task started — check the Tasks drawer'))
      setDeployTunnel(null)
      await load()
    } catch {
      // handled
    } finally {
      setDeploying(false)
    }
  }

  if (loading && tunnels.length === 0) return <LoadingCard rows={4} />

  return (
    <div className="flex-1 min-h-0 flex flex-col gap-3">
      <div className="shrink-0 flex flex-wrap items-center justify-between gap-2">
        <div className="text-[12px] text-[var(--text-muted)]">
          {t('零公网端口暴露：通过 Cloudflare Tunnel + 橙云 CNAME 安全穿透内网服务。', 'Expose local services with zero open inbound ports via Cloudflare Tunnel.')}
        </div>
        <div className="flex items-center gap-2">
          <Button size="sm" variant="outline" isIconOnly aria-label={t('刷新', 'Refresh')} onPress={() => void load()}>
            <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
          </Button>
          {!isViewer && (
            <Button size="sm" variant="primary" onPress={() => setCreateOpen(true)}>
              {t('+ 新建 Tunnel', '+ New Tunnel')}
            </Button>
          )}
        </div>
      </div>

      {tunnels.length === 0 ? (
        <EmptyBox
          icon={<Route className="w-5 h-5" />}
          title={t('暂无 Cloudflare Tunnel', 'No Cloudflare Tunnels')}
          description={t('创建一个远程托管 Tunnel，即可为网站或容器一键添加公网域名并部署 cloudflared。', 'Create a remotely managed tunnel to map hostnames and deploy cloudflared.')}
        />
      ) : (
        <ViewportCard header={<span className="text-[12px] font-semibold">Tunnels ({tunnels.length})</span>}>
          <div className="table-wrap">
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('名称', 'Name')}</th>
                  <th>{t('状态', 'Status')}</th>
                  <th>{t('边缘连接', 'Connections')}</th>
                  <th>{t('已部署节点', 'Connectors')}</th>
                  <th className="text-right">{t('操作', 'Actions')}</th>
                </tr>
              </thead>
              <tbody>
                {tunnels.map((tun) => {
                  const colos = Array.from(new Set((tun.connections || []).map((c) => c.colo_name).filter(Boolean)))
                  return (
                    <tr key={tun.id}>
                      <td>
                        <div className="font-medium text-[12.5px]">{tun.name}</div>
                        <div className="mono text-[10.5px] text-[var(--text-subtle)]">{tun.id}</div>
                      </td>
                      <td>
                        <Chip size="sm" variant="soft" color={tunnelStatusTone(tun.status)} className="px-2 mono">
                          {tun.status || 'inactive'}
                        </Chip>
                      </td>
                      <td className="mono text-[11px] tabular-nums">
                        <div>{(tun.connections || []).length}</div>
                        {colos.length > 0 && <div className="text-[10.5px] text-[var(--text-subtle)]">{colos.join(', ')}</div>}
                      </td>
                      <td className="text-[11px]">
                        {(tun.connectors || []).length === 0 ? (
                          <span className="text-[var(--text-subtle)]">-</span>
                        ) : (
                          <div className="flex flex-wrap gap-1">
                            {tun.connectors.map((c) => (
                              <Chip key={c.id} size="sm" variant="soft" className="px-1.5 mono text-[10px]">
                                {c.node_id} · {c.method}
                              </Chip>
                            ))}
                          </div>
                        )}
                      </td>
                      <td className="text-right whitespace-nowrap">
                        <div className="inline-flex items-center gap-1">
                          <Button size="sm" variant="outline" onPress={() => void openRoutes(tun)}>
                            <Route className="w-3.5 h-3.5 mr-1" />
                            {t('路由', 'Routes')}
                          </Button>
                          {!isViewer && (
                            <>
                              <Button
                                size="sm"
                                variant="outline"
                                onPress={() => {
                                  setDeployNode('local')
                                  setDeployMethod('docker')
                                  setDeployTunnel(tun)
                                }}
                              >
                                <Server className="w-3.5 h-3.5 mr-1" />
                                {t('部署', 'Deploy')}
                              </Button>
                              <Button
                                size="sm"
                                variant="danger-soft"
                                isIconOnly
                                aria-label={t('删除 Tunnel', 'Delete tunnel')}
                                onPress={() => {
                                  setPurgeDNS(true)
                                  setDelTarget(tun)
                                }}
                              >
                                <Trash2 className="w-3.5 h-3.5" />
                              </Button>
                            </>
                          )}
                        </div>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        </ViewportCard>
      )}

      {createOpen && (
        <Modal title={t('新建 Cloudflare Tunnel', 'Create Cloudflare Tunnel')} onClose={() => !creating && setCreateOpen(false)} widthClass="max-w-md">
          <div className="space-y-3">
            <div className="space-y-1">
              <Label>{t('Tunnel 名称', 'Tunnel Name')}</Label>
              <Input value={newName} onChange={(e) => setNewName(e.target.value)} placeholder="vps-edge-01" className="w-full" />
            </div>
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" isDisabled={creating} onPress={() => setCreateOpen(false)}>{t('取消', 'Cancel')}</Button>
              <Button size="sm" variant="primary" isDisabled={creating} onPress={() => void createTunnel()}>
                {creating && <Spinner size="sm" color="current" />}
                {t('创建', 'Create')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {delTarget && (
        <Modal title={t('删除 Tunnel', 'Delete Tunnel')} onClose={() => !deleting && setDelTarget(null)} widthClass="max-w-md">
          <div className="space-y-3">
            <p className="text-[12.5px] text-[var(--text-muted)]">
              {t('确定永久删除 Tunnel「{name}」？请先确认是否同步清理指向它的 CNAME 记录。', 'Permanently delete tunnel "{name}"?', {
                name: delTarget.name,
              })}
            </p>
            <HeroCheckbox
              checked={purgeDNS}
              onChange={setPurgeDNS}
              label={<span className="text-[12px]">{t('同时删除关联的 CNAME DNS 记录', 'Also delete associated CNAME DNS records')}</span>}
            />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" isDisabled={deleting} onPress={() => setDelTarget(null)}>{t('取消', 'Cancel')}</Button>
              <Button size="sm" variant="danger" isDisabled={deleting} onPress={() => void doDeleteTunnel()}>
                {deleting && <Spinner size="sm" color="current" />}
                {t('确认删除', 'Delete')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {routeTunnel && (
        <Modal title={`${t('Tunnel 路由规则', 'Tunnel Routes')} · ${routeTunnel.name}`} onClose={() => setRouteTunnel(null)} widthClass="max-w-2xl">
          <div className="space-y-4">
            {loadingCfg ? (
              <LoadingCard rows={3} />
            ) : (
              <div className="table-wrap border border-[var(--border)] rounded-xl">
                <table className="panel-table">
                  <thead>
                    <tr>
                      <th>{t('公开域名', 'Hostname')}</th>
                      <th>{t('路径', 'Path')}</th>
                      <th>{t('回源服务', 'Service')}</th>
                      {!isViewer && <th className="text-right">{t('操作', 'Action')}</th>}
                    </tr>
                  </thead>
                  <tbody>
                    {ingress.length === 0 && (
                      <tr>
                        <td colSpan={isViewer ? 3 : 4} className="text-center text-[var(--text-subtle)] py-6">
                          {t('暂无路由规则', 'No ingress rules')}
                        </td>
                      </tr>
                    )}
                    {ingress.map((rule, idx) => (
                      <tr key={`${rule.hostname || 'fallback'}-${rule.path || ''}-${idx}`}>
                        <td className="mono text-[11.5px]">{rule.hostname || t('(兜底 Catch-all)', '(Catch-all)')}</td>
                        <td className="mono text-[11px] text-[var(--text-muted)]">{rule.path || '*'}</td>
                        <td className="mono text-[11.5px] break-all">{rule.service}</td>
                        {!isViewer && (
                          <td className="text-right">
                            {rule.hostname && (
                              <Button size="sm" variant="danger-soft" onPress={() => removeHostname(rule)}>
                                {t('移除', 'Remove')}
                              </Button>
                            )}
                          </td>
                        )}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}

            {!isViewer && (
              <div className="panel-surface p-3 space-y-3">
                <div className="text-[12px] font-semibold">{t('添加公开域名映射', 'Add Public Hostname')}</div>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                  <div className="space-y-1">
                    <Label>{t('公开域名', 'Hostname')}</Label>
                    <Input value={hHost} onChange={(e) => setHHost(e.target.value)} placeholder="app.example.com" className="mono w-full" />
                  </div>
                  <div className="space-y-1">
                    <Label>{t('路径前缀（可选）', 'Path (optional)')}</Label>
                    <Input value={hPath} onChange={(e) => setHPath(e.target.value)} placeholder="/api/*" className="mono w-full" />
                  </div>
                  <div className="space-y-1">
                    <Label>{t('回源服务 URL', 'Origin Service URL')}</Label>
                    <Input value={hService} onChange={(e) => setHService(e.target.value)} placeholder="http://127.0.0.1:8080" className="mono w-full" />
                  </div>
                  <div className="space-y-1">
                    <Label>{t('HTTP Host 头（可选）', 'HTTP Host Header (optional)')}</Label>
                    <Input value={hHostHeader} onChange={(e) => setHHostHeader(e.target.value)} placeholder="internal.local" className="mono w-full" />
                  </div>
                </div>
                <div className="flex flex-wrap items-center gap-4">
                  <HeroCheckbox
                    checked={hCreateDNS}
                    onChange={setHCreateDNS}
                    label={<span className="text-[12px]">{t('自动创建橙云 CNAME', 'Auto-create proxied CNAME')}</span>}
                  />
                  <HeroCheckbox
                    checked={hNoTLS}
                    onChange={setHNoTLS}
                    label={<span className="text-[12px]">{t('跳过源站 TLS 校验', 'No TLS Verify')}</span>}
                  />
                </div>
                {hConflictMsg && (
                  <div className="rounded-lg border border-amber-500/30 bg-amber-500/10 p-2.5 flex flex-wrap items-center justify-between gap-2 text-[12px]">
                    <span>{hConflictMsg}</span>
                    <Button size="sm" variant="primary" isDisabled={savingHost} onPress={() => void addHostname(true)}>
                      {t('覆盖现有 DNS 记录', 'Overwrite DNS Record')}
                    </Button>
                  </div>
                )}
                <div className="flex justify-end">
                  <Button size="sm" variant="primary" isDisabled={savingHost} onPress={() => void addHostname()}>
                    {savingHost && <Spinner size="sm" color="current" />}
                    {t('添加映射', 'Add Hostname')}
                  </Button>
                </div>
              </div>
            )}
          </div>
        </Modal>
      )}

      {deployTunnel && (
        <Modal title={`${t('部署 cloudflared', 'Deploy cloudflared')} · ${deployTunnel.name}`} onClose={() => !deploying && setDeployTunnel(null)} widthClass="max-w-md">
          <div className="space-y-3">
            <div className="space-y-1">
              <Label>{t('目标节点', 'Target Node')}</Label>
              <HeroSelect
                value={deployNode}
                onChange={setDeployNode}
                options={nodes.map((n) => ({
                  value: n.id,
                  label: `${n.name}${n.status && n.status !== 'online' ? ` (${n.status})` : ''}`,
                }))}
              />
            </div>
            <div className="space-y-1">
              <Label>{t('运行方式', 'Deployment Method')}</Label>
              <HeroSelect
                value={deployMethod}
                onChange={(v) => setDeployMethod(v === 'systemd' ? 'systemd' : 'docker')}
                options={[
                  { value: 'docker', label: t('Docker 容器（支持多 Tunnel 共存，推荐）', 'Docker container (multi-tunnel, recommended)') },
                  { value: 'systemd', label: t('systemd 服务（单节点单连接器）', 'systemd service (one per node)') },
                ]}
              />
            </div>
            <p className="text-[11px] text-[var(--text-subtle)]">
              {t('运行令牌仅经主控环境变量或加密安装下发，不会回显至浏览器。', 'The connector token is passed securely via environment variable and never exposed to the browser.')}
            </p>
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" isDisabled={deploying} onPress={() => setDeployTunnel(null)}>{t('取消', 'Cancel')}</Button>
              <Button size="sm" variant="primary" isDisabled={deploying} onPress={() => void submitDeploy()}>
                {deploying && <Spinner size="sm" color="current" />}
                {t('开始部署', 'Deploy')}
              </Button>
            </div>
          </div>
        </Modal>
      )}
    </div>
  )
}
