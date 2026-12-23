// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { pb } from '../pocketbase'
import { useAuthStore } from './auth'
import { useI18n } from '../i18n'
import LanguageSwitcher from '../components/LanguageSwitcher.vue'

function validToken() {
  const payload = btoa(JSON.stringify({ exp: Math.floor(Date.now() / 1000) + 3600 })).replace(/=/g, '').replace(/\+/g, '-').replace(/\//g, '_')
  return `e30.${payload}.signature`
}
const user = (locale = '') => ({ id: 'user-1', email: 'a@example.com', collectionId: 'users', collectionName: 'users', locale })

function stubUpdate() {
  const fetcher = vi.fn(async (_url: string, options: RequestInit) => new Response(JSON.stringify({ ...user(), ...JSON.parse(String(options.body)) }), { status: 200, headers: { 'Content-Type': 'application/json' } }))
  vi.stubGlobal('fetch', fetcher)
  return fetcher
}
const localeBodies = (fetcher: ReturnType<typeof stubUpdate>) => fetcher.mock.calls.filter(([url]) => String(url).includes('/api/collections/users/records/user-1')).map(([, options]) => JSON.parse(String(options.body)))

beforeEach(() => {
  pb.authStore.clear()
  setActivePinia(createPinia())
  useI18n().setLocale('en')
})
afterEach(() => { vi.unstubAllGlobals(); useI18n().setLocale('zh-TW') })

describe('profile locale sync', () => {
  it('writes the interface language once on sign-in when the stored value is empty', async () => {
    const fetcher = stubUpdate()
    const auth = useAuthStore()
    pb.authStore.save(validToken(), user(''))
    await flushPromises()
    expect(localeBodies(fetcher)).toEqual([{ locale: 'en' }])
    expect(auth.record?.locale).toBe('en')
  })

  it('does not write when the stored value already matches', async () => {
    const fetcher = stubUpdate()
    pb.authStore.save(validToken(), user('en'))
    useAuthStore()
    await flushPromises()
    expect(localeBodies(fetcher)).toEqual([])
  })

  it('sends the new language when the user switches it', async () => {
    pb.authStore.save(validToken(), user('en'))
    const fetcher = stubUpdate()
    const wrapper = mount(LanguageSwitcher, { attachTo: document.body })
    await flushPromises()
    await wrapper.find('button.language-trigger').trigger('click')
    const option = [...document.body.querySelectorAll<HTMLButtonElement>('.language-modal button')].find(button => button.textContent?.includes('中文'))
    option?.click()
    await flushPromises()
    expect(localeBodies(fetcher)).toEqual([{ locale: 'zh-TW' }])
    wrapper.unmount()
  })

  it('opens the language picker as a labelled modal that Escape closes back to the trigger', async () => {
    const wrapper = mount(LanguageSwitcher, { attachTo: document.body })
    const trigger = wrapper.find<HTMLButtonElement>('button.language-trigger').element
    trigger.focus()
    await wrapper.find('button.language-trigger').trigger('click')
    await flushPromises()
    const dialog = document.body.querySelector('dialog')!
    expect(document.getElementById(dialog.getAttribute('aria-labelledby')!)?.textContent).toBe(useI18n().t.value.chooseLanguage)
    expect(document.activeElement).toBe(dialog.querySelector('input'))
    dialog.dispatchEvent(new Event('cancel', { cancelable: true }))
    await flushPromises()
    expect(document.body.querySelector('dialog')).toBeNull()
    expect(document.activeElement).toBe(trigger)
    wrapper.unmount()
  })

  it('does nothing while signed out and survives a failed update', async () => {
    const fetcher = vi.fn().mockRejectedValue(new TypeError('offline'))
    vi.stubGlobal('fetch', fetcher)
    const auth = useAuthStore()
    await expect(auth.syncLocale('zh-TW')).resolves.toBe(false)
    expect(fetcher).not.toHaveBeenCalled()
    pb.authStore.save(validToken(), user('en'))
    await expect(auth.syncLocale('zh-TW')).resolves.toBe(false)
  })
})
