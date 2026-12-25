import { useEffect, useRef, useState } from 'react'
import { Button, Chip, Input, Spinner } from '@heroui/react'
import {
  ArrowDown,
  ChevronDown,
  ChevronRight,
  Copy,
  GripHorizontal,
  History,
  Maximize2,
  Minimize2,
  Plus,
  Send,
  Sparkles,
  Square,
  Terminal,
  Trash2,
  X,
} from 'lucide-react'
import { api, copyText, getActiveNodeId, getCached, streamAIChat } from '../lib/api'
import { CLOUDFLARE_FREE_MODELS, isCloudflareAIBaseURL } from '../lib/aiPresets'
import { useI18n, type Lang } from '../lib/i18n'
import { useUiMode } from '../lib/uiMode'
import { navigateTo } from '../lib/nav'
import { AiMarkdown } from './ai/AiMarkdown'
import { parseMarkdownBlocks } from './ai/aiMarkdownParser'
import {
  AiExecRecord,
  AiMessage,
  AiSession,
  createAiSession,
  deriveSessionTitle,
  loadAiSessions,
  saveAiSessions,
  upsertAiSession,
} from './ai/aiSessionStore'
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

interface WinRect {
  x: number
  y: number
  w: number
  h: number
}

const AI_WIN_STORAGE_KEY = 'panel_ai_win_rect'
const AI_AUTO_RO_STORAGE_KEY = 'panel_ai_auto_ro'
const MAX_AUTO_STEPS = 5

function extractLastRunnableBash(markdown: string): string | null {
  const blocks = parseMarkdownBlocks(markdown)
  for (let i = blocks.length - 1; i >= 0; i--) {
    const b = blocks[i]
    if (b.kind === 'code' && b.runnable && b.content.trim()) {
      return b.content.trim()
    }
  }
  return null
}

function buildExecPrompt(cmd: string, nodeId: string, exitCode: number, output: string, lang: Lang): string {
  if (lang === 'en') {
    const clippedEn = (output || '(no output)').slice(-6000)
    return `Executed on node ${nodeId}:\n\`\`\`bash\n${cmd}\n\`\`\`\nExit code: ${exitCode}\nOutput:\n\`\`\`\n${clippedEn}\n\`\`\`\nContinue the analysis based on this real output. If you already have enough information, give the conclusion and recommendations directly; only emit one concise read-only command if more information is still needed.`
  }
  const clipped = (output || '(无输出)').slice(-6000) // i18n-ignore: zh branch of the bilingual prompt
  return `已在节点 ${nodeId} 执行命令：\n\`\`\`bash\n${cmd}\n\`\`\`\n退出码: ${exitCode}\n输出:\n\`\`\`\n${clipped}\n\`\`\`\n请基于以上真实输出继续分析。若信息已充分请直接给出结论与建议；仅在仍需补充信息时再输出 1 条精简只读命令。`
}

function loadAutoReadOnly(): boolean {
  try {
    const raw = localStorage.getItem(AI_AUTO_RO_STORAGE_KEY)
    if (raw === '0' || raw === 'false') return false
    if (raw === '1' || raw === 'true') return true
  } catch {
    // ignore storage errors
  }
  return true
}

function saveAutoReadOnly(v: boolean) {
  try {
    localStorage.setItem(AI_AUTO_RO_STORAGE_KEY, v ? '1' : '0')
  } catch {
    // ignore storage errors
  }
}

function computeDefaultRect(): WinRect {
  if (typeof window === 'undefined') {
    return { x: 400, y: 80, w: 620, h: 740 }
  }
  const vw = window.innerWidth
  const vh = window.innerHeight
  const w = Math.min(620, Math.max(420, vw - 40))
  const h = Math.min(740, Math.max(440, vh - 96))
  const x = Math.max(16, vw - w - 20)
  const y = Math.max(60, vh - h - 20)
  return { x, y, w, h }
}

function clampRect(r: WinRect): WinRect {
  if (typeof window === 'undefined') return r
  const vw = window.innerWidth
  const vh = window.innerHeight
  const maxW = Math.max(360, vw - 24)
  const maxH = Math.max(360, vh - 24)
  const w = Math.min(maxW, Math.max(Math.min(420, maxW), r.w))
  const h = Math.min(maxH, Math.max(Math.min(400, maxH), r.h))
  const x = Math.min(Math.max(12, vw - w - 12), Math.max(12, r.x))
  const y = Math.min(Math.max(12, vh - h - 12), Math.max(12, r.y))
  return { x, y, w, h }
}

function loadStoredRect(): WinRect {
  try {
    const raw = localStorage.getItem(AI_WIN_STORAGE_KEY)
    if (raw) {
      const parsed = JSON.parse(raw) as Partial<WinRect>
      if (
        typeof parsed.x === 'number' &&
        typeof parsed.y === 'number' &&
        typeof parsed.w === 'number' &&
        typeof parsed.h === 'number'
      ) {
        return clampRect({ x: parsed.x, y: parsed.y, w: parsed.w, h: parsed.h })
      }
    }
  } catch {
    // ignore storage errors
  }
  return computeDefaultRect()
}

function saveStoredRect(r: WinRect) {
  try {
    localStorage.setItem(AI_WIN_STORAGE_KEY, JSON.stringify(r))
  } catch {
    // ignore storage errors
  }
}

function ExecRecordCard({ exec }: { exec: AiExecRecord }) {
  const { t } = useI18n()
  const [expanded, setExpanded] = useState(false)
  const firstLine = exec.cmd.split('\n').map((s) => s.trim()).find((s) => s && !s.startsWith('#')) || exec.cmd.trim()
  const ok = exec.exitCode === 0

  return (
    <div className="rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/75 overflow-hidden text-[12px]">
      <div className="flex items-center gap-1.5 px-2.5 py-1.5">
        <button
          type="button"
          onClick={() => setExpanded((v) => !v)}
          className="flex-1 min-w-0 flex items-center gap-1.5 text-left cursor-pointer hover:text-[var(--text)]"
        >
          {expanded ? <ChevronDown className="w-3.5 h-3.5 shrink-0 text-[var(--text-subtle)]" /> : <ChevronRight className="w-3.5 h-3.5 shrink-0 text-[var(--text-subtle)]" />}
          <Terminal className="w-3.5 h-3.5 shrink-0 text-[var(--text-subtle)]" />
          <span
            className={`mono text-[10.5px] px-1.5 py-0.5 rounded shrink-0 ${
              ok
                ? 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300'
                : 'bg-red-500/15 text-red-700 dark:text-red-300'
            }`}
          >
            {exec.auto ? t('自动', 'AUTO') : t('执行', 'RUN')} · exit {exec.exitCode} · {exec.durationMs}ms
          </span>
          <span className="mono text-[11px] text-[var(--text-muted)] truncate">{firstLine}</span>
        </button>
        <Button
          size="sm"
          variant="outline"
          isIconOnly
          aria-label={t('复制命令输出', 'Copy output')}
          onPress={() => void copyText(exec.output || exec.cmd)}
        >
          <Copy className="w-3 h-3" />
        </Button>
      </div>
      {expanded && (
        <div className="border-t border-[var(--border)] p-2.5 space-y-2 bg-[var(--bg-elevated)]">
          <pre className="mono text-[11px] text-[var(--text-muted)] whitespace-pre overflow-x-auto max-h-28">{exec.cmd}</pre>
          <pre className="mono text-[11.5px] p-2 rounded-lg border border-[var(--border)] bg-[var(--surface-2)] whitespace-pre overflow-auto max-h-60">
            {exec.output || t('(无输出)', '(no output)')}
          </pre>
        </div>
      )}
    </div>
  )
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
  const { isSimple } = useUiMode()
  const [aiInput, setAiInput] = useState('')
  const [sessions, setSessions] = useState<AiSession[]>(() => loadAiSessions())
  const [activeSessionId, setActiveSessionId] = useState<string>(() => {
    const existing = loadAiSessions()
    return existing[0]?.id || createAiSession(getActiveNodeId() || 'local').id
  })
  const [aiMsgs, setAiMsgs] = useState<AiMessage[]>(() => loadAiSessions()[0]?.messages || [])
  const [aiStreaming, setAiStreaming] = useState(false)
  const [historyOpen, setHistoryOpen] = useState(false)
  const [autoReadOnly, setAutoReadOnly] = useState<boolean>(() => loadAutoReadOnly())
  const [autoRunning, setAutoRunning] = useState<{ cmd: string; nodeId: string; step: number } | null>(null)
  const [pendingApproval, setPendingApproval] = useState<{ cmd: string; nodeId: string; risk: RiskResp } | null>(null)
  const cachedInitialProviders = (getCached<AiProviderOpt[]>('/api/v1/ai/providers', 'local') || []).filter(
    (p) => p.enabled,
  )
  const [providers, setProviders] = useState<AiProviderOpt[]>(cachedInitialProviders)
  const [providersLoaded, setProvidersLoaded] = useState<boolean>(cachedInitialProviders.length > 0)
  const [providerId, setProviderId] = useState(() => {
    const def = cachedInitialProviders.find((p) => p.is_default) || cachedInitialProviders[0]
    return def?.id || ''
  })
  const [modelOverride, setModelOverride] = useState('')
  const [showScrollDown, setShowScrollDown] = useState(false)

  const aiScrollRef = useRef<HTMLDivElement>(null)
  const stickToBottomRef = useRef(true)
  const inputRef = useRef<HTMLTextAreaElement>(null)
  const abortRef = useRef<AbortController | null>(null)
  const cancelledRef = useRef(false)
  const lastMsgsRef = useRef(aiMsgs)
  lastMsgsRef.current = aiMsgs
  const activeSessionIdRef = useRef(activeSessionId)
  activeSessionIdRef.current = activeSessionId
  const autoReadOnlyRef = useRef(autoReadOnly)
  autoReadOnlyRef.current = autoReadOnly

  const [pendingCmd, setPendingCmd] = useState<{ cmd: string; nodeId: string; risk: RiskResp } | null>(null)
  const [confirmNodeInput, setConfirmNodeInput] = useState('')
  const [executing, setExecuting] = useState(false)
  const [runningCmd, setRunningCmd] = useState('')

  const [isMobile, setIsMobile] = useState(() => (typeof window !== 'undefined' ? window.innerWidth < 640 : false))
  const [winRect, setWinRect] = useState<WinRect>(() => loadStoredRect())
  const [maximized, setMaximized] = useState(false)
  const [dragging, setDragging] = useState(false)
  const rectRef = useRef(winRect)
  rectRef.current = winRect

  useEffect(() => {
    const onResize = () => {
      setIsMobile(window.innerWidth < 640)
      setWinRect((prev) => clampRect(prev))
    }
    window.addEventListener('resize', onResize)
    return () => window.removeEventListener('resize', onResize)
  }, [])

  useEffect(() => {
    const el = inputRef.current
    if (!el) return
    el.style.height = 'auto'
    el.style.height = `${Math.min(120, Math.max(36, el.scrollHeight))}px`
  }, [aiInput, open])

  const startDrag = (e: React.MouseEvent<HTMLDivElement>) => {
    if (maximized || isMobile || e.button !== 0) return
    const target = e.target as HTMLElement | null
    if (target?.closest('button, input, select, a, [role="button"], [role="listbox"]')) return
    e.preventDefault()
    const startX = e.clientX
    const startY = e.clientY
    const origin = rectRef.current
    setDragging(true)
    const onMove = (ev: MouseEvent) => {
      const next = clampRect({
        ...origin,
        x: origin.x + (ev.clientX - startX),
        y: origin.y + (ev.clientY - startY),
      })
      rectRef.current = next
      setWinRect(next)
    }
    const onUp = () => {
      setDragging(false)
      saveStoredRect(rectRef.current)
      window.removeEventListener('mousemove', onMove)
      window.removeEventListener('mouseup', onUp)
    }
    window.addEventListener('mousemove', onMove)
    window.addEventListener('mouseup', onUp)
  }

  const startResize = (dir: 'w' | 'e' | 's' | 'sw' | 'se') => (e: React.MouseEvent) => {
    if (maximized || isMobile || e.button !== 0) return
    e.preventDefault()
    e.stopPropagation()
    const startX = e.clientX
    const startY = e.clientY
    const origin = rectRef.current
    setDragging(true)
    const onMove = (ev: MouseEvent) => {
      const dx = ev.clientX - startX
      const dy = ev.clientY - startY
      const vw = window.innerWidth
      const vh = window.innerHeight
      const maxW = Math.max(360, vw - 24)
      const maxH = Math.max(360, vh - 24)
      const minW = Math.min(420, maxW)
      const minH = Math.min(400, maxH)
      const { y } = origin
      let { x, w, h } = origin
      if (dir.includes('e')) {
        w = Math.min(Math.max(minW, origin.w + dx), vw - origin.x - 12)
      }
      if (dir.includes('w')) {
        const right = origin.x + origin.w
        const nextW = Math.min(Math.max(minW, origin.w - dx), right - 12)
        w = nextW
        x = right - nextW
      }
      if (dir.includes('s')) {
        h = Math.min(Math.max(minH, origin.h + dy), vh - origin.y - 12)
      }
      const next = { x, y, w, h }
      rectRef.current = next
      setWinRect(next)
    }
    const onUp = () => {
      setDragging(false)
      saveStoredRect(rectRef.current)
      window.removeEventListener('mousemove', onMove)
      window.removeEventListener('mouseup', onUp)
    }
    window.addEventListener('mousemove', onMove)
    window.addEventListener('mouseup', onUp)
  }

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
        .finally(() => {
          setProvidersLoaded(true)
        })
    }
    refreshProviders(false)
    const onProvidersUpdated = () => refreshProviders(true)
    window.addEventListener('panel:ai-providers-updated', onProvidersUpdated)
    return () => {
      window.removeEventListener('panel:ai-providers-updated', onProvidersUpdated)
    }
  }, [open, isViewer])

  const scrollToBottom = () => {
    const el = aiScrollRef.current
    if (!el) return
    el.scrollTop = el.scrollHeight
    stickToBottomRef.current = true
    setShowScrollDown(false)
  }

  useEffect(() => {
    if (stickToBottomRef.current) {
      const el = aiScrollRef.current
      if (el) el.scrollTop = el.scrollHeight
    }
  }, [aiMsgs, autoRunning, pendingApproval])

  useEffect(() => {
    return () => {
      cancelledRef.current = true
      abortRef.current?.abort()
    }
  }, [])

  const persistSessionMessages = (sessionId: string, msgs: AiMessage[]) => {
    if (msgs.length === 0) return
    const nextSession: AiSession = {
      id: sessionId,
      title: deriveSessionTitle(msgs, t('新对话', 'New Chat')),
      nodeId: getActiveNodeId() || 'local',
      updatedAt: Date.now(),
      messages: msgs,
    }
    setSessions((prev) => {
      const updated = upsertAiSession(prev, nextSession)
      saveAiSessions(updated)
      return updated
    })
  }

  const stopAI = () => {
    cancelledRef.current = true
    abortRef.current?.abort()
    abortRef.current = null
    setAiStreaming(false)
    setAutoRunning(null)
    setRunningCmd('')
  }

  const startNewSession = () => {
    stopAI()
    const fresh = createAiSession(getActiveNodeId() || 'local')
    activeSessionIdRef.current = fresh.id
    setActiveSessionId(fresh.id)
    setAiMsgs([])
    setPendingApproval(null)
    setHistoryOpen(false)
    stickToBottomRef.current = true
  }

  const switchSession = (id: string) => {
    if (id === activeSessionId) {
      setHistoryOpen(false)
      return
    }
    stopAI()
    const found = sessions.find((s) => s.id === id)
    if (!found) return
    activeSessionIdRef.current = found.id
    setActiveSessionId(found.id)
    setAiMsgs(found.messages)
    setPendingApproval(null)
    setHistoryOpen(false)
    stickToBottomRef.current = true
  }

  const deleteSessionById = (id: string) => {
    const isCurrent = id === activeSessionIdRef.current
    if (isCurrent) stopAI()
    setSessions((prev) => {
      const next = prev.filter((s) => s.id !== id)
      saveAiSessions(next)
      if (isCurrent) {
        if (next.length > 0) {
          activeSessionIdRef.current = next[0].id
          setActiveSessionId(next[0].id)
          setAiMsgs(next[0].messages)
        } else {
          const fresh = createAiSession(getActiveNodeId() || 'local')
          activeSessionIdRef.current = fresh.id
          setActiveSessionId(fresh.id)
          setAiMsgs([])
        }
        setPendingApproval(null)
      }
      return next
    })
  }

  const streamConversation = async (baseMsgs: AiMessage[], autoStep: number) => {
    const sid = activeSessionIdRef.current
    cancelledRef.current = false
    setAiStreaming(true)
    setPendingApproval(null)
    const streamingPlaceholder: AiMessage[] = [...baseMsgs, { role: 'assistant', content: '' }]
    setAiMsgs(streamingPlaceholder)

    const ctrl = new AbortController()
    abortRef.current = ctrl
    let accAssistant = ''

    const payloadMsgs = baseMsgs.map((m) => ({ role: m.role, content: m.content }))

    await streamAIChat(
      navKey,
      lang === 'en'
        ? `Current page: ${navLabel} (${navKey}) / Active node: ${getActiveNodeId()} / UI mode: ${isSimple ? 'Simple' : 'Geek'}`
        : `当前导航页: ${navLabel} (${navKey}) / 当前节点: ${getActiveNodeId()} / 界面模式: ${isSimple ? '小白模式' : '极客模式'}`,
      payloadMsgs,
      (delta) => {
        accAssistant += delta
        setAiMsgs((prev) => {
          const copy = [...prev]
          const last = copy[copy.length - 1]
          if (last && last.role === 'assistant') {
            copy[copy.length - 1] = { ...last, content: last.content + delta }
          }
          return copy
        })
      },
      async () => {
        const finalMsgs: AiMessage[] = [...baseMsgs, { role: 'assistant', content: accAssistant }]
        setAiMsgs(finalMsgs)
        persistSessionMessages(sid, finalMsgs)
        abortRef.current = null
        setAiStreaming(false)

        if (!isViewer && autoReadOnlyRef.current && !cancelledRef.current && autoStep < MAX_AUTO_STEPS) {
          const candidate = extractLastRunnableBash(accAssistant)
          if (candidate) {
            const nodeId = getActiveNodeId() || 'local'
            try {
              const risk = await api<RiskResp>('/api/v1/ai/command/classify', {
                method: 'POST',
                nodeId: 'local',
                silentError: true,
                body: JSON.stringify({ command: candidate }),
              })
              if (cancelledRef.current) return
              if (risk.level === 'read_only') {
                await runAndContinue(candidate, nodeId, risk, {
                  auto: true,
                  autoContinue: true,
                  nextStep: autoStep + 1,
                })
              } else if (risk.level === 'modifying') {
                setPendingApproval({ cmd: candidate, nodeId, risk })
              }
            } catch {
              // ignore auto classify failure
            }
          }
        }
      },
      (err) => {
        const errMsgs: AiMessage[] = [
          ...baseMsgs,
          { role: 'assistant', content: `[${t('错误', 'Error')}] ${err}` },
        ]
        setAiMsgs(errMsgs)
        persistSessionMessages(sid, errMsgs)
        abortRef.current = null
        setAiStreaming(false)
        setAutoRunning(null)
      },
      { providerId: providerId || undefined, model: modelOverride || undefined, signal: ctrl.signal },
    )
  }

  const runAndContinue = async (
    cmd: string,
    nodeId: string,
    risk: RiskResp,
    opts: { auto?: boolean; autoContinue: boolean; nextStep?: number; confirmNodeName?: string },
  ) => {
    const sid = activeSessionIdRef.current
    setExecuting(true)
    setRunningCmd(cmd)
    setPendingApproval(null)
    if (opts.auto) {
      setAutoRunning({ cmd, nodeId, step: opts.nextStep || 1 })
    }
    try {
      const res = await api<{ exit_code: number; output: string; duration_ms: number }>(
        '/api/v1/ai/command/execute',
        {
          method: 'POST',
          nodeId,
          confirm: true,
          body: JSON.stringify({
            command: cmd,
            timeout_sec: 30,
            confirm_node_name: opts.confirmNodeName || '',
          }),
        },
      )
      if (cancelledRef.current && opts.auto) return
      const execRec: AiExecRecord = {
        cmd,
        nodeId,
        riskLevel: risk.level,
        exitCode: res.exit_code,
        output: res.output || '',
        durationMs: res.duration_ms,
        auto: opts.auto,
      }
      const nextMsgs: AiMessage[] = [
        ...lastMsgsRef.current,
        {
          role: 'user',
          content: buildExecPrompt(cmd, nodeId, res.exit_code, res.output || '', lang),
          exec: execRec,
        },
      ]
      setAiMsgs(nextMsgs)
      persistSessionMessages(sid, nextMsgs)
      setPendingCmd(null)
      setRunningCmd('')
      setAutoRunning(null)
      if (opts.autoContinue && !cancelledRef.current) {
        await streamConversation(nextMsgs, opts.nextStep ?? 1)
      }
    } catch {
      setRunningCmd('')
      setAutoRunning(null)
    } finally {
      setExecuting(false)
    }
  }

  const sendAI = async (textOverride?: string) => {
    const prompt = (textOverride ?? aiInput).trim()
    if (!prompt || aiStreaming || executing) return
    if (!textOverride) setAiInput('')
    stickToBottomRef.current = true
    const sid = activeSessionIdRef.current
    const nextMsgs: AiMessage[] = [
      ...lastMsgsRef.current,
      { role: 'user', content: prompt },
    ]
    setAiMsgs(nextMsgs)
    persistSessionMessages(sid, nextMsgs)
    await streamConversation(nextMsgs, 0)
  }

  const prepareRun = async (cmd: string) => {
    if (executing || aiStreaming) return
    const nodeId = getActiveNodeId() || 'local'
    try {
      const risk = await api<RiskResp>('/api/v1/ai/command/classify', {
        method: 'POST',
        nodeId: 'local',
        body: JSON.stringify({ command: cmd }),
      })
      if (risk.level === 'read_only') {
        cancelledRef.current = false
        await runAndContinue(cmd, nodeId, risk, { auto: false, autoContinue: true, nextStep: 1 })
        return
      }
      setConfirmNodeInput('')
      setPendingCmd({ cmd, nodeId, risk })
    } catch {
      // handled
    }
  }

  const executePendingModal = async (autoContinue: boolean) => {
    if (!pendingCmd) return
    cancelledRef.current = false
    await runAndContinue(pendingCmd.cmd, pendingCmd.nodeId, pendingCmd.risk, {
      auto: false,
      autoContinue,
      nextStep: 1,
      confirmNodeName: confirmNodeInput.trim(),
    })
  }

  useEffect(() => {
    if (externalPrompt) {
      void sendAI(externalPrompt)
      onClearExternalPrompt?.()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [externalPrompt])

  if (!open) return null

  const aiQuickChips = isSimple
    ? lang === 'en'
      ? [
          'Check why my website is unreachable and verify SSL / ports',
          'Check if server memory or disk space is running low',
          'Check why my Docker app stopped unexpectedly',
        ]
      : [
          '帮我检查网站打不开的原因（端口、Nginx 与证书）',
          '看看服务器是不是内存或硬盘快满了',
          '帮我排查 Docker 应用为什么停了',
        ]
    : lang === 'en'
      ? [
          'Check 502 error causes and Nginx configuration issues',
          'Inspect top CPU, memory, and disk I/O processes',
          'Generate a daily automated PostgreSQL backup command',
        ]
      : [
          '排查 502 错误原因并检查 Nginx 配置',
          '检查占用 CPU / 内存 / 磁盘 I/O 最高的进程',
          '帮我生成一条每日自动备份 PostgreSQL 的脚本',
        ]

  const activeNode = getActiveNodeId() || 'local'
  const activeProvider = providers.find((p) => p.id === providerId) || providers[0]
  const isActiveCF = Boolean(activeProvider && isCloudflareAIBaseURL(activeProvider.base_url || ''))
  const activeModelValue = modelOverride || activeProvider?.model || ''
  const isDangerousBlocked = pendingCmd?.risk.level === 'dangerous' && !pendingCmd.risk.allow_dangerous
  const needsNodeConfirm = pendingCmd?.risk.level === 'dangerous' && pendingCmd.risk.allow_dangerous
  const busy = aiStreaming || executing

  const winStyle: React.CSSProperties = isMobile
    ? { width: '100%', height: '100%' }
    : maximized
      ? {
          left: '50%',
          top: '50%',
          width: 'min(1040px, calc(100vw - 48px))',
          height: 'min(860px, calc(100vh - 64px))',
          transform: 'translate(-50%, -50%)',
        }
      : {
          left: winRect.x,
          top: winRect.y,
          width: winRect.w,
          height: winRect.h,
        }

  const windowCard = (
    <section
      style={winStyle}
      aria-label={t('AI 运维助手', 'AI Ops Assistant')}
      className={`${
        isMobile ? 'relative flex-1 w-full h-full rounded-none border-0 pt-safe pb-safe' : 'fixed z-40 rounded-2xl border border-[var(--border-strong)] shadow-2xl'
      } bg-[var(--bg-elevated)] flex flex-col overflow-hidden ${
        dragging ? 'select-none' : ''
      }`}
    >
      {/* Single-Row Clean Header */}
      <div
        onMouseDown={startDrag}
        onDoubleClick={(e) => {
          if (isMobile) return
          const target = e.target as HTMLElement | null
          if (target?.closest('button, input, select, a, [role="button"], [role="listbox"]')) return
          setMaximized((v) => !v)
        }}
        className={`${isMobile ? 'h-14 px-3.5' : 'h-11 px-3'} border-b border-[var(--border)] bg-[var(--surface-2)]/70 flex items-center justify-between gap-2 shrink-0 ${
          !isMobile && !maximized ? 'cursor-move' : ''
        }`}
      >
        <div className="flex items-center gap-1.5 min-w-0">
          {!isMobile && !maximized && (
            <GripHorizontal className="w-3.5 h-3.5 text-[var(--text-subtle)] shrink-0" />
          )}
          <Sparkles className="w-4 h-4 shrink-0" />
          <span className="font-semibold text-[13px] whitespace-nowrap">AI</span>
          <Chip size="sm" variant="soft" className="mono text-[10px] shrink-0 hidden sm:inline-flex">
            {activeNode}
          </Chip>
          <Button
            size="sm"
            variant={historyOpen ? 'primary' : 'outline'}
            onPress={() => setHistoryOpen((v) => !v)}
            aria-label={t('历史对话', 'History')}
            className={isMobile ? 'h-10 px-3 gap-1.5 rounded-xl' : 'h-7 px-2 gap-1'}
          >
            <History className="w-3.5 h-3.5" />
            {sessions.length > 0 && <span className="mono text-[10px]">{sessions.length}</span>}
          </Button>
          <Button
            size="sm"
            variant="outline"
            isIconOnly
            className={isMobile ? 'h-10 w-10 min-w-10 rounded-xl' : 'h-7 w-7 min-w-7'}
            onPress={startNewSession}
            aria-label={t('新建对话', 'New conversation')}
          >
            <Plus className="w-3.5 h-3.5" />
          </Button>
        </div>

        <div className="flex items-center gap-1.5 shrink-0">
          {!isViewer && (
            <button
              type="button"
              onClick={() => {
                setAutoReadOnly((prev) => {
                  const next = !prev
                  saveAutoReadOnly(next)
                  return next
                })
              }}
              title={t(
                '开启后，AI 给出的纯只读诊断命令会自动执行并回传分析（最多 5 步）；修改或高危命令仍需你批准。',
                'Auto-run read-only diagnostic commands and feed output back to AI (up to 5 steps). Modifying/dangerous commands still require approval.',
              )}
              className={`${isMobile ? 'h-9 px-2' : 'h-7 px-2'} rounded-lg border text-[11px] font-medium inline-flex items-center gap-1.5 cursor-pointer transition-colors whitespace-nowrap ${
                autoReadOnly
                  ? 'border-emerald-500/40 bg-emerald-500/12 text-emerald-700 dark:text-emerald-300'
                  : 'border-[var(--border)] bg-[var(--bg-elevated)] text-[var(--text-muted)]'
              }`}
            >
              <span className={`w-1.5 h-1.5 rounded-full ${autoReadOnly ? 'bg-emerald-500' : 'bg-[var(--text-subtle)]'}`} />
              <span>{t('自动只读', 'Auto RO')}</span>
            </button>
          )}

          {isActiveCF ? (
            <HeroSelect
              size="sm"
              ariaLabel={t('切换模型', 'Switch Model')}
              value={activeModelValue}
              onChange={setModelOverride}
              className="w-28 sm:w-44"
              options={[
                ...CLOUDFLARE_FREE_MODELS.map((m) => ({ value: m.id, label: m.label })),
                ...(activeProvider?.model && !CLOUDFLARE_FREE_MODELS.some((m) => m.id === activeProvider.model)
                  ? [{ value: activeProvider.model, label: activeProvider.model }]
                  : []),
              ]}
            />
          ) : providers.length > 0 ? (
            <HeroSelect
              size="sm"
              ariaLabel={t('AI 模型', 'AI Provider')}
              value={providerId}
              onChange={(v) => {
                setProviderId(v)
                setModelOverride('')
              }}
              options={providers.map((p) => ({ value: p.id, label: p.model || p.name }))}
              className="w-28 sm:w-44"
            />
          ) : null}

          {!isMobile && (
            <Button
              size="sm"
              variant="outline"
              isIconOnly
              className="h-7 w-7 min-w-7"
              onPress={() => setMaximized((v) => !v)}
              aria-label={maximized ? t('还原窗口', 'Restore window') : t('放大窗口', 'Maximize window')}
            >
              {maximized ? <Minimize2 className="w-3.5 h-3.5" /> : <Maximize2 className="w-3.5 h-3.5" />}
            </Button>
          )}
          <Button
            size="sm"
            variant="outline"
            isIconOnly
            className={isMobile ? 'h-10 w-10 min-w-10 rounded-xl' : 'h-7 w-7 min-w-7'}
            onPress={onClose}
            aria-label={t('关闭 AI 窗口', 'Close AI window')}
          >
            <X className="w-3.5 h-3.5" />
          </Button>
        </div>
      </div>

      {/* Collapsible History Panel */}
      {historyOpen && (
        <div className="absolute left-2 top-12 z-20 w-[min(360px,calc(100%-16px))] max-h-[60%] overflow-y-auto rounded-xl border border-[var(--border-strong)] bg-[var(--bg-elevated)] shadow-2xl p-2 space-y-1">
          <div className="flex items-center justify-between px-2 py-1 border-b border-[var(--border)] mb-1">
            <span className="text-[11px] font-semibold text-[var(--text-muted)]">
              {t('历史会话 ({n})', 'History ({n})', { n: sessions.length })}
            </span>
            {sessions.length > 0 && (
              <button
                type="button"
                onClick={() => {
                  stopAI()
                  setSessions([])
                  saveAiSessions([])
                  const fresh = createAiSession(getActiveNodeId() || 'local')
                  activeSessionIdRef.current = fresh.id
                  setActiveSessionId(fresh.id)
                  setAiMsgs([])
                  setHistoryOpen(false)
                }}
                className="text-[11px] text-red-500 hover:underline cursor-pointer"
              >
                {t('清空全部', 'Clear all')}
              </button>
            )}
          </div>
          {sessions.length === 0 ? (
            <div className="text-[12px] text-[var(--text-subtle)] text-center py-6">
              {t('暂无历史对话', 'No saved conversations')}
            </div>
          ) : (
            sessions.map((s) => (
              <div
                key={s.id}
                className={`flex items-center gap-1.5 px-2 py-1.5 rounded-lg text-[12px] ${
                  s.id === activeSessionId
                    ? 'bg-[var(--surface-2)] font-medium'
                    : 'hover:bg-[var(--surface-hover)]'
                }`}
              >
                <button
                  type="button"
                  onClick={() => switchSession(s.id)}
                  className="flex-1 min-w-0 text-left truncate cursor-pointer"
                >
                  {s.title || t('未命名对话', 'Untitled')}
                </button>
                <span className="mono text-[10px] text-[var(--text-subtle)] shrink-0">{s.messages.length}</span>
                <button
                  type="button"
                  onClick={() => deleteSessionById(s.id)}
                  aria-label={t('删除会话', 'Delete session')}
                  className="p-1 rounded text-[var(--text-subtle)] hover:text-red-500 cursor-pointer"
                >
                  <Trash2 className="w-3 h-3" />
                </button>
              </div>
            ))
          )}
        </div>
      )}

      {/* Main Message Stream */}
      <div
        ref={aiScrollRef}
        onScroll={(e) => {
          const el = e.currentTarget
          const nearBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 80
          stickToBottomRef.current = nearBottom
          setShowScrollDown(!nearBottom)
        }}
        onClick={() => {
          if (historyOpen) setHistoryOpen(false)
        }}
        className="relative flex-1 min-h-0 overflow-y-auto p-4 space-y-3"
      >
        {aiMsgs.length === 0 && (
          <div className="space-y-3 pt-2">
            <div className="panel-surface rounded-xl border border-[var(--border)] p-3.5 text-[12.5px] text-[var(--text-muted)] space-y-2 leading-relaxed">
              <div>
                {t(
                  '已连接节点 ({node}) · 页面「{nav}」。{modeHint}',
                  'Node ({node}) · "{nav}". {modeHint}',
                  {
                    node: activeNode,
                    nav: navLabel,
                    modeHint: autoReadOnly
                      ? t('已开启自动只读排查：AI 给出的只读检查命令会自动运行并回传结果分析，你无需手动复制粘贴。', 'Auto read-only mode is ON: read-only diagnostic commands run automatically and feed output back to AI.')
                      : t('已关闭自动执行：点击命令块「执行」后结果会自动回传 AI 继续分析。', 'Auto mode is OFF: clicking Run sends output back to AI automatically.'),
                  },
                )}
              </div>
              {providersLoaded && providers.length === 0 && !isViewer && (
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
            </div>
            <div className="grid grid-cols-1 gap-2">
              {aiQuickChips.map((chip) => (
                <button
                  key={chip}
                  type="button"
                  onClick={() => void sendAI(chip)}
                  className="text-left px-3.5 py-2.5 rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)] hover:border-[var(--border-strong)] hover:bg-[var(--surface-2)] text-[12.5px] transition-colors cursor-pointer"
                >
                  {chip}
                </button>
              ))}
            </div>
          </div>
        )}

        {aiMsgs.map((m, idx) => {
          if (m.exec) {
            return <ExecRecordCard key={idx} exec={m.exec} />
          }
          return (
            <div
              key={idx}
              className={`p-3.5 rounded-xl text-[13px] break-words ${
                m.role === 'user'
                  ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] ml-10 whitespace-pre-wrap'
                  : 'panel-surface mr-2'
              }`}
            >
              {m.role === 'user' ? (
                m.content
              ) : !m.content && aiStreaming && idx === aiMsgs.length - 1 ? (
                <span className="inline-flex items-center gap-2 text-[var(--text-muted)] text-[12px]">
                  <Spinner size="sm" color="current" />
                  {t('思考中...', 'Thinking...')}
                </span>
              ) : (
                <AiMarkdown
                  content={m.content}
                  activeNode={activeNode}
                  isViewer={isViewer}
                  runningCmd={runningCmd}
                  onRunCommand={(cmd) => void prepareRun(cmd)}
                />
              )}
            </div>
          )
        })}

        {autoRunning && (
          <div className="rounded-xl border border-emerald-500/35 bg-emerald-500/10 px-3 py-2 text-[12px] flex items-center gap-2">
            <Spinner size="sm" color="current" />
            <span className="truncate">
              {t('自动执行只读检查 ({step}/{max})：', 'Auto-running read-only ({step}/{max}): ', {
                step: autoRunning.step,
                max: MAX_AUTO_STEPS,
              })}
              <code className="mono text-[11px]">{autoRunning.cmd.split('\n').find((s) => s.trim() && !s.trim().startsWith('#')) || autoRunning.cmd}</code>
            </span>
          </div>
        )}

        {pendingApproval && !busy && (
          <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 p-3 space-y-2 text-[12px]">
            <div className="font-medium text-amber-700 dark:text-amber-300">
              {t('AI 建议执行修改命令（需你批准）：', 'AI proposes a modifying command (approval required):')}
            </div>
            <pre className="mono text-[11px] p-2 rounded-lg border border-[var(--border)] bg-[var(--bg-elevated)] whitespace-pre overflow-x-auto max-h-28">
              {pendingApproval.cmd}
            </pre>
            <div className="flex flex-wrap gap-1.5 justify-end">
              <Button size="sm" variant="outline" onPress={() => setPendingApproval(null)}>
                {t('忽略', 'Dismiss')}
              </Button>
              <Button
                size="sm"
                variant="outline"
                onPress={() => {
                  const p = pendingApproval
                  cancelledRef.current = false
                  void runAndContinue(p.cmd, p.nodeId, p.risk, { auto: false, autoContinue: false })
                }}
              >
                {t('仅执行', 'Run Only')}
              </Button>
              <Button
                size="sm"
                variant="primary"
                onPress={() => {
                  const p = pendingApproval
                  cancelledRef.current = false
                  void runAndContinue(p.cmd, p.nodeId, p.risk, { auto: false, autoContinue: true, nextStep: 1 })
                }}
              >
                {t('批准执行并继续分析', 'Approve & Continue')}
              </Button>
            </div>
          </div>
        )}
      </div>

      {showScrollDown && (
        <button
          type="button"
          onClick={scrollToBottom}
          aria-label={t('回到底部', 'Scroll to bottom')}
          className="absolute right-5 bottom-16 z-10 w-8 h-8 rounded-full border border-[var(--border-strong)] bg-[var(--bg-elevated)] shadow-md flex items-center justify-center cursor-pointer hover:bg-[var(--surface-2)]"
        >
          <ArrowDown className="w-4 h-4" />
        </button>
      )}

      {/* Multiline Auto-Growing Input */}
      <form
        className="p-3 border-t border-[var(--border)] flex items-end gap-2 shrink-0 bg-[var(--bg-elevated)]"
        onSubmit={(e) => {
          e.preventDefault()
          void sendAI()
        }}
      >
        <textarea
          ref={inputRef}
          rows={1}
          className="flex-1 min-h-[36px] max-h-[120px] resize-none rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/60 px-3 py-2 text-[13px] leading-5 outline-none focus:border-[var(--text)] transition-colors"
          placeholder={t('描述问题（Enter 发送，Shift+Enter 换行）...', 'Ask anything (Enter to send, Shift+Enter for newline)...')}
          value={aiInput}
          onChange={(e) => setAiInput(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
              e.preventDefault()
              void sendAI()
            }
          }}
        />
        {busy ? (
          <Button
            type="button"
            size="sm"
            variant="danger"
            isIconOnly
            className="h-9 w-9 shrink-0"
            onPress={stopAI}
            aria-label={t('停止', 'Stop')}
          >
            <Square className="w-3.5 h-3.5" />
          </Button>
        ) : (
          <Button
            type="submit"
            size="sm"
            variant="primary"
            isIconOnly
            className="h-9 w-9 shrink-0"
            isDisabled={!aiInput.trim()}
            aria-label={t('发送', 'Send')}
          >
            <Send className="w-3.5 h-3.5" />
          </Button>
        )}
      </form>

      {!isMobile && !maximized && (
        <>
          <div onMouseDown={startResize('w')} className="absolute left-0 top-11 bottom-3 w-1.5 cursor-ew-resize" />
          <div onMouseDown={startResize('e')} className="absolute right-0 top-11 bottom-3 w-1.5 cursor-ew-resize" />
          <div onMouseDown={startResize('s')} className="absolute bottom-0 left-3 right-3 h-1.5 cursor-ns-resize" />
          <div onMouseDown={startResize('sw')} className="absolute bottom-0 left-0 w-3.5 h-3.5 cursor-nesw-resize" />
          <div onMouseDown={startResize('se')} className="absolute bottom-0 right-0 w-3.5 h-3.5 cursor-nwse-resize" />
        </>
      )}
    </section>
  )

  return (
    <>
      {isMobile ? (
        <div
          className="fixed inset-0 z-50 bg-[var(--bg-elevated)] flex flex-col"
        >
          {windowCard}
        </div>
      ) : (
        windowCard
      )}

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
            <div className="flex flex-wrap justify-end gap-2">
              <Button size="sm" variant="outline" onPress={() => setPendingCmd(null)}>{t('取消', 'Cancel')}</Button>
              {!isDangerousBlocked && (
                <Button
                  size="sm"
                  variant="outline"
                  isDisabled={executing || (needsNodeConfirm && !confirmNodeInput.trim())}
                  onPress={() => void executePendingModal(false)}
                >
                  {t('仅执行', 'Run Only')}
                </Button>
              )}
              <Button
                size="sm"
                variant={pendingCmd.risk.level === 'dangerous' ? 'danger' : 'primary'}
                isDisabled={executing || isDangerousBlocked || (needsNodeConfirm && !confirmNodeInput.trim())}
                onPress={() => void executePendingModal(true)}
              >
                {executing ? t('执行中...', 'Running...') : t('确认执行并继续分析', 'Run & Continue')}
              </Button>
            </div>
          </div>
        </Modal>
      )}
    </>
  )
}
