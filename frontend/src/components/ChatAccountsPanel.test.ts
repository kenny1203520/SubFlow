// @vitest-environment jsdom
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { translate } from '../i18n'
import ConfirmDialog from './ConfirmDialog.vue'
import ChatAccountsPanel from './ChatAccountsPanel.vue'

vi.mock('../stores/auth', () => ({ useAuthStore: () => ({ token: 't', logout: vi.fn() }) }))

const zh = (key: Parameters<typeof translate>[1], values?: Record<string, string>) => translate('zh-TW', key, values)
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
const identity = { id: 'i1', platform: 'telegram', displayName: 'Amy', createdAt: '2026-01-01T00:00:00Z' }

afterEach(() => vi.unstubAllGlobals())

describe('ChatAccountsPanel', () => {
  it('shows the command, the confirmation command and the expiry of a new code', async () => {
    const fetcher = vi.fn(async (_url: string, options?: RequestInit) => options?.method === 'POST'
      ? json({ data: { code: 'SF-AAAAA-BBBBB', command: '/link SF-AAAAA-BBBBB', expiresAt: new Date(Date.now() + 600_000).toISOString() } }, 201)
      : json({ data: null }))
    vi.stubGlobal('fetch', fetcher)
    const wrapper = mount(ChatAccountsPanel)
    await flushPromises()
    expect(wrapper.text()).toContain(zh('chatNoIdentities'))
    await wrapper.get('.chat-generate').trigger('click')
    await flushPromises()
    expect(fetcher.mock.calls.at(-1)![0]).toBe('/api/subflow/v1/chat/link/codes')
    expect((wrapper.get('.chat-command input').element as HTMLInputElement).value).toBe('/link SF-AAAAA-BBBBB')
    expect(wrapper.text()).toContain(zh('chatCodeStep3', { command: '/link SF-AAAAA-BBBBB' }))
    wrapper.unmount()
  })

  it('translates the rate limit', async () => {
    vi.stubGlobal('fetch', vi.fn(async (_url: string, options?: RequestInit) => options?.method === 'POST' ? json({ error: { code: 'rate_limited', message: 'x' } }, 429) : json({ data: [] })))
    const wrapper = mount(ChatAccountsPanel)
    await flushPromises()
    await wrapper.get('.chat-generate').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toBe(zh('errorRateLimited'))
  })

  it('unlinks only after confirmation', async () => {
    const fetcher = vi.fn(async (_url: string, options?: RequestInit) => options?.method === 'DELETE' ? new Response(null, { status: 204 }) : json({ data: [identity] }))
    vi.stubGlobal('fetch', fetcher)
    const wrapper = mount(ChatAccountsPanel, { global: { stubs: { ConfirmDialog: true } } })
    await flushPromises()
    await wrapper.get('button.danger-text').trigger('click')
    expect(fetcher).toHaveBeenCalledTimes(1)
    await wrapper.getComponent(ConfirmDialog).props('onConfirm')!()
    await flushPromises()
    expect(fetcher.mock.calls.at(-1)![0]).toBe('/api/subflow/v1/chat/identities/i1')
    expect(wrapper.text()).toContain(zh('chatNoIdentities'))
  })
})
