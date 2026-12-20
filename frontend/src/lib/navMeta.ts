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
  { key: 'ops', labelZh: '运维', labelEn: 'Operations' },
  { key: 'admin', labelZh: '安全与设置', labelEn: 'Security & Settings' },
]

export const NAV_META: NavItemMeta[] = [
  { key: 'dashboard', groupKey: 'overview', labelZh: '首页', labelEn: 'Overview', module: 'dashboard' },
  { key: 'nodes', groupKey: 'overview', labelZh: '节点与资产', labelEn: 'Nodes & Assets', module: 'nodes' },
  { key: 'containers', groupKey: 'services', labelZh: '容器与应用', labelEn: 'Containers & Apps', module: 'containers' },
  { key: 'websites', groupKey: 'services', labelZh: '网站', labelEn: 'Websites', module: 'websites' },
  { key: 'databases', groupKey: 'services', labelZh: '数据库', labelEn: 'Databases', module: 'databases' },
  { key: 'runtimes', groupKey: 'services', labelZh: '运行环境与部署', labelEn: 'Runtimes & Deploy', module: 'runtimes' },
  { key: 'network', groupKey: 'network', labelZh: '网络与转发', labelEn: 'Network & Forwards', module: 'network' },
  { key: 'tools', groupKey: 'network', labelZh: '工具箱', labelEn: 'Toolbox', module: 'tools' },
  { key: 'files', groupKey: 'host', labelZh: '文件', labelEn: 'Files', module: 'files' },
  { key: 'processes', groupKey: 'host', labelZh: '进程与服务', labelEn: 'Processes & Services', module: 'processes' },
  { key: 'ssh', groupKey: 'host', labelZh: 'SSH 终端', labelEn: 'SSH Terminal', module: 'terminal' },
  { key: 'disks', groupKey: 'host', labelZh: '磁盘', labelEn: 'Disks', module: 'disks' },
  { key: 'hostsys', groupKey: 'host', labelZh: '主机系统', labelEn: 'Host System', module: 'hostsys' },
  { key: 'monitors', groupKey: 'ops', labelZh: '监控与告警', labelEn: 'Monitors & Alerts', module: 'monitors' },
  { key: 'backups', groupKey: 'ops', labelZh: '备份与恢复', labelEn: 'Backups & Restore', module: 'backups' },
  { key: 'crons', groupKey: 'ops', labelZh: '计划任务', labelEn: 'Cron Jobs', module: 'crons' },
  { key: 'audits', groupKey: 'admin', labelZh: '安全与审计', labelEn: 'Security & Audit', module: 'security' },
  { key: 'settings', groupKey: 'admin', labelZh: '系统设置', labelEn: 'Settings', module: 'settings' },
]

export const NAV_META_MAP: Record<string, NavItemMeta> = Object.fromEntries(NAV_META.map((i) => [i.key, i]))

export const NAV_GROUP_MAP: Record<NavGroupKey, NavGroupMeta> = Object.fromEntries(
  NAV_GROUPS.map((g) => [g.key, g]),
) as Record<NavGroupKey, NavGroupMeta>
