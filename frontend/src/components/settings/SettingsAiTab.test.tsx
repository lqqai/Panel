// @vitest-environment jsdom
import { act } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { SettingsAiTab } from './SettingsAiTab'
import { findButtonByText, renderWithI18n } from '../../test/renderHelper'

describe('SettingsAiTab component', () => {
  const fetchMock = vi.fn()

  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('panel_lang', 'zh')
    vi.stubGlobal('fetch', fetchMock)
    fetchMock.mockImplementation(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url.includes('/api/v1/ai/inspect/latest')) {
        return new Response(JSON.stringify({ code: 0, data: { report: '', created_at: 0 }, message: 'ok' }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        })
      }
      return new Response(JSON.stringify({ code: 0, data: null, message: 'ok' }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      })
    })
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    fetchMock.mockReset()
  })

  const sampleProviders = [
    {
      id: 'ai_1',
      name: 'OpenAI Compatible',
      base_url: 'https://llm.lqq.ai/v1',
      api_key: 'sk-••••',
      model: 'qwen3.8-27b',
      is_default: false,
      enabled: true,
    },
    {
      id: 'ai_2',
      name: 'Default AI',
      base_url: 'https://api.deepseek.com/v1',
      api_key: 'sk-••••',
      model: 'deepseek-chat',
      is_default: true,
      enabled: true,
    },
  ]

  it('renders provider cards with default chip and actions, and posts is_default when clicking 设为默认', async () => {
    const onReload = vi.fn()
    const toast = vi.fn()
    const rendered = await renderWithI18n(
      <SettingsAiTab
        settings={{}}
        saveSettings={async () => {}}
        aiProviders={sampleProviders}
        onReload={onReload}
        confirm={() => {}}
        toast={toast}
      />,
    )

    expect(rendered.container.textContent).toContain('OpenAI Compatible')
    expect(rendered.container.textContent).toContain('qwen3.8-27b')
    expect(rendered.container.textContent).toContain('默认使用中')
    expect(rendered.container.textContent).toContain('测试连接')
    expect(rendered.container.textContent).toContain('编辑')

    const setDefaultBtn = findButtonByText(rendered.container, '设为默认')
    expect(setDefaultBtn).toBeTruthy()
    await act(async () => {
      setDefaultBtn!.click()
    })

    const saveCall = fetchMock.mock.calls.find(
      (c) => String(c[0]).includes('/api/v1/ai/providers') && !String(c[0]).includes('/models'),
    )
    expect(saveCall).toBeTruthy()
    const body = JSON.parse(String((saveCall![1] as RequestInit).body))
    expect(body.id).toBe('ai_1')
    expect(body.is_default).toBe(true)
    expect(body.api_key).toBe('')
    expect(body.base_url).toBe('https://llm.lqq.ai/v1')
    expect(body.model).toBe('qwen3.8-27b')
    expect(onReload).toHaveBeenCalledTimes(1)

    await rendered.unmount()
  })

  it('opens add modal with labeled Cloudflare fields, collapsed advanced URL, and switches to custom API fields', async () => {
    const rendered = await renderWithI18n(
      <SettingsAiTab
        settings={{}}
        saveSettings={async () => {}}
        aiProviders={sampleProviders}
        onReload={() => {}}
        confirm={() => {}}
        toast={() => {}}
      />,
    )

    const addBtn = findButtonByText(rendered.container, '添加模型源')
    expect(addBtn).toBeTruthy()
    await act(async () => {
      addBtn!.click()
    })

    const bodyText = document.body.textContent || ''
    expect(bodyText).toContain('Cloudflare Account ID')
    expect(bodyText).toContain('API Token')
    expect(bodyText).toContain('选择模型')
    expect(bodyText).toContain('高级选项（显示名称 / 自定义接口地址）')

    // Raw {account_id} URL should be inside a collapsed <details> element
    const advDetails = Array.from(document.body.querySelectorAll('details')).find((d) =>
      (d.textContent || '').includes('高级选项'),
    )
    expect(advDetails).toBeTruthy()
    expect(advDetails!.open).toBe(false)

    // Switch to custom preset
    const customBtn = findButtonByText(document.body, '自定义接口')
    expect(customBtn).toBeTruthy()
    await act(async () => {
      customBtn!.click()
    })

    const updatedText = document.body.textContent || ''
    expect(updatedText).toContain('显示名称')
    expect(updatedText).toContain('接口地址 (Base URL)')

    await rendered.unmount()
  })
})
