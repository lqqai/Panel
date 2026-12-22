import { Button, Card, Chip } from '@heroui/react'
import { Archive, Database, Download, Globe, RotateCcw, ShieldCheck } from 'lucide-react'
import { fmtBytes, fmtTime } from '../../lib/api'
import { useI18n } from '../../lib/i18n'

export interface SimpleBackupRec {
  id: string
  category: string
  source_name: string
  size_bytes: number
  status: string
  created_at: number
}

function friendlyCat(cat: string, t: (zh: string, en: string) => string): string {
  const c = (cat || '').toLowerCase()
  if (c === 'panel') return t('面板配置', 'Panel Config')
  if (c === 'website') return t('网站备份', 'Website')
  if (c === 'directory') return t('目录备份', 'Directory')
  if (c === 'mysql' || c === 'mariadb' || c === 'postgresql' || c === 'redis' || c === 'database') {
    return `${t('数据库', 'Database')} (${cat})`
  }
  return cat
}

export function SimpleBackupsHub({
  backups,
  isViewer,
  onQuickBackup,
  onDownload,
  onRestore,
  onSwitchGeek,
}: {
  backups: SimpleBackupRec[]
  isViewer: boolean
  onQuickBackup: (category: 'panel' | 'website' | 'database') => void
  onDownload: (b: SimpleBackupRec) => void
  onRestore: (b: SimpleBackupRec) => void
  onSwitchGeek: () => void
}) {
  const { t } = useI18n()

  return (
    <div className="flex-1 min-h-0 overflow-y-auto space-y-5 pr-0.5 pb-4">
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div>
          <h2 className="text-[17px] font-semibold">{t('时光机备份', 'Backup Time Machine')}</h2>
          <p className="text-[12.5px] text-[var(--text-muted)] mt-0.5">
            {t('改坏配置或误删网站时，点一下即可回到健康状态。', 'Create safe snapshots and restore anytime with one click.')}
          </p>
        </div>
        <Button size="sm" variant="outline" onPress={onSwitchGeek}>
          {t('极客视图（S3 / 迁移）', 'Geek View')}
        </Button>
      </div>

      {!isViewer && (
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3.5">
          {[
            { cat: 'panel' as const, icon: ShieldCheck, title: t('备份面板配置', 'Backup Panel'), desc: t('账号、节点与所有设置', 'Settings & accounts') },
            { cat: 'website' as const, icon: Globe, title: t('备份我的网站', 'Backup Website'), desc: t('网页文件与站点配置', 'Site files & configs') },
            { cat: 'database' as const, icon: Database, title: t('备份数据库', 'Backup Database'), desc: t('文章、用户等核心数据', 'Tables & app data') },
          ].map((item) => {
            const Icon = item.icon
            return (
              <Card
                key={item.cat}
                className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-4 sm:p-5 space-y-2.5 cursor-pointer transition-colors shadow-xs"
                onClick={() => onQuickBackup(item.cat)}
              >
                <div className="w-10 h-10 rounded-xl bg-[var(--surface-2)] border border-[var(--border)] flex items-center justify-center">
                  <Icon className="w-5 h-5" />
                </div>
                <div className="text-[15px] font-semibold">{item.title}</div>
                <div className="text-[12px] text-[var(--text-muted)]">{item.desc}</div>
              </Card>
            )
          })}
        </div>
      )}

      <section className="space-y-2.5">
        <div className="text-[14px] font-semibold">
          {t('已保存的备份快照', 'Saved Snapshots')}
          <span className="ml-2 text-[12px] font-normal text-[var(--text-subtle)]">{backups.length}</span>
        </div>

        {backups.length === 0 ? (
          <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-8 text-center space-y-2">
            <Archive className="w-7 h-7 mx-auto text-[var(--text-muted)]" />
            <div className="text-[14px] font-medium">{t('还没有任何备份记录', 'No backups yet')}</div>
            <div className="text-[12.5px] text-[var(--text-muted)]">{t('点击上方卡片，现在就留一份安全快照吧。', 'Click any card above to take your first snapshot.')}</div>
          </Card>
        ) : (
          <div className="space-y-2">
            {backups.map((b) => (
              <Card
                key={b.id}
                className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl px-4 py-3 flex flex-wrap items-center justify-between gap-3"
              >
                <div className="min-w-0 space-y-0.5">
                  <div className="flex items-center gap-2 text-[14px] font-semibold">
                    <span className="truncate">{b.source_name || friendlyCat(b.category, t)}</span>
                    <Chip size="sm" variant="soft" className="text-[11px]">
                      {friendlyCat(b.category, t)}
                    </Chip>
                  </div>
                  <div className="text-[12px] text-[var(--text-muted)] mono">
                    {fmtTime(b.created_at)} · {fmtBytes(b.size_bytes)}
                  </div>
                </div>
                <div className="flex items-center gap-1.5 shrink-0">
                  <Button size="sm" variant="outline" onPress={() => onDownload(b)}>
                    <Download className="w-3.5 h-3.5 mr-1" />
                    {t('下载', 'Download')}
                  </Button>
                  {!isViewer && (
                    <Button size="sm" variant="primary" onPress={() => onRestore(b)}>
                      <RotateCcw className="w-3.5 h-3.5 mr-1" />
                      {t('一键恢复', 'Restore')}
                    </Button>
                  )}
                </div>
              </Card>
            ))}
          </div>
        )}
      </section>
    </div>
  )
}
