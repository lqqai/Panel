import { useEffect, useState } from 'react'
import { Button, Input, Label } from '@heroui/react'
import { api, fmtTime } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroSelect, StatusDot, ViewportCard } from '../UiPrimitives'

interface AutoRule {
  id: string
  name: string
  node_id: string
  trigger_type: string
  action_type: string
  cooldown_sec: number
  enabled: boolean
  last_triggered_at: number
}

interface DomainItem {
  id: string
  domain: string
  registrar: string
  expires_at: number
  days_left: number
  warn_days: number
  last_checked_at: number
  last_error: string
}

export function AutomationDomainsPanel({
  mode,
  toast,
  isViewer,
}: {
  mode: 'automation' | 'domains'
  toast: (m: string, err?: boolean) => void
  isViewer: boolean
}) {
  const { t } = useI18n()
  const [rules, setRules] = useState<AutoRule[]>([])
  const [presets, setPresets] = useState<Record<string, unknown>[]>([])
  const [rName, setRName] = useState('')
  const [rTrigger, setRTrigger] = useState('traffic_pct')
  const [rAction, setRAction] = useState('pause_forwards')

  const [domains, setDomains] = useState<DomainItem[]>([])
  const [domInput, setDomInput] = useState('')
  const [warnDays, setWarnDays] = useState('30')

  const load = async () => {
    if (mode === 'automation') {
      const [rl, pl] = await Promise.all([
        api<AutoRule[]>('/api/v1/automation/rules').catch(() => []),
        api<Record<string, unknown>[]>('/api/v1/automation/presets').catch(() => []),
      ])
      setRules(rl || [])
      setPresets(pl || [])
    } else {
      const dl = await api<DomainItem[]>('/api/v1/monitors/domains').catch(() => [])
      setDomains(dl || [])
    }
  }

  useEffect(() => {
    void load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [mode])

  if (mode === 'automation') {
    return (
      <div className="space-y-4">
        {!isViewer && presets.length > 0 && (
          <div className="flex flex-wrap gap-2 items-center">
            <span className="text-[12px] text-[var(--text-subtle)]">{t('一键模板:', 'Presets:')}</span>
            {presets.map((p, i) => (
              <Button
                key={i}
                size="sm"
                variant="outline"
                onPress={async () => {
                  try {
                    await api('/api/v1/automation/rules', { method: 'POST', body: JSON.stringify(p) })
                    toast(t('已应用自动化模板', 'Automation preset added'))
                    void load()
                  } catch (e) {
                    toast((e as Error).message, true)
                  }
                }}
              >
                + {String(p.name || 'Preset')}
              </Button>
            ))}
          </div>
        )}

        {!isViewer && (
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-2.5 items-end rounded-xl border border-[var(--border)] bg-[var(--surface)] p-3.5">
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('规则名称', 'Rule Name')}</Label>
              <Input className="h-8 w-full" value={rName} onChange={(e) => setRName(e.target.value)} placeholder={t('月流量 95% 熔断', 'Traffic 95% breaker')} />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('触发事件', 'Trigger')}</Label>
              <HeroSelect
                size="sm"
                value={rTrigger}
                onChange={setRTrigger}
                options={[
                  { value: 'traffic_pct', label: t('月流量达标', 'Traffic %') },
                  { value: 'disk_pct', label: t('磁盘使用率', 'Disk %') },
                  { value: 'cert_renewed', label: t('证书续签成功', 'Cert Renewed') },
                  { value: 'alert_fired', label: t('告警触发', 'Alert Fired') },
                  { value: 'container_exit', label: t('容器异常退出', 'Container Exit') },
                  { value: 'log_match', label: t('日志告警命中', 'Log Match') },
                ]}
              />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('执行动作', 'Action')}</Label>
              <HeroSelect
                size="sm"
                value={rAction}
                onChange={setRAction}
                options={[
                  { value: 'pause_forwards', label: t('暂停端口转发', 'Pause Forwards') },
                  { value: 'stop_containers', label: t('停止容器', 'Stop Containers') },
                  { value: 'restart_containers', label: t('重启容器', 'Restart Containers') },
                  { value: 'disk_clean', label: t('清理日志与悬空镜像', 'Disk Clean') },
                  { value: 'service_reload', label: t('重载服务', 'Reload Service') },
                  { value: 'webhook', label: 'Webhook' },
                ]}
              />
            </div>
            <Button
              size="sm"
              onPress={async () => {
                try {
                  await api('/api/v1/automation/rules', {
                    method: 'POST',
                    body: JSON.stringify({ name: rName, trigger_type: rTrigger, action_type: rAction, trigger_config: { min_pct: 95 } }),
                  })
                  setRName('')
                  toast(t('规则已创建', 'Rule created'))
                  void load()
                } catch (e) {
                  toast((e as Error).message, true)
                }
              }}
            >
              {t('新建规则', 'Create Rule')}
            </Button>
          </div>
        )}

        <ViewportCard header={<span className="text-[13px] font-semibold">{t('事件驱动自动化剧本（Runbooks）', 'Event-Driven Automation Runbooks')}</span>}>
          <div className="table-wrap">
          <table className="panel-table">
            <thead>
              <tr>
                <th>{t('名称', 'Name')}</th>
                <th>{t('触发器', 'Trigger')}</th>
                <th>{t('动作', 'Action')}</th>
                <th>{t('状态', 'Status')}</th>
                <th>{t('最近触发', 'Last Run')}</th>
                <th className="text-right">{t('操作', 'Actions')}</th>
              </tr>
            </thead>
            <tbody>
              {rules.length === 0 ? (
                <tr>
                  <td colSpan={6} className="text-center text-[var(--text-subtle)] py-6">
                    {t('暂无自动化规则，可点击上方一键模板快速创建。', 'No automation rules yet.')}
                  </td>
                </tr>
              ) : (
                rules.map((r) => (
                  <tr key={r.id}>
                    <td className="font-medium">{r.name}</td>
                    <td className="mono text-[12px]">{r.trigger_type}</td>
                    <td className="mono text-[12px]">{r.action_type}</td>
                    <td>
                      <StatusDot ok={r.enabled} /> {r.enabled ? t('启用', 'On') : t('停用', 'Off')}
                    </td>
                    <td className="mono text-[12px]">{r.last_triggered_at ? fmtTime(r.last_triggered_at) : '-'}</td>
                    <td className="text-right space-x-1">
                      {!isViewer && (
                        <>
                          <Button
                            size="sm"
                            variant="outline"
                            onPress={async () => {
                              await api(`/api/v1/automation/rules/${r.id}/toggle`, { method: 'POST' })
                              void load()
                            }}
                          >
                            {r.enabled ? t('停用', 'Disable') : t('启用', 'Enable')}
                          </Button>
                          <Button
                            size="sm"
                            variant="danger-soft"
                            onPress={async () => {
                              await api(`/api/v1/automation/rules/${r.id}`, { method: 'DELETE', headers: { 'X-Confirm-Action': 'true' } })
                              void load()
                            }}
                          >
                            {t('删除', 'Delete')}
                          </Button>
                        </>
                      )}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
          </div>
        </ViewportCard>
      </div>
    )
  }

  return (
    <div className="space-y-4">
      {!isViewer && (
        <div className="flex flex-wrap gap-2.5 items-end rounded-xl border border-[var(--border)] bg-[var(--surface)] p-3.5">
          <div className="flex-1 min-w-[200px]">
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('域名', 'Domain')}</Label>
            <Input className="h-8 w-full mono" value={domInput} onChange={(e) => setDomInput(e.target.value)} placeholder="example.com" />
          </div>
          <div className="w-28">
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('预警天数', 'Warn Days')}</Label>
            <Input className="h-8 w-full mono" type="number" value={warnDays} onChange={(e) => setWarnDays(e.target.value)} />
          </div>
          <Button
            size="sm"
            variant="primary"
            className="h-8"
            onPress={async () => {
              try {
                await api('/api/v1/monitors/domains', {
                  method: 'POST',
                  body: JSON.stringify({ domain: domInput, warn_days: Number(warnDays) || 30 }),
                })
                setDomInput('')
                toast(t('域名监控已添加', 'Domain monitor added'))
                void load()
              } catch (e) {
                toast((e as Error).message, true)
              }
            }}
          >
            {t('添加域名', 'Add Domain')}
          </Button>
        </div>
      )}

      <ViewportCard header={<span className="text-[13px] font-semibold">{t('域名 WHOIS / RDAP 到期监控', 'Domain WHOIS / RDAP Expiry Monitors')}</span>}>
        <div className="table-wrap">
        <table className="panel-table">
          <thead>
            <tr>
              <th>{t('域名', 'Domain')}</th>
              <th>{t('注册商', 'Registrar')}</th>
              <th>{t('到期时间', 'Expires')}</th>
              <th>{t('剩余天数', 'Days Left')}</th>
              <th className="text-right">{t('操作', 'Actions')}</th>
            </tr>
          </thead>
          <tbody>
            {domains.length === 0 ? (
              <tr>
                <td colSpan={5} className="text-center text-[var(--text-subtle)] py-6">
                  {t('暂无域名监控项', 'No domains monitored')}
                </td>
              </tr>
            ) : (
              domains.map((d) => (
                <tr key={d.id}>
                  <td className="mono font-medium">{d.domain}</td>
                  <td className="text-[12px]">{d.registrar || '-'}</td>
                  <td className="mono text-[12px]">{d.expires_at ? fmtTime(d.expires_at) : d.last_error || '-'}</td>
                  <td className="mono text-[12px]">{d.days_left >= 0 ? `${d.days_left}d` : '-'}</td>
                  <td className="text-right space-x-1">
                    {!isViewer && (
                      <>
                        <Button
                          size="sm"
                          variant="outline"
                          onPress={async () => {
                            try {
                              await api(`/api/v1/monitors/domains/${d.id}/check`, { method: 'POST' })
                              toast(t('已刷新 WHOIS 状态', 'WHOIS refreshed'))
                              void load()
                            } catch (e) {
                              toast((e as Error).message, true)
                            }
                          }}
                        >
                          {t('检测', 'Check')}
                        </Button>
                        <Button
                          size="sm"
                          variant="danger-soft"
                          onPress={async () => {
                            await api(`/api/v1/monitors/domains/${d.id}`, { method: 'DELETE' })
                            void load()
                          }}
                        >
                          {t('删除', 'Delete')}
                        </Button>
                      </>
                    )}
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
        </div>
      </ViewportCard>
    </div>
  )
}
