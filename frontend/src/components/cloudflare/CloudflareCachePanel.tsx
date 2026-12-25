import { useCallback, useEffect, useState } from 'react'
import { Button, Chip, Input, Label, Spinner, TextArea } from '@heroui/react'
import { Trash2 } from 'lucide-react'
import { api, fmtTime } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroSelect, HeroSwitch, ViewportCard } from '../UiPrimitives'
import { parseLineList } from './cfHelpers'
import type { CFPurgeHook, CFPurgeResult } from './cfTypes'

type ConfirmFn = (opts: { title: string; message: string; danger?: boolean; confirmText?: string; onConfirm: () => Promise<void> | void }) => void

interface DeployProjOpt {
  id: string
  name: string
}

export function CloudflareCachePanel({
  accountId,
  zoneId,
  zoneName,
  isViewer,
  toast,
  confirm,
}: {
  accountId: string
  zoneId: string
  zoneName: string
  isViewer: boolean
  toast: (m: string, err?: boolean) => void
  confirm: ConfirmFn
}) {
  const { t } = useI18n()
  const [mode, setMode] = useState<'files' | 'hosts' | 'prefixes' | 'tags'>('files')
  const [rawInput, setRawInput] = useState('')
  const [purging, setPurging] = useState(false)

  const [hooks, setHooks] = useState<CFPurgeHook[]>([])
  const [projects, setProjects] = useState<DeployProjOpt[]>([])
  const [hookProject, setHookProject] = useState('')
  const [hookMode, setHookMode] = useState<'everything' | 'hosts'>('everything')
  const [hookHosts, setHookHosts] = useState('')
  const [savingHook, setSavingHook] = useState(false)

  const purgeURL = `/api/v1/cloudflare/accounts/${encodeURIComponent(accountId)}/zones/${encodeURIComponent(zoneId)}/purge`

  const loadHooks = useCallback(async () => {
    try {
      const list = await api<CFPurgeHook[]>('/api/v1/cloudflare/purge-hooks', { nodeId: 'local', silentError: true })
      setHooks(Array.isArray(list) ? list : [])
    } catch {
      setHooks([])
    }
  }, [])

  useEffect(() => {
    void loadHooks()
    api<DeployProjOpt[]>('/api/v1/deploys/projects', { silentError: true })
      .then((list) => {
        if (Array.isArray(list)) setProjects(list)
      })
      .catch(() => {})
  }, [loadHooks])

  const purgeSelective = async () => {
    const items = parseLineList(rawInput)
    if (items.length === 0) {
      toast(t('请输入至少一项待清除目标', 'Enter at least one item to purge'), true)
      return
    }
    setPurging(true)
    try {
      const res = await api<CFPurgeResult>(purgeURL, {
        method: 'POST',
        confirm: true,
        nodeId: 'local',
        body: JSON.stringify({ [mode]: items }),
      })
      toast(t('缓存清除已提交：{n} 项（{b} 批）', 'Purge submitted: {n} items ({b} batch)', { n: res.items, b: res.batches }))
      setRawInput('')
    } catch {
      // handled
    } finally {
      setPurging(false)
    }
  }

  const purgeEverything = () => {
    confirm({
      title: t('清除全站缓存', 'Purge Everything'),
      message: t(
        '将立即清空区域 {zone} 的全部边缘缓存，短期内回源流量可能明显上升。',
        'Clears the entire edge cache for zone {zone}. Origin load may spike briefly.',
        { zone: zoneName || zoneId },
      ),
      danger: true,
      confirmText: t('确认清空', 'Purge Everything'),
      onConfirm: async () => {
        setPurging(true)
        try {
          await api(purgeURL, { method: 'POST', confirm: true, nodeId: 'local', body: JSON.stringify({ everything: true }) })
          toast(t('已提交全站缓存清除请求', 'Full zone purge requested'))
        } finally {
          setPurging(false)
        }
      },
    })
  }

  const addHook = async () => {
    const pid = hookProject.trim()
    if (!pid) {
      toast(t('请选择或输入部署项目 ID', 'Select or enter a deploy project ID'), true)
      return
    }
    const hosts = hookMode === 'hosts' ? parseLineList(hookHosts) : []
    if (hookMode === 'hosts' && hosts.length === 0) {
      toast(t('按主机名清除时请至少填写一个域名', 'Enter at least one hostname for host mode'), true)
      return
    }
    setSavingHook(true)
    try {
      await api('/api/v1/cloudflare/purge-hooks', {
        method: 'POST',
        confirm: true,
        nodeId: 'local',
        body: JSON.stringify({ project_id: pid, account_ref: accountId, zone_id: zoneId, mode: hookMode, hosts, enabled: true }),
      })
      toast(t('已添加部署后自动清缓存规则', 'Auto-purge hook saved'))
      setHookProject('')
      setHookHosts('')
      await loadHooks()
    } catch {
      // handled
    } finally {
      setSavingHook(false)
    }
  }

  const zoneHooks = hooks.filter((h) => h.zone_id === zoneId)

  return (
    <div className="flex-1 min-h-0 flex flex-col gap-3 overflow-y-auto">
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
        <div className="panel-surface p-4 space-y-3">
          <div className="flex items-center justify-between gap-2">
            <h3 className="text-[13px] font-semibold">{t('精准清除缓存', 'Selective Purge')}</h3>
            <HeroSelect
              className="w-36"
              value={mode}
              onChange={(v) => setMode(v as typeof mode)}
              options={[
                { value: 'files', label: t('按 URL', 'By URL') },
                { value: 'hosts', label: t('按主机名', 'By Host') },
                { value: 'prefixes', label: t('按前缀', 'By Prefix') },
                { value: 'tags', label: t('按 Cache-Tag', 'By Tag') },
              ]}
            />
          </div>
          <TextArea
            className="mono w-full min-h-[110px] text-[12px]"
            placeholder={
              mode === 'files'
                ? 'https://example.com/app.js\nhttps://example.com/style.css'
                : mode === 'hosts'
                  ? 'www.example.com\nstatic.example.com'
                  : mode === 'prefixes'
                    ? 'example.com/assets/'
                    : 'release-v1'
            }
            value={rawInput}
            onChange={(e) => setRawInput(e.target.value)}
          />
          {!isViewer && (
            <div className="flex flex-wrap items-center justify-between gap-2">
              <Button size="sm" variant="danger-soft" isDisabled={purging} onPress={purgeEverything}>
                {t('清除全部缓存', 'Purge Everything')}
              </Button>
              <Button size="sm" variant="primary" isDisabled={purging} onPress={() => void purgeSelective()}>
                {purging && <Spinner size="sm" color="current" />}
                {t('执行精准清除', 'Purge Items')}
              </Button>
            </div>
          )}
        </div>

        <div className="panel-surface p-4 space-y-3">
          <h3 className="text-[13px] font-semibold">{t('Git 部署后自动清缓存', 'Auto-Purge After Git Deploy')}</h3>
          <p className="text-[11.5px] text-[var(--text-muted)]">
            {t('绑定的 Git 部署项目每次发布成功后，主控会自动清除对应 Cloudflare 区域或域名缓存。', 'Automatically purges cache after a linked Git deployment succeeds.')}
          </p>
          {!isViewer && (
            <div className="space-y-2.5">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                <div className="space-y-1">
                  <Label>{t('部署项目', 'Deploy Project')}</Label>
                  {projects.length > 0 ? (
                    <HeroSelect
                      value={hookProject}
                      onChange={setHookProject}
                      options={[
                        { value: '', label: t('选择项目…', 'Select project…') },
                        ...projects.map((p) => ({ value: p.id, label: p.name })),
                      ]}
                    />
                  ) : (
                    <Input value={hookProject} onChange={(e) => setHookProject(e.target.value)} placeholder="proj_xxx" className="mono w-full" />
                  )}
                </div>
                <div className="space-y-1">
                  <Label>{t('清除范围', 'Scope')}</Label>
                  <HeroSelect
                    value={hookMode}
                    onChange={(v) => setHookMode(v === 'hosts' ? 'hosts' : 'everything')}
                    options={[
                      { value: 'everything', label: t('整个 Zone', 'Entire zone') },
                      { value: 'hosts', label: t('指定域名', 'Specific hosts') },
                    ]}
                  />
                </div>
              </div>
              {hookMode === 'hosts' && (
                <div className="space-y-1">
                  <Label>{t('域名列表（逗号或换行分隔）', 'Hosts (comma or newline separated)')}</Label>
                  <Input value={hookHosts} onChange={(e) => setHookHosts(e.target.value)} placeholder="www.example.com" className="mono w-full" />
                </div>
              )}
              <div className="flex justify-end">
                <Button size="sm" variant="primary" isDisabled={savingHook} onPress={() => void addHook()}>
                  {savingHook && <Spinner size="sm" color="current" />}
                  {t('绑定自动清除', 'Bind Hook')}
                </Button>
              </div>
            </div>
          )}
        </div>
      </div>

      <ViewportCard header={<span className="text-[12px] font-semibold">{t('当前 Zone 自动清除规则', 'Active Purge Hooks')} ({zoneHooks.length})</span>}>
        <div className="table-wrap">
          <table className="panel-table">
            <thead>
              <tr>
                <th>{t('项目 ID', 'Project')}</th>
                <th>{t('范围', 'Scope')}</th>
                <th>{t('最近执行', 'Last Run')}</th>
                <th>{t('启用', 'Enabled')}</th>
                {!isViewer && <th className="text-right">{t('操作', 'Action')}</th>}
              </tr>
            </thead>
            <tbody>
              {zoneHooks.length === 0 && (
                <tr>
                  <td colSpan={isViewer ? 4 : 5} className="text-center text-[var(--text-subtle)] py-8">
                    {t('暂无自动清除规则', 'No purge hooks configured for this zone')}
                  </td>
                </tr>
              )}
              {zoneHooks.map((h) => (
                <tr key={h.id}>
                  <td className="mono text-[11.5px]">{h.project_id}</td>
                  <td className="text-[11.5px]">
                    {h.mode === 'everything' ? t('全部缓存', 'Everything') : (h.hosts || []).join(', ')}
                  </td>
                  <td className="mono text-[11px] text-[var(--text-muted)]">
                    <div>{h.last_run_at ? fmtTime(h.last_run_at) : '-'}</div>
                    {h.last_status && (
                      <Chip size="sm" variant="soft" color={h.last_status === 'ok' ? 'success' : 'danger'} className="px-1.5 text-[10px]">
                        {h.last_status}
                      </Chip>
                    )}
                  </td>
                  <td>
                    <HeroSwitch
                      aria-label={t('启用自动清缓存', 'Toggle purge hook')}
                      checked={h.enabled}
                      isDisabled={isViewer}
                      onChange={async (v) => {
                        await api('/api/v1/cloudflare/purge-hooks', {
                          method: 'POST',
                          confirm: true,
                          nodeId: 'local',
                          body: JSON.stringify({ ...h, enabled: v }),
                        })
                        await loadHooks()
                      }}
                    />
                  </td>
                  {!isViewer && (
                    <td className="text-right">
                      <Button
                        size="sm"
                        variant="danger-soft"
                        isIconOnly
                        aria-label={t('删除', 'Delete')}
                        onPress={async () => {
                          await api(`/api/v1/cloudflare/purge-hooks/${encodeURIComponent(h.id)}`, {
                            method: 'DELETE',
                            confirm: true,
                            nodeId: 'local',
                          })
                          toast(t('已移除规则', 'Hook removed'))
                          await loadHooks()
                        }}
                      >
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
    </div>
  )
}
