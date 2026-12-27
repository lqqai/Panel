import { Button } from '@heroui/react'
import { api, fmtBytes } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { StatusDot, ViewportCard } from '../UiPrimitives'

export interface ForwardRuleRow {
  id: string
  entry_node_id: string
  listen_port: number
  protocol: string
  target_node_id: string
  target_addr: string
  target_port: number
  auto_firewall: boolean
  enabled: boolean
  runtime_status?: string
  runtime_error?: string
  rx_bytes: number
  tx_bytes: number
  remark: string
}

export function ForwardRulesTab({
  forwards,
  isViewer,
  onEdit,
  onDelete,
  onReload,
  toast,
}: {
  forwards: ForwardRuleRow[]
  isViewer: boolean
  onEdit: (rule: ForwardRuleRow) => void
  onDelete: (rule: ForwardRuleRow) => void
  onReload: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  return (
    <ViewportCard>
      <div className="table-wrap">
        <table className="panel-table">
          <thead>
            <tr>
              <th>{t('入口节点', 'Entry Node')}</th>
              <th>{t('监听端口', 'Listen')}</th>
              <th>{t('协议', 'Proto')}</th>
              <th>{t('目标节点', 'Target Node')}</th>
              <th>{t('目标地址', 'Target Addr')}</th>
              <th>{t('流量 (下载 / 上传)', 'Traffic (RX / TX)')}</th>
              <th>{t('备注')}</th>
              <th>{t('状态')}</th>
              {!isViewer && <th className="text-right">{t('操作')}</th>}
            </tr>
          </thead>
          <tbody>
            {forwards.length === 0 && (
              <tr>
                <td colSpan={isViewer ? 8 : 9} className="text-center text-[var(--text-subtle)] py-12">
                  {t('暂无端口转发规则，支持任意节点转发到任意节点 (自动穿透 wg0)', 'No forwarding rules. Relay traffic across any nodes over wg0.')}
                </td>
              </tr>
            )}
            {forwards.map((f) => (
              <tr key={f.id}>
                <td className="mono font-medium">{f.entry_node_id}</td>
                <td className="mono font-semibold">:{f.listen_port}</td>
                <td className="mono">{f.protocol}</td>
                <td className="mono">{f.target_node_id}</td>
                <td className="mono">{f.target_addr}</td>
                <td className="mono text-[11px] text-[var(--text-muted)]">
                  {fmtBytes(f.rx_bytes)} / {fmtBytes(f.tx_bytes)}
                </td>
                <td className="text-[var(--text-muted)]">{f.remark || '-'}</td>
                <td className="mono">
                  <StatusDot
                    ok={f.enabled && f.runtime_status !== 'error' && f.runtime_status !== 'pending_sync'}
                    warn={f.runtime_status === 'error' || f.runtime_status === 'pending_sync'}
                  />{' '}
                  {!f.enabled
                    ? t('已停用', 'Stopped')
                    : f.runtime_status === 'error'
                      ? t('异常', 'Error')
                      : f.runtime_status === 'pending_sync'
                        ? t('待同步', 'Pending')
                        : t('运行中', 'Active')}
                </td>
                {!isViewer && (
                  <td className="text-right whitespace-nowrap">
                    <div className="inline-flex items-center gap-1">
                      <Button size="sm" variant="outline" onPress={() => onEdit(f)}>
                        {t('编辑', 'Edit')}
                      </Button>
                      <Button
                        size="sm"
                        variant="outline"
                        onPress={async () => {
                          await api(`/api/v1/forwards/${f.id}/toggle`, { method: 'POST' })
                          toast(t('已切换转发状态', 'Forward status toggled'))
                          onReload()
                        }}
                      >
                        {f.enabled ? t('停用') : t('启用')}
                      </Button>
                      <Button size="sm" variant="outline" onPress={() => onDelete(f)}>
                        {t('删除')}
                      </Button>
                    </div>
                  </td>
                )}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </ViewportCard>
  )
}
