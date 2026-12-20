import { test } from '@playwright/test'
import path from 'node:path'

// Optional screenshot capture script for README / release notes (skipped in normal CI).
// Usage:
//   CAPTURE_DEMO=1 DEMO_URL=http://94.16.105.240 pnpm exec playwright test e2e/capture-demo.spec.ts
test.skip(!process.env.CAPTURE_DEMO, 'Set CAPTURE_DEMO=1 to capture screenshots')

const DEMO_URL = process.env.DEMO_URL || 'http://94.16.105.240'
const DEMO_USER = process.env.DEMO_USER || 'demo'
const DEMO_PASS = process.env.DEMO_PASS || 'DemoPanel123!'
const ASSETS_DIR = path.resolve(process.cwd(), '../docs/assets')

test('capture key demo screens', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto(DEMO_URL, { waitUntil: 'networkidle' })

  const loginBtn = page.getByRole('button', { name: /一键登录演示|Enter Demo/i })
  if (await loginBtn.isVisible({ timeout: 4000 }).catch(() => false)) {
    await loginBtn.click()
  } else {
    await page.locator('input').first().fill(DEMO_USER)
    await page.locator('input[type="password"]').fill(DEMO_PASS)
    await page.locator('button[type="submit"]').click()
  }
  await page.waitForTimeout(2500)

  // Dashboard (softened charcoal dark theme)
  await page.evaluate(() => {
    document.documentElement.setAttribute('data-skin', 'black')
    document.documentElement.classList.add('dark')
  })
  await page.waitForTimeout(600)
  await page.screenshot({ path: path.join(ASSETS_DIR, 'preview-dark.png') })

  // Dashboard (light theme)
  const lightBtn = page.getByRole('button', { name: /纯白|Light/i }).first()
  if (await lightBtn.isVisible().catch(() => false)) {
    await lightBtn.click()
  } else {
    await page.evaluate(() => {
      document.documentElement.setAttribute('data-skin', 'white')
      document.documentElement.classList.remove('dark')
    })
  }
  await page.waitForTimeout(600)
  await page.screenshot({ path: path.join(ASSETS_DIR, 'preview-light.png') })

  // Switch back to soft dark theme for feature gallery
  const darkBtn = page.getByRole('button', { name: /纯黑|Dark/i }).first()
  if (await darkBtn.isVisible().catch(() => false)) {
    await darkBtn.click()
  } else {
    await page.evaluate(() => {
      document.documentElement.setAttribute('data-skin', 'black')
      document.documentElement.classList.add('dark')
    })
  }
  await page.waitForTimeout(500)

  // Fleet / Nodes view
  await page.goto(`${DEMO_URL}/#nodes`, { waitUntil: 'networkidle' })
  await page.waitForTimeout(1800)
  await page.screenshot({ path: path.join(ASSETS_DIR, 'preview-fleet.png') })

  // App Store (Containers -> apps tab)
  await page.goto(`${DEMO_URL}/#containers:apps`, { waitUntil: 'networkidle' })
  await page.waitForTimeout(1800)
  await page.screenshot({ path: path.join(ASSETS_DIR, 'preview-appstore.png') })

  // Tools & Diagnostics grid
  await page.goto(`${DEMO_URL}/#tools`, { waitUntil: 'networkidle' })
  await page.waitForTimeout(1800)
  await page.screenshot({ path: path.join(ASSETS_DIR, 'preview-tools.png') })
})
