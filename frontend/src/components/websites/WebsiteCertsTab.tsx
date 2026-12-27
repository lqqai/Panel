import { Button, Chip } from '@heroui/react'
import { api, fmtTime } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { ConfirmOptions, HeroSwitch, LoadingCard, ViewportCard } from '../UiPrimitives'

export interface WebsiteCertItem {
  id: string
  primary_domain: string
  source: string
  issuer: string
  challenge_type: string
  not_after: number
  auto_renew?: boolean
  renew_status?: string
  renew_error?: string
  sync_nodes?: string[]
}

export function WebsiteCertsTab<T extends WebsiteCertItem>(p: {
  loaded: boolean
  certs: T[]
  onToggleAutoRenew: (id: string, next: boolean) => void
  onSyncNodes: (cert: T) => void
  onReload: () => void
  confirm: (opts: ConfirmOptions) => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  if (!p.loaded) return <LoadingCard rows={5} />
  return (
    <ViewportCard>
      <div className="table-wrap">
        <table className="panel-table">
          <thead>
            <tr>
              <th>{t('主域名', 'Primary Domain')}</th>
              <th>{t('来源', 'Source')}</th>
              <th>{t('颁发机构', 'Issuer')}</th>
              <th>{t('验证方式', 'Challenge')}</th>
              <th>{t('到期时间', 'Expires')}</th>
              <th>{t('自动续签', 'Auto Renew')}</th>
              <th>{t('多节点分发', 'Sync Nodes')}</th>
              <th>{t('状态')}</th>
              <th className="text-right">{t('操作')}</th>
            </tr>
          </thead>
          <tbody>
            {p.certs.length === 0 && (
              <tr>
                <td colSpan={9} className="text-center text-[var(--text-subtle)] py-12">
                  {t('暂无证书', 'No certificates')}
                </td>
              </tr>
            )}
            {p.certs.map((c) => {
              const hasExpiry = c.not_after > 0
              const msLeft = hasExpiry ? c.not_after * 1000 - Date.now() : 0
              const isExpired = hasExpiry && msLeft <= 0
              const daysLeft = hasExpiry ? Math.ceil(msLeft / 86400000) : 0
              return (
                <tr key={c.id}>
                  <td className="mono font-medium">{c.primary_domain}</td>
                  <td className="mono">{c.source}</td>
                  <td className="mono text-[var(--text-muted)]">{c.issuer}</td>
                  <td className="mono">{c.challenge_type}</td>
                  <td className="whitespace-nowrap">
                    {hasExpiry ? (
                      <div className="flex items-center gap-1.5">
                        <span className="mono text-[12px] text-[var(--text-muted)]">{fmtTime(c.not_after)}</span>
                        <Chip
                          size="sm"
                          variant="soft"
                          color={isExpired ? 'danger' : daysLeft <= 7 ? 'warning' : 'success'}
                          className="text-[11px] h-5 px-1.5"
                        >
                          {isExpired ? t('已过期', 'Expired') : t('剩 {d} 天', '{d}d left', { d: daysLeft })}
                        </Chip>
                      </div>
                    ) : (
                      <span className="text-[var(--text-subtle)]">-</span>
                    )}
                  </td>
                  <td className="whitespace-nowrap">
                    {c.source === 'acme' ? (
                      <div className="inline-flex items-center gap-2">
                        <HeroSwitch
                          checked={Boolean(c.auto_renew)}
                          onChange={async (v) => {
                            await api(`/api/v1/certs/${c.id}/auto-renew`, {
                              method: 'PUT',
                              body: JSON.stringify({ auto_renew: v }),
                            })
                            p.onToggleAutoRenew(c.id, v)
                            p.toast(v ? t('已开启到期前 7 天自动续签', 'Enabled 7-day auto-renew') : t('已关闭自动续签', 'Disabled auto-renew'))
                          }}
                        />
                        <span className="text-[11.5px] text-[var(--text-subtle)]">
                          {c.auto_renew ? t('到期前 7 天', '7d before') : t('已关闭', 'Off')}
                        </span>
                      </div>
                    ) : (
                      <span className="text-[var(--text-subtle)]">-</span>
                    )}
                  </td>
                  <td className="whitespace-nowrap">
                    <Button size="sm" variant="outline" onPress={() => p.onSyncNodes(c)}>
                      {(c.sync_nodes || []).includes('*')
                        ? t('全部节点', 'All Nodes')
                        : (c.sync_nodes || []).length > 0
                          ? t('{n} 台节点', '{n} node(s)', { n: (c.sync_nodes || []).length })
                          : t('配置分发', 'Sync')}
                    </Button>
                  </td>
                  <td className="mono">
                    <div>{c.renew_status || 'active'}</div>
                    {c.renew_error && <div className="text-[11px] text-red-500 max-w-[180px] truncate">{c.renew_error}</div>}
                  </td>
                  <td className="text-right whitespace-nowrap">
                    <div className="inline-flex items-center gap-1">
                      {c.source === 'acme' && (
                        <Button
                          size="sm"
                          variant="outline"
                          onPress={async () => {
                            await api(`/api/v1/certs/${c.id}/renew`, { method: 'POST' })
                            p.toast(t('已提交 {dom} 续签任务', 'Renewal submitted for {dom}', { dom: c.primary_domain }))
                          }}
                        >
                          {t('续签', 'Renew')}
                        </Button>
                      )}
                      <Button
                        size="sm"
                        variant="outline"
                        onPress={() => {
                          p.confirm({
                            title: t('删除 SSL 证书', 'Delete SSL Certificate'),
                            message: t('确认删除证书 ({domains})？已绑定站点可能需要重新配置证书。', 'Delete certificate ({domains})?', { domains: c.primary_domain }),
                            danger: true,
                            onConfirm: async () => {
                              await api(`/api/v1/certs/${c.id}`, { method: 'DELETE', confirm: true })
                              p.toast(t('已删除证书', 'Certificate deleted'))
                              p.onReload()
                            },
                          })
                        }}
                      >
                        {t('删除')}
                      </Button>
                    </div>
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
    </ViewportCard>
  )
}
