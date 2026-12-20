import { Button, Input, Label, TextArea } from '@heroui/react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroCheckbox, Modal } from '../UiPrimitives'

export interface TunnelToolRef {
  id: string
  name: string
  installed: boolean
  config_path: string
  service_name: string
}

export function TunnelConfigModal({
  tunnel,
  tunCfg,
  tunExtraArgs,
  setTunCfg,
  setTunExtraArgs,
  onClose,
  onRequestUninstall,
  onSaved,
  toast,
}: {
  tunnel: TunnelToolRef
  tunCfg: string
  tunExtraArgs: string
  setTunCfg: (v: string | ((prev: string) => string)) => void
  setTunExtraArgs: (v: string) => void
  onClose: () => void
  onRequestUninstall: () => void
  onSaved: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  return (
    <Modal
      title={`${tunnel.name} · ${tunnel.installed ? t('配置与管理', 'Configure & Manage') : t('部署与初始化配置', 'Deploy & Configure')}`}
      onClose={onClose}
      widthClass="max-w-2xl"
    >
      <div className="space-y-3">
        <div className="panel-surface p-2.5 flex flex-wrap items-center justify-between gap-2 text-[11px] mono">
          <span>{tunnel.config_path}</span>
          <span className="text-[var(--text-muted)]">{tunnel.service_name}</span>
        </div>

        <div className="flex flex-wrap gap-1.5">
          {tunnel.id === 'cloudflared' && (
            <Button
              size="sm"
              variant="outline"
              onPress={() => setTunCfg('# Cloudflare Zero Trust Tunnel Token\nTUNNEL_TOKEN=eyJhIjoi...\n')}
            >
              {t('填入 Token 模板', 'Token Template')}
            </Button>
          )}
          {tunnel.id === 'frpc' && (
            <Button
              size="sm"
              variant="outline"
              onPress={() =>
                setTunCfg(
                  'serverAddr = "1.2.3.4"\nserverPort = 7000\nauth.token = "panel_frp_token"\n\n[[proxies]]\nname = "ssh"\ntype = "tcp"\nlocalIP = "127.0.0.1"\nlocalPort = 22\nremotePort = 6022\n',
                )
              }
            >
              {t('SSH/TCP 穿透模板', 'TCP Tunnel Template')}
            </Button>
          )}
          {tunnel.id === 'frps' && (
            <Button
              size="sm"
              variant="outline"
              onPress={() =>
                setTunCfg(
                  'bindPort = 7000\nauth.token = "panel_frp_token"\nvhostHTTPPort = 8080\nwebServer.addr = "127.0.0.1"\nwebServer.port = 7500\nwebServer.user = "admin"\nwebServer.password = "admin"\n',
                )
              }
            >
              {t('标准服务端模板', 'Server Template')}
            </Button>
          )}
          {tunnel.id === 'realm' && (
            <Button
              size="sm"
              variant="outline"
              onPress={() =>
                setTunCfg((prev) => `${prev.trimEnd()}\n\n[[endpoints]]\nlisten = "0.0.0.0:20080"\nremote = "10.66.0.2:80"\n`)
              }
            >
              {t('+ 追加转发端点', '+ Append Endpoint')}
            </Button>
          )}
          {tunnel.id === 'gost' && (
            <Button
              size="sm"
              variant="outline"
              onPress={() =>
                setTunCfg(
                  'services:\n  - name: relay-0\n    addr: ":18080"\n    handler:\n      type: relay\n    listener:\n      type: tcp\n    forwarder:\n      nodes:\n        - name: target-0\n          addr: "127.0.0.1:80"\n',
                )
              }
            >
              {t('Relay 转发模板', 'Relay Template')}
            </Button>
          )}
        </div>

        <div>
          <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('配置文件内容', 'Configuration Content')}</Label>
          <TextArea
            aria-label="Tunnel Config"
            spellCheck={false}
            className="mono w-full min-h-[220px] text-[12px]"
            value={tunCfg}
            onChange={(e) => setTunCfg(e.target.value)}
          />
        </div>

        <div>
          <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('额外启动参数 (可选)', 'Extra CLI Args (optional)')}</Label>
          <Input className="mono w-full h-8" value={tunExtraArgs} onChange={(e) => setTunExtraArgs(e.target.value)} />
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
          {tunnel.installed ? (
            <Button size="sm" variant="outline" onPress={onRequestUninstall}>
              {t('卸载', 'Uninstall')}
            </Button>
          ) : (
            <span />
          )}
          <div className="flex gap-2">
            <Button size="sm" variant="outline" onPress={onClose}>
              {t('取消')}
            </Button>
            <Button
              size="sm"
              variant="primary"
              onPress={async () => {
                if (tunnel.installed) {
                  await api(`/api/v1/tools/tunnels/${tunnel.id}/config`, {
                    method: 'PUT',
                    body: JSON.stringify({ config_text: tunCfg, extra_args: tunExtraArgs }),
                  })
                  toast(t('{name} 配置已保存并重启', '{name} config saved & restarted', { name: tunnel.name }))
                } else {
                  await api(`/api/v1/tools/tunnels/${tunnel.id}/install`, {
                    method: 'POST',
                    body: JSON.stringify({ config_text: tunCfg, extra_args: tunExtraArgs }),
                  })
                  toast(t('已发起 {name} 安装部署任务', 'Install started for {name}', { name: tunnel.name }))
                }
                onClose()
                onSaved()
              }}
            >
              {tunnel.installed ? t('保存配置并重启', 'Save & Restart') : t('立即安装并启动', 'Install & Start')}
            </Button>
          </div>
        </div>
      </div>
    </Modal>
  )
}

export function TunnelUninstallModal({
  tunnel,
  purge,
  setPurge,
  onClose,
  onDone,
  toast,
}: {
  tunnel: TunnelToolRef
  purge: boolean
  setPurge: (v: boolean) => void
  onClose: () => void
  onDone: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  return (
    <Modal title={`${t('确认卸载', 'Confirm Uninstall')} · ${tunnel.name}`} onClose={onClose} widthClass="max-w-md">
      <div className="space-y-4">
        <p className="text-[12px] text-[var(--text-muted)]">
          {t('将停止并移除 systemd 服务 {svc} 与二进制文件。', 'Stops and removes systemd unit {svc} and binary.', {
            svc: tunnel.service_name,
          })}
        </p>
        <HeroCheckbox checked={purge} onChange={setPurge} label={t('同时删除配置文件目录', 'Also delete config directory')} />
        <div className="flex justify-end gap-2">
          <Button size="sm" variant="outline" onPress={onClose}>{t('取消')}</Button>
          <Button
            size="sm"
            variant="danger"
            onPress={async () => {
              await api(`/api/v1/tools/tunnels/${tunnel.id}?purge=${purge ? '1' : '0'}`, {
                method: 'DELETE',
                confirm: true,
              })
              toast(t('已卸载 {name}', 'Uninstalled {name}', { name: tunnel.name }))
              onDone()
            }}
          >
            {t('确认卸载', 'Confirm Uninstall')}
          </Button>
        </div>
      </div>
    </Modal>
  )
}
