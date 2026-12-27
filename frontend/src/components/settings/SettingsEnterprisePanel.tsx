import { useEffect, useState } from 'react'
import { Button, Input, Label, TextArea } from '@heroui/react'
import { api, copyText } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroSelect, StatusDot, ViewportCard } from '../UiPrimitives'

interface SSOProviderItem {
  id: string
  name: string
  protocol: string
  issuer_url: string
  ldap_url: string
  default_role: string
  enabled: boolean
}

interface PlaybookItem {
  id: string
  name: string
  description: string
  scope: string
  last_report: string
}

export function SettingsEnterprisePanel({
  mode,
  toast,
}: {
  mode: 'sso' | 'iac' | 'ai-extra'
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const [ssoList, setSsoList] = useState<SSOProviderItem[]>([])
  const [ssoName, setSsoName] = useState('')
  const [ssoProto, setSsoProto] = useState('oidc')
  const [ssoIssuer, setSsoIssuer] = useState('')
  const [ssoClientId, setSsoClientId] = useState('')
  const [ssoSecret, setSsoSecret] = useState('')
  const [iacText, setIacText] = useState('')
  const [playbooks, setPlaybooks] = useState<PlaybookItem[]>([])

  const load = async () => {
    if (mode === 'sso') {
      const res = await api<SSOProviderItem[]>('/api/v1/settings/sso/providers').catch(() => [])
      setSsoList(res || [])
    } else if (mode === 'ai-extra') {
      const res = await api<PlaybookItem[]>('/api/v1/ai/playbooks').catch(() => [])
      setPlaybooks(res || [])
    }
  }

  useEffect(() => {
    void load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [mode])

  if (mode === 'sso') {
    return (
      <div className="space-y-4">
        <div className="grid grid-cols-1 md:grid-cols-5 gap-2 items-end rounded-xl border border-[var(--border)] bg-[var(--surface)] p-3">
          <div>
            <Label className="text-[11px]">{t('名称', 'Name')}</Label>
            <Input value={ssoName} onChange={(e) => setSsoName(e.target.value)} placeholder="Authentik" />
          </div>
          <div>
            <Label className="text-[11px]">{t('协议', 'Protocol')}</Label>
            <HeroSelect value={ssoProto} onChange={setSsoProto} options={[{ value: 'oidc', label: 'OIDC / OAuth2' }, { value: 'ldap', label: 'LDAPv3' }]} />
          </div>
          <div>
            <Label className="text-[11px]">{ssoProto === 'oidc' ? 'Issuer URL' : 'LDAP URL'}</Label>
            <Input value={ssoIssuer} onChange={(e) => setSsoIssuer(e.target.value)} placeholder={ssoProto === 'oidc' ? 'https://auth.example.com' : 'ldaps://ldap.example.com'} />
          </div>
          <div>
            <Label className="text-[11px]">{ssoProto === 'oidc' ? 'Client ID' : 'Base DN'}</Label>
            <Input value={ssoClientId} onChange={(e) => setSsoClientId(e.target.value)} />
          </div>
          <div>
            <Label className="text-[11px]">{ssoProto === 'oidc' ? 'Client Secret' : 'Bind Pass'}</Label>
            <Input type="password" value={ssoSecret} onChange={(e) => setSsoSecret(e.target.value)} />
          </div>
          <Button
            size="sm"
            onPress={async () => {
              try {
                const payload =
                  ssoProto === 'oidc'
                    ? { name: ssoName, protocol: 'oidc', issuer_url: ssoIssuer, client_id: ssoClientId, client_secret: ssoSecret }
                    : { name: ssoName, protocol: 'ldap', ldap_url: ssoIssuer, ldap_base_dn: ssoClientId, ldap_bind_pass: ssoSecret }
                await api('/api/v1/settings/sso/providers', { method: 'POST', body: JSON.stringify(payload) })
                setSsoName('')
                setSsoSecret('')
                toast(t('SSO 提供商已保存', 'SSO provider saved'))
                void load()
              } catch (e) {
                toast((e as Error).message, true)
              }
            }}
          >
            {t('添加 SSO', 'Add SSO')}
          </Button>
        </div>

        <ViewportCard header={<span className="text-[13px] font-semibold">{t('已配置 SSO 登录源', 'Configured SSO Providers')}</span>}>
          <table className="panel-table">
            <thead>
              <tr>
                <th>{t('名称', 'Name')}</th>
                <th>{t('协议', 'Protocol')}</th>
                <th>{t('地址', 'Endpoint')}</th>
                <th>{t('状态', 'Status')}</th>
                <th className="text-right">{t('操作', 'Actions')}</th>
              </tr>
            </thead>
            <tbody>
              {ssoList.length === 0 ? (
                <tr>
                  <td colSpan={5} className="text-center text-[var(--text-subtle)] py-6">
                    {t('尚未配置 OIDC / LDAP SSO', 'No SSO providers configured')}
                  </td>
                </tr>
              ) : (
                ssoList.map((s) => (
                  <tr key={s.id}>
                    <td className="font-medium">{s.name}</td>
                    <td className="mono">{s.protocol}</td>
                    <td className="mono text-[12px]">{s.issuer_url || s.ldap_url}</td>
                    <td>
                      <StatusDot ok={s.enabled} /> {s.enabled ? t('启用', 'On') : t('停用', 'Off')}
                    </td>
                    <td className="text-right">
                      <Button
                        size="sm"
                        variant="danger-soft"
                        onPress={async () => {
                          await api(`/api/v1/settings/sso/providers/${s.id}`, { method: 'DELETE', headers: { 'X-Confirm-Action': 'true' } })
                          void load()
                        }}
                      >
                        {t('删除', 'Delete')}
                      </Button>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </ViewportCard>
      </div>
    )
  }

  if (mode === 'iac') {
    return (
      <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4 space-y-3">
        <div className="flex items-center justify-between">
          <div>
            <div className="text-[14px] font-semibold">{t('配置即代码（IaC）', 'Configuration as Code (IaC)')}</div>
            <div className="text-[12px] text-[var(--text-subtle)]">
              {t('导出脱敏声明式 JSON 快照（节点资产/域名监控/自动化/AI 剧本），支持 Dry-Run 预检差异后应用。', 'Export secret-free declarative config bundle and preview diffs via dry-run before applying.')}
            </div>
          </div>
          <div className="flex gap-2">
            <Button
              size="sm"
              variant="outline"
              onPress={async () => {
                const res = await api<Record<string, unknown>>('/api/v1/iac/export')
                setIacText(JSON.stringify(res, null, 2))
                toast(t('已导出当前配置', 'Exported current configuration'))
              }}
            >
              {t('导出快照', 'Export')}
            </Button>
            <Button
              size="sm"
              variant="outline"
              onPress={async () => {
                try {
                  const res = await api<{ diffs: unknown[] }>('/api/v1/iac/apply', {
                    method: 'POST',
                    body: JSON.stringify({ dry_run: true, bundle: JSON.parse(iacText) }),
                  })
                  toast(t('预检完成，变更项: {n}', 'Dry-run complete, changes: {n}', { n: (res.diffs || []).length }))
                } catch (e) {
                  toast((e as Error).message, true)
                }
              }}
            >
              {t('预检 Diff', 'Dry-Run')}
            </Button>
            <Button
              size="sm"
              onPress={async () => {
                try {
                  await api('/api/v1/iac/apply', {
                    method: 'POST',
                    headers: { 'X-Confirm-Action': 'true' },
                    body: JSON.stringify({ dry_run: false, bundle: JSON.parse(iacText) }),
                  })
                  toast(t('配置已应用', 'Configuration applied'))
                } catch (e) {
                  toast((e as Error).message, true)
                }
              }}
            >
              {t('正式应用', 'Apply')}
            </Button>
          </div>
        </div>
        <TextArea rows={10} value={iacText} onChange={(e) => setIacText(e.target.value)} className="mono text-[12px]" placeholder='{"version":"1.1", ...}' />
      </div>
    )
  }

  const mcpSnippet = JSON.stringify(
    {
      mcpServers: {
        panel: {
          url: `${window.location.origin}/api/v1/mcp`,
          headers: { Authorization: 'Bearer pnl_live_YOUR_TOKEN' },
        },
      },
    },
    null,
    2,
  )

  return (
    <div className="space-y-4">
      <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4 space-y-2">
        <div className="flex items-center justify-between">
          <div>
            <div className="text-[14px] font-semibold">{t('Panel MCP Server 接入', 'Panel MCP Server')}</div>
            <div className="text-[12px] text-[var(--text-subtle)]">
              {t('使用 API Token 通过 Streamable HTTP JSON-RPC 2.0 让外部 AI 客户端受控运维。', 'Connect external AI clients via Streamable HTTP JSON-RPC 2.0 using an API Token.')}
            </div>
          </div>
          <Button
            size="sm"
            variant="outline"
            onPress={async () => {
              await copyText(mcpSnippet)
              toast(t('已复制 MCP 配置', 'MCP config copied'))
            }}
          >
            {t('复制配置', 'Copy JSON')}
          </Button>
        </div>
        <pre className="rounded-lg border border-[var(--border)] bg-[var(--bg)] p-3 text-[12px] mono overflow-x-auto">{mcpSnippet}</pre>
      </div>

      <ViewportCard header={<span className="text-[13px] font-semibold">{t('多节点 AI 巡检剧本', 'Fleet AI Inspection Playbooks')}</span>}>
        <table className="panel-table">
          <thead>
            <tr>
              <th>{t('名称', 'Name')}</th>
              <th>{t('范围', 'Scope')}</th>
              <th>{t('说明', 'Description')}</th>
              <th className="text-right">{t('操作', 'Actions')}</th>
            </tr>
          </thead>
          <tbody>
            {playbooks.map((pb) => (
              <tr key={pb.id}>
                <td className="font-medium">{pb.name}</td>
                <td className="mono text-[12px]">{pb.scope}</td>
                <td className="text-[12px] text-[var(--text-subtle)]">{pb.description}</td>
                <td className="text-right">
                  <Button
                    size="sm"
                    variant="outline"
                    onPress={async () => {
                      try {
                        await api(`/api/v1/ai/playbooks/${pb.id}/run`, { method: 'POST' })
                        toast(t('巡检剧本已运行，结果已写入告警事件', 'Playbook finished; report saved to alerts'))
                      } catch (e) {
                        toast((e as Error).message, true)
                      }
                    }}
                  >
                    {t('立即执行', 'Run')}
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </ViewportCard>
    </div>
  )
}
