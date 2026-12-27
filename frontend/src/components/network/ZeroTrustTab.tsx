import { useEffect, useState } from 'react'
import { Button, Input, Label } from '@heroui/react'
import { api, copyText } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroCheckbox, StatusDot, ViewportCard } from '../UiPrimitives'

interface ZTPolicy {
  id: string
  domain: string
  enabled: boolean
  allowed_roles: string[]
  require_2fa: boolean
}

interface ZTTunnel {
  id: string
  name: string
  local_port: number
  target_addr: string
  status: string
}

export function ZeroTrustTab({ toast, isViewer }: { toast: (m: string, err?: boolean) => void; isViewer: boolean }) {
  const { t } = useI18n()
  const [policies, setPolicies] = useState<ZTPolicy[]>([])
  const [tunnels, setTunnels] = useState<ZTTunnel[]>([])
  const [dom, setDom] = useState('')
  const [req2FA, setReq2FA] = useState(false)
  const [tunName, setTunName] = useState('')
  const [tunTarget, setTunTarget] = useState('127.0.0.1:8096')
  const [lastToken, setLastToken] = useState('')

  const load = async () => {
    const [p, tu] = await Promise.all([
      api<ZTPolicy[]>('/api/v1/zerotrust/policies').catch(() => []),
      api<ZTTunnel[]>('/api/v1/zerotrust/tunnels').catch(() => []),
    ])
    setPolicies(Array.isArray(p) ? p : [])
    setTunnels(Array.isArray(tu) ? tu : [])
  }

  useEffect(() => {
    void load()
  }, [])

  const wsBase = `${window.location.protocol === 'https:' ? 'wss:' : 'ws:'}//${window.location.host}/ws/v1/zerotrust/tunnel`

  return (
    <div className="space-y-4">
      {!isViewer && (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4 space-y-2.5">
            <div className="text-[13px] font-semibold">{t('站点 Forward Auth 零信任策略', 'Site Forward Auth Policy')}</div>
            <Input className="h-8 w-full mono" value={dom} onChange={(e) => setDom(e.target.value)} placeholder="app.example.com" />
            <HeroCheckbox checked={req2FA} onChange={setReq2FA} label={t('强制要求 2FA / TOTP 会话', 'Require 2FA / TOTP session')} />
            <Button
              size="sm"
              variant="primary"
              onPress={async () => {
                if (!dom.trim()) return
                try {
                  await api('/api/v1/zerotrust/policies', {
                    method: 'POST',
                    body: JSON.stringify({ domain: dom.trim(), require_2fa: req2FA }),
                  })
                  setDom('')
                  toast(t('零信任策略已保存', 'Zero-trust policy saved'))
                  void load()
                } catch (e) {
                  toast((e as Error).message, true)
                }
              }}
            >
              {t('添加策略', 'Add Policy')}
            </Button>
          </div>

          <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4 space-y-2.5">
            <div className="text-[13px] font-semibold">{t('免 root 用户态穿透隧道（Pangolin 思路）', 'Rootless User-Space Reverse Tunnel')}</div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('隧道名', 'Name')}</Label>
                <Input className="h-8 w-full" value={tunName} onChange={(e) => setTunName(e.target.value)} placeholder="home-jellyfin" />
              </div>
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('内网目标', 'Origin Target')}</Label>
                <Input className="h-8 w-full mono" value={tunTarget} onChange={(e) => setTunTarget(e.target.value)} placeholder="127.0.0.1:8096" />
              </div>
            </div>
            <Button
              size="sm"
              variant="primary"
              onPress={async () => {
                if (!tunName.trim()) return
                try {
                  const res = await api<{ token: string; local_port: number }>('/api/v1/zerotrust/tunnels', {
                    method: 'POST',
                    body: JSON.stringify({ name: tunName.trim(), target_addr: tunTarget.trim() }),
                  })
                  setLastToken(`panelctl tunnel --server ${wsBase} --token ${res.token} --target ${tunTarget.trim()}`)
                  setTunName('')
                  toast(t('隧道已创建（监听 127.0.0.1:{p}）', 'Tunnel created (127.0.0.1:{p})', { p: res.local_port }))
                  void load()
                } catch (e) {
                  toast((e as Error).message, true)
                }
              }}
            >
              {t('创建隧道', 'Create Tunnel')}
            </Button>
            {lastToken && (
              <div className="space-y-1">
                <pre className="p-2 rounded-lg border border-[var(--border)] bg-[var(--bg)] text-[11px] mono overflow-x-auto">{lastToken}</pre>
                <Button size="sm" variant="outline" onPress={async () => { await copyText(lastToken); toast(t('已复制启动命令', 'Command copied')) }}>
                  {t('复制客户端命令', 'Copy Command')}
                </Button>
              </div>
            )}
          </div>
        </div>
      )}

      <ViewportCard header={<span className="text-[13px] font-semibold">{t('已配置策略与穿透隧道', 'Policies & Active Tunnels')}</span>}>
        <div className="table-wrap">
        <table className="panel-table">
          <thead>
            <tr>
              <th>{t('类型', 'Type')}</th>
              <th>{t('域名 / 名称', 'Domain / Name')}</th>
              <th>{t('详情', 'Details')}</th>
              <th>{t('状态', 'Status')}</th>
              <th className="text-right">{t('操作', 'Actions')}</th>
            </tr>
          </thead>
          <tbody>
            {policies.map((p) => (
              <tr key={p.id}>
                <td className="mono text-[11px]">AUTH</td>
                <td className="mono font-medium">{p.domain}</td>
                <td className="text-[12px]">{p.require_2fa ? '2FA' : t('标准会话', 'Session')}</td>
                <td><StatusDot ok={p.enabled} /> {p.enabled ? t('启用', 'On') : t('停用', 'Off')}</td>
                <td className="text-right">
                  {!isViewer && (
                    <Button size="sm" variant="danger-soft" onPress={async () => { await api(`/api/v1/zerotrust/policies/${p.id}`, { method: 'DELETE', confirm: true }); void load() }}>
                      {t('删除', 'Delete')}
                    </Button>
                  )}
                </td>
              </tr>
            ))}
            {tunnels.map((tu) => (
              <tr key={tu.id}>
                <td className="mono text-[11px]">TUNNEL</td>
                <td className="font-medium">{tu.name}</td>
                <td className="mono text-[12px]">127.0.0.1:{tu.local_port} → {tu.target_addr}</td>
                <td><StatusDot ok={tu.status === 'online'} /> {tu.status}</td>
                <td className="text-right">
                  {!isViewer && (
                    <Button size="sm" variant="danger-soft" onPress={async () => { await api(`/api/v1/zerotrust/tunnels/${tu.id}`, { method: 'DELETE', confirm: true }); void load() }}>
                      {t('删除', 'Delete')}
                    </Button>
                  )}
                </td>
              </tr>
            ))}
            {policies.length === 0 && tunnels.length === 0 && (
              <tr><td colSpan={5} className="text-center text-[var(--text-subtle)] py-6">{t('暂无零信任策略或隧道', 'No policies or tunnels')}</td></tr>
            )}
          </tbody>
        </table>
        </div>
      </ViewportCard>
    </div>
  )
}
