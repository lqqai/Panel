import { useState } from 'react'
import { Button, Chip, Input, Label } from '@heroui/react'
import { Globe, Play } from 'lucide-react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroSelect, Modal, StatusDot } from '../UiPrimitives'

interface DNSPropResult {
  resolver: string
  region: string
  ok: boolean
  answers: string[]
  ttl: number
  latency_ms: number
  error?: string
}

interface DNSPropResp {
  domain: string
  record_type: string
  consistent: boolean
  results: DNSPropResult[]
}

export function DnsPropagationModal({
  open,
  onClose,
  toast,
}: {
  open: boolean
  onClose: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const [domain, setDomain] = useState('')
  const [recordType, setRecordType] = useState('A')
  const [running, setRunning] = useState(false)
  const [result, setResult] = useState<DNSPropResp | null>(null)

  if (!open) return null

  const runCheck = async () => {
    const clean = domain.trim()
    if (!clean) return
    setRunning(true)
    try {
      const res = await api<DNSPropResp>('/api/v1/tools/dns-propagation', {
        method: 'POST',
        body: JSON.stringify({ domain: clean, record_type: recordType }),
      })
      setResult(res)
    } catch (e) {
      toast(e instanceof Error ? e.message : String(e), true)
    } finally {
      setRunning(false)
    }
  }

  return (
    <Modal title={t('全球 DoH DNS 传播检查', 'Global DoH DNS Propagation')} onClose={onClose} widthClass="max-w-2xl">
      <div className="space-y-4">
        <div className="flex flex-wrap items-end gap-2">
          <div className="flex-1 min-w-[200px]">
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('域名', 'Domain')}</Label>
            <Input
              className="h-9 w-full mono"
              placeholder="example.com"
              value={domain}
              onChange={(e) => setDomain(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') void runCheck()
              }}
            />
          </div>
          <div className="w-28">
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('类型', 'Type')}</Label>
            <HeroSelect
              size="md"
              value={recordType}
              onChange={setRecordType}
              options={['A', 'AAAA', 'CNAME', 'MX', 'TXT', 'NS'].map((v) => ({ value: v, label: v }))}
            />
          </div>
          <Button variant="primary" isDisabled={running || !domain.trim()} onPress={() => void runCheck()}>
            <Play className="w-3.5 h-3.5" />
            <span>{running ? t('查询中...', 'Checking...') : t('并发检测', 'Check')}</span>
          </Button>
        </div>

        {result && (
          <div className="space-y-2.5">
            <div className="flex items-center justify-between text-[12px]">
              <span className="inline-flex items-center gap-1.5 font-medium">
                <Globe className="w-3.5 h-3.5" />
                <span className="mono">{result.domain}</span> ({result.record_type})
              </span>
              <Chip size="sm" variant="soft" color={result.consistent ? 'success' : 'warning'}>
                {result.consistent ? t('全球解析一致', 'Consistent') : t('存在解析差异', 'Diverged')}
              </Chip>
            </div>
            <div className="border border-[var(--border)] rounded-xl overflow-hidden divide-y divide-[var(--border)]">
              {result.results.map((r) => (
                <div key={r.resolver} className="px-3.5 py-2.5 flex flex-wrap items-center justify-between gap-2 text-[12px]">
                  <div className="flex items-center gap-2 min-w-[140px]">
                    <StatusDot ok={r.ok} warn={!r.ok} />
                    <span className="font-medium">{r.resolver}</span>
                    <Chip size="sm" variant="soft" className="text-[10px] h-4 px-1.5">{r.region}</Chip>
                  </div>
                  <div className="flex-1 min-w-[160px] mono text-[11.5px] text-[var(--text-muted)] break-all">
                    {r.ok ? (r.answers.length > 0 ? r.answers.join(', ') : t('无记录', 'No answer')) : r.error}
                  </div>
                  <div className="mono text-[11px] text-[var(--text-subtle)] shrink-0">
                    {r.ttl > 0 ? `TTL ${r.ttl}s · ` : ''}{r.latency_ms}ms
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}
      </div>
    </Modal>
  )
}
