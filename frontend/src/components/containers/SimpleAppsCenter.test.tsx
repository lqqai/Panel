// @vitest-environment jsdom
import { act } from 'react'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { SimpleAppsCenter } from './SimpleAppsCenter'
import { findButtonByText, renderWithI18n } from '../../test/renderHelper'

describe('SimpleAppsCenter component', () => {
  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('panel_lang', 'zh')
    sessionStorage.clear()
  })

  afterEach(() => {
    sessionStorage.clear()
  })

  it('renders app cards with brand icon, open URL, and bind domain handoff', async () => {
    const rendered = await renderWithI18n(
      <SimpleAppsCenter
        containers={[
          {
            id: 'cid_1',
            name: 'alist',
            image: 'xhofe/alist:latest',
            state: 'running',
            status: 'Up 2 days',
            ports: '5244:5244/tcp',
          },
        ]}
        updateMap={{}}
        publicIP="51.89.43.202"
        isViewer={false}
        checkingUpdates={false}
        upgradingId=""
        onCheckUpdates={() => {}}
        onOpenStore={() => {}}
        onUpgrade={() => {}}
        onStart={() => {}}
        onStop={() => {}}
        onRestart={() => {}}
        onLogs={() => {}}
        onDelete={() => {}}
        onSwitchGeek={() => {}}
      />,
    )

    expect(rendered.container.textContent).toContain('alist')
    expect(rendered.container.textContent).toContain('运行中')
    const link = rendered.container.querySelector('a[href="http://51.89.43.202:5244"]')
    expect(link).toBeTruthy()
    expect(rendered.container.querySelector('img[src="/app-icons/alist.svg"]')).toBeTruthy()

    const bindBtn = findButtonByText(rendered.container, '绑域名')
    expect(bindBtn).toBeTruthy()
    await act(async () => {
      bindBtn?.click()
    })
    expect(window.location.hash).toContain('#/websites')
    expect(sessionStorage.getItem('panel:open-site-wizard')).toContain('5244')
    await rendered.unmount()
  })
})
