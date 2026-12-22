<script setup lang="ts">
import { computed, useId, watch } from 'vue'
import { useWorkspaceStore } from '../stores/workspace'
import { useI18n, type TranslationKey } from '../i18n'
import { splitStrategies } from '../api/splitStrategies'
import { categoryLabel } from '../category'
import { importIssueKeys } from '../imports/issues'
import { downloadImportTemplate } from '../imports/template'
import { fieldLabelKeys, useImportWizard } from '../imports/useImportWizard'
import { importFields, type ImportMember, type ImportRow } from '../imports/types'
import BaseDialog from './BaseDialog.vue'

const shownRows = 200
const statusKeys: Record<ImportRow['status'], TranslationKey> = { error: 'importStatusError', ready: 'importStatusReady', possible_duplicate: 'importStatusPossibleDuplicate', duplicate: 'importStatusDuplicate', skipped: 'importStatusSkipped' }

const props = defineProps<{ open: boolean; groupId: string }>()
const emit = defineEmits<{ close: [] }>()
const workspace = useWorkspaceStore()
const { tr } = useI18n()
const id = useId()
const { file, options, preview, result, error, busy, step, reset, choose, refresh, confirm } = useImportWizard(() => props.groupId)

watch(() => props.open, open => {
  if (!open) return
  reset()
  // Without categories the preview still works; only remapping them is unavailable.
  void workspace.loadCategories('group', props.groupId)?.catch(() => {})
}, { immediate: true })

const canAddMembers = computed(() => workspace.groupPermissions.includes('group.members.manage'))
// Problems come first so they are never cut off by the row limit.
const rows = computed(() => {
  const all = preview.value?.rows ?? []
  const rank = (row: ImportRow) => row.status === 'error' ? 0 : row.possibleDuplicate ? 1 : 2
  return [...all].sort((a, b) => rank(a) - rank(b)).slice(0, shownRows)
})
const possibleLines = computed(() => (preview.value?.rows ?? []).filter(row => row.possibleDuplicate).map(row => row.line))
const allIncluded = computed(() => possibleLines.value.every(line => options.includeRows?.includes(line)))
const issues = (row: ImportRow) => [...(row.errors ?? []), ...(row.warnings ?? [])].map(code => tr(importIssueKeys[code] ?? 'importIssueInvalidRow'))
const memberValue = (member: ImportMember) => options.members?.[member.name] ?? (member.action === 'match' ? member.userId : member.action === 'create' ? 'new' : '')
const value = (event: Event) => (event.target as HTMLSelectElement).value

function pick(event: Event) { choose((event.target as HTMLInputElement).files?.[0]) }
function setPreset(next: string) { options.preset = next === 'subflow' || next === 'generic' ? next : undefined; options.mapping = {}; if (preview.value) void refresh() }
function setColumn(field: typeof importFields[number], header: string) { options.mapping = { ...options.mapping, [field]: header }; void refresh() }
function setSplitMode(mode: string) { options.defaultSplitMode = mode as typeof options.defaultSplitMode; void refresh() }
function setMember(name: string, choice: string) { options.members = { ...options.members, [name]: choice }; void refresh() }
function setCategory(name: string, choice: string) { options.categories = { ...options.categories, [name]: choice }; void refresh() }
function include(lines: number[], on: boolean) {
  const others = (options.includeRows ?? []).filter(line => !lines.includes(line))
  options.includeRows = on ? [...others, ...lines] : others
  void refresh()
}
const checked = (event: Event) => (event.target as HTMLInputElement).checked
function close() { if (!busy.value) emit('close') }
</script>

<template>
  <BaseDialog :open="open" :dismissible="!busy" :aria-labelledby="`${id}-title`" :aria-busy="busy" @close="close">
    <section class="import-wizard">
      <header>
        <h2 :id="`${id}-title`">{{ tr(step === 'result' ? 'importDone' : 'importTitle') }}</h2>
        <button type="button" class="icon-button" :aria-label="tr('close')" :disabled="busy" @click="close">×</button>
      </header>
      <p v-if="error" class="form-error" role="alert">{{ error }}</p>

      <template v-if="step === 'result' && result">
        <p role="status">{{ tr('importResult', { expenses: result.expenses, settlements: result.settlements, members: result.membersCreated, duplicates: result.duplicates, skipped: result.skipped, possible: result.possibleDuplicates }) }}</p>
        <div class="form-actions"><button type="button" class="primary" data-initial-focus @click="close">{{ tr('close') }}</button></div>
      </template>

      <template v-else>
        <p>{{ tr('importIntro') }} {{ tr('importLimits') }}</p>
        <div class="import-grid">
          <label :for="`${id}-file`">{{ tr('importFile') }}
            <input :id="`${id}-file`" type="file" accept=".csv,text/csv" :disabled="busy" @change="pick">
          </label>
          <label :for="`${id}-preset`">{{ tr('importSource') }}
            <select :id="`${id}-preset`" :value="options.preset ?? ''" :disabled="busy" @change="setPreset(value($event))">
              <option value="">{{ tr('importSourceAuto') }}</option>
              <option value="subflow">{{ tr('importSourceSubFlow') }}</option>
              <option value="generic">{{ tr('importSourceGeneric') }}</option>
            </select>
          </label>
        </div>

        <div v-if="step === 'upload'" class="form-actions">
          <button type="button" class="ghost" @click="downloadImportTemplate">{{ tr('importDownloadTemplate') }}</button>
          <button type="button" class="primary" :disabled="!file || busy" @click="refresh">{{ busy ? tr('processing') : tr('importReadFile') }}</button>
        </div>

        <template v-else-if="preview">
          <fieldset v-if="preview.preset === 'generic'" :disabled="busy">
            <legend>{{ tr('importColumns') }}</legend>
            <p class="field-help">{{ tr('importColumnsHelp') }}</p>
            <div class="import-grid">
              <label v-for="field in importFields" :key="field" :for="`${id}-column-${field}`">{{ tr(fieldLabelKeys[field]) }}
                <select :id="`${id}-column-${field}`" :value="options.mapping?.[field] ?? ''" @change="setColumn(field, value($event))">
                  <option value="">{{ tr('importColumnNone') }}</option>
                  <option v-for="header in preview.headers.filter(Boolean)" :key="header" :value="header">{{ header }}</option>
                </select>
              </label>
              <label :for="`${id}-split`">{{ tr('importDefaultSplitMode') }}
                <select :id="`${id}-split`" :value="options.defaultSplitMode ?? 'equal'" @change="setSplitMode(value($event))">
                  <option v-for="(strategy, mode) in splitStrategies" :key="mode" :value="mode">{{ tr(strategy.labelKey) }}</option>
                </select>
              </label>
            </div>
          </fieldset>

          <fieldset v-if="preview.members.length" :disabled="busy">
            <legend>{{ tr('importMembers') }}</legend>
            <div class="import-grid">
              <label v-for="(member, index) in preview.members" :key="member.name" :for="`${id}-member-${index}`">{{ member.name }}
                <select :id="`${id}-member-${index}`" :value="memberValue(member)" @change="setMember(member.name, value($event))">
                  <option value="" disabled>{{ tr('importChooseMember') }}</option>
                  <option v-if="canAddMembers" value="new">{{ tr('importCreateMember') }}</option>
                  <option v-for="existing in workspace.members" :key="existing.userId" :value="existing.userId">{{ existing.user?.name || existing.user?.email }}</option>
                </select>
              </label>
            </div>
          </fieldset>

          <fieldset v-if="preview.categories.length" :disabled="busy">
            <legend>{{ tr('importCategories') }}</legend>
            <div class="import-grid">
              <label v-for="(category, index) in preview.categories" :key="category.name" :for="`${id}-category-${index}`">{{ category.name }}
                <select :id="`${id}-category-${index}`" :value="category.categoryId ?? ''" @change="setCategory(category.name, value($event))">
                  <option value="">{{ tr('importNoCategory') }}</option>
                  <option v-for="existing in workspace.categories" :key="existing.id" :value="existing.id">{{ categoryLabel(existing, '', tr) }}</option>
                </select>
              </label>
            </div>
          </fieldset>

          <template v-if="!preview.needsMapping">
            <h3 :id="`${id}-rows`">{{ tr('importRows') }}</h3>
            <div role="status">
              <p>{{ tr('importSummary', { expenses: preview.counts.expenses, settlements: preview.counts.settlements, members: preview.counts.newMembers }) }}</p>
              <p class="field-help">{{ tr('importSummaryExcluded', { errors: preview.counts.errors, duplicates: preview.counts.duplicates, possible: preview.counts.possibleDuplicates, skipped: preview.counts.skipped }) }}</p>
              <p v-if="preview.counts.errors" class="form-error">{{ tr('importFixErrors') }}</p>
              <p v-else-if="!preview.canCommit" class="field-help">{{ tr(preview.counts.possibleDuplicates ? 'importOnlyPossible' : 'importNothingNew') }}</p>
            </div>
            <div v-if="possibleLines.length" class="import-duplicates">
              <p class="field-help">{{ tr('importPossibleHelp') }}</p>
              <label :for="`${id}-include-all`" class="import-check">
                <input :id="`${id}-include-all`" type="checkbox" :checked="allIncluded" :disabled="busy" @change="include(possibleLines, checked($event))">
                {{ tr('importIncludeAll', { count: possibleLines.length }) }}
              </label>
            </div>
            <p v-if="preview.rows.length > rows.length" class="field-help">{{ tr('importShowingRows', { shown: rows.length, total: preview.rows.length }) }}</p>
            <div class="import-table" tabindex="0" role="region" :aria-labelledby="`${id}-rows`">
              <table>
                <thead><tr><th scope="col">{{ tr('importLine') }}</th><th scope="col">{{ tr('importStatus') }}</th><th scope="col">{{ tr('date') }}</th><th scope="col">{{ tr('item') }}</th><th scope="col">{{ tr('amount') }}</th><th scope="col">{{ tr('payer') }}</th><th scope="col">{{ tr('importIssues') }}</th></tr></thead>
                <tbody>
                  <tr v-for="row in rows" :key="row.line" :data-status="row.status">
                    <td>{{ row.line }}</td>
                    <td>
                      {{ tr(statusKeys[row.status]) }}
                      <label v-if="row.possibleDuplicate" :for="`${id}-include-${row.line}`" class="import-check">
                        <input :id="`${id}-include-${row.line}`" type="checkbox" :checked="options.includeRows?.includes(row.line)" :disabled="busy" :aria-label="tr('importIncludeLine', { line: row.line })" @change="include([row.line], checked($event))">
                        {{ tr('importInclude') }}
                      </label>
                    </td>
                    <td>{{ row.date }}</td>
                    <td>{{ row.title }}</td>
                    <td>{{ row.amount }} {{ row.currency }}</td>
                    <td>{{ row.receiver ? `${row.payer} → ${row.receiver}` : row.payer }}</td>
                    <td><span v-for="issue in issues(row)" :key="issue" class="import-issue">{{ issue }}</span></td>
                  </tr>
                </tbody>
              </table>
            </div>
          </template>

          <div class="form-actions">
            <button type="button" class="ghost" :disabled="busy" @click="reset">{{ tr('importBack') }}</button>
            <button type="button" class="primary" :disabled="busy || !preview.canCommit" @click="confirm">{{ busy ? tr('processing') : tr('importConfirm') }}</button>
          </div>
        </template>
      </template>
    </section>
  </BaseDialog>
</template>

<style scoped>
.import-wizard{display:grid;gap:14px;align-content:start;width:min(880px,100%);max-height:calc(100dvh - 40px);overflow:auto;padding:22px;border:1px solid var(--line);border-radius:18px;background:var(--surface);box-shadow:var(--shadow-lg)}
.import-wizard>header{display:flex;align-items:center;justify-content:space-between;gap:12px}
.import-wizard h2,.import-wizard h3,.import-wizard p{margin:0}
.import-wizard fieldset{min-width:0;margin:0;padding:12px;border:1px solid var(--line);border-radius:12px}
.import-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(200px,1fr));gap:12px}
.import-grid label{display:grid;gap:6px;min-width:0;overflow-wrap:anywhere}
.import-grid select,.import-grid input{width:100%;min-width:0;min-height:44px}
.import-table{max-height:320px;overflow:auto;border:1px solid var(--line);border-radius:12px}
.import-table table{width:100%;min-width:640px;border-collapse:collapse;font-size:var(--font-size-secondary)}
.import-table th,.import-table td{padding:8px 10px;border-bottom:1px solid var(--line);text-align:left;vertical-align:top}
.import-table thead th{position:sticky;top:0;background:var(--surface-soft)}
.import-table tr[data-status="error"]{background:var(--danger-soft)}
.import-issue{display:block}
.import-grid .import-check,.import-check{display:flex;align-items:center;gap:8px;min-height:44px}
.import-check input{width:20px;min-height:20px;height:20px;margin:0}
</style>
