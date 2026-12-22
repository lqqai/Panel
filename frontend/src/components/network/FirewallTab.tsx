import { Button, Card } from '@heroui/react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { ViewportCard } from '../UiPrimitives'

export interface FirewallRuleRef {
  id: string
  action: string
  proto: string
  port: string
  source: string
  note: string
}

export interface ListeningPortRef {
  proto: string
  addr: string
  port: string
  proc: string
}

export function FirewallTab({
  isViewer,
  fwPending,
  fwRules,
  ports,
  onDeleteRule,
  onReload,
  confirm,
  toast,
}: {
  isViewer: boolean
  fwPending: boolean
  fwRules: FirewallRuleRef[]
  ports: ListeningPortRef[]
  onDeleteRule: (r: FirewallRuleRef) => void
  onReload: () => void
  confirm: (opts: { title: string; message: string; danger?: boolean; onConfirm: () => void | Promise<void> }) => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()

  return (
    <div className="flex-1 min-h-0 flex flex-col gap-3">
      {!isViewer && fwPending && (
        <Card className="shrink-0 bg-[var(--danger-bg)] border border-[var(--danger-border)] rounded-2xl p-3 flex flex-row flex-wrap items-center justify-between gap-3">
          <span className="text-[12px] font-medium" style={{ color: 'var(--danger-text)' }}>
            {t('[!] 防火墙刚启用，若 15 秒内未确认连通性将自动回滚保护规则防失联！', '[!] Firewall enabled. Confirm connectivity within 15s or rules will auto-rollback.')}
          </span>
          <div className="flex gap-2">
            <Button
              size="sm"
              variant="outline"
              onPress={() => {
                confirm({
                  title: t('回滚防火墙规则', 'Rollback Firewall'),
                  message: t('确认立即恢复启用前的防火墙保护规则？', 'Roll back firewall rules to previous state?'),
                  danger: true,
                  onConfirm: async () => {
                    await api('/api/v1/firewall/rollback', { method: 'POST' })
                    toast(t('已手动回滚旧规则', 'Rolled back firewall rules'))
                    onReload()
                  },
                })
              }}
            >
              {t('立即回滚', 'Rollback Now')}
            </Button>
            <Button
              size="sm"
              variant="primary"
              onPress={async () => {
                await api('/api/v1/firewall/confirm', { method: 'POST' })
                toast(t('已确认防火墙规则生效', 'Firewall confirmed'))
                onReload()
              }}
            >
              {t('确认连接正常', 'Confirm Lock-In')}
            </Button>
          </div>
        </Card>
      )}

      <div className="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-2 gap-3">
        <ViewportCard
          className="min-h-[240px] lg:min-h-0"
          header={<span className="text-[12px] font-semibold">{t('防火墙放行 / 封禁规则', 'Firewall Rules')}</span>}
        >
          <div className="table-wrap">
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('动作', 'Action')}</th>
                  <th>{t('协议', 'Proto')}</th>
                  <th>{t('端口', 'Port')}</th>
                  <th>{t('来源 IP', 'Source IP')}</th>
                  <th>{t('说明', 'Note')}</th>
                  {!isViewer && <th className="text-right">{t('操作')}</th>}
                </tr>
              </thead>
              <tbody>
                {fwRules.length === 0 && (
                  <tr>
                    <td colSpan={isViewer ? 5 : 6} className="text-center text-[var(--text-subtle)] py-10">
                      {t('当前未配置自定义规则', 'No custom rules')}
                    </td>
                  </tr>
                )}
                {fwRules.map((r) => (
                  <tr key={r.id}>
                    <td className="mono font-semibold">{r.action}</td>
                    <td className="mono">{r.proto}</td>
                    <td className="mono">{r.port}</td>
                    <td className="mono text-[var(--text-muted)]">{r.source || '0.0.0.0/0'}</td>
                    <td className="text-[var(--text-muted)]">{r.note || '-'}</td>
                    {!isViewer && (
                      <td className="text-right whitespace-nowrap">
                        <Button size="sm" variant="outline" onPress={() => onDeleteRule(r)}>
                          {t('删除')}
                        </Button>
                      </td>
                    )}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </ViewportCard>

        <ViewportCard
          className="min-h-[240px] lg:min-h-0"
          header={<span className="text-[12px] font-semibold">{t('当前系统监听端口', 'Listening Ports')}</span>}
        >
          <div className="table-wrap">
            <table className="panel-table">
              <thead>
                <tr>
                  <th>{t('协议', 'Proto')}</th>
                  <th>{t('监听地址', 'Address')}</th>
                  <th>{t('端口', 'Port')}</th>
                  <th>{t('关联进程', 'Process')}</th>
                </tr>
              </thead>
              <tbody>
                {ports.slice(0, 40).map((p, idx) => (
                  <tr key={idx}>
                    <td className="mono uppercase">{p.proto}</td>
                    <td className="mono">{p.addr}</td>
                    <td className="mono font-semibold">{p.port}</td>
                    <td className="mono text-[var(--text-muted)] truncate max-w-[160px]">{p.proc || '-'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </ViewportCard>
      </div>
    </div>
  )
}
