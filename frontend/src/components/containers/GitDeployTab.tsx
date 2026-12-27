import { useCallback, useEffect, useState } from 'react'
import { Button, Chip, Input, Label, TextArea } from '@heroui/react'
import { Copy, GitBranch, Play, Plus, RefreshCw, RotateCcw, Trash2 } from 'lucide-react'
import { api, copyText, fmtTime } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroSelect, LoadingCard, Modal, StatusDot, ViewportCard, useConfirmDialog } from '../UiPrimitives'

interface DeployProject {
  id: string
  node_id: string
  name: string
  repo_url: string
  branch: string
  auth_type: 'none' | 'token' | 'deploy_key'
  deploy_pub_key?: string
  runtime: 'auto' | 'node' | 'python' | 'go' | 'static' | 'dockerfile' | 'compose'
  runtime_version?: string
  root_dir?: string
  install_cmd?: string
  build_cmd?: string
  start_cmd?: string
  listen_port?: number
  health_path?: string
  keep_releases?: number
  website_id?: string
  current_release_id?: string
  status: string
  last_deploy_at?: number
  last_error?: string
  webhook_url?: string
  webhook_secret?: string
  env?: string
}

interface DeployRelease {
  id: string
  version: string
  commit_sha: string
  commit_msg: string
  status: string
  log_text: string
  started_at: number
  finished_at: number
}

export function GitDeployTab({
  toast,
  isViewer = false,
}: {
  toast: (m: string, err?: boolean) => void
  isViewer?: boolean
}) {
  const { t } = useI18n()
  const { confirm, confirmDialog } = useConfirmDialog()
  const [projects, setProjects] = useState<DeployProject[]>([])
  const [loaded, setLoaded] = useState(false)
  const [editOpen, setEditOpen] = useState(false)
  const [form, setForm] = useState<Partial<DeployProject> & { token?: string }>({
    name: '',
    repo_url: '',
    branch: 'main',
    auth_type: 'none',
    runtime: 'node',
    listen_port: 3000,
    keep_releases: 5,
  })
  const [relProj, setRelProj] = useState<DeployProject | null>(null)
  const [releases, setReleases] = useState<DeployRelease[]>([])
  const [logText, setLogText] = useState('')
  const [saving, setSaving] = useState(false)

  const load = useCallback(async () => {
    try {
      const list = await api<DeployProject[]>('/api/v1/deploys/projects', { silentError: true })
      setProjects(list || [])
    } catch {
      setProjects([])
    } finally {
      setLoaded(true)
    }
  }, [])

  useEffect(() => {
    void load()
    const onDone = () => void load()
    const onNode = () => void load()
    window.addEventListener('panel:task-finished', onDone)
    window.addEventListener('panel:node-changed', onNode)
    return () => {
      window.removeEventListener('panel:task-finished', onDone)
      window.removeEventListener('panel:node-changed', onNode)
    }
  }, [load])

  const openReleases = async (p: DeployProject) => {
    setRelProj(p)
    setLogText('')
    const list = await api<DeployRelease[]>(`/api/v1/deploys/projects/${p.id}/releases`)
    setReleases(list || [])
    if (list && list.length > 0) setLogText(list[0].log_text || '')
  }

  const saveProject = async () => {
    if (!form.name?.trim() || !form.repo_url?.trim()) return
    setSaving(true)
    try {
      const url = form.id ? `/api/v1/deploys/projects/${form.id}` : '/api/v1/deploys/projects'
      await api(url, {
        method: form.id ? 'PUT' : 'POST',
        body: JSON.stringify(form),
      })
      toast(form.id ? t('部署项目已更新', 'Project updated') : t('部署项目已创建', 'Project created'))
      setEditOpen(false)
      void load()
    } finally {
      setSaving(false)
    }
  }

  const triggerDeploy = async (p: DeployProject) => {
    await api(`/api/v1/deploys/projects/${p.id}/deploy`, { method: 'POST' })
    toast(t('已触发 {name} 部署任务', 'Triggered deploy for {name}', { name: p.name }))
  }

  const rollback = (p: DeployProject, rel: DeployRelease) => {
    confirm({
      title: t('回滚发布版本', 'Rollback Release'),
      message: t('确认将「{name}」回滚到 {ver}？', 'Rollback "{name}" to {ver}?', { name: p.name, ver: rel.version }),
      danger: true,
      onConfirm: async () => {
        await api(`/api/v1/deploys/projects/${p.id}/rollback`, {
          method: 'POST',
          confirm: true,
          body: JSON.stringify({ release_id: rel.id }),
        })
        toast(t('已回滚至 {ver}', 'Rolled back to {ver}', { ver: rel.version }))
        void load()
      },
    })
  }

  const deleteProject = (p: DeployProject) => {
    confirm({
      title: t('删除部署项目', 'Delete Deploy Project'),
      message: t('确认删除「{name}」及其发布历史？', 'Delete "{name}" and release history?', { name: p.name }),
      danger: true,
      onConfirm: async () => {
        await api(`/api/v1/deploys/projects/${p.id}`, { method: 'DELETE', confirm: true })
        toast(t('项目已删除', 'Project deleted'))
        void load()
      },
    })
  }

  if (!loaded) return <LoadingCard rows={5} />

  return (
    <div className="flex-1 min-h-0 flex flex-col gap-3">
      <ViewportCard
        header={
          <div className="flex flex-wrap items-center justify-between gap-2 w-full">
            <div className="flex items-center gap-2 text-[12px] font-semibold">
              <GitBranch className="w-4 h-4 text-[var(--text-muted)]" />
              <span>{t('Git 自动部署流水线', 'Git Deploy Pipelines')} ({projects.length})</span>
            </div>
            <div className="flex items-center gap-2">
              <Button size="sm" variant="outline" onPress={() => void load()}>
                <RefreshCw className="w-3.5 h-3.5" />
                {t('刷新', 'Refresh')}
              </Button>
              {!isViewer && (
                <Button
                  size="sm"
                  variant="primary"
                  onPress={() => {
                    setForm({
                      name: '',
                      repo_url: '',
                      branch: 'main',
                      auth_type: 'none',
                      runtime: 'node',
                      listen_port: 3000,
                      keep_releases: 5,
                    })
                    setEditOpen(true)
                  }}
                >
                  <Plus className="w-3.5 h-3.5" />
                  {t('新建项目', 'New Project')}
                </Button>
              )}
            </div>
          </div>
        }
      >
        <div className="table-wrap">
          <table className="panel-table">
            <thead>
              <tr>
                <th>{t('项目', 'Project')}</th>
                <th>{t('仓库 / 分支', 'Repo / Branch')}</th>
                <th>{t('运行时', 'Runtime')}</th>
                <th>{t('状态', 'Status')}</th>
                <th>{t('最近部署', 'Last Deploy')}</th>
                <th className="text-right">{t('操作', 'Actions')}</th>
              </tr>
            </thead>
            <tbody>
              {projects.length === 0 && (
                <tr>
                  <td colSpan={6} className="text-center text-[var(--text-subtle)] py-12">
                    {t('暂无 Git 部署项目，点击右上角新建即可接入 Webhook 自动构建发布。', 'No Git deploy projects yet.')}
                  </td>
                </tr>
              )}
              {projects.map((p) => (
                <tr key={p.id}>
                  <td className="font-medium">
                    <div>{p.name}</div>
                    {p.listen_port ? <div className="mono text-[10px] text-[var(--text-subtle)]">:{p.listen_port}</div> : null}
                  </td>
                  <td className="mono text-[11px] max-w-[260px]">
                    <div className="truncate">{p.repo_url}</div>
                    <div className="text-[var(--text-subtle)]">{p.branch}</div>
                  </td>
                  <td><Chip size="sm" variant="soft" className="mono uppercase">{p.runtime}</Chip></td>
                  <td>
                    <span className="inline-flex items-center gap-1.5 text-[11px] mono">
                      <StatusDot ok={p.status === 'success' || p.status === 'running'} warn={p.status === 'building' || p.status === 'idle'} />
                      {p.status || 'idle'}
                    </span>
                    {p.last_error && <div className="text-[10px] text-red-500 max-w-[180px] truncate">{p.last_error}</div>}
                  </td>
                  <td className="mono text-[11px] text-[var(--text-muted)]">{p.last_deploy_at ? fmtTime(p.last_deploy_at) : '-'}</td>
                  <td className="text-right whitespace-nowrap space-x-1.5">
                    {!isViewer && (
                      <Button size="sm" variant="primary" onPress={() => void triggerDeploy(p)}>
                        <Play className="w-3 h-3" />
                        {t('部署', 'Deploy')}
                      </Button>
                    )}
                    <Button size="sm" variant="outline" onPress={() => void openReleases(p)}>
                      {t('版本', 'Releases')}
                    </Button>
                    {!isViewer && (
                      <>
                        <Button
                          size="sm"
                          variant="outline"
                          onPress={() => {
                            setForm({ ...p, token: '' })
                            setEditOpen(true)
                          }}
                        >
                          {t('编辑', 'Edit')}
                        </Button>
                        <Button size="sm" variant="outline" isIconOnly aria-label={t('删除', 'Delete')} onPress={() => deleteProject(p)}>
                          <Trash2 className="w-3.5 h-3.5" />
                        </Button>
                      </>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </ViewportCard>

      {editOpen && (
        <Modal
          title={form.id ? t('编辑 Git 部署项目', 'Edit Git Project') : t('新建 Git 部署项目', 'New Git Project')}
          onClose={() => setEditOpen(false)}
          widthClass="max-w-2xl"
        >
          <div className="space-y-3">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('项目名称', 'Name')}</Label>
                <Input className="mono h-8 w-full" value={form.name || ''} onChange={(e) => setForm({ ...form, name: e.target.value })} placeholder="my-web-app" />
              </div>
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('分支', 'Branch')}</Label>
                <Input className="mono h-8 w-full" value={form.branch || 'main'} onChange={(e) => setForm({ ...form, branch: e.target.value })} />
              </div>
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('Git 仓库地址', 'Repository URL')}</Label>
              <Input className="mono h-8 w-full" value={form.repo_url || ''} onChange={(e) => setForm({ ...form, repo_url: e.target.value })} placeholder="https://github.com/user/repo.git" />
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('认证方式', 'Auth')}</Label>
                <HeroSelect
                  size="sm"
                  value={form.auth_type || 'none'}
                  onChange={(v) => setForm({ ...form, auth_type: v as DeployProject['auth_type'] })}
                  options={[
                    { value: 'none', label: t('公开仓库', 'Public') },
                    { value: 'token', label: 'HTTPS Token' },
                    { value: 'deploy_key', label: 'SSH Deploy Key' },
                  ]}
                />
              </div>
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('运行时', 'Runtime')}</Label>
                <HeroSelect
                  size="sm"
                  value={form.runtime || 'node'}
                  onChange={(v) => setForm({ ...form, runtime: v as DeployProject['runtime'] })}
                  options={[
                    { value: 'auto', label: t('自动识别 (Nixpacks)', 'Auto-detect') },
                    { value: 'node', label: 'Node.js' },
                    { value: 'python', label: 'Python' },
                    { value: 'go', label: 'Go' },
                    { value: 'static', label: t('静态构建', 'Static') },
                    { value: 'dockerfile', label: 'Dockerfile' },
                    { value: 'compose', label: 'Docker Compose' },
                  ]}
                />
              </div>
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('监听端口', 'Port')}</Label>
                <Input type="number" className="mono h-8 w-full" value={String(form.listen_port || 0)} onChange={(e) => setForm({ ...form, listen_port: Number(e.target.value) || 0 })} />
              </div>
            </div>
            {form.auth_type === 'token' && (
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('Git Token (留空不修改)', 'Git Token')}</Label>
                <Input type="password" className="mono h-8 w-full" value={form.token || ''} onChange={(e) => setForm({ ...form, token: e.target.value })} />
              </div>
            )}
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('安装命令', 'Install Cmd')}</Label>
                <Input className="mono h-8 w-full" placeholder="npm ci" value={form.install_cmd || ''} onChange={(e) => setForm({ ...form, install_cmd: e.target.value })} />
              </div>
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('构建命令', 'Build Cmd')}</Label>
                <Input className="mono h-8 w-full" placeholder="npm run build" value={form.build_cmd || ''} onChange={(e) => setForm({ ...form, build_cmd: e.target.value })} />
              </div>
              <div>
                <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('启动命令', 'Start Cmd')}</Label>
                <Input className="mono h-8 w-full" placeholder="npm start" value={form.start_cmd || ''} onChange={(e) => setForm({ ...form, start_cmd: e.target.value })} />
              </div>
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('环境变量 (.env)', 'Environment (.env)')}</Label>
              <TextArea className="mono text-[11px] min-h-[80px] w-full" value={form.env || ''} onChange={(e) => setForm({ ...form, env: e.target.value })} />
            </div>
            {form.id && form.webhook_url && (
              <div className="panel-surface p-2.5 rounded-xl space-y-1.5 text-[11px] mono">
                <div className="flex items-center justify-between gap-2">
                  <span className="truncate">Webhook: {window.location.origin}{form.webhook_url}</span>
                  <Button size="sm" variant="outline" isIconOnly aria-label={t('复制 Webhook', 'Copy webhook')} onPress={async () => { await copyText(`${window.location.origin}${form.webhook_url}`); toast(t('已复制', 'Copied')) }}>
                    <Copy className="w-3 h-3" />
                  </Button>
                </div>
                {form.webhook_secret && (
                  <div className="flex items-center justify-between gap-2">
                    <span className="truncate">Secret: {form.webhook_secret}</span>
                    <Button size="sm" variant="outline" onPress={async () => { await api(`/api/v1/deploys/projects/${form.id}/rotate-webhook`, { method: 'POST' }); toast(t('Secret 已重置', 'Secret rotated')); void load() }}>
                      {t('重置', 'Rotate')}
                    </Button>
                  </div>
                )}
              </div>
            )}
            <div className="flex justify-end gap-2 pt-1">
              <Button size="sm" variant="outline" onPress={() => setEditOpen(false)}>{t('取消', 'Cancel')}</Button>
              <Button size="sm" variant="primary" isDisabled={saving || !form.name?.trim() || !form.repo_url?.trim()} onPress={() => void saveProject()}>
                {t('保存', 'Save')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {relProj && (
        <Modal title={`${t('发布历史', 'Releases')} · ${relProj.name}`} onClose={() => setRelProj(null)} widthClass="max-w-4xl">
          <div className="space-y-3">
            <div className="max-h-52 overflow-y-auto border border-[var(--border)] rounded-xl">
              <table className="panel-table">
                <thead>
                  <tr>
                    <th>{t('版本', 'Version')}</th>
                    <th>Commit</th>
                    <th>{t('状态', 'Status')}</th>
                    <th>{t('时间', 'Time')}</th>
                    <th className="text-right">{t('操作', 'Action')}</th>
                  </tr>
                </thead>
                <tbody>
                  {releases.length === 0 && (
                    <tr><td colSpan={5} className="text-center text-[var(--text-subtle)] py-6">{t('暂无发布记录', 'No releases')}</td></tr>
                  )}
                  {releases.map((r) => (
                    <tr key={r.id} className="cursor-pointer" onClick={() => setLogText(r.log_text || '')}>
                      <td className="mono font-medium">{r.version}</td>
                      <td className="mono text-[11px]">{(r.commit_sha || '').slice(0, 7)} {r.commit_msg}</td>
                      <td><Chip size="sm" variant="soft" className="mono">{r.status}</Chip></td>
                      <td className="mono text-[11px] text-[var(--text-muted)]">{fmtTime(r.started_at)}</td>
                      <td className="text-right" onClick={(e) => e.stopPropagation()}>
                        {!isViewer && r.id !== relProj.current_release_id && r.status === 'success' && (
                          <Button size="sm" variant="outline" onPress={() => rollback(relProj, r)}>
                            <RotateCcw className="w-3 h-3" />
                            {t('回滚', 'Rollback')}
                          </Button>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <pre className="term-log-box h-56 overflow-auto p-3 text-[11px] whitespace-pre-wrap">
              {logText || t('点击上方发布行查看构建日志', 'Select a release to inspect build logs')}
            </pre>
          </div>
        </Modal>
      )}
      {confirmDialog}
    </div>
  )
}
