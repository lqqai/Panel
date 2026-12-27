// @vitest-environment jsdom
import { act } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { AppBootSplash, HeroTabs, LoadingCard, PageLoadingSkeleton, SubViewLoadingSkeleton } from './UiPrimitives'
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

describe('Global loading primitives', () => {
  it('renders AppBootSplash with logo, wordmark, and monochrome boot track', async () => {
    const rendered = await renderWithI18n(<AppBootSplash />)
    const status = rendered.container.querySelector('[role="status"]')
    expect(status?.getAttribute('aria-busy')).toBe('true')
    expect(rendered.container.querySelector('.panel-boot-bar')).toBeTruthy()
    expect(rendered.container.textContent).toContain('PANEL')
    expect(rendered.container.textContent).not.toContain('加载中...')
    expect(rendered.container.innerHTML).not.toContain('gradient')
    await rendered.unmount()
  })

  it('renders LoadingCard with exact number of structured table skeleton rows', async () => {
    const rendered = await renderWithI18n(<LoadingCard rows={4} />)
    const rows = rendered.container.querySelectorAll('[data-loading-row="true"]')
    expect(rows).toHaveLength(4)
    expect(rendered.container.innerHTML).not.toContain('gradient')
    await rendered.unmount()
  })

  it('renders SubViewLoadingSkeleton with top progress bar and skeleton rows', async () => {
    const rendered = await renderWithI18n(<SubViewLoadingSkeleton rows={5} />)
    const status = rendered.container.querySelector('[role="status"]')
    expect(status?.getAttribute('aria-busy')).toBe('true')
    expect(rendered.container.querySelector('.panel-top-progress')).toBeTruthy()
    expect(rendered.container.querySelectorAll('[data-loading-row="true"]')).toHaveLength(5)
    expect(rendered.container.textContent).not.toContain('加载中...')
    expect(rendered.container.innerHTML).not.toContain('gradient')
    await rendered.unmount()
  })

  it.each(['table', 'dashboard', 'terminal', 'split'] as const)(
    'renders PageLoadingSkeleton variant "%s" cleanly',
    async (variant) => {
      const rendered = await renderWithI18n(<PageLoadingSkeleton variant={variant} />)
      const status = rendered.container.querySelector('[role="status"]')
      expect(status?.getAttribute('aria-busy')).toBe('true')
      expect(rendered.container.querySelector('.panel-top-progress')).toBeTruthy()
      expect(rendered.container.textContent).not.toContain('加载中...')
      expect(rendered.container.innerHTML).not.toContain('gradient')
      if (variant === 'table' || variant === 'terminal') {
        expect(rendered.container.querySelectorAll('[data-loading-row="true"]').length).toBeGreaterThan(0)
      }
      if (variant === 'split') {
        expect(rendered.container.querySelectorAll('[data-loading-row="true"]')).toHaveLength(12)
      }
      await rendered.unmount()
    },
  )
})
