<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch , useId} from 'vue'
import { useRoute } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { useWorkspaceStore } from '../stores/workspace'
import MoneyValue from '../components/MoneyValue.vue'
import EmptyState from '../components/EmptyState.vue'
import AppDrawer from '../components/AppDrawer.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import PersonalLedgerNav from '../components/PersonalLedgerNav.vue'
import SyncBadge from '../components/SyncBadge.vue'
import CurrencySelect from '../components/CurrencySelect.vue'
import CategorySelect from '../components/CategorySelect.vue'
import PayerSelect from '../components/PayerSelect.vue'
import ConversionPreview from '../components/ConversionPreview.vue'
import SourceDialog from '../components/SourceDialog.vue'
import AttachmentPanel from '../components/AttachmentPanel.vue'
import AttachmentDraftField from '../components/AttachmentDraftField.vue'
import AttachmentEntry from '../components/AttachmentEntry.vue'
import Pagination from '../components/Pagination.vue'
import ImportWizard from '../components/ImportWizard.vue'
import PageSizeSelect from '../components/PageSizeSelect.vue'
import type { Currency, Expense, ExpenseSplit, SplitMode } from '../api/types'
import { amountStep, majorToMinor, minorToInput } from '../api/money'
import { buildSplits, splitError, splitStrategies, splitValues } from '../api/splitStrategies'
import { useI18n } from '../i18n'
import { timezoneLabel } from '../timezone'
import { categoryGlyph, categoryLabel } from '../category'
import { fromDateInput, toDateInput, todayInput } from '../dateInput'
import { defaultPageSize } from '../pageSize'

const a11yId = useId()

const workspace=useWorkspaceStore(),auth=useAuthStore(),route=useRoute(),{tr,formatDate}=useI18n()
// A bound temp member has already been superseded by the real account that
// joined, so new records should use that real member instead — but keep
// showing bound placeholders everywhere history is displayed (member.user
// still resolves their name), just not as a choice for new participation.
const selectableMembers=computed(()=>workspace.members.filter(m=>!(m.user?.placeholder&&m.user?.linkedUserId)))
function viewerTimezone(){return auth.record?.timezone||Intl.DateTimeFormat().resolvedOptions().timeZone||'UTC'}
const personal=computed(()=>route.name==='personal-expenses')
const canWrite=computed(()=>personal.value||workspace.groupPermissions.includes('ledger.expenses.write'))
const canDelete=computed(()=>personal.value||workspace.groupPermissions.includes('ledger.expenses.delete'))
function canEditItem(item:Expense){return personal.value?!item.groupId:canWrite.value}
function canDeleteItem(item:Expense){return personal.value?!item.groupId:canDelete.value}
const canExport=computed(()=>personal.value||['group.view','ledger.expenses.read','ledger.subscriptions.read','ledger.settlements.read'].every(permission=>workspace.groupPermissions.includes(permission)))
const list=computed(()=>personal.value?workspace.personalExpenses:workspace.expenses)
const hasUnsynced=computed(()=>list.value.some(item=>item.pendingSync||item.syncError))
const listMeta=computed(()=>personal.value?workspace.personalExpensesMeta:workspace.expensesMeta)
const perPage=ref(defaultPageSize.value)
function goToPage(page:number){ void (personal.value?workspace.loadPersonalExpensesPage(page,perPage.value):workspace.loadExpensesPage(page,perPage.value)) }
function changePageSize(value:number){ perPage.value=value; goToPage(1) }
async function reloadCurrentPage(page:number){
  if(personal.value) await workspace.loadPersonalExpensesPage(page,perPage.value)
  else await workspace.loadExpensesPage(page,perPage.value)
  if(listMeta.value.totalPages&&listMeta.value.page>listMeta.value.totalPages){
    if(personal.value) await workspace.loadPersonalExpensesPage(listMeta.value.totalPages,perPage.value)
    else await workspace.loadExpensesPage(listMeta.value.totalPages,perPage.value)
  }
}
const open=ref(false),editingId=ref(''),pendingDelete=ref<Expense>(),sourceItem=ref<Expense>(),formError=ref(''),rateValid=ref(true),exportError=ref(''),exporting=ref(false),pendingFiles=ref<File[]>([])
const form=reactive({title:'',category:'',categoryId:'',amount:'',currency:'TWD' as Currency,rateMode:'automatic' as 'automatic'|'manual',exchangeRate:'',paidBy:'',incurredOn:todayInput(viewerTimezone()),notes:'',splitMode:'equal' as SplitMode,participants:{} as Record<string,boolean>,values:{} as Record<string,string>})
// See SubscriptionsView.vue: only send incurredOn back when the user actually
// touched the date input, so an untouched value keeps its exact stored
// instant instead of a same-day-but-shifted reconstruction.
const incurredOnTouched=ref(false)
const editing=computed(()=>list.value.find(item=>item.id===editingId.value))
const sourceGroup=computed(()=>workspace.groups.find(group=>group.id===editing.value?.groupId))
const currency=computed(()=>form.currency||workspace.currentGroup?.currency||'TWD')
const reportingCurrency=computed(()=>sourceGroup.value?.currency||(!personal.value?workspace.currentGroup?.currency:currency.value)||currency.value)
const participants=computed(()=>workspace.members.filter(member=>form.participants[member.userId]))
const expenseMinor=computed(()=>majorToMinor(form.amount||'0',currency.value))
// A true personal (groupless) expense has no split editor at all (see the
// v-if below), so form.participants is never populated for one — it must
// always be considered valid rather than falling into the "needs at least
// one participant" branch below, or the create/save button stays disabled
// forever.
const splitProblem = computed(() => personal.value && !editing.value?.groupId ? null : splitError(form.splitMode, participants.value.map(member => member.userId), form.values, expenseMinor.value, currency.value, form.paidBy||auth.record?.id||''))
const splitValid = computed(() => splitProblem.value === null)
watch([currency,reportingCurrency],([from,to])=>{if(from===to){form.rateMode='automatic';form.exchangeRate=''}})

function cancelExpense(){open.value=false;pendingFiles.value=[]}
function reset(){editingId.value='';pendingFiles.value=[];formError.value='';rateValid.value=true;incurredOnTouched.value=false;Object.assign(form,{title:'',category:'',categoryId:'',amount:'',currency:workspace.currentGroup?.currency||auth.record?.defaultCurrency||'TWD',rateMode:'automatic',exchangeRate:'',paidBy:auth.record?.id||'',incurredOn:todayInput(viewerTimezone()),notes:'',splitMode:'equal',participants:{},values:{}})}
async function loadFormCategories(){try{await workspace.loadCategories(personal.value&&!editing.value?.groupId?'personal':'group',editing.value?.groupId||workspace.currentGroupId)}catch{formError.value=workspace.localizedError||tr('requestFailed')}}
async function create(){if(!canWrite.value)return;reset();if(!personal.value)selectableMembers.value.forEach(m=>{form.participants[m.userId]=true});open.value=true;await loadFormCategories()}
async function edit(item:Expense){if(!canWrite.value)return;reset();editingId.value=item.id;if(item.groupId&&workspace.currentGroupId!==item.groupId)await workspace.selectGroup(item.groupId);const selected=item.splits?.map(split=>split.userId)||workspace.members.map(m=>m.userId);Object.assign(form,{title:item.title,category:item.category,categoryId:item.categoryId||'',amount:minorToInput(item.amountMinor,item.currency),currency:item.currency||'TWD',rateMode:item.rateMode||'automatic',exchangeRate:item.exchangeRate||'',paidBy:item.paidBy,incurredOn:toDateInput(item.incurredOn,viewerTimezone()),notes:item.notes,splitMode:item.splitMode||'equal',participants:Object.fromEntries(selected.map(id=>[id,true])),values:splitValues(item.splitMode||'equal',item.splits,item.currency)});open.value=true;await loadFormCategories()}
async function addCategory(name:string,icon='tag'){try{const value=await workspace.createCategory(personal.value&&!editing.value?.groupId?'personal':'group',name,editing.value?.groupId||workspace.currentGroupId,icon);form.categoryId=value.id}catch{formError.value=workspace.localizedError||tr('requestFailed')}}
function canonicalSplits(): ExpenseSplit[] { return buildSplits(form.splitMode, participants.value.map(member => member.userId), form.values, currency.value) }
async function submit(){
  if(!splitValid.value||!rateValid.value)return
  const page=listMeta.value.page
  const incurredOn=fromDateInput(form.incurredOn,viewerTimezone())
  const input={title:form.title,category:form.category||'',categoryId:form.categoryId,amountMinor:expenseMinor.value,currency:currency.value,rateMode:form.rateMode,exchangeRate:form.exchangeRate,paidBy:form.paidBy||auth.record?.id||'',...(!editingId.value||incurredOnTouched.value?{incurredOn}:{}),notes:form.notes,splitMode:form.splitMode,splits:personal.value&&!editing.value?.groupId?undefined:canonicalSplits()}
  if(!editingId.value&&pendingFiles.value.length){if(!workspace.online){formError.value=tr('offlineActionDisabled');return};const id=await workspace.addExpenseForAttachments(input,personal.value);if(!id){formError.value=workspace.localizedError||tr('requestFailed');return};editingId.value=id;await reloadCurrentPage(page);if(workspace.localizedError)formError.value=workspace.localizedError;return}
  const ok=editingId.value?await workspace.updateExpense(editingId.value,input):personal.value?await workspace.addPersonalExpense(input):await workspace.addExpense(input)
  if(!ok){formError.value=workspace.localizedError||tr('requestFailed');return}
  await reloadCurrentPage(page)
  open.value=false
  reset()
}
async function remove(){if(!pendingDelete.value||!canDelete.value)return;const page=listMeta.value.page;await workspace.deleteExpense(pendingDelete.value.id);await reloadCurrentPage(page);pendingDelete.value=undefined}
async function exportLedger(){exportError.value='';exporting.value=true;try{await workspace.exportLedger(personal.value?undefined:workspace.currentGroupId)}catch{exportError.value=tr('exportFailed')}finally{exporting.value=false}}
function recordCurrency(item:Expense){return item.currency||workspace.groups.find(group=>group.id===item.groupId)?.currency||'TWD'}
function recordCategory(item:Expense){return `${categoryGlyph(item.categoryInfo)} ${categoryLabel(item.categoryInfo,item.category,tr)}`}
function itemGroup(item:Expense){return workspace.groups.find(group=>group.id===item.groupId)}
function viewerDate(value:string){return formatDate(value,{dateStyle:'medium',timeZone:viewerTimezone()})}
function originalTime(item:Expense){const group=itemGroup(item);return group?tr('originalTimezone',{date:formatDate(item.incurredOn,{dateStyle:'medium',timeZone:group.timezone}),timezone:timezoneLabel(group.timezone,item.incurredOn)}):''}
function openSourceFromBadge(event: MouseEvent) {
  const badge=(event.target as HTMLElement).closest('.source-badge')
  if (!badge) return
  const name=badge.textContent?.trim()||''
  sourceItem.value=list.value.find(item=>(itemGroup(item)?.name||tr('privateRecord'))===name)
}
onMounted(()=>{if(personal.value)void workspace.refreshPersonal();document.addEventListener('click',openSourceFromBadge)})
onBeforeUnmount(()=>document.removeEventListener('click',openSourceFromBadge))
const fieldId = useId()
const importing = ref(false)
</script>

<template><section class="page ledger-page"><PersonalLedgerNav v-if="personal"/><div class="page-heading"><div><p class="eyebrow">{{tr(personal?'expensePersonal':'splitExpenses')}}</p><h1>{{tr(personal?'expensePersonal':'expenseGroup')}}</h1><p>{{tr('expenseDesc')}}</p></div><div class="page-heading-actions"><button v-if="canExport" class="ghost" :disabled="exporting||!workspace.online" :title="workspace.online?'':tr('offlineActionDisabled')" @click="exportLedger" type="button">{{tr('exportLedger')}}</button><button v-if="!personal&&canWrite" class="ghost" :disabled="!workspace.online" :title="workspace.online?'':tr('offlineActionDisabled')" @click="importing=true" type="button">{{tr('importCsv')}}</button><button v-if="canWrite" class="primary" @click="create" type="button">{{tr('createExpense')}}</button></div></div>
  <div v-if="exportError" class="notice danger inline">{{exportError}}</div>
  <section class="card data-card"><div class="card-title"><h2>{{tr('recentExpenses')}}</h2><span>{{tr('records',{count:listMeta.totalItems})}}</span><PageSizeSelect :model-value="perPage" @update:model-value="changePageSize"/></div><div v-if="!personal&&workspace.groupErrors.expenses" class="resource-error"><p>{{workspace.groupErrors.expenses}}</p><button class="ghost" @click="workspace.refreshGroup()" type="button">{{tr('retry')}}</button></div><div v-else-if="list.length" class="data-table expense-table"><div class="data-table-head"><span>{{tr('item')}}</span><span>{{tr('source')}}</span><span>{{tr('payer')}}</span><span>{{tr('date')}}</span><span>{{tr('amount')}}</span><span></span></div><article v-for="item in list" :key="item.id" class="data-table-row"><div class="item-cell"><span class="service-icon expense">{{item.title.slice(0,1)}}</span><span><strong>{{item.title}}</strong><small>{{recordCategory(item)}}</small><SyncBadge :pending-sync="item.pendingSync" :sync-error="item.syncError"/></span></div><span><span class="source-badge" :class="{shared:item.groupId}">{{itemGroup(item)?.name||tr('privateRecord')}}</span></span><span>{{workspace.members.find(m=>m.userId===item.paidBy)?.user?.name|| (item.paidBy===auth.record?.id?tr('myself'):'—')}}</span><span class="timezone-date"><strong>{{viewerDate(item.incurredOn)}}</strong><small v-if="item.groupId">{{originalTime(item)}}</small></span><span class="money-stack"><MoneyValue :amount="item.amountMinor" :currency="recordCurrency(item)"/><small v-if="item.baseCurrency&&item.baseCurrency!==item.currency">{{tr('reportingAmount')}}: <MoneyValue :amount="item.baseAmountMinor" :currency="item.baseCurrency"/></small><small v-if="item.exchangeRate">{{tr('exchangeRate')}} {{item.exchangeRate}}</small></span><span class="row-actions"><AttachmentEntry target-type="expense" :target-id="item.id" :online="workspace.online" :disabled="!!item.pendingSync||!!item.syncError"/><button v-if="canEditItem(item)" class="icon-button" :aria-label="tr('edit')" @click="edit(item)" type="button">✎</button><button v-if="canDeleteItem(item)" class="icon-button" :aria-label="tr('remove')" @click="pendingDelete=item" type="button">×</button></span></article></div><EmptyState v-else :title="tr('noExpenses')" :description="tr('noExpensesDesc')"/>
    <p v-if="hasUnsynced" class="field-help sync-legend"><strong>{{tr('syncLegendTitle')}}</strong> · ☁︎/ {{tr('syncLegendPending')}} · ⚠ {{tr('syncLegendError')}}</p>
    <Pagination :meta="listMeta" @page="goToPage"/>
  </section>
  <AppDrawer :open="open" :title="tr(editingId?'editExpense':'createExpense')" @close="cancelExpense"><form class="form-card ledger-form" @submit.prevent="submit">
    <div v-if="formError" class="notice danger inline">{{formError}}</div><div v-if="editing?.groupId&&personal" class="notice inline">{{tr('sharedRecordWarning',{group:sourceGroup?.name||tr('groups')})}}</div>
    <div v-if="sourceGroup||(!personal&&workspace.currentGroup)" class="timezone-notice">{{tr('yourTimezone',{timezone:timezoneLabel(viewerTimezone())})}}<br>{{tr('groupTimezoneValue',{timezone:timezoneLabel((sourceGroup||workspace.currentGroup)?.timezone||'UTC')})}}</div>
    <section class="ledger-form-section"><div class="ledger-section-heading"><strong>{{tr('item')}}</strong></div><div class="ledger-form-grid"><label :for="`${fieldId}-1`" class="ledger-wide">{{tr('item')}}<input :id="`${fieldId}-1`" v-model="form.title" required :placeholder="tr('itemPlaceholder')"></label><div class="semantic-field ledger-wide"><span>{{tr('category')}}</span><CategorySelect v-model="form.categoryId" :categories="workspace.categories" @create="addCategory" :id="a11yId + '-field-1'" :label="tr('category')"/></div></div></section>
    <section class="ledger-form-section"><div class="ledger-section-heading"><strong>{{tr('amount')}} · {{tr('currency')}}</strong></div><div class="ledger-form-grid"><label :for="`${fieldId}-2`">{{tr('amount')}}<input :id="`${fieldId}-2`" v-model="form.amount" type="number" min="0" :step="amountStep(form.currency)" required></label><div class="semantic-field"><span>{{tr('currency')}}</span><CurrencySelect v-model="form.currency" :currencies="workspace.currencies" :id="a11yId + '-field-2'" :label="tr('currency')"/></div><div class="semantic-field" v-if="!personal"><span>{{tr('payer')}}</span><PayerSelect v-model="form.paidBy" :members="selectableMembers" :self-id="auth.record?.id" :id="a11yId + '-field-3'" :label="tr('payer')"/></div><label :for="`${fieldId}-3`">{{tr('date')}}<input :id="`${fieldId}-3`" v-model="form.incurredOn" type="date" required @change="incurredOnTouched=true"></label></div></section>
    <section class="ledger-form-section"><div class="ledger-section-heading"><strong>{{tr('exchangeRate')}}</strong></div><div class="ledger-form-grid"><label :for="`${fieldId}-4`">{{tr('exchangeRate')}}<select :id="`${fieldId}-4`" v-model="form.rateMode" :disabled="currency===reportingCurrency"><option value="automatic">{{tr('automaticRate')}}</option><option value="manual">{{tr('manualRate')}}</option></select></label><label :for="`${fieldId}-5`" v-if="form.rateMode==='manual'&&currency!==reportingCurrency">{{tr('manualRate')}}<input :id="`${fieldId}-5`" v-model="form.exchangeRate" inputmode="decimal" required></label><div v-else class="ledger-rate-placeholder"></div><ConversionPreview class="ledger-wide" :from="currency" :to="reportingCurrency" :amount="form.amount" :date="form.incurredOn.slice(0,10)" :mode="form.rateMode" :manual-rate="form.exchangeRate" @validity="rateValid=$event"/></div></section>
    <section v-if="!personal||editing?.groupId" class="ledger-form-section"><div class="ledger-section-heading"><strong>{{tr('splitMode')}}</strong></div><label :for="`${fieldId}-6`">{{tr('splitMode')}}<select :id="`${fieldId}-6`" v-model="form.splitMode" @change="form.values={}"><option v-for="(strategy,mode) in splitStrategies" :key="mode" :value="mode">{{tr(strategy.labelKey)}}</option></select></label><fieldset class="split-editor"><legend>{{tr('participants')}}</legend><label :for="`${fieldId}-7-${member.userId}`" v-for="member in selectableMembers" :key="member.userId" class="split-member"><input :id="`${fieldId}-7-${member.userId}`" v-model="form.participants[member.userId]" type="checkbox"><span>{{member.user?.name||member.user?.email}}</span><input v-if="form.participants[member.userId]&&splitStrategies[form.splitMode].hasInput" v-model="form.values[member.userId]" type="number" :min="splitStrategies[form.splitMode].min" :placeholder="splitStrategies[form.splitMode].placeholder" :step="splitStrategies[form.splitMode].step(form.currency)" :aria-label="member.user?.name"></label><p :class="splitValid?'success':'form-error'">{{splitValid?tr('splitValid'):tr(splitProblem || 'splitValid')}}</p></fieldset></section>
    <section v-if="!editingId" class="ledger-form-section"><AttachmentDraftField v-model="pendingFiles" :disabled="!workspace.online" :disabled-message="tr('offlineActionDisabled')"/></section><section class="ledger-form-section"><label :for="`${fieldId}-8`">{{tr('notes')}}<textarea :id="`${fieldId}-8`" v-model="form.notes" rows="3"></textarea></label></section><section v-if="editingId" class="ledger-form-section"><AttachmentPanel target-type="expense" :target-id="editingId" :online="workspace.online" :initial-files="pendingFiles" @initial-files-handled="pendingFiles=[]"/></section><div class="form-actions ledger-form-actions"><button type="button" class="ghost" @click="cancelExpense">{{tr('cancel')}}</button><button class="primary" :disabled="workspace.loading||!splitValid||!rateValid" type="submit">{{tr(editingId?'saveChanges':'createExpense')}}</button></div></form></AppDrawer>
  <ConfirmDialog :open="!!pendingDelete" :title="pendingDelete?tr('removeExpenseConfirm',{name:pendingDelete.title}):''" danger @cancel="pendingDelete=undefined" @confirm="remove"/>
  <SourceDialog :open="!!sourceItem" kind="expenses" :group="sourceItem?itemGroup(sourceItem):undefined" :currency="sourceItem?.currency||'TWD'" @close="sourceItem=undefined"/>
<ImportWizard v-if="!personal" :open="importing" :group-id="workspace.currentGroupId" @close="importing=false"/></section></template>
