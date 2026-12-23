// @vitest-environment jsdom
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { translate } from '../i18n'
import ChatWebView from './ChatWebView.vue'

vi.mock('../stores/auth', () => ({ useAuthStore: () => ({ syncLocale: vi.fn() }) }))
vi.mock('../theme', () => ({ useTheme: () => ({}) }))

const zh = (key: Parameters<typeof translate>[1], values?: Record<string, string>) => translate('zh-TW', key, values)
const json = (body: unknown, status = 200, meta?: unknown) => new Response(JSON.stringify(status < 300 ? { data: body, meta } : body), { status, headers: { 'Content-Type': 'application/json' } })
const session = { token: 'tok.sig', expiresAt: '2999-01-01T00:00:00Z', groupId: 'g1', platform: 'telegram' }
const context = {
  group: { id: 'g1', name: 'Trip', currency: 'TWD', timezone: 'UTC' }, me: { memberId: 'u1', name: 'Amy', linked: false },
  members: [{ id: 'u1', name: 'Amy', placeholder: true }, { id: 'u2', name: 'Bo', placeholder: false }], categories: [],
}
const balances = { balances: [{ userId: 'u1', name: 'Amy', amountMinor: 500 }, { userId: 'u2', name: 'Bo', amountMinor: -500 }], suggestions: [{ fromUserId: 'u2', fromName: 'Bo', toUserId: 'u1', toName: 'Amy', amountMinor: 500, currency: 'TWD' }] }
const expense = (id: string, editable: boolean) => ({ id, title: `Item ${id}`, category: '', amountMinor: 1000, currency: 'TWD', paidBy: 'u1', incurredOn: '2026-01-01T00:00:00Z', notes: '', splitMode: 'equal', splits: [{ userId: 'u1', amountMinor: 500 }, { userId: 'u2', amountMinor: 500 }], editable })

function server(overrides: (url: string, options?: RequestInit) => Response | undefined = () => undefined) {
  const fetcher = vi.fn(async (url: string, options?: RequestInit) => {
    const override = overrides(url, options)
    if (override) return override
    if (url.includes('/sessions')) return json(session)
    if (url.endsWith('/group')) return json(context)
    if (url.endsWith('/balances')) return json(balances)
    if (options?.method) return json({}, 201)
    return json([expense('e1', true), expense('e2', false)], 200, { page: 1, perPage: 20, totalItems: 2, totalPages: 1 })
  })
  vi.stubGlobal('fetch', fetcher)
  return fetcher
}

async function open(hash: string) {
  window.history.replaceState(null, '', `/chat-web${hash}`)
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/chat-web', name: 'chat-web', component: ChatWebView }] })
  await router.push(`/chat-web${hash}`)
  const wrapper = mount(ChatWebView, { global: { plugins: [router, createPinia()], stubs: { LanguageSwitcher: true, ThemeSwitcher: true } } })
  await flushPromises()
  return { wrapper, router }
}

afterEach(() => { vi.unstubAllGlobals(); sessionStorage.clear(); window.history.replaceState(null, '', '/') })

describe('ChatWebView', () => {
  it('trades the code, removes it from the address and shows balances and suggestions', async () => {
    const fetcher = server()
    const { wrapper, router } = await open('#code=one.time')
    expect(JSON.parse(String(fetcher.mock.calls[0]![1]!.body))).toEqual({ code: 'one.time' })
    expect(router.currentRoute.value.fullPath).toBe('/chat-web')
    expect(wrapper.text()).toContain('Trip')
    expect(wrapper.text()).toContain(zh('chatWebPays', { from: 'Bo', to: 'Amy' }))
    expect(wrapper.text()).toContain(zh('receivable'))
  })

  it('lists expenses, offering to edit only the editable ones', async () => {
    const fetcher = server()
    const { wrapper } = await open('#code=c')
    await wrapper.get('[data-tab="expenses"]').trigger('click')
    expect(wrapper.text()).toContain('Item e2')
    const edit = wrapper.findAll('.chat-web-edit')
    expect(edit).toHaveLength(1)
    await edit[0]!.trigger('click')
    await wrapper.get('form input[maxlength="200"]').setValue('Renamed')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    const [url, options] = fetcher.mock.calls.find(([, value]) => value?.method === 'PATCH')!
    expect(url).toBe('/api/subflow/v1/chat-web/expenses/e1')
    expect(JSON.parse(String(options!.body))).toMatchObject({ title: 'Renamed', amountMinor: 1000, splitMode: 'equal' })
    expect(wrapper.find('form').exists()).toBe(false)
  })

  it('adds an expense and keeps the form with a translated reason when refused', async () => {
    let refuse = true
    const fetcher = server((url, options) => options?.method === 'POST' && url.endsWith('/expenses') && refuse ? json({ error: { code: 'member_not_found', message: 'x' } }, 400) : undefined)
    const { wrapper } = await open('#code=c')
    await wrapper.get('.chat-web-add').trigger('click')
    await wrapper.get('form input[maxlength="200"]').setValue('Taxi')
    await wrapper.get('form input[type="number"]').setValue('80')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain(zh('chatErrorMemberNotFound'))
    refuse = false
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.find('form').exists()).toBe(false)
    const post = fetcher.mock.calls.filter(([url, value]) => value?.method === 'POST' && url.endsWith('/expenses')).at(-1)!
    expect(JSON.parse(String(post[1]!.body))).toMatchObject({ title: 'Taxi', amountMinor: 8000, paidBy: 'u1', splits: [{ userId: 'u1' }, { userId: 'u2' }] })
  })

  it('explains a used link without offering a retry', async () => {
    server(url => url.includes('/sessions') ? json({ error: { code: 'token_used', message: 'x' } }, 409) : undefined)
    const { wrapper } = await open('#code=used')
    expect(wrapper.get('[role="alert"]').text()).toContain(zh('chatErrorTokenUsed'))
    expect(wrapper.find('[role="alert"] button').exists()).toBe(false)
  })

  it('ends the page when the session stops being valid', async () => {
    server(url => url.endsWith('/group') ? json({ error: { code: 'session_invalid', message: 'unauthorized' } }, 401) : undefined)
    const { wrapper } = await open('#code=c')
    expect(wrapper.get('[role="alert"]').text()).toContain(zh('chatErrorSessionInvalid'))
    expect(sessionStorage.length).toBe(0)
  })

  it('continues from the stored session on reload and asks to reopen without one', async () => {
    const fetcher = server()
    const { wrapper } = await open('')
    expect(wrapper.text()).toContain(zh('chatWebNoEntry'))
    expect(fetcher).not.toHaveBeenCalled()
    sessionStorage.setItem('subflow-chat-session', JSON.stringify(session))
    expect((await open('')).wrapper.text()).toContain('Trip')
    expect(fetcher.mock.calls.every(([url]) => !url.includes('/sessions'))).toBe(true)
  })
})
