// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ChatEntryError, LIFF_SDK_URL, readChatEntry, sessionRequest, type Liff } from './entry'

const initData = 'user=%7B%22id%22%3A1%7D&auth_date=1&hash=abc'
const telegramHash = `#binding=b1&tgWebAppData=${encodeURIComponent(initData)}&tgWebAppVersion=8.0`

afterEach(() => { delete (window as { liff?: Liff }).liff; document.head.innerHTML = '' })

describe('readChatEntry', () => {
  it('reads a one-time code and nothing else from an empty address', () => {
    expect(readChatEntry('#code=abc.def')).toEqual({ kind: 'code', code: 'abc.def' })
    expect(readChatEntry('', '')).toBeNull()
    expect(readChatEntry('#unrelated=1')).toBeNull()
  })

  it('recognises Telegram by the init data it appends to the fragment', () => {
    expect(readChatEntry(telegramHash)).toMatchObject({ kind: 'platform', platform: 'telegram', binding: 'b1' })
    const direct = `#tgWebAppData=${encodeURIComponent('start_param=b2&hash=abc')}`
    expect(readChatEntry(direct)).toMatchObject({ platform: 'telegram', binding: 'b2' })
  })

  it('unwraps the values LINE puts in liff.state', () => {
    const search = `?liff.state=${encodeURIComponent('/#binding=b3&liffId=123-abc')}`
    expect(readChatEntry('', search)).toMatchObject({ platform: 'line', binding: 'b3' })
  })
})

describe('sessionRequest', () => {
  it('clears the address before asking the server to trade a code', async () => {
    const clear = vi.fn()
    await expect(sessionRequest({ kind: 'code', code: 'c' }, clear)).resolves.toEqual({ path: '/chat-web/sessions', body: { code: 'c' } })
    expect(clear).toHaveBeenCalledOnce()
  })

  it('sends the Telegram init data as the credential without loading a script', async () => {
    const clear = vi.fn()
    await expect(sessionRequest(readChatEntry(telegramHash)!, clear)).resolves.toEqual({ path: '/chat-web/sessions/platform', body: { platform: 'telegram', binding: 'b1', credential: initData } })
    expect(clear).toHaveBeenCalledOnce()
    expect(document.querySelector('script')).toBeNull()
  })

  it('refuses a platform with no embedded sign-in, after clearing the address', async () => {
    const clear = vi.fn()
    await expect(sessionRequest(readChatEntry('#binding=b&platform=discord')!, clear)).rejects.toMatchObject({ reason: 'unsupported' })
    await expect(sessionRequest(readChatEntry('#binding=b&platform=toString')!, clear)).rejects.toBeInstanceOf(ChatEntryError)
    expect(clear).toHaveBeenCalledTimes(2)
  })

  it('keeps the address for the LINE SDK until it has read it, then sends the ID token', async () => {
    const order: string[] = []
    ;(window as { liff?: Liff }).liff = {
      init: vi.fn(async () => { order.push('init') }), isLoggedIn: () => true, login: vi.fn(), getIDToken: () => 'id-token',
    }
    const request = await sessionRequest(readChatEntry('#binding=b4&liffId=123-abc')!, () => { order.push('clear') })
    expect(request.body).toEqual({ platform: 'line', binding: 'b4', credential: 'id-token' })
    expect(order).toEqual(['init', 'clear'])
  })

  it('loads the LINE SDK only for LINE and reports a blocked script', async () => {
    const clear = vi.fn()
    const pending = sessionRequest(readChatEntry('#binding=b&liffId=123-abc')!, clear)
    const script = await vi.waitFor(() => document.querySelector<HTMLScriptElement>('script')!)
    expect(script.src).toBe(LIFF_SDK_URL)
    script.onerror!(new Event('error'))
    await expect(pending).rejects.toMatchObject({ reason: 'line_unavailable' })
    expect(clear).toHaveBeenCalledOnce()
  })

  it('rejects a malformed LIFF id before loading anything', async () => {
    await expect(sessionRequest(readChatEntry('#binding=b&liffId=%22x')!, vi.fn())).rejects.toMatchObject({ reason: 'credential' })
    expect(document.querySelector('script')).toBeNull()
  })
})
