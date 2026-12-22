import { Button, Input } from '@heroui/react'
import { api, fmtTime } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroCheckbox, Modal } from '../UiPrimitives'

export type FilePaneKey = 'left' | 'right'

export interface FileEntryRef {
  name: string
  path: string
  is_dir: boolean
}

export interface SearchMatchRef {
  path: string
  name: string
  line?: number
  snippet?: string
}

export interface SnapshotRef {
  id: string
  target_path: string
  created_at: number
  created_by: string
  content: string
}

export function FileModals<TEntry extends FileEntryRef>({
  activeCwd,
  activeNodeId,
  activeTabNodeId,
  searchOpen,
  setSearchOpen,
  searchQ,
  setSearchQ,
  searchResults,
  setSearchResults,
  newModal,
  setNewModal,
  newName,
  setNewName,
  renameModal,
  setRenameModal,
  chmodEntry,
  setChmodEntry,
  chmodVal,
  setChmodVal,
  chmodRec,
  setChmodRec,
  chownEntry,
  setChownEntry,
  chownOwner,
  setChownOwner,
  chownGroup,
  setChownGroup,
  chownRec,
  setChownRec,
  remoteModal,
  setRemoteModal,
  remoteUrl,
  setRemoteUrl,
  snapsModal,
  setSnapsModal,
  getPaneMeta,
  joinPath,
  parentOf,
  onReloadPane,
  onRollbackContent,
  confirm,
  toast,
}: {
  activeCwd: string
  activeNodeId: string
  activeTabNodeId?: string
  searchOpen: boolean
  setSearchOpen: (v: boolean) => void
  searchQ: string
  setSearchQ: (v: string) => void
  searchResults: SearchMatchRef[]
  setSearchResults: (v: SearchMatchRef[]) => void
  newModal: { pane: FilePaneKey; isFile: boolean } | null
  setNewModal: (v: { pane: FilePaneKey; isFile: boolean } | null) => void
  newName: string
  setNewName: (v: string) => void
  renameModal: { pane: FilePaneKey; entry: TEntry; val: string } | null
  setRenameModal: (v: { pane: FilePaneKey; entry: TEntry; val: string } | null) => void
  chmodEntry: { pane: FilePaneKey; entry: TEntry } | null
  setChmodEntry: (v: { pane: FilePaneKey; entry: TEntry } | null) => void
  chmodVal: string
  setChmodVal: (v: string) => void
  chmodRec: boolean
  setChmodRec: (v: boolean) => void
  chownEntry: { pane: FilePaneKey; entry: TEntry } | null
  setChownEntry: (v: { pane: FilePaneKey; entry: TEntry } | null) => void
  chownOwner: string
  setChownOwner: (v: string) => void
  chownGroup: string
  setChownGroup: (v: string) => void
  chownRec: boolean
  setChownRec: (v: boolean) => void
  remoteModal: boolean
  setRemoteModal: (v: boolean) => void
  remoteUrl: string
  setRemoteUrl: (v: string) => void
  snapsModal: SnapshotRef[] | null
  setSnapsModal: (v: SnapshotRef[] | null) => void
  getPaneMeta: (pane: FilePaneKey) => { nodeId: string; cwd: string }
  joinPath: (dir: string, name: string) => string
  parentOf: (path: string) => string
  onReloadPane: (pane: FilePaneKey, cwd: string) => void
  onRollbackContent: (content: string) => void
  confirm: (opts: { title: string; message: string; danger?: boolean; onConfirm: () => void | Promise<void> }) => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()

  return (
    <>
      {searchOpen && (
        <Modal title={`${t('搜索 / Grep', 'Search / Grep')} · ${activeCwd}`} onClose={() => setSearchOpen(false)} widthClass="max-w-xl">
          <div className="space-y-3">
            <div className="flex gap-2">
              <Input className="mono h-8 flex-1" placeholder={t('输入文件名或关键词...', 'Filename or pattern...')} value={searchQ} onChange={(e) => setSearchQ(e.target.value)} />
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  const res = await api<SearchMatchRef[]>(
                    `/api/v1/files/search?path=${encodeURIComponent(activeCwd)}&q=${encodeURIComponent(searchQ)}`,
                    { nodeId: activeNodeId },
                  )
                  setSearchResults(res || [])
                }}
              >
                {t('搜索', 'Search')}
              </Button>
            </div>
            <div className="max-h-72 overflow-y-auto space-y-1">
              {searchResults.map((m, i) => (
                <div key={i} className="panel-surface p-2 text-[11px] mono">
                  <div className="font-semibold">
                    {m.path}
                    {m.line ? `:${m.line}` : ''}
                  </div>
                  {m.snippet && <div className="text-[var(--text-muted)] truncate">{m.snippet}</div>}
                </div>
              ))}
            </div>
          </div>
        </Modal>
      )}

      {newModal && (
        <Modal title={newModal.isFile ? t('新建空文件', 'New File') : t('新建目录', 'New Folder')} onClose={() => setNewModal(null)} widthClass="max-w-sm">
          <div className="space-y-3">
            <Input
              className="mono h-8 w-full"
              placeholder={newModal.isFile ? 'example.conf' : 'my-dir'}
              value={newName}
              onChange={(e) => setNewName(e.target.value)}
              autoFocus
            />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setNewModal(null)}>
                {t('取消')}
              </Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  const p = getPaneMeta(newModal.pane)
                  await api('/api/v1/files/mkdir', {
                    method: 'POST',
                    nodeId: p.nodeId,
                    body: JSON.stringify({ path: joinPath(p.cwd, newName.trim()), is_file: newModal.isFile }),
                  })
                  toast(t('创建成功', 'Created'))
                  setNewModal(null)
                  onReloadPane(newModal.pane, p.cwd)
                }}
              >
                {t('确定', 'Create')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {renameModal && (
        <Modal title={`${t('重命名', 'Rename')} · ${renameModal.entry.name}`} onClose={() => setRenameModal(null)} widthClass="max-w-sm">
          <div className="space-y-3">
            <Input className="mono h-8 w-full" value={renameModal.val} onChange={(e) => setRenameModal({ ...renameModal, val: e.target.value })} autoFocus />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setRenameModal(null)}>
                {t('取消')}
              </Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  const p = getPaneMeta(renameModal.pane)
                  const newPath = joinPath(parentOf(renameModal.entry.path), renameModal.val.trim())
                  await api('/api/v1/files/rename', {
                    method: 'POST',
                    nodeId: p.nodeId,
                    body: JSON.stringify({ old_path: renameModal.entry.path, new_path: newPath }),
                  })
                  toast(t('已重命名', 'Renamed'))
                  setRenameModal(null)
                  onReloadPane(renameModal.pane, p.cwd)
                }}
              >
                {t('确认')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {chmodEntry && (
        <Modal title={`${t('修改权限', 'Permissions')} · ${chmodEntry.entry.name}`} onClose={() => setChmodEntry(null)} widthClass="max-w-sm">
          <div className="space-y-3">
            <Input className="mono h-8 w-full" value={chmodVal} onChange={(e) => setChmodVal(e.target.value)} placeholder="0755" />
            <HeroCheckbox checked={chmodRec} onChange={setChmodRec} label={t('递归应用到子目录与文件 (-R)', 'Apply recursively (-R)')} />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setChmodEntry(null)}>
                {t('取消')}
              </Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  const p = getPaneMeta(chmodEntry.pane)
                  await api('/api/v1/files/chmod', {
                    method: 'POST',
                    nodeId: p.nodeId,
                    body: JSON.stringify({ path: chmodEntry.entry.path, mode: chmodVal, recursive: chmodRec }),
                  })
                  toast(t('权限已更新', 'Permissions updated'))
                  setChmodEntry(null)
                  onReloadPane(chmodEntry.pane, p.cwd)
                }}
              >
                {t('应用', 'Apply')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {chownEntry && (
        <Modal title={`${t('修改所有者', 'Change Owner')} · ${chownEntry.entry.name}`} onClose={() => setChownEntry(null)} widthClass="max-w-sm">
          <div className="space-y-3">
            <Input className="mono h-8 w-full" value={chownOwner} onChange={(e) => setChownOwner(e.target.value)} placeholder={t('用户 / UID e.g. www-data', 'Owner / UID e.g. www-data')} />
            <Input className="mono h-8 w-full" value={chownGroup} onChange={(e) => setChownGroup(e.target.value)} placeholder={t('用户组 / GID (可选)', 'Group / GID (optional)')} />
            <HeroCheckbox checked={chownRec} onChange={setChownRec} label={t('递归应用到子目录与文件 (-R)', 'Apply recursively (-R)')} />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setChownEntry(null)}>
                {t('取消')}
              </Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  const p = getPaneMeta(chownEntry.pane)
                  await api('/api/v1/files/chown', {
                    method: 'POST',
                    nodeId: p.nodeId,
                    body: JSON.stringify({
                      path: chownEntry.entry.path,
                      owner: chownOwner.trim(),
                      group: chownGroup.trim(),
                      recursive: chownRec,
                    }),
                  })
                  toast(t('所有者已更新', 'Owner updated'))
                  setChownEntry(null)
                  onReloadPane(chownEntry.pane, p.cwd)
                }}
              >
                {t('应用', 'Apply')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {remoteModal && (
        <Modal title={t('远程拉取 URL / Git 仓库到 {dir}', 'Remote Fetch URL / Git to {dir}', { dir: activeCwd })} onClose={() => setRemoteModal(false)} widthClass="max-w-md">
          <div className="space-y-3">
            <Input
              className="mono h-8 w-full"
              placeholder={t('https://github.com/user/repo.git 或安装包直链', 'https://github.com/user/repo.git or file URL')}
              value={remoteUrl}
              onChange={(e) => setRemoteUrl(e.target.value)}
            />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setRemoteModal(false)}>
                {t('取消')}
              </Button>
              <Button
                size="sm"
                variant="primary"
                onPress={async () => {
                  await api('/api/v1/files/remote-download', {
                    method: 'POST',
                    nodeId: activeNodeId,
                    body: JSON.stringify({ url: remoteUrl.trim(), dest_dir: activeCwd }),
                  })
                  toast(t('已提交后台拉取任务', 'Remote download task started'))
                  setRemoteModal(false)
                }}
              >
                {t('开始拉取', 'Start Download')}
              </Button>
            </div>
          </div>
        </Modal>
      )}

      {snapsModal && (
        <Modal title={t('配置文件历史快照 (最近 5 次)', 'Config Snapshots (Latest 5)')} onClose={() => setSnapsModal(null)} widthClass="max-w-xl">
          <div className="space-y-2.5">
            {snapsModal.length === 0 && <div className="text-[12px] text-[var(--text-subtle)]">{t('暂无历史快照', 'No snapshots')}</div>}
            {snapsModal.map((sp) => (
              <div key={sp.id} className="panel-surface p-2.5 space-y-2">
                <div className="flex items-center justify-between text-[11px] mono">
                  <span>
                    {fmtTime(sp.created_at)} · by {sp.created_by}
                  </span>
                  <Button
                    size="sm"
                    variant="primary"
                    onPress={() => {
                      confirm({
                        title: t('回滚文件快照', 'Rollback Snapshot'),
                        message: t('确认将该文件回滚到 {time} 的历史快照？未保存修改将被覆盖。', 'Rollback file to snapshot from {time}?', { time: fmtTime(sp.created_at) }),
                        danger: true,
                        onConfirm: async () => {
                          await api('/api/v1/snapshots/rollback', { method: 'POST', nodeId: activeTabNodeId, body: JSON.stringify({ id: sp.id }) })
                          onRollbackContent(sp.content)
                          toast(t('已回滚至该快照版本', 'Rolled back to snapshot'))
                          setSnapsModal(null)
                        },
                      })
                    }}
                  >
                    {t('回滚此版本', 'Rollback')}
                  </Button>
                </div>
                <pre className="mono text-[10px] bg-[var(--bg)] border border-[var(--border)] rounded p-2 max-h-28 overflow-auto">
                  {sp.content.slice(0, 600)}
                </pre>
              </div>
            ))}
          </div>
        </Modal>
      )}
    </>
  )
}
