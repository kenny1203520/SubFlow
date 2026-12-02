// @vitest-environment jsdom
import { beforeEach, describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import ToastContainer from './ToastContainer.vue'
import BaseInput from './BaseInput.vue'
import { useToastStore } from '../stores/toast'

beforeEach(() => setActivePinia(createPinia()))

describe('error announcements', () => {
  it('announces error toasts assertively and other toasts politely', async () => {
    const wrapper = mount(ToastContainer, { attachTo: document.body })
    const toast = useToastStore()
    toast.push('error', 'Failed')
    toast.push('success', 'Saved')
    await nextTick()
    const roles = [...document.body.querySelectorAll('.toast')].map(item => [item.textContent?.replace('×', ''), item.getAttribute('role')])
    expect(roles).toEqual([['Failed', 'alert'], ['Saved', 'status']])
    wrapper.unmount()
  })

  it('announces a BaseInput error as an alert tied to the input', () => {
    const wrapper = mount(BaseInput, { props: { modelValue: '', label: 'Name', error: 'Required' } })
    const error = wrapper.get('.base-input-error')
    expect(error.attributes('role')).toBe('alert')
    expect(wrapper.get('input').attributes('aria-describedby')).toContain(error.attributes('id'))
  })
})
