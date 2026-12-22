// Single source of truth for navigation groups, Chinese/English labels, and RBAC module keys.
export type NavGroupKey = 'overview' | 'services' | 'infra' | 'ops'

export interface NavGroupMeta {
  key: NavGroupKey
  labelZh: string
  labelEn: string
  defaultCollapsed?: boolean
}

export interface NavItemMeta {
  key: string
  groupKey: NavGroupKey
  labelZh: string
  labelEn: string
  module: string
}

export const NAV_GROUPS: NavGroupMeta[] = [
  { key: 'overview', labelZh: '总览', labelEn: 'Overview' },
  { key: 'services', labelZh: '服务', labelEn: 'Services' },
  { key: 'infra', labelZh: '设施', labelEn: 'Infra' },
  { key: 'ops', labelZh: '管理', labelEn: 'Admin' },
]

export const NAV_META: NavItemMeta[] = [
  { key: 'dashboard', groupKey: 'overview', labelZh: '概览', labelEn: 'Overview', module: 'dashboard' },
  { key: 'nodes', groupKey: 'overview', labelZh: '节点', labelEn: 'Nodes', module: 'nodes' },
  { key: 'containers', groupKey: 'services', labelZh: '应用', labelEn: 'Apps', module: 'containers' },
  { key: 'websites', groupKey: 'services', labelZh: '网站', labelEn: 'Websites', module: 'websites' },
  { key: 'databases', groupKey: 'services', labelZh: '数据库', labelEn: 'Databases', module: 'databases' },
  { key: 'network', groupKey: 'infra', labelZh: '网络', labelEn: 'Network', module: 'network' },
  { key: 'files', groupKey: 'infra', labelZh: '文件', labelEn: 'Files', module: 'files' },
  { key: 'ssh', groupKey: 'infra', labelZh: '终端', labelEn: 'Terminal', module: 'terminal' },
  { key: 'hostsys', groupKey: 'infra', labelZh: '主机', labelEn: 'Host', module: 'hostsys' },
  { key: 'monitors', groupKey: 'ops', labelZh: '运维', labelEn: 'Ops', module: 'monitors' },
  { key: 'settings', groupKey: 'ops', labelZh: '设置', labelEn: 'Settings', module: 'settings' },
]

export const NAV_META_MAP: Record<string, NavItemMeta> = Object.fromEntries(NAV_META.map((i) => [i.key, i]))

export const NAV_GROUP_MAP: Record<NavGroupKey, NavGroupMeta> = Object.fromEntries(
  NAV_GROUPS.map((g) => [g.key, g]),
) as Record<NavGroupKey, NavGroupMeta>
