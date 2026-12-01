import { expect, test } from '@playwright/test'
import { account } from './fixtures/session'

const providers = ['authentik', 'spotify', 'google', 'github', 'discord'].map(name => ({
  name,
  displayName: name === 'authentik' ? 'Company identity with a long provider name' : name,
  logo: '',
}))

test('profile settings cards keep usable columns from phone to desktop widths', async ({ page, request }, testInfo) => {
  test.skip(testInfo.project.name !== 'chromium', 'Responsive acceptance runs on Chromium.')
  await page.route('**/auth-methods**', route => route.fulfill({
    status: 200,
    contentType: 'application/json',
    body: JSON.stringify({
      mfa: { enabled: false, duration: 0 },
      otp: { enabled: true, duration: 300 },
      password: { enabled: true, identityFields: ['email'] },
      oauth2: { enabled: true, providers },
    }),
  }))
  await account(page, request)
  await page.goto('/profile')
  await expect(page.locator('.profile-providers')).toBeVisible()
  await expect(page.locator('.profile-account-actions')).toBeVisible()

  for (const width of [320, 375, 768, 820, 1024, 1180, 1440, 1920]) {
    await page.setViewportSize({ width, height: 900 })
    const layout = await page.locator('.profile-layout').evaluate(grid => {
      const parent = grid.getBoundingClientRect()
      const box = (selector: string) => {
        const rect = grid.querySelector(selector)!.getBoundingClientRect()
        return { left: Math.round(rect.left), top: Math.round(rect.top), width: rect.width }
      }
      return {
        gridWidth: parent.width,
        overflow: document.documentElement.scrollWidth > document.documentElement.clientWidth + 1,
        cards: [...grid.children].map(card => {
          const rect = card.getBoundingClientRect()
          return {
            name: card.className,
            width: rect.width,
            clipped: card.scrollWidth > card.clientWidth + 1,
            outside: rect.right > parent.right + 1 || rect.left < parent.left - 1,
          }
        }),
        providerNames: [...grid.querySelectorAll('.profile-providers .grow')].map(name => ({ width: name.getBoundingClientRect().width })),
        account: box('.profile-account'),
        appearance: box('.profile-appearance'),
        providers: box('.profile-providers'),
        actions: box('.profile-account-actions'),
      }
    })
    const context = JSON.stringify({ width, layout })
    expect(layout.overflow, context).toBe(false)
    expect(layout.cards.every(card => !card.clipped && !card.outside && card.width >= Math.min(280, layout.gridWidth - 1)), context).toBe(true)
    expect(layout.providerNames.every(name => name.width >= 150), context).toBe(true)
    if (layout.gridWidth < 960) {
      expect(new Set(layout.cards.map(card => Math.round(card.width))).size, context).toBe(1)
      expect(layout.account.left, context).toBe(layout.appearance.left)
    } else {
      expect(layout.appearance.left, context).toBeGreaterThan(layout.account.left + layout.account.width - 1)
      expect(layout.actions.top, context).toBe(layout.providers.top)
      expect(layout.actions.left, context).toBeGreaterThan(layout.providers.left)
    }
    if (width === 768 || width === 1440) await page.screenshot({ path: testInfo.outputPath(`profile-${width}.png`), fullPage: true })
  }
})
