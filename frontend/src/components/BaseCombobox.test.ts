// @vitest-environment jsdom
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it } from 'vitest'
import { h } from 'vue'
import BaseCombobox from './BaseCombobox.vue'
import BaseDropdown from './BaseDropdown.vue'

let wrapper: VueWrapper | undefined
afterEach(() => { wrapper?.unmount(); wrapper = undefined })

async function openCombobox(props: Record<string, unknown> = {}) {
  wrapper = mount(BaseCombobox, { props: { modelValue: 'b', options: ['a', 'b', 'c'], label: 'Letter', allowCreate: false, ...props }, attachTo: document.body })
  await wrapper.get('.combobox-trigger').trigger('keydown', { key: 'ArrowDown' })
  await flushPromises()
  return wrapper
}
const search = () => wrapper!.get('input[role="combobox"]')
const activeLabel = () => document.getElementById(search().attributes('aria-activedescendant')!)?.textContent

describe('BaseCombobox keyboard', () => {
  it('opens from the trigger with ArrowDown into a labelled listbox with the current value active', async () => {
    await openCombobox()
    const listbox = wrapper!.get('[role="listbox"]')
    expect(search().attributes('aria-controls')).toBe(listbox.attributes('id'))
    expect(document.getElementById(listbox.attributes('aria-labelledby')!)?.textContent).toBe('Letter')
    expect(wrapper!.findAll('[role="option"]').map(option => option.attributes('aria-selected'))).toEqual(['false', 'true', 'false'])
    expect(document.activeElement).toBe(search().element)
    expect(activeLabel()).toBe('b')
  })

  it('moves the active option with arrows, Home and End and picks it with Enter', async () => {
    await openCombobox()
    for (const [key, label] of [['ArrowDown', 'c'], ['ArrowDown', 'c'], ['Home', 'a'], ['ArrowUp', 'a'], ['End', 'c'], ['ArrowUp', 'b']]) {
      await search().trigger('keydown', { key })
      expect(activeLabel()).toBe(label)
    }
    await search().trigger('keydown', { key: 'Home' })
    await search().trigger('keydown', { key: 'Enter' })
    expect(wrapper!.emitted('update:modelValue')).toEqual([['a']])
    expect(wrapper!.find('[role="listbox"]').exists()).toBe(false)
  })

  it('closes on Escape and returns focus to the trigger', async () => {
    await openCombobox()
    search().element.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(wrapper!.find('[role="listbox"]').exists()).toBe(false)
    expect(document.activeElement).toBe(wrapper!.get('.combobox-trigger').element)
  })

  it('creates the typed value on Enter when nothing is highlighted', async () => {
    await openCombobox({ allowCreate: true })
    await search().setValue('new')
    expect(search().attributes('aria-activedescendant')).toBeUndefined()
    await search().trigger('keydown', { key: 'Enter' })
    expect(wrapper!.emitted('update:modelValue')).toEqual([['new']])
  })
})

describe('BaseDropdown keyboard', () => {
  it('moves focus between panel options with the arrow keys', async () => {
    wrapper = mount(BaseDropdown, {
      props: { modelValue: true },
      slots: { default: () => ['One', 'Two', 'Three'].map(label => h('button', { type: 'button' }, label)) },
      attachTo: document.body,
    })
    await flushPromises()
    const panel = wrapper.get('.base-dropdown-panel')
    const buttons = panel.findAll('button')
    buttons[0]!.element.focus()
    await panel.trigger('keydown', { key: 'ArrowDown' })
    expect(document.activeElement).toBe(buttons[1]!.element)
    await panel.trigger('keydown', { key: 'End' })
    expect(document.activeElement).toBe(buttons[2]!.element)
    await panel.trigger('keydown', { key: 'Home' })
    expect(document.activeElement).toBe(buttons[0]!.element)
  })
})
