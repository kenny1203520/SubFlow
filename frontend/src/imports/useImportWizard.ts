import { computed, reactive, ref } from 'vue'
import { useWorkspaceStore } from '../stores/workspace'
import { useI18n, type TranslationKey } from '../i18n'
import { localizeError } from '../api/errorMessage'
import { guessMapping } from './template'
import { importFields, requiredImportFields, type ImportField, type ImportOptions, type ImportPreview, type ImportResult } from './types'

export const fieldLabelKeys: Readonly<Record<ImportField, TranslationKey>> = {
  date: 'importFieldDate', title: 'importFieldTitle', amount: 'importFieldAmount', currency: 'importFieldCurrency', payer: 'importFieldPayer',
  participants: 'importFieldParticipants', splitMode: 'importFieldSplitMode', exchangeRate: 'importFieldExchangeRate', category: 'importFieldCategory', notes: 'importFieldNotes',
}

/** State of one import: pick a file, adjust the preview, confirm. */
export function useImportWizard(groupId: () => string) {
  const workspace = useWorkspaceStore()
  const { tr } = useI18n()
  const file = ref<File>()
  const options = reactive<ImportOptions>({ mapping: {}, members: {}, categories: {}, includeRows: [] })
  const preview = ref<ImportPreview>()
  const result = ref<ImportResult>()
  const error = ref('')
  const busy = ref(false)
  let request = 0

  const step = computed(() => result.value ? 'result' : preview.value ? 'preview' : 'upload')

  function reset() {
    request++
    file.value = undefined
    preview.value = undefined
    result.value = undefined
    error.value = ''
    busy.value = false
    Object.assign(options, { preset: undefined, mapping: {}, members: {}, categories: {}, includeRows: [], defaultSplitMode: undefined, fileHash: undefined })
  }

  function choose(next?: File) {
    const preset = options.preset
    reset()
    options.preset = preset
    file.value = next
  }

  async function refresh(): Promise<void> {
    if (!file.value) return
    const current = ++request
    busy.value = true
    error.value = ''
    try {
      const value = await workspace.previewImport(groupId(), file.value, options)
      if (current !== request) return
      preview.value = value
      if (value.needsMapping && !Object.keys(options.mapping ?? {}).length) {
        const labels = Object.fromEntries(importFields.map(field => [field, tr(fieldLabelKeys[field])])) as Record<ImportField, string>
        options.mapping = guessMapping(value.headers, labels)
        if (requiredImportFields.every(field => options.mapping?.[field])) return await refresh()
      }
    } catch (reason) {
      if (current !== request) return
      preview.value = undefined
      error.value = localizeError(reason, tr)
    } finally {
      if (current === request) busy.value = false
    }
  }

  async function confirm() {
    if (!file.value || !preview.value?.canCommit || busy.value) return
    busy.value = true
    error.value = ''
    try {
      result.value = await workspace.commitImport(groupId(), file.value, { ...options, fileHash: preview.value.fileHash })
    } catch (reason) {
      error.value = localizeError(reason, tr)
    } finally {
      busy.value = false
    }
  }

  return { file, options, preview, result, error, busy, step, reset, choose, refresh, confirm }
}
