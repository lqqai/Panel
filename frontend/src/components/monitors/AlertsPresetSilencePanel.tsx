import { useEffect, useState } from 'react'
import { Button, Card, Chip, Input, Label } from '@heroui/react'
import { BellOff, Sparkles, Trash2 } from 'lucide-react'
import { api, fmtTime } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { HeroSelect } from '../UiPrimitives'

interface SilenceItem {
  id: string
  node_id: string
  reason: string
  expires_at: number
}

export function AlertsPresetSilencePanel({
  nodes,
  isViewer,
  onPresetApplied,
  toast,
}: {
  nodes: { id: string; name: string }[]
  isViewer: boolean
  onPresetApplied: () => void
  toast: (m: string, err?: boolean) => void
}) {
  const { t } = useI18n()
  const [silences, setSilences] = useState<SilenceItem[]>([])
  const [nodeId, setNodeId] = useState('*')
  const [durMin, setDurMin] = useState('60')
  const [reason, setReason] = useState('')
  const [applying, setApplying] = useState(false)

  const loadSilences = () => {
    api<SilenceItem[]>('/api/v1/monitors/silences', { nodeId: 'local', silentError: true })
      .then((list) => setSilences(list || []))
      .catch(() => {})
  }

  useEffect(() => {
    loadSilences()
  }, [])

  if (isViewer) return null

  return (
    <div className="grid grid-cols-1 lg:grid-cols-2 gap-3.5 shrink-0">
      <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 space-y-2.5 shadow-xs">
        <div className="flex items-start justify-between gap-3">
          <div className="space-y-0.5">
            <div className="text-[13px] font-semibold flex items-center gap-1.5">
              <Sparkles className="w-4 h-4" />
              {t('一键推荐告警套装', 'Recommended Alert Preset')}
            </div>
            <p className="text-[11.5px] text-[var(--text-muted)] leading-relaxed">
              {t(
                '一键启用：CPU/内存/硬盘 ≥90%（连续 3 次）、节点离线、容器异常退出、证书剩 3 天预警、VPS 到期前 7 天提醒及恢复通知。',
                'One-click: CPU/RAM/Disk ≥90%, node offline, container exit, cert 3d, VPS expiry 7d & recovery alerts.',
              )}
            </p>
          </div>
          <Button
            size="sm"
            variant="primary"
            isDisabled={applying}
            onPress={async () => {
              setApplying(true)
              try {
                await api('/api/v1/monitors/alerts/apply-preset', { method: 'POST', nodeId: 'local' })
                toast(t('已应用推荐告警套装', 'Recommended alert preset applied'))
                onPresetApplied()
              } finally {
                setApplying(false)
              }
            }}
          >
            {applying ? t('应用中...', 'Applying...') : t('一键开启', 'Apply')}
          </Button>
        </div>
      </Card>

      <Card className="bg-[var(--bg-elevated)] border border-[var(--border)] rounded-2xl p-4 space-y-2.5 shadow-xs">
        <div className="text-[13px] font-semibold flex items-center gap-1.5">
          <BellOff className="w-4 h-4" />
          {t('维护静默（免打扰）', 'Maintenance Silence')}
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-2 items-end">
          <div>
            <Label className="text-[10.5px] text-[var(--text-subtle)] block mb-1">{t('目标节点', 'Node')}</Label>
            <HeroSelect
              size="sm"
              value={nodeId}
              onChange={setNodeId}
              options={[
                { value: '*', label: t('全部节点', 'All Nodes') },
                ...nodes.map((n) => ({ value: n.id, label: n.name })),
              ]}
            />
          </div>
          <div>
            <Label className="text-[10.5px] text-[var(--text-subtle)] block mb-1">{t('时长', 'Duration')}</Label>
            <HeroSelect
              size="sm"
              value={durMin}
              onChange={setDurMin}
              options={[
                { value: '30', label: t('30 分钟', '30 min') },
                { value: '60', label: t('1 小时', '1 hour') },
                { value: '180', label: t('3 小时', '3 hours') },
                { value: '720', label: t('12 小时', '12 hours') },
                { value: '1440', label: t('24 小时', '24 hours') },
              ]}
            />
          </div>
          <div className="flex gap-1.5">
            <Input
              className="h-8 flex-1 text-[12px]"
              placeholder={t('原因(可选)', 'Reason')}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
            />
            <Button
              size="sm"
              variant="outline"
              onPress={async () => {
                await api('/api/v1/monitors/silences', {
                  method: 'POST',
                  nodeId: 'local',
                  body: JSON.stringify({ node_id: nodeId, duration_minutes: Number(durMin) || 60, reason: reason.trim() }),
                })
                setReason('')
                toast(t('已开启免打扰静默窗口', 'Silence window created'))
                loadSilences()
              }}
            >
              {t('静默', 'Mute')}
            </Button>
          </div>
        </div>
        {silences.length > 0 && (
          <div className="flex flex-wrap gap-1.5 pt-1">
            {silences.map((s) => (
              <Chip key={s.id} size="sm" variant="soft" className="text-[11px] gap-1.5 pr-1">
                <span>
                  {s.node_id === '*' ? t('全部', 'All') : s.node_id} · {t('至', 'until')} {fmtTime(s.expires_at).slice(11, 16)}
                  {s.reason ? ` (${s.reason})` : ''}
                </span>
                <button
                  type="button"
                  aria-label={t('取消静默', 'Remove silence')}
                  onClick={async () => {
                    await api(`/api/v1/monitors/silences/${s.id}`, { method: 'DELETE', nodeId: 'local' })
                    loadSilences()
                  }}
                  className="cursor-pointer hover:text-red-500"
                >
                  <Trash2 className="w-3 h-3" />
                </button>
              </Chip>
            ))}
          </div>
        )}
      </Card>
    </div>
  )
}
