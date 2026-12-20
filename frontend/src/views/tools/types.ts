import type React from 'react'
import type { EmbyStatus, QMediaSyncStatus } from '../../components/EmbyStackModals'

export interface QBVersionSpec {
  version: string
  libtorrent_versions: string[]
  family: string
  recommended?: boolean
}

export interface ToolsCatalog {
  qb_versions: QBVersionSpec[]
  default_qb_version: string
  default_lt_version: string
  default_vertex_image: string
  default_emby_image: string
  default_qmediasync_image: string
  default_emby_network: string
  manifest_ref: string
  arch: string
}

export interface QBStatus {
  installed: boolean
  running: boolean
  service_state: string
  sub_state: string
  version: string
  detected_version: string
  libtorrent_version: string
  web_port: number
  incoming_port: number
  username: string
  download_dir: string
  cache_mib: number
  tuning_profile?: string
  resolved_profile?: string
  system_tuned?: boolean
  pid: number
  cpu_pct: number
  mem_bytes: number
  uptime: string
  installed_at: number
  has_password: boolean
  api_ok: boolean
  dl_speed: number
  up_speed: number
  dl_total: number
  up_total: number
  dht_nodes: number
  connection_status: string
  torrents_total: number
  torrents_downloading: number
  torrents_seeding: number
  torrents_paused: number
}

export interface VertexStatus {
  installed: boolean
  running: boolean
  container_state: string
  container_name: string
  image: string
  port: number
  data_dir: string
  username: string
  tz: string
  cpu_pct: number
  mem_bytes: number
  mem_usage_text: string
  started_at: string
  installed_at: number
  has_password: boolean
  http_ok: boolean
  http_status: number
}

export interface ToolsStatus {
  qbittorrent: QBStatus
  vertex: VertexStatus
  emby?: EmbyStatus
  qmediasync?: QMediaSyncStatus
  docker_installed: boolean
  dri_available?: boolean
  host_ip: string
  total_mem_mib: number
  recommended_cache_mib?: number
  detected_profile?: string
  detected_storage?: string
  detected_link_mbps?: number
  arch: string
}

export interface TunnelToolStatus {
  id: 'cloudflared' | 'frpc' | 'frps' | 'realm' | 'gost'
  name: string
  category: string
  installed: boolean
  running: boolean
  service_name: string
  version: string
  config_path: string
  config_text: string
  extra_args: string
}

export interface ToolTileItem {
  id:
    | 'qb'
    | 'vertex'
    | 'emby'
    | 'qmediasync'
    | 'nodequality'
    | 'iperf3'
    | 'netdiag'
    | 'pt-pack'
    | 'emby-pack'
    | 'cloudflared'
    | 'frpc'
    | 'frps'
    | 'realm'
    | 'gost'
  kind: 'service' | 'utility' | 'pack'
  packInstalledCount?: number
  packTotalCount?: number
  isTunnel?: boolean
  name: string
  category: string
  subtitle: string
  installed: boolean
  running: boolean
  warn?: boolean
  statusText?: string
  busy?: boolean
  primaryLabel?: string
  secondaryLabel?: string
  searchKeywords?: string
  summaryLine1: string
  summaryLine2: string
  footerTag: string
  webUrl: string
  icon: React.ReactNode
  customFooter?: React.ReactNode
  onCardClick?: () => void
  onPrimary: () => void
  onManage: () => void
  onSecondary?: () => void
  onStartStop: () => void
  onRestart: () => void
  onLogs: () => void
}
