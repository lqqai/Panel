import { useEffect, useState } from 'react'
import { Button, Input, Label } from '@heroui/react'
import { api, fmtBytes, fmtTime } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroCheckbox, HeroSelect, StatusDot, ViewportCard } from '../UiPrimitives'

interface IncRepo {
  id: string
  name: string
  engine: string
  repo_uri: string
  last_snapshot_at: number
  status: string
}

interface DRConfig {
  enabled: boolean
  storage_id: string
  interval_hours: number
  keep: number
  has_passphrase: boolean
  last_run_at: number
  last_status: string
  last_object: string
  last_error: string
}

interface DRHistoryItem {
  id: string
  source_name: string
  size_bytes: number
  status: string
  error_msg: string
  created_at: number
}

export function BackupExtensionsPanel({
  mode,
  storages,
  toast,
  isViewer,
}: {
  mode: 'incremental' | 'dr'
  storages: { id: string; name: string; type: string }[]
  toast: (m: string, err?: boolean) => void
  isViewer: boolean
}) {
  const { t } = useI18n()
  const [repos, setRepos] = useState<IncRepo[]>([])
  const [engines, setEngines] = useState<{ engine: string; installed: boolean; version: string }[]>([])
  const [rName, setRName] = useState('')
  const [rEngine, setREngine] = useState('restic')
  const [rUri, setRUri] = useState('/opt/panel/restic-repo')
  const [rPass, setRPass] = useState('')

  const [drCfg, setDrCfg] = useState<DRConfig>({
    enabled: false,
    storage_id: '',
    interval_hours: 24,
    keep: 7,
    has_passphrase: false,
    last_run_at: 0,
    last_status: '',
    last_object: '',
    last_error: '',
  })
  const [drPass, setDrPass] = useState('')
  const [drHistory, setDrHistory] = useState<DRHistoryItem[]>([])

  const load = async () => {
    if (mode === 'incremental') {
      const [rl, el] = await Promise.all([
        api<IncRepo[]>('/api/v1/backups/incremental/repos').catch(() => []),
        api<{ engine: string; installed: boolean; version: string }[]>('/api/v1/backups/incremental/engines').catch(() => []),
      ])
      setRepos(rl || [])
      setEngines(el || [])
    } else {
      const [cfg, hist] = await Promise.all([
        api<DRConfig>('/api/v1/backups/dr/config').catch(() => null),
        api<DRHistoryItem[]>('/api/v1/backups/dr/history').catch(() => []),
      ])
      if (cfg) setDrCfg(cfg)
      setDrHistory(hist || [])
    }
  }

  useEffect(() => {
    void load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [mode])

  if (mode === 'incremental') {
    return (
      <div className="space-y-4">
        <div className="flex flex-wrap gap-2 text-[12px]">
          {engines.map((e) => (
            <span key={e.engine} className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border)] bg-[var(--surface)] px-2.5 py-1 mono">
              <StatusDot ok={e.installed} />
              {e.engine}: {e.installed ? e.version || t('已安装', 'Installed') : t('未安装', 'Not installed')}
            </span>
          ))}
        </div>

        {!isViewer && (
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-2.5 items-end rounded-xl border border-[var(--border)] bg-[var(--surface)] p-3.5">
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('仓库名称', 'Repo Name')}</Label>
              <Input className="h-8 w-full" value={rName} onChange={(e) => setRName(e.target.value)} placeholder="nas-restic" />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('引擎', 'Engine')}</Label>
              <HeroSelect
                size="sm"
                value={rEngine}
                onChange={setREngine}
                options={[
                  { value: 'restic', label: 'Restic' },
                  { value: 'kopia', label: 'Kopia' },
                ]}
              />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('仓库 URI', 'Repo URI')}</Label>
              <Input className="h-8 w-full mono" value={rUri} onChange={(e) => setRUri(e.target.value)} placeholder="s3:https://.../repo" />
            </div>
            <div>
              <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('仓库密码', 'Password')}</Label>
              <Input className="h-8 w-full mono" type="password" value={rPass} onChange={(e) => setRPass(e.target.value)} placeholder="••••••" />
            </div>
            <Button
              size="sm"
              variant="primary"
              className="h-8"
              onPress={async () => {
                try {
                  await api('/api/v1/backups/incremental/repos', {
                    method: 'POST',
                    body: JSON.stringify({ name: rName, engine: rEngine, repo_uri: rUri, password: rPass }),
                  })
                  setRName('')
                  setRPass('')
                  toast(t('增量仓库已保存', 'Incremental repo saved'))
                  void load()
                } catch (e) {
                  toast((e as Error).message, true)
                }
              }}
            >
              {t('添加仓库', 'Add Repo')}
            </Button>
          </div>
        )}

        <ViewportCard header={<span className="text-[13px] font-semibold">{t('Restic / Kopia 增量去重仓库', 'Restic / Kopia Incremental Repositories')}</span>}>
          <div className="table-wrap">
          <table className="panel-table">
            <thead>
              <tr>
                <th>{t('名称', 'Name')}</th>
                <th>{t('引擎', 'Engine')}</th>
                <th>{t('仓库地址', 'URI')}</th>
                <th>{t('状态', 'Status')}</th>
                <th>{t('最近快照', 'Last Snapshot')}</th>
                <th className="text-right">{t('操作', 'Actions')}</th>
              </tr>
            </thead>
            <tbody>
              {repos.length === 0 ? (
                <tr>
                  <td colSpan={6} className="text-center text-[var(--text-subtle)] py-6">
                    {t('暂无增量备份仓库', 'No incremental repositories configured')}
                  </td>
                </tr>
              ) : (
                repos.map((r) => (
                  <tr key={r.id}>
                    <td className="font-medium">{r.name}</td>
                    <td className="mono">{r.engine}</td>
                    <td className="mono text-[12px] truncate max-w-[260px]">{r.repo_uri}</td>
                    <td>
                      <StatusDot ok={r.status === 'ok'} warn={r.status === 'error'} /> {r.status}
                    </td>
                    <td className="mono text-[12px]">{r.last_snapshot_at ? fmtTime(r.last_snapshot_at) : '-'}</td>
                    <td className="text-right space-x-1">
                      {!isViewer && (
                        <>
                          <Button
                            size="sm"
                            variant="outline"
                            onPress={async () => {
                              try {
                                await api(`/api/v1/backups/incremental/repos/${r.id}/init`, { method: 'POST' })
                                toast(t('初始化成功', 'Initialized'))
                                void load()
                              } catch (e) {
                                toast((e as Error).message, true)
                              }
                            }}
                          >
                            {t('初始化', 'Init')}
                          </Button>
                          <Button
                            size="sm"
                            variant="outline"
                            onPress={async () => {
                              try {
                                await api(`/api/v1/backups/incremental/repos/${r.id}/check`, { method: 'POST' })
                                toast(t('完整性校验通过', 'Integrity check passed'))
                              } catch (e) {
                                toast((e as Error).message, true)
                              }
                            }}
                          >
                            {t('校验', 'Check')}
                          </Button>
                          <Button
                            size="sm"
                            variant="danger-soft"
                            onPress={async () => {
                              try {
                                await api(`/api/v1/backups/incremental/repos/${r.id}`, {
                                  method: 'DELETE',
                                  headers: { 'X-Confirm-Action': 'true' },
                                })
                                void load()
                              } catch (e) {
                                toast((e as Error).message, true)
                              }
                            }}
                          >
                            {t('删除', 'Delete')}
                          </Button>
                        </>
                      )}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
          </div>
        </ViewportCard>
      </div>
    )
  }

  return (
    <div className="space-y-4">
      <div className="rounded-xl border border-[var(--border)] bg-[var(--surface)] p-4 space-y-3">
        <div className="flex items-center justify-between">
          <div>
            <div className="text-[14px] font-semibold">{t('主控端自动云端冷备（DR）', 'Master Cloud Disaster Recovery (DR)')}</div>
            <div className="text-[12px] text-[var(--text-subtle)]">
              {t('定时将 panel.db、master.key 与证书加密为 PNLMIG1 包上传至云存储，配合 install.sh --restore-from-s3 一键重建。', 'Periodically uploads encrypted PNLMIG1 master bundles for one-command restore via install.sh --restore-from-s3.')}
            </div>
          </div>
          <HeroCheckbox
            checked={drCfg.enabled}
            onChange={(v) => setDrCfg({ ...drCfg, enabled: v })}
            label={t('启用自动容灾', 'Enable Auto DR')}
          />
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3 items-end">
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('目标存储', 'Storage Target')}</Label>
            <HeroSelect
              size="sm"
              value={drCfg.storage_id || '__default__'}
              onChange={(v) => setDrCfg({ ...drCfg, storage_id: v === '__default__' ? '' : v })}
              options={[{ value: '__default__', label: t('默认存储', 'Default') }, ...storages.map((s) => ({ value: s.id, label: `${s.name} (${s.type})` }))]}
            />
          </div>
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('间隔（小时）', 'Interval (hours)')}</Label>
            <Input
              className="h-8 w-full mono"
              type="number"
              value={String(drCfg.interval_hours)}
              onChange={(e) => setDrCfg({ ...drCfg, interval_hours: Number(e.target.value) || 24 })}
            />
          </div>
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{t('保留份数', 'Keep Count')}</Label>
            <Input
              className="h-8 w-full mono"
              type="number"
              value={String(drCfg.keep)}
              onChange={(e) => setDrCfg({ ...drCfg, keep: Number(e.target.value) || 7 })}
            />
          </div>
          <div>
            <Label className="block text-[11px] text-[var(--text-muted)] mb-1">{drCfg.has_passphrase ? t('更新恢复口令（留空保持不变）', 'New Passphrase (optional)') : t('恢复口令（至少 8 位）', 'Passphrase (min 8 chars)')}</Label>
            <Input className="h-8 w-full mono" type="password" value={drPass} onChange={(e) => setDrPass(e.target.value)} placeholder="••••••••" />
          </div>
        </div>
        {!isViewer && (
          <div className="flex gap-2">
            <Button
              size="sm"
              onPress={async () => {
                try {
                  await api('/api/v1/backups/dr/config', {
                    method: 'PUT',
                    body: JSON.stringify({ ...drCfg, passphrase: drPass }),
                  })
                  setDrPass('')
                  toast(t('DR 策略已保存', 'DR policy saved'))
                  void load()
                } catch (e) {
                  toast((e as Error).message, true)
                }
              }}
            >
              {t('保存策略', 'Save Policy')}
            </Button>
            <Button
              size="sm"
              variant="outline"
              onPress={async () => {
                try {
                  await api('/api/v1/backups/dr/run', { method: 'POST', headers: { 'X-Confirm-Action': 'true' } })
                  toast(t('主控容灾备份已上传', 'DR backup uploaded'))
                  void load()
                } catch (e) {
                  toast((e as Error).message, true)
                }
              }}
            >
              {t('立即执行一次', 'Run Now')}
            </Button>
          </div>
        )}
      </div>

      <ViewportCard header={<span className="text-[13px] font-semibold">{t('容灾备份记录', 'DR Backup History')}</span>}>
        <div className="table-wrap">
        <table className="panel-table">
          <thead>
            <tr>
              <th>{t('对象名', 'Object')}</th>
              <th>{t('大小', 'Size')}</th>
              <th>{t('状态', 'Status')}</th>
              <th>{t('时间', 'Time')}</th>
            </tr>
          </thead>
          <tbody>
            {drHistory.length === 0 ? (
              <tr>
                <td colSpan={4} className="text-center text-[var(--text-subtle)] py-6">
                  {t('暂无 DR 备份记录', 'No DR backups yet')}
                </td>
              </tr>
            ) : (
              drHistory.map((h) => (
                <tr key={h.id}>
                  <td className="mono text-[12px]">{h.source_name}</td>
                  <td className="mono text-[12px]">{fmtBytes(h.size_bytes)}</td>
                  <td>
                    <StatusDot ok={h.status === 'success'} warn={h.status !== 'success'} /> {h.status}
                  </td>
                  <td className="mono text-[12px]">{fmtTime(h.created_at)}</td>
                </tr>
              ))
            )}
          </tbody>
        </table>
        </div>
      </ViewportCard>
    </div>
  )
}
