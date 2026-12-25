import { useEffect, useMemo, useRef, useState } from 'react'
import { Button, TextArea } from '@heroui/react'
import { fmtTime } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { Modal } from '../UiPrimitives'
import type { ConfirmOptions } from '../UiPrimitives'
import { fetchWafGlobal, saveWafGlobal } from './wafApi'
import { findSelfConflict, parseIPListText } from './wafHelpers'
import type { GlobalLists } from './wafTypes'

function ListEditor({
  label,
  hint,
  text,
  onChange,
  invalidLines,
}: {
  label: string
  hint: string
  text: string
  onChange: (v: string) => void
  invalidLines: { line: number; value: string }[]
}) {
  const { t } = useI18n()
  const count = parseIPListText(text).items.length
  return (
    <div className="space-y-1.5">
      <div className="flex items-baseline justify-between gap-2">
        <span className="text-[12px] font-semibold">{label}</span>
        <span className="mono tabular-nums text-[11px] text-[var(--text-muted)]">{t('{n} 条', '{n} entries', { n: count })}</span>
      </div>
      <TextArea
        aria-label={label}
        aria-invalid={invalidLines.length > 0}
        className={`mono tabular-nums w-full min-h-[120px] text-[12px] ${invalidLines.length > 0 ? 'border-red-500' : ''}`}
        placeholder={'203.0.113.5\n198.51.100.0/24\n2001:db8::/32'}
        spellCheck={false}
        value={text}
        onChange={(e) => onChange(e.target.value)}
      />
      <div className="text-[10.5px] text-[var(--text-subtle)]">{hint}</div>
      {invalidLines.length > 0 && (
        <div className="rounded-lg border border-red-500/30 bg-red-500/10 px-2.5 py-1.5 text-[11px] text-red-600 dark:text-red-400 space-y-0.5" role="alert">
          {invalidLines.slice(0, 6).map((e) => (
            <div key={`${e.line}-${e.value}`}>
              {t('第 {line} 行：', 'Line {line}: ', { line: e.line })}
              <span className="mono">{e.value}</span>
            </div>
          ))}
          {invalidLines.length > 6 && <div>{t('… 另有 {n} 行无效', '… {n} more invalid', { n: invalidLines.length - 6 })}</div>}
        </div>
      )}
    </div>
  )
}

/** Global allow/deny list editor: one IP/CIDR per line, IPv6 supported. */
export function GlobalListsModal({
  initial,
  requesterIP,
  confirm,
  onClose,
  onSaved,
  toast,
}: {
  initial?: GlobalLists
  requesterIP: string
  confirm: (opts: ConfirmOptions) => void
  onClose: () => void
  onSaved: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const [allowText, setAllowText] = useState((initial?.allow || []).join('\n'))
  const [denyText, setDenyText] = useState((initial?.deny || []).join('\n'))
  const [updatedAt, setUpdatedAt] = useState(initial?.updated_at || 0)
  const [loaded, setLoaded] = useState(!!initial)
  const dirty = useRef(false)
  const [saving, setSaving] = useState(false)
  const [serverError, setServerError] = useState('')

  useEffect(() => {
    let alive = true
    fetchWafGlobal()
      .then((g) => {
        if (!alive) return
        // never clobber what the user already started typing
        if (!dirty.current) {
          setAllowText((g.allow || []).join('\n'))
          setDenyText((g.deny || []).join('\n'))
        }
        setUpdatedAt(g.updated_at || 0)
        setLoaded(true)
      })
      .catch(() => alive && setLoaded(true))
    return () => {
      alive = false
    }
  }, [])

  const allow = useMemo(() => parseIPListText(allowText), [allowText])
  const deny = useMemo(() => parseIPListText(denyText), [denyText])
  const selfHit = findSelfConflict(deny.items, requesterIP)
  const blocked = allow.invalid.length > 0 || deny.invalid.length > 0 || !!selfHit

  const doSave = () => {
    confirm({
      title: t('保存全局黑白名单', 'Save Global Lists'),
      message: t(
        '将写入 {a} 条白名单、{d} 条黑名单，并重新渲染所有站点配置后重载 Nginx。确认继续？',
        'Write {a} allow and {d} deny entries, re-render all site configs and reload Nginx. Continue?',
        { a: allow.items.length, d: deny.items.length },
      ),
      danger: true,
      confirmText: t('保存并应用', 'Save & Apply'),
      onConfirm: async () => {
        setSaving(true)
        setServerError('')
        try {
          const res = await saveWafGlobal({ allow: allow.items, deny: deny.items })
          const w = res.apply?.warnings || []
          if (w.length) toast(w.join('; '), true)
          toast(
            res.apply?.skipped
              ? t('全局名单已保存（当前没有需要重载的站点）', 'Global lists saved (no sites to reload)')
              : t('全局名单已保存，已更新 {n} 个站点', 'Global lists saved, {n} sites updated', { n: res.apply?.sites_rerendered ?? 0 }),
          )
          onSaved()
        } catch (e) {
          setServerError(e instanceof Error ? e.message : String(e))
        } finally {
          setSaving(false)
        }
      },
    })
  }

  return (
    <Modal title={t('全局黑白名单', 'Global Allow / Deny Lists')} onClose={onClose} widthClass="max-w-2xl">
      <div className="space-y-4">
        <div className="px-3 py-2.5 rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/60 text-[11.5px] leading-relaxed text-[var(--text-muted)] space-y-0.5">
          <div>· {t('全局名单作用于所有由 Nginx 代理的站点（站点可单独关闭继承）；面板自身端口（Web UI / Agent Hub）不受影响。', 'Global lists apply to all Nginx-proxied sites (a site can opt out); panel ports (Web UI / Agent Hub) are not affected.')}</div>
          <div>
            · {t('不允许屏蔽当前请求者 IP', 'Your current requester IP cannot be denied')}
            {requesterIP && <span className="mono tabular-nums">（{requesterIP}）</span>}
            {t('，后端会拒绝这样的保存。', '; the server rejects such a save.')}
          </div>
          <div>· {t('每行一个 IP 或 CIDR，支持 IPv6。', 'One IP or CIDR per line; IPv6 supported.')}</div>
        </div>
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          <ListEditor
            label={t('白名单（放行）', 'Allow list')}
            hint={t('例如你的办公网络、监控探针', 'e.g. your office network or monitoring probes')}
            text={allowText}
            onChange={(v) => {
              dirty.current = true
              setAllowText(v)
            }}
            invalidLines={allow.invalid}
          />
          <ListEditor
            label={t('黑名单（拒绝）', 'Deny list')}
            hint={t('命中后按站点设置返回 403 / 444', 'Matches get 403 / 444 as configured per site')}
            text={denyText}
            onChange={(v) => {
              dirty.current = true
              setDenyText(v)
            }}
            invalidLines={deny.invalid}
          />
        </div>
        {selfHit && (
          <div className="rounded-lg border border-red-500/30 bg-red-500/10 px-2.5 py-1.5 text-[11.5px] text-red-600 dark:text-red-400" role="alert">
            {t('黑名单条目 {entry} 包含你当前的 IP {ip}，请移除后再保存。', 'Deny entry {entry} covers your current IP {ip}; remove it before saving.', { entry: selfHit, ip: requesterIP })}
          </div>
        )}
        {serverError && (
          <div className="rounded-lg border border-red-500/30 bg-red-500/10 px-2.5 py-1.5 text-[11.5px] text-red-600 dark:text-red-400 break-words" role="alert">
            {serverError}
          </div>
        )}
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="mono tabular-nums text-[11px] text-[var(--text-subtle)]">
            {updatedAt ? t('上次更新 {time}', 'Updated {time}', { time: fmtTime(updatedAt) }) : ''}
          </span>
          <div className="flex gap-2">
            <Button size="sm" variant="outline" onPress={onClose}>
              {t('取消', 'Cancel')}
            </Button>
            <Button size="sm" variant="primary" isDisabled={!loaded || saving || blocked} onPress={doSave}>
              {t('保存并应用', 'Save & Apply')}
            </Button>
          </div>
        </div>
      </div>
    </Modal>
  )
}
