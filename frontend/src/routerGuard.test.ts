// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'

vi.mock('./pocketbase', () => ({ pb: { authStore: { isValid: true, token: 'token', record: { id: 'user-1' }, onChange: () => () => {} }, collection: () => ({}) } }))

window.matchMedia ??= ((query: string) => ({ matches: false, media: query, onchange: null, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {}, dispatchEvent: () => false })) as unknown as typeof window.matchMedia
const { router } = await import('./router')

async function visit(path: string) {
  await router.push(path)
  await router.isReady()
  return router.currentRoute.value
}

afterEach(async () => { vi.unstubAllGlobals(); await router.push('/home') })

describe('router guards', () => {
  it('shows a not-found page instead of silently redirecting unknown paths', async () => {
    const route = await visit('/definitely/missing')
    expect(route.name).toBe('not-found')
    expect(route.fullPath).toBe('/definitely/missing')
  })

  it('lets /admin load when the access check fails transiently', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('offline')))
    expect((await visit('/admin')).name).toBe('admin')
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('busy', { status: 503 })))
    expect((await visit('/admin/settings')).name).toBe('admin-section')
  })

  it('denies /admin only on a definite answer', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({ data: { permissions: [] } }), { status: 200 })))
    const denied = await visit('/admin')
    expect(denied.name).toBe('home')
    expect(denied.query.denied).toBe('admin')
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({ data: { permissions: ['system.audit.read'] } }), { status: 200 })))
    expect((await visit('/admin/audit')).name).toBe('admin-section')
  })
})
