import { Button, Input, Label, TextArea } from '@heroui/react'
import { api, copyText } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { QrCodeSvg } from '../QrCodeSvg'
import { NodeSummary } from '../Shell'
import { ConfirmDialog, HeroCheckbox, HeroSelect, HeroTabs, Modal } from '../UiPrimitives'
import { ForwardRuleRow } from './ForwardRulesTab'

export interface FirewallRuleRow {
  id: string
  action: string
  proto: string
  port: string
  source: string
  proc: string
  note: string
}

export function NetworkModals(p: {
  toast: (m: string, err?: boolean) => void
  onReload: () => void
  nodes: NodeSummary[]
  deploySSHModal: boolean
  setDeploySSHModal: (v: boolean) => void
  sshHost: string
  setSshHost: (v: string) => void
  sshPort: string
  setSshPort: (v: string) => void
  sshUser: string
  setSshUser: (v: string) => void
  sshAuthType: 'password' | 'key' | 'both'
  setSshAuthType: (v: 'password' | 'key' | 'both') => void
  sshPass: string
  setSshPass: (v: string) => void
  sshKeys: { id: string; name: string; algorithm: string }[]
  sshKeyId: string
  setSshKeyId: (v: string) => void
  sshPrivKey: string
  setSshPrivKey: (v: string) => void
  clientModal: boolean
  setClientModal: (v: boolean) => void
  clientName: string
  setClientName: (v: string) => void
  exportConf: { conf: string; qr_matrix?: boolean[][] } | null
  setExportConf: (v: { conf: string; qr_matrix?: boolean[][] } | null) => void
  fwRuleModal: boolean
  setFwRuleModal: (v: boolean) => void
  editingFwdId: string | null
  setEditingFwdId: (v: string | null) => void
  fEntry: string
  setFEntry: (v: string) => void
  fPort: number
  setFPort: (v: number) => void
  fProto: string
  setFProto: (v: string) => void
  fTargetNode: string
  setFTargetNode: (v: string) => void
  fTargetAddr: string
  setFTargetAddr: (v: string) => void
  fAutoFW: boolean
  setFAutoFW: (v: boolean) => void
  fRemark: string
  setFRemark: (v: string) => void
  addRuleModal: boolean
  setAddRuleModal: (v: boolean) => void
  rAction: string
  setRAction: (v: string) => void
  rProto: string
  setRProto: (v: string) => void
  rPort: string
  setRPort: (v: string) => void
  rSource: string
  setRSource: (v: string) => void
  rNote: string
  setRNote: (v: string) => void
  dnsLBOpen: boolean
  setDnsLBOpen: (v: boolean) => void
  dnsAccounts: { id: string; name: string; provider: string }[]
  dnsAccId: string
  setDnsAccId: (v: string) => void
  dnsZones: { id: string; name: string }[]
  setDnsZones: (v: { id: string; name: string }[]) => void
  dnsDomain: string
  setDnsDomain: (v: string) => void
  dnsSub: string
  setDnsSub: (v: string) => void
  dnsTTL: string
  setDnsTTL: (v: string) => void
  dnsProxied: boolean
  setDnsProxied: (v: boolean) => void
  frontNodeIds: string[]
  frontMultiChecked: Record<string, boolean>
  delForward: ForwardRuleRow | null
  setDelForward: (v: ForwardRuleRow | null) => void
  delFwRule: FirewallRuleRow | null
  setDelFwRule: (v: FirewallRuleRow | null) => void
}) {
  const { t } = useI18n()
  return (
    <>
      {p.deploySSHModal && (
        <Modal title={t('SSH 一键部署节点并加入 wg0 组网', 'SSH Deploy Agent & WireGuard Mesh')} onClose={() => p.setDeploySSHModal(false)} widthClass="max-w-md">
          <div className="space-y-3">
            <Input className="mono h-8 w-full" placeholder={t('远端服务器公网 IP', 'Remote Server IP')} value={p.sshHost} onChange={(e) => p.setSshHost(e.target.value)} />
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
              <Input className="mono h-8 w-full" placeholder={t('SSH 端口 (22)', 'SSH Port (22)')} value={p.sshPort} onChange={(e) => p.setSshPort(e.target.value)} />
              <Input className="mono h-8 w-full" placeholder={t('用户名 (root)', 'User (root)')} value={p.sshUser} onChange={(e) => p.setSshUser(e.target.value)} />
            </div>
            <HeroTabs
              variant="secondary"
              value={p.sshAuthType}
              onChange={(k) => p.setSshAuthType(k as 'password' | 'key' | 'both')}
              items={[
                { key: 'password', label: t('仅密码', 'Password') },
                { key: 'key', label: t('仅密钥', 'Key') },
                { key: 'both', label: t('密码 + 密钥', 'Both') },
              ]}
            />
            {(p.sshAuthType === 'key' || p.sshAuthType === 'both') && (
              <div className="space-y-2">
                {p.sshKeys.length > 0 && (
                  <HeroSelect
                    value={p.sshKeyId || '__raw__'}
                    onChange={(v) => p.setSshKeyId(v === '__raw__' ? '' : v)}
                    options={[
                      ...p.sshKeys.map((k) => ({ value: k.id, label: `${k.name} (${k.algorithm})` })),
                      { value: '__raw__', label: t('-- 手动粘贴私钥 --', '-- Paste Private Key --') },
                    ]}
                  />
                )}
                {(!p.sshKeyId || p.sshKeys.length === 0) && (
                  <TextArea
                    aria-label="Private Key"
                    spellCheck={false}
                    className="mono w-full min-h-[90px] text-[11px]"
                    placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
                    value={p.sshPrivKey}
                    onChange={(e) => p.setSshPrivKey(e.target.value)}
                  />
                )}
              </div>
            )}
            {(p.sshAuthType === 'password' || p.sshAuthType === 'both') && (
              <Input type="password" className="mono h-8 w-full" placeholder={t('SSH 登录密码', 'SSH Password')} value={p.sshPass} onChange={(e) => p.setSshPass(e.target.value)} />
            )}
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => p.setDeploySSHModal(false)}>
                {t('取消')}
              </Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  await api('/api/v1/wg/deploy-ssh', {
                    method: 'POST',
                    body: JSON.stringify({
                      host: p.sshHost.trim(),
                      port: p.sshPort,
                      username: p.sshUser,
                      auth_type: p.sshAuthType,
                      password: p.sshPass,
                      ssh_key_id: p.sshKeyId,
                      private_key: p.sshKeyId ? '' : p.sshPrivKey,
                    }),
                  })
                  p.toast(t('已提交一键 SSH 组网部署后台任务', 'SSH deployment task started'))
                  p.setDeploySSHModal(false)
                }}
              >
                {t('立即 SSH 部署并组网', 'Deploy via SSH')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {p.clientModal && (
        <Modal title={t('新增管理员 WireGuard 客户端', 'Add Admin WireGuard Client')} onClose={() => p.setClientModal(false)} widthClass="max-w-sm">
          <div className="space-y-3">
            <Input className="h-8 w-full" placeholder={t('设备名称 e.g. Windows-PC', 'Device name e.g. Windows-PC')} value={p.clientName} onChange={(e) => p.setClientName(e.target.value)} />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => p.setClientModal(false)}>
                {t('取消')}
              </Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  await api('/api/v1/wg/clients', { method: 'POST', body: JSON.stringify({ name: p.clientName.trim() }) })
                  p.toast(t('已创建 WireGuard 客户端 Peer', 'WireGuard client peer created'))
                  p.setClientModal(false)
                  p.onReload()
                }}
              >
                {t('创建', 'Create')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {p.exportConf && (
        <Modal title={t('WireGuard 客户端配置 (.conf)', 'WireGuard Config (.conf)')} onClose={() => p.setExportConf(null)} widthClass="max-w-md">
          <div className="space-y-3">
            {p.exportConf.qr_matrix && (
              <div className="flex justify-center p-2 panel-surface rounded-xl">
                <QrCodeSvg matrix={p.exportConf.qr_matrix} size={180} alt="WireGuard QR" />
              </div>
            )}
            <pre className="mono text-[11px] bg-[var(--surface)] border border-[var(--border)] rounded p-3 overflow-x-auto">{p.exportConf.conf}</pre>
            <div className="flex justify-end">
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  await copyText(p.exportConf!.conf)
                  p.toast(t('配置已复制到剪贴板', 'Config copied to clipboard'))
                }}
              >
                {t('复制配置', 'Copy Config')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {p.fwRuleModal && (
        <Modal
          title={p.editingFwdId ? t('编辑端口转发规则', 'Edit Port Forward') : t('新建端口转发 (任意节点 → 任意节点)', 'New Port Forward (Any → Any Node)')}
          onClose={() => p.setFwRuleModal(false)}
          widthClass="max-w-md"
        >
          <div className="space-y-3">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('入口节点', 'Entry Node')}</Label>
                <HeroSelect value={p.fEntry} onChange={p.setFEntry} options={p.nodes.map((n) => ({ value: n.id, label: n.name }))} />
              </div>
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('目标节点', 'Target Node')}</Label>
                <HeroSelect value={p.fTargetNode} onChange={p.setFTargetNode} options={p.nodes.map((n) => ({ value: n.id, label: n.name }))} />
              </div>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
              <Input type="number" className="mono h-8 w-full" placeholder={t('入口监听端口', 'Listen Port')} value={String(p.fPort)} onChange={(e) => p.setFPort(Number(e.target.value))} />
              <HeroSelect
                value={p.fProto}
                onChange={p.setFProto}
                options={[
                  { value: 'TCP+UDP', label: 'TCP+UDP' },
                  { value: 'TCP', label: 'TCP' },
                  { value: 'UDP', label: 'UDP' },
                ]}
              />
            </div>
            <Input className="mono h-8 w-full" placeholder={t('目标地址 e.g. 10.66.0.2:5432 或 127.0.0.1:8080', 'Target e.g. 10.66.0.2:5432 or 127.0.0.1:8080')} value={p.fTargetAddr} onChange={(e) => p.setFTargetAddr(e.target.value)} />
            <Input className="h-8 w-full" placeholder={t('备注')} value={p.fRemark} onChange={(e) => p.setFRemark(e.target.value)} />
            <HeroCheckbox checked={p.fAutoFW} onChange={p.setFAutoFW} label={t('自动在入口防火墙放行该监听端口', 'Auto-allow port in entry firewall')} />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => p.setFwRuleModal(false)}>
                {t('取消')}
              </Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  const body = JSON.stringify({
                    entry_node_id: p.fEntry,
                    listen_port: p.fPort,
                    protocol: p.fProto,
                    target_node_id: p.fTargetNode,
                    target_addr: p.fTargetAddr.trim(),
                    auto_firewall: p.fAutoFW,
                    remark: p.fRemark,
                  })
                  if (p.editingFwdId) {
                    await api(`/api/v1/forwards/${p.editingFwdId}`, { method: 'PUT', body })
                    p.toast(t('端口转发规则已更新并热重载', 'Forward rule updated'))
                  } else {
                    await api('/api/v1/forwards', { method: 'POST', body })
                    p.toast(t('端口转发规则已创建并启动', 'Forward rule started'))
                  }
                  p.setFwRuleModal(false)
                  p.setEditingFwdId(null)
                  p.onReload()
                }}
              >
                {p.editingFwdId ? t('保存并重载', 'Save & Reload') : t('确认启动', 'Create & Start')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {p.addRuleModal && (
        <Modal title={t('添加防火墙规则', 'Add Firewall Rule')} onClose={() => p.setAddRuleModal(false)} widthClass="max-w-md">
          <div className="space-y-3">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
              <HeroSelect
                value={p.rAction}
                onChange={p.setRAction}
                options={[
                  { value: 'ACCEPT', label: t('ACCEPT (放行)', 'ACCEPT (Allow)') },
                  { value: 'DROP', label: t('DROP (封禁)', 'DROP (Block)') },
                ]}
              />
              <HeroSelect
                value={p.rProto}
                onChange={p.setRProto}
                options={[
                  { value: 'TCP', label: 'TCP' },
                  { value: 'UDP', label: 'UDP' },
                  { value: 'TCP+UDP', label: 'TCP+UDP' },
                ]}
              />
            </div>
            <Input className="mono h-8 w-full" placeholder={t('端口或范围 e.g. 443 或 8000-8100', 'Port or range e.g. 443 or 8000-8100')} value={p.rPort} onChange={(e) => p.setRPort(e.target.value)} />
            <Input className="mono h-8 w-full" placeholder={t('来源 IP (留空表示全部)', 'Source IP (blank = any)')} value={p.rSource} onChange={(e) => p.setRSource(e.target.value)} />
            <Input className="h-8 w-full" placeholder={t('备注')} value={p.rNote} onChange={(e) => p.setRNote(e.target.value)} />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => p.setAddRuleModal(false)}>
                {t('取消')}
              </Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  await api('/api/v1/firewall/rules', {
                    method: 'POST',
                    body: JSON.stringify({ action: p.rAction, proto: p.rProto, port: p.rPort.trim(), source: p.rSource.trim(), note: p.rNote }),
                  })
                  p.toast(t('防火墙规则已写入', 'Firewall rule added'))
                  p.setAddRuleModal(false)
                  p.onReload()
                }}
              >
                {t('添加规则', 'Add Rule')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {p.dnsLBOpen && (
        <Modal title={t('同步前置节点到 DNS 轮询负载均衡 (多 A 记录)', 'Sync Front Nodes to DNS Round-Robin LB')} onClose={() => p.setDnsLBOpen(false)} widthClass="max-w-md">
          <div className="space-y-3">
            <p className="text-[11px] text-[var(--text-muted)]">
              {t(
                '将所选前置节点 (B、C...) 的公网 IP 一键写入同一子域名的多条 A 记录，客户端访问该域名时自动均衡分发至各前置节点。',
                'Creates multiple A records pointing to your active front nodes for round-robin DNS load balancing.',
              )}
            </p>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('DNS 接口账号', 'DNS Account')}</Label>
              {p.dnsAccounts.length > 0 ? (
                <HeroSelect
                  value={p.dnsAccId}
                  onChange={async (id) => {
                    p.setDnsAccId(id)
                    const zs = await api<{ id: string; name: string }[]>(`/api/v1/dns/accounts/${id}/zones`, {
                      nodeId: 'local',
                      silentError: true,
                    }).catch(() => [])
                    p.setDnsZones(zs || [])
                    if (zs && zs.length > 0) p.setDnsDomain(zs[0].name)
                  }}
                  options={p.dnsAccounts.map((a) => ({ value: a.id, label: `${a.name} (${a.provider})` }))}
                />
              ) : (
                <div className="panel-surface p-2 text-[11px] text-[var(--text-muted)]">
                  {t('暂无 DNS 接口账号，请先在「网站 → DNS 解析与接口」添加 Cloudflare / DNSPod / 阿里云凭据。', 'Add a DNS account in Websites first.')}
                </div>
              )}
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('主域名', 'Domain')}</Label>
              {p.dnsZones.length > 0 ? (
                <HeroSelect value={p.dnsDomain} onChange={p.setDnsDomain} options={p.dnsZones.map((z) => ({ value: z.name, label: z.name }))} />
              ) : (
                <Input className="mono w-full h-8" placeholder="example.com" value={p.dnsDomain} onChange={(e) => p.setDnsDomain(e.target.value)} />
              )}
            </div>
            <div className="grid grid-cols-2 gap-2">
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('主机记录', 'Subdomain')}</Label>
                <Input className="mono w-full h-8" placeholder="db" value={p.dnsSub} onChange={(e) => p.setDnsSub(e.target.value)} />
              </div>
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">TTL (s)</Label>
                <Input type="number" className="mono w-full h-8" value={p.dnsTTL} onChange={(e) => p.setDnsTTL(e.target.value)} />
              </div>
            </div>
            <HeroCheckbox checked={p.dnsProxied} onChange={p.setDnsProxied} label={t('Cloudflare 代理 (仅 HTTP/HTTPS 反代适用)', 'Cloudflare Proxied')} />
            <Button
              size="sm"
              variant="primary"
              fullWidth
              isDisabled={!p.dnsAccId || !p.dnsDomain.trim()}
              onPress={async () => {
                const entryIds = p.frontNodeIds.filter((id) => p.frontMultiChecked[id])
                const res = await api<{ fqdn: string; ips: string[] }>('/api/v1/forwards/dns-lb', {
                  method: 'POST',
                  nodeId: 'local',
                  body: JSON.stringify({
                    dns_account_id: p.dnsAccId,
                    domain: p.dnsDomain.trim(),
                    record_name: p.dnsSub.trim() || '@',
                    entry_node_ids: entryIds.length > 0 ? entryIds : p.frontNodeIds,
                    ttl: Number(p.dnsTTL) || 60,
                    proxied: p.dnsProxied,
                  }),
                })
                p.toast(t('已同步 {n} 条 A 记录到 {fqdn}', 'Synced {n} A records to {fqdn}', { n: res.ips?.length || 0, fqdn: res.fqdn }))
                p.setDnsLBOpen(false)
              }}
            >
              {t('一键同步多节点 DNS 轮询', 'Sync Multi-Node DNS Records')}
            </Button>
          </div>
        </Modal>
      )}

      <ConfirmDialog
        open={!!p.delForward}
        danger
        title={t('删除端口转发规则', 'Delete Port Forward')}
        message={t('确认删除端口转发规则 :{port} ({proto})？', 'Delete port forward :{port} ({proto})?', {
          port: p.delForward?.listen_port || 0,
          proto: p.delForward?.protocol || '',
        })}
        onCancel={() => p.setDelForward(null)}
        onConfirm={async () => {
          if (!p.delForward) return
          await api(`/api/v1/forwards/${p.delForward.id}`, { method: 'DELETE', confirm: true })
          p.toast(t('已删除转发规则', 'Forward deleted'))
          p.setDelForward(null)
          p.onReload()
        }}
      />

      <ConfirmDialog
        open={!!p.delFwRule}
        danger
        title={t('删除防火墙规则', 'Delete Firewall Rule')}
        message={t('确认移除防火墙规则 ({action} {proto}/{port})？', 'Remove firewall rule ({action} {proto}/{port})?', {
          action: p.delFwRule?.action || '',
          proto: p.delFwRule?.proto || '',
          port: p.delFwRule?.port || '',
        })}
        onCancel={() => p.setDelFwRule(null)}
        onConfirm={async () => {
          if (!p.delFwRule) return
          await api(`/api/v1/firewall/rules?id=${encodeURIComponent(p.delFwRule.id)}`, { method: 'DELETE', confirm: true })
          p.toast(t('已删除规则', 'Rule deleted'))
          p.setDelFwRule(null)
          p.onReload()
        }}
      />
    </>
  )
}
