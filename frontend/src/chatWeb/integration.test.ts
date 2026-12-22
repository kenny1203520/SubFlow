// @vitest-environment jsdom
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { translate } from '../i18n'
import { auditPresentation, auditValueLabel, auditFieldValue } from '../utils/audit'
import App from '../App.vue'
import { routes } from '../router'
import type { AuditLog } from '../api/types'

const auth = { ready: false, authenticated: false, initialize: vi.fn(async () => {}), record: null, syncLocale: vi.fn() }
const setup = { ready: false, initialized: true, status: {}, refresh: vi.fn() }
const upgrade = { blocked: false, start: vi.fn(async () => {}) }
vi.mock('../stores/auth', () => ({ useAuthStore: () => auth }))
vi.mock('../stores/setup', () => ({ useSetupStore: () => setup }))
vi.mock('../stores/upgrade', () => ({ useUpgradeStore: () => upgrade }))
vi.mock('../stores/workspace', () => ({ useWorkspaceStore: () => ({}) }))
vi.mock('../pocketbase', () => ({ pb: { authStore: { isValid: false } } }))
vi.mock('../theme', () => ({ useTheme: () => ({}) }))
vi.mock('virtual:pwa-register/vue', () => ({ useRegisterSW: () => ({ needRefresh: { value: false }, offlineReady: { value: false }, updateServiceWorker: vi.fn() }) }))

afterEach(() => vi.unstubAllGlobals())

describe('chat page in the application shell', () => {
  it('opens without a login, setup check or workspace', async () => {
    const fetcher = vi.fn()
    vi.stubGlobal('fetch', fetcher)
    const router = createRouter({ history: createMemoryHistory(), routes })
    await router.push('/chat-web')
    const wrapper = mount(App, { global: { plugins: [router, createPinia()], stubs: { LanguageSwitcher: true, ThemeSwitcher: true } } })
    await flushPromises()
    expect(router.currentRoute.value.name).toBe('chat-web')
    expect(wrapper.find('.chat-web').exists()).toBe(true)
    expect(wrapper.find('.shell').exists()).toBe(false)
    for (const call of [auth.initialize, setup.refresh, upgrade.start, fetcher]) expect(call).not.toHaveBeenCalled()
  })
})

describe('chat labels', () => {
  it('labels the link notification in both languages', () => {
    expect(translate('zh-TW', 'chat_identity_linked')).toBe('聊天帳號已連結')
    expect(translate('en', 'chat_identity_linked')).toBe('Chat account linked')
  })

  it('translates chat audit actions and reasons', () => {
    const log = { action: 'chatbot.command_rejected', resource: 'chatbot', outcome: 'failure' } as AuditLog
    expect(auditPresentation(log, 'en')).toMatchObject({ action: 'Rejected a chat command', resource: 'Chat bot' })
    expect(auditFieldValue('reason', 'account_required', undefined, 'en', id => id)).toBe('Link your SubFlow account to do this.')
    expect(auditValueLabel('telegram', 'en')).toBe('telegram')
  })
})
