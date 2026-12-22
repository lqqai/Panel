import { beforeEach, describe, expect, it } from 'vitest'
import {
  AI_SESSIONS_STORAGE_KEY,
  AiSession,
  MAX_AI_SESSIONS,
  createAiSession,
  deriveSessionTitle,
  loadAiSessions,
  saveAiSessions,
  upsertAiSession,
} from './aiSessionStore'

describe('aiSessionStore', () => {
  beforeEach(() => {
    localStorage.clear()
  })

  it('persists, reloads, and caps sessions cleanly', () => {
    let sessions: AiSession[] = []
    for (let i = 0; i < MAX_AI_SESSIONS + 5; i++) {
      const s = createAiSession('local')
      s.id = `s_${i}`
      s.title = `Session ${i}`
      s.messages = [{ role: 'user', content: `hello ${i}` }]
      sessions = upsertAiSession(sessions, s)
    }
    expect(sessions.length).toBe(MAX_AI_SESSIONS)
    saveAiSessions(sessions)
    const loaded = loadAiSessions()
    expect(loaded.length).toBe(MAX_AI_SESSIONS)
    expect(loaded[0].id).toBe(`s_${MAX_AI_SESSIONS + 4}`)
  })

  it('handles corrupted localStorage gracefully', () => {
    localStorage.setItem(AI_SESSIONS_STORAGE_KEY, '{not-json')
    expect(loadAiSessions()).toEqual([])
  })

  it('derives concise titles from the first user prompt', () => {
    expect(deriveSessionTitle([], '新对话')).toBe('新对话')
    expect(
      deriveSessionTitle([{ role: 'user', content: '排查 502 错误原因并检查 Nginx 上游服务日志和超时配置参数' }]),
    ).toContain('排查 502')
  })
})
