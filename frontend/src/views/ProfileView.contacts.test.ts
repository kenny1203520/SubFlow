// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { reactive } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { translate } from '../i18n'
import ConfirmDialog from '../components/ConfirmDialog.vue'

const auth = reactive({ record: { id: 'user-1', name: 'Kenny', email: 'k@example.com', timezone: 'UTC', defaultCurrency: 'TWD' }, updateProfile: vi.fn(async () => {}), oauthProviders: vi.fn(async () => []), listLinkedProviders: vi.fn(async () => []), requestPasswordReset: vi.fn(), requestEmailChange: vi.fn() })
vi.mock('../stores/auth', () => ({ useAuthStore: () => auth, ProviderLinkedElsewhereError: class extends Error {} }))
vi.mock('../stores/setup', () => ({ useSetupStore: () => reactive({ status: {}, refresh: vi.fn(async () => ({})) }) }))
vi.mock('../stores/workspace', () => ({ useWorkspaceStore: () => reactive({ currencies: [], online: true }) }))
vi.mock('../stores/toast', () => ({ useToastStore: () => ({ push: vi.fn() }) }))
vi.mock('../pocketbase', () => ({ pb: { authStore: { token: 'token' } } }))
vi.mock('../theme', () => ({ useTheme: () => ({ preference: 'system', setTheme: vi.fn() }) }))
const { default: ProfileView } = await import('./ProfileView.vue')
const zh = (key: Parameters<typeof translate>[1]) => translate('zh-TW', key)

const contact = { id: 'c1', name: 'Amy', email: 'amy@example.com' }
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
const mountView = () => mount(ProfileView, { shallow: true, global: { stubs: { ConfirmDialog: true } } })

afterEach(() => vi.unstubAllGlobals())

describe('ProfileView contacts', () => {
  it('shows a retryable error instead of an empty list when contacts fail to load', async () => {
    const fetcher = vi.fn().mockResolvedValueOnce(json({ error: { code: 'internal_error', message: 'x' } }, 500)).mockResolvedValue(json({ data: [contact] }))
    vi.stubGlobal('fetch', fetcher)
    const wrapper = mountView()
    await flushPromises()
    const error = wrapper.get('.contact-error')
    expect(error.attributes('role')).toBe('alert')
    expect(error.text()).toContain(zh('internalError'))
    await error.get('button').trigger('click')
    await flushPromises()
    expect(wrapper.find('.contact-error').exists()).toBe(false)
    expect(wrapper.text()).toContain('amy@example.com')
  })

  it('asks before deleting and keeps the contact with an error when the delete fails', async () => {
    const fetcher = vi.fn(async (_url: string, options?: RequestInit) => options?.method === 'DELETE' ? json({ error: { code: 'forbidden', message: 'x' } }, 403) : json({ data: [contact] }))
    vi.stubGlobal('fetch', fetcher)
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('button.danger-text').trigger('click')
    const dialog = wrapper.getComponent(ConfirmDialog)
    expect(dialog.props('open')).toBe(true)
    expect(fetcher.mock.calls.some(([, options]) => options?.method === 'DELETE')).toBe(false)
    await dialog.props('onConfirm')!()
    await flushPromises()
    expect(dialog.props('open')).toBe(true)
    expect(dialog.props('error')).toBe(zh('forbiddenError'))
    expect(wrapper.text()).toContain('amy@example.com')
  })

  it('removes the contact and closes the dialog when the delete succeeds', async () => {
    vi.stubGlobal('fetch', vi.fn(async (_url: string, options?: RequestInit) => options?.method === 'DELETE' ? json({ data: { deleted: true } }) : json({ data: [contact] })))
    const wrapper = mountView()
    await flushPromises()
    await wrapper.get('button.danger-text').trigger('click')
    await wrapper.getComponent(ConfirmDialog).props('onConfirm')!()
    await flushPromises()
    expect(wrapper.getComponent(ConfirmDialog).props('open')).toBe(false)
    expect(wrapper.text()).not.toContain('amy@example.com')
  })
})
