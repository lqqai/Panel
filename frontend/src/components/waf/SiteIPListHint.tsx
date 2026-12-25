import { useEffect, useMemo, useState } from 'react'
import { useI18n } from '../../lib/i18n'
import { fetchWafOverview } from './wafApi'
import { findSelfConflict, parseIPListText } from './wafHelpers'

/** Inline validation feedback under the site IP allow/deny textarea (IPv4/IPv6/CIDR). */
export function SiteIPListHint({ mode, text }: { mode: 'off' | 'allow' | 'deny'; text: string }) {
  const { t } = useI18n()
  const [requesterIP, setRequesterIP] = useState('')

  useEffect(() => {
    if (mode !== 'deny') return
    let alive = true
    fetchWafOverview(true)
      .then((o) => alive && setRequesterIP(o.requester_ip || ''))
      .catch(() => undefined)
    return () => {
      alive = false
    }
  }, [mode])

  const parsed = useMemo(() => parseIPListText(text), [text])
  const conflict = mode === 'deny' ? findSelfConflict(parsed.items, requesterIP) : null

  if (mode === 'off') return null
  return (
    <div className="space-y-1 text-[11px] leading-relaxed">
      <div className="text-[var(--text-muted)]">
        {t('每行一个 IP 或 CIDR，支持 IPv6，例如 203.0.113.0/24、2001:db8::/32', 'One IP or CIDR per line; IPv6 supported, e.g. 203.0.113.0/24, 2001:db8::/32')}
      </div>
      {parsed.invalid.length > 0 && (
        <div className="text-red-500" role="alert">
          {parsed.invalid.slice(0, 5).map((e) => (
            <div key={`${e.line}-${e.value}`}>
              {t('第 {line} 行无效：', 'Line {line} invalid: ', { line: e.line })}
              <span className="mono">{e.value}</span>
            </div>
          ))}
          {parsed.invalid.length > 5 && <div>{t('… 另有 {n} 行无效', '… {n} more invalid', { n: parsed.invalid.length - 5 })}</div>}
        </div>
      )}
      {conflict && (
        <div className="text-red-500" role="alert">
          {t('拒绝名单中的 {entry} 包含你当前的访问 IP {ip}，保存会被拒绝', 'Denylist entry {entry} covers your current IP {ip}; saving will be refused', {
            entry: conflict,
            ip: requesterIP,
          })}
        </div>
      )}
    </div>
  )
}
