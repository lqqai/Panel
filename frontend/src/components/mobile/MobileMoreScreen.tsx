import { useState } from 'react'
import { Button, Chip, Input } from '@heroui/react'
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
  Server,
  Settings,
  ShieldCheck,
  Sparkles,
  Store,
  TerminalSquare,
  Trash2,
} from 'lucide-react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { LOCALE_LABELS } from '../../lib/locales/messages'
import { navigateTo } from '../../lib/nav'
import {
  ServerProfile,
  addServerProfile,
  getActiveProfile,
  getActiveServerBase,
  isMobileAppLockEnabled,
  listServerProfiles,
  removeServerProfile,
  setActiveServerBase,
  setMobileAppLockEnabled,
} from '../../lib/serverProfiles'
import { NavKey } from '../Shell'
import { HeroSwitch, Modal } from '../UiPrimitives'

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
  const { lang, toggleLang, t } = useI18n()
  const [srvModal, setSrvModal] = useState(false)
  const [profiles, setProfiles] = useState<ServerProfile[]>(() => listServerProfiles())
  const [activeServer, setActiveServer] = useState(() => getActiveServerBase())
  const [srvName, setSrvName] = useState('')
  const [srvUrl, setSrvUrl] = useState('')
  const [srvEnt, setSrvEnt] = useState('')
  const [appLock, setAppLock] = useState(() => isMobileAppLockEnabled())
  const activeProf = getActiveProfile()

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
            <>
              <GroupRow
                icon={<TerminalSquare className="w-4 h-4" />}
                label={t('WebSSH 终端', 'WebSSH Terminal')}
                onClick={() => onOpenSubNav('ssh')}
              />
              <GroupRow
                icon={<Folder className="w-4 h-4" />}
                label={t('文件与图片预览', 'Files & Preview')}
                onClick={() => onOpenSubNav('files')}
              />
            </>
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
            trailing={<span className="text-[13.5px] mono">{LOCALE_LABELS[lang]}</span>}
            onClick={() => toggleLang()}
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
            icon={<Server className="w-4 h-4" />}
            label={t('多主控服务器', 'Master Servers')}
            trailing={<span className="mono text-[11px] truncate max-w-[110px]">{activeProf?.token ? t('Token 会话', 'Token') : activeServer || t('当前', 'Current')}</span>}
            onClick={() => setSrvModal(true)}
          />
          <GroupRow
            icon={<ShieldCheck className="w-4 h-4" />}
            label={t('Face ID / Passkey 应用锁', 'App Privacy Lock')}
            trailing={
              <HeroSwitch
                ariaLabel={t('切换应用锁', 'Toggle app lock')}
                checked={appLock}
                onChange={(v) => {
                  setAppLock(v)
                  setMobileAppLockEnabled(v)
                  toast(v ? t('已启用应用隐私锁', 'App lock enabled') : t('已关闭应用隐私锁', 'App lock disabled'))
                }}
              />
            }
          />
          <GroupRow
            icon={<ShieldCheck className="w-4 h-4" />}
            label={t('Passkey 与安全设置', 'Passkey & Security')}
            onClick={() => {
              navigateTo('settings', 'sec')
              onOpenSubNav('settings')
            }}
          />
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

      {srvModal && (
        <Modal title={t('切换 Panel 主控服务器', 'Switch Panel Master')} onClose={() => setSrvModal(false)} widthClass="max-w-md">
          <div className="space-y-3 text-[12px]">
            <button
              type="button"
              onClick={() => {
                setActiveServerBase('')
                setActiveServer('')
                window.location.reload()
              }}
              className={`w-full text-left px-3 py-2 rounded-xl border mono cursor-pointer ${!activeServer ? 'border-[var(--text)] bg-[var(--surface-2)] font-semibold' : 'border-[var(--border)]'}`}
            >
              {t('默认（当前域名）', 'Default (current origin)')}
            </button>
            {profiles.map((pr) => (
              <div key={pr.id} className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => {
                    setActiveServerBase(pr.url)
                    setActiveServer(pr.url)
                    window.location.reload()
                  }}
                  className={`flex-1 text-left px-3 py-2 rounded-xl border truncate mono cursor-pointer ${activeServer === pr.url ? 'border-[var(--text)] bg-[var(--surface-2)] font-semibold' : 'border-[var(--border)]'}`}
                >
                  {pr.name} · {pr.url}
                </button>
                <Button size="sm" variant="outline" isIconOnly aria-label={t('删除', 'Delete')} onPress={() => setProfiles(removeServerProfile(pr.id))}>
                  <Trash2 className="w-3.5 h-3.5" />
                </Button>
              </div>
            ))}
            <div className="space-y-2 pt-2 border-t border-[var(--border)]">
              <Input className="w-full h-8" placeholder={t('备注名称', 'Server name')} value={srvName} onChange={(e) => setSrvName(e.target.value)} />
              <Input className="mono w-full h-8" placeholder="https://panel.example.com" value={srvUrl} onChange={(e) => setSrvUrl(e.target.value)} />
              <Input className="mono w-full h-8" placeholder={t('安全入口码（可选，如 panel）', 'Entrance code (optional)')} value={srvEnt} onChange={(e) => setSrvEnt(e.target.value)} />
              <Button
                size="sm"
                variant="primary"
                fullWidth
                isDisabled={!srvUrl.trim()}
                onPress={() => {
                  setProfiles(addServerProfile(srvName, srvUrl, srvEnt))
                  setSrvName('')
                  setSrvUrl('')
                  setSrvEnt('')
                }}
              >
                {t('添加主控地址', 'Add Server')}
              </Button>
            </div>
          </div>
        </Modal>
      )}
    </div>
  )
}
