import { Button, Card, Chip } from '@heroui/react'
import { Activity, Cloud, Download, Film, Gauge, Shield, Zap } from 'lucide-react'
import { useI18n } from '../../lib/i18n'

export function SimpleToolsBox({
  isViewer,
  installedTunnels,
  onOpenNodeQuality,
  onOpenNetDiag,
  onOpenTunnel,
  onOpenEmbyPack,
  onOpenPtPack,
  onSwitchGeek,
}: {
  isViewer: boolean
  installedTunnels: Set<string>
  onOpenNodeQuality: () => void
  onOpenNetDiag: () => void
  onOpenTunnel: (id: 'cloudflared' | 'hysteria2' | 'tsubasa') => void
  onOpenEmbyPack: () => void
  onOpenPtPack: () => void
  onSwitchGeek: () => void
}) {
  const { t } = useI18n()

  return (
    <div className="flex-1 min-h-0 overflow-y-auto space-y-5 pr-0.5 pb-4">
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div>
          <h2 className="text-[17px] font-semibold">{t('常用工具箱', 'Handy Tools')}</h2>
          <p className="text-[12.5px] text-[var(--text-muted)] mt-0.5">
            {t('按使用目的分类，点开就能用。', 'Grouped by what you want to do.')}
          </p>
        </div>
        <Button size="sm" variant="outline" onPress={onSwitchGeek}>
          {t('极客视图（全部工具）', 'Geek View')}
        </Button>
      </div>

      {/* Group 1: Speed & Diagnostics */}
      <section className="space-y-2.5">
        <div className="text-[14px] font-semibold">{t('服务器测速与连通检查', 'Speed & Network Check')}</div>
        <div className="grid grid-cols-1 md:grid-cols-2 gap-3.5">
          <Card
            onClick={onOpenNodeQuality}
            className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-4 sm:p-5 cursor-pointer transition-colors space-y-2 shadow-xs"
          >
            <div className="w-10 h-10 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center">
              <Gauge className="w-5 h-5" />
            </div>
            <div className="text-[15px] font-semibold">{t('一键综合测速', 'Server Benchmark')}</div>
            <div className="text-[12.5px] text-[var(--text-muted)]">{t('自动测试 CPU、硬盘、三网速度与流媒体解锁情况。', 'Run NodeQuality hardware, network & unlock tests.')}</div>
          </Card>

          <Card
            onClick={onOpenNetDiag}
            className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-4 sm:p-5 cursor-pointer transition-colors space-y-2 shadow-xs"
          >
            <div className="w-10 h-10 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center">
              <Activity className="w-5 h-5" />
            </div>
            <div className="text-[15px] font-semibold">{t('网站 / 端口连通检查', 'Ping & Port Check')}</div>
            <div className="text-[12.5px] text-[var(--text-muted)]">{t('快速排查域名解析、延迟与端口是否通畅。', 'Check DNS, ping latency, and TCP ports easily.')}</div>
          </Card>
        </div>
      </section>

      {/* Group 2: Tunnels & Connections */}
      {!isViewer && (
        <section className="space-y-2.5">
          <div className="text-[14px] font-semibold">{t('安全连接与内网穿透', 'Tunnels & Fast Access')}</div>
          <div className="grid grid-cols-1 md:grid-cols-3 gap-3.5">
            {[
              { id: 'hysteria2' as const, icon: Zap, name: 'Hysteria 2', desc: t('一键安装高速节点，自带手机扫码二维码与防火墙放行。', 'Fast UDP tunnel with QR code & firewall button.') },
              { id: 'tsubasa' as const, icon: Shield, name: 'Tsubasa', desc: t('弱网抗丢包隧道，支持扫码导入与 Yamabiko 配置。', 'FEC anti-loss tunnel with QR & client export.') },
              { id: 'cloudflared' as const, icon: Cloud, name: t('Cloudflare 隧道', 'Cloudflare Tunnel'), desc: t('免公网 IP 安全穿透网站，自带 HTTPS 加速。', 'Expose local apps securely without opening ports.') },
            ].map((item) => {
              const Icon = item.icon
              const installed = installedTunnels.has(item.id)
              return (
                <Card
                  key={item.id}
                  onClick={() => onOpenTunnel(item.id)}
                  className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-4 sm:p-5 cursor-pointer transition-colors space-y-2.5 shadow-xs"
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="w-10 h-10 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center">
                      <Icon className="w-5 h-5" />
                    </div>
                    {installed && (
                      <Chip size="sm" variant="soft" color="success">
                        {t('已安装', 'Installed')}
                      </Chip>
                    )}
                  </div>
                  <div className="text-[15px] font-semibold">{item.name}</div>
                  <div className="text-[12.5px] text-[var(--text-muted)] leading-relaxed">{item.desc}</div>
                </Card>
              )
            })}
          </div>
        </section>
      )}

      {/* Group 3: Media & Downloads */}
      <section className="space-y-2.5">
        <div className="text-[14px] font-semibold">{t('私人影音与下载套件', 'Media & Downloads')}</div>
        <div className="grid grid-cols-1 md:grid-cols-2 gap-3.5">
          <Card
            onClick={onOpenEmbyPack}
            className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-4 sm:p-5 cursor-pointer transition-colors space-y-2 shadow-xs"
          >
            <div className="w-10 h-10 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center">
              <Film className="w-5 h-5" />
            </div>
            <div className="text-[15px] font-semibold">{t('Emby + 115 私人影院', 'Emby + 115 Cinema')}</div>
            <div className="text-[12.5px] text-[var(--text-muted)]">{t('一键搭好媒体服务器与云盘自动同步。', 'One-click media server and cloud sync bundle.')}</div>
          </Card>

          <Card
            onClick={onOpenPtPack}
            className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-4 sm:p-5 cursor-pointer transition-colors space-y-2 shadow-xs"
          >
            <div className="w-10 h-10 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center">
              <Download className="w-5 h-5" />
            </div>
            <div className="text-[15px] font-semibold">{t('qBittorrent / Vertex 下载套件', 'PT / Download Suite')}</div>
            <div className="text-[12.5px] text-[var(--text-muted)]">{t('一键安装并自动调优 Seedbox 下载器。', 'One-click torrent downloader & automation.')}</div>
          </Card>
        </div>
      </section>
    </div>
  )
}
