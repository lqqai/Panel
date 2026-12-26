import { useCallback, useEffect, useState } from 'react'
import { Button, Input } from '@heroui/react'
import { ArrowUp, Download, Folder, FileText, RefreshCw, Trash2, Upload, X } from 'lucide-react'
import { api, downloadURL, fmtBytes } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { useConfirmDialog } from '../UiPrimitives'

interface FileEntry {
  name: string
  path: string
  is_dir: boolean
  size: number
}

function parentPath(p: string): string {
  const clean = p.replace(/\\/g, '/').replace(/\/+$/, '')
  if (!clean || clean === '/') return '/'
  const idx = clean.lastIndexOf('/')
  return idx <= 0 ? '/' : clean.slice(0, idx)
}

export function SshSftpDrawer({
  onClose,
  toast,
}: {
  onClose: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const { confirm, confirmDialog } = useConfirmDialog()
  const [cwd, setCwd] = useState('/root')
  const [pathInput, setPathInput] = useState('/root')
  const [entries, setEntries] = useState<FileEntry[]>([])
  const [loading, setLoading] = useState(false)
  const [uploading, setUploading] = useState(false)

  const loadDir = useCallback(async (dir: string) => {
    setLoading(true)
    try {
      const res = await api<{ cwd?: string; items?: FileEntry[]; entries?: FileEntry[] }>(
        `/api/v1/files/list?path=${encodeURIComponent(dir)}`,
        { silentError: true },
      )
      const next = res?.cwd || dir
      setCwd(next)
      setPathInput(next)
      setEntries(res?.items || res?.entries || [])
    } catch {
      if (dir !== '/') {
        void loadDir('/')
      }
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void loadDir('/root')
  }, [loadDir])

  const uploadFile = async (file: File) => {
    setUploading(true)
    try {
      const fd = new FormData()
      fd.append('dir', cwd)
      fd.append('file', file)
      await api('/api/v1/files/upload', { method: 'POST', body: fd })
      toast(t('已上传 {name}', 'Uploaded {name}', { name: file.name }))
      void loadDir(cwd)
    } finally {
      setUploading(false)
    }
  }

  return (
    <div className="w-full lg:w-72 shrink-0 flex flex-col border border-[var(--border)] rounded-2xl bg-[var(--bg-elevated)] overflow-hidden shadow-xs min-h-[260px]">
      <div className="px-3 py-2 border-b border-[var(--border)] bg-[var(--surface-2)]/60 flex items-center justify-between gap-2">
        <span className="text-[12px] font-semibold truncate">{t('SFTP 文件', 'SFTP Files')}</span>
        <div className="flex items-center gap-1">
          <Button size="sm" variant="outline" isIconOnly aria-label={t('上级目录', 'Parent')} onPress={() => void loadDir(parentPath(cwd))}>
            <ArrowUp className="w-3.5 h-3.5" />
          </Button>
          <Button size="sm" variant="outline" isIconOnly aria-label={t('刷新', 'Refresh')} onPress={() => void loadDir(cwd)}>
            <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
          </Button>
          <Button size="sm" variant="outline" isIconOnly aria-label={t('关闭', 'Close')} onPress={onClose}>
            <X className="w-3.5 h-3.5" />
          </Button>
        </div>
      </div>

      <form
        className="p-2 border-b border-[var(--border)] flex items-center gap-1.5"
        onSubmit={(e) => {
          e.preventDefault()
          void loadDir(pathInput.trim() || '/')
        }}
      >
        <Input className="mono h-7 flex-1 text-[11px]" value={pathInput} onChange={(e) => setPathInput(e.target.value)} />
        <label className="inline-flex items-center justify-center h-7 px-2 rounded-lg border border-[var(--border)] bg-[var(--surface-2)] hover:bg-[var(--surface-hover)] cursor-pointer text-[11px] shrink-0" aria-label={t('上传', 'Upload')}>
          <Upload className="w-3.5 h-3.5" />
          <input
            type="file"
            className="hidden"
            disabled={uploading}
            onChange={(e) => {
              const f = e.target.files?.[0]
              if (f) void uploadFile(f)
              e.target.value = ''
            }}
          />
        </label>
      </form>

      <div
        className="flex-1 min-h-0 overflow-y-auto divide-y divide-[var(--border)]"
        onDragOver={(e) => e.preventDefault()}
        onDrop={(e) => {
          e.preventDefault()
          const f = e.dataTransfer.files?.[0]
          if (f) void uploadFile(f)
        }}
      >
        {entries.length === 0 && (
          <div className="p-4 text-center text-[11px] text-[var(--text-subtle)]">
            {loading ? t('读取中...', 'Loading...') : t('空目录（支持拖拽上传）', 'Empty (drag & drop to upload)')}
          </div>
        )}
        {entries.map((en) => (
          <div
            key={en.path}
            onClick={() => en.is_dir && void loadDir(en.path)}
            className={`px-2.5 py-1.5 flex items-center justify-between gap-2 text-[11px] hover:bg-[var(--surface-hover)] ${
              en.is_dir ? 'cursor-pointer' : ''
            }`}
          >
            <span className="flex items-center gap-1.5 min-w-0">
              {en.is_dir ? (
                <Folder className="w-3.5 h-3.5 shrink-0 text-amber-500" />
              ) : (
                <FileText className="w-3.5 h-3.5 shrink-0 text-[var(--text-muted)]" />
              )}
              <span className="mono truncate">{en.name}</span>
            </span>
            <span className="flex items-center gap-1 shrink-0">
              {!en.is_dir && (
                <>
                  <span className="mono text-[10px] text-[var(--text-subtle)]">{fmtBytes(en.size)}</span>
                  <a
                    href={downloadURL(`/api/v1/files/download?path=${encodeURIComponent(en.path)}`)}
                    onClick={(e) => e.stopPropagation()}
                    className="p-0.5 text-[var(--text-muted)] hover:text-[var(--text)]"
                    aria-label={t('下载', 'Download')}
                  >
                    <Download className="w-3 h-3" />
                  </a>
                </>
              )}
              <button
                type="button"
                aria-label={t('删除', 'Delete')}
                onClick={(e) => {
                  e.stopPropagation()
                  confirm({
                    title: t('删除文件', 'Delete File'),
                    message: t('确认删除 {p}？', 'Delete {p}?', { p: en.path }),
                    danger: true,
                    onConfirm: async () => {
                      await api('/api/v1/files/delete', {
                        method: 'POST',
                        confirm: true,
                        body: JSON.stringify({ paths: [en.path] }),
                      })
                      toast(t('已删除', 'Deleted'))
                      void loadDir(cwd)
                    },
                  })
                }}
                className="p-0.5 text-[var(--text-subtle)] hover:text-red-500 cursor-pointer"
              >
                <Trash2 className="w-3 h-3" />
              </button>
            </span>
          </div>
        ))}
      </div>
      {confirmDialog}
    </div>
  )
}
