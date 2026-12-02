// @vitest-environment jsdom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { reactive } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { ApiError } from '../api/client'
import { translate } from '../i18n'
import type { AccessRole } from '../api/types'

const role: AccessRole = { id: 'r1', scope: 'group', groupId: 'g1', name: 'Viewer', category: '', key: 'viewer', permissions: ['group.view'], protected: false, createdAt: '', updatedAt: '' }
const workspace = reactive({
  online: true,
  groupRoles: [] as AccessRole[],
  groupPermissions: ['group.roles.manage'],
  loadGroupRoles: vi.fn(async () => {}),
  createGroupRole: vi.fn(async (_input: unknown) => {}),
  updateGroupRole: vi.fn(async (_id: string, _input: unknown) => {}),
  deleteGroupRole: vi.fn(async (_id: string) => {}),
})
vi.mock('../stores/workspace', () => ({ useWorkspaceStore: () => workspace }))
const { default: GroupRolesView } = await import('./GroupRolesView.vue')
const zh = (key: Parameters<typeof translate>[1]) => translate('zh-TW', key)

beforeEach(() => {
  workspace.groupRoles = [role]
  for (const fn of [workspace.loadGroupRoles, workspace.createGroupRole, workspace.updateGroupRole, workspace.deleteGroupRole]) fn.mockReset()
})

describe('GroupRolesView', () => {
  it('shows a retryable error when roles fail to load', async () => {
    workspace.groupRoles = []
    workspace.loadGroupRoles.mockRejectedValueOnce(new ApiError(503, 'audit_unavailable', 'x'))
    const wrapper = mount(GroupRolesView, { attachTo: document.body })
    await flushPromises()
    expect(wrapper.get('.role-load-error').text()).toContain(zh('errorAuditUnavailable'))
    expect(wrapper.find('.empty-inline').exists()).toBe(false)
    await wrapper.get('.role-load-error button').trigger('click')
    await flushPromises()
    expect(workspace.loadGroupRoles).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  it('focuses the name field on open and refuses an empty name with a message', async () => {
    const wrapper = mount(GroupRolesView, { attachTo: document.body })
    await flushPromises()
    await wrapper.get('.page-heading button.primary').trigger('click')
    await flushPromises()
    const name = wrapper.get('.role-editor input')
    expect(document.activeElement).toBe(name.element)
    await wrapper.get('.role-editor .form-actions .primary').trigger('click')
    expect(workspace.createGroupRole).not.toHaveBeenCalled()
    expect(wrapper.get('.role-editor [role="alert"]').text()).toBe(zh('roleNameRequired'))
    wrapper.unmount()
  })

  it('keeps the editor and the edits when saving fails', async () => {
    workspace.updateGroupRole.mockRejectedValueOnce(new ApiError(409, 'conflict', 'x'))
    const wrapper = mount(GroupRolesView, { attachTo: document.body })
    await flushPromises()
    await wrapper.findAll('.role-row button.ghost')[0]!.trigger('click')
    await flushPromises()
    await wrapper.get('.role-editor input').setValue('Reader')
    await wrapper.get('.role-editor .form-actions .primary').trigger('click')
    await flushPromises()
    expect(workspace.updateGroupRole).toHaveBeenCalledWith('r1', expect.objectContaining({ name: 'Reader' }))
    expect(wrapper.find('.role-editor').exists()).toBe(true)
    expect((wrapper.get('.role-editor input').element as HTMLInputElement).value).toBe('Reader')
    expect(wrapper.get('.role-editor p.form-error').text()).toBe(zh('conflict'))
    workspace.updateGroupRole.mockResolvedValueOnce(undefined)
    await wrapper.get('.role-editor .form-actions .primary').trigger('click')
    await flushPromises()
    expect(wrapper.find('.role-editor').exists()).toBe(false)
    wrapper.unmount()
  })
})
