import { useEffect, useState } from 'react'
import { Button, Chip, Input } from '@heroui/react'
import { ArrowUp, File, Folder, RefreshCw } from 'lucide-react'
import { api, fmtBytes } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { LoadingCard, ViewportCard } from '../UiPrimitives'

interface AnalyzeEntry {
  name: string
  path: string
  is_dir: boolean
  size_bytes: number
  pct: number
  items: number
}

interface AnalyzeResult {
  path: string
  parent_path: string
  total_bytes: number
  truncated: boolean
  entries: AnalyzeEntry[]
  suggestions: string[]
}

export function DiskAnalyzerTab({ toast }: { toast: (m: string, err?: boolean) => void }) {
  const { t } = useI18n()
  const [pathInput, setPathInput] = useState('')
  const [loading, setLoading] = useState(false)
  const [data, setData] = useState<AnalyzeResult | null>(null)

  const scan = async (targetPath = '') => {
    setLoading(true)
    try {
      const qs = targetPath ? `?path=${encodeURIComponent(targetPath)}` : ''
      const res = await api<AnalyzeResult>(`/api/v1/disks/analyze-tree${qs}`)
      setData(res)
      setPathInput(res.path)
    } catch (e) {
      toast(e instanceof Error ? e.message : String(e), true)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void scan('')
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  return (
    <div className="flex-1 min-h-0 flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-2 shrink-0">
        {data?.parent_path && (
          <Button size="sm" variant="outline" isDisabled={loading} onPress={() => void scan(data.parent_path)}>
            <ArrowUp className="w-3.5 h-3.5" />
            <span>{t('上一级', 'Up')}</span>
          </Button>
        )}
        <Input
          className="h-8 flex-1 min-w-[220px] mono"
          value={pathInput}
          onChange={(e) => setPathInput(e.target.value)}
          placeholder="/var"
          onKeyDown={(e) => {
            if (e.key === 'Enter') void scan(pathInput.trim())
          }}
        />
        <Button size="sm" variant="primary" isDisabled={loading} onPress={() => void scan(pathInput.trim())}>
          <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
          <span>{t('扫描目录', 'Scan')}</span>
        </Button>
      </div>

      {!data && loading ? (
        <LoadingCard rows={6} />
      ) : (
        <ViewportCard
          header={
            <div className="flex flex-wrap items-center justify-between gap-2 w-full">
              <span className="text-[12.5px] font-semibold mono truncate">{data?.path || '-'}</span>
              <div className="flex items-center gap-2 text-[11.5px] mono text-[var(--text-muted)]">
                <span>{t('总计', 'Total')}: {fmtBytes(data?.total_bytes || 0)}</span>
                {data?.truncated && <Chip size="sm" variant="soft" color="warning">{t('已截断', 'Truncated')}</Chip>}
              </div>
            </div>
          }
          bodyClassName="p-0"
        >
          {(data?.suggestions || []).length > 0 && (
            <div className="px-4 py-2 bg-amber-500/10 border-b border-amber-500/20 text-[11.5px] text-amber-700 dark:text-amber-300">
              {t('可重点检查的大目录: ', 'Large cleanup candidates: ')}
              <span className="mono">{data?.suggestions.join(', ')}</span>
            </div>
          )}
          <div className="divide-y divide-[var(--border)]">
            {(data?.entries || []).length === 0 && (
              <div className="py-10 text-center text-[12px] text-[var(--text-subtle)]">{t('目录为空', 'Directory is empty')}</div>
            )}
            {(data?.entries || []).map((e) => (
              <div
                key={e.path}
                onClick={() => {
                  if (e.is_dir) void scan(e.path)
                }}
                className={`px-4 py-2.5 flex items-center justify-between gap-3 text-[12.5px] ${e.is_dir ? 'cursor-pointer hover:bg-[var(--surface-hover)]' : ''}`}
              >
                <div className="flex items-center gap-2.5 min-w-0 flex-1">
                  {e.is_dir ? <Folder className="w-4 h-4 shrink-0 text-[var(--text-muted)]" /> : <File className="w-4 h-4 shrink-0 text-[var(--text-subtle)]" />}
                  <span className="truncate font-medium">{e.name}</span>
                  {e.is_dir && <span className="mono text-[10.5px] text-[var(--text-subtle)]">({e.items})</span>}
                </div>
                <div className="hidden sm:block w-36 h-2 rounded-full bg-[var(--surface-2)] overflow-hidden shrink-0">
                  <div className="h-full bg-[var(--text)] rounded-full" style={{ width: `${Math.min(100, Math.max(1, e.pct))}%` }} />
                </div>
                <div className="mono text-[11.5px] w-24 text-right shrink-0">{fmtBytes(e.size_bytes)}</div>
                <div className="mono text-[11px] text-[var(--text-subtle)] w-12 text-right shrink-0">{e.pct.toFixed(1)}%</div>
              </div>
            ))}
          </div>
        </ViewportCard>
      )}
    </div>
  )
}
