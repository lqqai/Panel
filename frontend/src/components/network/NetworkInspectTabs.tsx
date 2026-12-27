import { Suspense, lazy, useState } from 'react'
import { Button, Card, Chip, Input, Label } from '@heroui/react'
import { api, fmtBytes } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import {
  HeroCheckbox,
  HeroProgress,
  HeroSelect,
  HeroSwitch,
  HeroTabs,
  StatusDot,
  ViewportCard,
} from '../UiPrimitives'

const DailyTrafficChart = lazy(() =>
  import('./DailyTrafficChart').then((m) => ({ default: m.DailyTrafficChart })),
)

export interface NetworkOverview {
  interfaces: {
    name: string
    mac: string
    mtu: number
    up: boolean
    addrs: string[]
    bytes_recv: number
    bytes_sent: number
  }[]
  gateway: string
  conn_stats: {
    established: number
    time_wait: number
    close_wait: number
    listen: number
    syn_recv: number
    total_tcp: number
    total_udp: number
  }
}

export interface TrafficSummary {
  config: {
    enabled: boolean
    reset_day: number
    limit_gb: number
    mode: 'both' | 'tx_only' | 'max_dir'
    warn_80: boolean
    action_pause_forwards: boolean
    action_pause_qb: boolean
  }
  cycle_start: string
  cycle_end: string
  rx_bytes: number
  tx_bytes: number
  counted_bytes: number
  limit_bytes: number
  used_pct: number
  quota_exceeded: boolean
  daily: { day_date: string; rx_bytes: number; tx_bytes: number }[]
}

export interface NetworkTablesData {
  connections?: { proto: string; state: string; local_addr: string; remote_addr: string; pid: number; process: string }[]
  routes?: { destination: string; gateway: string; dev: string; protocol: string; scope: string; metric: string | number }[]
  neighbors?: { ip: string; dev: string; mac: string; state: string }[]
}

export function InterfacesTab({ netInfo }: { netInfo: NetworkOverview | null }) {
  const { t } = useI18n()
  return (
    <div className="flex-1 min-h-0 flex flex-col gap-3">
      <div className="shrink-0 grid grid-cols-2 sm:grid-cols-5 gap-2.5">
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-3 shadow-xs">
          <div className="text-[11px] text-[var(--text-muted)]">ESTABLISHED</div>
          <div className="text-[18px] font-semibold mono mt-0.5">{netInfo?.conn_stats?.established ?? 0}</div>
        </Card>
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-3 shadow-xs">
          <div className="text-[11px] text-[var(--text-muted)]">TIME_WAIT</div>
          <div className="text-[18px] font-semibold mono mt-0.5">{netInfo?.conn_stats?.time_wait ?? 0}</div>
        </Card>
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-3 shadow-xs">
          <div className="text-[11px] text-[var(--text-muted)]">LISTEN</div>
          <div className="text-[18px] font-semibold mono mt-0.5">{netInfo?.conn_stats?.listen ?? 0}</div>
        </Card>
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-3 shadow-xs">
          <div className="text-[11px] text-[var(--text-muted)]">TCP Total</div>
          <div className="text-[18px] font-semibold mono mt-0.5">{netInfo?.conn_stats?.total_tcp ?? 0}</div>
        </Card>
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-3 shadow-xs">
          <div className="text-[11px] text-[var(--text-muted)]">UDP Total</div>
          <div className="text-[18px] font-semibold mono mt-0.5">{netInfo?.conn_stats?.total_udp ?? 0}</div>
        </Card>
      </div>
      {netInfo?.gateway && (
        <Card className="shrink-0 bg-[var(--bg-elevated)] border border-[var(--border)] rounded-xl px-3.5 py-2 mono text-[11px] text-[var(--text-muted)]">
          Default Route: {netInfo.gateway}
        </Card>
      )}
      <ViewportCard header={<span className="font-semibold text-[12px]">{t('宿主机网络接口 (IPv4 / IPv6 / MAC / 累计流量)', 'Host Network Interfaces')}</span>}>
        <div className="table-wrap">
          <table className="panel-table">
            <thead>
              <tr>
                <th>{t('接口名', 'Interface')}</th>
                <th>{t('状态')}</th>
                <th>{t('IP 地址', 'IP Address')}</th>
                <th>MAC / MTU</th>
                <th>{t('累计收 / 发', 'RX / TX')}</th>
              </tr>
            </thead>
            <tbody>
              {(netInfo?.interfaces || []).map((inf) => (
                <tr key={inf.name}>
                  <td className="mono font-medium">{inf.name}</td>
                  <td className="mono"><StatusDot ok={inf.up} /> {inf.up ? 'UP' : 'DOWN'}</td>
                  <td className="mono text-[11px]">{(inf.addrs || []).join(', ') || '-'}</td>
                  <td className="mono text-[11px] text-[var(--text-muted)]">{inf.mac || '-'} / {inf.mtu}</td>
                  <td className="mono text-[11px]">{fmtBytes(inf.bytes_recv)} / {fmtBytes(inf.bytes_sent)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </ViewportCard>
    </div>
  )
}

export function RoutesTab({
  routesSubTab,
  setRoutesSubTab,
  connProto,
  setConnProto,
  connState,
  setConnState,
  connQ,
  setConnQ,
  netTables,
  loadNetTables,
}: {
  routesSubTab: 'conns' | 'routes' | 'neighbors'
  setRoutesSubTab: (v: 'conns' | 'routes' | 'neighbors') => void
  connProto: string
  setConnProto: (v: string) => void
  connState: string
  setConnState: (v: string) => void
  connQ: string
  setConnQ: (v: string) => void
  netTables: NetworkTablesData | null
  loadNetTables: (proto?: string, state?: string, q?: string) => void
}) {
  const { t } = useI18n()
  return (
    <div className="flex-1 min-h-0 flex flex-col gap-3">
      <div className="shrink-0 flex flex-wrap items-center justify-between gap-2">
        <HeroTabs
          variant="secondary"
          value={routesSubTab}
          onChange={(k) => setRoutesSubTab(k as typeof routesSubTab)}
          items={[
            { key: 'conns', label: `${t('活跃连接', 'Connections')} (${netTables?.connections?.length || 0})` },
            { key: 'routes', label: `${t('路由表', 'Routing Table')} (${netTables?.routes?.length || 0})` },
            { key: 'neighbors', label: `${t('ARP 邻居表', 'ARP Neighbors')} (${netTables?.neighbors?.length || 0})` },
          ]}
        />
        {routesSubTab === 'conns' && (
          <div className="flex flex-wrap items-center gap-2">
            <div className="w-28">
              <HeroSelect
                size="sm"
                value={connProto}
                onChange={(v) => {
                  setConnProto(v)
                  loadNetTables(v, connState, connQ)
                }}
                options={[
                  { value: 'all', label: 'TCP + UDP' },
                  { value: 'tcp', label: 'TCP' },
                  { value: 'udp', label: 'UDP' },
                ]}
              />
            </div>
            <div className="w-36">
              <HeroSelect
                size="sm"
                value={connState}
                onChange={(v) => {
                  setConnState(v)
                  loadNetTables(connProto, v, connQ)
                }}
                options={[
                  { value: 'ALL', label: t('全部状态', 'All States') },
                  { value: 'ESTABLISHED', label: 'ESTABLISHED' },
                  { value: 'LISTEN', label: 'LISTEN' },
                  { value: 'TIME_WAIT', label: 'TIME_WAIT' },
                ]}
              />
            </div>
            <Input
              className="mono h-8 w-44"
              placeholder={t('过滤 IP/端口/进程...', 'Filter IP/port/proc...')}
              value={connQ}
              onChange={(e) => setConnQ(e.target.value)}
              onKeyDown={(e) => e.key === 'Enter' && loadNetTables()}
            />
            <Button size="sm" variant="primary" onPress={() => loadNetTables()}>
              {t('筛选', 'Filter')}
            </Button>
          </div>
        )}
      </div>

      <ViewportCard>
        {routesSubTab === 'conns' && (
          <div className="table-wrap">
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('协议', 'Proto')}</th>
                  <th>{t('状态', 'State')}</th>
                  <th>{t('本地地址', 'Local')}</th>
                  <th>{t('对端地址', 'Remote')}</th>
                  <th>PID</th>
                  <th>{t('进程', 'Process')}</th>
                </tr>
              </thead>
              <tbody>
                {(netTables?.connections || []).map((c, idx) => (
                  <tr key={idx}>
                    <td className="mono uppercase">{c.proto}</td>
                    <td className="mono">{c.state}</td>
                    <td className="mono">{c.local_addr}</td>
                    <td className="mono text-[var(--text-muted)]">{c.remote_addr}</td>
                    <td className="mono text-[11px]">{c.pid || '-'}</td>
                    <td className="mono font-medium">{c.process || '-'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {routesSubTab === 'routes' && (
          <div className="table-wrap">
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('目标网段', 'Destination')}</th>
                  <th>{t('网关', 'Gateway')}</th>
                  <th>{t('接口', 'Dev')}</th>
                  <th>{t('协议', 'Proto')}</th>
                  <th>{t('作用域', 'Scope')}</th>
                  <th>Metric</th>
                </tr>
              </thead>
              <tbody>
                {(netTables?.routes || []).map((r, idx) => (
                  <tr key={idx}>
                    <td className="mono font-medium">{r.destination}</td>
                    <td className="mono">{r.gateway}</td>
                    <td className="mono">{r.dev}</td>
                    <td className="mono text-[var(--text-muted)]">{r.protocol}</td>
                    <td className="mono text-[var(--text-muted)]">{r.scope}</td>
                    <td className="mono">{r.metric}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {routesSubTab === 'neighbors' && (
          <div className="table-wrap">
            <table className="panel-table">
              <thead>
                <tr>
                  <th>IP</th>
                  <th>{t('接口', 'Dev')}</th>
                  <th>MAC</th>
                  <th>{t('状态', 'State')}</th>
                </tr>
              </thead>
              <tbody>
                {(netTables?.neighbors || []).map((n, idx) => (
                  <tr key={idx}>
                    <td className="mono font-medium">{n.ip}</td>
                    <td className="mono">{n.dev}</td>
                    <td className="mono text-[var(--text-muted)]">{n.mac}</td>
                    <td className="mono">{n.state}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </ViewportCard>
    </div>
  )
}

export function TrafficTab({
  traffic,
  setTraffic,
  isViewer,
  toast,
  onReload,
}: {
  traffic: TrafficSummary
  setTraffic: (v: TrafficSummary) => void
  isViewer: boolean
  toast: (m: string, err?: boolean) => void
  onReload: () => void
}) {
  const { t } = useI18n()
  const [dailyView, setDailyView] = useState<'bar' | 'line' | 'table'>('bar')
  return (
    <div className="flex-1 min-h-0 flex flex-col gap-3">
      <div className="shrink-0 grid grid-cols-1 lg:grid-cols-3 gap-3">
        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 space-y-2.5 shadow-xs">
          <div className="flex items-center justify-between text-[12px] font-semibold">
            <span>{t('本计费周期累计流量', 'Current Cycle Usage')}</span>
            <span className="mono text-[11px] text-[var(--text-subtle)]">{traffic.cycle_start} ~ {traffic.cycle_end}</span>
          </div>
          <div className="grid grid-cols-2 gap-2 mono text-[12px] panel-surface p-2.5">
            <div>{t('下载', 'RX')}: <strong>{fmtBytes(traffic.rx_bytes)}</strong></div>
            <div>{t('上传', 'TX')}: <strong>{fmtBytes(traffic.tx_bytes)}</strong></div>
          </div>
          <div>
            <div className="flex justify-between mono text-[11px] mb-1">
              <span>{t('计费口径折算', 'Counted')}: {fmtBytes(traffic.counted_bytes)}</span>
              <span>
                {traffic.limit_bytes > 0
                  ? `${traffic.used_pct.toFixed(1)}% / ${traffic.config.limit_gb} GiB`
                  : `∞ (${t('不限流量', 'Unlimited')})`}
              </span>
            </div>
            {traffic.limit_bytes > 0 && (
              <HeroProgress value={Math.min(100, traffic.used_pct)} ariaLabel="Monthly Quota" />
            )}
          </div>
        </Card>

        <Card className="lg:col-span-2 bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 space-y-3 shadow-xs">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="font-semibold text-[12px]">{t('月流量配额与超额自动保护策略', 'Monthly Quota & Auto-Protection')}</span>
            {isViewer ? (
              <Chip size="sm" variant="soft" className="mono">
                {traffic.config.enabled ? t('配额保护已启用', 'Quota Guard On') : t('未启用', 'Disabled')}
              </Chip>
            ) : (
              <HeroSwitch
                checked={traffic.config.enabled}
                onChange={(c) => setTraffic({ ...traffic, config: { ...traffic.config, enabled: c } })}
                label={t('启用配额告警与保护', 'Enable Quota Guard')}
              />
            )}
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('每月重置日 (1-28)', 'Reset Day')}</Label>
              <Input
                type="number"
                min={1}
                max={28}
                disabled={isViewer}
                className="mono h-8 w-full"
                value={String(traffic.config.reset_day)}
                onChange={(e) => setTraffic({ ...traffic, config: { ...traffic.config, reset_day: Number(e.target.value) || 1 } })}
              />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('月流量上限 (GiB)', 'Monthly Limit (GiB)')}</Label>
              <Input
                type="number"
                disabled={isViewer}
                className="mono h-8 w-full"
                value={traffic.config.limit_gb > 0 ? String(traffic.config.limit_gb) : ''}
                placeholder={t('0 或留空为 ∞', '0 = ∞')}
                onChange={(e) => setTraffic({ ...traffic, config: { ...traffic.config, limit_gb: Math.max(0, Number(e.target.value) || 0) } })}
              />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('计费方向', 'Billing Mode')}</Label>
              {isViewer ? (
                <div className="panel-surface px-2.5 py-1.5 mono text-[12px]">{traffic.config.mode}</div>
              ) : (
                <HeroSelect
                  size="sm"
                  value={traffic.config.mode}
                  onChange={(v) => setTraffic({ ...traffic, config: { ...traffic.config, mode: v as 'both' | 'tx_only' | 'max_dir' } })}
                  options={[
                    { value: 'both', label: t('双向合计', 'Both (RX+TX)') },
                    { value: 'tx_only', label: t('仅出站', 'Outbound (TX Only)') },
                    { value: 'max_dir', label: t('单向取大', 'Max Direction') },
                  ]}
                />
              )}
            </div>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
            <div className="flex flex-wrap items-center gap-4">
              <HeroCheckbox
                checked={traffic.config.warn_80}
                onChange={(c) => {
                  if (!isViewer) setTraffic({ ...traffic, config: { ...traffic.config, warn_80: c } })
                }}
                label={t('80% 预警推送', 'Warn at 80%')}
              />
              <HeroCheckbox
                checked={traffic.config.action_pause_forwards}
                onChange={(c) => {
                  if (!isViewer) setTraffic({ ...traffic, config: { ...traffic.config, action_pause_forwards: c } })
                }}
                label={t('95% 自动暂停本机端口转发', 'Pause Forwards at 95%')}
              />
              <HeroCheckbox
                checked={traffic.config.action_pause_qb}
                onChange={(c) => {
                  if (!isViewer) setTraffic({ ...traffic, config: { ...traffic.config, action_pause_qb: c } })
                }}
                label={t('95% 自动停止 qBittorrent', 'Stop qBittorrent at 95%')}
              />
            </div>
            {!isViewer && (
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  await api('/api/v1/network/traffic/config', { method: 'PUT', body: JSON.stringify(traffic.config) })
                  toast(t('流量配额策略已保存', 'Traffic quota policy saved'))
                  onReload()
                }}
              >
                {t('保存配额策略', 'Save Policy')}
              </Button>
            )}
          </div>
        </Card>
      </div>

      <ViewportCard
        header={
          <>
            <span className="font-semibold text-[12.5px]">{t('近 30 天每日流量趋势', 'Daily Traffic History (Last 30d)')}</span>
            <HeroTabs
              variant="secondary"
              value={dailyView}
              onChange={(k) => setDailyView(k as typeof dailyView)}
              items={[
                { key: 'bar', label: t('柱状图', 'Bar') },
                { key: 'line', label: t('折线图', 'Line') },
                { key: 'table', label: t('明细表', 'Table') },
              ]}
            />
          </>
        }
      >
        {(traffic.daily || []).length === 0 ? (
          <div className="text-center text-[var(--text-subtle)] py-14 text-[12.5px]">
            {t('正在累计今日流量数据...', 'Accumulating today traffic...')}
          </div>
        ) : dailyView === 'table' ? (
          <div className="table-wrap">
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('日期', 'Date')}</th>
                  <th>{t('下载', 'Inbound (RX)')}</th>
                  <th>{t('上传', 'Outbound (TX)')}</th>
                  <th>{t('合计', 'Total')}</th>
                </tr>
              </thead>
              <tbody>
                {(traffic.daily || []).map((d) => (
                  <tr key={d.day_date}>
                    <td className="mono font-medium">{d.day_date}</td>
                    <td className="mono">{fmtBytes(d.rx_bytes)}</td>
                    <td className="mono">{fmtBytes(d.tx_bytes)}</td>
                    <td className="mono font-semibold">{fmtBytes(d.rx_bytes + d.tx_bytes)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <div className="p-4">
            <Suspense fallback={<div className="h-[290px] flex items-center justify-center text-[12px] text-[var(--text-subtle)]">{t('图表加载中...', 'Loading chart...')}</div>}>
              <DailyTrafficChart daily={traffic.daily || []} chartType={dailyView} />
            </Suspense>
          </div>
        )}
      </ViewportCard>
    </div>
  )
}
