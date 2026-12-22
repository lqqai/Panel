import React from 'react'
import { Chip } from '@heroui/react'
import {
  Archive,
  CalendarClock,
  ChevronRight,
  Database,
  Folder,
  Info,
  Languages,
  LogOut,
  Moon,
  Network,
  Settings,
  ShieldCheck,
  Sparkles,
  Store,
} from 'lucide-react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { navigateTo } from '../../lib/nav'
import { NavKey } from '../Shell'
import { HeroSwitch } from '../UiPrimitives'

function GroupRow({
  icon,
  label,
  trailing,
  danger,
  onClick,
}: {
  icon: React.ReactNode
  label: string
  trailing?: React.ReactNode
  danger?: boolean
  onClick?: () => void
}) {
  const cls = `w-full min-h-[52px] px-4 py-2.5 flex items-center justify-between gap-3 text-left ${
    onClick ? 'cursor-pointer active:bg-[var(--surface-hover)] transition-colors' : ''
  } ${danger ? 'text-red-600 dark:text-red-400' : 'text-[var(--text)]'}`

  const inner = (
    <>
      <span className="flex items-center gap-3 min-w-0">
        <span className={`w-8 h-8 rounded-lg flex items-center justify-center shrink-0 ${danger ? 'bg-red-500/10' : 'bg-[var(--surface-2)] text-[var(--text-muted)]'}`}>
          {icon}
        </span>
        <span className="text-[15px] font-medium truncate">{label}</span>
      </span>
      <span className="flex items-center gap-1.5 shrink-0 text-[var(--text-subtle)]">
        {trailing}
        {onClick && !danger && <ChevronRight className="w-4 h-4" />}
      </span>
    </>
  )

  if (!onClick) return <div className={cls}>{inner}</div>
  return (
    <button type="button" onClick={onClick} className={cls}>
      {inner}
    </button>
  )
}

export function MobileMoreScreen({
  username,
  isViewer,
  skin,
  onToggleSkin,
  version,
  hasUpdate,
  onOpenSubNav,
  onLogout,
  toast,
}: {
  username: string
  isViewer: boolean
  skin: 'white' | 'black'
  onToggleSkin: (next: 'white' | 'black') => void
  version: string
  hasUpdate: boolean
  onOpenSubNav: (nav: NavKey) => void
  onLogout: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { lang, setLang, t } = useI18n()

  return (
    <div className="space-y-5 pb-6">
      {/* User Summary Card */}
      <div className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] p-4 flex items-center gap-3.5">
        <span className="w-12 h-12 rounded-full bg-[var(--accent-bg)] text-[var(--accent-fg)] text-[18px] font-semibold flex items-center justify-center uppercase shrink-0">
          {(username || 'A').slice(0, 1)}
        </span>
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2">
            <span className="text-[16px] font-semibold truncate">{username}</span>
            <Chip size="sm" variant="soft" className="h-5 text-[10.5px] mono">
              {isViewer ? t('只读', 'VIEWER') : 'ADMIN'}
            </Chip>
          </div>
          <div className="text-[12px] mono text-[var(--text-subtle)] mt-0.5">
            Panel {version}
            {hasUpdate ? ` · ${t('有新版本', 'Update available')}` : ''}
          </div>
        </div>
      </div>

      {/* Lightweight Mobile Tool Shortcuts */}
      <section className="space-y-1.5">
        <div className="px-2 text-[12px] font-medium text-[var(--text-subtle)] uppercase tracking-wider">
          {t('常用工具', 'Tools')}
        </div>
        <div className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] divide-y divide-[var(--border)] overflow-hidden">
          <GroupRow
            icon={<Store className="w-4 h-4" />}
            label={t('应用商店', 'App Store')}
            onClick={() => {
              navigateTo('containers', 'apps')
              onOpenSubNav('containers')
            }}
          />
          <GroupRow
            icon={<Database className="w-4 h-4" />}
            label={t('数据库', 'Databases')}
            onClick={() => onOpenSubNav('databases')}
          />
          {!isViewer && (
            <GroupRow
              icon={<Folder className="w-4 h-4" />}
              label={t('文件与图片预览', 'Files & Preview')}
              onClick={() => onOpenSubNav('files')}
            />
          )}
          <GroupRow
            icon={<Network className="w-4 h-4" />}
            label={t('网络与穿透工具', 'Network & Tools')}
            onClick={() => {
              navigateTo('network', 'tools')
              onOpenSubNav('network')
            }}
          />
          <GroupRow
            icon={<Archive className="w-4 h-4" />}
            label={t('备份快照', 'Backups')}
            onClick={() => {
              navigateTo('monitors', 'backups')
              onOpenSubNav('monitors')
            }}
          />
          {!isViewer && (
            <GroupRow
              icon={<CalendarClock className="w-4 h-4" />}
              label={t('计划任务', 'Cron Jobs')}
              onClick={() => {
                navigateTo('monitors', 'crons')
                onOpenSubNav('monitors')
              }}
            />
          )}
          <GroupRow
            icon={<ShieldCheck className="w-4 h-4" />}
            label={t('安全与审计', 'Security & Audits')}
            onClick={() => {
              navigateTo('monitors', 'security')
              onOpenSubNav('monitors')
            }}
          />
        </div>
      </section>

      {/* Appearance & Preferences */}
      <section className="space-y-1.5">
        <div className="px-2 text-[12px] font-medium text-[var(--text-subtle)] uppercase tracking-wider">
          {t('偏好设置', 'Preferences')}
        </div>
        <div className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] divide-y divide-[var(--border)] overflow-hidden">
          <GroupRow
            icon={<Moon className="w-4 h-4" />}
            label={t('深色模式', 'Dark Mode')}
            trailing={
              <HeroSwitch
                ariaLabel={t('切换深色模式', 'Toggle dark mode')}
                checked={skin === 'black'}
                onChange={(v) => onToggleSkin(v ? 'black' : 'white')}
              />
            }
          />
          <GroupRow
            icon={<Languages className="w-4 h-4" />}
            label={t('界面语言', 'Language')}
            trailing={<span className="text-[13.5px] mono">{lang === 'zh' ? '中文' : 'English'}</span>}
            onClick={() => setLang(lang === 'zh' ? 'en' : 'zh')}
          />
          {!isViewer && (
            <GroupRow
              icon={<Sparkles className="w-4 h-4" />}
              label={t('一键开启推荐告警', 'Apply Alert Preset')}
              onClick={async () => {
                await api('/api/v1/monitors/alerts/apply-preset', { method: 'POST', nodeId: 'local' })
                toast(t('已开启推荐告警套装', 'Recommended alert preset enabled'))
              }}
            />
          )}
        </div>
      </section>

      {/* Account & System */}
      <section className="space-y-1.5">
        <div className="px-2 text-[12px] font-medium text-[var(--text-subtle)] uppercase tracking-wider">
          {t('系统与账号', 'System & Account')}
        </div>
        <div className="rounded-2xl bg-[var(--bg-elevated)] border border-[var(--border)] divide-y divide-[var(--border)] overflow-hidden">
          <GroupRow
            icon={<ShieldCheck className="w-4 h-4" />}
            label={t('AI 接口与安全设置', 'AI & Security Settings')}
            onClick={() => {
              navigateTo('settings', 'ai')
              onOpenSubNav('settings')
            }}
          />
          {!isViewer && (
            <GroupRow
              icon={<Info className="w-4 h-4" />}
              label={t('版本与在线更新', 'Version & Updates')}
              trailing={
                <span className="inline-flex items-center gap-1.5 mono text-[12.5px]">
                  {version}
                  {hasUpdate && <span className="w-2 h-2 rounded-full bg-amber-500" />}
                </span>
              }
              onClick={() => {
                navigateTo('settings', 'about')
                onOpenSubNav('settings')
              }}
            />
          )}
          <GroupRow
            icon={<Settings className="w-4 h-4" />}
            label={t('完整设置', 'All Settings')}
            onClick={() => onOpenSubNav('settings')}
          />
          <GroupRow
            icon={<LogOut className="w-4 h-4" />}
            label={t('退出登录', 'Sign Out')}
            danger
            onClick={onLogout}
          />
        </div>
      </section>
    </div>
  )
}
