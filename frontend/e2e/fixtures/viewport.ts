import type { Page } from '@playwright/test'

// Resizes the page and waits until the browser has rendered a frame at the new
// size. WebKit can report the new clientWidth while media queries and vw units
// still resolve against the previous viewport, so a layout check made straight
// after setViewportSize can measure the desktop layout squeezed into a phone width.
export async function setViewport(page: Page, size: { width: number; height: number }) {
  await page.setViewportSize(size)
  await page.waitForFunction(width => matchMedia(`(width: ${width}px)`).matches, size.width)
  await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
}
