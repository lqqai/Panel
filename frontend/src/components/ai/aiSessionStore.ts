export interface AiExecRecord {
  cmd: string
  nodeId: string
  riskLevel: 'read_only' | 'modifying' | 'dangerous'
  exitCode: number
  output: string
  durationMs: number
  auto?: boolean
}

export interface AiMessage {
  role: 'user' | 'assistant'
  content: string
  exec?: AiExecRecord
}

export interface AiSession {
  id: string
  title: string
  nodeId: string
  updatedAt: number
  messages: AiMessage[]
}

export const AI_SESSIONS_STORAGE_KEY = 'panel_ai_sessions_v1'
export const MAX_AI_SESSIONS = 20
export const MAX_MESSAGES_PER_SESSION = 40
const MAX_STORED_EXEC_OUTPUT = 8192

export function createAiSession(nodeId = 'local'): AiSession {
  return {
    id: `ai_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 7)}`,
    title: '',
    nodeId: nodeId || 'local',
    updatedAt: Date.now(),
    messages: [],
  }
}

export function deriveSessionTitle(messages: AiMessage[], fallback = '新对话'): string {
  const firstUser = messages.find((m) => m.role === 'user' && !m.exec && m.content.trim())
  if (!firstUser) return fallback
  const clean = firstUser.content.replace(/\s+/g, ' ').trim()
  return clean.length > 28 ? `${clean.slice(0, 28)}…` : clean
}

function sanitizeExecRecord(raw: unknown): AiExecRecord | undefined {
  if (!raw || typeof raw !== 'object') return undefined
  const r = raw as Partial<AiExecRecord>
  if (typeof r.cmd !== 'string' || typeof r.nodeId !== 'string' || typeof r.exitCode !== 'number') {
    return undefined
  }
  const level =
    r.riskLevel === 'modifying' || r.riskLevel === 'dangerous' ? r.riskLevel : 'read_only'
  const output = typeof r.output === 'string' ? r.output.slice(-MAX_STORED_EXEC_OUTPUT) : ''
  return {
    cmd: r.cmd,
    nodeId: r.nodeId,
    riskLevel: level,
    exitCode: r.exitCode,
    output,
    durationMs: typeof r.durationMs === 'number' ? r.durationMs : 0,
    auto: Boolean(r.auto),
  }
}

export function loadAiSessions(): AiSession[] {
  try {
    const raw = localStorage.getItem(AI_SESSIONS_STORAGE_KEY)
    if (!raw) return []
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    return parsed
      .filter(
        (s): s is AiSession =>
          Boolean(s) &&
          typeof s.id === 'string' &&
          Array.isArray(s.messages),
      )
      .slice(0, MAX_AI_SESSIONS)
      .map((s) => ({
        id: s.id,
        title: typeof s.title === 'string' ? s.title : '',
        nodeId: typeof s.nodeId === 'string' ? s.nodeId : 'local',
        updatedAt: typeof s.updatedAt === 'number' ? s.updatedAt : Date.now(),
        messages: s.messages
          .filter(
            (m): m is AiMessage =>
              Boolean(m) && (m.role === 'user' || m.role === 'assistant') && typeof m.content === 'string',
          )
          .slice(-MAX_MESSAGES_PER_SESSION)
          .map((m) => {
            const exec = sanitizeExecRecord(m.exec)
            return exec ? { role: m.role, content: m.content, exec } : { role: m.role, content: m.content }
          }),
      }))
  } catch {
    return []
  }
}

export function saveAiSessions(sessions: AiSession[]) {
  try {
    const trimmed = sessions.slice(0, MAX_AI_SESSIONS).map((s) => ({
      ...s,
      messages: s.messages.slice(-MAX_MESSAGES_PER_SESSION).map((m) =>
        m.exec
          ? {
              ...m,
              exec: {
                ...m.exec,
                output: (m.exec.output || '').slice(-MAX_STORED_EXEC_OUTPUT),
              },
            }
          : m,
      ),
    }))
    localStorage.setItem(AI_SESSIONS_STORAGE_KEY, JSON.stringify(trimmed))
  } catch {
    // ignore storage quota errors
  }
}

export function upsertAiSession(sessions: AiSession[], next: AiSession): AiSession[] {
  const filtered = sessions.filter((s) => s.id !== next.id)
  return [
    {
      ...next,
      messages: next.messages.slice(-MAX_MESSAGES_PER_SESSION),
    },
    ...filtered,
  ].slice(0, MAX_AI_SESSIONS)
}
