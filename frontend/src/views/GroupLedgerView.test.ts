// @vitest-environment jsdom
import { mount, flushPromises } from '@vue/test-utils'
import { reactive, ref } from 'vue'
import { describe, expect, it, vi } from 'vitest'

const workspace = reactive({
  groups: [{ id: 'g1', name: 'Home', timezone: 'UTC' }], groupLedger: { timezone: 'UTC', summaries: [], items: [] }, groupPermissions: [] as string[],
  expenses: [], groupIncomes: [], subscriptions: [], online: true, error: '',
  refreshGroupLedger: vi.fn(async () => {}),
})
vi.mock('vue-router', () => ({ useRoute: () => ({ params: { groupId: 'g1' }, query: { date: '2026-10-22' } }), useRouter: () => ({ replace: vi.fn(async () => {}) }) }))
vi.mock('../stores/workspace', () => ({ useWorkspaceStore: () => workspace }))
vi.mock('../i18n', () => ({ useI18n: () => ({ tr: (key: string) => key, locale: ref('en') }) }))

import GroupLedgerView from './GroupLedgerView.vue'

async function view(permissions: string[]) {
  workspace.groupPermissions = permissions
  const wrapper = mount(GroupLedgerView, { global: { stubs: { LedgerDateNav: true, LedgerQuickAddDrawer: true, AttachmentEntry: true, ConfirmDialog: true } } })
  await flushPromises()
  return wrapper
}
const addButtons = (wrapper: Awaited<ReturnType<typeof view>>) => wrapper.findAll('button').filter(button => button.text().includes('addRecord') || button.attributes('aria-label') === 'addRecord')

describe('GroupLedgerView add record', () => {
  it('hides every add control from a read-only member', async () => {
    expect(addButtons(await view(['group.view', 'ledger.expenses.read']))).toHaveLength(0)
  })

  it('offers add record to a member who may write any one kind', async () => {
    for (const permission of ['ledger.expenses.write', 'ledger.incomes.write', 'ledger.subscriptions.write']) {
      expect(addButtons(await view([permission]))).toHaveLength(2)
    }
  })
})

describe('GroupLedgerView load failure', () => {
  it('shows the error as an alert with a retry that reloads the ledger', async () => {
    workspace.refreshGroupLedger.mockRejectedValueOnce(new Error('boom'))
    const wrapper = await view([])
    const alert = wrapper.get('[role="alert"]')
    const calls = workspace.refreshGroupLedger.mock.calls.length
    await alert.get('button').trigger('click')
    await flushPromises()
    expect(workspace.refreshGroupLedger).toHaveBeenCalledTimes(calls + 1)
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })
})
