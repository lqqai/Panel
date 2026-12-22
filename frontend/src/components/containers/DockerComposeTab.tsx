import { useEffect, useState } from 'react'
import { Button, Chip, Input, TextArea } from '@heroui/react'
import { FolderSearch, Import, RefreshCw } from 'lucide-react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { ComposeStack } from './containerHelpers'
import { HeroCheckbox, StatusDot, ViewportCard } from '../UiPrimitives'

export interface DiscoveredStackItem {
  name: string
  work_dir: string
  config_files: string[]
  status: 'running' | 'partial' | 'stopped'
  running: number
  total: number
  services: string[]
  managed: boolean
}

export function DockerComposeTab({
  stacks,
  stackName,
  setStackName,
  composeYaml,
  setComposeYaml,
  envText,
  setEnvText,
  composePurge,
  setComposePurge,
  isViewer,
  installed,
  onRunAction,
  onOpenLogs,
  onRequestDelete,
  onSaveAsTemplate,
  onReloadStacks,
  confirm,
  toast,
}: {
  stacks: ComposeStack[]
  stackName: string
  setStackName: (v: string) => void
  composeYaml: string
  setComposeYaml: (v: string) => void
  envText: string
  setEnvText: (v: string) => void
  composePurge: boolean
  setComposePurge: (v: boolean) => void
  isViewer: boolean
  installed: boolean
  onRunAction: (action: 'up' | 'pull' | 'down' | 'save', purgeData?: boolean) => void
  onOpenLogs: (name: string) => void
  onRequestDelete: (name: string) => void
  onSaveAsTemplate: () => void
  onReloadStacks: () => void
  confirm: (opts: {
    title: string
    message: string
    danger?: boolean
    confirmText?: string
    onConfirm: () => void | Promise<void>
  }) => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const [discovered, setDiscovered] = useState<DiscoveredStackItem[]>([])
  const [scanning, setScanning] = useState(false)
  const [adoptingName, setAdoptingName] = useState('')

  const scanHostStacks = async (notify = false) => {
    if (!installed) return
    setScanning(true)
    try {
      const list = await api<DiscoveredStackItem[]>('/api/v1/docker/stacks/discovered', { silentError: true })
      const items = list || []
      setDiscovered(items)
      if (notify) {
        const extCount = items.filter((x) => !x.managed).length
        toast(
          extCount > 0
            ? t('扫描完成：发现 {n} 个未纳管的宿主机 Compose 栈', 'Scan done: found {n} external Compose stack(s)', { n: extCount })
            : t('扫描完成：未发现新的外部 Compose 栈', 'Scan done: no new external Compose stacks found'),
        )
      }
    } catch {
      // handled silently on auto-scan
    } finally {
      setScanning(false)
    }
  }

  useEffect(() => {
    void scanHostStacks(false)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [installed])

  const adoptStack = async (item: DiscoveredStackItem) => {
    const configFile = item.config_files?.[0]
    if (!configFile) {
      toast(t('该 Compose 项目未记录配置文件路径，无法自动纳管', 'Project has no config_files label to adopt'), true)
      return
    }
    setAdoptingName(item.name)
    try {
      const res = await api<{ name: string; compose_yaml: string; env: string }>('/api/v1/docker/stacks/adopt', {
        method: 'POST',
        body: JSON.stringify({ name: item.name, config_file: configFile }),
      })
      setStackName(res.name || item.name)
      setComposeYaml(res.compose_yaml || '')
      setEnvText(res.env || '')
      toast(t('已纳管 Compose 栈 {name}', 'Adopted Compose stack {name}', { name: res.name || item.name }))
      onReloadStacks()
      void scanHostStacks(false)
    } catch {
      // handled by api() error toast
    } finally {
      setAdoptingName('')
    }
  }

  const externalStacks = discovered.filter((d) => !d.managed)

  return (
    <div className="flex-1 min-h-0 flex flex-col gap-3">
      {(stacks.length > 0 || externalStacks.length > 0 || installed) && (
        <div className="shrink-0 space-y-2">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap gap-1.5 items-center">
              {stacks.map((s) => (
                <Button
                  key={s.id}
                  size="sm"
                  variant={stackName === s.name ? 'primary' : 'outline'}
                  className="mono"
                  onPress={() => {
                    setStackName(s.name)
                    setComposeYaml(s.compose_yaml)
                    setEnvText(s.env || '')
                  }}
                >
                  <StatusDot ok={s.status === 'running'} />
                  <span>{s.name}</span>
                </Button>
              ))}
            </div>
            {installed && (
              <Button
                size="sm"
                variant="outline"
                isDisabled={scanning}
                onPress={() => void scanHostStacks(true)}
              >
                {scanning ? <RefreshCw className="w-3.5 h-3.5 mr-1 animate-spin" /> : <FolderSearch className="w-3.5 h-3.5 mr-1" />}
                {t('扫描宿主机栈', 'Scan Host Stacks')}
              </Button>
            )}
          </div>

          {externalStacks.length > 0 && (
            <div className="panel-surface rounded-xl border border-[var(--border)] p-2.5 flex flex-wrap items-center gap-2">
              <span className="text-[11px] font-medium text-[var(--text-muted)] shrink-0">
                {t('发现外部 Compose 栈 ({n})', 'External Compose Stacks ({n})', { n: externalStacks.length })}
              </span>
              {externalStacks.map((ext) => (
                <div
                  key={ext.name}
                  className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg border border-[var(--border)] bg-[var(--bg-elevated)] text-[11px] mono"
                  title={ext.config_files?.[0] || ext.work_dir}
                >
                  <StatusDot ok={ext.status === 'running'} warn={ext.status === 'partial'} />
                  <span className="font-medium">{ext.name}</span>
                  <Chip size="sm" variant="soft" className="text-[10px] h-4 px-1.5">
                    {ext.running}/{ext.total}
                  </Chip>
                  {!isViewer && ext.config_files?.length > 0 && (
                    <Button
                      size="sm"
                      variant="primary"
                      isDisabled={adoptingName === ext.name}
                      onPress={() => void adoptStack(ext)}
                    >
                      <Import className="w-3 h-3 mr-1" />
                      {adoptingName === ext.name ? t('纳管中...', 'Adopting...') : t('一键纳管', 'Adopt')}
                    </Button>
                  )}
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      <div className="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-3 gap-3">
        <ViewportCard
          className="lg:col-span-2 min-h-[380px] lg:min-h-0"
          bodyClassName="flex flex-col overflow-hidden"
          header={
            <>
              <div className="flex items-center gap-2.5 min-w-0">
                <span className="text-[12px] font-semibold whitespace-nowrap shrink-0">{t('项目名', 'Stack')}</span>
                <Input
                  className="mono h-8 w-44 sm:w-52"
                  value={stackName}
                  onChange={(e) => setStackName(e.target.value)}
                />
                {stacks.some((s) => s.name === stackName) && (
                  <Button size="sm" variant="outline" onPress={() => onOpenLogs(stackName)}>
                    {t('实时日志', 'Logs')}
                  </Button>
                )}
              </div>
              {!isViewer && (
                <div className="flex flex-wrap items-center gap-2 shrink-0">
                  <HeroCheckbox
                    checked={composePurge}
                    onChange={setComposePurge}
                    label={<span className="text-[11px]">{t('清空数据重装', 'Purge & up')}</span>}
                  />
                  <Button
                    size="sm"
                    variant={composePurge ? 'danger' : 'primary'}
                    className="mono"
                    onPress={() => {
                      if (composePurge) {
                        confirm({
                          title: t('确认清空数据并重新部署编排', 'Purge Stack Data & Redeploy'),
                          message: t(
                            '将对编排 {name} 执行 docker compose down -v 并删除工作目录内除 docker-compose.yml / .env 外的残留数据文件，然后重新启动。此操作不可恢复。',
                            'This will run docker compose down -v for stack {name} and remove residual data files in its workDir (keeping docker-compose.yml and .env), then start fresh.',
                            { name: stackName },
                          ),
                          danger: true,
                          confirmText: t('确认清空并启动', 'Purge & Up'),
                          onConfirm: () => onRunAction('up', true),
                        })
                        return
                      }
                      onRunAction('up', false)
                    }}
                  >
                    up -d
                  </Button>
                  <Button size="sm" variant="outline" className="mono" onPress={() => onRunAction('pull')}>
                    pull
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    className="mono"
                    onPress={() => {
                      confirm({
                        title: t('停止 Compose 编排', 'Compose Down'),
                        message: t('确认执行 docker compose down 停止并移除编排 {name} 的容器与网络？', 'Stop and remove containers/networks for stack {name}?', { name: stackName }),
                        danger: true,
                        onConfirm: () => onRunAction('down'),
                      })
                    }}
                  >
                    down
                  </Button>
                  {stacks.some((s) => s.name === stackName) && (
                    <Button size="sm" variant="outline" onPress={() => onRequestDelete(stackName)}>
                      {t('删除编排', 'Delete Stack')}
                    </Button>
                  )}
                </div>
              )}
            </>
          }
        >
          <TextArea
            aria-label="docker-compose.yml"
            spellCheck={false}
            disabled={isViewer}
            className="flex-1 w-full h-full mono text-[12px] leading-relaxed p-4 border-0 rounded-none resize-none bg-transparent shadow-none outline-none"
            value={composeYaml}
            onChange={(e) => setComposeYaml(e.target.value)}
          />
        </ViewportCard>

        <ViewportCard
          className="min-h-[260px] lg:min-h-0"
          bodyClassName="flex flex-col overflow-hidden"
          header={<span className="font-semibold text-[12px] h-8 inline-flex items-center">{t('环境变量 (.env)', 'Env Vars (.env)')}</span>}
          footer={
            !isViewer ? (
              <div className="flex gap-2">
                <Button size="sm" variant="outline" className="flex-1" onPress={() => onRunAction('save')}>
                  {t('保存编排配置', 'Save Stack Config')}
                </Button>
                <Button size="sm" variant="outline" onPress={onSaveAsTemplate}>
                  {t('存为模板', 'Save as Template')}
                </Button>
              </div>
            ) : undefined
          }
        >
          <TextArea
            aria-label=".env"
            spellCheck={false}
            disabled={isViewer}
            className="flex-1 w-full h-full mono text-[12px] leading-relaxed p-4 border-0 rounded-none resize-none bg-transparent shadow-none outline-none"
            placeholder="KEY=VALUE"
            value={envText}
            onChange={(e) => setEnvText(e.target.value)}
          />
        </ViewportCard>
      </div>
    </div>
  )
}
