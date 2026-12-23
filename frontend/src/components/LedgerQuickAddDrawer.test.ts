// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { ref } from 'vue'
import { pb } from '../pocketbase'
import { useWorkspaceStore } from '../stores/workspace'
import type { Expense } from '../api/types'
import BaseCombobox from './BaseCombobox.vue'
import LedgerQuickAddDrawer from './LedgerQuickAddDrawer.vue'

vi.mock('../i18n', () => ({ useI18n: () => ({ tr: (key: string) => key, locale: ref('en'), formatDate: (value: string) => value }) }))

const expense: Expense = { id: 'expense-1', title: 'Original', category: '', amountMinor: 12300, currency: 'TWD', baseCurrency: 'TWD', baseAmountMinor: 12300, exchangeRate: '1', exchangeRateDate: '2026-10-22T00:00:00Z', rateMode: 'automatic', paidBy: 'user-1', incurredOn: '2026-10-22T00:00:00Z', notes: '', splitMode: 'equal', splits: [], createdAt: '', updatedAt: '' }

beforeEach(() => {
  setActivePinia(createPinia())
  pb.authStore.save('', { id: 'user-1', collectionId: 'users', collectionName: 'users', name: 'Test user', timezone: 'UTC', defaultCurrency: 'TWD' })
})
afterEach(() => { pb.authStore.clear(); vi.restoreAllMocks() })

async function editor() {
  const workspace = useWorkspaceStore()
  vi.spyOn(workspace, 'loadCategories').mockResolvedValue([])
  const wrapper = mount(LedgerQuickAddDrawer, {
    props: { open: false, personal: true, date: '2026-10-22', editRecord: expense, editKind: 'expense' },
    global: { stubs: { AppDrawer: { template: '<div><slot /></div>' }, CategorySelect: true, CurrencySelect: true, BaseCombobox: true, ConversionPreview: true } },
  })
  await wrapper.setProps({ open: true })
  await flushPromises()
  await wrapper.find('input[type="text"]').setValue('Updated')
  return { workspace, wrapper, save: wrapper.get('button.primary') }
}

describe('ledger saves during background reads', () => {
  it('keeps a valid edit available while a background refresh is pending', async () => {
    const { workspace, wrapper, save } = await editor()
    const update = vi.spyOn(workspace, 'updateExpense').mockResolvedValue(true)
    workspace.busy.personal = 1
    await flushPromises()
    expect(save.attributes('disabled')).toBeUndefined()
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(update).toHaveBeenCalledWith('expense-1', expect.objectContaining({ title: 'Updated', amountMinor: 12300 }))
    expect(wrapper.emitted('saved')).toHaveLength(1)
    wrapper.unmount()
  })

  it('blocks duplicate submits until its own write completes', async () => {
    const { workspace, wrapper, save } = await editor()
    let complete: ((value: boolean) => void) | undefined
    const update = vi.spyOn(workspace, 'updateExpense').mockImplementation(() => new Promise<boolean>(resolve => { complete = resolve }))
    await wrapper.get('form').trigger('submit')
    expect(save.attributes('disabled')).toBeDefined()
    await wrapper.get('form').trigger('submit')
    expect(update).toHaveBeenCalledTimes(1)
    complete?.(true)
    await flushPromises()
    expect(wrapper.emitted('saved')).toHaveLength(1)
    wrapper.unmount()
  })

  it('retains the edit and allows retry after a rejected write', async () => {
    const { workspace, wrapper, save } = await editor()
    vi.spyOn(workspace, 'updateExpense').mockResolvedValue(false)
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.emitted('saved')).toBeUndefined()
    expect(wrapper.get<HTMLInputElement>('input[type="text"]').element.value).toBe('Updated')
    expect(wrapper.get('.notice.danger').text()).not.toBe('')
    expect(save.attributes('disabled')).toBeUndefined()
    wrapper.unmount()
  })
})

describe('quick add record kinds', () => {
  it('starts a member who may only write subscriptions on the subscription form', async () => {
    const workspace = useWorkspaceStore()
    vi.spyOn(workspace, 'loadCategories').mockResolvedValue([])
    vi.spyOn(workspace, 'selectGroup').mockResolvedValue(undefined as never)
    workspace.groupPermissions = ['ledger.subscriptions.write']
    const wrapper = mount(LedgerQuickAddDrawer, {
      props: { open: false, groupId: 'group-1', date: '2026-10-22' },
      global: { stubs: { AppDrawer: { template: '<div><slot /></div>' }, CategorySelect: true, CurrencySelect: true, BaseCombobox: true, ConversionPreview: true, PayerSelect: true } },
    })
    await wrapper.setProps({ open: true })
    await flushPromises()
    const kinds = wrapper.findAll('button').filter(button => ['expense', 'income', 'subscriptions'].includes(button.text()))
    expect(kinds.map(button => [button.text(), button.classes('active'), button.attributes('disabled') !== undefined])).toEqual([['expense', false, true], ['income', false, true], ['subscriptions', true, false]])
    wrapper.unmount()
  })
})

describe('quick add shares split', () => {
  it('edits stored shares and submits whole weights', async () => {
    const workspace = useWorkspaceStore()
    vi.spyOn(workspace, 'loadCategories').mockResolvedValue([])
    vi.spyOn(workspace, 'selectGroup').mockResolvedValue(undefined as never)
    const update = vi.spyOn(workspace, 'updateExpense').mockResolvedValue(true)
    workspace.groupPermissions = ['ledger.expenses.write']
    workspace.members = [{ userId: 'user-1' }, { userId: 'user-2' }] as typeof workspace.members
    const record: Expense = { ...expense, groupId: 'group-1', splitMode: 'shares', splits: [{ userId: 'user-1', amountMinor: 4100, shares: 1 }, { userId: 'user-2', amountMinor: 8200, shares: 2 }] }
    const wrapper = mount(LedgerQuickAddDrawer, {
      props: { open: false, groupId: 'group-1', date: '2026-10-22', editRecord: record, editKind: 'expense' },
      global: { stubs: { AppDrawer: { template: '<div><slot /></div>' }, CategorySelect: true, CurrencySelect: true, BaseCombobox: true, ConversionPreview: true, PayerSelect: true } },
    })
    await wrapper.setProps({ open: true })
    await flushPromises()
    let inputs = wrapper.findAll<HTMLInputElement>('.split-member input[type="number"]')
    expect(inputs.map(input => [input.element.value, input.attributes('step'), input.attributes('min')])).toEqual([['1', '1', '1'], ['2', '1', '1']])
    // Re-picking the current mode keeps the entries; another mode clears them.
    const mode = wrapper.findAllComponents(BaseCombobox).find(box => box.attributes('label') === 'splitMode')!
    const values = () => wrapper.findAll<HTMLInputElement>('.split-member input[type="number"]').map(input => input.element.value)
    mode.vm.$emit('update:modelValue', 'shares')
    await flushPromises()
    expect(values()).toEqual(['1', '2'])
    mode.vm.$emit('update:modelValue', 'amount')
    await flushPromises()
    expect(values()).toEqual(['', ''])
    mode.vm.$emit('update:modelValue', 'shares')
    await flushPromises()
    expect(values()).toEqual(['', ''])
    await wrapper.findAll<HTMLInputElement>('.split-member input[type="number"]')[1]!.setValue('2')
    inputs = wrapper.findAll<HTMLInputElement>('.split-member input[type="number"]')
    await inputs[0].setValue('0')
    expect(wrapper.get('.split-editor .form-error').text()).toBe('splitInvalidShares')
    await inputs[0].setValue('3')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(update).toHaveBeenCalledWith('expense-1', expect.objectContaining({ splitMode: 'shares', splits: [{ userId: 'user-1', amountMinor: 0, shares: 3 }, { userId: 'user-2', amountMinor: 0, shares: 2 }] }))
    wrapper.unmount()
  })
})
