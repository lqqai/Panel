import React from 'react'
import { Button, Card, Chip, Input, Label } from '@heroui/react'
import {
  Copy,
  Download,
  ExternalLink,
  Play,
  RefreshCw,
  RotateCw,
  ScrollText,
  Square,
  Trash2,
  Upload,
} from 'lucide-react'
import { copyText, fmtBps, fmtBytes } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import type { ToolsCatalog, ToolsStatus } from '../../views/tools/types'
import { AutoScrollPre, HeroCheckbox, HeroSelect, Modal, StatusDot } from '../UiPrimitives'

export interface PtStackModalsProps {
  t: ReturnType<typeof useI18n>['t']
  isViewer: boolean
  webHost: string
  status: ToolsStatus | null
  catalog: ToolsCatalog | null
  detailTarget: 'qb' | 'vertex' | 'emby' | 'qmediasync' | null
  setDetailTarget: (v: 'qb' | 'vertex' | 'emby' | 'qmediasync' | null) => void
  copyToolPassword: (tool: 'qb' | 'vertex') => void
  actionTool: (tool: 'qb' | 'vertex', act: 'start' | 'stop' | 'restart') => void
  openQBModal: (reconfig?: boolean) => void
  openVertexModal: (reconfig?: boolean) => void
  openLogs: (target: string) => void
  setPurgeData: (v: boolean) => void
  setUninstallTarget: (v: 'qb' | 'vertex' | null) => void
  qbModalOpen: boolean
  setQbModalOpen: (v: boolean) => void
  submitQBInstall: (e: React.FormEvent) => void
  qbVer: string
  syncModalQB: (v: string) => void
  qbVersionOptions: { value: string; label: string }[]
  ltVer: string
  setLtVer: (v: string) => void
  ltOptionsFor: (v: string) => { value: string; label: string }[]
  qbWebPort: string
  setQbWebPort: (v: string) => void
  qbInPort: string
  setQbInPort: (v: string) => void
  qbUser: string
  setQbUser: (v: string) => void
  qbPass: string
  setQbPass: (v: string) => void
  qbDownloadDir: string
  setQbDownloadDir: (v: string) => void
  qbCacheMiB: string
  setQbCacheMiB: (v: string) => void
  defaultCacheForHost: () => string
  qbTuningProfile: string
  setQbTuningProfile: (v: string) => void
  qbTuningProfileOptions: { value: string; label: string }[]
  qbApplySysTuning: boolean
  setQbApplySysTuning: (v: boolean) => void
  submitting: boolean
  vModalOpen: boolean
  setVModalOpen: (v: boolean) => void
  submitVertexInstall: (e: React.FormEvent) => void
  vName: string
  setVName: (v: string) => void
  vImage: string
  setVImage: (v: string) => void
  vPort: string
  setVPort: (v: string) => void
  vDataDir: string
  setVDataDir: (v: string) => void
  vUser: string
  setVUser: (v: string) => void
  vPass: string
  setVPass: (v: string) => void
  vTZ: string
  setVTZ: (v: string) => void
  vRestoreURL: string
  setVRestoreURL: (v: string) => void
  vRestorePass: string
  setVRestorePass: (v: string) => void
  vPurgeData: boolean
  setVPurgeData: (v: boolean) => void
  stackOpen: boolean
  setStackOpen: (v: boolean) => void
  submitStackInstall: (e: React.FormEvent) => void
  stackQB: boolean
  setStackQB: (v: boolean) => void
  stackVertex: boolean
  setStackVertex: (v: boolean) => void
  stackVertexPurgeData: boolean
  setStackVertexPurgeData: (v: boolean) => void
  stackQBVer: string
  syncStackQB: (v: string) => void
  stackLTVer: string
  setStackLTVer: (v: string) => void
  stackSharedPass: string
  setStackSharedPass: (v: string) => void
  stackApplySysTuning: boolean
  setStackApplySysTuning: (v: boolean) => void
  logsTarget: string | null
  setLogsTarget: (v: string | null) => void
  logsText: string
  logsLoading: boolean
  uninstallTarget: 'qb' | 'vertex' | null
  purgeData: boolean
  confirmUninstall: () => void
  toast: (m: string, err?: boolean) => void
}

export function PtStackModals(p: PtStackModalsProps) {
  const { t, isViewer, webHost, status, catalog } = p
  const qb = status?.qbittorrent
  const vx = status?.vertex

  return (
    <>
      {p.detailTarget === 'qb' && qb && (
        <Modal title="qBittorrent" onClose={() => p.setDetailTarget(null)} widthClass="max-w-xl">
          <div className="space-y-3.5">
            <div className="flex flex-wrap items-center justify-between gap-2 p-2.5 rounded-xl bg-[var(--surface-2)] border border-[var(--border)]">
              <div className="flex flex-wrap items-center gap-2 min-w-0">
                <Chip size="sm" variant="soft" color={qb.running ? 'success' : 'warning'} className="mono gap-1.5">
                  <StatusDot ok={qb.running} warn={!qb.running} />
                  <span>{qb.running ? t('运行中', 'Running') : t('已停止', 'Stopped')}</span>
                </Chip>
                <a
                  href={`http://${webHost}:${qb.web_port || 8080}`}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="mono text-[12px] font-medium inline-flex items-center gap-1 hover:underline truncate"
                >
                  <span>http://{webHost}:{qb.web_port || 8080}</span>
                  <ExternalLink className="w-3 h-3 shrink-0" />
                </a>
                <Chip size="sm" variant="soft" color={qb.api_ok ? 'success' : 'default'} className="mono">
                  {qb.api_ok ? 'API OK' : t('API 未连接', 'API Offline')}
                </Chip>
              </div>
              {!isViewer && qb.has_password && (
                <Button size="sm" variant="outline" onPress={() => p.copyToolPassword('qb')}>
                  <Copy className="w-3 h-3" />
                  {t('复制密码', 'Copy Password')}
                </Button>
              )}
            </div>

            <div className="grid grid-cols-2 gap-2.5">
              <Card className="p-3 bg-[var(--surface-2)]/60 border border-[var(--border)] rounded-xl shadow-none gap-1">
                <div className="flex items-center justify-between text-[11px] text-[var(--text-muted)]">
                  <span>{t('下载速度', 'Download Speed')}</span>
                  <Download className="w-3.5 h-3.5" />
                </div>
                <div className="mono text-[15px] font-semibold">{fmtBps(qb.dl_speed)}</div>
                <div className="mono text-[11px] text-[var(--text-subtle)]">{t('累计', 'Total')}: {fmtBytes(qb.dl_total)}</div>
              </Card>
              <Card className="p-3 bg-[var(--surface-2)]/60 border border-[var(--border)] rounded-xl shadow-none gap-1">
                <div className="flex items-center justify-between text-[11px] text-[var(--text-muted)]">
                  <span>{t('上传速度', 'Upload Speed')}</span>
                  <Upload className="w-3.5 h-3.5" />
                </div>
                <div className="mono text-[15px] font-semibold">{fmtBps(qb.up_speed)}</div>
                <div className="mono text-[11px] text-[var(--text-subtle)]">{t('累计', 'Total')}: {fmtBytes(qb.up_total)}</div>
              </Card>
              <Card className="p-3 bg-[var(--surface-2)]/60 border border-[var(--border)] rounded-xl shadow-none gap-1">
                <div className="text-[11px] text-[var(--text-muted)]">{t('种子任务', 'Torrents')}</div>
                <div className="mono text-[15px] font-semibold">{qb.torrents_seeding} / {qb.torrents_downloading} / {qb.torrents_total}</div>
                <div className="mono text-[11px] text-[var(--text-subtle)]">{t('做种 / 下载 / 总数', 'Seed / DL / Total')} · DHT {qb.dht_nodes}</div>
              </Card>
              <Card className="p-3 bg-[var(--surface-2)]/60 border border-[var(--border)] rounded-xl shadow-none gap-1">
                <div className="text-[11px] text-[var(--text-muted)]">{t('资源占用', 'Resource Usage')}</div>
                <div className="mono text-[15px] font-semibold">{qb.cpu_pct.toFixed(1)}% · {fmtBytes(qb.mem_bytes)}</div>
                <div className="mono text-[11px] text-[var(--text-subtle)]">PID {qb.pid || '-'} · {qb.uptime || '-'}</div>
              </Card>
            </div>

            <div className="rounded-xl border border-[var(--border)] divide-y divide-[var(--border)] text-[12px]">
              <div className="px-3 py-2 flex items-center justify-between gap-2">
                <span className="text-[var(--text-muted)]">{t('版本 / libtorrent', 'Version / libtorrent')}</span>
                <span className="mono">v{qb.version || qb.detected_version} · {qb.libtorrent_version}</span>
              </div>
              <div className="px-3 py-2 flex items-center justify-between gap-2">
                <span className="text-[var(--text-muted)]">{t('用户名 / 连接状态', 'Username / Connection')}</span>
                <span className="mono">{qb.username || 'admin'} · {qb.connection_status || qb.service_state}</span>
              </div>
              <div className="px-3 py-2 flex items-center justify-between gap-2">
                <span className="text-[var(--text-muted)]">{t('WebUI / 入站端口', 'WebUI / Incoming Port')}</span>
                <span className="mono">{qb.web_port} / {qb.incoming_port}</span>
              </div>
              <div className="px-3 py-2 flex items-center justify-between gap-2">
                <span className="text-[var(--text-muted)]">{t('下载目录 / 缓存上限', 'Save Path / Cache Limit')}</span>
                <span className="mono truncate max-w-[65%]">{qb.download_dir} · {qb.cache_mib} MiB</span>
              </div>
              <div className="px-3 py-2 flex items-center justify-between gap-2">
                <span className="text-[var(--text-muted)]">{t('Seedbox 调优档位 / 系统内核', 'Seedbox Profile / Sysctl')}</span>
                <span className="mono truncate max-w-[65%]">
                  {qb.resolved_profile || qb.tuning_profile || 'legacy'} · {qb.system_tuned ? t('已应用内核与磁盘调优', 'System tuned') : t('未应用系统调优', 'Not tuned')}
                </span>
              </div>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
              <div className="flex flex-wrap items-center gap-1.5">
                {!isViewer && (
                  <>
                    {qb.running ? (
                      <Button size="sm" variant="outline" onPress={() => p.actionTool('qb', 'stop')}>
                        <Square className="w-3.5 h-3.5" />{t('停止', 'Stop')}
                      </Button>
                    ) : (
                      <Button size="sm" variant="primary" onPress={() => p.actionTool('qb', 'start')}>
                        <Play className="w-3.5 h-3.5" />{t('启动', 'Start')}
                      </Button>
                    )}
                    <Button size="sm" variant="outline" onPress={() => p.actionTool('qb', 'restart')}>
                      <RotateCw className="w-3.5 h-3.5" />{t('重启', 'Restart')}
                    </Button>
                    <Button size="sm" variant="outline" onPress={() => p.openQBModal(true)}>
                      <RefreshCw className="w-3.5 h-3.5" />{t('切换版本 / 重配', 'Version / Reconfigure')}
                    </Button>
                  </>
                )}
                <Button size="sm" variant="outline" onPress={() => p.openLogs('qb')}>
                  <ScrollText className="w-3.5 h-3.5" />{t('日志', 'Logs')}
                </Button>
              </div>
              {!isViewer && (
                <Button size="sm" variant="danger" onPress={() => { p.setPurgeData(false); p.setUninstallTarget('qb') }}>
                  <Trash2 className="w-3.5 h-3.5" />{t('卸载', 'Uninstall')}
                </Button>
              )}
            </div>
          </div>
        </Modal>
      )}

      {p.detailTarget === 'vertex' && vx && (
        <Modal title="Vertex" onClose={() => p.setDetailTarget(null)} widthClass="max-w-xl">
          <div className="space-y-3.5">
            <div className="flex flex-wrap items-center justify-between gap-2 p-2.5 rounded-xl bg-[var(--surface-2)] border border-[var(--border)]">
              <div className="flex flex-wrap items-center gap-2 min-w-0">
                <Chip size="sm" variant="soft" color={vx.container_state === 'restarting' ? 'warning' : vx.running ? 'success' : 'warning'} className="mono gap-1.5">
                  <StatusDot ok={vx.running && vx.container_state !== 'restarting'} warn={!vx.running || vx.container_state === 'restarting'} />
                  <span>{vx.container_state === 'restarting' ? t('重启中', 'Restarting') : vx.running ? t('运行中', 'Running') : t('已停止', 'Stopped')}</span>
                </Chip>
                <a href={`http://${webHost}:${vx.port || 3000}`} target="_blank" rel="noopener noreferrer" className="mono text-[12px] font-medium inline-flex items-center gap-1 hover:underline truncate">
                  <span>http://{webHost}:{vx.port || 3000}</span>
                  <ExternalLink className="w-3 h-3 shrink-0" />
                </a>
                <Chip size="sm" variant="soft" color={vx.http_ok ? 'success' : 'default'} className="mono">
                  {vx.http_ok ? `HTTP ${vx.http_status}` : t('HTTP 未就绪', 'HTTP Unreachable')}
                </Chip>
              </div>
              {!isViewer && vx.has_password && (
                <Button size="sm" variant="outline" onPress={() => p.copyToolPassword('vertex')}>
                  <Copy className="w-3 h-3" />{t('复制密码', 'Copy Password')}
                </Button>
              )}
            </div>

            <div className="grid grid-cols-2 gap-2.5">
              <Card className="p-3 bg-[var(--surface-2)]/60 border border-[var(--border)] rounded-xl shadow-none gap-1">
                <div className="text-[11px] text-[var(--text-muted)]">{t('容器状态', 'Container State')}</div>
                <div className="mono text-[15px] font-semibold">{vx.container_state || '-'}</div>
                <div className="mono text-[11px] text-[var(--text-subtle)] truncate">{vx.container_name}</div>
              </Card>
              <Card className="p-3 bg-[var(--surface-2)]/60 border border-[var(--border)] rounded-xl shadow-none gap-1">
                <div className="text-[11px] text-[var(--text-muted)]">{t('HTTP 探活', 'HTTP Probe')}</div>
                <div className="mono text-[15px] font-semibold">{vx.http_ok ? `OK (${vx.http_status})` : t('未响应', 'No Response')}</div>
                <div className="mono text-[11px] text-[var(--text-subtle)]">127.0.0.1:{vx.port}</div>
              </Card>
              <Card className="p-3 bg-[var(--surface-2)]/60 border border-[var(--border)] rounded-xl shadow-none gap-1">
                <div className="text-[11px] text-[var(--text-muted)]">{t('CPU 占用', 'CPU Usage')}</div>
                <div className="mono text-[15px] font-semibold">{vx.cpu_pct.toFixed(2)}%</div>
              </Card>
              <Card className="p-3 bg-[var(--surface-2)]/60 border border-[var(--border)] rounded-xl shadow-none gap-1">
                <div className="text-[11px] text-[var(--text-muted)]">{t('内存占用', 'Memory Usage')}</div>
                <div className="mono text-[15px] font-semibold">{fmtBytes(vx.mem_bytes)}</div>
                <div className="mono text-[11px] text-[var(--text-subtle)] truncate">{vx.mem_usage_text || '-'}</div>
              </Card>
            </div>

            <div className="rounded-xl border border-[var(--border)] divide-y divide-[var(--border)] text-[12px]">
              <div className="px-3 py-2 flex items-center justify-between gap-2">
                <span className="text-[var(--text-muted)]">{t('Docker 镜像', 'Docker Image')}</span>
                <span className="mono">{vx.image}</span>
              </div>
              <div className="px-3 py-2 flex items-center justify-between gap-2">
                <span className="text-[var(--text-muted)]">{t('登录账号 / 时区', 'Username / TZ')}</span>
                <span className="mono">{vx.username || 'admin'} · {vx.tz || 'Asia/Shanghai'}</span>
              </div>
              <div className="px-3 py-2 flex items-center justify-between gap-2">
                <span className="text-[var(--text-muted)]">{t('数据持久化目录', 'Data Directory')}</span>
                <span className="mono truncate max-w-[65%]">{vx.data_dir}</span>
              </div>
              {qb?.installed && (
                <div className="px-3 py-2 flex items-center justify-between gap-2">
                  <span className="text-[var(--text-muted)]">{t('容器内连 qBittorrent', 'Internal qB URL')}</span>
                  <button
                    type="button"
                    onClick={async () => {
                      await copyText(`http://host.docker.internal:${qb.web_port || 8080}`)
                      p.toast(t('已复制下载器内网地址', 'Copied downloader URL'))
                    }}
                    className="mono text-[11px] inline-flex items-center gap-1 hover:underline cursor-pointer"
                  >
                    <span>http://host.docker.internal:{qb.web_port || 8080}</span>
                    <Copy className="w-3 h-3" />
                  </button>
                </div>
              )}
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
              <div className="flex flex-wrap items-center gap-1.5">
                {!isViewer && (
                  <>
                    {vx.running ? (
                      <Button size="sm" variant="outline" onPress={() => p.actionTool('vertex', 'stop')}>
                        <Square className="w-3.5 h-3.5" />{t('停止', 'Stop')}
                      </Button>
                    ) : (
                      <Button size="sm" variant="primary" onPress={() => p.actionTool('vertex', 'start')}>
                        <Play className="w-3.5 h-3.5" />{t('启动', 'Start')}
                      </Button>
                    )}
                    <Button size="sm" variant="outline" onPress={() => p.actionTool('vertex', 'restart')}>
                      <RotateCw className="w-3.5 h-3.5" />{t('重启', 'Restart')}
                    </Button>
                    <Button size="sm" variant="outline" onPress={() => p.openVertexModal(true)}>
                      <RefreshCw className="w-3.5 h-3.5" />{t('重配 / 恢复备份', 'Reconfigure / Restore')}
                    </Button>
                  </>
                )}
                <Button size="sm" variant="outline" onPress={() => p.openLogs('vertex')}>
                  <ScrollText className="w-3.5 h-3.5" />{t('日志', 'Logs')}
                </Button>
              </div>
              {!isViewer && (
                <Button size="sm" variant="danger" onPress={() => { p.setPurgeData(false); p.setUninstallTarget('vertex') }}>
                  <Trash2 className="w-3.5 h-3.5" />{t('卸载', 'Uninstall')}
                </Button>
              )}
            </div>
          </div>
        </Modal>
      )}

      {p.qbModalOpen && (
        <Modal
          title={qb?.installed ? t('切换 qBittorrent 版本 / 重配', 'Switch qBittorrent Version / Reconfigure') : t('部署 qBittorrent', 'Deploy qBittorrent')}
          onClose={() => p.setQbModalOpen(false)}
          widthClass="max-w-lg"
        >
          <form onSubmit={p.submitQBInstall} className="space-y-3">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1">
                <Label className="text-[11px] text-[var(--text-muted)]">{t('qBittorrent 版本', 'qBittorrent Version')}</Label>
                <HeroSelect value={p.qbVer} onChange={p.syncModalQB} options={p.qbVersionOptions} className="w-full" />
              </div>
              <div className="space-y-1">
                <Label className="text-[11px] text-[var(--text-muted)]">{t('libtorrent 版本', 'libtorrent Version')}</Label>
                <HeroSelect value={p.ltVer} onChange={p.setLtVer} options={p.ltOptionsFor(p.qbVer)} className="w-full" />
              </div>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1">
                <Label className="text-[11px] text-[var(--text-muted)]">{t('WebUI 端口', 'WebUI Port')}</Label>
                <Input className="w-full mono" type="number" min={1024} max={65535} value={p.qbWebPort} onChange={(e) => p.setQbWebPort(e.target.value)} />
              </div>
              <div className="space-y-1">
                <Label className="text-[11px] text-[var(--text-muted)]">{t('BT 入站端口', 'Incoming Port')}</Label>
                <Input className="w-full mono" type="number" min={1024} max={65535} value={p.qbInPort} onChange={(e) => p.setQbInPort(e.target.value)} />
              </div>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1">
                <Label className="text-[11px] text-[var(--text-muted)]">{t('WebUI 用户名', 'Username')}</Label>
                <Input className="w-full mono" value={p.qbUser} onChange={(e) => p.setQbUser(e.target.value)} />
              </div>
              <div className="space-y-1">
                <Label className="text-[11px] text-[var(--text-muted)]">{t('WebUI 密码 (留空保持或自动生成)', 'Password (blank = keep/auto)')}</Label>
                <Input className="w-full mono" type="password" placeholder={t('留空自动生成随机密码', 'Leave empty to keep or auto-generate')} value={p.qbPass} onChange={(e) => p.setQbPass(e.target.value)} />
              </div>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1">
                <Label className="text-[11px] text-[var(--text-muted)]">{t('默认下载目录', 'Download Directory')}</Label>
                <Input className="w-full mono" value={p.qbDownloadDir} onChange={(e) => p.setQbDownloadDir(e.target.value)} />
              </div>
              <div className="space-y-1">
                <Label className="text-[11px] text-[var(--text-muted)]">
                  {status?.total_mem_mib
                    ? t('内存缓存 MiB (宿主机 {mem} GiB，推荐 {rec} MiB)', 'Cache MiB ({mem} GiB RAM, rec {rec} MiB)', {
                        mem: (status.total_mem_mib / 1024).toFixed(0),
                        rec: p.defaultCacheForHost(),
                      })
                    : t('内存缓存 (MiB, 建议 ≤ 1/4 内存)', 'Cache (MiB, <= 1/4 RAM)')}
                </Label>
                <Input className="w-full mono" type="number" min={16} max={65536} value={p.qbCacheMiB} onChange={(e) => p.setQbCacheMiB(e.target.value)} />
              </div>
            </div>
            <div className="space-y-1">
              <Label className="text-[11px] text-[var(--text-muted)]">{t('Seedbox 调优档位 (存储 / 带宽 · Dedicated-Seedbox)', 'Seedbox Tuning Profile (Storage / Link)')}</Label>
              <HeroSelect value={p.qbTuningProfile} onChange={p.setQbTuningProfile} options={p.qbTuningProfileOptions} className="w-full" />
              {status?.detected_storage && (
                <p className="text-[10px] text-[var(--text-subtle)]">
                  {t('当前检测：{storage} / {link} Mbps；将自动写入异步 I/O、发送缓冲、磁盘队列、关闭排队及 WebUI 子网白名单 (127.0.0.1/32, 172.16.0.0/12)。',
                    'Detected: {storage} / {link} Mbps. Writes AsyncIO, send buffers, disk queue, disables queueing, and sets WebUI subnet whitelist.',
                    { storage: status.detected_storage.toUpperCase(), link: status.detected_link_mbps || 1000 },
                  )}
                </p>
              )}
            </div>
            <div className="panel-surface rounded-xl p-2.5 space-y-1 text-[11px]">
              <HeroCheckbox checked={p.qbApplySysTuning} onChange={p.setQbApplySysTuning} label={t('应用 Seedbox 内核与磁盘调度调优 (vm.dirty_*、磁盘 I/O 调度器、TCP/BBR)', 'Apply Seedbox kernel & disk scheduler tuning (vm.dirty_*, scheduler, TCP/BBR)')} />
              <p className="text-[10px] text-[var(--text-subtle)] pl-6 leading-relaxed">
                {t('写入 /etc/sysctl.d/99-panel-seedbox.conf 并按盘优化调度器（HDD: mq-deadline / SSD: kyber / NVMe: none）及 udev 持久化规则，避免高速刷流脏页回写卡死 WebUI。',
                  'Writes /etc/sysctl.d/99-panel-seedbox.conf and sets disk I/O scheduler (HDD mq-deadline / SSD kyber / NVMe none) with persistent udev rules.')}
              </p>
            </div>
            <div className="flex justify-end gap-2 pt-2">
              <Button size="sm" variant="outline" onPress={() => p.setQbModalOpen(false)}>{t('取消', 'Cancel')}</Button>
              <Button size="sm" variant="primary" type="submit" isDisabled={p.submitting}>{t('确认部署', 'Deploy')}</Button>
            </div>
          </form>
        </Modal>
      )}

      {p.vModalOpen && (
        <Modal title={t('部署 Vertex 容器', 'Deploy Vertex Container')} onClose={() => p.setVModalOpen(false)} widthClass="max-w-lg">
          <form onSubmit={p.submitVertexInstall} className="space-y-3">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1">
                <Label className="text-[11px] text-[var(--text-muted)]">{t('容器名称', 'Container Name')}</Label>
                <Input className="w-full mono" value={p.vName} onChange={(e) => p.setVName(e.target.value)} />
              </div>
              <div className="space-y-1">
                <Label className="text-[11px] text-[var(--text-muted)]">{t('Docker 镜像', 'Docker Image')}</Label>
                <Input className="w-full mono" value={p.vImage} onChange={(e) => p.setVImage(e.target.value)} />
              </div>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1">
                <Label className="text-[11px] text-[var(--text-muted)]">{t('WebUI 端口', 'WebUI Port')}</Label>
                <Input className="w-full mono" type="number" min={1024} max={65535} value={p.vPort} onChange={(e) => p.setVPort(e.target.value)} />
              </div>
              <div className="space-y-1">
                <Label className="text-[11px] text-[var(--text-muted)]">{t('宿主机数据目录', 'Host Data Directory')}</Label>
                <Input className="w-full mono" value={p.vDataDir} onChange={(e) => p.setVDataDir(e.target.value)} />
              </div>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1">
                <Label className="text-[11px] text-[var(--text-muted)]">{t('管理员用户名', 'Username')}</Label>
                <Input className="w-full mono" value={p.vUser} onChange={(e) => p.setVUser(e.target.value)} />
              </div>
              <div className="space-y-1">
                <Label className="text-[11px] text-[var(--text-muted)]">{t('管理员密码 (留空自动生成)', 'Password (blank = keep/auto)')}</Label>
                <Input className="w-full mono" type="password" placeholder={t('留空自动生成随机密码', 'Leave empty to keep or auto-generate')} value={p.vPass} onChange={(e) => p.setVPass(e.target.value)} />
              </div>
            </div>
            <div className="space-y-1">
              <Label className="text-[11px] text-[var(--text-muted)]">{t('时区 (TZ)', 'Timezone (TZ)')}</Label>
              <Input className="w-full mono" value={p.vTZ} onChange={(e) => p.setVTZ(e.target.value)} />
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div className="space-y-1">
                <Label className="text-[11px] text-[var(--text-muted)]">{t('可选: data.zip 恢复 URL', 'Optional: data.zip Restore URL')}</Label>
                <Input className="w-full mono" placeholder="https://example.com/data.zip" value={p.vRestoreURL} onChange={(e) => p.setVRestoreURL(e.target.value)} />
              </div>
              <div className="space-y-1">
                <Label className="text-[11px] text-[var(--text-muted)]">{t('可选: 压缩包解压密码', 'Optional: Zip Password')}</Label>
                <Input className="w-full mono" type="password" value={p.vRestorePass} onChange={(e) => p.setVRestorePass(e.target.value)} />
              </div>
            </div>
            <div className="p-2.5 rounded-xl bg-amber-500/10 border border-amber-500/30 text-[11px]">
              <HeroCheckbox checked={p.vPurgeData} onChange={p.setVPurgeData} label={t('部署前清空 Vertex 数据目录 ({dir}) 下的所有数据文件（若填写了 data.zip 将在清空后恢复）', 'Purge all files in Vertex data dir ({dir}) before deploying (restore zip extracts after)', { dir: p.vDataDir.trim() || '/opt/vertex' })} />
            </div>
            <div className="flex justify-end gap-2 pt-2">
              <Button size="sm" variant="outline" onPress={() => p.setVModalOpen(false)}>{t('取消', 'Cancel')}</Button>
              <Button size="sm" variant={p.vPurgeData ? 'danger' : 'primary'} type="submit" isDisabled={p.submitting}>{p.vPurgeData ? t('清空数据并重装', 'Purge & Reinstall') : t('确认部署', 'Deploy')}</Button>
            </div>
          </form>
        </Modal>
      )}

      {p.stackOpen && (
        <Modal title={t('一键部署 · 懒人PT工具包', 'Deploy Lazy PT Toolkit')} onClose={() => p.setStackOpen(false)} widthClass="max-w-md">
          <form onSubmit={p.submitStackInstall} className="space-y-3.5">
            <div className="space-y-2 p-3 rounded-xl bg-[var(--surface-2)] border border-[var(--border)]">
              <HeroCheckbox checked={p.stackQB} onChange={p.setStackQB} label={<span className="mono">qBittorrent ({p.stackQBVer} / {p.stackLTVer})</span>} />
              <HeroCheckbox checked={p.stackVertex} onChange={p.setStackVertex} label={<span className="mono">Vertex ({catalog?.default_vertex_image || 'lswl/vertex:stable'})</span>} />
            </div>
            {p.stackQB && (
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1">
                  <Label className="text-[11px] text-[var(--text-muted)]">{t('qBittorrent 版本', 'qBittorrent Version')}</Label>
                  <HeroSelect value={p.stackQBVer} onChange={p.syncStackQB} options={p.qbVersionOptions} className="w-full" />
                </div>
                <div className="space-y-1">
                  <Label className="text-[11px] text-[var(--text-muted)]">{t('libtorrent 版本', 'libtorrent Version')}</Label>
                  <HeroSelect value={p.stackLTVer} onChange={p.setStackLTVer} options={p.ltOptionsFor(p.stackQBVer)} className="w-full" />
                </div>
              </div>
            )}
            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1">
                <Label className="text-[11px] text-[var(--text-muted)]">{t('qBittorrent 端口', 'qB Web Port')}</Label>
                <Input className="w-full mono" type="number" value={p.qbWebPort} onChange={(e) => p.setQbWebPort(e.target.value)} />
              </div>
              <div className="space-y-1">
                <Label className="text-[11px] text-[var(--text-muted)]">{t('Vertex 端口', 'Vertex Port')}</Label>
                <Input className="w-full mono" type="number" value={p.vPort} onChange={(e) => p.setVPort(e.target.value)} />
              </div>
            </div>
            <div className="space-y-1">
              <Label className="text-[11px] text-[var(--text-muted)]">{t('统一初始密码 (留空各自自动生成)', 'Shared Password (blank = auto)')}</Label>
              <Input className="w-full mono" type="password" value={p.stackSharedPass} onChange={(e) => p.setStackSharedPass(e.target.value)} />
            </div>
            {p.stackQB && (
              <div className="panel-surface rounded-xl p-2.5 text-[11px]">
                <HeroCheckbox checked={p.stackApplySysTuning} onChange={p.setStackApplySysTuning} label={t('同时应用 Seedbox 内核与磁盘调度调优 (vm.dirty_*、调度器、TCP/BBR)', 'Also apply Seedbox kernel & disk scheduler tuning (vm.dirty_*, scheduler, TCP/BBR)')} />
              </div>
            )}
            {p.stackVertex && (
              <div className="p-2.5 rounded-xl bg-amber-500/10 border border-amber-500/30 text-[11px]">
                <HeroCheckbox checked={p.stackVertexPurgeData} onChange={p.setStackVertexPurgeData} label={t('部署前清空 Vertex 数据目录 (/opt/vertex) 下的所有数据文件', 'Purge all files in Vertex data dir (/opt/vertex) before deploying')} />
              </div>
            )}
            <div className="flex justify-end gap-2 pt-1">
              <Button size="sm" variant="outline" onPress={() => p.setStackOpen(false)}>{t('取消', 'Cancel')}</Button>
              <Button size="sm" variant={p.stackVertex && p.stackVertexPurgeData ? 'danger' : 'primary'} type="submit" isDisabled={p.submitting}>
                {p.stackVertex && p.stackVertexPurgeData ? t('清空数据并部署', 'Purge & Deploy') : t('开始组合部署', 'Start Combo Deploy')}
              </Button>
            </div>
          </form>
        </Modal>
      )}

      {p.logsTarget && (
        <Modal
          title={
            p.logsTarget === 'qb'
              ? t('qBittorrent 运行日志', 'qBittorrent Service Logs')
              : p.logsTarget === 'vertex'
                ? t('Vertex 容器日志', 'Vertex Container Logs')
                : p.logsTarget === 'emby'
                  ? t('Emby Server 容器日志', 'Emby Server Container Logs')
                  : p.logsTarget === 'qmediasync'
                    ? t('QMediaSync 容器日志', 'QMediaSync Container Logs')
                    : `${p.logsTarget} ${t('运行日志', 'Service Logs')}`
          }
          onClose={() => p.setLogsTarget(null)}
          widthClass="max-w-3xl"
        >
          <div className="space-y-3">
            <div className="flex justify-end">
              <Button size="sm" variant="outline" isDisabled={p.logsLoading} onPress={() => p.openLogs(p.logsTarget!)}>
                <RefreshCw className={`w-3.5 h-3.5 ${p.logsLoading ? 'animate-spin' : ''}`} />
                {t('刷新日志', 'Refresh')}
              </Button>
            </div>
            <AutoScrollPre text={p.logsText} className="max-h-[60vh]" />
          </div>
        </Modal>
      )}

      {p.uninstallTarget && (
        <Modal title={p.uninstallTarget === 'qb' ? t('确认卸载 qBittorrent', 'Uninstall qBittorrent') : t('确认卸载 Vertex', 'Uninstall Vertex')} onClose={() => p.setUninstallTarget(null)} widthClass="max-w-md">
          <div className="space-y-4">
            <p className="text-[12px] text-[var(--text-muted)] leading-relaxed">
              {p.uninstallTarget === 'qb'
                ? t('将停止并移除 qbittorrent-nox 服务与二进制文件。', 'This will stop and remove the qbittorrent-nox systemd unit and binary.')
                : t('将强制停止并删除 Vertex Docker 容器。', 'This will remove the Vertex Docker container.')}
            </p>
            <HeroCheckbox
              checked={p.purgeData}
              onChange={p.setPurgeData}
              label={p.uninstallTarget === 'qb' ? t('同时删除配置目录与下载目录', 'Also delete config and download directories') : t('同时删除 Vertex 数据持久化目录', 'Also delete Vertex host data directory')}
            />
            <div className="flex justify-end gap-2 pt-1">
              <Button size="sm" variant="outline" onPress={() => p.setUninstallTarget(null)}>{t('取消', 'Cancel')}</Button>
              <Button size="sm" variant="danger" onPress={p.confirmUninstall}>{t('确认卸载', 'Confirm Uninstall')}</Button>
            </div>
          </div>
        </Modal>
      )}
    </>
  )
}
