// @vitest-environment jsdom
import { act } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { DisksView } from './DisksView'
import { renderWithI18n } from '../test/renderHelper'

describe('DisksView phase 2 simplification and dedup regression', () => {
  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('panel-lang', 'zh')
    window.history.replaceState(null, '', '#/hostsys?tab=disks&sub=overview')
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input)
        if (url.includes('/api/v1/disks/mounts')) {
          return new Response(
            JSON.stringify({
              code: 0,
              data: { mounts: [{ device: '/dev/sda1', mountpoint: '/', fstype: 'ext4', total: 100, used: 20, free: 80, used_percent: 20 }], swap_active: false, swap_label: '' },
              message: 'ok',
            }),
            { status: 200, headers: { 'Content-Type': 'application/json' } },
          )
        }
        if (url.includes('/api/v1/disks/smart')) {
          return new Response(JSON.stringify({ code: 0, data: { smartctl_installed: true, items: [] }, message: 'ok' }), {
            status: 200,
            headers: { 'Content-Type': 'application/json' },
          })
        }
        if (url.includes('/api/v1/disks/fstab')) {
          return new Response(JSON.stringify({ code: 0, data: { path: '/etc/fstab', entries: [], devices: [] }, message: 'ok' }), {
            status: 200,
            headers: { 'Content-Type': 'application/json' },
          })
        }
        return new Response(JSON.stringify({ code: 0, data: [], message: 'ok' }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        })
      }),
    )
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('renders 4 clean tabs and renders benchmark button exactly once in Health & Bench', async () => {
    const rendered = await renderWithI18n(<DisksView toast={vi.fn()} role="admin" embedded />)

    const tabs = Array.from(rendered.container.querySelectorAll('[role="tab"]')).map((el) => el.textContent?.trim())
    expect(tabs).toEqual(['分区与清理', '大文件分析', '健康与测速', '挂载与存储'])

    const healthTab = Array.from(rendered.container.querySelectorAll('[role="tab"]')).find(
      (el) => el.textContent?.trim() === '健康与测速',
    ) as HTMLElement | undefined
    expect(healthTab).toBeTruthy()
    await act(async () => {
      healthTab!.click()
    })

    const benchButtons = Array.from(rendered.container.querySelectorAll('button')).filter(
      (b) => b.textContent?.trim() === '开始测速',
    )
    expect(benchButtons.length).toBe(1)
    await rendered.unmount()
  })
})
