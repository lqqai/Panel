import { Button, Input, TextArea } from '@heroui/react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroSwitch, ViewportCard } from '../UiPrimitives'

export interface SQLiteQueryResult {
  columns?: string[]
  rows?: Record<string, unknown>[]
  rows_affected?: number
  duration_ms?: number
}

export function SqliteExplorerTab(p: {
  sqlitePath: string
  setSqlitePath: (v: string) => void
  sqliteTables: string[]
  sqliteSelTable: string
  sqliteTotal: number
  sqliteCols: string[]
  sqliteRows: Record<string, unknown>[]
  sqliteQuery: string
  setSqliteQuery: (v: string) => void
  sqliteReadOnly: boolean
  setSqliteReadOnly: (v: boolean) => void
  sqliteQueryRes: SQLiteQueryResult | null
  setSqliteQueryRes: (v: SQLiteQueryResult | null) => void
  inspectSQLite: (table: string) => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  return (
    <div className="flex-1 min-h-0 flex flex-col gap-3">
      <div className="shrink-0 flex flex-wrap items-center gap-2">
        <Input
          className="mono h-8 flex-1 min-w-[240px]"
          placeholder="/opt/panel/data/panel.db"
          value={p.sqlitePath}
          onChange={(e) => p.setSqlitePath(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && p.inspectSQLite('')}
        />
        <Button size="sm" variant="primary" onPress={() => p.inspectSQLite('')}>
          {t('打开数据库', 'Open SQLite')}
        </Button>
      </div>

      <div className="flex-1 min-h-0 grid grid-cols-1 lg:grid-cols-4 gap-3">
        <ViewportCard
          className="min-h-[200px] lg:min-h-0"
          bodyClassName="p-2.5 space-y-1 overflow-y-auto"
          header={<span className="font-semibold text-[12px]">{t('数据表', 'Tables')} ({p.sqliteTables.length})</span>}
        >
          {p.sqliteTables.length === 0 && (
            <div className="text-center text-[var(--text-subtle)] py-10 text-[11px] mono">
              {t('输入 .db 路径后点击「打开数据库」', 'Open a .db file to inspect tables')}
            </div>
          )}
          {p.sqliteTables.map((tb) => (
            <button
              key={tb}
              type="button"
              onClick={() => p.inspectSQLite(tb)}
              className={`w-full text-left px-2.5 py-1.5 rounded-lg text-[12px] mono cursor-pointer ${
                p.sqliteSelTable === tb
                  ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)]'
                  : 'hover:bg-[var(--surface-hover)] text-[var(--text-muted)]'
              }`}
            >
              {tb}
            </button>
          ))}
        </ViewportCard>

        <div className="lg:col-span-3 flex flex-col gap-3 min-h-0">
          <ViewportCard
            className="min-h-[220px] flex-1"
            header={
              <span className="font-semibold text-[12px] mono">
                {p.sqliteSelTable ? `${p.sqliteSelTable} (${p.sqliteTotal} rows)` : t('表数据预览', 'Table Preview')}
              </span>
            }
          >
            <div className="table-wrap">
              <table className="panel-table">
                <thead>
                  <tr>
                    {(p.sqliteQueryRes?.columns || p.sqliteCols).map((col) => (
                      <th key={col} className="mono">{col}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {(p.sqliteQueryRes?.rows || p.sqliteRows).map((row, idx) => (
                    <tr key={idx}>
                      {(p.sqliteQueryRes?.columns || p.sqliteCols).map((col) => (
                        <td key={col} className="mono text-[11px] max-w-xs truncate">
                          {row[col] === null || row[col] === undefined ? 'NULL' : String(row[col])}
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </ViewportCard>

          <ViewportCard
            className="shrink-0"
            bodyClassName="p-3 space-y-2"
            header={
              <div className="flex flex-wrap items-center justify-between gap-2 w-full">
                <span className="font-semibold text-[12px]">{t('SQL 查询控制台', 'SQLite Query')}</span>
                <div className="flex items-center gap-3">
                  <HeroSwitch checked={p.sqliteReadOnly} onChange={p.setSqliteReadOnly} label={t('只读模式', 'Read-Only')} />
                  <Button
                    size="sm"
                    variant="primary"
                    onPress={async () => {
                      const res = await api<SQLiteQueryResult>('/api/v1/databases/sqlite/query', {
                        method: 'POST',
                        confirm: !p.sqliteReadOnly,
                        body: JSON.stringify({
                          path: p.sqlitePath.trim(),
                          query: p.sqliteQuery,
                          read_only: p.sqliteReadOnly,
                        }),
                      })
                      p.setSqliteQueryRes(res)
                      if (res.rows_affected !== undefined) {
                        p.toast(t('执行成功，影响 {n} 行 ({ms}ms)', 'Executed, {n} rows affected ({ms}ms)', {
                          n: res.rows_affected,
                          ms: res.duration_ms || 0,
                        }))
                      } else {
                        p.toast(t('查询完成 ({n} 行, {ms}ms)', 'Returned {n} rows ({ms}ms)', {
                          n: res.rows?.length || 0,
                          ms: res.duration_ms || 0,
                        }))
                      }
                    }}
                  >
                    {t('执行 SQL', 'Run SQL')}
                  </Button>
                </div>
              </div>
            }
          >
            <TextArea
              spellCheck={false}
              className="mono w-full min-h-[84px] text-[12px]"
              value={p.sqliteQuery}
              onChange={(e) => p.setSqliteQuery(e.target.value)}
            />
          </ViewportCard>
        </div>
      </div>
    </div>
  )
}
