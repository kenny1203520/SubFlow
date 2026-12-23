// @vitest-environment jsdom
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { translate } from '../i18n'
import ConfirmDialog from './ConfirmDialog.vue'
import ChatBindingsPanel from './ChatBindingsPanel.vue'

vi.mock('../stores/auth', () => ({ useAuthStore: () => ({ token: 't', logout: vi.fn() }) }))

const zh = (key: Parameters<typeof translate>[1]) => translate('zh-TW', key)
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
const binding = { id: 'b1', platform: 'line', groupId: 'g1', pushEnabled: false, createdAt: '2026-01-01T00:00:00Z' }
const mountPanel = (canManage = true) => mount(ChatBindingsPanel, { props: { groupId: 'g1', canManage }, global: { stubs: { ConfirmDialog: true } } })

afterEach(() => vi.unstubAllGlobals())

describe('ChatBindingsPanel', () => {
  it('turns push on, and restores the switch when the server refuses', async () => {
    const fetcher = vi.fn<(url: string, options?: RequestInit) => Promise<Response>>()
      .mockResolvedValueOnce(json({ data: [binding] }))
      .mockResolvedValueOnce(json({ data: { ...binding, pushEnabled: true } }))
      .mockResolvedValueOnce(json({ error: { code: 'forbidden', message: 'x' } }, 403))
    vi.stubGlobal('fetch', fetcher)
    const wrapper = mountPanel()
    await flushPromises()
    const toggle = wrapper.get('input[type="checkbox"]')
    await toggle.setValue(true)
    await flushPromises()
    expect(fetcher.mock.calls[1]![0]).toBe('/api/subflow/v1/groups/g1/chat-bindings/b1')
    expect(JSON.parse(String(fetcher.mock.calls[1]![1]!.body))).toEqual({ pushEnabled: true })
    await toggle.setValue(false)
    await flushPromises()
    expect((toggle.element as HTMLInputElement).checked).toBe(true)
    expect(wrapper.text()).toContain(zh('forbiddenError'))
  })

  it('unbinds after confirmation', async () => {
    vi.stubGlobal('fetch', vi.fn(async (_url: string, options?: RequestInit) => options?.method === 'DELETE' ? new Response(null, { status: 204 }) : json({ data: [binding] })))
    const wrapper = mountPanel()
    await flushPromises()
    await wrapper.get('button.danger-text').trigger('click')
    await wrapper.getComponent(ConfirmDialog).props('onConfirm')!()
    await flushPromises()
    expect(wrapper.text()).toContain(zh('chatNoBindings'))
  })

  it('offers no changes without the settings permission', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => json({ data: [binding] })))
    const wrapper = mountPanel(false)
    await flushPromises()
    expect(wrapper.find('button.danger-text').exists()).toBe(false)
    expect(wrapper.get('input[type="checkbox"]').attributes('disabled')).toBeDefined()
  })
})
