export interface AiMessage {
  role: 'user' | 'assistant'
  content: string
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
  const firstUser = messages.find((m) => m.role === 'user' && m.content.trim())
  if (!firstUser) return fallback
  const clean = firstUser.content.replace(/\s+/g, ' ').trim()
  return clean.length > 28 ? `${clean.slice(0, 28)}…` : clean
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
          .slice(-MAX_MESSAGES_PER_SESSION),
      }))
  } catch {
    return []
  }
}

export function saveAiSessions(sessions: AiSession[]) {
  try {
    const trimmed = sessions.slice(0, MAX_AI_SESSIONS).map((s) => ({
      ...s,
      messages: s.messages.slice(-MAX_MESSAGES_PER_SESSION),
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
