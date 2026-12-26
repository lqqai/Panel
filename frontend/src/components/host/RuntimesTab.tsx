import { useCallback, useEffect, useState } from 'react'
import { Button, Chip, Input } from '@heroui/react'
import { RefreshCw, Trash2 } from 'lucide-react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroSelect, HeroTabs, LoadingCard, StatusDot, ViewportCard, useConfirmDialog } from '../UiPrimitives'

interface RuntimeOverview {
  lang: string
  installed: string[]
  active: string
  available: string[]
  mirror: string
  venvs?: { id: string; name: string; path: string; python_version: string }[]
}

export function RuntimesTab({
  toast,
  isViewer = false,
}: {
  toast: (m: string, err?: boolean) => void
  isViewer?: boolean
}) {
  const { t } = useI18n()
  const { confirm, confirmDialog } = useConfirmDialog()
  const [lang, setLang] = useState<'node' | 'python' | 'go'>('node')
  const [data, setData] = useState<RuntimeOverview | null>(null)
  const [loading, setLoading] = useState(false)
  const [installVer, setInstallVer] = useState('')
  const [mirror, setMirror] = useState('')
  const [venvName, setVenvName] = useState('')
  const [venvPath, setVenvPath] = useState('/opt/venvs/app')
  const [venvVer, setVenvVer] = useState('')

  const load = useCallback(async (target: 'node' | 'python' | 'go') => {
    setLoading(true)
    try {
      const res = await api<RuntimeOverview>(`/api/v1/runtimes/${target}`, { silentError: true })
      setData(res)
      setMirror(res?.mirror || '')
      if (res?.available?.length && !installVer) {
        setInstallVer(res.available[0])
      } else if (!res?.available?.length) {
        setInstallVer('')
      }
      if (res?.installed?.length && !venvVer) {
        setVenvVer(res.active || res.installed[0])
      }
    } catch (e) {
      toast(e instanceof Error ? e.message : String(e), true)
    } finally {
      setLoading(false)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useEffect(() => {
    setInstallVer('')
    setVenvVer('')
    void load(lang)
    const onDone = () => void load(lang)
    const onNode = () => void load(lang)
    window.addEventListener('panel:task-finished', onDone)
    window.addEventListener('panel:node-changed', onNode)
    return () => {
      window.removeEventListener('panel:task-finished', onDone)
      window.removeEventListener('panel:node-changed', onNode)
    }
  }, [lang, load])

  const install = async () => {
    const v = installVer.trim()
    if (!v) return
    await api(`/api/v1/runtimes/${lang}/install`, {
      method: 'POST',
      body: JSON.stringify({ version: v }),
    })
    toast(t('已提交 {lang} {v} 安装任务', 'Submitted {lang} {v} install task', { lang, v }))
  }

  const activateVersion = async (version: string) => {
    await api(`/api/v1/runtimes/${lang}/use`, {
      method: 'POST',
      body: JSON.stringify({ version }),
    })
    toast(t('已切换默认版本为 {v}', 'Switched active version to {v}', { v: version }))
    void load(lang)
  }

  const deleteVersion = (version: string) => {
    confirm({
      title: t('卸载运行时版本', 'Uninstall Runtime Version'),
      message: t('确认卸载 {lang} {v}？', 'Uninstall {lang} {v}?', { lang, v: version }),
      danger: true,
      onConfirm: async () => {
        await api(`/api/v1/runtimes/${lang}/${encodeURIComponent(version)}`, {
          method: 'DELETE',
          confirm: true,
        })
        toast(t('已卸载 {v}', 'Uninstalled {v}', { v: version }))
        void load(lang)
      },
    })
  }

  const saveMirror = async () => {
    await api(`/api/v1/runtimes/${lang}/mirror`, {
      method: 'PUT',
      body: JSON.stringify({ mirror: mirror.trim() }),
    })
    toast(t('镜像源已保存', 'Mirror saved'))
  }

  const createVenv = async () => {
    if (!venvName.trim() || !venvPath.trim()) return
    await api('/api/v1/runtimes/python/venvs', {
      method: 'POST',
      body: JSON.stringify({ name: venvName.trim(), path: venvPath.trim(), python_version: venvVer.trim() }),
    })
    toast(t('Python 虚拟环境已创建', 'Python venv created'))
    setVenvName('')
    void load('python')
  }

  const deleteVenv = (id: string, name: string) => {
    confirm({
      title: t('删除虚拟环境', 'Delete Virtualenv'),
      message: t('确认删除 Python 虚拟环境「{name}」？', 'Delete Python virtualenv "{name}"?', { name }),
      danger: true,
      onConfirm: async () => {
        await api(`/api/v1/runtimes/python/venvs/${encodeURIComponent(id)}`, {
          method: 'DELETE',
          confirm: true,
        })
        toast(t('虚拟环境已删除', 'Virtualenv deleted'))
        void load('python')
      },
    })
  }

  return (
    <div className="flex-1 min-h-0 flex flex-col gap-3">
      <div className="shrink-0 flex flex-wrap items-center justify-between gap-2">
        <HeroTabs
          variant="secondary"
          value={lang}
          onChange={(k) => setLang(k as typeof lang)}
          items={[
            { key: 'node', label: 'Node.js' },
            { key: 'python', label: 'Python' },
            { key: 'go', label: 'Go' },
          ]}
        />
        <Button size="sm" variant="outline" isDisabled={loading} onPress={() => void load(lang)}>
          <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
          {t('刷新', 'Refresh')}
        </Button>
      </div>

      {!data && loading ? (
        <LoadingCard rows={4} />
      ) : (
        <div className="flex-1 min-h-0 flex flex-col gap-3 overflow-y-auto">
          {!isViewer && (
            <div className="grid grid-cols-1 lg:grid-cols-2 gap-3 shrink-0">
              <div className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 space-y-2.5">
                <div className="text-[12px] font-semibold">{t('安装新版本', 'Install Version')}</div>
                <div className="flex flex-wrap items-center gap-2">
                  {data?.available?.length ? (
                    <HeroSelect
                      size="sm"
                      className="flex-1 min-w-[160px]"
                      value={installVer}
                      onChange={setInstallVer}
                      options={data.available.map((v) => ({ value: v, label: v }))}
                    />
                  ) : (
                    <Input
                      className="mono h-8 flex-1 min-w-[160px]"
                      placeholder={lang === 'node' ? '22.14.0' : lang === 'python' ? '3.12.8' : '1.26.0'}
                      value={installVer}
                      onChange={(e) => setInstallVer(e.target.value)}
                    />
                  )}
                  <Button size="sm" variant="primary" isDisabled={!installVer.trim()} onPress={() => void install()}>
                    {t('一键安装', 'Install')}
                  </Button>
                </div>
              </div>

              <div className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 space-y-2.5">
                <div className="text-[12px] font-semibold">{t('下载镜像源', 'Download Mirror')}</div>
                <div className="flex flex-wrap items-center gap-2">
                  <Input
                    className="mono h-8 flex-1 min-w-[180px]"
                    placeholder={t('留空使用官方源', 'Leave empty for official mirror')}
                    value={mirror}
                    onChange={(e) => setMirror(e.target.value)}
                  />
                  <Button size="sm" variant="outline" onPress={() => void saveMirror()}>
                    {t('保存', 'Save')}
                  </Button>
                </div>
              </div>
            </div>
          )}

          <ViewportCard
            header={
              <span className="text-[12px] font-semibold">
                {t('已安装版本', 'Installed Versions')} ({data?.installed?.length || 0})
              </span>
            }
          >
            <div className="table-wrap">
              <table className="panel-table">
                <thead>
                  <tr>
                    <th>{t('版本', 'Version')}</th>
                    <th>{t('状态', 'Status')}</th>
                    {!isViewer && <th className="text-right">{t('操作', 'Actions')}</th>}
                  </tr>
                </thead>
                <tbody>
                  {(!data?.installed || data.installed.length === 0) && (
                    <tr>
                      <td colSpan={isViewer ? 2 : 3} className="text-center text-[var(--text-subtle)] py-10">
                        {t('暂未安装 {lang} 运行时版本', 'No {lang} runtime versions installed', { lang })}
                      </td>
                    </tr>
                  )}
                  {(data?.installed || []).map((v) => {
                    const isActive = data?.active === v
                    return (
                      <tr key={v}>
                        <td className="mono font-medium">{v}</td>
                        <td>
                          <span className="inline-flex items-center gap-1.5 text-[11px]">
                            <StatusDot ok={isActive} />
                            {isActive ? t('当前默认', 'Active') : t('已安装', 'Installed')}
                          </span>
                        </td>
                        {!isViewer && (
                          <td className="text-right space-x-1.5">
                            {!isActive && (
                              <Button size="sm" variant="outline" onPress={() => void activateVersion(v)}>
                                {t('设为默认', 'Set Active')}
                              </Button>
                            )}
                            <Button size="sm" variant="outline" isIconOnly aria-label={t('卸载', 'Uninstall')} onPress={() => deleteVersion(v)}>
                              <Trash2 className="w-3.5 h-3.5" />
                            </Button>
                          </td>
                        )}
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          </ViewportCard>

          {lang === 'python' && (
            <ViewportCard
              header={
                <div className="flex flex-wrap items-center justify-between gap-2 w-full">
                  <span className="text-[12px] font-semibold">
                    {t('Python 虚拟环境 (venv)', 'Python Virtualenvs')} ({data?.venvs?.length || 0})
                  </span>
                  {!isViewer && (
                    <div className="flex flex-wrap items-center gap-1.5">
                      <Input className="mono h-7 w-28" placeholder={t('名称', 'Name')} value={venvName} onChange={(e) => setVenvName(e.target.value)} />
                      <Input className="mono h-7 w-44" placeholder="/opt/venvs/app" value={venvPath} onChange={(e) => setVenvPath(e.target.value)} />
                      <Button size="sm" variant="primary" isDisabled={!venvName.trim() || !venvPath.trim()} onPress={() => void createVenv()}>
                        {t('创建', 'Create')}
                      </Button>
                    </div>
                  )}
                </div>
              }
            >
              <div className="table-wrap">
                <table className="panel-table">
                  <thead>
                    <tr>
                      <th>{t('名称', 'Name')}</th>
                      <th>{t('路径', 'Path')}</th>
                      <th>{t('版本', 'Version')}</th>
                      {!isViewer && <th className="text-right">{t('操作', 'Actions')}</th>}
                    </tr>
                  </thead>
                  <tbody>
                    {(!data?.venvs || data.venvs.length === 0) && (
                      <tr>
                        <td colSpan={isViewer ? 3 : 4} className="text-center text-[var(--text-subtle)] py-8">
                          {t('暂无虚拟环境', 'No virtualenvs')}
                        </td>
                      </tr>
                    )}
                    {(data?.venvs || []).map((ve) => (
                      <tr key={ve.id}>
                        <td className="mono font-medium">{ve.name}</td>
                        <td className="mono text-[11px] text-[var(--text-muted)]">{ve.path}</td>
                        <td><Chip size="sm" variant="soft" className="mono">{ve.python_version || '-'}</Chip></td>
                        {!isViewer && (
                          <td className="text-right">
                            <Button size="sm" variant="outline" isIconOnly aria-label={t('删除', 'Delete')} onPress={() => deleteVenv(ve.id, ve.name)}>
                              <Trash2 className="w-3.5 h-3.5" />
                            </Button>
                          </td>
                        )}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </ViewportCard>
          )}
        </div>
      )}
      {confirmDialog}
    </div>
  )
}
