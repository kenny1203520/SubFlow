import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'

describe('service worker and the chat API', () => {
  it('caches no API response at runtime and never answers one with the SPA', () => {
    const config = readFileSync(join(process.cwd(), 'vite.config.ts'), 'utf8')
    expect(config).not.toContain('runtimeCaching')
    expect(config).toContain('navigateFallbackDenylist: [/^\\/api\\//')
  })

  it('leaves the chat page to the server, which sends its own headers', () => {
    const config = readFileSync(join(process.cwd(), 'vite.config.ts'), 'utf8')
    const source = config.match(/navigateFallbackDenylist: \[(.*)\],/)![1]!
    const denied = source.split(', ').map(literal => new RegExp(literal.slice(1, -1)))
    const bypasses = (path: string) => denied.some(pattern => pattern.test(path))
    for (const path of ['/chat-web', '/chat-web/', '/chat-web?liff.state=x']) expect(bypasses(path), path).toBe(true)
    for (const path of ['/', '/groups', '/chat-website']) expect(bypasses(path), path).toBe(false)
  })
})
