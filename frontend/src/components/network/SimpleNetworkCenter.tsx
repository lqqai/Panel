import { useState } from 'react'
import { Button, Card, Chip } from '@heroui/react'
import { ArrowRight, Globe, Network, Shield, Wrench } from 'lucide-react'
import { api, fmtBytes } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { DnsPropagationModal } from '../tools/DnsPropagationModal'
import { PageShell, PageToolbar } from '../UiPrimitives'

export function SimpleNetworkCenter({
  toast,
  isViewer,
  trafficUsedBytes,
  trafficLimitBytes,
  onSwitchGeek,
}: {
  toast: (m: string, err?: boolean) => void
  isViewer: boolean
  trafficUsedBytes?: number
  trafficLimitBytes?: number
  onSwitchGeek: () => void
}) {
  const { t } = useI18n()
  const [dnsOpen, setDnsOpen] = useState(false)
  const [openingPort, setOpeningPort] = useState<string | null>(null)

  const allowPort = async (port: string, note: string) => {
    setOpeningPort(port)
    try {
      await api('/api/v1/firewall/rules', {
        method: 'POST',
        confirm: true,
        body: JSON.stringify({ action: 'ACCEPT', proto: 'TCP', port, source: '', note }),
      })
      toast(t('已放行端口 {p}/TCP', 'Allowed port {p}/TCP', { p: port }))
    } catch (e) {
      toast(e instanceof Error ? e.message : String(e), true)
    } finally {
      setOpeningPort(null)
    }
  }

  const pct = trafficLimitBytes && trafficLimitBytes > 0 ? Math.min(100, ((trafficUsedBytes || 0) / trafficLimitBytes) * 100) : 0

  return (
    <PageShell>
      <PageToolbar>
        <div className="flex items-center gap-2">
          <Network className="w-4 h-4" />
          <span className="text-[15px] font-semibold">{t('网络与常用工具', 'Network Quick Center')}</span>
        </div>
        <Button size="sm" variant="outline" onPress={onSwitchGeek}>
          <span>{t('切换极客视图', 'Geek View')}</span>
          <ArrowRight className="w-3.5 h-3.5" />
        </Button>
      </PageToolbar>

      <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 space-y-3 shadow-xs">
          <div className="flex items-center justify-between">
            <span className="text-[13px] font-semibold">{t('本月流量概况', 'Monthly Traffic')}</span>
            <Chip size="sm" variant="soft">{pct > 0 ? `${pct.toFixed(0)}%` : '∞'}</Chip>
          </div>
          <div className="mono text-[18px] font-semibold">
            {fmtBytes(trafficUsedBytes || 0)}
            <span className="text-[12px] font-normal text-[var(--text-subtle)]">
              {' / '}
              {trafficLimitBytes && trafficLimitBytes > 0 ? fmtBytes(trafficLimitBytes) : t('不限', 'Unlimited')}
            </span>
          </div>
          <div className="h-2 rounded-full bg-[var(--surface-2)] overflow-hidden">
            <div className="h-full bg-[var(--text)] rounded-full" style={{ width: `${pct}%` }} />
          </div>
        </Card>

        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 space-y-3 shadow-xs">
          <div className="flex items-center gap-2 text-[13px] font-semibold">
            <Shield className="w-4 h-4" />
            <span>{t('常用端口一键放行', 'Quick Allow Ports')}</span>
          </div>
          <div className="flex flex-wrap gap-2">
            {[
              { p: '80', label: 'HTTP 80' },
              { p: '443', label: 'HTTPS 443' },
              { p: '22', label: 'SSH 22' },
            ].map((it) => (
              <Button
                key={it.p}
                size="sm"
                variant="outline"
                isDisabled={isViewer || openingPort === it.p}
                onPress={() => void allowPort(it.p, it.label)}
              >
                {openingPort === it.p ? t('放行中...', 'Allowing...') : it.label}
              </Button>
            ))}
          </div>
        </Card>

        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 space-y-3 shadow-xs">
          <div className="flex items-center gap-2 text-[13px] font-semibold">
            <Globe className="w-4 h-4" />
            <span>{t('快速诊断', 'Quick Diagnostics')}</span>
          </div>
          <div className="flex flex-wrap gap-2">
            <Button size="sm" variant="primary" onPress={() => setDnsOpen(true)}>
              <Globe className="w-3.5 h-3.5" />
              <span>{t('DNS 传播检查', 'DNS Propagation')}</span>
            </Button>
            <Button size="sm" variant="outline" onPress={onSwitchGeek}>
              <Wrench className="w-3.5 h-3.5" />
              <span>{t('穿透与测速工具', 'Tunnels & Speedtest')}</span>
            </Button>
          </div>
        </Card>
      </div>

      <DnsPropagationModal open={dnsOpen} onClose={() => setDnsOpen(false)} toast={toast} />
    </PageShell>
  )
}
