import { describe, expect, it, vi } from 'vitest'
import { dispatchAiAnalyze } from '../components/AiAnalyzeButton'

describe('dispatchAiAnalyze', () => {
  it('emits panel:ai-analyze with truncated context block', () => {
    const handler = vi.fn()
    window.addEventListener('panel:ai-analyze', handler)
    dispatchAiAnalyze('containers', 'diagnose', 'err line\n'.repeat(1200))
    expect(handler).toHaveBeenCalledTimes(1)
    const ev = handler.mock.calls[0][0] as CustomEvent<{ scene: string; prompt: string }>
    expect(ev.detail.scene).toBe('containers')
    expect(ev.detail.prompt).toContain('diagnose')
    expect(ev.detail.prompt.length).toBeLessThan(6200)
    window.removeEventListener('panel:ai-analyze', handler)
  })
})
