import { useState } from 'react'
import { Button, Input, TextArea } from '@heroui/react'
import { biLang, useI18n } from '../../lib/i18n'
import { HeroSelect, Modal } from '../UiPrimitives'
import type { ConfirmOptions } from '../UiPrimitives'
import { createBan } from './wafApi'
import { BAN_SOURCE_LABELS, MANUAL_BAN_SOURCES, emptyBanForm, validateBanForm } from './wafHelpers'
import type { BanForm, BanFormError } from './wafHelpers'
import type { ManualBanSource } from './wafTypes'

/** Manual ban dialog (manual / sshguard / fail2ban / crowdsec). The actual request goes through the shared confirm dialog. */
export function ManualBanModal({
  initialIP = '',
  jails,
  requesterIP,
  confirm,
  onClose,
  onDone,
}: {
  initialIP?: string
  jails: string[]
  requesterIP: string
  confirm: (opts: ConfirmOptions) => void
  onClose: () => void
  onDone: (ip: string) => void
}) {
  const { lang, t } = useI18n()
  const [form, setForm] = useState<BanForm>(() => ({ ...emptyBanForm(), ip: initialIP, jail: jails[0] || '' }))
  const [submitted, setSubmitted] = useState(false)
  const [busy, setBusy] = useState(false)
  const set = (patch: Partial<BanForm>) => setForm((f) => ({ ...f, ...patch }))

  const { errors, payload } = validateBanForm(form, requesterIP)
  const errText = (e?: BanFormError) => {
    switch (e) {
      case 'ip_required':
        return t('请输入 IP 或 CIDR', 'Enter an IP or CIDR')
      case 'ip_invalid':
        return t('IP / CIDR 格式无效（支持 IPv4、IPv6）', 'Invalid IP / CIDR (IPv4 and IPv6 supported)')
      case 'ip_self':
        return t('不能封禁你当前的访问 IP {ip}', 'Cannot ban your own current IP {ip}', { ip: requesterIP })
      case 'hours_invalid':
        return t('时长需为非负整数（小时）', 'Duration must be a non-negative integer (hours)')
      case 'jail_required':
        return t('fail2ban 需要选择 jail', 'fail2ban requires a jail')
      default:
        return ''
    }
  }
  const show = (k: 'ip' | 'hours' | 'jail') => (submitted || (k === 'ip' && form.ip.trim()) ? errText(errors[k]) : '')

  const submit = () => {
    setSubmitted(true)
    if (!payload) return
    const h = payload.hours
    confirm({
      title: t('确认封禁', 'Confirm Ban'),
      message: t('确认封禁 {ip}（{src}，{dur}）？', 'Ban {ip} ({src}, {dur})?', {
        ip: payload.ip,
        src: BAN_SOURCE_LABELS[payload.source][biLang(lang)],
        dur: h === 0 ? (payload.source === 'crowdsec' ? t('24 小时', '24 hours') : t('永久', 'permanent')) : t('{h} 小时', '{h} hours', { h }),
      }),
      danger: true,
      confirmText: t('封禁', 'Ban'),
      onConfirm: async () => {
        setBusy(true)
        try {
          await createBan(payload)
          onDone(payload.ip)
        } catch {
          // the api layer already surfaced the error toast; keep the dialog open for correction
        } finally {
          setBusy(false)
        }
      },
    })
  }

  const hoursPresets: { h: string; label: string }[] = [
    { h: '1', label: '1h' },
    { h: '24', label: '24h' },
    { h: '168', label: '7d' },
    { h: '720', label: '30d' },
    { h: '0', label: t('永久', 'Permanent') },
  ]

  return (
    <Modal title={t('手动封禁', 'Manual Ban')} onClose={onClose} widthClass="max-w-md">
      <div className="space-y-3.5">
        <label className="block space-y-1">
          <span className="text-[12px] font-medium">{t('封禁来源 / 引擎', 'Ban backend')}</span>
          <HeroSelect
            ariaLabel={t('封禁来源', 'Ban backend')}
            value={form.source}
            onChange={(v) => set({ source: v as ManualBanSource })}
            options={MANUAL_BAN_SOURCES.map((s) => ({
              value: s,
              label: s === 'manual' ? t('手动（面板防火墙名单）', 'Manual (panel firewall list)') : s === 'sshguard' ? t('面板 SSH 防护', 'Panel SSH Guard') : BAN_SOURCE_LABELS[s][biLang(lang)],
            }))}
          />
        </label>
        {form.source === 'fail2ban' && (
          <label className="block space-y-1">
            <span className="text-[12px] font-medium">Jail</span>
            {jails.length > 0 ? (
              <HeroSelect ariaLabel="jail" value={form.jail} onChange={(v) => set({ jail: v })} options={jails.map((j) => ({ value: j, label: j }))} />
            ) : (
              <Input aria-label="jail" className="mono h-9 w-full" placeholder="sshd" value={form.jail} onChange={(e) => set({ jail: e.target.value })} />
            )}
            {show('jail') && <span className="block text-[11px] text-red-500">{show('jail')}</span>}
          </label>
        )}
        <label className="block space-y-1">
          <span className="text-[12px] font-medium">{t('IP / CIDR', 'IP / CIDR')}</span>
          <Input
            aria-label="IP"
            aria-invalid={!!show('ip')}
            autoFocus
            className={`mono tabular-nums h-9 w-full ${show('ip') ? 'border-red-500' : ''}`}
            placeholder="203.0.113.10 / 2001:db8::/32"
            value={form.ip}
            onChange={(e) => set({ ip: e.target.value })}
          />
          {show('ip') && <span className="block text-[11px] text-red-500">{show('ip')}</span>}
        </label>
        <div className="space-y-1">
          <span className="text-[12px] font-medium">{t('封禁时长（小时）', 'Duration (hours)')}</span>
          <div className="flex flex-wrap items-center gap-2">
            <Input
              aria-label={t('封禁时长', 'Duration')}
              inputMode="numeric"
              className={`mono tabular-nums h-9 w-28 ${show('hours') ? 'border-red-500' : ''}`}
              value={form.hours}
              onChange={(e) => set({ hours: e.target.value })}
            />
            {hoursPresets.map((p) => (
              <button
                key={p.h}
                type="button"
                onClick={() => set({ hours: p.h })}
                className={`h-7 px-2.5 rounded-lg border text-[11.5px] cursor-pointer ${
                  form.hours.trim() === p.h ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] border-transparent' : 'border-[var(--border)] text-[var(--text-muted)] hover:bg-[var(--surface-hover)]'
                }`}
              >
                {p.label}
              </button>
            ))}
          </div>
          {show('hours') && <span className="block text-[11px] text-red-500">{show('hours')}</span>}
          <span className="block text-[10.5px] text-[var(--text-subtle)]">
            {form.source === 'crowdsec'
              ? t('CrowdSec：0 表示 24 小时', 'CrowdSec: 0 means 24 hours')
              : t('0 = 永久', '0 = permanent')}
          </span>
        </div>
        <label className="block space-y-1">
          <span className="text-[12px] font-medium">{t('原因（可选）', 'Reason (optional)')}</span>
          <TextArea
            aria-label={t('原因', 'Reason')}
            className="w-full min-h-[56px] text-[12px]"
            maxLength={200}
            value={form.reason}
            onChange={(e) => set({ reason: e.target.value })}
          />
        </label>
        <div className="text-[11px] text-[var(--text-muted)] leading-relaxed">
          {t('封禁仅作用于 Nginx 代理的站点与对应引擎；面板自身端口不受影响，也不能封禁你当前的 IP。', 'Bans apply to Nginx-proxied sites and the selected engine; panel ports are unaffected and your current IP cannot be banned.')}
        </div>
        <div className="flex justify-end gap-2 pt-1">
          <Button size="sm" variant="outline" onPress={onClose}>
            {t('取消', 'Cancel')}
          </Button>
          <Button size="sm" variant="danger" isDisabled={busy} onPress={submit}>
            {t('封禁', 'Ban')}
          </Button>
        </div>
      </div>
    </Modal>
  )
}
