import { useState } from 'react'
import { Button, Card, Chip, Input, Label } from '@heroui/react'
import { api, fmtTime } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroCheckbox, HeroSelect, useConfirmDialog } from '../UiPrimitives'

export interface APIKeyItem {
  id: string
  name: string
  token_prefix: string
  scopes_json?: string
  allowed_ips_json?: string
  expires_at?: number
  last_used_at?: number
  created_at: number
}

const SCOPE_OPTIONS = [
  { key: '*', labelZh: '全部权限 (*)', labelEn: 'Full (*)' },
  { key: 'read', labelZh: '只读 (read)', labelEn: 'Read' },
  { key: 'docker', labelZh: '容器 (docker)', labelEn: 'Docker' },
  { key: 'websites', labelZh: '网站 (websites)', labelEn: 'Websites' },
  { key: 'databases', labelZh: '数据库 (databases)', labelEn: 'Databases' },
  { key: 'files', labelZh: '文件 (files)', labelEn: 'Files' },
  { key: 'tools', labelZh: '工具 (tools)', labelEn: 'Tools' },
  { key: 'monitors', labelZh: '监控 (monitors)', labelEn: 'Monitors' },
  { key: 'backups', labelZh: '备份 (backups)', labelEn: 'Backups' },
]

function parseList(raw?: string): string[] {
  if (!raw) return []
  try {
    const arr = JSON.parse(raw)
    return Array.isArray(arr) ? arr.map(String) : []
  } catch {
    return []
  }
}

export function ApiKeysCard({
  apiKeys,
  toast,
  onReload,
}: {
  apiKeys: APIKeyItem[]
  toast: (m: string, err?: boolean) => void
  onReload: () => void
}) {
  const { lang, t } = useI18n()
  const { confirm, confirmDialog } = useConfirmDialog()
  const [name, setName] = useState('github-actions')
  const [scopes, setScopes] = useState<string[]>(['*'])
  const [ipsText, setIpsText] = useState('')
  const [expDays, setExpDays] = useState('0')
  const [newToken, setNewToken] = useState('')
  const [issuing, setIssuing] = useState(false)

  const toggleScope = (k: string, checked: boolean) => {
    if (k === '*') {
      setScopes(checked ? ['*'] : ['read'])
      return
    }
    setScopes((prev) => {
      const base = prev.filter((x) => x !== '*')
      const next = checked ? Array.from(new Set([...base, k])) : base.filter((x) => x !== k)
      return next.length > 0 ? next : ['read']
    })
  }

  const issue = async () => {
    setIssuing(true)
    try {
      const ips = ipsText
        .split(/[\s,;]+/)
        .map((s) => s.trim())
        .filter(Boolean)
      const res = await api<{ token: string }>('/api/v1/auth/api-keys', {
        method: 'POST',
        body: JSON.stringify({
          name: name.trim() || 'ci-token',
          scopes: JSON.stringify(scopes),
          allowed_ips: JSON.stringify(ips),
          expires_in_days: Number(expDays) || 0,
        }),
      })
      setNewToken(res.token)
      toast(t('API Key 已签发（仅展示一次）', 'API Key issued (shown once)'))
      onReload()
    } finally {
      setIssuing(false)
    }
  }

  const nowSec = Math.floor(Date.now() / 1000)

  return (
    <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 space-y-3 shadow-xs">
      <div className="font-semibold text-[13px]">{t('个人 API Key / CI/CD Token', 'Personal API Key / CI/CD Token')}</div>
      <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
        <div>
          <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('备注名称', 'Token Name')}</Label>
          <Input className="mono h-8 w-full" value={name} onChange={(e) => setName(e.target.value)} placeholder="github-actions" />
        </div>
        <div>
          <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('有效期', 'Expiration')}</Label>
          <HeroSelect
            size="sm"
            value={expDays}
            onChange={setExpDays}
            options={[
              { value: '0', label: t('永不过期', 'Never') },
              { value: '7', label: t('7 天', '7 days') },
              { value: '30', label: t('30 天', '30 days') },
              { value: '90', label: t('90 天', '90 days') },
              { value: '365', label: t('365 天', '365 days') },
            ]}
          />
        </div>
      </div>

      <div className="space-y-1.5">
        <Label className="block text-[11px] text-[var(--text-muted)]">{t('权限范围（勾选）', 'Scopes')}</Label>
        <div className="flex flex-wrap gap-x-3 gap-y-1.5">
          {SCOPE_OPTIONS.map((opt) => (
            <HeroCheckbox
              key={opt.key}
              checked={scopes.includes(opt.key)}
              onChange={(checked) => toggleScope(opt.key, checked)}
              label={lang === 'zh' ? opt.labelZh : opt.labelEn}
            />
          ))}
        </div>
      </div>

      <div>
        <Label className="block text-[11px] text-[var(--text-muted)] mb-1">
          {t('允许来源 IP / CIDR（留空不限，逗号或空格分隔）', 'Allowed IPs / CIDRs (optional)')}
        </Label>
        <Input
          className="mono h-8 w-full"
          placeholder="1.2.3.4, 10.0.0.0/8"
          value={ipsText}
          onChange={(e) => setIpsText(e.target.value)}
        />
      </div>

      <div className="flex justify-end">
        <Button size="sm" variant="primary" isDisabled={issuing} onPress={() => void issue()}>
          {t('签发 Token', 'Issue Token')}
        </Button>
      </div>

      {newToken && (
        <div className="panel-surface p-2.5 rounded-xl mono text-[11px] break-all border border-[var(--border-strong)]">
          {t('新 Token（请立即复制保存）:', 'New Token (copy now):')} <strong>{newToken}</strong>
        </div>
      )}

      <div className="space-y-1.5 max-h-48 overflow-y-auto">
        {apiKeys.map((k) => {
          const scList = parseList(k.scopes_json)
          const expired = Boolean(k.expires_at && k.expires_at > 0 && k.expires_at < nowSec)
          return (
            <div key={k.id} className="flex flex-wrap items-center justify-between gap-2 text-[11px] border-b border-[var(--border)] py-1.5 last:border-none">
              <div className="min-w-0 space-y-0.5">
                <div className="flex flex-wrap items-center gap-1.5 mono">
                  <span className="font-medium">{k.name}</span>
                  <span className="text-[var(--text-muted)]">({k.token_prefix})</span>
                  {scList.map((sc) => (
                    <Chip key={sc} size="sm" variant="soft" className="mono text-[10px] h-4 px-1.5">{sc}</Chip>
                  ))}
                  {expired && (
                    <Chip size="sm" variant="soft" color="danger" className="text-[10px] h-4 px-1.5">{t('已过期', 'Expired')}</Chip>
                  )}
                </div>
                <div className="mono text-[10px] text-[var(--text-subtle)]">
                  {t('最近使用', 'Last used')}: {k.last_used_at ? fmtTime(k.last_used_at) : t('未使用', 'Never')}
                  {k.expires_at ? ` · ${t('到期', 'Expires')}: ${fmtTime(k.expires_at)}` : ` · ${t('永不过期', 'No expiry')}`}
                </div>
              </div>
              <Button
                size="sm"
                variant="outline"
                onPress={() => {
                  confirm({
                    title: t('吊销 API Key', 'Revoke API Key'),
                    message: t('确认吊销 API Key「{name}」？使用该密钥的外部调用将立即失效。', 'Revoke API Key "{name}"?', { name: k.name }),
                    danger: true,
                    onConfirm: async () => {
                      await api(`/api/v1/auth/api-keys/${k.id}`, { method: 'DELETE' })
                      onReload()
                    },
                  })
                }}
              >
                {t('吊销', 'Revoke')}
              </Button>
            </div>
          )
        })}
      </div>
      {confirmDialog}
    </Card>
  )
}
