import { Button, Card, Chip } from '@heroui/react'
import { Database, Plus, Settings2 } from 'lucide-react'
import { useI18n } from '../../lib/i18n'
import { AppIcon } from '../containers/AppIcon'
import { DBServer } from './sqlGuard'

const ENGINE_CARDS = [
  {
    engine: 'mysql' as const,
    iconSlug: 'mysql',
    title: 'MySQL',
    descZh: 'WordPress、Discuz 及绝大多数传统网站首选数据库。',
    descEn: 'Most popular database for WordPress and classic web apps.',
  },
  {
    engine: 'postgresql' as const,
    iconSlug: 'postgres',
    title: 'PostgreSQL',
    descZh: '现代化应用与 AI 项目首选，稳定性与扩展性极佳。',
    descEn: 'Top choice for modern apps and AI workloads.',
  },
  {
    engine: 'redis' as const,
    iconSlug: 'redis',
    title: 'Redis',
    descZh: '高速缓存数据库，显著提升网站与博客访问速度。',
    descEn: 'In-memory cache that speeds up websites and APIs.',
  },
]

export function SimpleDatabasesHub({
  servers,
  isViewer,
  onManageServer,
  onQuickInstall,
  onSwitchGeek,
}: {
  servers: DBServer[]
  isViewer: boolean
  onManageServer: (s: DBServer) => void
  onQuickInstall: (engine: 'mysql' | 'postgresql' | 'redis') => void
  onSwitchGeek: () => void
}) {
  const { t } = useI18n()

  const installedEngines = new Set(servers.map((s) => s.engine.toLowerCase()))

  return (
    <div className="flex-1 min-h-0 overflow-y-auto space-y-5 pr-0.5 pb-4">
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div>
          <h2 className="text-[17px] font-semibold">
            {t('我的数据库', 'My Databases')}
            <span className="ml-2 text-[13px] font-normal text-[var(--text-subtle)]">{servers.length}</span>
          </h2>
          <p className="text-[12.5px] text-[var(--text-muted)] mt-0.5">
            {t('为你的网站或应用提供安全可靠的数据存储，无需手改配置文件。', 'Simple database management with safe local defaults.')}
          </p>
        </div>
        <Button size="sm" variant="outline" onPress={onSwitchGeek}>
          {t('极客视图（调优 / SQL）', 'Geek View')}
        </Button>
      </div>

      {/* Installed Servers */}
      {servers.length > 0 && (
        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-3.5">
          {servers.map((s) => {
            const slug =
              s.engine.toLowerCase().includes('post')
                ? 'postgres'
                : s.engine.toLowerCase().includes('redis')
                  ? 'redis'
                  : 'mysql'
            return (
              <Card
                key={s.id}
                className="bg-[var(--bg-elevated)] border border-[var(--border)] hover:border-[var(--border-strong)] rounded-2xl p-4 sm:p-5 space-y-3.5 shadow-xs transition-colors"
              >
                <div className="flex items-start justify-between gap-2">
                  <div className="flex items-center gap-3 min-w-0">
                    <AppIcon slug={slug} name={s.name} size="md" />
                    <div className="min-w-0">
                      <div className="text-[15px] font-semibold truncate">{s.name}</div>
                      <div className="text-[12px] text-[var(--text-muted)] mono mt-0.5">
                        {s.engine.toUpperCase()} · :{s.port}
                      </div>
                    </div>
                  </div>
                  <Chip size="sm" variant="soft" color={s.status === 'running' ? 'success' : 'default'}>
                    {s.status === 'running' ? t('运行中', 'Running') : t('已停止', 'Stopped')}
                  </Chip>
                </div>

                <div className="flex items-center justify-between gap-2 pt-2 border-t border-[var(--border)]">
                  <Button size="sm" variant="primary" onPress={() => onManageServer(s)}>
                    <Database className="w-3.5 h-3.5 mr-1" />
                    {s.engine === 'redis' ? t('查看缓存状态', 'Inspect Redis') : t('管理库与账号', 'Manage DBs')}
                  </Button>
                  <Button size="sm" variant="outline" onPress={onSwitchGeek}>
                    <Settings2 className="w-3.5 h-3.5 mr-1" />
                    {t('高级参数', 'Tune')}
                  </Button>
                </div>
              </Card>
            )
          })}
        </div>
      )}

      {/* One-Click Install Recommendations */}
      {!isViewer && (
        <section className="space-y-2.5">
          <div className="text-[14px] font-semibold">
            {servers.length > 0 ? t('再装一个数据库服务', 'Add Another Database') : t('一键安装常用数据库', 'Install a Database in One Click')}
          </div>
          <div className="grid grid-cols-1 md:grid-cols-3 gap-3.5">
            {ENGINE_CARDS.map((card) => {
              const has = installedEngines.has(card.engine)
              return (
                <Card
                  key={card.engine}
                  className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 sm:p-5 space-y-3 shadow-xs"
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-3">
                      <AppIcon slug={card.iconSlug} name={card.title} size="md" />
                      <div className="text-[15px] font-semibold">{card.title}</div>
                    </div>
                    {has && (
                      <Chip size="sm" variant="soft" color="success">
                        {t('已安装', 'Installed')}
                      </Chip>
                    )}
                  </div>
                  <div className="text-[12.5px] text-[var(--text-muted)] leading-relaxed">
                    {t(card.descZh, card.descEn)}
                  </div>
                  <Button size="sm" variant={has ? 'outline' : 'primary'} onPress={() => onQuickInstall(card.engine)}>
                    <Plus className="w-3.5 h-3.5 mr-1" />
                    {has ? t('再装一个实例', 'Add Instance') : t('一键安装', 'Install Now')}
                  </Button>
                </Card>
              )
            })}
          </div>
        </section>
      )}
    </div>
  )
}
