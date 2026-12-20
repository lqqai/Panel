import { test } from '@playwright/test'

// Optional screenshot capture script for README / release notes (skipped in normal CI).
test.skip(!process.env.CAPTURE_DEMO, 'Set CAPTURE_DEMO=1 to capture screenshots')

test('capture key screens', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto('/')
  await page.screenshot({ path: 'test-results/demo-login.png', fullPage: true })
})
