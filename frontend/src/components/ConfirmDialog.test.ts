// @vitest-environment jsdom
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import ConfirmDialog from './ConfirmDialog.vue'

beforeAll(() => {
  // jsdom may lack the modal API; the component only needs it to exist.
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) { this.setAttribute('open', '') }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) { this.removeAttribute('open') }
})
let wrapper: VueWrapper | undefined
afterEach(() => { wrapper?.unmount(); wrapper = undefined; document.body.innerHTML = '' })

const buttons = () => [...document.body.querySelectorAll<HTMLButtonElement>('dialog button')]
const dialog = () => document.body.querySelector('dialog')!

describe('ConfirmDialog', () => {
  it('is named by its title, described by its description and focuses Cancel for a destructive action', async () => {
    wrapper = mount(ConfirmDialog, { props: { open: true, title: 'Delete Rent?', description: 'This cannot be undone.', danger: true }, attachTo: document.body })
    await flushPromises()
    const titleId = dialog().getAttribute('aria-labelledby')!
    expect(document.getElementById(titleId)?.textContent).toBe('Delete Rent?')
    expect(document.getElementById(dialog().getAttribute('aria-describedby')!)?.textContent).toBe('This cannot be undone.')
    expect(dialog().querySelector('[role]')).toBeNull()
    expect(document.activeElement).toBe(buttons()[0])
  })

  it('runs the confirm handler once while it is pending and blocks cancel meanwhile', async () => {
    let finish: () => void = () => {}
    const onConfirm = vi.fn(() => new Promise<void>(resolve => { finish = resolve }))
    const onCancel = vi.fn()
    wrapper = mount(ConfirmDialog, { props: { open: true, title: 'Delete?', danger: true, onConfirm, onCancel }, attachTo: document.body })
    await flushPromises()
    const [cancel, confirm] = buttons()
    confirm!.click(); confirm!.click()
    await flushPromises()
    expect(onConfirm).toHaveBeenCalledTimes(1)
    expect(confirm!.disabled).toBe(true)
    expect(cancel!.disabled).toBe(true)
    dialog().dispatchEvent(new Event('cancel', { cancelable: true }))
    expect(onCancel).not.toHaveBeenCalled()
    finish()
    await flushPromises()
    expect(confirm!.disabled).toBe(false)
    cancel!.click()
    expect(onCancel).toHaveBeenCalledTimes(1)
  })

  it('shows an error as an alert and honours a custom confirm label', async () => {
    wrapper = mount(ConfirmDialog, { props: { open: true, title: 'Regenerate?', confirmLabel: 'Regenerate', error: 'Failed' }, attachTo: document.body })
    await flushPromises()
    expect(dialog().querySelector('[role="alert"]')?.textContent).toBe('Failed')
    expect(buttons()[1]!.textContent).toBe('Regenerate')
  })
})
