// @vitest-environment jsdom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { reactive } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { translate } from '../i18n'

const push = vi.fn()
const workspace = reactive({ errorCode: '', localizedError: '', acceptInvitation: vi.fn(async (_token: string) => true) })
vi.mock('vue-router', () => ({ useRoute: () => ({ params: { token: 'tok-1' } }), useRouter: () => ({ push }) }))
vi.mock('../stores/workspace', () => ({ useWorkspaceStore: () => workspace }))
const { default: InviteView } = await import('./InviteView.vue')

const zh = (key: Parameters<typeof translate>[1]) => translate('zh-TW', key)
const mountView = () => mount(InviteView, { global: { stubs: { RouterLink: { template: '<a class="router-link"><slot /></a>' } } } })

beforeEach(() => { push.mockReset(); workspace.errorCode = ''; workspace.localizedError = ''; workspace.acceptInvitation.mockReset() })

describe('InviteView', () => {
  it('accepts once even when the button is pressed repeatedly', async () => {
    let resolve: (ok: boolean) => void = () => {}
    workspace.acceptInvitation.mockImplementation(() => new Promise<boolean>(done => { resolve = done }))
    const wrapper = mountView()
    const button = wrapper.get('button')
    await button.trigger('click'); await button.trigger('click')
    expect(workspace.acceptInvitation).toHaveBeenCalledTimes(1)
    expect(workspace.acceptInvitation).toHaveBeenCalledWith('tok-1')
    expect(button.attributes('disabled')).toBeDefined()
    resolve(true)
    await flushPromises()
    expect(button.text()).toBe(zh('joined'))
  })

  it.each([['not_found'], ['conflict']])('shows the invalid-or-expired state for %s', async code => {
    workspace.acceptInvitation.mockImplementation(async () => { workspace.errorCode = code; return false })
    const wrapper = mountView()
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"] h1').text()).toBe(zh('inviteInvalidTitle'))
    expect(wrapper.find('button').exists()).toBe(false)
  })

  it('explains an invitation sent to another account', async () => {
    workspace.acceptInvitation.mockImplementation(async () => { workspace.errorCode = 'forbidden'; return false })
    const wrapper = mountView()
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(wrapper.get('h1').text()).toBe(zh('inviteWrongAccountTitle'))
  })

  it('keeps the accept button for other failures and shows the localized error', async () => {
    workspace.acceptInvitation.mockImplementation(async () => { workspace.errorCode = 'network_error'; workspace.localizedError = zh('networkError'); return false })
    const wrapper = mountView()
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(wrapper.get('.form-error').text()).toBe(zh('networkError'))
    expect(wrapper.get('button').attributes('disabled')).toBeUndefined()
  })
})
