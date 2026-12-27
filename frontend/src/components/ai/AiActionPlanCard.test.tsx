// @vitest-environment jsdom
import { act } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { AiActionPlanCard } from './AiActionPlanCard'
import { renderWithI18n } from '../../test/renderHelper'

describe('AiActionPlanCard', () => {
  it('allows editing and approving a modifying command', async () => {
    const onApprove = vi.fn()
    const onDismiss = vi.fn()
    const rendered = await renderWithI18n(
      <AiActionPlanCard
        command="systemctl restart nginx"
        nodeId="local"
        risk={{ level: 'modifying', reasons: ['restarts service'], blocked_by_default: false, allow_dangerous: false }}
        onApprove={onApprove}
        onDismiss={onDismiss}
      />,
    )
    expect(rendered.container.querySelector('[data-ai-action-plan="true"]')).toBeTruthy()
    expect(rendered.container.textContent).toContain('restarts service')
    const btn = Array.from(rendered.container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('批准执行'),
    ) as HTMLButtonElement
    expect(btn.disabled).toBe(false)
    await act(async () => {
      btn.click()
    })
    expect(onApprove).toHaveBeenCalledWith('systemctl restart nginx', undefined)
    await rendered.unmount()
  })

  it('blocks dangerous commands when allow_dangerous is false', async () => {
    const rendered = await renderWithI18n(
      <AiActionPlanCard
        command="rm -rf /tmp/test"
        nodeId="node-1"
        risk={{ level: 'dangerous', reasons: ['destructive'], blocked_by_default: true, allow_dangerous: false }}
        onApprove={() => {}}
        onDismiss={() => {}}
      />,
    )
    const btn = Array.from(rendered.container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('批准执行'),
    ) as HTMLButtonElement
    expect(btn.disabled).toBe(true)
    await rendered.unmount()
  })
})
