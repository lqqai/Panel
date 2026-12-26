import { useCallback, useEffect, useState } from 'react'
import { Button, Input } from '@heroui/react'
import { ArrowUp, Download, FileText, Folder, RefreshCw, Save, Upload } from 'lucide-react'
import { api, downloadURL, fmtBytes } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { CodeEditor, detectCodeLang } from '../CodeEditor'
import { Modal } from '../UiPrimitives'

interface Entry {
  name: string
  path: string
  is_dir: boolean
  perm: string
  size: number
  mtime: string
}

function parentDir(p: string): string {
  const clean = p.replace(/\/+$/, '')
  if (!clean || clean === '/') return '/'
  const idx = clean.lastIndexOf('/')
  return idx <= 0 ? '/' : clean.slice(0, idx)
}

export function ContainerFilesModal({
  containerId,
  containerName,
  isViewer,
  onClose,
  toast,
}: {
  containerId: string
  containerName: string
  isViewer: boolean
  onClose: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const [cwd, setCwd] = useState('/')
  const [pathInput, setPathInput] = useState('/')
  const [entries, setEntries] = useState<Entry[]>([])
  const [loading, setLoading] = useState(false)
  const [editingPath, setEditingPath] = useState('')
  const [content, setContent] = useState('')
  const [truncated, setTruncated] = useState(false)
  const [saving, setSaving] = useState(false)

  const loadDir = useCallback(async (dir: string) => {
    setLoading(true)
    try {
      const res = await api<{ path: string; items: Entry[] }>(
        `/api/v1/docker/containers/${encodeURIComponent(containerId)}/files?path=${encodeURIComponent(dir)}`,
      )
      setCwd(res.path || dir)
      setPathInput(res.path || dir)
      setEntries(res.items || [])
    } finally {
      setLoading(false)
    }
  }, [containerId])

  useEffect(() => {
    void loadDir('/')
  }, [loadDir])

  const openFile = async (p: string) => {
    const res = await api<{ content: string; truncated: boolean }>(
      `/api/v1/docker/containers/${encodeURIComponent(containerId)}/files/content?path=${encodeURIComponent(p)}`,
    )
    setEditingPath(p)
    setContent(res.content || '')
    setTruncated(Boolean(res.truncated))
  }

  const saveFile = async () => {
    if (!editingPath || isViewer || truncated) return
    setSaving(true)
    try {
      await api(`/api/v1/docker/containers/${encodeURIComponent(containerId)}/files/content`, {
        method: 'PUT',
        body: JSON.stringify({ path: editingPath, content }),
      })
      toast(t('已保存容器文件 {p}', 'Saved {p}', { p: editingPath }))
    } finally {
      setSaving(false)
    }
  }

  const uploadFile = async (file: File) => {
    const fd = new FormData()
    fd.append('dir', cwd)
    fd.append('file', file)
    await api(`/api/v1/docker/containers/${encodeURIComponent(containerId)}/files/upload`, {
      method: 'POST',
      body: fd,
    })
    toast(t('已上传至容器: {n}', 'Uploaded {n}', { n: file.name }))
    void loadDir(cwd)
  }

  return (
    <Modal title={`${t('容器文件浏览器', 'Container Files')} · ${containerName}`} onClose={onClose} widthClass="max-w-5xl">
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-3 min-h-[460px]">
        <div className="lg:col-span-5 flex flex-col border border-[var(--border)] rounded-xl overflow-hidden bg-[var(--bg-elevated)]">
          <form
            className="p-2 border-b border-[var(--border)] bg-[var(--surface-2)]/60 flex items-center gap-1.5"
            onSubmit={(e) => {
              e.preventDefault()
              void loadDir(pathInput.trim() || '/')
            }}
          >
            <Button size="sm" variant="outline" isIconOnly aria-label={t('上级', 'Up')} onPress={() => void loadDir(parentDir(cwd))}>
              <ArrowUp className="w-3.5 h-3.5" />
            </Button>
            <Input className="mono h-7 flex-1 text-[11px]" value={pathInput} onChange={(e) => setPathInput(e.target.value)} />
            <Button size="sm" variant="outline" isIconOnly aria-label={t('刷新', 'Refresh')} onPress={() => void loadDir(cwd)}>
              <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
            </Button>
            {!isViewer && (
              <label className="inline-flex items-center justify-center h-7 px-2 rounded-lg border border-[var(--border)] bg-[var(--bg-elevated)] hover:bg-[var(--surface-hover)] cursor-pointer text-[11px]" aria-label={t('上传文件', 'Upload')}>
                <Upload className="w-3.5 h-3.5" />
                <input
                  type="file"
                  className="hidden"
                  onChange={(e) => {
                    const f = e.target.files?.[0]
                    if (f) void uploadFile(f)
                    e.target.value = ''
                  }}
                />
              </label>
            )}
          </form>
          <div className="flex-1 max-h-[420px] overflow-y-auto divide-y divide-[var(--border)]">
            {entries.length === 0 && (
              <div className="py-10 text-center text-[11px] text-[var(--text-subtle)]">{loading ? t('加载中...', 'Loading...') : t('空目录', 'Empty directory')}</div>
            )}
            {entries.map((en) => (
              <div
                key={en.path}
                onClick={() => (en.is_dir ? void loadDir(en.path) : void openFile(en.path))}
                className={`px-2.5 py-1.5 flex items-center justify-between gap-2 text-[11px] cursor-pointer hover:bg-[var(--surface-hover)] ${
                  editingPath === en.path ? 'bg-[var(--surface-2)] font-semibold' : ''
                }`}
              >
                <span className="flex items-center gap-1.5 min-w-0">
                  {en.is_dir ? <Folder className="w-3.5 h-3.5 shrink-0 text-amber-500" /> : <FileText className="w-3.5 h-3.5 shrink-0 text-[var(--text-muted)]" />}
                  <span className="mono truncate">{en.name}</span>
                </span>
                <span className="flex items-center gap-1.5 shrink-0 mono text-[10px] text-[var(--text-subtle)]">
                  {!en.is_dir && <span>{fmtBytes(en.size)}</span>}
                  {!en.is_dir && (
                    <a
                      href={downloadURL(`/api/v1/docker/containers/${encodeURIComponent(containerId)}/files/download?path=${encodeURIComponent(en.path)}`)}
                      onClick={(e) => e.stopPropagation()}
                      className="hover:text-[var(--text)]"
                      aria-label={t('下载', 'Download')}
                    >
                      <Download className="w-3 h-3" />
                    </a>
                  )}
                </span>
              </div>
            ))}
          </div>
        </div>

        <div className="lg:col-span-7 flex flex-col border border-[var(--border)] rounded-xl overflow-hidden">
          <div className="px-3 py-2 border-b border-[var(--border)] bg-[var(--surface-2)]/60 flex items-center justify-between gap-2">
            <span className="mono text-[11px] truncate">{editingPath || t('点击左侧文件查看/编辑配置', 'Select a file to inspect/edit')}</span>
            {!isViewer && editingPath && !truncated && (
              <Button size="sm" variant="primary" isDisabled={saving} onPress={() => void saveFile()}>
                <Save className="w-3.5 h-3.5" />
                {t('保存', 'Save')}
              </Button>
            )}
          </div>
          {editingPath ? (
            <div className="flex-1 min-h-[380px] flex flex-col">
              {truncated && (
                <div className="px-3 py-1.5 bg-amber-500/10 text-amber-600 dark:text-amber-400 text-[11px]">
                  {t('文件超过 1 MiB，当前仅只读预览前 1 MiB 内容（请使用下载查看完整文件）。', 'File exceeds 1 MiB (read-only preview).')}
                </div>
              )}
              <CodeEditor
                value={content}
                onChange={setContent}
                language={detectCodeLang(editingPath)}
                readOnly={isViewer || truncated}
                className="flex-1 min-h-[360px]"
              />
            </div>
          ) : (
            <div className="flex-1 flex items-center justify-center text-[12px] text-[var(--text-subtle)]">
              {t('免进终端直接编辑容器内配置文件（基于 docker cp tar 流）', 'Inspect and edit container files via docker cp')}
            </div>
          )}
        </div>
      </div>
    </Modal>
  )
}
