// @vitest-environment jsdom
import { act } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { SimpleWebsitesStudio } from './SimpleWebsitesStudio'
import { findButtonByText, renderWithI18n } from '../../test/renderHelper'

describe('SimpleWebsitesStudio component', () => {
  const fetchMock = vi.fn()

  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('panel_lang', 'zh')
    vi.stubGlobal('fetch', fetchMock)
    fetchMock.mockResolvedValue(
      new Response(
        JSON.stringify({
          code: 0,
          data: {
            items: [
              { id: 'c1', name: 'emby', image: 'emby/embyserver:latest', state: 'running', ports: '8096:8096/tcp' },
            ],
          },
          message: 'ok',
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      ),
    )
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    fetchMock.mockReset()
  })

  it('renders site gallery with HTTPS button and runs 3-step DNS wizard', async () => {
    const onOpenSSL = vi.fn()
    const rendered = await renderWithI18n(
      <SimpleWebsitesStudio
        engineInstalled={true}
        sites={[
          {
            id: 's1',
            name: 'blog',
            domains: ['blog.example.com'],
            site_type: 'reverse_proxy',
            root_dir: '',
            proxy_target: 'http://127.0.0.1:8090',
            https_enabled: false,
            enabled: true,
          },
        ]}
        publicIP="51.89.43.202"
        isViewer={false}
        onInstallEngine={() => {}}
        onToggleSite={() => {}}
        onOpenSSL={onOpenSSL}
        onOpenLogs={() => {}}
        onOpenEdit={() => {}}
        onDeleteSite={() => {}}
        onOpenCerts={() => {}}
        onReload={() => {}}
        onSwitchGeek={() => {}}
        toast={() => {}}
      />,
    )

    expect(rendered.container.textContent).toContain('blog.example.com')
    const sslBtn = findButtonByText(rendered.container, '一键开启免费 HTTPS')
    expect(sslBtn).toBeTruthy()
    await act(async () => {
      sslBtn?.click()
    })
    expect(onOpenSSL).toHaveBeenCalledTimes(1)

    const launchBtn = findButtonByText(rendered.container, '发布新网站')
    expect(launchBtn).toBeTruthy()
    await act(async () => {
      launchBtn?.click()
      await new Promise((r) => setTimeout(r, 20))
    })
    expect(document.body.textContent).toContain('emby')
    const nextBtn = findButtonByText(document.body, '下一步')
    await act(async () => {
      nextBtn?.click()
    })
    expect(document.body.textContent).toContain('51.89.43.202')
    expect(document.body.textContent).toContain('一键放行网站端口 80/443')
    await rendered.unmount()
  })
})
