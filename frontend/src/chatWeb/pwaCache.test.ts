import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'

describe('service worker and the chat API', () => {
  it('caches no API response at runtime and never answers one with the SPA', () => {
    const config = readFileSync(join(process.cwd(), 'vite.config.ts'), 'utf8')
    expect(config).not.toContain('runtimeCaching')
    expect(config).toContain('navigateFallbackDenylist: [/^\\/api\\//')
  })
})
