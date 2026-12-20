// Single source of truth for navigation groups, Chinese/English labels, and RBAC module keys.
export type NavGroupKey = 'overview' | 'services' | 'network' | 'host' | 'ops' | 'admin'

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
  { key: 'overview', labelZh: '概览', labelEn: 'Overview' },
  { key: 'services', labelZh: '服务', labelEn: 'Services' },
  { key: 'network', labelZh: '网络', labelEn: 'Network' },
  { key: 'host', labelZh: '主机', labelEn: 'Host' },
  { key: 'ops', labelZh: '运维', labelEn: 'Ops' },
  { key: 'admin', labelZh: '管理', labelEn: 'Admin' },
]

export const NAV_META: NavItemMeta[] = [
  { key: 'dashboard', groupKey: 'overview', labelZh: '首页', labelEn: 'Overview', module: 'dashboard' },
  { key: 'nodes', groupKey: 'overview', labelZh: '节点', labelEn: 'Nodes', module: 'nodes' },
  { key: 'containers', groupKey: 'services', labelZh: '容器', labelEn: 'Containers', module: 'containers' },
  { key: 'websites', groupKey: 'services', labelZh: '网站', labelEn: 'Websites', module: 'websites' },
  { key: 'databases', groupKey: 'services', labelZh: '数据库', labelEn: 'Databases', module: 'databases' },
  { key: 'runtimes', groupKey: 'services', labelZh: '环境', labelEn: 'Runtimes', module: 'runtimes' },
  { key: 'network', groupKey: 'network', labelZh: '网络', labelEn: 'Network', module: 'network' },
  { key: 'tools', groupKey: 'network', labelZh: '工具', labelEn: 'Tools', module: 'tools' },
  { key: 'files', groupKey: 'host', labelZh: '文件', labelEn: 'Files', module: 'files' },
  { key: 'processes', groupKey: 'host', labelZh: '进程', labelEn: 'Processes', module: 'processes' },
  { key: 'ssh', groupKey: 'host', labelZh: 'SSH', labelEn: 'SSH', module: 'terminal' },
  { key: 'disks', groupKey: 'host', labelZh: '磁盘', labelEn: 'Disks', module: 'disks' },
  { key: 'hostsys', groupKey: 'host', labelZh: '系统', labelEn: 'System', module: 'hostsys' },
  { key: 'monitors', groupKey: 'ops', labelZh: '监控', labelEn: 'Monitors', module: 'monitors' },
  { key: 'backups', groupKey: 'ops', labelZh: '备份', labelEn: 'Backups', module: 'backups' },
  { key: 'crons', groupKey: 'ops', labelZh: '计划', labelEn: 'Crons', module: 'crons' },
  { key: 'audits', groupKey: 'admin', labelZh: '审计', labelEn: 'Audits', module: 'security' },
  { key: 'settings', groupKey: 'admin', labelZh: '设置', labelEn: 'Settings', module: 'settings' },
]

export const NAV_META_MAP: Record<string, NavItemMeta> = Object.fromEntries(NAV_META.map((i) => [i.key, i]))

export const NAV_GROUP_MAP: Record<NavGroupKey, NavGroupMeta> = Object.fromEntries(
  NAV_GROUPS.map((g) => [g.key, g]),
) as Record<NavGroupKey, NavGroupMeta>
