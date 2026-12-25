export interface CFPermissionItem {
  feature: string
  scope: string
  required: boolean
}

export interface CFPermissionsInfo {
  token_type: string
  permissions: CFPermissionItem[]
  resources: string
}

export interface CFAccount {
  id: string
  name: string
  account_id: string
  token_hint: string
  created_at: number
  updated_at: number
}

export interface CFZone {
  id: string
  name: string
  status: string
}

export interface CFConnection {
  id: string
  uuid?: string
  colo_name: string
  client_id?: string
  client_version?: string
  origin_ip?: string
  opened_at?: string
  is_pending_reconnect?: boolean
}

export interface CFConnector {
  id: string
  account_ref: string
  tunnel_id: string
  tunnel_name: string
  node_id: string
  method: 'systemd' | 'docker' | string
  container_name?: string
  deployed_at: number
}

export interface CFTunnelView {
  id: string
  name: string
  status: string
  created_at?: string
  remote_config: boolean
  tun_type?: string
  connections: CFConnection[]
  connectors: CFConnector[]
}

export interface CFIngressRule {
  hostname?: string
  path?: string
  service: string
  originRequest?: Record<string, unknown>
}

export interface CFHostnameResult {
  ingress: CFIngressRule[]
  dns?: {
    action: string
    record: CFDNSRecord
  }
  dns_error?: string
  dns_conflict?: boolean
}

export interface CFDNSRecord {
  id: string
  type: string
  name: string
  content: string
  ttl: number
  proxied: boolean
  proxiable?: boolean
  priority?: number
  comment?: string
  tags?: string[]
  created_on?: string
  modified_on?: string
}

export interface CFDNSListResp {
  records: CFDNSRecord[]
  total: number
  matched: number
}

export interface CFPurgeRequest {
  everything?: boolean
  files?: string[]
  hosts?: string[]
  prefixes?: string[]
  tags?: string[]
}

export interface CFPurgeResult {
  mode: string
  items: number
  batches: number
}

export interface CFPurgeHook {
  id: string
  project_id: string
  account_ref: string
  zone_id: string
  mode: 'everything' | 'hosts'
  hosts: string[]
  enabled: boolean
  last_run_at: number
  last_status: string
  created_at: number
}

export type CFWAFAction = 'block' | 'managed_challenge' | 'js_challenge' | 'challenge'

export interface CFWAFRule {
  id?: string
  ref?: string
  action: CFWAFAction | string
  expression: string
  description: string
  enabled: boolean
  last_updated?: string
}

export interface CFLocalWAFRule {
  id: string
  action: CFWAFAction | string
  expression: string
  description: string
  enabled: boolean
  created_at: number
  updated_at: number
}

export interface CFWAFSource {
  name: string
  label: string
  ref_prefix: string
  rules: CFWAFRule[]
  error?: string
  builtin: boolean
}

export interface CFWAFRuleChange {
  op: 'create' | 'update' | 'delete' | 'noop'
  desired?: CFWAFRule
  remote?: CFWAFRule
  fields?: string[]
}

export interface CFWAFPlan {
  changes: CFWAFRuleChange[]
  summary: {
    create: number
    update: number
    delete: number
    unchanged: number
  }
  hash: string
}

export interface CFExposeResult {
  tunnel: { id: string; name: string; status: string }
  hostname: CFHostnameResult
  deploy?: { node_id: string; method: string; container_name?: string; task?: unknown } | null
  steps: string[]
  url: string
}
