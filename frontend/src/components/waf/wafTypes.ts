// Types mirroring the backend WAF / access-protection API (/api/v1/waf/*).

export type BanSource = 'sshguard' | 'fail2ban' | 'crowdsec' | 'manual' | 'site'
export type ManualBanSource = 'manual' | 'sshguard' | 'fail2ban' | 'crowdsec'

export interface BanEntry {
  source: BanSource
  ip: string // IP or CIDR
  country?: string
  reason: string
  created_at: number // unix seconds, 0 = unknown
  expires_at: number
  remaining_sec: number
  permanent: boolean
  expiry_unknown?: boolean
  jail?: string
  site_id?: string
  site_name?: string
  removable: boolean
}

export interface JailInfo {
  name: string
  currently_banned: number
  total_banned: number
}

export interface EngineInfo {
  name: 'fail2ban' | 'crowdsec'
  installed: boolean
  running: boolean
  version?: string
  error?: string
  jails?: JailInfo[]
}

export interface CountryStatus {
  country: string
  count: number
  fetched_at: number
  source: string
}

export interface GeoStatus {
  countries: CountryStatus[]
  stale: string[]
}

export interface GeoRefreshResult {
  refreshed: string[]
  failed: { country: string; error: string }[]
}

export interface GlobalLists {
  allow: string[]
  deny: string[]
  updated_at: number
}

export interface WAFOverview {
  engine: { installed: boolean; name: string; version: string }
  global: GlobalLists
  effective_deny_count: number
  manual_count: number
  integrations: EngineInfo[]
  sshguard: { enabled: boolean; bans: number }
  geo: { countries: CountryStatus[] }
  requester_ip: string
  mock: boolean
}

export interface BanListResponse {
  items: BanEntry[]
  total: number
  counts: Record<string, number>
  warnings: string[]
}

export interface UnbanItem {
  source: BanSource
  ip: string
  jail?: string
  site_id?: string
}

export interface UnbanResult {
  removed: number
  failed: { source: string; ip: string; error: string }[]
}

export interface ManualBanPayload {
  source: ManualBanSource
  ip: string
  hours: number
  reason?: string
  jail?: string
}

export interface IPHit {
  ip: string
  total: number
  by_status: Record<string, number>
  last_at: number
  sites: string[]
  country?: string
}

export interface HitStats {
  window_sec: number
  total: number
  by_status: Record<string, number>
  top: IPHit[]
  scanned_files: number
}

export interface WAFRateLimit {
  enabled: boolean
  rate: number
  unit: 's' | 'm'
  burst: number
  nodelay: boolean
  conn_limit: number
  status: 429 | 503
}

export interface WAFGeo {
  mode: 'off' | 'block' | 'allow'
  countries: string[]
}

export interface WAFSiteConfig {
  rate_limit: WAFRateLimit
  geo: WAFGeo
  skip_global: boolean
  deny_status: 403 | 444
}

export interface GlobalApplyResult {
  global: GlobalLists
  apply: { warnings: string[]; sites_rerendered: number; reloaded: boolean; skipped: boolean }
}
