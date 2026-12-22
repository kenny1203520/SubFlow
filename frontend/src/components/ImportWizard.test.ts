// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import ImportWizard from './ImportWizard.vue'
import { ApiError } from '../api/client'
import { useWorkspaceStore } from '../stores/workspace'
import { guessMapping, importTemplate } from '../imports/template'
import { importFields, type ImportField, type ImportPreview } from '../imports/types'
import { locale } from '../i18n'

const preview = (overrides: Partial<ImportPreview> = {}): ImportPreview => ({
  preset: 'generic', fileHash: 'hash', headers: [...importFields], needsMapping: false,
  rows: [{ line: 2, kind: 'expense', status: 'ready', date: '2026-08-01', title: 'Lunch', amount: '100', currency: 'TWD', payer: 'Carol' }],
  members: [{ name: 'Carol', action: 'create' }], categories: [],
  counts: { rows: 1, expenses: 1, settlements: 0, errors: 0, duplicates: 0, skipped: 0, newMembers: 1, possibleDuplicates: 0, includedDuplicates: 0 }, canCommit: true,
  ...overrides,
})

let wrapper: VueWrapper | undefined
beforeEach(() => { setActivePinia(createPinia()); locale.value = 'en' })
afterEach(() => { wrapper?.unmount(); wrapper = undefined; document.body.innerHTML = '' })

const dialog = () => document.body.querySelector('dialog')!
const button = (label: string) => [...dialog().querySelectorAll('button')].find(item => item.textContent?.trim() === label)!

async function open() {
  const workspace = useWorkspaceStore()
  vi.spyOn(workspace, 'loadCategories').mockResolvedValue(undefined as never)
  wrapper = mount(ImportWizard, { props: { open: true, groupId: 'group-1' }, attachTo: document.body })
  await flushPromises()
  return workspace
}

async function chooseFile() {
  const input = dialog().querySelector<HTMLInputElement>('input[type="file"]')!
  Object.defineProperty(input, 'files', { configurable: true, value: [new File(['date,title,amount'], 'a.csv', { type: 'text/csv' })] })
  input.dispatchEvent(new Event('change'))
  await flushPromises()
  button('Read and preview').click()
  await flushPromises()
}

describe('ImportWizard', () => {
  it('matches columns by name, then confirms with the previewed file hash', async () => {
    const workspace = await open()
    const previewImport = vi.spyOn(workspace, 'previewImport')
      .mockResolvedValueOnce(preview({ needsMapping: true, rows: [], canCommit: false }))
      .mockResolvedValue(preview())
    const commitImport = vi.spyOn(workspace, 'commitImport').mockResolvedValue({ expenses: 1, settlements: 0, membersCreated: 1, duplicates: 0, skipped: 0, possibleDuplicates: 0 })
    await chooseFile()
    expect(previewImport).toHaveBeenCalledTimes(2)
    expect(previewImport.mock.calls[1]![2].mapping).toMatchObject({ date: 'date', title: 'title', amount: 'amount' })
    expect(dialog().textContent).toContain('1 expenses, 0 repayments, 1 new members')
    button('Confirm import').click()
    await flushPromises()
    expect(commitImport.mock.calls[0]![2].fileHash).toBe('hash')
    expect(dialog().textContent).toContain('Added 1 expenses')
  })

  it('shows row problems in words and blocks confirming', async () => {
    const workspace = await open()
    const value = preview({ canCommit: false })
    value.rows[0] = { ...value.rows[0]!, status: 'error', errors: ['split_total_mismatch'] }
    value.counts = { ...value.counts, expenses: 0, errors: 1 }
    vi.spyOn(workspace, 'previewImport').mockResolvedValue(value)
    await chooseFile()
    expect(dialog().textContent).toContain('The split does not add up to the total (or 100%)')
    expect(button('Confirm import').disabled).toBe(true)
  })

  it('leaves possible duplicates out until the user includes them', async () => {
    const workspace = await open()
    const value = preview({ canCommit: false })
    value.rows[0] = { ...value.rows[0]!, status: 'possible_duplicate', possibleDuplicate: true, warnings: ['possible_duplicate'] }
    value.counts = { ...value.counts, expenses: 0, possibleDuplicates: 1 }
    const previewImport = vi.spyOn(workspace, 'previewImport').mockResolvedValueOnce(value).mockResolvedValue(preview())
    await chooseFile()
    expect(dialog().textContent).toContain('The ledger already has a matching record')
    expect(button('Confirm import').disabled).toBe(true)
    const box = dialog().querySelector<HTMLInputElement>('input[aria-label="Import line 2 anyway"]')!
    expect(box.checked).toBe(false)
    box.click()
    await flushPromises()
    expect(previewImport.mock.calls[1]![2].includeRows).toEqual([2])
    expect(button('Confirm import').disabled).toBe(false)
  })

  it('translates a rejected file', async () => {
    const workspace = await open()
    vi.spyOn(workspace, 'previewImport').mockRejectedValue(new ApiError(422, 'import_not_utf8', 'raw server text'))
    await chooseFile()
    expect(dialog().querySelector('[role="alert"]')?.textContent).toContain('CSV UTF-8')
    expect(dialog().textContent).not.toContain('raw server text')
  })
})

describe('import template', () => {
  it('has a byte order mark and headers that map themselves', () => {
    const text = importTemplate('2026-08-01')
    expect(text.startsWith('\uFEFFdate,title,amount')).toBe(true)
    const headers = text.slice(1).split('\r\n')[0]!.split(',')
    const labels = Object.fromEntries(importFields.map(field => [field, field])) as Record<ImportField, string>
    expect(guessMapping(headers, labels)).toEqual(Object.fromEntries(importFields.map(field => [field, field])))
  })
})
