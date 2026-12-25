import { api } from '../../lib/api'
import {
  entryCoversIP,
  findSelfConflict,
  missingGeoCountries,
  parseIPListText,
  validateWafConfig,
  wafPayloadIfChanged,
} from './wafHelpers'
import type {
  BanListResponse,
  GeoRefreshResult,
  GeoStatus,
  GlobalApplyResult,
  GlobalLists,
  HitStats,
  ManualBanPayload,
  UnbanItem,
  UnbanResult,
  WAFOverview,
  WAFSiteConfig,
} from './wafTypes'

type TFn = (zh: string, enOrVars?: string | Record<string, string | number>, vars?: Record<string, string | number>) => string

// All WAF endpoints are node-level: api() adds the active X-Node-ID automatically.

export const fetchWafOverview = (silent = true) =>
  api<WAFOverview>('/api/v1/waf/overview', { silentError: silent })

export const fetchWafGlobal = () => api<GlobalLists>('/api/v1/waf/global')

export const saveWafGlobal = (body: { allow: string[]; deny: string[] }) =>
  api<GlobalApplyResult>('/api/v1/waf/global', { method: 'PUT', body: JSON.stringify(body), confirm: true, silentError: true })

export const fetchBans = (source = '', q = '') => {
  const qs = new URLSearchParams()
  if (source) qs.set('source', source)
  if (q) qs.set('q', q)
  const s = qs.toString()
  return api<BanListResponse>(`/api/v1/waf/bans${s ? `?${s}` : ''}`, { silentError: true })
}

export const createBan = (body: ManualBanPayload) =>
  api<{ entry: unknown }>('/api/v1/waf/bans', { method: 'POST', body: JSON.stringify(body), confirm: true })

export const unbanItems = (items: UnbanItem[]) =>
  api<UnbanResult>('/api/v1/waf/bans/unban', { method: 'POST', body: JSON.stringify({ items }), confirm: true })

export const fetchHits = (minutes: number, limit = 20) =>
  api<HitStats>(`/api/v1/waf/hits?minutes=${minutes}&limit=${limit}`, { silentError: true })

export const fetchGeoStatus = (silent = true) => api<GeoStatus>('/api/v1/waf/geo', { silentError: silent })

export const refreshGeo = (countries: string[]) =>
  api<GeoRefreshResult>('/api/v1/waf/geo/refresh', {
    method: 'POST',
    body: JSON.stringify({ countries }),
    silentError: true,
  })

/** Refreshes any selected country that has no cached CIDR data. */
export async function ensureGeoCached(
  waf: Pick<WAFSiteConfig, 'geo'>,
): Promise<{ ok: true } | { ok: false; failed: { country: string; error: string }[] }> {
  if (waf.geo.mode === 'off' || waf.geo.countries.length === 0) return { ok: true }
  let geo: GeoStatus | null
  try {
    geo = await fetchGeoStatus(true)
  } catch {
    geo = null
  }
  const missing = missingGeoCountries(waf, geo)
  if (missing.length === 0) return { ok: true }
  try {
    const res = await refreshGeo(missing)
    const failed = res.failed || []
    return failed.length > 0 ? { ok: false, failed } : { ok: true }
  } catch (e) {
    const msg = e instanceof Error ? e.message : String(e)
    return { ok: false, failed: missing.map((country) => ({ country, error: msg })) }
  }
}

export interface SiteSaveInput {
  ipMode: 'off' | 'allow' | 'deny'
  ipText: string
  waf?: WAFSiteConfig
  originalWaf?: WAFSiteConfig | null
}

/**
 * Pre-save checks for the site security modal: IP list syntax, self-lockout, WAF config
 * validation and automatic country data refresh. Returns the `waf` object to send
 * (undefined when unchanged) or a user-facing error message.
 */
export async function prepareSiteProtectionSave(
  t: TFn,
  input: SiteSaveInput,
): Promise<{ ok: true; waf?: WAFSiteConfig } | { ok: false; message: string }> {
  const parsed = parseIPListText(input.ipText)
  if (input.ipMode !== 'off' && parsed.invalid.length > 0) {
    const first = parsed.invalid[0]
    return {
      ok: false,
      message: t('IP 名单第 {line} 行格式无效：{value}（支持 IPv4/IPv6 及 CIDR）', 'Invalid IP list entry on line {line}: {value} (IPv4/IPv6 or CIDR)', {
        line: first.line,
        value: first.value,
      }),
    }
  }
  if (input.ipMode === 'deny' && parsed.items.length > 0) {
    let requester: string
    try {
      requester = (await fetchWafOverview(true)).requester_ip || ''
    } catch {
      requester = ''
    }
    const hit = requester ? findSelfConflict(parsed.items, requester) : null
    if (hit && entryCoversIP(hit, requester)) {
      return {
        ok: false,
        message: t('拒绝名单中的 {entry} 包含你当前的访问 IP {ip}，保存后你将无法访问该站点', 'Denylist entry {entry} covers your current IP {ip}; you would be locked out', {
          entry: hit,
          ip: requester,
        }),
      }
    }
  }
  const waf = wafPayloadIfChanged(input.originalWaf, input.waf)
  if (!waf) return { ok: true }
  const errs = validateWafConfig(waf)
  if (errs.length > 0) {
    const e = errs[0]
    const msg =
      e === 'rate'
        ? t('限速速率需为 1–100000 的整数', 'Rate must be an integer between 1 and 100000')
        : e === 'burst'
          ? t('突发值需为 0–100000 的整数', 'Burst must be an integer between 0 and 100000')
          : e === 'conn'
            ? t('并发连接上限需为 0–10000 的整数', 'Connection limit must be an integer between 0 and 10000')
            : t('允许模式下至少需要选择一个国家/地区，否则将拒绝所有访问', 'Allow mode needs at least one country, otherwise all visitors are denied')
    return { ok: false, message: msg }
  }
  const geo = await ensureGeoCached(waf)
  if (!geo.ok) {
    const list = geo.failed.map((f) => `${f.country}: ${f.error}`).join('; ')
    return { ok: false, message: t('国家 CIDR 数据刷新失败：{list}', 'Failed to refresh country CIDR data: {list}', { list }) }
  }
  return { ok: true, waf }
}
