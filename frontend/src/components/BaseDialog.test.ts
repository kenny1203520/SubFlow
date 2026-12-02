// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, h, ref } from 'vue'
import BaseDialog from './BaseDialog.vue'
import SourceDialog from './SourceDialog.vue'
import TimezoneMismatchDialog from './TimezoneMismatchDialog.vue'

let wrapper: VueWrapper | undefined
afterEach(() => { wrapper?.unmount(); wrapper = undefined; document.body.innerHTML = '' })
const dialog = () => document.body.querySelector('dialog')
const escape = () => dialog()!.dispatchEvent(new Event('cancel', { cancelable: true }))

const Host = defineComponent({
  props: { dismissible: { type: Boolean, default: true } },
  setup(props) {
    const open = ref(false)
    return () => [
      h('button', { id: 'trigger', onClick: () => { open.value = true } }, 'Open'),
      h(BaseDialog, { open: open.value, dismissible: props.dismissible, 'aria-labelledby': 'title', onClose: () => { open.value = false } }, () => [h('h2', { id: 'title' }, 'Title'), h('input', { 'data-initial-focus': true })]),
    ]
  },
})

async function openFromTrigger(props: Record<string, unknown> = {}) {
  wrapper = mount(Host, { props, attachTo: document.body })
  const trigger = document.getElementById('trigger') as HTMLButtonElement
  trigger.focus(); trigger.click()
  await flushPromises()
  return trigger
}

describe('BaseDialog', () => {
  it('opens as a labelled modal and focuses its data-initial-focus control', async () => {
    await openFromTrigger()
    expect(dialog()?.hasAttribute('open')).toBe(true)
    expect(dialog()?.getAttribute('aria-modal')).toBe('true')
    expect(document.getElementById(dialog()!.getAttribute('aria-labelledby')!)?.textContent).toBe('Title')
    expect(document.activeElement).toBe(dialog()!.querySelector('input'))
  })

  it('closes on Escape and returns focus to the trigger', async () => {
    const trigger = await openFromTrigger()
    escape()
    await flushPromises()
    expect(dialog()).toBeNull()
    expect(document.activeElement).toBe(trigger)
  })

  it('closes on a backdrop click but not a click inside', async () => {
    await openFromTrigger()
    dialog()!.querySelector('h2')!.click()
    await flushPromises()
    expect(dialog()).not.toBeNull()
    dialog()!.click()
    await flushPromises()
    expect(dialog()).toBeNull()
  })

  it('stays open on Escape while it is not dismissible', async () => {
    await openFromTrigger({ dismissible: false })
    escape()
    await flushPromises()
    expect(dialog()).not.toBeNull()
  })
})

describe('dialogs built on BaseDialog', () => {
  it('names the source dialog by its heading and closes it on Escape', async () => {
    wrapper = mount(SourceDialog, { props: { open: true, kind: 'expenses', currency: 'TWD' }, attachTo: document.body, global: { stubs: { RouterLink: true } } })
    await flushPromises()
    expect(document.getElementById(dialog()!.getAttribute('aria-labelledby')!)?.tagName).toBe('H2')
    escape()
    expect(wrapper.emitted('close')).toHaveLength(1)
  })

  it('makes the timezone mismatch an alert dialog that defers on Escape', async () => {
    wrapper = mount(TimezoneMismatchDialog, { props: { open: true, savedTimezone: 'UTC', currentTimezone: 'Asia/Taipei' }, attachTo: document.body })
    await flushPromises()
    expect(dialog()?.getAttribute('role')).toBe('alertdialog')
    expect(document.getElementById(dialog()!.getAttribute('aria-describedby')!)?.textContent).toContain('UTC')
    escape()
    expect(wrapper.emitted('later')).toHaveLength(1)
    expect(wrapper.emitted('update')).toBeUndefined()
  })
})
