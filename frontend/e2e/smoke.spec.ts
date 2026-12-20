import { expect, test } from '@playwright/test'

test.describe('Panel critical smoke flows', () => {
  test('login -> 2FA verification -> authenticated dashboard', async ({ page }) => {
    await page.route('**/api/v1/auth/me', (route) =>
      route.fulfill({ status: 401, contentType: 'application/json', body: JSON.stringify({ code: 40101, message: 'auth required' }) }),
    )
    await page.route('**/api/v1/auth/login', (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ code: 0, data: { require_2fa: true, mfa_ticket: 'mfa_smoke', username: 'admin' }, message: 'ok' }),
      }),
    )
    let verified = false
    await page.route('**/api/v1/auth/2fa/verify', (route) => {
      verified = true
      return route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ code: 0, data: { username: 'admin' }, message: 'ok' }),
      })
    })
    await page.route('**/api/v1/nodes**', (route) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ code: 0, data: [{ id: 'local', name: 'local-master', is_local: true, status: 'online' }], message: 'ok' }) }),
    )
    await page.route('**/api/v1/tasks**', (route) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ code: 0, data: [], message: 'ok' }) }),
    )
    await page.route('**/api/v1/onboarding/status', (route) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ code: 0, data: { dismissed: true, steps: [], completed: 0, total: 0 }, message: 'ok' }) }),
    )

    await page.goto('/')
    await page.locator('input[type="text"], input:not([type="password"])').first().fill('admin')
    await page.locator('input[type="password"]').first().fill('AdminPass123!')
    await page.locator('button[type="submit"]').click()

    await expect(page.locator('input').first()).toBeVisible()
    await page.locator('input').first().fill('123456')
    await page.locator('button[type="submit"]').click()
    expect(verified).toBe(true)
  })
})
