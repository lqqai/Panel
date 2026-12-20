import { Button, Input, Label, TextArea } from '@heroui/react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroCheckbox, HeroSelect, Modal } from '../UiPrimitives'
import { AppEnvFields, parseEnvSchema } from './AppEnvFields'
import type { AppTemplate, RegistryItem } from './containerHelpers'

export interface ContainerAuxModalsProps {
  t: ReturnType<typeof useI18n>['t']
  toast: (m: string, err?: boolean) => void
  onReload: () => void
  confirm: (opts: { title: string; message: string; danger?: boolean; confirmText?: string; onConfirm: () => Promise<void> | void }) => void
  mirrorsOpen: boolean
  setMirrorsOpen: (v: boolean) => void
  mirrorsText: string
  setMirrorsText: (v: string) => void
  registries: RegistryItem[]
  editingRegId: string
  setEditingRegId: (v: string) => void
  regUrl: string
  setRegUrl: (v: string) => void
  regUser: string
  setRegUser: (v: string) => void
  regPass: string
  setRegPass: (v: string) => void
  pullModal: boolean
  setPullModal: (v: boolean) => void
  pullRef: string
  setPullRef: (v: string) => void
  volModal: boolean
  setVolModal: (v: boolean) => void
  volName: string
  setVolName: (v: string) => void
  netModal: boolean
  setNetModal: (v: boolean) => void
  netName: string
  setNetName: (v: string) => void
  netDriver: string
  setNetDriver: (v: string) => void
  netSubnet: string
  setNetSubnet: (v: string) => void
  netGateway: string
  setNetGateway: (v: string) => void
  tplModal: boolean
  setTplModal: (v: boolean) => void
  tplName: string
  setTplName: (v: string) => void
  tplCategory: string
  setTplCategory: (v: string) => void
  tplYaml: string
  setTplYaml: (v: string) => void
  appInstTpl: AppTemplate | null
  setAppInstTpl: (v: AppTemplate | null) => void
  appInstName: string
  setAppInstName: (v: string) => void
  appInstEnv: string
  setAppInstEnv: (v: string) => void
  appInstPurge: boolean
  setAppInstPurge: (v: boolean) => void
  tplSyncModal: boolean
  setTplSyncModal: (v: boolean) => void
  tplSyncURL: string
  setTplSyncURL: (v: string) => void
  tplSyncing: boolean
  setTplSyncing: (v: boolean) => void
}

export function ContainerAuxModals(p: ContainerAuxModalsProps) {
  const { t, toast, onReload, confirm } = p
  return (
    <>
      {p.mirrorsOpen && (
        <Modal title={t('仓库与镜像加速配置', 'Registries & Mirrors')} onClose={() => p.setMirrorsOpen(false)} widthClass="max-w-xl">
          <div className="space-y-4">
            <div className="space-y-2">
              <Label className="block text-[11px] text-[var(--text-muted)]">{t('Docker daemon.json registry-mirrors (每行一个 URL)', 'Docker daemon.json registry-mirrors (one URL per line)')}</Label>
              <TextArea spellCheck={false} className="mono w-full min-h-[120px] text-[12px] leading-relaxed resize-y" value={p.mirrorsText} onChange={(e) => p.setMirrorsText(e.target.value)} placeholder="https://docker.1ms.run" />
              <div className="flex justify-end">
                <Button
                  size="sm"
                  variant="outline"
                  onPress={async () => {
                    const mirrors = p.mirrorsText.split('\n').map((s) => s.trim()).filter(Boolean)
                    await api('/api/v1/docker/registries', { method: 'POST', body: JSON.stringify({ mirrors }) })
                    toast(t('Docker 镜像加速已写入 daemon.json', 'Docker daemon mirrors updated'))
                  }}
                >
                  {t('仅保存镜像加速配置', 'Save Daemon Mirrors')}
                </Button>
              </div>
            </div>
            <div className="border-t border-[var(--border)] pt-3 space-y-2">
              <div className="text-[12px] font-medium">
                {p.editingRegId ? t('编辑私有仓库凭据', 'Edit Registry Credential') : t('新增私有仓库凭据 (ghcr.io / ACR / DockerHub)', 'Add Private Registry Credential')}
              </div>
              <Input className="mono h-8 w-full" placeholder="Registry URL (e.g. ghcr.io)" value={p.regUrl} onChange={(e) => p.setRegUrl(e.target.value)} />
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                <Input className="mono h-8 w-full" placeholder={t('用户名', 'Username')} value={p.regUser} onChange={(e) => p.setRegUser(e.target.value)} />
                <Input type="password" className="mono h-8 w-full" placeholder={p.editingRegId ? t('新密码 (留空保留原密码)', 'New password (blank to keep)') : t('密码 / Token', 'Password / Token')} value={p.regPass} onChange={(e) => p.setRegPass(e.target.value)} />
              </div>
              {p.registries.length > 0 && (
                <div className="space-y-1.5 pt-1">
                  {p.registries.map((r) => (
                    <div key={r.id} className="panel-surface px-2.5 py-1.5 flex items-center justify-between gap-2 text-[11px] mono">
                      <span className="truncate">{r.registry_url} ({r.username || '-'})</span>
                      <div className="flex items-center gap-1 shrink-0">
                        <Button size="sm" variant="outline" onPress={() => { p.setEditingRegId(r.id); p.setRegUrl(r.registry_url); p.setRegUser(r.username); p.setRegPass('') }}>
                          {t('编辑', 'Edit')}
                        </Button>
                        <Button
                          size="sm"
                          variant="outline"
                          onPress={() => {
                            confirm({
                              title: t('删除镜像仓库凭据', 'Delete Registry'),
                              message: t('确认删除仓库 {url} 的登录凭据？', 'Delete credentials for {url}?', { url: r.registry_url }),
                              danger: true,
                              onConfirm: async () => {
                                await api(`/api/v1/docker/registries/${encodeURIComponent(r.id)}`, { method: 'DELETE' })
                                if (p.editingRegId === r.id) {
                                  p.setEditingRegId(''); p.setRegUrl(''); p.setRegUser(''); p.setRegPass('')
                                }
                                toast(t('已删除仓库凭据', 'Registry deleted'))
                                onReload()
                              },
                            })
                          }}
                        >
                          {t('删除')}
                        </Button>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>
            <div className="flex justify-end gap-2">
              {p.editingRegId && (
                <Button size="sm" variant="outline" onPress={() => { p.setEditingRegId(''); p.setRegUrl(''); p.setRegUser(''); p.setRegPass('') }}>
                  {t('取消编辑', 'Cancel Edit')}
                </Button>
              )}
              <Button size="sm" variant="outline" onPress={() => p.setMirrorsOpen(false)}>{t('关闭')}</Button>
              <Button
                size="sm"
                variant="primary"
                isDisabled={!p.regUrl.trim()}
                onPress={async () => {
                  if (p.editingRegId) {
                    await api(`/api/v1/docker/registries/${encodeURIComponent(p.editingRegId)}`, {
                      method: 'PUT',
                      body: JSON.stringify({ registry_url: p.regUrl.trim(), username: p.regUser.trim(), password: p.regPass }),
                    })
                  } else {
                    await api('/api/v1/docker/registries', {
                      method: 'POST',
                      body: JSON.stringify({ registry_url: p.regUrl.trim(), username: p.regUser.trim(), password: p.regPass }),
                    })
                  }
                  toast(t('仓库凭据已保存', 'Registry credential saved'))
                  p.setEditingRegId(''); p.setRegUrl(''); p.setRegUser(''); p.setRegPass('')
                  onReload()
                }}
              >
                {p.editingRegId ? t('更新仓库凭据', 'Update Registry') : t('保存仓库凭据', 'Save Registry')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {p.pullModal && (
        <Modal title={t('拉取 Docker 镜像', 'Pull Docker Image')} onClose={() => p.setPullModal(false)} widthClass="max-w-md">
          <div className="space-y-3">
            <Input className="mono w-full h-8" placeholder="nginx:alpine" value={p.pullRef} onChange={(e) => p.setPullRef(e.target.value)} />
            <Button
              size="sm"
              variant="primary"
              fullWidth
              onPress={async () => {
                await api('/api/v1/docker/images/pull', { method: 'POST', body: JSON.stringify({ image: p.pullRef.trim() }) })
                toast(t('已提交拉取镜像任务', 'Image pull started'))
                p.setPullModal(false)
              }}
            >
              {t('开始拉取', 'Pull Image')}
            </Button>
          </div>
        </Modal>
      )}

      {p.volModal && (
        <Modal title={t('创建数据卷', 'Create Volume')} onClose={() => p.setVolModal(false)} widthClass="max-w-md">
          <div className="space-y-3">
            <Input className="mono w-full h-8" placeholder="app_data" value={p.volName} onChange={(e) => p.setVolName(e.target.value)} />
            <Button
              size="sm"
              variant="primary"
              fullWidth
              onPress={async () => {
                await api('/api/v1/docker/volumes', { method: 'POST', body: JSON.stringify({ name: p.volName.trim(), driver: 'local' }) })
                toast(t('数据卷已创建', 'Volume created'))
                p.setVolModal(false); p.setVolName('')
                onReload()
              }}
            >
              {t('创建', 'Create')}
            </Button>
          </div>
        </Modal>
      )}

      {p.netModal && (
        <Modal title={t('创建 Docker 网络', 'Create Docker Network')} onClose={() => p.setNetModal(false)} widthClass="max-w-md">
          <div className="space-y-3">
            <Input className="mono w-full h-8" placeholder={t('网络名称 e.g. app-net', 'Network name')} value={p.netName} onChange={(e) => p.setNetName(e.target.value)} />
            <HeroSelect
              value={p.netDriver}
              onChange={p.setNetDriver}
              options={[
                { value: 'bridge', label: 'bridge' },
                { value: 'macvlan', label: 'macvlan' },
                { value: 'overlay', label: 'overlay' },
              ]}
            />
            <Input className="mono w-full h-8" placeholder={t('子网 (可选) e.g. 172.28.0.0/16', 'Subnet (optional)')} value={p.netSubnet} onChange={(e) => p.setNetSubnet(e.target.value)} />
            <Input className="mono w-full h-8" placeholder={t('网关 (可选) e.g. 172.28.0.1', 'Gateway (optional)')} value={p.netGateway} onChange={(e) => p.setNetGateway(e.target.value)} />
            <Button
              size="sm"
              variant="primary"
              fullWidth
              onPress={async () => {
                await api('/api/v1/docker/networks', {
                  method: 'POST',
                  body: JSON.stringify({ name: p.netName.trim(), driver: p.netDriver, subnet: p.netSubnet.trim(), gateway: p.netGateway.trim() }),
                })
                toast(t('网络已创建', 'Network created'))
                p.setNetModal(false); p.setNetName('')
                onReload()
              }}
            >
              {t('创建网络', 'Create Network')}
            </Button>
          </div>
        </Modal>
      )}

      {p.tplModal && (
        <Modal title={t('保存自定义应用模板', 'Save Custom App Template')} onClose={() => p.setTplModal(false)} widthClass="max-w-lg">
          <div className="space-y-3">
            <Input className="w-full h-8" placeholder={t('模板名称', 'Template Name')} value={p.tplName} onChange={(e) => p.setTplName(e.target.value)} />
            <Input className="w-full h-8" placeholder={t('分类', 'Category')} value={p.tplCategory} onChange={(e) => p.setTplCategory(e.target.value)} />
            <TextArea aria-label="Compose YAML" className="mono w-full min-h-[160px] text-[12px]" value={p.tplYaml} onChange={(e) => p.setTplYaml(e.target.value)} />
            <Button
              size="sm"
              variant="primary"
              fullWidth
              onPress={async () => {
                await api('/api/v1/apps/templates', {
                  method: 'POST',
                  body: JSON.stringify({ name: p.tplName.trim(), category: p.tplCategory.trim(), compose_yaml: p.tplYaml }),
                })
                toast(t('已保存自定义模板', 'Custom template saved'))
                p.setTplModal(false)
                onReload()
              }}
            >
              {t('保存模板', 'Save Template')}
            </Button>
          </div>
        </Modal>
      )}

      {p.appInstTpl && (
        <Modal title={`${t('部署应用', 'Deploy App')} · ${p.appInstTpl.name}`} onClose={() => p.setAppInstTpl(null)} widthClass="max-w-md">
          <div className="space-y-3">
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('实例 / 编排名称', 'Stack Name')}</Label>
              <Input className="mono h-8 w-full" value={p.appInstName} onChange={(e) => p.setAppInstName(e.target.value)} />
            </div>
            <AppEnvFields schema={parseEnvSchema(p.appInstTpl.env_schema_json)} envText={p.appInstEnv} onChangeEnvText={p.setAppInstEnv} />
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('环境变量 (.env)', 'Environment (.env)')}</Label>
              <TextArea spellCheck={false} className="mono w-full min-h-[110px] text-[12px]" value={p.appInstEnv} onChange={(e) => p.setAppInstEnv(e.target.value)} />
            </div>
            <div className="p-2.5 rounded-xl bg-amber-500/10 border border-amber-500/30 text-[11px]">
              <HeroCheckbox checked={p.appInstPurge} onChange={p.setAppInstPurge} label={t('部署前清空同名编排的旧数据卷与工作目录残留', 'Purge existing data volumes and residual files for a stack with the same name')} />
            </div>
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => p.setAppInstTpl(null)}>{t('取消')}</Button>
              <Button
                size="sm"
                variant={p.appInstPurge ? 'danger' : 'primary'}
                onPress={async () => {
                  const tpl = p.appInstTpl!
                  const targetName = p.appInstName.trim() || `${tpl.slug}-1`
                  const doInstallApp = async () => {
                    await api('/api/v1/apps/install', {
                      method: 'POST',
                      confirm: p.appInstPurge,
                      body: JSON.stringify({
                        slug: tpl.slug,
                        name: targetName,
                        env: p.appInstEnv,
                        ...(p.appInstPurge ? { purge_data: true } : {}),
                      }),
                    })
                    toast(t('已发起 {name} 部署任务', 'Deployment started for {name}', { name: tpl.name }))
                    p.setAppInstTpl(null)
                    p.setAppInstPurge(false)
                  }
                  if (p.appInstPurge) {
                    confirm({
                      title: t('确认清空旧数据并部署应用', 'Purge Old Data & Deploy App'),
                      message: t('将对同名编排 {name} 执行 docker compose down -v 并删除工作目录内除 docker-compose.yml / .env 外的残留数据文件（不可恢复）。', 'This will run docker compose down -v and wipe residual data files for stack {name} before deploying.', { name: targetName }),
                      danger: true,
                      confirmText: t('确认清空并部署', 'Purge & Deploy'),
                      onConfirm: doInstallApp,
                    })
                    return
                  }
                  await doInstallApp()
                }}
              >
                {p.appInstPurge ? t('清空数据并部署', 'Purge & Deploy') : t('确认部署', 'Deploy')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {p.tplSyncModal && (
        <Modal title={t('从远程 JSON 源同步应用模板', 'Import App Templates Feed')} onClose={() => p.setTplSyncModal(false)} widthClass="max-w-md">
          <div className="space-y-3">
            <div className="text-[11px] text-[var(--text-muted)] leading-relaxed">
              {t('输入返回 JSON 数组（或 {"templates":[...]}）的 HTTP/HTTPS 地址，将增量导入或更新非内置自定义模板（上限 2 MiB）。', 'Enter an HTTP/HTTPS URL returning a JSON array (or {"templates":[...]}) of compose templates (max 2 MiB).')}
            </div>
            <Input className="mono h-8 w-full" placeholder="https://example.com/panel-templates.json" value={p.tplSyncURL} onChange={(e) => p.setTplSyncURL(e.target.value)} />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => p.setTplSyncModal(false)}>{t('取消')}</Button>
              <Button
                size="sm"
                variant="primary"
                isDisabled={p.tplSyncing || !p.tplSyncURL.trim()}
                onPress={async () => {
                  p.setTplSyncing(true)
                  try {
                    const res = await api<{ imported: number; updated: number; total: number }>('/api/v1/apps/templates/sync', {
                      method: 'POST',
                      nodeId: 'local',
                      body: JSON.stringify({ url: p.tplSyncURL.trim() }),
                    })
                    toast(t('已同步模板：新增 {a}，更新 {b}', 'Templates synced: +{a}, updated {b}', { a: res.imported, b: res.updated }))
                    p.setTplSyncModal(false)
                    onReload()
                  } finally {
                    p.setTplSyncing(false)
                  }
                }}
              >
                {p.tplSyncing ? t('同步中...', 'Syncing...') : t('立即同步', 'Sync Now')}
              </Button>
            </div>
          </div>
        </Modal>
      )}
    </>
  )
}
