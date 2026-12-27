import { useEffect, useState } from 'react'
import { Button, Input } from '@heroui/react'
import { api } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroTabs, Modal } from '../UiPrimitives'

interface SlowQuery {
  query: string
  calls: string
  avg_time_ms: string
  total_time: string
}

interface TableInfo {
  name: string
  rows: string
  size: string
  engine: string
}

export function DbInspectModal({
  serverId,
  serverName,
  onClose,
}: {
  serverId: string
  serverName: string
  onClose: () => void
}) {
  const { t } = useI18n()
  const [tab, setTab] = useState<'tables' | 'slow'>('tables')
  const [dbName, setDbName] = useState('postgres')
  const [tables, setTables] = useState<TableInfo[]>([])
  const [rowsText, setRowsText] = useState('')
  const [slows, setSlows] = useState<SlowQuery[]>([])
  const [err, setErr] = useState('')

  const loadTables = async () => {
    setErr('')
    try {
      const res = await api<TableInfo[]>(`/api/v1/databases/servers/${serverId}/dbs/${encodeURIComponent(dbName)}/tables`)
      setTables(Array.isArray(res) ? res : [])
    } catch (e) {
      setErr((e as Error).message)
    }
  }

  const loadSlow = async () => {
    setErr('')
    try {
      const res = await api<SlowQuery[]>(`/api/v1/databases/servers/${serverId}/slow-queries`)
      setSlows(Array.isArray(res) ? res : [])
    } catch (e) {
      setErr((e as Error).message)
    }
  }

  useEffect(() => {
    if (tab === 'slow') void loadSlow()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tab])

  return (
    <Modal title={`${serverName} · ${t('表浏览与慢查询', 'Tables & Slow Queries')}`} onClose={onClose} widthClass="max-w-3xl">
      <div className="space-y-3">
        <HeroTabs
          value={tab}
          onChange={(k) => setTab(k as 'tables' | 'slow')}
          items={[
            { key: 'tables', label: t('表浏览', 'Tables') },
            { key: 'slow', label: t('慢查询', 'Slow Queries') },
          ]}
        />
        {err && <div className="text-[12px] text-red-500 mono">{err}</div>}
        {tab === 'tables' && (
          <div className="space-y-3">
            <div className="flex gap-2">
              <Input value={dbName} onChange={(e) => setDbName(e.target.value)} placeholder={t('数据库名', 'Database name')} className="max-w-[220px]" />
              <Button size="sm" variant="outline" onPress={() => void loadTables()}>{t('加载表', 'Load Tables')}</Button>
            </div>
            <div className="max-h-56 overflow-auto border border-[var(--border)] rounded-xl table-wrap">
              <table className="panel-table">
                <thead><tr><th>{t('表名', 'Table')}</th><th>{t('行数', 'Rows')}</th><th>{t('大小', 'Size')}</th><th className="text-right">{t('操作', 'Action')}</th></tr></thead>
                <tbody>
                  {tables.length === 0 ? (
                    <tr><td colSpan={4} className="text-center text-[var(--text-subtle)] py-4">{t('暂无数据', 'No tables')}</td></tr>
                  ) : tables.map((tb) => (
                    <tr key={tb.name}>
                      <td className="mono text-[12px]">{tb.name}</td>
                      <td className="mono text-[12px]">{tb.rows}</td>
                      <td className="mono text-[12px]">{tb.size}</td>
                      <td className="text-right">
                        <Button size="sm" variant="outline" onPress={async () => {
                          const res = await api<{ output: string }>(`/api/v1/databases/servers/${serverId}/dbs/${encodeURIComponent(dbName)}/tables/${encodeURIComponent(tb.name)}/rows?page=1&page_size=20`).catch(() => ({ output: '' }))
                          setRowsText(res.output || '')
                        }}>{t('预览', 'Rows')}</Button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {rowsText && <pre className="p-2.5 rounded-lg border border-[var(--border)] bg-[var(--surface)] text-[11px] mono overflow-auto max-h-48">{rowsText}</pre>}
          </div>
        )}
        {tab === 'slow' && (
          <div className="max-h-72 overflow-auto border border-[var(--border)] rounded-xl table-wrap">
            <table className="panel-table">
              <thead><tr><th>SQL</th><th>{t('次数', 'Calls')}</th><th>{t('均耗 ms', 'Avg ms')}</th></tr></thead>
              <tbody>
                {slows.length === 0 ? (
                  <tr><td colSpan={3} className="text-center text-[var(--text-subtle)] py-4">{t('暂无慢查询记录', 'No slow queries')}</td></tr>
                ) : slows.map((sq, i) => (
                  <tr key={i}>
                    <td className="mono text-[11px] max-w-[420px] truncate">{sq.query}</td>
                    <td className="mono text-[12px]">{sq.calls}</td>
                    <td className="mono text-[12px]">{sq.avg_time_ms}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </Modal>
  )
}
