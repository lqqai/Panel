// @vitest-environment jsdom
import { act } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AiDrawer } from './AiDrawer'
import { AI_SESSIONS_STORAGE_KEY, saveAiSessions } from './ai/aiSessionStore'
import { findButtonByText, renderWithI18n } from '../test/renderHelper'

describe('AiDrawer component', () => {
  const fetchMock = vi.fn()

  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('panel_lang', 'zh')
    vi.stubGlobal('fetch', fetchMock)
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    fetchMock.mockReset()
  })

  it('renders nested markdown, inline collapsible exec card, hides chips, and gates viewer actions', async () => {
    fetchMock.mockResolvedValue(
      new Response(JSON.stringify({ code: 0, data: [], message: 'ok' }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }),
    )

    saveAiSessions([
      {
        id: 'sess_1',
        title: '巡检诊断',
        nodeId: 'local',
        updatedAt: Date.now(),
        messages: [
          { role: 'user', content: '检查负载与配置' },
          {
            role: 'assistant',
            content: [
              '发现高读取：**`read_bytes: 233480192` (约 222 MB)**。',
              '',
              '| 指标 | 值 |',
              '| --- | --- |',
              '| 负载 | 0.12 |',
              '',
              '```bash',
              'uptime',
              '```',
            ].join('\n'),
          },
          {
            role: 'user',
            content: 'raw hidden prompt',
            exec: {
              cmd: 'uptime',
              nodeId: 'local',
              riskLevel: 'read_only',
              exitCode: 0,
              output: 'up 2 days',
              durationMs: 42,
              auto: true,
            },
          },
        ],
      },
    ])

    const adminView = await renderWithI18n(
      <AiDrawer open onClose={() => {}} navKey="dashboard" navLabel="首页" isViewer={false} />,
    )
    expect(adminView.container.textContent).not.toContain('`read_bytes')
    expect(adminView.container.querySelector('strong code')?.textContent).toBe('read_bytes: 233480192')
    expect(adminView.container.querySelector('table')?.textContent).toContain('0.12')
    expect(adminView.container.textContent).not.toContain('raw hidden prompt')
    expect(adminView.container.textContent).toContain('exit 0 · 42ms')
    expect(adminView.container.textContent).toContain('自动只读')
    expect(adminView.container.textContent).not.toContain('帮我检查网站打不开的原因')
    expect(findButtonByText(adminView.container, '执行')).toBeTruthy()
    expect(localStorage.getItem(AI_SESSIONS_STORAGE_KEY)).toContain('sess_1')
    await adminView.unmount()

    const viewerView = await renderWithI18n(
      <AiDrawer open onClose={() => {}} navKey="dashboard" navLabel="首页" isViewer={true} />,
    )
    await act(async () => {})
    expect(viewerView.container.textContent).not.toContain('自动只读')
    expect(findButtonByText(viewerView.container, '在 local 执行')).toBeUndefined()
    await viewerView.unmount()
  })

  it('auto-runs read-only command directly and feeds output back to AI stream', async () => {
    fetchMock.mockImplementation(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url.includes('/api/v1/ai/providers')) {
        return new Response(JSON.stringify({ code: 0, data: [], message: 'ok' }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        })
      }
      if (url.includes('/api/v1/ai/command/classify')) {
        return new Response(
          JSON.stringify({ code: 0, data: { level: 'read_only', reasons: [], blocked_by_default: false, allow_dangerous: false }, message: 'ok' }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }
      if (url.includes('/api/v1/ai/command/execute')) {
        return new Response(
          JSON.stringify({ code: 0, data: { exit_code: 0, output: 'load average: 0.01', duration_ms: 15 }, message: 'ok' }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }
      if (url.includes('/api/v1/ai/chat/stream')) {
        const sse = 'data: {"choices":[{"delta":{"content":"负载很低，运行健康。"}}]}\n\ndata: [DONE]\n\n'
        return new Response(sse, {
          status: 200,
          headers: { 'Content-Type': 'text/event-stream' },
        })
      }
      return new Response(JSON.stringify({ code: 0, data: null, message: 'ok' }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      })
    })

    saveAiSessions([
      {
        id: 'sess_auto',
        title: '自动回传',
        nodeId: 'local',
        updatedAt: Date.now(),
        messages: [
          { role: 'user', content: '查负载' },
          { role: 'assistant', content: '```bash\nuptime\n```' },
        ],
      },
    ])

    const rendered = await renderWithI18n(
      <AiDrawer open onClose={() => {}} navKey="dashboard" navLabel="首页" isViewer={false} />,
    )
    const runBtn = findButtonByText(rendered.container, '在 local 执行')
    expect(runBtn).toBeTruthy()
    await act(async () => {
      runBtn?.click()
      await new Promise((r) => setTimeout(r, 40))
    })

    expect(fetchMock.mock.calls.some((c) => String(c[0]).includes('/api/v1/ai/command/execute'))).toBe(true)
    expect(fetchMock.mock.calls.some((c) => String(c[0]).includes('/api/v1/ai/chat/stream'))).toBe(true)
    expect(rendered.container.textContent).toContain('负载很低，运行健康。')
    await rendered.unmount()
  })

  it('does not flash Cloudflare AI setup CTA while providers are still loading', async () => {
    fetchMock.mockImplementation(() => new Promise<Response>(() => {}))
    const rendered = await renderWithI18n(
      <AiDrawer open onClose={() => {}} navKey="dashboard" navLabel="首页" isViewer={false} />,
    )
    expect(rendered.container.textContent).not.toContain('前往配置 Cloudflare 免费 AI')
    await rendered.unmount()
  })
})
