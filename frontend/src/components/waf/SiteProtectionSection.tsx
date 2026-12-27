import { useCallback, useEffect, useMemo, useState } from 'react'
import { Button, Input } from '@heroui/react'
import { Check, RefreshCw, X } from 'lucide-react'
import { biLang, useI18n } from '../../lib/i18n'
import { CountryFlag } from '../CountryFlag'
import { HeroCheckbox, HeroSelect, HeroSwitch } from '../UiPrimitives'
import { fetchGeoStatus, fetchWafOverview, refreshGeo } from './wafApi'
import {
  WAF_LIMITS,
  countryName,
  findSelfConflict,
  geoCacheState,
  normalizeWafConfig,
  parseIPListText,
  parseIntInRange,
  searchCountries,
  toggleCountry,
} from './wafHelpers'
import type { GeoStatus, WAFSiteConfig } from './wafTypes'

function NumField({
  label,
  value,
  min,
  max,
  onCommit,
  hint,
}: {
  label: string
  value: number
  min: number
  max: number
  onCommit: (n: number) => void
  hint?: string
}) {
  const [text, setText] = useState(String(value))
  useEffect(() => setText(String(value)), [value])
  const invalid = parseIntInRange(text, min, max) === null
  return (
    <label className="block min-w-0 space-y-1">
      <span className="text-[11px] text-[var(--text-muted)]">{label}</span>
      <Input
        aria-label={label}
        aria-invalid={invalid}
        inputMode="numeric"
        className={`mono tabular-nums h-8 w-full ${invalid ? 'border-red-500' : ''}`}
        value={text}
        onChange={(e) => {
          const s = e.target.value
          setText(s)
          const n = parseIntInRange(s, min, max)
          if (n !== null) onCommit(n)
        }}
        onBlur={() => setText(String(value))}
      />
      {hint && <span className="block text-[10.5px] text-[var(--text-subtle)]">{hint}</span>}
    </label>
  )
}

/**
 * "Protection" section of the site security modal: rate limiting, country/region filtering and
 * global allow/deny list inheritance. Fully controlled via `value`/`onChange`.
 */
export function SiteProtectionSection({
  value,
  onChange,
  ipMode,
  ipText,
}: {
  value?: WAFSiteConfig
  onChange: (v: WAFSiteConfig) => void
  ipMode: 'off' | 'allow' | 'deny'
  ipText: string
}) {
  const { lang, t } = useI18n()
  const cfg = useMemo(() => normalizeWafConfig(value), [value])
  const [geo, setGeo] = useState<GeoStatus | null>(null)
  const [geoErr, setGeoErr] = useState(false)
  const [requesterIP, setRequesterIP] = useState('')
  const [refreshing, setRefreshing] = useState(false)
  const [refreshMsg, setRefreshMsg] = useState('')
  const [q, setQ] = useState('')

  const loadGeo = useCallback(async () => {
    try {
      setGeo(await fetchGeoStatus(true))
      setGeoErr(false)
    } catch {
      setGeoErr(true)
    }
  }, [])

  useEffect(() => {
    let alive = true
    fetchGeoStatus(true)
      .then((g) => alive && (setGeo(g), setGeoErr(false)))
      .catch(() => alive && setGeoErr(true))
    fetchWafOverview(true)
      .then((o) => alive && setRequesterIP(o.requester_ip || ''))
      .catch(() => undefined)
    return () => {
      alive = false
    }
  }, [])

  const patch = (next: Partial<WAFSiteConfig>) => onChange({ ...cfg, ...next })
  const patchRate = (next: Partial<WAFSiteConfig['rate_limit']>) => patch({ rate_limit: { ...cfg.rate_limit, ...next } })
  const patchGeo = (next: Partial<WAFSiteConfig['geo']>) => patch({ geo: { ...cfg.geo, ...next } })

  const rl = cfg.rate_limit
  const geoOn = cfg.geo.mode !== 'off'
  const countries = useMemo(() => searchCountries(q), [q])
  const needRefresh = geoOn ? cfg.geo.countries.filter((c) => geoCacheState(c, geo) !== 'ok') : []
  const denyConflict =
    ipMode === 'deny' && requesterIP ? findSelfConflict(parseIPListText(ipText).items, requesterIP) : null

  const doRefresh = async () => {
    setRefreshing(true)
    setRefreshMsg('')
    try {
      const res = await refreshGeo(needRefresh)
      if (res.failed?.length) {
        setRefreshMsg(res.failed.map((f) => `${f.country}: ${f.error}`).join('; '))
      }
      await loadGeo()
    } catch (e) {
      setRefreshMsg(e instanceof Error ? e.message : String(e))
    } finally {
      setRefreshing(false)
    }
  }

  const stateLabel = (code: string) => {
    const s = geoCacheState(code, geo)
    if (!geo) return ''
    if (s === 'ok') return t('已缓存', 'Cached')
    if (s === 'stale') return t('已过期', 'Stale')
    return t('无数据', 'No data')
  }

  return (
    <div className="space-y-3">
      <div className="px-3 py-2.5 rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/60 text-[11.5px] leading-relaxed text-[var(--text-muted)] space-y-0.5">
        <div className="font-semibold text-[12px] text-[var(--text)]">{t('防护（限速 · 国家/地区 · 全局名单）', 'Protection (rate limit · geo · global lists)')}</div>
        <div>· {t('站点规则只影响由 Nginx 代理的站点；面板自身端口（Web UI / Agent Hub）不受影响。', 'Rules only affect sites proxied by Nginx; the panel ports (Web UI / Agent Hub) are not affected.')}</div>
        <div>· {t('请勿把自己的 IP 加入拒绝名单，否则会把自己锁在站点之外。', 'Do not add your own IP to a denylist, or you will lock yourself out of the site.')}</div>
        <div>· {t('国家屏蔽依赖主机上缓存的国家 CIDR 数据，缺失时需要先刷新。', 'Country blocking relies on CIDR data cached on this host; refresh it when missing.')}</div>
      </div>

      <div className="panel-surface p-3 space-y-2.5">
        <div className="flex items-center justify-between gap-2">
          <span className="text-[12px] font-semibold">{t('访问限速', 'Rate Limiting')}</span>
          <HeroSwitch ariaLabel={t('启用限速', 'Enable rate limiting')} checked={rl.enabled} onChange={(c) => patchRate({ enabled: c })} />
        </div>
        {rl.enabled && (
          <div className="space-y-2.5">
            <div className="grid grid-cols-2 sm:grid-cols-4 gap-2 items-end">
              <NumField label={t('速率', 'Rate')} value={rl.rate} min={1} max={WAF_LIMITS.rateMax} onCommit={(n) => patchRate({ rate: n })} />
              <div className="space-y-1">
                <span className="text-[11px] text-[var(--text-muted)]">{t('单位', 'Unit')}</span>
                <HeroSelect
                  size="sm"
                  ariaLabel={t('速率单位', 'Rate unit')}
                  value={rl.unit}
                  onChange={(v) => patchRate({ unit: v === 'm' ? 'm' : 's' })}
                  options={[
                    { value: 's', label: t('每秒', 'per second') },
                    { value: 'm', label: t('每分钟', 'per minute') },
                  ]}
                />
              </div>
              <NumField label={t('突发 burst', 'Burst')} value={rl.burst} min={0} max={WAF_LIMITS.burstMax} onCommit={(n) => patchRate({ burst: n })} />
              <div className="space-y-1">
                <span className="text-[11px] text-[var(--text-muted)]">{t('触发状态码', 'Status code')}</span>
                <HeroSelect
                  size="sm"
                  ariaLabel={t('触发状态码', 'Status code')}
                  value={String(rl.status)}
                  onChange={(v) => patchRate({ status: v === '503' ? 503 : 429 })}
                  options={[
                    { value: '429', label: '429 Too Many Requests' },
                    { value: '503', label: '503 Unavailable' },
                  ]}
                />
              </div>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 items-end">
              <NumField
                label={t('每 IP 并发连接上限', 'Connections per IP')}
                value={rl.conn_limit}
                min={0}
                max={WAF_LIMITS.connMax}
                hint={t('0 = 不限制', '0 = unlimited')}
                onCommit={(n) => patchRate({ conn_limit: n })}
              />
              <HeroCheckbox
                checked={rl.nodelay}
                onChange={(c) => patchRate({ nodelay: c })}
                label={t('nodelay（突发请求不排队延迟）', 'nodelay (serve bursts immediately)')}
              />
            </div>
          </div>
        )}
      </div>

      <div className="panel-surface p-3 space-y-2.5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="text-[12px] font-semibold">{t('国家 / 地区', 'Country / Region')}</span>
          <HeroSelect
            size="sm"
            className="w-44"
            ariaLabel={t('国家过滤模式', 'Geo mode')}
            value={cfg.geo.mode}
            onChange={(v) => patchGeo({ mode: v === 'block' || v === 'allow' ? v : 'off' })}
            options={[
              { value: 'off', label: t('关闭', 'Off') },
              { value: 'block', label: t('屏蔽所选国家', 'Block selected') },
              { value: 'allow', label: t('仅允许所选国家', 'Allow only selected') },
            ]}
          />
        </div>
        {geoOn && (
          <div className="space-y-2">
            {cfg.geo.mode === 'allow' && (
              <div className="text-[11px] text-[var(--text-muted)]">
                {t('允许模式下，未选中的国家以及无法识别归属的 IP 都会被拒绝。', 'In allow mode, visitors from unselected countries or unknown origins are denied.')}
              </div>
            )}
            <div className="flex flex-wrap gap-1.5 min-h-6">
              {cfg.geo.countries.length === 0 && (
                <span className="text-[11px] text-[var(--text-subtle)]">{t('尚未选择国家/地区', 'No country selected')}</span>
              )}
              {cfg.geo.countries.map((c) => {
                const s = geoCacheState(c, geo)
                return (
                  <button
                    key={c}
                    type="button"
                    onClick={() => patchGeo({ countries: toggleCountry(cfg.geo.countries, c) })}
                    title={stateLabel(c)}
                    className="inline-flex items-center gap-1.5 h-6 pl-1.5 pr-1 rounded-lg border border-[var(--border)] bg-[var(--bg-elevated)] text-[11.5px] cursor-pointer hover:bg-[var(--surface-hover)]"
                  >
                    <CountryFlag code={c} />
                    <span>{countryName(c, biLang(lang))}</span>
                    <span className="mono text-[var(--text-subtle)]">{c}</span>
                    {geo && s !== 'ok' && <span className={`w-1.5 h-1.5 rounded-full ${s === 'missing' ? 'bg-amber-500' : 'bg-zinc-400'}`} />}
                    <X className="w-3 h-3 text-[var(--text-subtle)]" />
                  </button>
                )
              })}
            </div>
            <Input
              aria-label={t('搜索国家', 'Search countries')}
              className="h-8 w-full text-[12px]"
              placeholder={t('搜索国家/地区（中文名、英文名或代码）', 'Search country (name or code)')}
              value={q}
              onChange={(e) => setQ(e.target.value)}
            />
            <div className="max-h-44 overflow-y-auto rounded-xl border border-[var(--border)] divide-y divide-[var(--border)]">
              {countries.length === 0 && <div className="px-3 py-4 text-center text-[11.5px] text-[var(--text-subtle)]">{t('无匹配结果', 'No matches')}</div>}
              {countries.map((c) => {
                const on = cfg.geo.countries.includes(c.code)
                return (
                  <button
                    key={c.code}
                    type="button"
                    aria-pressed={on}
                    onClick={() => patchGeo({ countries: toggleCountry(cfg.geo.countries, c.code) })}
                    className={`w-full flex items-center gap-2 px-2.5 py-1.5 text-left text-[12px] cursor-pointer hover:bg-[var(--surface-hover)] ${on ? 'bg-[var(--surface-2)]' : ''}`}
                  >
                    <CountryFlag code={c.code} />
                    <span className="flex-1 min-w-0 truncate">
                      {lang === 'zh' ? c.zh : c.en}
                      <span className="text-[var(--text-subtle)] ml-1.5">{lang === 'zh' ? c.en : c.zh}</span>
                    </span>
                    <span className="mono text-[11px] text-[var(--text-muted)]">{c.code}</span>
                    <span className="w-4 shrink-0">{on && <Check className="w-3.5 h-3.5" />}</span>
                  </button>
                )
              })}
            </div>
            <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-[var(--text-muted)]">
              <span>
                {geoErr
                  ? t('无法获取国家数据缓存状态', 'Unable to load country cache status')
                  : needRefresh.length > 0
                    ? t('{n} 个所选国家的 CIDR 数据缺失或已过期', '{n} selected countries have missing or stale CIDR data', { n: needRefresh.length })
                    : cfg.geo.countries.length > 0
                      ? t('所选国家的 CIDR 数据均已缓存', 'CIDR data is cached for all selected countries')
                      : ''}
              </span>
              {needRefresh.length > 0 && (
                <Button size="sm" variant="outline" isDisabled={refreshing} onPress={doRefresh}>
                  <RefreshCw className={`w-3.5 h-3.5 ${refreshing ? 'animate-spin' : ''}`} />
                  {refreshing ? t('刷新中...', 'Refreshing...') : t('刷新数据', 'Refresh data')}
                </Button>
              )}
            </div>
            {refreshMsg && <div className="text-[11px] text-red-500 break-words">{refreshMsg}</div>}
            <div className="text-[10.5px] text-[var(--text-subtle)]">
              {t('保存时会自动刷新缺失的国家数据（可能需要数秒）。', 'Missing country data is refreshed automatically on save (may take a few seconds).')}
            </div>
          </div>
        )}
      </div>

      <div className="panel-surface p-3 space-y-2.5">
        <div className="flex items-center justify-between gap-2">
          <div className="min-w-0">
            <div className="text-[12px] font-semibold">{t('应用全局黑白名单', 'Apply global allow/deny lists')}</div>
            <div className="text-[11px] text-[var(--text-muted)]">
              {t('关闭后本站点将忽略「入侵防护 → 封禁列表」中的全局名单', 'When off, this site ignores the global lists from Defense → Ban List')}
            </div>
          </div>
          <HeroSwitch ariaLabel={t('应用全局黑白名单', 'Apply global lists')} checked={!cfg.skip_global} onChange={(c) => patch({ skip_global: !c })} />
        </div>
        <div className="flex items-center justify-between gap-2 pt-2 border-t border-[var(--border)]">
          <span className="text-[12px] font-medium">{t('命中拒绝规则时返回', 'Response when denied')}</span>
          <HeroSelect
            size="sm"
            className="w-48"
            ariaLabel={t('拒绝状态码', 'Deny status')}
            value={String(cfg.deny_status)}
            onChange={(v) => patch({ deny_status: v === '444' ? 444 : 403 })}
            options={[
              { value: '403', label: t('403 禁止访问', '403 Forbidden') },
              { value: '444', label: t('444 直接断开连接', '444 Drop connection') },
            ]}
          />
        </div>
      </div>

      {denyConflict && (
        <div className="p-2.5 rounded-xl bg-red-500/10 border border-red-500/30 text-[11.5px] text-red-600 dark:text-red-400" role="alert">
          {t('站点拒绝名单中的 {entry} 包含你当前的访问 IP {ip}。', 'Site denylist entry {entry} covers your current IP {ip}.', { entry: denyConflict, ip: requesterIP })}
        </div>
      )}
    </div>
  )
}
