import { Button, Card, Chip } from '@heroui/react'
import {
  AlertTriangle,
  ArrowRight,
  Box,
  CheckCircle2,
  Database,
  Globe,
  HardDrive,
  ShieldCheck,
  Sparkles,
  Wrench,
} from 'lucide-react'
import { fmtBytes } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { navigateTo } from '../../lib/nav'
import { NavKey } from '../Shell'
import { HeroProgress } from '../UiPrimitives'

export function SimpleDashboard({
  hostname,
  uptimeText,
  cpuPct,
  memPct,
  memUsed,
  memTotal,
  diskPct,
  diskUsed,
  diskTotal,
  summary,
  isViewer,
  onNavigate,
  onAskAI,
  onSwitchGeek,
}: {
  hostname: string
  uptimeText: string
  cpuPct: number
  memPct: number
  memUsed: number
  memTotal: number
  diskPct: number
  diskUsed: number
  diskTotal: number
  summary: {
    containersRunning: number
    containersTotal: number
    sites: number
    fwOn: boolean
    crons: number
  }
  isViewer: boolean
  onNavigate: (nav: NavKey) => void
  onAskAI?: (prompt: string) => void
  onSwitchGeek: () => void
}) {
  const { t } = useI18n()

  const diskFree = Math.max(0, diskTotal - diskUsed)
  const memFree = Math.max(0, memTotal - memUsed)

  const diskWarn = diskPct >= 88
  const cpuWarn = cpuPct >= 85
  const memWarn = memPct >= 88
  const anyWarn = diskWarn || cpuWarn || memWarn

  const headline = diskWarn
    ? t('硬盘空间快满了，建议及时清理', 'Disk space is running low')
    : cpuWarn
      ? t('当前访问或计算较繁忙', 'Server CPU is currently busy')
      : memWarn
        ? t('内存使用偏紧，建议检查运行中的应用', 'Memory usage is high')
        : t('服务器运行非常稳定', 'Server is running smoothly')

  const cpuFeel =
    cpuPct < 50 ? t('很轻松', 'Relaxed') : cpuPct < 80 ? t('正常使用', 'Normal') : t('较繁忙', 'Busy')
  const memFeel =
    memPct < 70
      ? t('充裕 (剩余 {v})', 'Plenty ({v} free)', { v: fmtBytes(memFree) })
      : memPct < 88
        ? t('正常 (剩余 {v})', 'Normal ({v} free)', { v: fmtBytes(memFree) })
        : t('偏紧 (剩余 {v})', 'Tight ({v} free)', { v: fmtBytes(memFree) })
  const diskFeel =
    diskPct < 75
      ? t('充足 (剩余 {v})', 'Plenty ({v} free)', { v: fmtBytes(diskFree) })
      : diskPct < 90
        ? t('注意清理 (剩余 {v})', 'Getting full ({v} free)', { v: fmtBytes(diskFree) })
        : t('空间告急 (剩余 {v})', 'Critical ({v} free)', { v: fmtBytes(diskFree) })

  const checklist = [
    {
      done: summary.sites > 0,
      title: t('创建网站并开启 HTTPS 锁图标', 'Create website & enable HTTPS'),
      desc:
        summary.sites > 0
          ? t('已创建 {n} 个网站，可在网站列表确认是否都已绑定 SSL 证书', '{n} site(s) created — verify SSL certificates are active', { n: summary.sites })
          : t('绑定域名后一键申请免费 HTTPS 证书，访问更安全', 'Bind your domain and issue a free SSL certificate in one click'),
      cta: t('去管理网站', 'Go to Websites'),
      onClick: () => onNavigate('websites'),
    },
    {
      done: summary.fwOn,
      title: t('开启防火墙保护（放行 80/443 后）', 'Enable firewall protection'),
      desc: summary.fwOn
        ? t('主机防火墙已开启，拦截未授权端口访问', 'Host firewall is enabled and protecting unused ports')
        : t('尚未开启主机防火墙，建站后建议放行 80/443/22 再启用', 'Firewall is off — allow 80/443/22 before turning it on'),
      cta: t('去设置防火墙', 'Firewall Settings'),
      onClick: () => navigateTo('network', 'firewall'),
    },
    {
      done: summary.crons > 0,
      title: t('设置定期备份，防止误删数据', 'Schedule backups to stay safe'),
      desc:
        summary.crons > 0
          ? t('已有 {n} 条自动任务在保护你的数据', '{n} scheduled task(s) configured', { n: summary.crons })
          : t('还没配置定时备份，建议每周自动备份网站与数据库', 'No scheduled backup yet — recommended for websites and databases'),
      cta: t('去配置备份', 'Go to Backups'),
      onClick: () => onNavigate('backups'),
    },
    {
      done: false,
      title: t('修改强密码 & 开启二次验证 (2FA)', 'Strong password & 2FA'),
      desc: t('防止面板被暴力破解，强烈建议绑定手机验证器', 'Protect your panel login with TOTP two-factor authentication'),
      cta: t('安全设置', 'Security Settings'),
      onClick: () => navigateTo('settings', 'mfa'),
    },
  ]

  return (
    <div className="flex-1 min-h-0 overflow-y-auto space-y-4 pr-0.5">
      {/* Health Hero Card */}
      <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-5 sm:p-6 shadow-xs space-y-5">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="flex items-start gap-3">
            <div
              className={`w-11 h-11 rounded-2xl flex items-center justify-center shrink-0 border ${
                anyWarn
                  ? 'border-amber-500/40 bg-amber-500/10 text-amber-600 dark:text-amber-400'
                  : 'border-emerald-500/40 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400'
              }`}
            >
              {anyWarn ? <AlertTriangle className="w-5 h-5" /> : <CheckCircle2 className="w-5 h-5" />}
            </div>
            <div>
              <div className="text-[18px] sm:text-[20px] font-semibold leading-snug">{headline}</div>
              <div className="text-[13px] text-[var(--text-muted)] mt-0.5 flex flex-wrap items-center gap-2">
                <span>{hostname || t('当前服务器', 'Current Server')}</span>
                {uptimeText && (
                  <Chip size="sm" variant="soft" className="text-[11px]">
                    {t('已连续运行 {t}', 'Uptime {t}', { t: uptimeText })}
                  </Chip>
                )}
              </div>
            </div>
          </div>
          <Button size="sm" variant="outline" onPress={onSwitchGeek}>
            {t('切换到极客监控 →', 'Switch to Geek Mode →')}
          </Button>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-3 gap-4 pt-1">
          <div className="panel-surface rounded-xl p-3.5 space-y-2">
            <div className="flex items-center justify-between text-[13px]">
              <span className="font-medium">{t('处理器 (CPU)', 'CPU')}</span>
              <span className="text-[var(--text-muted)]">{cpuFeel}</span>
            </div>
            <HeroProgress value={cpuPct} ariaLabel="CPU Health" />
          </div>

          <div className="panel-surface rounded-xl p-3.5 space-y-2">
            <div className="flex items-center justify-between text-[13px]">
              <span className="font-medium">{t('运行内存', 'Memory')}</span>
              <span className="text-[var(--text-muted)]">{memFeel}</span>
            </div>
            <HeroProgress value={memPct} ariaLabel="Memory Health" />
          </div>

          <div className="panel-surface rounded-xl p-3.5 space-y-2">
            <div className="flex items-center justify-between text-[13px] gap-2">
              <span className="font-medium inline-flex items-center gap-1.5">
                <HardDrive className="w-3.5 h-3.5" />
                {t('硬盘空间', 'Storage')}
              </span>
              <span className="text-[var(--text-muted)] truncate">{diskFeel}</span>
            </div>
            <HeroProgress value={diskPct} ariaLabel="Disk Health" />
          </div>
        </div>
      </Card>

      {/* 4 Big Result-Oriented Cards */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3.5">
        <Card
          onClick={() => onNavigate('websites')}
          className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-4 sm:p-5 cursor-pointer transition-colors shadow-xs space-y-2.5"
        >
          <div className="flex items-center justify-between">
            <div className="w-10 h-10 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center">
              <Globe className="w-5 h-5" />
            </div>
            <ArrowRight className="w-4 h-4 text-[var(--text-subtle)]" />
          </div>
          <div>
            <div className="text-[15px] font-semibold">{t('建网站 / 绑域名', 'Websites & Domains')}</div>
            <div className="text-[12.5px] text-[var(--text-muted)] mt-1">
              {summary.sites > 0
                ? t('已托管 {n} 个网站，支持一键 HTTPS', '{n} site(s) hosted with one-click HTTPS', { n: summary.sites })
                : t('反向代理、静态站与免费 SSL 证书', 'Reverse proxy, static sites & free SSL')}
            </div>
          </div>
        </Card>

        <Card
          onClick={() => navigateTo('containers', 'apps')}
          className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-4 sm:p-5 cursor-pointer transition-colors shadow-xs space-y-2.5"
        >
          <div className="flex items-center justify-between">
            <div className="w-10 h-10 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center">
              <Box className="w-5 h-5" />
            </div>
            <ArrowRight className="w-4 h-4 text-[var(--text-subtle)]" />
          </div>
          <div>
            <div className="text-[15px] font-semibold">{t('装常用应用', 'App Store & Docker')}</div>
            <div className="text-[12.5px] text-[var(--text-muted)] mt-1">
              {summary.containersTotal > 0
                ? t('{r} / {t} 个应用运行中', '{r} / {t} apps running', { r: summary.containersRunning, t: summary.containersTotal })
                : t('WordPress / Halo / AList 等一键安装', 'One-click WordPress, Halo, AList & more')}
            </div>
          </div>
        </Card>

        <Card
          onClick={() => onNavigate('databases')}
          className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-4 sm:p-5 cursor-pointer transition-colors shadow-xs space-y-2.5"
        >
          <div className="flex items-center justify-between">
            <div className="w-10 h-10 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center">
              <Database className="w-5 h-5" />
            </div>
            <ArrowRight className="w-4 h-4 text-[var(--text-subtle)]" />
          </div>
          <div>
            <div className="text-[15px] font-semibold">{t('管数据库', 'Databases')}</div>
            <div className="text-[12.5px] text-[var(--text-muted)] mt-1">
              {t('MySQL / PostgreSQL / Redis 一键创建管理', 'Create & manage MySQL, PG & Redis easily')}
            </div>
          </div>
        </Card>

        <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 sm:p-5 shadow-xs flex flex-col justify-between gap-2.5">
          <div className="flex items-center justify-between">
            <div className="w-10 h-10 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center">
              <Wrench className="w-5 h-5" />
            </div>
            {!isViewer && onAskAI && (
              <Button
                size="sm"
                variant="primary"
                onPress={() =>
                  onAskAI(t('帮我用通俗易懂的话全面体检一下当前服务器状态，告诉我有没有需要处理的问题。', 'Check this server health in plain language and tell me if anything needs attention.'))
                }
              >
                <Sparkles className="w-3.5 h-3.5 mr-1" />
                {t('AI 体检', 'AI Check')}
              </Button>
            )}
          </div>
          <button
            type="button"
            onClick={() => onNavigate('tools')}
            className="text-left cursor-pointer group"
          >
            <div className="text-[15px] font-semibold group-hover:underline">{t('常用工具', 'Tools & Helpers')}</div>
            <div className="text-[12.5px] text-[var(--text-muted)] mt-1">
              {t('测速、穿透与一键常用软件安装', 'Speedtest, tunnels & handy installers')}
            </div>
          </button>
        </Card>
      </div>

      {/* Beginner Launch Checklist */}
      <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 sm:p-5 shadow-xs space-y-3">
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2 text-[14px] font-semibold">
            <ShieldCheck className="w-4 h-4" />
            <span>{t('建站上线必查清单', 'Launch Checklist')}</span>
          </div>
          <span className="text-[12px] text-[var(--text-subtle)]">
            {t('完成以下事项，网站更稳更安全', 'A few quick checks for a safe site')}
          </span>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-2 gap-2.5">
          {checklist.map((item, idx) => (
            <div
              key={idx}
              className="panel-surface rounded-xl p-3 flex items-center justify-between gap-3 border border-[var(--border)]"
            >
              <div className="min-w-0 space-y-0.5">
                <div className="flex items-center gap-2 text-[13.5px] font-medium">
                  <span
                    className={`w-2 h-2 rounded-full shrink-0 ${
                      item.done ? 'bg-emerald-500' : 'bg-amber-500/80'
                    }`}
                  />
                  <span className="truncate">{item.title}</span>
                </div>
                <div className="text-[12px] text-[var(--text-muted)] pl-4">{item.desc}</div>
              </div>
              <Button size="sm" variant="outline" className="shrink-0" onPress={item.onClick}>
                {item.cta}
              </Button>
            </div>
          ))}
        </div>
      </Card>
    </div>
  )
}
