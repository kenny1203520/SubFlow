import { describe, expect, it } from 'vitest'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

// jsdom has no layout, so this reads the stylesheet: the coarse-pointer block
// must hold every kind of control to the 44px touch target.
const css = (file: string) => readFileSync(join(process.cwd(), 'src', file), 'utf8')
const coarse = () => {
  const source = css('responsive.css')
  const start = source.indexOf('@media (pointer: coarse) {')
  expect(start).toBeGreaterThan(-1)
  return source.slice(start)
}
const rule = (block: string, property: string) => block.split('}').find(part => part.includes(`${property}: var(--touch-target) !important`)) ?? ''

describe('touch targets', () => {
  it('defines a 44px touch target token', () => {
    expect(css('style.css')).toMatch(/:root\{[^}]*--touch-target:44px/)
  })

  it('gives buttons, links styled as buttons and list checkboxes the full height on coarse pointers', () => {
    const height = rule(coarse(), 'min-height')
    for (const selector of ['button', '[role="button"]', 'a.primary', 'a.ghost', 'label:has(> input[type="checkbox"])', 'label:has(> input[type="radio"])', '.check']) expect(height).toContain(selector)
  })

  it('widens icon-only buttons on coarse pointers', () => {
    const width = rule(coarse(), 'min-width')
    for (const selector of ['.icon-button', '.modal-close', '.password-toggle', 'button[aria-label]']) expect(width).toContain(selector)
  })
})
