// @vitest-environment jsdom
import { act } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  ZstaticInlineQuickFill,
  formatZstaticEndpoint,
  formatZstaticLabel,
  resetZstaticCatalogCache,
} from './ZstaticNodePicker'
import { findButtonByText, renderWithI18n } from '../../test/renderHelper'

describe('ZstaticNodePicker helpers & inline quick fill', () => {
  const fetchMock = vi.fn()

  beforeEach(() => {
    resetZstaticCatalogCache()
    localStorage.clear()
    localStorage.setItem('panel_lang', 'zh')
    vi.stubGlobal('fetch', fetchMock)
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    fetchMock.mockReset()
  })

  it('formats province IPv4/IPv6/dualstack endpoints and keeps city IPv4 unchanged', () => {
    expect(formatZstaticEndpoint('js-ct-v4.ip.zstaticcdn.com:80', 'ipv4', false)).toBe('js-ct-v4.ip.zstaticcdn.com:80')
    expect(formatZstaticEndpoint('js-ct-v4.ip.zstaticcdn.com:80', 'ipv6', false)).toBe('js-ct-v6.ip.zstaticcdn.com:80')
    expect(formatZstaticEndpoint('js-ct-v4.ip.zstaticcdn.com:80', 'dual', false)).toBe('js-ct-dualstack.ip.zstaticcdn.com:80')
    expect(formatZstaticEndpoint('js-suzhou-cm-v4.ip.zstaticcdn.com:443', 'ipv6', true)).toBe('js-suzhou-cm-v4.ip.zstaticcdn.com:443')

    expect(formatZstaticLabel('江苏', undefined, 'telecom', 'ipv4', 'zh')).toBe('江苏电信')
    expect(formatZstaticLabel('江苏', undefined, 'telecom', 'ipv6', 'zh')).toBe('江苏电信 (IPv6)')
    expect(formatZstaticLabel('江苏', '苏州', 'mobile', 'ipv4', 'zh')).toBe('江苏苏州移动')
  })

  it('loads catalog, switches province/city, and emits picked TCP target', async () => {
    fetchMock.mockResolvedValue(
      new Response(
        JSON.stringify({
          code: 0,
          message: 'ok',
          data: {
            updated_at: '2026-11-29T11:22:24Z',
            source: 'bundled',
            province_nodes: [
              {
                province: '江苏',
                carriers: {
                  telecom: 'js-ct-v4.ip.zstaticcdn.com:80',
                  unicom: 'js-cu-v4.ip.zstaticcdn.com:80',
                  mobile: 'js-cm-v4.ip.zstaticcdn.com:80',
                },
              },
            ],
            city_nodes: [
              {
                province: '江苏',
                city: '苏州',
                carrier: 'mobile',
                endpoint: 'js-suzhou-cm-v4.ip.zstaticcdn.com:443',
              },
            ],
          },
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      ),
    )

    const onPick = vi.fn()
    const rendered = await renderWithI18n(<ZstaticInlineQuickFill onPick={onPick} />)
    await act(async () => {
      await new Promise((r) => setTimeout(r, 20))
    })

    const ctBtn = findButtonByText(rendered.container, 'js-ct-v4.ip.zstaticcdn.com:80')
    expect(ctBtn).toBeTruthy()
    await act(async () => {
      ctBtn!.click()
    })
    expect(onPick).toHaveBeenCalledWith({
      name: '江苏电信',
      target: 'js-ct-v4.ip.zstaticcdn.com:80',
      monitorType: 'tcp',
    })

    // Switch to 市级 and pick city mobile node
    const cityTab = Array.from(rendered.container.querySelectorAll('[role="tab"]')).find((el) =>
      (el.textContent || '').includes('市级'),
    ) as HTMLButtonElement | undefined
    expect(cityTab).toBeTruthy()
    await act(async () => {
      cityTab!.click()
    })
    const cityBtn = findButtonByText(rendered.container, 'js-suzhou-cm-v4.ip.zstaticcdn.com:443')
    expect(cityBtn).toBeTruthy()
    await act(async () => {
      cityBtn!.click()
    })
    expect(onPick).toHaveBeenCalledWith({
      name: '江苏苏州移动',
      target: 'js-suzhou-cm-v4.ip.zstaticcdn.com:443',
      monitorType: 'tcp',
    })

    await rendered.unmount()
  })
})
