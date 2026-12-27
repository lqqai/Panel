// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { UiModeProvider, UI_MODE_STORAGE_KEY } from '../lib/uiMode'
import { OpsHubView } from './OpsHubView'
import { renderWithI18n } from '../test/renderHelper'

describe('OpsHubView phase 2 consolidation', () => {
  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('panel-lang', 'zh')
    localStorage.setItem(UI_MODE_STORAGE_KEY, 'geek')
    window.history.replaceState(null, '', '#/monitors?tab=uptime')
    vi.stubGlobal(
      'fetch',
      vi.fn(async () =>
        new Response(JSON.stringify({ code: 0, data: [], message: 'ok' }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        }),
      ),
    )
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('renders exactly 5 consolidated primary tabs without domain expiry in Ops', async () => {
    const rendered = await renderWithI18n(
      <UiModeProvider>
        <OpsHubView toast={vi.fn()} role="admin" />
      </UiModeProvider>,
    )

    const tabs = Array.from(rendered.container.querySelectorAll('[role="tab"]')).map((el) => el.textContent?.trim())
    expect(tabs).toEqual(['监控与告警', '备份与容灾', '任务与自动化', '安全防护', '日志与审计'])
    expect(tabs).not.toContain('域名到期')
    await rendered.unmount()
  })
})
