// @vitest-environment jsdom
import { act } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { TunnelConfigModal } from './TunnelConfigModal'
import { findButtonByText, renderWithI18n } from '../../test/renderHelper'

describe('TunnelConfigModal component', () => {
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

  it('fetches QR matrix and posts UDP firewall rule for Hysteria 2', async () => {
    fetchMock.mockImplementation(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url.includes('/api/v1/tools/qrcode')) {
        return new Response(
          JSON.stringify({
            code: 0,
            data: { matrix: [[true, false], [false, true]] },
            message: 'ok',
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        )
      }
      if (url.includes('/api/v1/firewall/rules')) {
        return new Response(JSON.stringify({ code: 0, data: null, message: 'ok' }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        })
      }
      return new Response(JSON.stringify({ code: 0, data: null, message: 'ok' }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      })
    })

    const toast = vi.fn()
    const rendered = await renderWithI18n(
      <TunnelConfigModal
        tunnel={{
          id: 'hysteria2',
          name: 'Hysteria 2',
          installed: true,
          config_path: '/opt/panel/data/tunnels/hysteria2/config.yaml',
          service_name: 'panel-tunnel-hysteria2',
        }}
        hostAddr="1.2.3.4"
        tunCfg={'listen: :8443\nauth:\n  type: password\n  password: "secret"\n'}
        tunExtraArgs=""
        setTunCfg={() => {}}
        setTunExtraArgs={() => {}}
        onClose={() => {}}
        onRequestUninstall={() => {}}
        onSaved={() => {}}
        toast={toast}
      />,
    )

    const qrBtn = findButtonByText(document.body, '扫码导入')
    expect(qrBtn).toBeTruthy()
    await act(async () => {
      qrBtn?.click()
    })
    expect(document.body.querySelector('svg[role="img"]')).toBeTruthy()

    const fwBtn = findButtonByText(document.body, '放行 8443/udp')
    expect(fwBtn).toBeTruthy()
    await act(async () => {
      fwBtn?.click()
    })
    const fwCall = fetchMock.mock.calls.find((c) => String(c[0]).includes('/api/v1/firewall/rules'))
    expect(fwCall).toBeTruthy()
    const sentBody = JSON.parse(String((fwCall?.[1] as RequestInit)?.body || '{}'))
    expect(sentBody).toMatchObject({ action: 'allow', proto: 'udp', port: '8443', note: 'Hysteria 2' })

    await rendered.unmount()
  })
})
