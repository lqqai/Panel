import { useState } from 'react'
import { Button, Chip, Input, TextArea } from '@heroui/react'
import { ChevronDown, ChevronRight, Play, ShieldAlert, Sparkles, X } from 'lucide-react'
import { useI18n } from '../../lib/i18n'

export interface ActionPlanRisk {
  level: 'read_only' | 'modifying' | 'dangerous'
  reasons: string[]
  blocked_by_default: boolean
  allow_dangerous: boolean
}

export function AiActionPlanCard({
  command,
  nodeId,
  risk,
  busy,
  onApprove,
  onDismiss,
}: {
  command: string
  nodeId: string
  risk: ActionPlanRisk
  busy?: boolean
  onApprove: (cmd: string, confirmNodeName?: string) => void
  onDismiss: () => void
}) {
  const { t } = useI18n()
  const [editableCmd, setEditableCmd] = useState(command)
  const [confirmNode, setConfirmNode] = useState('')
  const [expanded, setExpanded] = useState(true)

  const blocked = risk.level === 'dangerous' && !risk.allow_dangerous
  const needConfirmNode = risk.level === 'dangerous' && risk.allow_dangerous
  const levelLabel =
    risk.level === 'dangerous'
      ? t('高危操作', 'Dangerous')
      : risk.level === 'modifying'
        ? t('变更操作', 'Modifying')
        : t('只读诊断', 'Read-only')
  const levelColor = risk.level === 'dangerous' ? 'danger' : risk.level === 'modifying' ? 'warning' : 'success'

  return (
    <div
      data-ai-action-plan="true"
      className="rounded-2xl border border-[var(--border-strong)] bg-[var(--bg-elevated)] overflow-hidden shadow-xs"
    >
      <div className="px-3.5 py-2.5 bg-[var(--surface-2)]/70 border-b border-[var(--border)] flex flex-wrap items-center justify-between gap-2">
        <button
          type="button"
          onClick={() => setExpanded((v) => !v)}
          className="inline-flex items-center gap-2 text-[12px] font-semibold cursor-pointer"
        >
          {expanded ? <ChevronDown className="w-3.5 h-3.5" /> : <ChevronRight className="w-3.5 h-3.5" />}
          <Sparkles className="w-3.5 h-3.5" />
          <span>{t('可执行运维计划', 'Executable Action Plan')}</span>
          <Chip size="sm" variant="soft" color={levelColor} className="text-[10px] h-4 px-1.5">
            {levelLabel}
          </Chip>
          <Chip size="sm" variant="soft" className="mono text-[10px] h-4 px-1.5">
            {nodeId}
          </Chip>
        </button>
        <button
          type="button"
          onClick={onDismiss}
          aria-label={t('跳过此计划', 'Skip plan')}
          className="text-[var(--text-subtle)] hover:text-[var(--text)] cursor-pointer"
        >
          <X className="w-3.5 h-3.5" />
        </button>
      </div>

      {expanded && (
        <div className="p-3.5 space-y-2.5">
          {(risk.reasons || []).length > 0 && (
            <div className="flex items-start gap-1.5 text-[11.5px] text-[var(--text-muted)]">
              <ShieldAlert className="w-3.5 h-3.5 shrink-0 mt-0.5 text-amber-500" />
              <span>{risk.reasons.join('；')}</span>
            </div>
          )}
          <TextArea
            aria-label={t('待执行命令', 'Command to execute')}
            spellCheck={false}
            className="mono w-full min-h-[58px] text-[12px] bg-[var(--surface-2)]/50"
            value={editableCmd}
            onChange={(e) => setEditableCmd(e.target.value)}
          />
          {needConfirmNode && (
            <div className="space-y-1">
              <div className="text-[11px] text-red-600 dark:text-red-400">
                {t('请输入目标节点 ID 确认执行高危命令：', 'Type target node ID to confirm dangerous command:')} <strong className="mono">{nodeId}</strong>
              </div>
              <Input
                className="h-8 w-full mono"
                value={confirmNode}
                onChange={(e) => setConfirmNode(e.target.value)}
                placeholder={nodeId}
              />
            </div>
          )}
          {blocked && (
            <div className="text-[11px] text-red-600 dark:text-red-400">
              {t('高危命令默认禁止执行，如需启用请前往「设置 → AI」显式开启。', 'Dangerous commands are blocked by default. Enable in Settings → AI.')}
            </div>
          )}
          <div className="flex flex-wrap items-center justify-end gap-2">
            <Button size="sm" variant="outline" isDisabled={busy} onPress={onDismiss}>
              {t('跳过', 'Skip')}
            </Button>
            <Button
              size="sm"
              variant={risk.level === 'dangerous' ? 'danger' : 'primary'}
              isDisabled={
                busy ||
                blocked ||
                !editableCmd.trim() ||
                (needConfirmNode && confirmNode.trim() !== nodeId)
              }
              onPress={() => onApprove(editableCmd.trim(), needConfirmNode ? confirmNode.trim() : undefined)}
            >
              <Play className="w-3.5 h-3.5" />
              <span>{busy ? t('执行中...', 'Running...') : t('批准执行并回传日志', 'Approve & Run')}</span>
            </Button>
          </div>
        </div>
      )}
    </div>
  )
}
