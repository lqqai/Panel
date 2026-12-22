import { useEffect, useRef, useState } from 'react'
import { Button, Card, Chip, Input } from '@heroui/react'
import { GripHorizontal, Maximize2, Minimize2, Plus, Send, Sparkles, Square, Trash2, X } from 'lucide-react'
import { api, getActiveNodeId, streamAIChat } from '../lib/api'
import { CLOUDFLARE_FREE_MODELS, isCloudflareAIBaseURL } from '../lib/aiPresets'
import { useI18n } from '../lib/i18n'
import { navigateTo } from '../lib/nav'
import { AiMarkdown } from './ai/AiMarkdown'
import {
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

interface ExecResult {
  cmd: string
  nodeId: string
  exitCode: number
  output: string
  durationMs: number
}

// Message parsing is handled by ./ai/AiMarkdown

interface WinRect {
  x: number
  y: number
  w: number
  h: number
}

const AI_WIN_STORAGE_KEY = 'panel_ai_win_rect'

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
  const [sessions, setSessions] = useState<AiSession[]>(() => loadAiSessions())
  const [activeSessionId, setActiveSessionId] = useState<string>(() => {
    const existing = loadAiSessions()
    return existing[0]?.id || createAiSession(getActiveNodeId() || 'local').id
  })
  const [aiMsgs, setAiMsgs] = useState<AiMessage[]>(() => loadAiSessions()[0]?.messages || [])
  const [aiStreaming, setAiStreaming] = useState(false)
  const [providers, setProviders] = useState<AiProviderOpt[]>([])
  const [providerId, setProviderId] = useState('')
  const [modelOverride, setModelOverride] = useState('')
  const aiScrollRef = useRef<HTMLDivElement>(null)
  const abortRef = useRef<AbortController | null>(null)
  const lastMsgsRef = useRef(aiMsgs)
  lastMsgsRef.current = aiMsgs
  const activeSessionIdRef = useRef(activeSessionId)
  activeSessionIdRef.current = activeSessionId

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

  const startNewSession = () => {
    stopAI()
    const fresh = createAiSession(getActiveNodeId() || 'local')
    activeSessionIdRef.current = fresh.id
    setActiveSessionId(fresh.id)
    setAiMsgs([])
    setLastExec(null)
  }

  const switchSession = (id: string) => {
    if (id === activeSessionId) return
    stopAI()
    const found = sessions.find((s) => s.id === id)
    if (!found) return
    activeSessionIdRef.current = found.id
    setActiveSessionId(found.id)
    setAiMsgs(found.messages)
    setLastExec(null)
  }

  const deleteCurrentSession = () => {
    stopAI()
    const curId = activeSessionIdRef.current
    setSessions((prev) => {
      const next = prev.filter((s) => s.id !== curId)
      saveAiSessions(next)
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
      return next
    })
    setLastExec(null)
  }

  const [pendingCmd, setPendingCmd] = useState<{ cmd: string; nodeId: string; risk: RiskResp } | null>(null)
  const [confirmNodeInput, setConfirmNodeInput] = useState('')
  const [executing, setExecuting] = useState(false)
  const [lastExec, setLastExec] = useState<ExecResult | null>(null)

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
    const sid = activeSessionIdRef.current
    const nextMsgs: AiMessage[] = [
      ...lastMsgsRef.current,
      { role: 'user', content: prompt },
    ]
    setAiMsgs(nextMsgs)
    persistSessionMessages(sid, nextMsgs)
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
        persistSessionMessages(sid, lastMsgsRef.current)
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
          persistSessionMessages(sid, copy)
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
        isMobile ? 'relative flex-1' : 'fixed z-40'
      } rounded-2xl border border-[var(--border-strong)] bg-[var(--bg-elevated)] shadow-2xl flex flex-col overflow-hidden ${
        dragging ? 'select-none' : ''
      }`}
    >
      <div
        onMouseDown={startDrag}
        onDoubleClick={(e) => {
          if (isMobile) return
          const target = e.target as HTMLElement | null
          if (target?.closest('button, input, select, a, [role="button"], [role="listbox"]')) return
          setMaximized((v) => !v)
        }}
        className={`h-12 px-3.5 border-b border-[var(--border)] bg-[var(--surface-2)]/70 flex items-center justify-between gap-2 shrink-0 ${
          !isMobile && !maximized ? 'cursor-move' : ''
        }`}
      >
        <div className="flex items-center gap-2 font-semibold text-[13px] min-w-0">
          {!isMobile && !maximized && (
            <GripHorizontal className="w-3.5 h-3.5 text-[var(--text-subtle)] shrink-0" />
          )}
          <Sparkles className="w-4 h-4 shrink-0" />
          <span className="truncate">{t('AI 运维助手', 'AI Ops Assistant')}</span>
          <Chip size="sm" variant="soft" className="mono text-[10px] shrink-0 hidden sm:inline-flex">
            {activeNode}
          </Chip>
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
              className="w-44 sm:w-56"
            />
          )}
          {aiMsgs.length > 0 && !aiStreaming && (
            <Button
              size="sm"
              variant="outline"
              isIconOnly
              onPress={startNewSession}
              aria-label={t('新建对话', 'New conversation')}
            >
              <Plus className="w-3.5 h-3.5" />
            </Button>
          )}
          {(aiMsgs.length > 0 || sessions.some((s) => s.id === activeSessionId)) && !aiStreaming && (
            <Button
              size="sm"
              variant="outline"
              isIconOnly
              onPress={deleteCurrentSession}
              aria-label={t('删除当前对话', 'Delete conversation')}
            >
              <Trash2 className="w-3.5 h-3.5" />
            </Button>
          )}
          {!isMobile && (
            <Button
              size="sm"
              variant="outline"
              isIconOnly
              onPress={() => setMaximized((v) => !v)}
              aria-label={maximized ? t('还原窗口', 'Restore window') : t('放大窗口', 'Maximize window')}
            >
              {maximized ? <Minimize2 className="w-3.5 h-3.5" /> : <Maximize2 className="w-3.5 h-3.5" />}
            </Button>
          )}
          <Button size="sm" variant="outline" isIconOnly onPress={onClose} aria-label={t('关闭 AI 窗口', 'Close AI window')}>
            <X className="w-3.5 h-3.5" />
          </Button>
        </div>
      </div>
      {sessions.length > 0 && (
        <div className="px-3.5 py-1.5 border-b border-[var(--border)] bg-[var(--bg-elevated)] flex items-center gap-2 shrink-0">
          <span className="text-[11px] text-[var(--text-muted)] shrink-0">{t('历史会话', 'Sessions')}</span>
          <HeroSelect
            size="sm"
            ariaLabel={t('切换历史会话', 'Switch AI Session')}
            value={sessions.some((s) => s.id === activeSessionId) ? activeSessionId : '__new__'}
            onChange={(val) => {
              if (val === '__new__') startNewSession()
              else switchSession(val)
            }}
            className="flex-1 min-w-0"
            options={[
              ...(sessions.some((s) => s.id === activeSessionId)
                ? []
                : [{ value: '__new__', label: t('当前新对话', 'New conversation') }]),
              ...sessions.map((s) => ({
                value: s.id,
                label: `${s.title || t('未命名对话', 'Untitled')} (${s.messages.length})`,
              })),
            ]}
          />
          <Button size="sm" variant="outline" onPress={startNewSession}>
            <Plus className="w-3 h-3 mr-1" />
            {t('新会话', 'New')}
          </Button>
        </div>
      )}
      {isActiveCF && (
        <div className="px-3.5 py-2 border-b border-[var(--border)] bg-[var(--bg-elevated)] flex items-center gap-2 shrink-0">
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
      <div className="px-3.5 py-2 border-b border-[var(--border)] flex flex-wrap gap-1.5 bg-[var(--surface-2)]/50 shrink-0">
        {aiQuickChips.map((chip) => (
          <button key={chip} className="panel-badge cursor-pointer hover:border-[var(--text)]" onClick={() => sendAI(chip)}>
            {chip.slice(0, lang === 'en' ? 30 : 18)}...
          </button>
        ))}
      </div>
      <div ref={aiScrollRef} className="flex-1 min-h-0 overflow-y-auto p-4 space-y-3">
        {aiMsgs.length === 0 && (
          <Card className="bg-[var(--surface-2)] border border-[var(--border)] rounded-xl p-3.5 text-[12px] text-[var(--text-muted)] space-y-2.5">
            <div>
              {t(
                '已关联当前页面上下文 ({nav}) 与目标节点 ({node})。AI 给出的 bash 命令可经服务端风险分级与人工确认后直接执行。窗口支持拖拽标题栏移动与边角自由缩放。',
                'Context attached ({nav}) / node ({node}). Proposed bash commands can be executed after risk check and confirmation. Drag the title bar to move or drag edges to resize.',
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
            className={`p-3.5 rounded-xl text-[13px] break-words ${
              m.role === 'user'
                ? 'bg-[var(--accent-bg)] text-[var(--accent-fg)] ml-10 whitespace-pre-wrap'
                : 'panel-surface mr-4'
            }`}
          >
            {m.role === 'user' ? (
              m.content
            ) : !m.content && aiStreaming && idx === aiMsgs.length - 1 ? (
              '...'
            ) : (
              <AiMarkdown
                content={m.content}
                activeNode={activeNode}
                isViewer={isViewer}
                onRunCommand={prepareRun}
              />
            )}
          </div>
        ))}

        {lastExec && (
          <Card className="border border-[var(--border)] bg-[var(--surface-2)] rounded-xl p-3 space-y-2">
            <div className="flex items-center justify-between gap-2 text-[11px] mono">
              <Chip size="sm" color={lastExec.exitCode === 0 ? 'success' : 'danger'} variant="soft">
                exit {lastExec.exitCode} · {lastExec.durationMs}ms
              </Chip>
              <span className="text-[var(--text-muted)] truncate">{lastExec.nodeId}</span>
            </div>
            <pre className="mono text-[12px] max-h-64 overflow-auto whitespace-pre p-2.5 rounded-lg bg-[var(--bg-elevated)] border border-[var(--border)]">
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
        className="p-3.5 border-t border-[var(--border)] flex gap-2 shrink-0 bg-[var(--bg-elevated)]"
        onSubmit={(e) => {
          e.preventDefault()
          sendAI()
        }}
      >
        <Input
          className="flex-1 h-9 text-[13px]"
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
            className="h-9 w-9"
            onPress={stopAI}
            aria-label={t('停止生成', 'Stop Generating')}
          >
            <Square className="w-3.5 h-3.5" />
          </Button>
        ) : (
          <Button type="submit" size="sm" variant="primary" isIconOnly className="h-9 w-9" aria-label={t('发送', 'Send')}>
            <Send className="w-3.5 h-3.5" />
          </Button>
        )}
      </form>

      {!isMobile && !maximized && (
        <>
          <div onMouseDown={startResize('w')} className="absolute left-0 top-12 bottom-3 w-1.5 cursor-ew-resize" />
          <div onMouseDown={startResize('e')} className="absolute right-0 top-12 bottom-3 w-1.5 cursor-ew-resize" />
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
          className="fixed inset-0 z-40 bg-black/45 p-2 flex flex-col"
          onClick={(e) => {
            if (e.target === e.currentTarget) onClose()
          }}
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
    </>
  )
}
