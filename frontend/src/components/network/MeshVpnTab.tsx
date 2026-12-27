import { useEffect, useState } from 'react'
import { Button, Input, Label } from '@heroui/react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { StatusDot, ViewportCard } from '../UiPrimitives'

interface MeshPeer {
  id: string
  hostname: string
  ips: string[]
  os?: string
  online: boolean
  relay?: string
}

interface MeshEngine {
  engine: string
  installed: boolean
  running: boolean
  self_ips: string[]
  hostname: string
  backend_state: string
  peers: MeshPeer[]
  error?: string
}

export function MeshVpnTab({ toast, isViewer }: { toast: (m: string, err?: boolean) => void; isViewer: boolean }) {
  const { t } = useI18n()
  const [engines, setEngines] = useState<MeshEngine[]>([])
  const [loginServer, setLoginServer] = useState('')
  const [authKey, setAuthKey] = useState('')
  const [etNet, setEtNet] = useState('')
  const [etSecret, setEtSecret] = useState('')

  const load = async () => {
    const res = await api<MeshEngine[]>('/api/v1/network/mesh/status').catch(() => [])
    setEngines(res || [])
  }

  useEffect(() => {
    void load()
  }, [])

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        {engines.map((e) => (
          <ViewportCard key={e.engine} header={<span className="text-[13px] font-semibold">{e.engine === 'tailscale' ? 'Tailscale / Headscale' : 'EasyTier'}</span>}>
            <div className="p-4 space-y-3">
              <div className="flex items-center justify-between text-[13px]">
                <span className="inline-flex items-center gap-2 font-medium">
                  <StatusDot ok={e.running} warn={e.installed && !e.running} />
                  {e.installed ? (e.running ? t('运行中', 'Running') : t('已安装未连接', 'Stopped')) : t('未安装', 'Not Installed')}
                </span>
                <span className="mono text-[12px] text-[var(--text-subtle)]">{(e.self_ips || []).join(', ') || '-'}</span>
              </div>

              {!isViewer && e.installed && e.engine === 'tailscale' && (
                <div className="space-y-2">
                  <div>
                    <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('控制端 URL（Headscale 可选）', 'Login Server (optional)')}</Label>
                    <Input className="h-8 w-full mono" value={loginServer} onChange={(ev) => setLoginServer(ev.target.value)} placeholder="https://headscale.example.com" />
                  </div>
                  <div>
                    <Label className="block text-[11px] text-[var(--text-muted)] mb-1">Auth Key</Label>
                    <Input className="h-8 w-full mono" type="password" value={authKey} onChange={(ev) => setAuthKey(ev.target.value)} placeholder="tskey-auth-..." />
                  </div>
                  <div className="flex gap-2">
                    <Button
                      size="sm"
                      onPress={async () => {
                        try {
                          await api('/api/v1/network/mesh/tailscale/up', {
                            method: 'POST',
                            headers: { 'X-Confirm-Action': 'true' },
                            body: JSON.stringify({ login_server: loginServer, auth_key: authKey }),
                          })
                          toast(t('Tailscale 已连接', 'Tailscale connected'))
                          void load()
                        } catch (err) {
                          toast((err as Error).message, true)
                        }
                      }}
                    >
                      {t('连接', 'Connect')}
                    </Button>
                    <Button
                      size="sm"
                      variant="outline"
                      onPress={async () => {
                        await api('/api/v1/network/mesh/tailscale/down', { method: 'POST', headers: { 'X-Confirm-Action': 'true' } })
                        void load()
                      }}
                    >
                      {t('断开', 'Disconnect')}
                    </Button>
                  </div>
                </div>
              )}

              {!isViewer && e.installed && e.engine === 'easytier' && (
                <div className="space-y-2">
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                    <Input className="h-8 w-full" value={etNet} onChange={(ev) => setEtNet(ev.target.value)} placeholder={t('网络名', 'Network Name')} />
                    <Input className="h-8 w-full mono" type="password" value={etSecret} onChange={(ev) => setEtSecret(ev.target.value)} placeholder={t('密钥', 'Secret')} />
                  </div>
                  <div className="flex gap-2">
                    <Button
                      size="sm"
                      onPress={async () => {
                        try {
                          await api('/api/v1/network/mesh/easytier/up', {
                            method: 'POST',
                            headers: { 'X-Confirm-Action': 'true' },
                            body: JSON.stringify({ network_name: etNet, network_secret: etSecret }),
                          })
                          toast(t('EasyTier 已启动', 'EasyTier started'))
                          void load()
                        } catch (err) {
                          toast((err as Error).message, true)
                        }
                      }}
                    >
                      {t('启动', 'Start')}
                    </Button>
                    <Button
                      size="sm"
                      variant="outline"
                      onPress={async () => {
                        await api('/api/v1/network/mesh/easytier/down', { method: 'POST', headers: { 'X-Confirm-Action': 'true' } })
                        void load()
                      }}
                    >
                      {t('停止', 'Stop')}
                    </Button>
                  </div>
                </div>
              )}

              {e.peers && e.peers.length > 0 && (
                <div className="border-t border-[var(--border)] pt-2 space-y-1">
                  {e.peers.map((p) => (
                    <div key={p.id || p.hostname} className="flex items-center justify-between text-[12px]">
                      <span>
                        <StatusDot ok={p.online} /> {p.hostname}
                      </span>
                      <span className="mono text-[var(--text-subtle)]">{(p.ips || []).join(', ')}</span>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </ViewportCard>
        ))}
      </div>
    </div>
  )
}
