import { useEffect, useState } from 'react'
import { Button, Input, Label } from '@heroui/react'
import { api, copyText } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { StatusDot, ViewportCard } from '../UiPrimitives'

interface LocalEngine {
  engine: string
  endpoint: string
  online: boolean
  models: string[]
}

interface GWKey {
  id: string
  name: string
  key_prefix: string
  daily_req_limit: number
  req_today: number
  total_reqs: number
  total_tokens: number
}

export function AiInfraPanel({ toast }: { toast: (m: string, err?: boolean) => void }) {
  const { t } = useI18n()
  const [engines, setEngines] = useState<LocalEngine[]>([])
  const [keys, setKeys] = useState<GWKey[]>([])
  const [kName, setKName] = useState('')
  const [kLimit, setKLimit] = useState('1000')
  const [newKey, setNewKey] = useState('')

  const load = async () => {
    const [e, k] = await Promise.all([
      api<LocalEngine[]>('/api/v1/ai/infra/status').catch(() => []),
      api<GWKey[]>('/api/v1/ai/gateway/keys').catch(() => []),
    ])
    setEngines(Array.isArray(e) ? e : [])
    setKeys(Array.isArray(k) ? k : [])
  }

  useEffect(() => {
    void load()
  }, [])

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
        {engines.map((e) => (
          <div key={e.engine} className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-3.5 space-y-1.5">
            <div className="flex items-center justify-between text-[13px]">
              <span className="inline-flex items-center gap-2 font-semibold uppercase">
                <StatusDot ok={e.online} />
                {e.engine}
              </span>
              <span className="mono text-[11px] text-[var(--text-subtle)]">{e.endpoint}</span>
            </div>
            <div className="text-[12px] text-[var(--text-muted)]">
              {e.online ? `${t('可用模型:', 'Models:')} ${(e.models || []).join(', ') || '-'}` : t('未检测到本地推理服务', 'Local inference runtime not detected')}
            </div>
          </div>
        ))}
      </div>

      <ViewportCard header={<span className="text-[13px] font-semibold">{t('统一 AI Gateway（OpenAI 兼容虚拟密钥）', 'Unified AI Gateway Keys')}</span>}>
        <div className="p-4 space-y-3">
          <div className="flex flex-wrap gap-2.5 items-end">
            <div className="w-48">
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('密钥名称', 'Key Name')}</Label>
              <Input className="h-8 w-full" value={kName} onChange={(e) => setKName(e.target.value)} placeholder="team-app" />
            </div>
            <div className="w-32">
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('日限额', 'Daily Limit')}</Label>
              <Input className="h-8 w-full mono" type="number" value={kLimit} onChange={(e) => setKLimit(e.target.value)} />
            </div>
            <Button
              size="sm"
              variant="primary"
              onPress={async () => {
                if (!kName.trim()) return
                try {
                  const res = await api<{ key: string }>('/api/v1/ai/gateway/keys', {
                    method: 'POST',
                    body: JSON.stringify({ name: kName.trim(), daily_req_limit: Number(kLimit) || 0 }),
                  })
                  setNewKey(res.key)
                  setKName('')
                  toast(t('网关密钥已签发', 'Gateway key issued'))
                  void load()
                } catch (e) {
                  toast((e as Error).message, true)
                }
              }}
            >
              {t('签发 Key', 'Issue Key')}
            </Button>
          </div>
          {newKey && (
            <div className="flex items-center gap-2 rounded-lg border border-[var(--border)] bg-[var(--bg)] p-2">
              <span className="mono text-[11px] flex-1 truncate">{newKey}</span>
              <Button size="sm" variant="outline" onPress={async () => { await copyText(newKey); toast(t('已复制', 'Copied')) }}>{t('复制', 'Copy')}</Button>
            </div>
          )}
          <div className="table-wrap">
          <table className="panel-table">
            <thead>
              <tr>
                <th>{t('名称', 'Name')}</th>
                <th>{t('前缀', 'Prefix')}</th>
                <th>{t('今日/限额', 'Today / Limit')}</th>
                <th>{t('总请求 / Token', 'Total Reqs / Tokens')}</th>
                <th className="text-right">{t('操作', 'Actions')}</th>
              </tr>
            </thead>
            <tbody>
              {keys.length === 0 ? (
                <tr><td colSpan={5} className="text-center text-[var(--text-subtle)] py-4">{t('暂无网关密钥', 'No gateway keys')}</td></tr>
              ) : keys.map((k) => (
                <tr key={k.id}>
                  <td className="font-medium">{k.name}</td>
                  <td className="mono text-[11px]">{k.key_prefix}</td>
                  <td className="mono text-[12px]">{k.req_today} / {k.daily_req_limit || '∞'}</td>
                  <td className="mono text-[12px]">{k.total_reqs} / {k.total_tokens}</td>
                  <td className="text-right">
                    <Button size="sm" variant="danger-soft" onPress={async () => { await api(`/api/v1/ai/gateway/keys/${k.id}`, { method: 'DELETE', confirm: true }); void load() }}>
                      {t('吊销', 'Revoke')}
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          </div>
          <div className="text-[11px] text-[var(--text-subtle)] mono">
            Endpoint: {window.location.origin}/api/v1/ai/gateway/v1/chat/completions
          </div>
        </div>
      </ViewportCard>
    </div>
  )
}
