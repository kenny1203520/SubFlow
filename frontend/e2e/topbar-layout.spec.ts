import { expect, test, type Page } from '@playwright/test'
import { account } from './fixtures/session'
import { setViewport } from './fixtures/viewport'

async function horizontalOverflow(page: Page) {
  return page.evaluate(() => {
    const viewport = document.documentElement.clientWidth
    const actions = document.querySelector('.topbar-actions')?.getBoundingClientRect()
    return { viewport, content: document.documentElement.scrollWidth, actionsRight: Math.round(actions?.right ?? 0) }
  })
}

test('the personal ledger topbar fits a 320px viewport while the workspace syncs', async ({ page, request }) => {
  await account(page, request)
  // Slow API responses so the topbar is measured while its sync indicator is active.
  await page.route('**/api/subflow/v1/**', async route => {
    await new Promise(resolve => setTimeout(resolve, 1500))
    await route.continue().catch(() => {})
  })

  // Resize after navigation: a mobile-emulated about:blank has no viewport meta,
  // so its media queries resolve against a 980px layout viewport.
  for (const start of [320, 1440]) {
    await page.goto('/personal')
    await setViewport(page, { width: start, height: 900 })
    await expect(page.locator('.topbar-actions')).toBeVisible({ timeout: 20_000 })
    if (start === 1440) {
      await page.reload()
      await expect(page.locator('.topbar-actions .sync')).toBeVisible({ timeout: 20_000 })
      await setViewport(page, { width: 320, height: 900 })
    }
    const sizes = await horizontalOverflow(page)
    expect(sizes.content, JSON.stringify(sizes)).toBeLessThanOrEqual(sizes.viewport + 1)
    expect(sizes.actionsRight, JSON.stringify(sizes)).toBeLessThanOrEqual(sizes.viewport)
  }

  await page.unroute('**/api/subflow/v1/**')
  await expect(page.locator('.topbar-actions .sync')).toHaveCount(0, { timeout: 20_000 })
  const settled = await horizontalOverflow(page)
  expect(settled.content, JSON.stringify(settled)).toBeLessThanOrEqual(settled.viewport + 1)
})
