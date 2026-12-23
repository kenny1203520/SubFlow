// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { CHAT_TOKEN_HEADER, ChatWebClient } from './client'
import { ChatSessionStore } from './session'

const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
const session = { token: 'tok.sig', expiresAt: '2999-01-01T00:00:00Z', groupId: 'g1', platform: 'telegram' }

afterEach(() => { vi.unstubAllGlobals(); sessionStorage.clear(); localStorage.clear() })

describe('ChatSessionStore', () => {
  it('survives a reload in sessionStorage only', () => {
    new ChatSessionStore().save(session)
    expect(new ChatSessionStore().load()).toEqual(session)
    expect(localStorage.length).toBe(0)
    new ChatSessionStore().clear()
    expect(sessionStorage.length).toBe(0)
  })

  it('falls back to memory when storage is refused', () => {
    const refuse = () => { throw new Error('denied') }
    vi.stubGlobal('sessionStorage', { getItem: refuse, setItem: refuse, removeItem: refuse })
    const store = new ChatSessionStore()
    store.save(session)
    expect(store.load()).toEqual(session)
    store.clear()
    expect(store.load()).toBeNull()
  })
})

describe('ChatWebClient', () => {
  it('authenticates with the chat token, never a login, and bypasses the HTTP cache', async () => {
    const fetcher = vi.fn<(url: string, options?: RequestInit) => Promise<Response>>()
      .mockResolvedValueOnce(json({ data: session })).mockResolvedValue(json({ data: null }))
    vi.stubGlobal('fetch', fetcher)
    const client = new ChatWebClient(vi.fn())
    await client.open({ path: '/chat-web/sessions', body: { code: 'c' } })
    await client.expenses(2)
    const [url, options] = fetcher.mock.calls[1]!
    expect(url).toBe('/api/subflow/v1/chat-web/expenses?page=2&perPage=20')
    const headers = new Headers(options!.headers)
    expect(headers.get(CHAT_TOKEN_HEADER)).toBe('tok.sig')
    expect(headers.has('Authorization')).toBe(false)
    expect(options).toMatchObject({ cache: 'no-store', credentials: 'omit' })
    expect(new Headers(fetcher.mock.calls[0]![1]!.headers).has(CHAT_TOKEN_HEADER)).toBe(false)
  })

  it('forgets the token and reports it when the server rejects the session', async () => {
    new ChatSessionStore().save(session)
    vi.stubGlobal('fetch', vi.fn(async () => json({ error: { code: 'session_invalid', message: 'unauthorized' } }, 401)))
    const expired = vi.fn()
    const client = new ChatWebClient(expired)
    await expect(client.context()).rejects.toMatchObject({ code: 'session_invalid' })
    expect(expired).toHaveBeenCalledOnce()
    expect(client.hasSession).toBe(false)
  })
})
