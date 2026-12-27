import { useEffect, useMemo, useState } from 'react'
import { Button, Chip, Input, Label, Spinner } from '@heroui/react'
import { RefreshCw } from 'lucide-react'
import { api } from '../../lib/api'
import { biLang, useI18n } from '../../lib/i18n'
import { HeroCheckbox, HeroSelect, HeroTabs, Modal } from '../UiPrimitives'

export type ZstaticProtocol = 'ipv4' | 'ipv6' | 'dual'
export type ZstaticCarrierKey = 'telecom' | 'unicom' | 'mobile'
export type ZstaticCarrierFilter = 'all' | ZstaticCarrierKey

export interface ZstaticProvinceNode {
  province: string
  carriers: Partial<Record<ZstaticCarrierKey, string>>
}

export interface ZstaticCityNode {
  city: string
  province: string
  carrier: ZstaticCarrierKey
  endpoint: string
}

export interface ZstaticCatalog {
  updated_at: string
  source: 'live' | 'cache' | 'bundled' | string
  province_nodes: ZstaticProvinceNode[]
  city_nodes: ZstaticCityNode[]
}

export interface ZstaticPickPayload {
  name: string
  target: string
  monitorType: 'tcp'
}

const CARRIER_ORDER: ZstaticCarrierKey[] = ['telecom', 'unicom', 'mobile']

const CARRIER_LABELS: Record<ZstaticCarrierKey, { zh: string; en: string }> = {
  telecom: { zh: '电信', en: 'CT' },
  unicom: { zh: '联通', en: 'CU' },
  mobile: { zh: '移动', en: 'CM' },
}

const PROTO_SUFFIX: Record<ZstaticProtocol, string> = {
  ipv4: 'v4',
  ipv6: 'v6',
  dual: 'dualstack',
}

export function formatZstaticEndpoint(endpoint: string, proto: ZstaticProtocol, isCity: boolean): string {
  if (isCity) return endpoint
  return endpoint.replace(/-v4\./, `-${PROTO_SUFFIX[proto]}.`)
}

export function formatZstaticLabel(
  province: string,
  city: string | undefined,
  carrier: ZstaticCarrierKey,
  proto: ZstaticProtocol,
  lang: 'zh' | 'en' = 'zh',
): string {
  const cLabel = CARRIER_LABELS[carrier]?.[lang] || carrier
  const place = city ? `${province}${city}` : province
  const base = lang === 'en' ? `${place} ${cLabel}` : `${place}${cLabel}`
  if (city || proto === 'ipv4') return base
  return proto === 'ipv6' ? `${base} (IPv6)` : `${base} (${lang === 'en' ? 'Dual' : '双栈'})`
}

let cachedCatalog: ZstaticCatalog | null = null

export async function fetchZstaticCatalog(refresh = false): Promise<ZstaticCatalog> {
  if (!refresh && cachedCatalog) return cachedCatalog
  const path = refresh ? '/api/v1/monitors/zstatic-nodes?refresh=1' : '/api/v1/monitors/zstatic-nodes'
  const data = await api<ZstaticCatalog>(path, { nodeId: 'local', silentError: true })
  if (data && (data.province_nodes?.length || data.city_nodes?.length)) {
    cachedCatalog = data
  }
  return data
}

export function resetZstaticCatalogCache() {
  cachedCatalog = null
}

export function ZstaticInlineQuickFill({
  onPick,
}: {
  onPick: (picked: ZstaticPickPayload) => void
}) {
  const { lang, t } = useI18n()
  const [catalog, setCatalog] = useState<ZstaticCatalog | null>(() => cachedCatalog)
  const [loading, setLoading] = useState(!cachedCatalog)
  const [level, setLevel] = useState<'province' | 'city'>('province')
  const [proto, setProto] = useState<ZstaticProtocol>('ipv4')
  const [province, setProvince] = useState('')
  const [city, setCity] = useState('')

  useEffect(() => {
    let alive = true
    if (cachedCatalog) {
      setCatalog(cachedCatalog)
      setLoading(false)
      return
    }
    setLoading(true)
    fetchZstaticCatalog(false)
      .then((d) => {
        if (!alive) return
        setCatalog(d)
      })
      .catch(() => {})
      .finally(() => {
        if (alive) setLoading(false)
      })
    return () => {
      alive = false
    }
  }, [])

  const provinceOptions = useMemo(() => {
    if (!catalog) return []
    if (level === 'province') {
      return catalog.province_nodes.map((p) => p.province)
    }
    const set = new Set<string>()
    for (const c of catalog.city_nodes) set.add(c.province)
    return Array.from(set).sort((a, b) => a.localeCompare(b, 'zh-CN'))
  }, [catalog, level])

  const activeProvince = provinceOptions.includes(province) ? province : provinceOptions[0] || ''

  const cityOptions = useMemo(() => {
    if (!catalog || level !== 'city' || !activeProvince) return []
    const set = new Set<string>()
    for (const c of catalog.city_nodes) {
      if (c.province === activeProvince) set.add(c.city)
    }
    return Array.from(set)
  }, [catalog, level, activeProvince])

  const activeCity = cityOptions.includes(city) ? city : cityOptions[0] || ''

  const carrierTargets = useMemo(() => {
    if (!catalog || !activeProvince) return []
    const out: { carrier: ZstaticCarrierKey; target: string; name: string }[] = []
    if (level === 'province') {
      const pn = catalog.province_nodes.find((p) => p.province === activeProvince)
      if (!pn) return out
      for (const c of CARRIER_ORDER) {
        const raw = pn.carriers?.[c]
        if (!raw) continue
        const target = formatZstaticEndpoint(raw, proto, false)
        out.push({
          carrier: c,
          target,
          name: formatZstaticLabel(activeProvince, undefined, c, proto, biLang(lang)),
        })
      }
      return out
    }
    if (!activeCity) return out
    for (const c of CARRIER_ORDER) {
      const match = catalog.city_nodes.find(
        (n) => n.province === activeProvince && n.city === activeCity && n.carrier === c,
      )
      if (!match) continue
      out.push({
        carrier: c,
        target: match.endpoint,
        name: formatZstaticLabel(activeProvince, activeCity, c, 'ipv4', biLang(lang)),
      })
    }
    return out
  }, [catalog, level, activeProvince, activeCity, proto, lang])

  return (
    <div className="panel-surface rounded-xl border border-[var(--border)] p-3 space-y-2.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-[11.5px] font-semibold text-[var(--text)]">
          {t('Zstatic 省/市三网快选', 'Zstatic China ISP Quick Fill')}
        </span>
        <div className="flex flex-wrap items-center gap-1.5">
          <HeroTabs
            variant="secondary"
            value={level}
            onChange={(k) => {
              const next = k as 'province' | 'city'
              setLevel(next)
              if (next === 'city') setProto('ipv4')
            }}
            items={[
              { key: 'province', label: t('省级', 'Province') },
              { key: 'city', label: t('市级', 'City') },
            ]}
          />
          {level === 'province' && (
            <HeroTabs
              variant="secondary"
              value={proto}
              onChange={(k) => setProto(k as ZstaticProtocol)}
              items={[
                { key: 'ipv4', label: 'v4' },
                { key: 'ipv6', label: 'v6' },
                { key: 'dual', label: t('双栈', 'Dual') },
              ]}
            />
          )}
        </div>
      </div>

      {loading ? (
        <div className="flex items-center gap-2 text-[11px] text-[var(--text-subtle)] py-1">
          <Spinner size="sm" color="current" />
          <span>{t('加载节点目录...', 'Loading catalog...')}</span>
        </div>
      ) : provinceOptions.length === 0 ? (
        <div className="text-[11px] text-[var(--text-subtle)]">{t('暂未获取到节点目录', 'Catalog unavailable')}</div>
      ) : (
        <>
          <div className={`grid gap-2 ${level === 'city' ? 'grid-cols-1 sm:grid-cols-2' : 'grid-cols-1'}`}>
            <div>
              <Label className="block text-[10.5px] text-[var(--text-subtle)] mb-1">{t('省份', 'Province')}</Label>
              <HeroSelect
                size="sm"
                ariaLabel={t('选择省份', 'Select province')}
                value={activeProvince}
                onChange={(v) => {
                  setProvince(v)
                  setCity('')
                }}
                options={provinceOptions.map((p) => ({ value: p, label: p }))}
              />
            </div>
            {level === 'city' && (
              <div>
                <Label className="block text-[10.5px] text-[var(--text-subtle)] mb-1">{t('城市', 'City')}</Label>
                <HeroSelect
                  size="sm"
                  ariaLabel={t('选择城市', 'Select city')}
                  value={activeCity}
                  onChange={setCity}
                  options={cityOptions.map((c) => ({ value: c, label: c }))}
                />
              </div>
            )}
          </div>

          <div className="flex flex-wrap gap-1.5">
            {carrierTargets.length === 0 ? (
              <span className="text-[11px] text-[var(--text-subtle)]">{t('该地区暂无可用运营商节点', 'No carrier endpoint')}</span>
            ) : (
              carrierTargets.map((ct) => (
                <button
                  key={ct.target}
                  type="button"
                  onClick={() => onPick({ name: ct.name, target: ct.target, monitorType: 'tcp' })}
                  className="px-2.5 py-1.5 rounded-lg border border-[var(--border)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)] hover:bg-[var(--surface-hover)] text-left cursor-pointer transition-colors"
                >
                  <div className="text-[11.5px] font-medium leading-tight">
                    {CARRIER_LABELS[ct.carrier][biLang(lang)]}
                  </div>
                  <div className="mono text-[10px] text-[var(--text-subtle)] mt-0.5 truncate max-w-[190px]">
                    {ct.target}
                  </div>
                </button>
              ))
            )}
          </div>
          <div className="text-[10.5px] text-[var(--text-subtle)]">
            {t('点击运营商自动填入 TCP 拨测目标（仅支持 TCPing，不支持 ICMP Ping）。', 'Click a carrier to fill TCP target (TCPing only).')}
          </div>
        </>
      )}
    </div>
  )
}

interface BatchCandidate {
  key: string
  name: string
  province: string
  city?: string
  carrier: ZstaticCarrierKey
  endpoint: string
}

export function ZstaticBatchModal({
  nodes,
  existingMonitors,
  onClose,
  onAdded,
  toast,
}: {
  nodes: { id: string; name: string }[]
  existingMonitors: { probe_node_id?: string; target: string }[]
  onClose: () => void
  onAdded: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { lang, t } = useI18n()
  const [catalog, setCatalog] = useState<ZstaticCatalog | null>(() => cachedCatalog)
  const [loading, setLoading] = useState(!cachedCatalog)
  const [refreshing, setRefreshing] = useState(false)
  const [submitting, setSubmitting] = useState(false)

  const [probeNodeId, setProbeNodeId] = useState('local')
  const [intervalSec, setIntervalSec] = useState('60')
  const [level, setLevel] = useState<'province' | 'city'>('province')
  const [proto, setProto] = useState<ZstaticProtocol>('ipv4')
  const [provFilter, setProvFilter] = useState('__all__')
  const [cityFilter, setCityFilter] = useState('__all__')
  const [carrierFilter, setCarrierFilter] = useState<ZstaticCarrierFilter>('all')
  const [query, setQuery] = useState('')
  const [selected, setSelected] = useState<Record<string, boolean>>({})

  const load = async (refresh = false) => {
    if (refresh) setRefreshing(true)
    else if (!cachedCatalog) setLoading(true)
    try {
      const data = await fetchZstaticCatalog(refresh)
      setCatalog(data)
      if (refresh) {
        toast(
          data.source === 'live'
            ? t('已从 zstaticcdn.com 更新最新节点目录', 'Refreshed catalog from zstaticcdn.com')
            : t('上游暂时不可达，已使用内置目录', 'Upstream unreachable; using bundled catalog'),
        )
      }
    } catch (e) {
      toast(e instanceof Error ? e.message : String(e), true)
    } finally {
      setLoading(false)
      setRefreshing(false)
    }
  }

  useEffect(() => {
    void load(false)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const existingKeys = useMemo(() => {
    const s = new Set<string>()
    for (const m of existingMonitors) {
      s.add(`${m.probe_node_id || 'local'}|${m.target}`)
    }
    return s
  }, [existingMonitors])

  const provinces = useMemo(() => {
    if (!catalog) return []
    const src = level === 'province'
      ? catalog.province_nodes.map((p) => p.province)
      : catalog.city_nodes.map((c) => c.province)
    return Array.from(new Set(src)).sort((a, b) => a.localeCompare(b, 'zh-CN'))
  }, [catalog, level])

  const cities = useMemo(() => {
    if (!catalog || level !== 'city') return []
    const set = new Set<string>()
    for (const c of catalog.city_nodes) {
      if (provFilter === '__all__' || c.province === provFilter) {
        set.add(c.city)
      }
    }
    return Array.from(set)
  }, [catalog, level, provFilter])

  const allCandidates = useMemo<BatchCandidate[]>(() => {
    if (!catalog) return []
    const out: BatchCandidate[] = []
    if (level === 'province') {
      for (const pn of catalog.province_nodes) {
        for (const c of CARRIER_ORDER) {
          const raw = pn.carriers?.[c]
          if (!raw) continue
          const endpoint = formatZstaticEndpoint(raw, proto, false)
          out.push({
            key: `p|${pn.province}|${c}|${proto}`,
            name: formatZstaticLabel(pn.province, undefined, c, proto, biLang(lang)),
            province: pn.province,
            carrier: c,
            endpoint,
          })
        }
      }
      return out
    }
    for (const cn of catalog.city_nodes) {
      out.push({
        key: `c|${cn.province}|${cn.city}|${cn.carrier}`,
        name: formatZstaticLabel(cn.province, cn.city, cn.carrier, 'ipv4', biLang(lang)),
        province: cn.province,
        city: cn.city,
        carrier: cn.carrier,
        endpoint: cn.endpoint,
      })
    }
    return out
  }, [catalog, level, proto, lang])

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    return allCandidates.filter((it) => {
      if (provFilter !== '__all__' && it.province !== provFilter) return false
      if (level === 'city' && cityFilter !== '__all__' && it.city !== cityFilter) return false
      if (carrierFilter !== 'all' && it.carrier !== carrierFilter) return false
      if (q && !`${it.province}${it.city || ''}${it.name}${it.endpoint}`.toLowerCase().includes(q)) return false
      return true
    })
  }, [allCandidates, provFilter, cityFilter, carrierFilter, query, level])

  const chosenItems = useMemo(
    () => allCandidates.filter((it) => selected[it.key] && !existingKeys.has(`${probeNodeId}|${it.endpoint}`)),
    [allCandidates, selected, existingKeys, probeNodeId],
  )

  const selectableFiltered = useMemo(
    () => filtered.filter((it) => !existingKeys.has(`${probeNodeId}|${it.endpoint}`)),
    [filtered, existingKeys, probeNodeId],
  )

  const submitBatch = async () => {
    if (chosenItems.length === 0) return
    setSubmitting(true)
    let okCount = 0
    let failCount = 0
    const interval = Math.max(15, Number(intervalSec) || 60)
    try {
      for (const item of chosenItems) {
        try {
          await api('/api/v1/monitors/uptime', {
            method: 'POST',
            nodeId: 'local',
            silentError: true,
            body: JSON.stringify({
              name: item.name,
              monitor_type: 'tcp',
              probe_node_id: probeNodeId || 'local',
              target: item.endpoint,
              interval_sec: interval,
              enabled: true,
            }),
          })
          okCount++
        } catch {
          failCount++
        }
      }
      toast(
        failCount > 0
          ? t('已添加 {ok} 项，失败 {fail} 项', 'Added {ok}, failed {fail}', { ok: okCount, fail: failCount })
          : t('已批量添加 {ok} 项省市三网拨测', 'Added {ok} China ISP probes', { ok: okCount }),
        failCount > 0 && okCount === 0,
      )
      if (okCount > 0) {
        onAdded()
        onClose()
      }
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Modal
      title={t('Zstatic 国内三网省/市拨测快选', 'Zstatic China ISP Probe Picker')}
      onClose={onClose}
      widthClass="max-w-3xl"
    >
      <div className="space-y-3">
        {/* Top Config Row */}
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-2 items-end">
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('探测来源节点', 'Probe Node')}</Label>
            <HeroSelect
              size="sm"
              ariaLabel={t('探测来源节点', 'Probe Node')}
              value={probeNodeId}
              onChange={setProbeNodeId}
              options={[
                { value: 'local', label: t('主控本机 (local)', 'Master Local (local)') },
                ...nodes.filter((n) => n.id !== 'local').map((n) => ({ value: n.id, label: `${n.name} (${n.id})` })),
              ]}
            />
          </div>
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('间隔 (秒)', 'Interval (s)')}</Label>
            <Input
              type="number"
              className="mono h-8 w-full"
              value={intervalSec}
              onChange={(e) => setIntervalSec(e.target.value)}
            />
          </div>
          <div className="flex justify-end">
            <Button
              size="sm"
              variant="outline"
              isDisabled={refreshing}
              onPress={() => void load(true)}
            >
              <RefreshCw className={`w-3.5 h-3.5 ${refreshing ? 'animate-spin' : ''}`} />
              {t('刷新目录', 'Refresh')}
            </Button>
          </div>
        </div>

        {/* Filter Bar */}
        <div className="flex flex-wrap items-center gap-2">
          <HeroTabs
            variant="secondary"
            value={level}
            onChange={(k) => {
              const next = k as 'province' | 'city'
              setLevel(next)
              setProvFilter('__all__')
              setCityFilter('__all__')
              if (next === 'city') setProto('ipv4')
            }}
            items={[
              { key: 'province', label: `${t('省级', 'Province')} (${catalog?.province_nodes?.length || 0})` },
              { key: 'city', label: `${t('市级', 'City')} (${catalog?.city_nodes?.length || 0})` },
            ]}
          />
          {level === 'province' && (
            <HeroTabs
              variant="secondary"
              value={proto}
              onChange={(k) => setProto(k as ZstaticProtocol)}
              items={[
                { key: 'ipv4', label: 'IPv4' },
                { key: 'ipv6', label: 'IPv6' },
                { key: 'dual', label: t('双栈', 'Dual') },
              ]}
            />
          )}
          <HeroTabs
            variant="secondary"
            value={carrierFilter}
            onChange={(k) => setCarrierFilter(k as ZstaticCarrierFilter)}
            items={[
              { key: 'all', label: t('全部', 'All') },
              { key: 'telecom', label: t('电信', 'CT') },
              { key: 'unicom', label: t('联通', 'CU') },
              { key: 'mobile', label: t('移动', 'CM') },
            ]}
          />
        </div>

        <div className={`grid gap-2 ${level === 'city' ? 'grid-cols-1 sm:grid-cols-3' : 'grid-cols-1 sm:grid-cols-2'}`}>
          <HeroSelect
            size="sm"
            ariaLabel={t('筛选省份', 'Filter province')}
            value={provFilter}
            onChange={(v) => {
              setProvFilter(v)
              setCityFilter('__all__')
            }}
            options={[
              { value: '__all__', label: t('全部省份', 'All Provinces') },
              ...provinces.map((p) => ({ value: p, label: p })),
            ]}
          />
          {level === 'city' && (
            <HeroSelect
              size="sm"
              ariaLabel={t('筛选城市', 'Filter city')}
              value={cityFilter}
              onChange={setCityFilter}
              options={[
                { value: '__all__', label: t('全部城市', 'All Cities') },
                ...cities.map((c) => ({ value: c, label: c })),
              ]}
            />
          )}
          <Input
            className="h-8 w-full text-[12px]"
            placeholder={t('搜索省/市/域名...', 'Search province/city/host...')}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
        </div>

        {/* Action Strip */}
        <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-[var(--text-subtle)]">
          <div className="flex items-center gap-2">
            <Button
              size="sm"
              variant="outline"
              isDisabled={selectableFiltered.length === 0}
              onPress={() => {
                setSelected((prev) => {
                  const next = { ...prev }
                  for (const it of selectableFiltered) next[it.key] = true
                  return next
                })
              }}
            >
              {t('全选当前 ({n})', 'Select Visible ({n})', { n: selectableFiltered.length })}
            </Button>
            <Button size="sm" variant="outline" onPress={() => setSelected({})}>
              {t('清空', 'Clear')}
            </Button>
          </div>
          <span>
            {t('来源 zstaticcdn.com · 自动以 TCP 端口方式拨测', 'Source: zstaticcdn.com · TCPing probes')}
            {catalog?.source ? ` (${catalog.source})` : ''}
          </span>
        </div>

        {/* List */}
        <div className="max-h-[320px] overflow-y-auto rounded-xl border border-[var(--border)] divide-y divide-[var(--border)] bg-[var(--bg-elevated)]">
          {loading ? (
            <div className="py-10 flex items-center justify-center gap-2 text-[12px] text-[var(--text-subtle)]">
              <Spinner size="sm" color="current" />
              <span>{t('加载省市节点目录...', 'Loading catalog...')}</span>
            </div>
          ) : filtered.length === 0 ? (
            <div className="py-10 text-center text-[12px] text-[var(--text-subtle)]">
              {t('无匹配节点', 'No matching nodes')}
            </div>
          ) : (
            filtered.map((it) => {
              const exists = existingKeys.has(`${probeNodeId}|${it.endpoint}`)
              return (
                <div
                  key={it.key}
                  className={`px-3 py-2 flex items-center justify-between gap-2 text-[12px] ${
                    exists ? 'opacity-60' : 'hover:bg-[var(--surface-hover)]/50'
                  }`}
                >
                  <div className="flex items-center gap-2.5 min-w-0">
                    <HeroCheckbox
                      checked={!exists && Boolean(selected[it.key])}
                      onChange={(chk) => {
                        if (exists) return
                        setSelected((prev) => ({ ...prev, [it.key]: chk }))
                      }}
                      label={
                        <span className="flex items-center gap-1.5 min-w-0">
                          <span className="font-medium truncate">
                            {it.city ? `${it.province} · ${it.city}` : it.province}
                          </span>
                          <Chip size="sm" variant="soft" className="h-4 px-1.5 text-[10px]">
                            {CARRIER_LABELS[it.carrier][biLang(lang)]}
                          </Chip>
                        </span>
                      }
                    />
                  </div>
                  <div className="flex items-center gap-2 shrink-0">
                    <span className="mono text-[11px] text-[var(--text-muted)]">{it.endpoint}</span>
                    {exists && (
                      <Chip size="sm" variant="soft" color="success" className="h-4 px-1.5 text-[10px]">
                        {t('已添加', 'Added')}
                      </Chip>
                    )}
                  </div>
                </div>
              )
            })
          )}
        </div>

        {/* Footer */}
        <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
          <span className="mono text-[12px] text-[var(--text-muted)]">
            {t('已选 {n} 项', 'Selected: {n}', { n: chosenItems.length })}
          </span>
          <div className="flex items-center gap-2">
            <Button size="sm" variant="outline" onPress={onClose}>
              {t('取消', 'Cancel')}
            </Button>
            <Button
              size="sm"
              variant="primary"
              isDisabled={chosenItems.length === 0 || submitting}
              onPress={() => void submitBatch()}
            >
              {submitting && <Spinner size="sm" color="current" />}
              {t('批量添加拨测 ({n})', 'Add Probes ({n})', { n: chosenItems.length })}
            </Button>
          </div>
        </div>
      </div>
    </Modal>
  )
}
