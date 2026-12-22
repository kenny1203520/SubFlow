// @vitest-environment jsdom
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { translate } from '../i18n'
import ChatPlatformsAdmin from './ChatPlatformsAdmin.vue'

vi.mock('../stores/auth', () => ({ useAuthStore: () => ({ token: 't', logout: vi.fn() }) }))

const zh = (key: Parameters<typeof translate>[1], values?: Record<string, string>) => translate('zh-TW', key, values)
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
const platform = {
  platform: 'telegram', enabled: false, webhookPath: '/api/subflow/v1/chat/webhooks/telegram',
  fields: [{ key: 'botToken', secret: true, required: true }, { key: 'botUsername', secret: false, required: false }, { key: 'custom', secret: false, required: false }],
  settings: { botUsername: 'subflow_bot' }, secretsSet: { botToken: true },
}

afterEach(() => vi.unstubAllGlobals())

describe('ChatPlatformsAdmin', () => {
  it('handles a build with no platforms', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => json({ data: [] })))
    const wrapper = mount(ChatPlatformsAdmin)
    await flushPromises()
    expect(wrapper.text()).toContain(zh('chatNoPlatforms'))
  })

  it('renders the server fields and webhook URL, and sends no secret left empty', async () => {
    const fetcher = vi.fn(async (_url: string, options?: RequestInit) => options?.method === 'PUT' ? json({ data: { ...platform, enabled: true } }) : json({ data: [platform] }))
    vi.stubGlobal('fetch', fetcher)
    const wrapper = mount(ChatPlatformsAdmin)
    await flushPromises()
    const inputs = wrapper.findAll('input').map(input => input.element as HTMLInputElement)
    expect(inputs.some(input => input.value === `${window.location.origin}/api/subflow/v1/chat/webhooks/telegram`)).toBe(true)
    expect((wrapper.get('input[type="password"]').element as HTMLInputElement).value).toBe('')
    expect(wrapper.text()).toContain(zh('chatSecretStored'))
    expect(wrapper.text()).toContain('custom')
    await wrapper.get('input[type="checkbox"]').setValue(true)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    const [url, options] = fetcher.mock.calls.at(-1)!
    expect(url).toBe('/api/subflow/v1/system/chatbot/platforms/telegram')
    expect(JSON.parse(String(options!.body))).toEqual({ enabled: true, secrets: {}, settings: { botUsername: 'subflow_bot', custom: '' } })
    expect(wrapper.text()).toContain(zh('saved'))

    await wrapper.get('input[type="password"]').setValue('new-token')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(JSON.parse(String(fetcher.mock.calls.at(-1)![1]!.body)).secrets).toEqual({ botToken: 'new-token' })
    expect((wrapper.get('input[type="password"]').element as HTMLInputElement).value).toBe('')
  })

  it('asks for a required value that was never stored before enabling', async () => {
    const fetcher = vi.fn(async () => json({ data: [{ ...platform, secretsSet: {} }] }))
    vi.stubGlobal('fetch', fetcher)
    const wrapper = mount(ChatPlatformsAdmin)
    await flushPromises()
    await wrapper.get('input[type="checkbox"]').setValue(true)
    await wrapper.get('form').trigger('submit')
    expect(wrapper.get('[role="alert"]').text()).toBe(zh('chatSecretRequired', { field: zh('chatFieldBotToken') }))
    expect(fetcher).toHaveBeenCalledTimes(1)
  })
})
