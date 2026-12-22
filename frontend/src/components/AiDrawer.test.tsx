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
    fetchMock.mockResolvedValue(
      new Response(JSON.stringify({ code: 0, data: [], message: 'ok' }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }),
    )
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    fetchMock.mockReset()
  })

  it('renders persisted session markdown cleanly and hides run button for viewer', async () => {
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
              '系统健康：**CPU** 空闲。',
              '',
              '| 指标 | 值 |',
              '| --- | --- |',
              '| 负载 | 0.12 |',
              '',
              '```yaml',
              'services:',
              '  web: { image: nginx }',
              '```',
              '',
              '```bash',
              'uptime',
              '```',
            ].join('\n'),
          },
        ],
      },
    ])

    const adminView = await renderWithI18n(
      <AiDrawer open onClose={() => {}} navKey="dashboard" navLabel="首页" isViewer={false} />,
    )
    expect(adminView.container.textContent).not.toContain('**CPU**')
    expect(adminView.container.querySelector('strong')?.textContent).toBe('CPU')
    expect(adminView.container.querySelector('table')?.textContent).toContain('0.12')
    expect(adminView.container.textContent).toContain('yaml')
    expect(findButtonByText(adminView.container, '执行')).toBeTruthy()
    expect(localStorage.getItem(AI_SESSIONS_STORAGE_KEY)).toContain('sess_1')
    await adminView.unmount()

    const viewerView = await renderWithI18n(
      <AiDrawer open onClose={() => {}} navKey="dashboard" navLabel="首页" isViewer={true} />,
    )
    await act(async () => {})
    expect(findButtonByText(viewerView.container, '执行')).toBeUndefined()
    await viewerView.unmount()
  })
})
