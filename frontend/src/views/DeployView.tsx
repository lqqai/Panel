import { useEffect, useState } from 'react'
import { Button, Card, Chip, Input, Label, TextArea } from '@heroui/react'
import { Copy, Globe, History, KeyRound, Play, Plus, RotateCcw, Trash2 } from 'lucide-react'
import { api, copyText, fmtTime, getActiveNodeId } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { HeroSelect, Modal, StatusDot, useConfirmDialog } from '../components/UiPrimitives'

interface DeployProject {
  id: string
  node_id: string
  name: string
  repo_url: string
  branch: string
  auth_type: 'none' | 'token' | 'deploy_key'
  deploy_pub_key: string
  runtime: 'node' | 'python' | 'go' | 'static'
  runtime_version: string
  root_dir: string
  install_cmd: string
  build_cmd: string
  start_cmd: string
  listen_port: number
  health_path: string
  keep_releases: number
  website_id: string
  status: string
  last_deploy_at: number
  last_error: string
  webhook_url: string
  webhook_secret: string
  env: string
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

const DEFAULTS: Record<string, { install: string; build: string; start: string }> = {
  node: { install: 'npm ci || npm install', build: 'npm run build', start: 'npm start' },
  python: { install: 'python3 -m venv .venv && .venv/bin/pip install -r requirements.txt', build: '', start: '.venv/bin/python app.py' },
  go: { install: 'go mod download', build: 'go build -o app .', start: './app' },
  static: { install: '', build: '', start: '' },
}

export function DeployView({
  toast,
  isViewer,
}: {
  toast: (m: string, err?: boolean) => void
  isViewer: boolean
}) {
  const { t } = useI18n()
  const { confirm, confirmDialog } = useConfirmDialog()
  const [projects, setProjects] = useState<DeployProject[]>([])
  const [editModal, setEditModal] = useState(false)
  const [form, setForm] = useState<Partial<DeployProject> & { token?: string }>({
    name: '', repo_url: '', branch: 'main', auth_type: 'none', runtime: 'node',
    install_cmd: DEFAULTS.node.install, build_cmd: DEFAULTS.node.build, start_cmd: DEFAULTS.node.start,
    listen_port: 3000, health_path: '/', keep_releases: 5, env: '', token: '',
  })
  const [relModal, setRelModal] = useState<{ proj: DeployProject; items: DeployRelease[] } | null>(null)
  const [bindModal, setBindModal] = useState<DeployProject | null>(null)
  const [bindDomain, setBindDomain] = useState('')

  const load = async () => {
    try {
      const list = await api<DeployProject[]>('/api/v1/deploys/projects', { nodeId: 'local' })
      setProjects(list || [])
    } catch {
      // handled
    }
  }

  useEffect(() => {
    load()
    const onDone = () => load()
    window.addEventListener('panel:task-finished', onDone)
    return () => window.removeEventListener('panel:task-finished', onDone)
  }, [])

  const openNew = () => {
    setForm({
      name: '', repo_url: '', branch: 'main', auth_type: 'none', runtime: 'node',
      runtime_version: '', root_dir: '',
      install_cmd: DEFAULTS.node.install, build_cmd: DEFAULTS.node.build, start_cmd: DEFAULTS.node.start,
      listen_port: 3000, health_path: '/', keep_releases: 5, env: '', token: '',
    })
    setEditModal(true)
  }

  const openEdit = (p: DeployProject) => {
    setForm({ ...p, token: '' })
    setEditModal(true)
  }

  const saveProject = async () => {
    const path = form.id ? `/api/v1/deploys/projects/${encodeURIComponent(form.id)}` : '/api/v1/deploys/projects'
    await api(path, {
      method: form.id ? 'PUT' : 'POST',
      nodeId: 'local',
      body: JSON.stringify({ ...form, node_id: form.node_id || getActiveNodeId() || 'local' }),
    })
    toast(t('部署项目已保存', 'Deploy project saved'))
    setEditModal(false)
    load()
  }

  const triggerDeploy = async (p: DeployProject) => {
    await api(`/api/v1/deploys/projects/${encodeURIComponent(p.id)}/deploy`, { method: 'POST', nodeId: 'local' })
    toast(t('发布任务已启动，请在任务抽屉查看实时构建日志', 'Deploy started; view logs in Tasks drawer'))
    load()
  }

  const openReleases = async (p: DeployProject) => {
    const items = await api<DeployRelease[]>(`/api/v1/deploys/projects/${encodeURIComponent(p.id)}/releases`, { nodeId: 'local' })
    setRelModal({ proj: p, items: items || [] })
  }

  const rollback = (p: DeployProject, rel: DeployRelease) => {
    confirm({
      title: t('回滚版本', 'Rollback Release'),
      message: t(`确认将「${p.name}」回滚至版本 ${rel.version} (${rel.commit_sha || '-'})？`, `Rollback "${p.name}" to ${rel.version}?`),
      danger: true,
      onConfirm: async () => {
        await api(`/api/v1/deploys/projects/${encodeURIComponent(p.id)}/rollback`, {
          method: 'POST',
          nodeId: 'local',
          confirm: true,
          body: JSON.stringify({ release_id: rel.id }),
        })
        toast(t('已回滚至目标版本', 'Rolled back'))
        setRelModal(null)
        load()
      },
    })
  }

  const removeProject = (p: DeployProject) => {
    confirm({
      title: t('删除部署项目', 'Delete Project'),
      message: t(`确认删除项目「${p.name}」及历史记录？`, `Delete project "${p.name}"?`),
      danger: true,
      onConfirm: async () => {
        await api(`/api/v1/deploys/projects/${encodeURIComponent(p.id)}`, { method: 'DELETE', nodeId: 'local', confirm: true })
        toast(t('已删除', 'Deleted'))
        load()
      },
    })
  }

  const bindSite = async () => {
    if (!bindModal || !bindDomain.trim()) return
    await api(`/api/v1/deploys/projects/${encodeURIComponent(bindModal.id)}/website`, {
      method: 'POST',
      nodeId: bindModal.node_id || 'local',
      body: JSON.stringify({ domain: bindDomain.trim() }),
    })
    toast(t('已创建反向代理/静态站点并绑定域名', 'Website created & bound'))
    setBindModal(null)
    setBindDomain('')
    load()
  }

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="text-[12px] text-[var(--text-muted)]">
          {t('从 Git 仓库拉取代码 → 托管运行时构建 → 原子切换软链 → 健康检查失败自动回滚。', 'Clone → Build with managed runtime → Atomic symlink switch → Health check with auto-rollback.')}
        </div>
        {!isViewer && (
          <Button size="sm" variant="primary" onPress={openNew}>
            <Plus className="w-3.5 h-3.5 mr-1" />
            {t('新建部署项目', 'New Project')}
          </Button>
        )}
      </div>

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
        {projects.map((p) => (
          <Card key={p.id} className="panel-card p-4 space-y-2.5">
            <div className="flex items-start justify-between gap-2">
              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <StatusDot ok={p.status === 'running'} warn={p.status === 'deploying' || p.status === 'idle'} />
                  <span className="font-semibold text-[13px] mono">{p.name}</span>
                  <Chip size="sm" variant="soft" className="mono text-[10px]">{p.runtime}{p.runtime_version ? ` ${p.runtime_version}` : ''}</Chip>
                  <Chip size="sm" variant="soft" className="mono text-[10px]">{p.node_id}</Chip>
                </div>
                <div className="mono text-[11px] text-[var(--text-muted)] truncate mt-0.5">{p.repo_url} @ {p.branch}</div>
              </div>
              <Chip size="sm" variant="soft" className="mono text-[10px] shrink-0">{p.status}</Chip>
            </div>

            <div className="text-[11px] text-[var(--text-subtle)] mono flex flex-wrap gap-x-3 gap-y-0.5">
              {p.listen_port > 0 && <span>:{p.listen_port}{p.health_path || ''}</span>}
              <span>{t('最近发布', 'Last')}: {p.last_deploy_at ? fmtTime(p.last_deploy_at) : '-'}</span>
              {p.last_error && <span className="text-red-500">{p.last_error}</span>}
            </div>

            {!isViewer && p.deploy_pub_key && (
              <div className="panel-surface p-2 rounded-lg flex items-center justify-between gap-2 text-[10px] mono">
                <span className="truncate"><KeyRound className="w-3 h-3 inline mr-1" />{p.deploy_pub_key}</span>
                <Button size="sm" variant="outline" onPress={() => { copyText(p.deploy_pub_key); toast(t('已复制部署公钥', 'Deploy key copied')) }}>
                  <Copy className="w-3 h-3" />
                </Button>
              </div>
            )}

            {!isViewer && (
              <div className="panel-surface p-2 rounded-lg text-[10px] mono flex flex-wrap items-center justify-between gap-2">
                <span className="truncate">Webhook: {p.webhook_url}</span>
                <div className="flex gap-1">
                  <Button size="sm" variant="outline" onPress={() => { copyText(window.location.origin + p.webhook_url); toast(t('已复制 Webhook URL', 'URL copied')) }}>
                    URL
                  </Button>
                  <Button size="sm" variant="outline" onPress={() => { copyText(p.webhook_secret); toast(t('已复制 Webhook Secret', 'Secret copied')) }}>
                    Secret
                  </Button>
                </div>
              </div>
            )}

            <div className="flex flex-wrap justify-end gap-1.5 pt-1 border-t border-[var(--border)]">
              <Button size="sm" variant="outline" onPress={() => openReleases(p)}>
                <History className="w-3.5 h-3.5 mr-1" />
                {t('版本', 'Releases')}
              </Button>
              {!isViewer && (
                <>
                  <Button size="sm" variant="outline" onPress={() => { setBindDomain(''); setBindModal(p) }}>
                    <Globe className="w-3.5 h-3.5 mr-1" />
                    {t('绑定域名', 'Bind Domain')}
                  </Button>
                  <Button size="sm" variant="outline" onPress={() => openEdit(p)}>{t('编辑', 'Edit')}</Button>
                  <Button size="sm" variant="primary" onPress={() => triggerDeploy(p)}>
                    <Play className="w-3.5 h-3.5 mr-1" />
                    {t('立即部署', 'Deploy')}
                  </Button>
                  <Button size="sm" variant="outline" className="text-red-500" onPress={() => removeProject(p)}>
                    <Trash2 className="w-3.5 h-3.5" />
                  </Button>
                </>
              )}
            </div>
          </Card>
        ))}
        {projects.length === 0 && (
          <Card className="col-span-full panel-card p-8 text-center text-[12px] text-[var(--text-muted)]">
            {t('暂无 Git 部署项目，点击右上角创建第一个自动发布流水线。', 'No Git deploy projects yet.')}
          </Card>
        )}
      </div>

      {editModal && (
        <Modal title={form.id ? t('编辑部署项目', 'Edit Deploy Project') : t('新建 Git 部署项目', 'New Git Deploy Project')} onClose={() => setEditModal(false)} widthClass="max-w-2xl">
          <div className="space-y-3">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
              <div>
                <Label className="text-[11px] mb-1 block">{t('项目名（小写英文/数字/-）', 'Project Name')}</Label>
                <Input className="mono h-8 w-full" placeholder="my-web-app" value={form.name || ''} onChange={(e) => setForm({ ...form, name: e.target.value })} />
              </div>
              <div>
                <Label className="text-[11px] mb-1 block">{t('分支 / Tag', 'Branch / Tag')}</Label>
                <Input className="mono h-8 w-full" placeholder="main" value={form.branch || 'main'} onChange={(e) => setForm({ ...form, branch: e.target.value })} />
              </div>
            </div>
            <div>
              <Label className="text-[11px] mb-1 block">{t('Git 仓库地址 (HTTPS 或 git@ SSH)', 'Repository URL')}</Label>
              <Input className="mono h-8 w-full" placeholder="https://github.com/org/repo.git" value={form.repo_url || ''} onChange={(e) => setForm({ ...form, repo_url: e.target.value })} />
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
              <div>
                <Label className="text-[11px] mb-1 block">{t('认证方式', 'Auth')}</Label>
                <HeroSelect
                  value={form.auth_type || 'none'}
                  onChange={(v) => setForm({ ...form, auth_type: v as DeployProject['auth_type'] })}
                  options={[
                    { value: 'none', label: t('公开仓库', 'None (public)') },
                    { value: 'token', label: 'HTTPS Token' },
                    { value: 'deploy_key', label: t('Ed25519 部署密钥', 'Deploy Key (SSH)') },
                  ]}
                />
              </div>
              <div>
                <Label className="text-[11px] mb-1 block">{t('运行时', 'Runtime')}</Label>
                <HeroSelect
                  value={form.runtime || 'node'}
                  onChange={(v) => {
                    const d = DEFAULTS[v] || DEFAULTS.static
                    setForm({ ...form, runtime: v as DeployProject['runtime'], install_cmd: d.install, build_cmd: d.build, start_cmd: d.start })
                  }}
                  options={[
                    { value: 'node', label: 'Node.js' },
                    { value: 'python', label: 'Python' },
                    { value: 'go', label: 'Go' },
                    { value: 'static', label: t('静态站点', 'Static') },
                  ]}
                />
              </div>
              <div>
                <Label className="text-[11px] mb-1 block">{t('运行时版本（可选）', 'Version (optional)')}</Label>
                <Input className="mono h-8 w-full" placeholder="22.14.0" value={form.runtime_version || ''} onChange={(e) => setForm({ ...form, runtime_version: e.target.value })} />
              </div>
            </div>
            {form.auth_type === 'token' && (
              <div>
                <Label className="text-[11px] mb-1 block">HTTPS Access Token</Label>
                <Input type="password" className="mono h-8 w-full" value={form.token || ''} onChange={(e) => setForm({ ...form, token: e.target.value })} />
              </div>
            )}
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
              <div>
                <Label className="text-[11px] mb-1 block">{t('子目录 (可选)', 'Root Subdir')}</Label>
                <Input className="mono h-8 w-full" placeholder="apps/web" value={form.root_dir || ''} onChange={(e) => setForm({ ...form, root_dir: e.target.value })} />
              </div>
              <div>
                <Label className="text-[11px] mb-1 block">{t('监听端口', 'Listen Port')}</Label>
                <Input type="number" className="mono h-8 w-full" value={String(form.listen_port ?? 0)} onChange={(e) => setForm({ ...form, listen_port: parseInt(e.target.value, 10) || 0 })} />
              </div>
              <div>
                <Label className="text-[11px] mb-1 block">{t('健康检查路径', 'Health Path')}</Label>
                <Input className="mono h-8 w-full" placeholder="/health" value={form.health_path || ''} onChange={(e) => setForm({ ...form, health_path: e.target.value })} />
              </div>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
              <div>
                <Label className="text-[11px] mb-1 block">{t('安装命令', 'Install Cmd')}</Label>
                <Input className="mono h-8 w-full" value={form.install_cmd || ''} onChange={(e) => setForm({ ...form, install_cmd: e.target.value })} />
              </div>
              <div>
                <Label className="text-[11px] mb-1 block">{t('构建命令', 'Build Cmd')}</Label>
                <Input className="mono h-8 w-full" value={form.build_cmd || ''} onChange={(e) => setForm({ ...form, build_cmd: e.target.value })} />
              </div>
              <div>
                <Label className="text-[11px] mb-1 block">{t('启动命令', 'Start Cmd')}</Label>
                <Input className="mono h-8 w-full" value={form.start_cmd || ''} onChange={(e) => setForm({ ...form, start_cmd: e.target.value })} />
              </div>
            </div>
            <div>
              <Label className="text-[11px] mb-1 block">{t('环境变量 .env（加密保存）', 'Environment (.env, encrypted)')}</Label>
              <TextArea className="mono text-[11px] w-full min-h-[70px]" placeholder="NODE_ENV=production" value={form.env || ''} onChange={(e) => setForm({ ...form, env: e.target.value })} />
            </div>
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setEditModal(false)}>{t('取消', 'Cancel')}</Button>
              <Button size="sm" variant="primary" onPress={saveProject}>{t('保存项目', 'Save Project')}</Button>
            </div>
          </div>
        </Modal>
      )}

      {relModal && (
        <Modal title={`${t('发布历史', 'Releases')} · ${relModal.proj.name}`} onClose={() => setRelModal(null)} widthClass="max-w-2xl">
          <div className="space-y-2 max-h-96 overflow-y-auto">
            {relModal.items.map((rel) => (
              <div key={rel.id} className="panel-surface p-3 rounded-lg space-y-1.5">
                <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] mono">
                  <div className="flex items-center gap-2">
                    <Chip size="sm" variant="soft" color={rel.status === 'success' ? 'success' : rel.status === 'running' ? 'warning' : 'danger'}>{rel.status}</Chip>
                    <span>{rel.version}</span>
                    {rel.commit_sha && <span className="text-[var(--text-muted)]">{rel.commit_sha}</span>}
                    <span className="text-[var(--text-subtle)]">{fmtTime(rel.started_at)}</span>
                  </div>
                  {!isViewer && rel.status === 'success' && (
                    <Button size="sm" variant="outline" onPress={() => rollback(relModal.proj, rel)}>
                      <RotateCcw className="w-3 h-3 mr-1" />
                      {t('回滚到此版本', 'Rollback')}
                    </Button>
                  )}
                </div>
                {rel.commit_msg && <div className="text-[11px] text-[var(--text-muted)]">{rel.commit_msg}</div>}
                {rel.log_text && (
                  <pre className="mono text-[10px] max-h-32 overflow-auto p-2 rounded bg-[var(--bg-elevated)] border border-[var(--border)] whitespace-pre-wrap break-all">
                    {rel.log_text}
                  </pre>
                )}
              </div>
            ))}
            {relModal.items.length === 0 && <div className="text-center text-[12px] text-[var(--text-muted)] py-6">{t('暂无发布记录', 'No releases yet')}</div>}
          </div>
        </Modal>
      )}

      {bindModal && (
        <Modal title={`${t('绑定域名站点', 'Bind Domain')} · ${bindModal.name}`} onClose={() => setBindModal(null)} widthClass="max-w-md">
          <div className="space-y-3">
            <div className="text-[11px] text-[var(--text-muted)]">
              {bindModal.runtime === 'static'
                ? t('将创建静态站点指向 current 发布目录。', 'Creates a static site pointing to the current symlink.')
                : t(`将创建反向代理指向 127.0.0.1:${bindModal.listen_port}。`, `Creates a reverse proxy to 127.0.0.1:${bindModal.listen_port}.`)}
            </div>
            <Input className="mono h-8 w-full" placeholder="app.example.com" value={bindDomain} onChange={(e) => setBindDomain(e.target.value)} />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setBindModal(null)}>{t('取消', 'Cancel')}</Button>
              <Button size="sm" variant="primary" onPress={bindSite}>{t('创建并绑定', 'Create & Bind')}</Button>
            </div>
          </div>
        </Modal>
      )}
      {confirmDialog}
    </div>
  )
}
