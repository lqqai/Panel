import { useEffect, useState } from 'react'
import { Button, Input, Label } from '@heroui/react'
import { Copy, QrCode, ShieldCheck, X } from 'lucide-react'
import { api, copyText } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { CodeEditor } from '../CodeEditor'
import { QrCodeSvg } from '../QrCodeSvg'
import { HeroCheckbox, Modal } from '../UiPrimitives'
import {
  buildHy2ShareURI,
  buildTsubasaShareURI,
  buildYamabikoClientConfig,
  extractHy2Password,
  extractTsubasaPassword,
  extractTunnelFirewallRule,
  randomSecret,
  replaceHy2Password,
  replaceTsubasaPassword,
} from './tunnelHelpers'

export interface TunnelToolRef {
  id: string
  name: string
  installed: boolean
  config_path: string
  service_name: string
}

export function TunnelConfigModal({
  tunnel,
  hostAddr = '',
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
  hostAddr?: string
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
  const hy2Dir = tunnel.config_path.replace(/[/\\][^/\\]+$/, '') || '/opt/panel/data/tunnels/hysteria2'
  const hy2Cert = `${hy2Dir}/server.crt`
  const hy2Key = `${hy2Dir}/server.key`
  const [qrUri, setQrUri] = useState('')
  const [qrMatrix, setQrMatrix] = useState<boolean[][] | null>(null)
  const [qrLoading, setQrLoading] = useState(false)
  const [fwLoading, setFwLoading] = useState(false)
  const fwRule = extractTunnelFirewallRule(tunnel.id, tunCfg)

  useEffect(() => {
    setQrUri('')
    setQrMatrix(null)
  }, [tunnel.id, tunCfg])

  const openShareQR = async () => {
    const share =
      tunnel.id === 'tsubasa'
        ? buildTsubasaShareURI(tunCfg, hostAddr)
        : buildHy2ShareURI(tunCfg, hostAddr)
    if (share.error) {
      toast(share.error, true)
      return
    }
    setQrLoading(true)
    try {
      const res = await api<{ matrix: boolean[][] }>('/api/v1/tools/qrcode', {
        method: 'POST',
        body: JSON.stringify({ text: share.uri }),
      })
      setQrUri(share.uri)
      setQrMatrix(res.matrix || null)
    } catch {
      // handled by api() error toast
    } finally {
      setQrLoading(false)
    }
  }

  const allowFirewallPort = async () => {
    if (!fwRule) return
    setFwLoading(true)
    try {
      await api('/api/v1/firewall/rules', {
        method: 'POST',
        body: JSON.stringify({
          action: 'allow',
          proto: fwRule.proto,
          port: fwRule.port,
          source: '',
          note: fwRule.note,
        }),
      })
      toast(
        t('已在防火墙放行 {port}/{proto}', 'Allowed {port}/{proto} in firewall', {
          port: fwRule.port,
          proto: fwRule.proto.toUpperCase(),
        }),
      )
    } catch {
      // handled by api() error toast
    } finally {
      setFwLoading(false)
    }
  }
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
          {tunnel.id === 'tsubasa' && (
            <>
              <Button
                size="sm"
                variant="outline"
                onPress={() => {
                  const pw = extractTsubasaPassword(tunCfg) || randomSecret(24)
                  setTunCfg(
                    `# Tsubasa Exit / Full-IP VPN 网关 (tsubasa-tun，适配 Yamabiko)\nmode        = "server"\nlisten      = ":15300"\ntun-addr    = "10.9.0.1/24"\ngateway     = true\nstreams     = true\nfec         = true\nobfs        = true\nobfs-prefix = "tls"\npassword    = "${pw}"\n`,
                  )
                }}
              >
                {t('Exit / Yamabiko 服务端', 'Exit / Yamabiko')}
              </Button>
              <Button
                size="sm"
                variant="outline"
                onPress={() => {
                  const pw = extractTsubasaPassword(tunCfg) || randomSecret(24)
                  setTunCfg(
                    `# Tsubasa QUIC HTTP/3 伪装模式 (tsubasa-tun)\nmode      = "server"\nlisten    = ":443"\ntun-addr  = "10.9.0.1/24"\ngateway   = true\nstreams   = true\nfec       = true\nobfs      = false\nlook      = "quic"\nlook-site = "www.bing.com:443"\npassword  = "${pw}"\n`,
                  )
                }}
              >
                {t('QUIC 伪装 (HTTP/3)', 'QUIC Look')}
              </Button>
              <Button
                size="sm"
                variant="outline"
                onPress={() => {
                  const pw = extractTsubasaPassword(tunCfg) || randomSecret(24)
                  setTunCfg(
                    `# Tsubasa UDP 隧道 (tsubasa-server，如前置 WireGuard)\nlisten      = ":15300"\nupstream    = "127.0.0.1:51820"\nfec         = true\nharq        = true\nobfs        = true\nobfs-prefix = "tls"\npassword    = "${pw}"\n`,
                  )
                }}
              >
                {t('UDP 隧道 (WireGuard)', 'UDP Tunnel')}
              </Button>
              <Button
                size="sm"
                variant="outline"
                onPress={() => {
                  const pw = extractTsubasaPassword(tunCfg) || randomSecret(24)
                  setTunCfg(
                    `# Tsubasa 中继节点 (tsubasa-middle)\nlisten      = ":15300"\nnext        = "landing.example:15300"\nfec         = true\nobfs        = true\nobfs-prefix = "tls"\npassword    = "${pw}"\n`,
                  )
                }}
              >
                {t('中继节点 (Middle)', 'Middle Relay')}
              </Button>
              <Button size="sm" variant="outline" onPress={() => setTunCfg((prev) => replaceTsubasaPassword(prev, randomSecret(24)))}>
                {t('随机密钥', 'New Secret')}
              </Button>
              <Button
                size="sm"
                variant="outline"
                onPress={async () => {
                  const { uri, error } = buildTsubasaShareURI(tunCfg, hostAddr)
                  if (error) {
                    toast(error, true)
                    return
                  }
                  await copyText(uri)
                  toast(t('已复制 tsubasa:// 分享链接', 'Copied tsubasa:// link'))
                }}
              >
                {t('复制 tsubasa:// 链接', 'Copy tsubasa://')}
              </Button>
              <Button
                size="sm"
                variant="outline"
                isDisabled={qrLoading}
                onPress={openShareQR}
              >
                <QrCode className="w-3.5 h-3.5 mr-1" />
                {t('扫码导入', 'QR Code')}
              </Button>
              <Button
                size="sm"
                variant="outline"
                onPress={async () => {
                  const { text, error } = buildYamabikoClientConfig(tunCfg, hostAddr)
                  if (error) {
                    toast(error, true)
                    return
                  }
                  await copyText(text)
                  toast(t('已复制 Yamabiko 客户端配置', 'Copied yamabiko.toml'))
                }}
              >
                {t('复制 Yamabiko 配置', 'Copy yamabiko.toml')}
              </Button>
            </>
          )}
          {tunnel.id === 'hysteria2' && (
            <>
              <Button
                size="sm"
                variant="outline"
                onPress={() => {
                  const pw = extractHy2Password(tunCfg) || randomSecret(24)
                  setTunCfg(
                    `# Hysteria 2 (hy2) 自签证书 (IP 直连)\nlisten: :8443\n\ntls:\n  cert: ${hy2Cert}\n  key: ${hy2Key}\n\nauth:\n  type: password\n  password: "${pw}"\n\nmasquerade:\n  type: proxy\n  proxy:\n    url: https://news.ycombinator.com/\n    rewriteHost: true\n`,
                  )
                }}
              >
                {t('自签证书 (IP 直连)', 'Self-Signed IP')}
              </Button>
              <Button
                size="sm"
                variant="outline"
                onPress={() => {
                  const pw = extractHy2Password(tunCfg) || randomSecret(24)
                  setTunCfg(
                    `# Hysteria 2 (hy2) ACME 自动域名证书\nlisten: :443\n\nacme:\n  domains:\n    - your.domain.com\n  email: admin@your.domain.com\n\nauth:\n  type: password\n  password: "${pw}"\n\nmasquerade:\n  type: proxy\n  proxy:\n    url: https://news.ycombinator.com/\n    rewriteHost: true\n`,
                  )
                }}
              >
                {t('ACME 域名证书', 'ACME Domain')}
              </Button>
              <Button
                size="sm"
                variant="outline"
                onPress={() => {
                  setTunCfg((prev) => {
                    if (/^\s*obfs\s*:/m.test(prev)) return prev
                    const sep = prev.endsWith('\n') ? '' : '\n'
                    return `${prev}${sep}\nobfs:\n  type: salamander\n  salamander:\n    password: "${randomSecret(16)}"\n`
                  })
                }}
              >
                {t('Salamander 混淆', 'Add Salamander')}
              </Button>
              <Button size="sm" variant="outline" onPress={() => setTunCfg((prev) => replaceHy2Password(prev, randomSecret(24)))}>
                {t('随机密码', 'New Password')}
              </Button>
              <Button
                size="sm"
                variant="outline"
                onPress={async () => {
                  const { uri, error } = buildHy2ShareURI(tunCfg, hostAddr)
                  if (error) {
                    toast(error, true)
                    return
                  }
                  await copyText(uri)
                  toast(t('已复制 hysteria2:// 分享链接', 'Copied hysteria2:// link'))
                }}
              >
                {t('复制 hy2:// 链接', 'Copy hy2://')}
              </Button>
              <Button
                size="sm"
                variant="outline"
                isDisabled={qrLoading}
                onPress={openShareQR}
              >
                <QrCode className="w-3.5 h-3.5 mr-1" />
                {t('扫码导入', 'QR Code')}
              </Button>
            </>
          )}
          {fwRule && (
            <Button
              size="sm"
              variant="outline"
              isDisabled={fwLoading}
              onPress={allowFirewallPort}
            >
              <ShieldCheck className="w-3.5 h-3.5 mr-1" />
              {t('放行 {port}/{proto}', 'Allow {port}/{proto}', {
                port: fwRule.port,
                proto: fwRule.proto,
              })}
            </Button>
          )}
        </div>

        {qrMatrix && qrUri && (
          <div className="panel-surface p-3 rounded-xl border border-[var(--border)] flex flex-col sm:flex-row items-center gap-3">
            <QrCodeSvg matrix={qrMatrix} size={172} alt={`${tunnel.name} Share QR Code`} />
            <div className="flex-1 min-w-0 space-y-2 w-full">
              <div className="flex items-center justify-between gap-2">
                <span className="text-[12px] font-semibold">
                  {t('手机客户端扫码导入', 'Scan to Import on Mobile')}
                </span>
                <Button size="sm" variant="outline" isIconOnly aria-label={t('关闭二维码', 'Close QR Code')} onPress={() => { setQrUri(''); setQrMatrix(null) }}>
                  <X className="w-3.5 h-3.5" />
                </Button>
              </div>
              <pre className="mono text-[10.5px] p-2 rounded-lg bg-[var(--bg-elevated)] border border-[var(--border)] whitespace-pre-wrap break-all max-h-24 overflow-y-auto">
                {qrUri}
              </pre>
              <Button
                size="sm"
                variant="outline"
                onPress={async () => {
                  await copyText(qrUri)
                  toast(t('已复制分享链接', 'Copied share link'))
                }}
              >
                <Copy className="w-3 h-3 mr-1" />
                {t('复制链接', 'Copy URI')}
              </Button>
            </div>
          </div>
        )}

        {tunnel.id === 'tsubasa' && (
          <div className="panel-surface p-2 text-[11px] text-[var(--text-muted)] leading-relaxed">
            {t(
              '一键下载官方 AFK-in-RL/tsubasa 全套二进制（tsubasa-tun / server / client / middle），自动按配置切换启动程序。支持单端口 (:15300) 或端口范围 (:15300-15307)，请在防火墙/安全组放行对应 UDP 端口。',
              'Downloads official AFK-in-RL/tsubasa binaries and auto-selects the binary by config mode. Supports single port or range; allow the UDP port(s) in your firewall.',
            )}
          </div>
        )}
        {tunnel.id === 'hysteria2' && (
          <div className="panel-surface p-2 text-[11px] text-[var(--text-muted)] leading-relaxed">
            {t(
              '自签模式安装时自动生成 10 年期 ECDSA TLS 证书（CN=bing.com）。请在防火墙/安全组放行对应 UDP 端口（默认 8443/udp）。',
              'Self-signed mode auto-generates a 10-year ECDSA TLS cert on install. Allow the UDP port (default 8443/udp) in your firewall.',
            )}
          </div>
        )}

        <div>
          <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('配置文件内容', 'Configuration Content')}</Label>
          <CodeEditor
            ariaLabel="Tunnel Config"
            language={tunnel.config_path.toLowerCase().endsWith('.json') ? 'json' : tunnel.config_path.toLowerCase().endsWith('.env') ? 'env' : tunnel.config_path.toLowerCase().match(/\.ya?ml$/) ? 'yaml' : 'plain'}
            value={tunCfg}
            onChange={setTunCfg}
            minHeightClass="min-h-[220px]"
            maxHeightClass="max-h-[45vh]"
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
