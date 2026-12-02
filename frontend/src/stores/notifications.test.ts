// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { reactive } from 'vue'
import { translate } from '../i18n'

const auth = reactive({ token: 'token', record: { id: 'user-1' }, logout: vi.fn() })
vi.mock('./auth', () => ({ useAuthStore: () => auth }))
const { useNotificationsStore } = await import('./notifications')
const { useToastStore } = await import('./toast')
const zh = (key: Parameters<typeof translate>[1]) => translate('zh-TW', key)

const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
const failure = (status: number, code: string, requestId = '') => json({ error: { code, message: '後端原始訊息', requestId } }, status)

beforeEach(() => setActivePinia(createPinia()))
afterEach(() => vi.unstubAllGlobals())

describe('notifications store', () => {
  it('loads a page and its summary', async () => {
    vi.stubGlobal('fetch', vi.fn(async (url: string) => String(url).includes('/summary') ? json({ data: { unread: 1, pending: 0, unseen: 1 } }) : json({ data: [{ id: 'n1', type: 'group_invitation', category: 'task' }], meta: { page: 1, perPage: 20, totalItems: 1, totalPages: 1 } })))
    const store = useNotificationsStore()
    expect(await store.load(1)).toBe(true)
    expect(store.items.map(item => item.id)).toEqual(['n1'])
    expect(store.summary.unread).toBe(1)
    expect(store.hasNew).toBe(true)
  })

  it('keeps a localized error and the request id when loading fails, never the raw server text', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => failure(503, 'audit_unavailable', 'req-42')))
    const store = useNotificationsStore()
    expect(await store.load(1)).toBe(false)
    expect(store.error).toBe(zh('errorAuditUnavailable'))
    expect(store.error).not.toContain('後端')
    expect(store.requestId).toBe('req-42')
    expect(store.busy).toBe(false)
  })

  it('toasts a localized action error with the request id for support', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => failure(403, 'forbidden', 'req-7')))
    const store = useNotificationsStore()
    expect(await store.setRead('n1', true)).toBe(false)
    const toast = useToastStore().toasts.at(-1)
    expect(toast?.type).toBe('error')
    expect(toast?.message).toBe(`${zh('forbiddenError')} · ${zh('requestId')}: req-7`)
  })

  it('resets state when a different user signs in', async () => {
    vi.stubGlobal('fetch', vi.fn(async (url: string) => String(url).includes('/summary') ? json({ data: { unread: 0, pending: 0, unseen: 0 } }) : json({ data: [{ id: 'n1', type: 'x', category: 'task' }] })))
    const store = useNotificationsStore()
    await store.load(1)
    auth.record = { id: 'user-2' }
    vi.stubGlobal('fetch', vi.fn(async () => failure(500, 'internal_error')))
    await store.load(1)
    expect(store.items).toEqual([])
    auth.record = { id: 'user-1' }
  })
})
