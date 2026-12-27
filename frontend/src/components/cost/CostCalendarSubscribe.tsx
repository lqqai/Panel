import { useCallback, useEffect, useState } from 'react'
import { Button, Card } from '@heroui/react'
import { Copy, Trash2 } from 'lucide-react'
import { api, copyText } from '../../lib/api'
import { biLang, useI18n } from '../../lib/i18n'
import { useConfirmDialog } from '../UiPrimitives'
import { CALENDAR_SCOPE, buildSubscribeURL, hasCalendarScope, toWebcal } from './costUtils'

interface ApiKeyRow {
  id: string
  name: string
  token_prefix: string
  scopes_json: string
  expires_at: number
  last_used_at: number
  created_at: number
}

/**
 * 订阅链接：创建一个仅含 calendar:read 范围的只读 API Token，并拼出带 token 的 .ics 地址。
 * Token 明文仅在创建时返回一次；服务器仅保存哈希。
 */
export function CostCalendarSubscribe({ toast, isViewer, alarm }: { toast: (m: string, err?: boolean) => void; isViewer: boolean; alarm: string }) {
  const { t, lang } = useI18n()
  const { confirm, confirmDialog } = useConfirmDialog()
  const [keys, setKeys] = useState<ApiKeyRow[] | null>(null)
  const [token, setToken] = useState('')
  const [busy, setBusy] = useState(false)

  const load = useCallback(async () => {
    try {
      const list = await api<ApiKeyRow[]>('/api/v1/auth/api-keys', { nodeId: 'local', silentError: true })
      setKeys((list || []).filter((k) => hasCalendarScope(k.scopes_json)))
    } catch {
      setKeys(null) // 无权限（非管理员）时隐藏管理列表
    }
  }, [])

  useEffect(() => {
    let alive = true
    ;(async () => {
      try {
        const list = await api<ApiKeyRow[]>('/api/v1/auth/api-keys', { nodeId: 'local', silentError: true })
        if (alive) setKeys((list || []).filter((k) => hasCalendarScope(k.scopes_json)))
      } catch {
        if (alive) setKeys(null)
      }
    })()
    return () => {
      alive = false
    }
  }, [])

  const create = async () => {
    setBusy(true)
    try {
      const res = await api<{ token: string }>('/api/v1/auth/api-keys', {
        method: 'POST',
        nodeId: 'local',
        body: JSON.stringify({ name: `renewal-calendar-${new Date().toISOString().slice(0, 10)}`, scopes: JSON.stringify([CALENDAR_SCOPE]) }),
      })
      setToken(res.token)
      toast(t('订阅链接已生成，请立即复制保存', 'Subscription link created — copy it now'))
      load()
    } catch {
      // handled by global toast
    } finally {
      setBusy(false)
    }
  }

  const url = token ? buildSubscribeURL(window.location.origin, token, alarm, biLang(lang)) : ''

  const copy = async (text: string) => {
    toast((await copyText(text)) ? t('已复制', 'Copied') : t('复制失败，请手动复制', 'Copy failed, please copy manually'), false)
  }

  const revoke = (k: ApiKeyRow) =>
    confirm({
      title: t('撤销订阅链接', 'Revoke subscription link'),
      message: t('撤销后使用该链接的日历将无法再更新。确认撤销 {n}？', 'Calendars using this link will stop updating. Revoke {n}?', { n: k.name }),
      danger: true,
      confirmText: t('撤销', 'Revoke'),
      onConfirm: async () => {
        await api(`/api/v1/auth/api-keys/${encodeURIComponent(k.id)}`, { method: 'DELETE', nodeId: 'local', confirm: true })
        toast(t('已撤销', 'Revoked'))
        load()
      },
    })

  return (
    <Card className="panel-card p-4 space-y-3">
      <div className="font-semibold text-[13px]">{t('订阅链接', 'Calendar subscription')}</div>
      <p className="text-[11px] leading-relaxed text-[var(--text-subtle)]">
        {t(
          '日历应用可订阅该只读链接并自动更新。链接内含专用只读令牌（仅限 calendar:read 范围），持有者能看到节点名称与续费金额，请勿公开分享。',
          'Calendar apps can subscribe to this read-only link and refresh automatically. It embeds a dedicated token (calendar:read scope only); anyone holding it can see node names and renewal amounts, so do not share it publicly.',
        )}
      </p>
      {window.location.protocol !== 'https:' && (
        <p className="text-[11px] text-[var(--danger-text)]">{t('当前为 HTTP 访问，令牌将以明文传输，建议启用 HTTPS。', 'This panel is served over HTTP, so the token travels in clear text. Enable HTTPS.')}</p>
      )}
      {!isViewer && (
        <Button size="sm" variant="primary" isDisabled={busy} onPress={create}>
          {t('生成订阅链接', 'Create link')}
        </Button>
      )}
      {url && (
        <div className="space-y-2">
          <input
            readOnly
            value={url}
            aria-label={t('订阅链接', 'Subscription URL')}
            onFocus={(e) => e.currentTarget.select()}
            className="w-full h-8 rounded-lg border border-[var(--border)] bg-[var(--surface-2)] px-2 mono text-[11px]"
          />
          <div className="flex flex-wrap gap-1.5">
            <Button size="sm" variant="outline" onPress={() => copy(url)}>
              <Copy className="w-3.5 h-3.5 mr-1" />
              {t('复制 https 链接', 'Copy URL')}
            </Button>
            <Button size="sm" variant="outline" onPress={() => copy(toWebcal(url))}>
              {t('复制 webcal 链接', 'Copy webcal URL')}
            </Button>
          </div>
          <p className="text-[11px] text-[var(--text-subtle)]">{t('令牌仅显示这一次，关闭页面后无法再次查看。', 'The token is shown only once and cannot be viewed again.')}</p>
        </div>
      )}
      {keys && keys.length > 0 && (
        <div className="space-y-1 pt-1">
          <div className="text-[11px] text-[var(--text-subtle)]">{t('已创建的订阅令牌', 'Existing subscription tokens')}</div>
          {keys.map((k) => (
            <div key={k.id} className="flex items-center justify-between gap-2 text-[12px] border-t border-[var(--border)] pt-1.5">
              <div className="min-w-0">
                <div className="truncate font-medium">{k.name}</div>
                <div className="mono text-[10.5px] text-[var(--text-subtle)] truncate">
                  {k.token_prefix} · {k.last_used_at ? t('最近使用 {d}', 'last used {d}', { d: new Date(k.last_used_at * 1000).toISOString().slice(0, 10) }) : t('从未使用', 'never used')}
                </div>
              </div>
              {!isViewer && (
                <Button size="sm" variant="outline" isIconOnly aria-label={t('撤销', 'Revoke')} onPress={() => revoke(k)}>
                  <Trash2 className="w-3.5 h-3.5" />
                </Button>
              )}
            </div>
          ))}
        </div>
      )}
      {confirmDialog}
    </Card>
  )
}
