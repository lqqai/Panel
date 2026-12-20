import { useEffect, useRef, useState } from 'react'
import { Button, Card, Chip, Input } from '@heroui/react'
import { Copy, Play, Send, Sparkles, Square, X } from 'lucide-react'
import { api, copyText, getActiveNodeId, streamAIChat } from '../lib/api'
import { CLOUDFLARE_FREE_MODELS, isCloudflareAIBaseURL } from '../lib/aiPresets'
import { useI18n } from '../lib/i18n'
import { navigateTo } from '../lib/nav'
import { HeroSelect, Modal } from './UiPrimitives'

interface AiProviderOpt {
  id: string
  name: string
  base_url?: string
  model: string
  is_default: boolean
  enabled: boolean
}

interface RiskResp {
  level: 'read_only' | 'modifying' | 'dangerous'
  reasons: string[]
  blocked_by_default: boolean
  allow_dangerous: boolean
}

interface ExecResult {
  cmd: string
  nodeId: string
  exitCode: number
  output: string
  durationMs: number
}

// Parse fenced bash/sh/shell blocks out of assistant messages.
function parseMessageParts(text: string): { kind: 'text' | 'bash'; content: string }[] {
  const parts: { kind: 'text' | 'bash'; content: string }[] = []
  const re = /```(?:bash|sh|shell|zsh)\s*\r?\n([\s\S]*?)```/gi
  let lastIdx = 0
  let m: RegExpExecArray | null
  while ((m = re.exec(text)) !== null) {
    if (m.index > lastIdx) {
      parts.push({ kind: 'text', content: text.slice(lastIdx, m.index) })
    }
    const cmd = m[1].trim()
    if (cmd) {
      parts.push({ kind: 'bash', content: cmd })
    }
    lastIdx = re.lastIndex
  }
  if (lastIdx < text.length) {
    parts.push({ kind: 'text', content: text.slice(lastIdx) })
  }
  return parts.length > 0 ? parts : [{ kind: 'text', content: text }]
}

export function AiDrawer({
  open,
  onClose,
  navKey,
  navLabel,
  isViewer,
  externalPrompt,
  onClearExternalPrompt,
}: {
  open: boolean
  onClose: () => void
  navKey: string
  navLabel: string
  isViewer: boolean
  externalPrompt?: string
  onClearExternalPrompt?: () => void
}) {
  const { lang, t } = useI18n()
  const [aiInput, setAiInput] = useState('')
  const [aiMsgs, setAiMsgs] = useState<{ role: 'user' | 'assistant'; content: string }[]>([])
  const [aiStreaming, setAiStreaming] = useState(false)
  const [providers, setProviders] = useState<AiProviderOpt[]>([])
  const [providerId, setProviderId] = useState('')
  const [modelOverride, setModelOverride] = useState('')
  const aiScrollRef = useRef<HTMLDivElement>(null)
  const abortRef = useRef<AbortController | null>(null)
  const lastMsgsRef = useRef(aiMsgs)
  lastMsgsRef.current = aiMsgs

  const [pendingCmd, setPendingCmd] = useState<{ cmd: string; nodeId: string; risk: RiskResp } | null>(null)
  const [confirmNodeInput, setConfirmNodeInput] = useState('')
  const [executing, setExecuting] = useState(false)
  const [lastExec, setLastExec] = useState<ExecResult | null>(null)

  useEffect(() => {
    if (!open || isViewer) return
    const refreshProviders = (preferDefault = false) => {
      api<AiProviderOpt[]>('/api/v1/ai/providers', { nodeId: 'local', silentError: true })
        .then((list) => {
          const enabled = (list || []).filter((p) => p.enabled)
          setProviders(enabled)
          setProviderId((prev) => {
            if (!preferDefault && prev && enabled.some((p) => p.id === prev)) return prev
            const def = enabled.find((p) => p.is_default) || enabled[0]
            return def?.id || ''
          })
        })
        .catch(() => {})
    }
    refreshProviders(false)
    const onProvidersUpdated = () => refreshProviders(true)
    window.addEventListener('panel:ai-providers-updated', onProvidersUpdated)
    return () => {
      window.removeEventListener('panel:ai-providers-updated', onProvidersUpdated)
    }
  }, [open, isViewer])

  useEffect(() => {
    aiScrollRef.current?.scrollTo({ top: aiScrollRef.current.scrollHeight })
  }, [aiMsgs, lastExec])

  useEffect(() => {
    return () => {
      abortRef.current?.abort()
    }
  }, [])

  const stopAI = () => {
    abortRef.current?.abort()
    abortRef.current = null
    setAiStreaming(false)
  }

  const sendAI = async (textOverride?: string) => {
    const prompt = (textOverride ?? aiInput).trim()
    if (!prompt || aiStreaming) return
    if (!textOverride) setAiInput('')
    const nextMsgs: { role: 'user' | 'assistant'; content: string }[] = [
      ...lastMsgsRef.current,
      { role: 'user', content: prompt },
    ]
    setAiMsgs(nextMsgs)
    setAiStreaming(true)
    setAiMsgs((prev) => [...prev, { role: 'assistant', content: '' }])

    const ctrl = new AbortController()
    abortRef.current = ctrl

    await streamAIChat(
      navKey,
      `当前导航页: ${navLabel} (${navKey}) / 当前节点: ${getActiveNodeId()}`,
      nextMsgs,
      (delta) => {
        setAiMsgs((prev) => {
          const copy = [...prev]
          const last = copy[copy.length - 1]
          if (last && last.role === 'assistant') {
            copy[copy.length - 1] = { ...last, content: last.content + delta }
          }
          return copy
        })
      },
      () => {
        abortRef.current = null
        setAiStreaming(false)
      },
      (err) => {
        setAiMsgs((prev) => {
          const copy = [...prev]
          copy[copy.length - 1] = {
            role: 'assistant',
            content: `[${t('错误', 'Error')}] ${err}`,
          }
          return copy
        })
        abortRef.current = null
        setAiStreaming(false)
      },
      { providerId: providerId || undefined, model: modelOverride || undefined, signal: ctrl.signal },
    )
  }

  const prepareRun = async (cmd: string) => {
    const nodeId = getActiveNodeId() || 'local'
    try {
      const risk = await api<RiskResp>('/api/v1/ai/command/classify', {
        method: 'POST',
        nodeId: 'local',
        body: JSON.stringify({ command: cmd }),
      })
      setConfirmNodeInput('')
      setPendingCmd({ cmd, nodeId, risk })
    } catch {
      // handled
    }
  }

  const executePending = async () => {
    if (!pendingCmd) return
    setExecuting(true)
    try {
      const res = await api<{ exit_code: number; output: string; duration_ms: number }>(
        '/api/v1/ai/command/execute',
        {
          method: 'POST',
          nodeId: pendingCmd.nodeId,
          confirm: true,
          body: JSON.stringify({
            command: pendingCmd.cmd,
            timeout_sec: 30,
            confirm_node_name: confirmNodeInput.trim(),
          }),
        },
      )
      setLastExec({
        cmd: pendingCmd.cmd,
        nodeId: pendingCmd.nodeId,
        exitCode: res.exit_code,
        output: res.output || '',
        durationMs: res.duration_ms,
      })
      setPendingCmd(null)
    } finally {
      setExecuting(false)
    }
  }

  useEffect(() => {
    if (externalPrompt) {
      sendAI(externalPrompt)
      onClearExternalPrompt?.()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [externalPrompt])

  if (!open) return null

  const aiQuickChips =
    lang === 'en'
      ? [
          'Check 502 error causes and Nginx configuration issues',
          'Show Linux commands to inspect highest CPU/memory processes and disk IO',
          'Generate a daily automated PostgreSQL backup command',
        ]
      : [
          '排查 502 错误原因并给出 Nginx 配置检查',
          '列出占用 CPU 与内存最高进程及磁盘 IO 检查命令',
          '帮我生成一条每日自动备份 PostgreSQL 的脚本',
        ]

  const activeNode = getActiveNodeId() || 'local'
  const activeProvider = providers.find((p) => p.id === providerId) || providers[0]
  const isActiveCF = Boolean(activeProvider && isCloudflareAIBaseURL(activeProvider.base_url || ''))
  const activeModelValue = modelOverride || activeProvider?.model || ''
  const isDangerousBlocked = pendingCmd?.risk.level === 'dangerous' && !pendingCmd.risk.allow_dangerous
  const needsNodeConfirm = pendingCmd?.risk.level === 'dangerous' && pendingCmd.risk.allow_dangerous

  return (
    <div
      className="fixed inset-0 z-40 flex justify-end bg-black/40 lg:static lg:inset-auto lg:z-auto lg:bg-transparent"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose()
      }}
    >
      <aside className="w-full sm:w-96 lg:w-96 h-full shrink-0 border-l border-[var(--border)] bg-[var(--bg-elevated)] flex flex-col shadow-2xl lg:shadow-none">
        <div className="h-11 px-3.5 border-b border-[var(--border)] flex items-center justify-between gap-2">
          <div className="flex items-center gap-2 font-semibold text-[12px] min-w-0">
            <Sparkles className="w-3.5 h-3.5 shrink-0" />
            <span className="truncate">{t('AI 运维助手', 'AI Ops Assistant')}</span>
          </div>
          <div className="flex items-center gap-1.5 shrink-0">
            {providers.length > 0 && (
              <HeroSelect
                size="sm"
                ariaLabel={t('AI 模型', 'AI Provider')}
                value={providerId}
                onChange={(v) => {
                  setProviderId(v)
                  setModelOverride('')
                }}
                options={providers.map((p) => ({ value: p.id, label: `${p.name} · ${p.model}` }))}
                className="w-36"
              />
            )}
            <Button size="sm" variant="outline" isIconOnly onPress={onClose} aria-label={t('关闭 AI 抽屉', 'Close AI drawer')}>
              <X className="w-3.5 h-3.5" />
            </Button>
          </div>
        </div>
        {isActiveCF && (
          <div className="px-3 py-1.5 border-b border-[var(--border)] bg-[var(--bg-elevated)] flex items-center gap-2">
            <span className="text-[11px] text-[var(--text-muted)] shrink-0">{t('CF 免费模型', 'CF Model')}</span>
            <HeroSelect
              size="sm"
              ariaLabel={t('切换 Cloudflare 免费模型', 'Switch Cloudflare Free Model')}
              value={activeModelValue}
              onChange={setModelOverride}
              className="flex-1 min-w-0"
              options={[
                ...CLOUDFLARE_FREE_MODELS.map((m) => ({ value: m.id, label: `${m.label} · ${t(m.descZh, m.descEn)}` })),
                ...(activeProvider?.model && !CLOUDFLARE_FREE_MODELS.some((m) => m.id === activeProvider.model)
                  ? [{ value: activeProvider.model, label: activeProvider.model }]
                  : []),
              ]}
            />
          </div>
        )}
        <div className="px-3 py-2 border-b border-[var(--border)] flex flex-wrap gap-1.5 bg-[var(--surface-2)]">
          {aiQuickChips.map((chip) => (
            <button key={chip} className="panel-badge cursor-pointer hover:border-[var(--text)]" onClick={() => sendAI(chip)}>
              {chip.slice(0, lang === 'en' ? 24 : 14)}...
            </button>
          ))}
        </div>
        <div ref={aiScrollRef} className="flex-1 overflow-y-auto p-3 space-y-3">
          {aiMsgs.length === 0 && (
            <Card className="bg-[var(--surface-2)] border border-[var(--border)] rounded-xl p-3 text-[11px] text-[var(--text-muted)] space-y-2">
              <div>
                {t(
                  '已关联当前页面上下文 ({nav}) 与目标节点 ({node})。AI 给出的 bash 命令可经服务端风险分级与人工确认后直接执行。',
                  'Context attached ({nav}) / node ({node}). Proposed bash commands can be executed after risk check and confirmation.',
                  { nav: navLabel, node: activeNode },
                )}
              </div>
              {providers.length === 0 && !isViewer && (
                <Button
                  size="sm"
                  variant="primary"
                  onPress={() => {
                    navigateTo('settings', 'ai')
                    onClose()
                  }}
                >
                  {t('前往配置 Cloudflare 免费 AI →', 'Configure Cloudflare Free AI →')}
                </Button>
              )}
            </Card>
          )}
          {aiMsgs.map((m, idx) => (
            <div
              key={idx}
              className={`p-3 rounded-xl text-[12px] whitespace-pre-wrap break-words ${
                m.role === 'user'
                  ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] ml-6'
                  : 'panel-surface mr-2 text-[11px] space-y-2'
              }`}
            >
              {m.role === 'user'
                ? m.content
                : !m.content && aiStreaming && idx === aiMsgs.length - 1
                  ? '...'
                  : parseMessageParts(m.content).map((pt, pIdx) =>
                      pt.kind === 'text' ? (
                        <div key={pIdx} className="whitespace-pre-wrap leading-relaxed">{pt.content}</div>
                      ) : (
                        <div key={pIdx} className="rounded-lg border border-[var(--border)] bg-[var(--bg-elevated)] overflow-hidden">
                          <pre className="p-2 mono text-[11px] overflow-x-auto whitespace-pre-wrap break-all">{pt.content}</pre>
                          <div className="px-2 py-1 border-t border-[var(--border)] bg-[var(--surface-2)] flex items-center justify-end gap-1.5">
                            <Button size="sm" variant="outline" onPress={() => copyText(pt.content)}>
                              <Copy className="w-3 h-3 mr-1" />
                              {t('复制', 'Copy')}
                            </Button>
                            {!isViewer && (
                              <Button size="sm" variant="primary" onPress={() => prepareRun(pt.content)}>
                                <Play className="w-3 h-3 mr-1" />
                                {t(`在 ${activeNode} 执行`, `Run on ${activeNode}`)}
                              </Button>
                            )}
                          </div>
                        </div>
                      ),
                    )}
            </div>
          ))}

          {lastExec && (
            <Card className="border border-[var(--border)] bg-[var(--surface-2)] rounded-xl p-2.5 space-y-1.5">
              <div className="flex items-center justify-between gap-2 text-[11px] mono">
                <Chip size="sm" color={lastExec.exitCode === 0 ? 'success' : 'danger'} variant="soft">
                  exit {lastExec.exitCode} · {lastExec.durationMs}ms
                </Chip>
                <span className="text-[var(--text-muted)] truncate">{lastExec.nodeId}</span>
              </div>
              <pre className="mono text-[10px] max-h-40 overflow-auto whitespace-pre-wrap break-all p-2 rounded bg-[var(--bg-elevated)] border border-[var(--border)]">
                {lastExec.output || t('(无输出)', '(no output)')}
              </pre>
              <Button
                size="sm"
                variant="outline"
                fullWidth
                onPress={() => {
                  sendAI(
                    `我已在节点 ${lastExec.nodeId} 执行了命令：\n\`\`\`bash\n${lastExec.cmd}\n\`\`\`\n退出码: ${lastExec.exitCode}\n输出:\n\`\`\`\n${lastExec.output.slice(-4000)}\n\`\`\`\n请基于以上结果继续分析下一步。`,
                  )
                }}
              >
                <Sparkles className="w-3 h-3 mr-1" />
                {t('将输出发回 AI 继续分析', 'Continue analysis with output')}
              </Button>
            </Card>
          )}
        </div>
        <form
          className="p-3 border-t border-[var(--border)] flex gap-2"
          onSubmit={(e) => {
            e.preventDefault()
            sendAI()
          }}
        >
          <Input
            className="flex-1 h-8 text-[12px]"
            placeholder={t('输入问题或诊断指令...', 'Ask a question or diagnostic command...')}
            value={aiInput}
            onChange={(e) => setAiInput(e.target.value)}
          />
          {aiStreaming ? (
            <Button
              type="button"
              size="sm"
              variant="danger"
              isIconOnly
              onPress={stopAI}
              aria-label={t('停止生成', 'Stop Generating')}
            >
              <Square className="w-3.5 h-3.5" />
            </Button>
          ) : (
            <Button type="submit" size="sm" variant="primary" isIconOnly>
              <Send className="w-3.5 h-3.5" />
            </Button>
          )}
        </form>
      </aside>

      {pendingCmd && (
        <Modal title={t('确认执行 AI 建议命令', 'Confirm AI Command Execution')} onClose={() => setPendingCmd(null)} widthClass="max-w-lg">
          <div className="space-y-3">
            <div className="flex flex-wrap items-center gap-2 text-[12px]">
              <span>{t('目标节点：', 'Target Node:')} <strong className="mono">{pendingCmd.nodeId}</strong></span>
              <Chip
                size="sm"
                variant="soft"
                color={
                  pendingCmd.risk.level === 'dangerous'
                    ? 'danger'
                    : pendingCmd.risk.level === 'modifying'
                      ? 'warning'
                      : 'success'
                }
              >
                {pendingCmd.risk.level === 'dangerous'
                  ? t('高危', 'DANGEROUS')
                  : pendingCmd.risk.level === 'modifying'
                    ? t('修改系统', 'MODIFYING')
                    : t('只读', 'READ-ONLY')}
              </Chip>
            </div>
            {(pendingCmd.risk.reasons || []).length > 0 && (
              <div className="text-[11px] text-[var(--text-muted)]">
                {t('风险提示：', 'Risk reasons: ')}{pendingCmd.risk.reasons.join('；')}
              </div>
            )}
            <pre className="mono text-[11px] p-2.5 rounded-lg border border-[var(--border)] bg-[var(--surface-2)] whitespace-pre-wrap break-all max-h-48 overflow-auto">
              {pendingCmd.cmd}
            </pre>
            {isDangerousBlocked && (
              <div className="rounded-lg border border-red-500/40 bg-red-500/10 p-2.5 text-[11px] text-red-600 dark:text-red-300">
                {t(
                  '高危命令默认禁止执行。如确需执行，请先在「设置 → AI」开启「允许 AI 执行高危命令」。',
                  'Dangerous commands are blocked by default. Enable "Allow dangerous AI commands" in Settings → AI first.',
                )}
              </div>
            )}
            {needsNodeConfirm && (
              <div>
                <div className="text-[11px] text-red-500 mb-1">
                  {t('请输入目标节点 ID 或名称（例如 local）以二次确认：', 'Type target node ID or name to confirm:')}
                </div>
                <Input
                  className="mono h-8 w-full"
                  placeholder={pendingCmd.nodeId}
                  value={confirmNodeInput}
                  onChange={(e) => setConfirmNodeInput(e.target.value)}
                />
              </div>
            )}
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setPendingCmd(null)}>{t('取消', 'Cancel')}</Button>
              <Button
                size="sm"
                variant={pendingCmd.risk.level === 'dangerous' ? 'danger' : 'primary'}
                isDisabled={executing || isDangerousBlocked || (needsNodeConfirm && !confirmNodeInput.trim())}
                onPress={executePending}
              >
                {executing ? t('执行中...', 'Running...') : t('确认执行', 'Confirm & Run')}
              </Button>
            </div>
          </div>
        </Modal>
      )}
    </div>
  )
}
