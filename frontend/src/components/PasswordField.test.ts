// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import PasswordField from './PasswordField.vue'
import BaseInput from './BaseInput.vue'
import { translate } from '../i18n'

describe('PasswordField', () => {
  it('toggles visibility with a pressed-state button and keeps the label association', async () => {
    const wrapper = mount(PasswordField, { props: { modelValue: 'secret-value', label: 'Password', autocomplete: 'current-password', required: true } })
    const input = wrapper.get('input')
    const toggle = wrapper.get('button.password-toggle')
    expect(input.attributes('type')).toBe('password')
    expect(input.attributes('autocomplete')).toBe('current-password')
    expect(wrapper.get('label').attributes('for')).toBe(input.attributes('id'))
    expect(toggle.attributes('aria-pressed')).toBe('false')
    expect(toggle.attributes('aria-label')).toBe(translate('zh-TW', 'showPassword'))
    await toggle.trigger('click')
    expect(input.attributes('type')).toBe('text')
    expect(toggle.attributes('aria-pressed')).toBe('true')
    expect(toggle.attributes('aria-label')).toBe(translate('zh-TW', 'hidePassword'))
  })

  it('forwards typing and disables the toggle with the field', async () => {
    const wrapper = mount(PasswordField, { props: { modelValue: '', label: 'Password', error: 'Too short' } })
    await wrapper.get('input').setValue('abc')
    expect(wrapper.emitted('update:modelValue')?.[0]).toEqual(['abc'])
    await wrapper.setProps({ disabled: true })
    expect(wrapper.get('button.password-toggle').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[role="alert"]').text()).toBe('Too short')
  })
})

describe('BaseInput', () => {
  it('uses a given id for the label and generated ids for help and error', () => {
    const wrapper = mount(BaseInput, { props: { modelValue: '', label: 'Name', id: 'profile-name', help: 'Shown to members', error: 'Required' } })
    expect(wrapper.get('label').attributes('for')).toBe('profile-name')
    expect(wrapper.get('input').attributes('aria-describedby')).toBe('profile-name-help profile-name-error')
    expect(wrapper.get('#profile-name-error').attributes('role')).toBe('alert')
  })

  it('omits aria-describedby and aria-invalid noise without help or error', () => {
    const wrapper = mount(BaseInput, { props: { modelValue: 'x', label: 'Name' } })
    expect(wrapper.get('input').attributes('aria-describedby')).toBeUndefined()
    expect(wrapper.get('input').attributes('aria-invalid')).toBe('false')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })
})
