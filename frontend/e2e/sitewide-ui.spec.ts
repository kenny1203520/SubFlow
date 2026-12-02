import { expect, test, type Page } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { mkdir } from 'node:fs/promises'
import { dirname } from 'node:path'
import { setViewport } from './fixtures/viewport'

async function signInAsTestOwner(page: Page) {
  await page.goto('/auth')
  await page.evaluate(() => localStorage.setItem('subflow-locale', 'en'))
  await page.reload()
  await page.getByLabel('Email').fill('owner@example.test')
  await page.locator('input[autocomplete="current-password"]').fill('test-password-1234')
  await page.locator('form').getByRole('button', { name: 'Log in' }).click()
  await expect(page).toHaveURL(/home/)
  await page.getByRole('button', { name: 'Not now' }).click({ timeout: 1500 }).catch(() => {})
}

async function expectNoHorizontalOverflow(page: Page) {
  const sizes = await page.evaluate(() => {
    const viewport = document.documentElement.clientWidth, content = document.documentElement.scrollWidth
    return {
      viewport, content, path: location.pathname,
      overflowing: content > viewport + 1 ? [...document.querySelectorAll('body *')].flatMap(element => {
        const rect = element.getBoundingClientRect()
        return rect.right > viewport + 1 ? [{ tag: element.tagName, class: element.className, right: Math.round(rect.right) }] : []
      }).slice(0, 12) : [],
    }
  })
  expect(sizes.content, JSON.stringify(sizes)).toBeLessThanOrEqual(sizes.viewport + 1)
  const clipped = await page.locator('form input, form select, form textarea, form button, .page-heading > .primary').evaluateAll(elements => {
    const width = document.documentElement.clientWidth
    return elements.flatMap(element => {
      const rect = element.getBoundingClientRect()
      if (rect.width <= 1 || rect.height <= 1) return []
      return rect.left < -1 || rect.right > width + 1
        ? [{ tag: element.tagName, left: Math.round(rect.left), right: Math.round(rect.right), viewport: width }]
        : []
    })
  })
  expect(clipped, 'Form controls must stay within the viewport even when an ancestor clips overflow').toEqual([])
}

test('actionable home and primary navigation stay usable on mobile', async ({ page }) => {
  await signInAsTestOwner(page)
  await page.goto('/home')
  await expect(page.getByRole('heading', { name: 'Outstanding balances' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Needs your attention', exact: true })).toBeVisible()
  const navigation = page.getByRole('navigation', { name: 'Primary navigation' })
  for (const name of ['Home', 'Personal ledger', 'Groups', 'More']) {
    await expect(navigation.getByRole('link', { name })).toBeVisible()
  }

  await setViewport(page, { width: 390, height: 844 })
  await expectNoHorizontalOverflow(page)
  // The navigation is pinned to the bottom of the layout viewport. WebKit's
  // mobile emulation reports that viewport as either the requested height
  // (innerHeight) or the device height after a resize (clientHeight), depending
  // on the platform, so accept a match against either.
  const navBounds = await navigation.boundingBox()
  expect(navBounds).not.toBeNull()
  const navBottom = navBounds!.y + navBounds!.height
  const viewportBottoms = await page.evaluate(() => [document.documentElement.clientHeight, window.innerHeight])
  expect(Math.min(...viewportBottoms.map(bottom => Math.abs(navBottom - bottom)))).toBeLessThanOrEqual(1)
  await navigation.getByRole('link', { name: 'More' }).click()
  await expect(page).toHaveURL(/\/more$/)
  await expect(page.getByRole('heading', { name: 'More', exact: true })).toBeVisible()

  await page.goto('/personal/expenses')
  await expect(navigation.getByRole('link', { name: 'Personal ledger' })).toHaveClass(/router-link-active/)
  await page.goto('/groups')
  await expect(navigation.getByRole('link', { name: 'Groups' })).toHaveClass(/router-link-active/)
})

test('all application routes render on desktop and narrow screens', async ({ page }, testInfo) => {
  // 30 routes x 6 widths. WebKit runs the same steps about 3.5x slower than
  // Chromium (measured from a trace: no single step stalls), so it gets more time.
  test.setTimeout(testInfo.project.name.startsWith('webkit') ? 300_000 : 120_000)
  const prefix = randomUUID()
  const originalExpense = `E2E expense original ${prefix}`
  const updatedExpense = `E2E expense updated ${prefix}`
  const incomeName = `E2E income ${prefix}`
  const subscriptionName = `E2E subscription ${prefix}`
  const groupName = `Responsive test group ${prefix}`
  const updatedGroupName = `Long group ${'W'.repeat(24)}${prefix.slice(0, 8)}`
  await signInAsTestOwner(page)

  await page.goto('/personal')
  const addRecord = page.getByRole('button', { name: 'Add record', exact: true })
  await addRecord.click()
  let expenseDrawer = page.getByRole('dialog', { name: 'Add record' })
  await expenseDrawer.getByRole('button', { name: 'Save record' }).click()
  await expect(expenseDrawer.getByLabel('Item')).toBeFocused()
  await expenseDrawer.getByRole('button', { name: 'Cancel' }).click()
  await expect(expenseDrawer).toBeHidden()

  await addRecord.click()
  expenseDrawer = page.getByRole('dialog', { name: 'Add record' })
  await expenseDrawer.getByLabel('Item').fill(originalExpense)
  await expenseDrawer.getByLabel('Amount').fill('123')
  await expenseDrawer.getByRole('button', { name: 'Save record' }).click()
  await expect(expenseDrawer).toBeHidden()
  let expenseRow = page.locator('.ledger-item').filter({ hasText: originalExpense })
  await expect(expenseRow).toBeVisible()
  await expenseRow.getByRole('button', { name: 'Edit' }).click()
  expenseDrawer = page.getByRole('dialog', { name: 'Edit expense' })
  await expect(expenseDrawer.getByLabel('Item')).toHaveValue(originalExpense)
  await expect(expenseDrawer.getByLabel('Amount')).toHaveValue('123.00')
  await expenseDrawer.getByLabel('Item').fill(updatedExpense)
  expect(await expenseDrawer.locator('form').evaluate(form => (form as HTMLFormElement).checkValidity())).toBe(true)
  const expenseUpdatePromise = page.waitForResponse(response => response.url().includes('/expenses/') && response.request().method() === 'PATCH', { timeout: 10_000 })
  await expenseDrawer.getByRole('button', { name: 'Save record' }).click()
  const expenseUpdate = await expenseUpdatePromise
  expect(expenseUpdate.ok(), await expenseUpdate.text()).toBeTruthy()
  await expect(page.locator('.ledger-item').filter({ hasText: updatedExpense })).toBeVisible()
  expenseRow = page.locator('.ledger-item').filter({ hasText: updatedExpense })
  await expenseRow.getByRole('button', { name: 'Remove' }).click()
  let confirmation = page.getByRole('dialog', { name: `Remove “${updatedExpense}”?`, exact: true })
  await confirmation.getByRole('button', { name: 'Cancel' }).click()
  await expect(confirmation).toBeHidden()
  await expect(expenseRow).toBeVisible()
  await expenseRow.getByRole('button', { name: 'Remove' }).click()
  await expect(confirmation).toBeVisible()
  await confirmation.getByRole('button', { name: 'Delete' }).click()
  await expect(expenseRow).toBeHidden()

  await page.goto('/personal/incomes')
  await expect(page.getByRole('button', { name: 'Add income' })).toBeVisible()
  await page.getByRole('button', { name: 'Add income' }).click()
  const incomeDrawer = page.getByRole('dialog', { name: 'Add income' })
  await incomeDrawer.getByLabel('Item').fill(incomeName)
  await incomeDrawer.getByLabel('Amount').fill('456')
  await incomeDrawer.getByRole('button', { name: 'Add income' }).click()
  await expect(incomeDrawer).toBeHidden()
  const incomeRow = page.locator('.data-table-row').filter({ hasText: incomeName })
  await expect(incomeRow).toBeVisible()
  await incomeRow.getByRole('button', { name: 'Remove' }).click()
  confirmation = page.getByRole('dialog', { name: `Remove “${incomeName}”?`, exact: true })
  await confirmation.getByRole('button', { name: 'Delete' }).click()
  await expect(incomeRow).toBeHidden()

  await page.goto('/personal/subscriptions')
  await page.getByRole('button', { name: 'Add subscription' }).click()
  const subscriptionDrawer = page.getByRole('dialog', { name: 'Add subscription' })
  await subscriptionDrawer.getByLabel('Name').fill(subscriptionName)
  await subscriptionDrawer.getByLabel('Amount').fill('789')
  await subscriptionDrawer.getByRole('button', { name: 'Add subscription' }).click()
  await expect(subscriptionDrawer).toBeHidden()
  const subscriptionRow = page.locator('.data-table-row').filter({ hasText: subscriptionName })
  await expect(subscriptionRow).toBeVisible()
  await subscriptionRow.getByRole('button', { name: 'Delete' }).click()
  confirmation = page.getByRole('dialog', { name: `Delete “${subscriptionName}”?`, exact: true })
  await confirmation.getByRole('button', { name: 'Delete' }).click()
  await expect(subscriptionRow).toBeHidden()

  await page.goto('/groups')
  await page.getByRole('button', { name: 'Create group' }).click()
  const createDialog = page.getByRole('dialog', { name: 'Create group' })
  await createDialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(createDialog).toBeHidden()
  await page.getByRole('button', { name: 'Create group' }).click()
  const reopenedDialog = page.getByRole('dialog', { name: 'Create group' })
  await reopenedDialog.getByRole('button', { name: 'Create group' }).click()
  await expect(reopenedDialog.getByLabel('Group name')).toBeFocused()
  await expect(reopenedDialog.getByLabel('Group name')).toHaveJSProperty('validity.valid', false)
  await reopenedDialog.getByLabel('Group name').fill(groupName)
  await reopenedDialog.getByRole('button', { name: 'Create group' }).click()
  await expect(page).toHaveURL(/\/groups\/[^/]+\/overview/)
  const groupPath = new URL(page.url()).pathname.split('/').slice(0, 3).join('/')

  await page.goto(`${groupPath}/settings`)
  const groupNameInput = page.getByLabel('Group name')
  await expect(groupNameInput).toHaveValue(groupName)
  await groupNameInput.fill(updatedGroupName)
  await page.getByRole('button', { name: 'Save changes' }).click()
  await expect(groupNameInput).toHaveValue(updatedGroupName)

  const routes = [
    '/home', '/more', '/overview', '/groups', '/personal', '/personal/incomes', '/personal/expenses', '/personal/subscriptions',
    '/personal/share', '/profile', '/notifications', '/about', '/admin', '/admin/settings', '/admin/users',
    '/admin/roles', '/admin/audit', '/admin/notification-emails',
    `${groupPath}/overview`, `${groupPath}/ledger`, `${groupPath}/expenses`, `${groupPath}/incomes`,
    `${groupPath}/subscriptions`, `${groupPath}/members`, `${groupPath}/roles`, `${groupPath}/audit`,
    `${groupPath}/settings`, `${groupPath}/share`, '/invite/invalid-test-token', '/share/invalid-test-token',
  ]
  const widths = [1440, 1024, 768, 390, 375, 320]
  const screenshotsRoot = testInfo.outputPath('sitewide-routes')

  for (const [routeIndex, route] of routes.entries()) {
    await setViewport(page, { width: 1440, height: 1000 })
    await page.goto(route)
    await expect(page).toHaveURL(url => url.pathname === route)
    await expect(page.locator('.main .error-state')).toHaveCount(0)
    await expect(page.locator('body')).not.toContainText('Unexpected error')
    await expectNoHorizontalOverflow(page)
    if (routeIndex === 2 || route.includes('/ledger')) {
      const themeButton = page.locator('.theme-switcher').first()
      if (await themeButton.isVisible()) {
        const size = await themeButton.boundingBox()
        expect(size?.width).toBe(44)
        expect(size?.height).toBe(44)
      }
    }
    const desktopPath = `${screenshotsRoot}/${String(routeIndex).padStart(2, '0')}-desktop.png`
    await mkdir(dirname(desktopPath), { recursive: true })
    await page.screenshot({ path: desktopPath, fullPage: true, animations: 'disabled' })

    for (const width of [1024, 768, 390, 320]) {
      await setViewport(page, { width, height: 900 })
      await expectNoHorizontalOverflow(page)
    }

    await setViewport(page, { width: 375, height: 812 })
    await expectNoHorizontalOverflow(page)
    const languageButton = page.locator('.topbar-actions .language-trigger').first()
    if (await languageButton.isVisible()) {
      await expect(languageButton).toHaveAccessibleName('Choose language')
      const bounds = await languageButton.boundingBox()
      expect(bounds?.width).toBe(44)
      expect(bounds?.height).toBeGreaterThanOrEqual(44)
      expect((bounds?.x || 0) + (bounds?.width || 0)).toBeLessThanOrEqual(375)
    }
    if (route === '/personal' || route.endsWith('/ledger')) {
      const addButton = page.locator('.ledger-fab').first()
      await expect(addButton).toBeVisible()
      const background = await addButton.evaluate(element => getComputedStyle(element).backgroundColor)
      expect(background).not.toBe('rgba(0, 0, 0, 0)')
    }
    const mobilePath = `${screenshotsRoot}/${String(routeIndex).padStart(2, '0')}-mobile.png`
    await page.screenshot({ path: mobilePath, fullPage: true, animations: 'disabled' })
  }

  for (const width of widths) {
    await setViewport(page, { width, height: 900 })
    await page.goto(`${groupPath}/audit`)
    await expectNoHorizontalOverflow(page)
    if (width <= 900) {
      const menu = page.locator('.group-mobile-nav')
      await expect(menu).toBeVisible()
      await menu.locator('summary').click()
      await expect(menu.getByRole('link', { name: 'Audit logs' })).toBeVisible()
    }
  }

  await page.goto('/personal?date=2026-01-01&keep=1')
  await expect(page.locator('.ledger-date-nav')).toBeVisible()
  await page.getByRole('button', { name: 'Previous day' }).click()
  await expect(page).toHaveURL(/date=2025-12-31/)
  await expect(page).toHaveURL(/keep=1/)
  const datePicker = page.getByLabel('Choose date')
  await datePicker.fill('2026-02-01')
  await expect(datePicker).toHaveValue('2026-02-01')
  await datePicker.dispatchEvent('change')
  await expect(page).toHaveURL(/date=2026-02-01/)
  await page.getByRole('button', { name: 'Switch to dark mode' }).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')

  await page.goto(`${groupPath}/audit`)
  await page.getByRole('textbox', { name: 'Search audit logs' }).fill('no matching audit item')
  await page.getByRole('button', { name: 'Apply filters' }).click()
  await expect(page).toHaveURL(/q=no\+matching\+audit\+item/)
  await page.getByRole('button', { name: 'Clear filters' }).click()
  await expect(page).not.toHaveURL(/q=/)

  const matrixRoutes = ['/personal', `${groupPath}/audit`, '/admin/audit']
  for (const locale of ['en', 'zh-TW']) {
    await page.evaluate(value => localStorage.setItem('subflow-locale', value), locale)
    for (const route of matrixRoutes) {
      for (const theme of ['light', 'dark']) {
        await page.goto(route)
        await page.evaluate(value => document.documentElement.setAttribute('data-theme', value), theme)
        await expect(page.locator('html')).toHaveAttribute('lang', locale)
        for (const width of [320, 1440]) {
          await setViewport(page, { width, height: 900 })
          await expectNoHorizontalOverflow(page)
        }
      }
    }
  }
})
