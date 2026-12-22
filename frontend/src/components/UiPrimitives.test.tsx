// @vitest-environment jsdom
import { act } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { HeroTabs } from './UiPrimitives'
import { renderWithI18n } from '../test/renderHelper'

describe('HeroTabs', () => {
  it('renders all tabs inline as a flat zero-gradient segmented control and fires onChange', async () => {
    const onChange = vi.fn()
    const rendered = await renderWithI18n(
      <HeroTabs
        value="simple"
        onChange={onChange}
        items={[
          { key: 'simple', label: '小白' },
          { key: 'geek', label: '极客' },
        ]}
      />,
    )

    const tablist = rendered.container.querySelector('[role="tablist"]')
    expect(tablist).toBeTruthy()
    const tabs = Array.from(rendered.container.querySelectorAll('[role="tab"]')) as HTMLButtonElement[]
    expect(tabs).toHaveLength(2)
    expect(tabs[0].textContent).toBe('小白')
    expect(tabs[1].textContent).toBe('极客')
    expect(tabs[0].getAttribute('aria-selected')).toBe('true')
    expect(tabs[1].getAttribute('aria-selected')).toBe('false')
    expect(rendered.container.innerHTML).not.toContain('scroll-shadow')
    expect(rendered.container.innerHTML).not.toContain('gradient')

    await act(async () => {
      tabs[1].click()
    })
    expect(onChange).toHaveBeenCalledWith('geek')
    await rendered.unmount()
  })

  it('supports fullWidth and secondary variants', async () => {
    const rendered = await renderWithI18n(
      <HeroTabs
        value="b"
        onChange={() => {}}
        variant="secondary"
        fullWidth
        items={[
          { key: 'a', label: '节点' },
          { key: 'b', label: '告警' },
          { key: 'c', label: '终端' },
        ]}
      />,
    )

    const tablist = rendered.container.querySelector('[role="tablist"]')
    expect(tablist?.className).toContain('w-full')
    const tabs = Array.from(rendered.container.querySelectorAll('[role="tab"]')) as HTMLButtonElement[]
    expect(tabs[0].className).toContain('flex-1')
    expect(tabs[0].className).toContain('h-7')
    expect(tabs[1].getAttribute('aria-selected')).toBe('true')
    await rendered.unmount()
  })
})
