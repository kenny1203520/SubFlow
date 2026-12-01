import { describe, expect, it } from 'vitest'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

const root = join(process.cwd(), 'src')
const files = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap(entry => entry.isDirectory() ? files(join(dir, entry.name)) : /\.(vue|css)$/.test(entry.name) ? [join(dir, entry.name)] : [])
const style = readFileSync(join(root, 'style.css'), 'utf8')
const block = (selector: string) => style.slice(style.indexOf(selector)).split('}')[0]!

describe('theme tokens', () => {
  it('defines every CSS custom property that styles read', () => {
    const sources = files(root).map(file => readFileSync(file, 'utf8')).join('\n')
    const used = new Set([...sources.matchAll(/var\((--[a-z-]+)/g)].map(match => match[1]!))
    const defined = new Set([...sources.matchAll(/(?:^|[;{\s])(--[a-z-]+)\s*:/g)].map(match => match[1]!))
    // Set at runtime from script (see BaseDropdown.vue).
    const runtime = [...used].filter(name => name.startsWith('--dropdown-'))
    expect([...used].filter(name => !defined.has(name) && !runtime.includes(name))).toEqual([])
  })

  it('gives notice and on-brand colors a dark value', () => {
    for (const token of ['--warning', '--warning-soft', '--warning-line', '--on-brand']) {
      expect(block(':root{'), token).toContain(`${token}:`)
      expect(block('html[data-theme="dark"]{'), token).toContain(`${token}:`)
    }
    expect(style).toMatch(/\.notice\{[^}]*var\(--warning-soft\)/)
  })

  it('keeps hard-coded light-only colors out of ledger, share and notification views', () => {
    for (const file of ['views/PersonalLedgerView.vue', 'views/GroupLedgerView.vue', 'views/ShareManagerView.vue', 'views/NotificationCenterView.vue']) {
      const css = readFileSync(join(root, file), 'utf8').split('<style')[1] ?? ''
      expect(css, file).not.toMatch(/color:\s*(#fff\b|white\b|#72d6ad|#ff9b9b|#aaa4ff)/)
    }
  })
})
