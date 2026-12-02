<script setup lang="ts">
import { localizeError, localizeErrorCode } from '../api/errorMessage'
import { computed, onMounted, reactive, ref, watch , useId} from 'vue'
import { useRoute } from 'vue-router'
import { useWorkspaceStore } from '../stores/workspace'
import { useAuthStore } from '../stores/auth'
import MoneyValue from '../components/MoneyValue.vue'
import EmptyState from '../components/EmptyState.vue'
import AppDrawer from '../components/AppDrawer.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import BaseDialog from '../components/BaseDialog.vue'
import PersonalLedgerNav from '../components/PersonalLedgerNav.vue'
import CurrencySelect from '../components/CurrencySelect.vue'
import CategorySelect from '../components/CategorySelect.vue'
import AttachmentPanel from '../components/AttachmentPanel.vue'
import PayerSelect from '../components/PayerSelect.vue'
import ConversionPreview from '../components/ConversionPreview.vue'
import SourceDialog from '../components/SourceDialog.vue'
import BaseCombobox from '../components/BaseCombobox.vue'
import SyncBadge from '../components/SyncBadge.vue'
import Pagination from '../components/Pagination.vue'
import PageSizeSelect from '../components/PageSizeSelect.vue'
import type { BillingCycle, ExpenseSplit, SplitMode, Subscription, SubscriptionPeriod, SubscriptionStatus } from '../api/types'
import { amountStep, majorToMinor, minorToInput } from '../api/money'
import { useI18n } from '../i18n'
import { timezoneLabel } from '../timezone'
import { categoryGlyph, categoryLabel } from '../category'
import { fromDateInput, fromDateTimeInput, toDateInput, toDateTimeInput, todayInput } from '../dateInput'
import { defaultPageSize } from '../pageSize'

const a11yId = useId()

const workspace = useWorkspaceStore(), auth = useAuthStore(), route = useRoute(), { tr, trMaybe, formatDate } = useI18n()
function viewerTimezone() { return auth.record?.timezone || Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC' }
// A bound temp member has already been superseded by the real account that
// joined, so new records should use that real member instead — but keep
// showing bound placeholders everywhere history is displayed (member.user
// still resolves their name), just not as a choice for new participation.
const selectableMembers = computed(() => workspace.members.filter(member => !(member.user?.placeholder && member.user?.linkedUserId)))
const personal = computed(() => route.name === 'personal-subscriptions')
const canWrite = computed(() => personal.value || workspace.groupPermissions.includes('ledger.subscriptions.write'))
const canDelete = computed(() => personal.value || workspace.groupPermissions.includes('ledger.subscriptions.delete'))
function canManageItem(item: Subscription) { return personal.value ? !item.groupId : canWrite.value }
function canDeleteItem(item: Subscription) { return personal.value ? !item.groupId : canDelete.value }
const list = computed(() => personal.value ? workspace.personalSubscriptions : workspace.subscriptions)
const hasUnsynced = computed(() => list.value.some(item => item.pendingSync || item.syncError))
const listMeta = computed(() => personal.value ? workspace.personalSubscriptionsMeta : workspace.subscriptionsMeta)
const perPage = ref(defaultPageSize.value)
function goToPage(page: number) { void (personal.value ? workspace.loadPersonalSubscriptionsPage(page, perPage.value) : workspace.loadSubscriptionsPage(page, perPage.value)) }
function changePageSize(value: number) { perPage.value = value; goToPage(1) }
async function reloadCurrentPage(page: number) {
  if (personal.value) await workspace.loadPersonalSubscriptionsPage(page, perPage.value)
  else await workspace.loadSubscriptionsPage(page, perPage.value)
  if (listMeta.value.totalPages && listMeta.value.page > listMeta.value.totalPages) {
    if (personal.value) await workspace.loadPersonalSubscriptionsPage(listMeta.value.totalPages, perPage.value)
    else await workspace.loadSubscriptionsPage(listMeta.value.totalPages, perPage.value)
  }
}
const drawer = ref(false), editingId = ref(''), pendingDelete = ref<Subscription>(), sourceItem = ref<Subscription>(), stopping = ref<Subscription>()
const stopBusy = ref(false), stopError = ref('')
const periodsFor = ref<Subscription>(), periods = ref<SubscriptionPeriod[]>([]), periodsCursor = ref(''), periodsLoading = ref(false), periodsError = ref('')
const dates = ref<string[]>([]), cursor = ref(''), chosenDate = ref(''), datesLoading = ref(false), formError = ref(''), rateValid = ref(true)
const revisionDates = ref<string[]>([]), revisionCursor = ref(''), revisionDatesLoading = ref(false)
const form = reactive({ name:'', category:'', categoryId:'', amount:'', currency:'TWD', rateMode:'automatic' as 'automatic'|'manual', exchangeRate:'', paidBy:'', splitMode:'equal' as SplitMode, participants:{} as Record<string,boolean>, values:{} as Record<string,string>, revisionScope:'future' as 'future'|'one_off', effectiveBillingAt:'', endBillingAt:'', billingCycle:'monthly' as BillingCycle, billingInterval:1, startsOn:todayInput(viewerTimezone()), status:'active' as SubscriptionStatus, notes:'', backfillOnCreate:false })
// Set only when the user actually edits the date input, so an untouched
// startsOn is omitted from the update payload and the backend keeps the
// exact original instant instead of a same-day-but-shifted reconstruction.
const startsOnTouched = ref(false)
const cycleOptions = computed(() => ([
  { value:'daily', label:tr('daily') }, { value:'every_n_days', label:tr('everyNDays') },
  { value:'weekly', label:tr('weekly') }, { value:'every_n_weeks', label:tr('everyNWeeks') },
  { value:'every_n_hours', label:tr('everyNHours') }, { value:'monthly', label:tr('monthly') },
  { value:'quarterly', label:tr('quarterly') }, { value:'yearly', label:tr('yearly') },
]))
const needsInterval = computed(() => ['every_n_days','every_n_weeks','every_n_hours'].includes(form.billingCycle))
const hourlyCycle = computed(() => form.billingCycle === 'every_n_hours')
// Only meaningful when creating a new group subscription with a startsOn
// already in the past — that's the "migrating an existing ledger in" case
// the backfill checkbox exists for. Compares calendar dates rather than
// exact instants: "today" must never count as past just because the
// current wall-clock time is later than midnight, or the checkbox would
// show for every fresh subscription.
const startsOnPast = computed(() => !!form.startsOn && form.startsOn.slice(0,10) < todayInput(viewerTimezone()))
const showBackfillOption = computed(() => !editingId.value && startsOnPast.value)
const editing = computed(() => list.value.find(item => item.id === editingId.value))
const sourceGroup = computed(() => workspace.groups.find(group => group.id === editing.value?.groupId))
const reportingCurrency = computed(() => sourceGroup.value?.currency || (!personal.value ? workspace.currentGroup?.currency : form.currency) || form.currency)
const currency = computed(() => form.currency || workspace.currentGroup?.currency || 'TWD')
const participants = computed(() => workspace.members.filter(member => form.participants[member.userId]))
const splitTotalMinor = computed(() => participants.value.reduce((sum, member) => sum + (form.splitMode === 'amount' ? majorToMinor(form.values[member.userId] || '0', currency.value) : form.splitMode === 'percentage' ? Math.round(Number(form.values[member.userId] || 0) * 100) : 0), 0))
const subscriptionMinor = computed(() => majorToMinor(form.amount || '0', currency.value))
// A true personal (groupless) subscription has no split editor at all (see
// the v-if below), so form.participants is never populated for one — it
// must always be considered valid rather than falling into the "needs at
// least one participant" branch below, or the create/save button stays
// disabled forever.
const splitValid = computed(() => personal.value && !editing.value?.groupId ? true : form.splitMode === 'equal' ? participants.value.length > 0 : form.splitMode === 'amount' ? splitTotalMinor.value === subscriptionMinor.value : splitTotalMinor.value === 10000)
watch(() => [form.currency, reportingCurrency.value], ([from, to]) => { if (from === to) { form.rateMode = 'automatic'; form.exchangeRate = '' } })

function reset() { editingId.value=''; formError.value=''; rateValid.value=true; revisionDates.value=[]; revisionCursor.value=''; startsOnTouched.value=false; Object.assign(form,{name:'',category:'',categoryId:'',amount:'',currency:workspace.currentGroup?.currency||auth.record?.defaultCurrency||'TWD',rateMode:'automatic',exchangeRate:'',paidBy:auth.record?.id||'',splitMode:'equal',participants:{},values:{},revisionScope:'future',effectiveBillingAt:'',endBillingAt:'',billingCycle:'monthly',billingInterval:1,startsOn:todayInput(viewerTimezone()),status:'active',notes:'',backfillOnCreate:false}) }
async function loadFormCategories() { try { await workspace.loadCategories(personal.value && !editing.value?.groupId ? 'personal' : 'group', editing.value?.groupId || workspace.currentGroupId) } catch { formError.value = workspace.localizedError || tr('requestFailed') } }
async function create() { if(!canWrite.value)return; reset(); if(!personal.value) selectableMembers.value.forEach(member=>{form.participants[member.userId]=true}); drawer.value = true; await loadFormCategories() }
function startInput(item: Subscription) { const value=item.startsOn||item.nextBilling; return item.billingCycle==='every_n_hours' ? toDateTimeInput(value,viewerTimezone()) : toDateInput(value,viewerTimezone()) }
const canEditHistory = computed(() => workspace.groupPermissions.includes('ledger.records.historical_write'))
async function loadRevisionDates(item: Subscription, more=false) { revisionDatesLoading.value=true; try { const result=await workspace.billingDates(item.id,more?revisionCursor.value:'',canEditHistory.value); revisionDates.value=more?[...revisionDates.value,...result.dates]:result.dates; revisionCursor.value=result.nextCursor||''; if(!form.effectiveBillingAt) form.effectiveBillingAt=revisionDates.value[0]||item.nextBilling } catch { formError.value=workspace.localizedError||tr('requestFailed') } finally { revisionDatesLoading.value=false } }
const revisionDateOptions = computed(() => revisionDates.value.map(value => ({ value, label: pastBillingDate(value) ? `${viewerDate(value)} · ${tr('subscriptionPastPeriod')}` : viewerDate(value), searchText: `${viewerDate(value)} ${value}` })))
function pastBillingDate(value: string) { return !!editing.value?.nextBilling && new Date(value) < new Date(editing.value.nextBilling) }
// A holder of ledger.records.historical_write can target a past period with
// any of the three scopes below (backend retroactively rewrites already-
// posted periods for 'future'/'bounded'); everyone else can still only
// reach non-past dates, so the choice remains meaningful for them too.
const scopeOptions = computed(() => [
  { value:'one_off', label:tr('subscriptionOnlyThisPeriod') },
  { value:'future', label:tr('subscriptionThisAndFuture') },
  { value:'bounded', label:tr('subscriptionThroughPeriod') },
])
// UI-facing tri-state layered over the two wire fields the backend expects
// (revisionScope + optional endBillingAt): 'bounded' is really scope=future
// with an end date set.
const scopeChoice = computed<'one_off'|'future'|'bounded'>({
  get: () => form.endBillingAt ? 'bounded' : form.revisionScope,
  set: value => {
    if (value === 'bounded') { form.revisionScope = 'future'; if (!form.endBillingAt) form.endBillingAt = form.effectiveBillingAt }
    else { form.revisionScope = value; form.endBillingAt = '' }
  },
})
const scopeHelp = computed(() => scopeChoice.value === 'bounded' ? tr('subscriptionBoundedHelp') : scopeChoice.value === 'one_off' ? tr('subscriptionPastScopeLocked') : canEditHistory.value ? tr('subscriptionHistoricalHelp') : tr('subscriptionChangeScopeHelp'))
const endBillingDateOptions = computed(() => revisionDateOptions.value.filter(option => !form.effectiveBillingAt || new Date(option.value) >= new Date(form.effectiveBillingAt)))
watch(() => form.effectiveBillingAt, () => { if (form.endBillingAt && form.effectiveBillingAt && new Date(form.endBillingAt) < new Date(form.effectiveBillingAt)) form.endBillingAt = form.effectiveBillingAt })
async function edit(item: Subscription) { if(!canWrite.value)return; reset(); editingId.value=item.id; if(item.groupId&&workspace.currentGroupId!==item.groupId) await workspace.selectGroup(item.groupId); const selected=item.splits?.map(split=>split.userId)||workspace.members.map(member=>member.userId); Object.assign(form,{name:item.name,category:item.category,categoryId:item.categoryId||'',amount:minorToInput(item.amountMinor,item.currency),currency:item.currency,rateMode:item.rateMode||'automatic',exchangeRate:item.exchangeRate||'',paidBy:item.paidBy||auth.record?.id||'',splitMode:item.splitMode||'equal',participants:Object.fromEntries(selected.map(id=>[id,true])),values:Object.fromEntries((item.splits||[]).map(split=>[split.userId,(item.splitMode==='percentage'?(split.percentageBasisPoints||0)/100:minorToInput(split.amountMinor,item.currency)).toString()])),revisionScope:'future',effectiveBillingAt:item.nextBilling||item.startsOn,billingCycle:item.billingCycle,billingInterval:item.billingInterval||1,startsOn:startInput(item),status:item.status,notes:item.notes}); drawer.value=true; await Promise.all([loadFormCategories(), item.groupId ? loadRevisionDates(item) : Promise.resolve()]) }
async function addCategory(name: string, icon = 'tag') { try { const value = await workspace.createCategory(personal.value && !editing.value?.groupId ? 'personal' : 'group',name,editing.value?.groupId || workspace.currentGroupId,icon); form.categoryId = value.id } catch { formError.value = workspace.localizedError || tr('requestFailed') } }
function canonicalSplits():ExpenseSplit[]{return participants.value.map(member=>({userId:member.userId,amountMinor:form.splitMode==='amount'?majorToMinor(form.values[member.userId]||'0',currency.value):0,percentageBasisPoints:form.splitMode==='percentage'?Math.round(Number(form.values[member.userId]||0)*100):undefined}))}
async function submit() {
  if (!rateValid.value || !splitValid.value) return
  const page = listMeta.value.page
  const startsOn = hourlyCycle.value ? fromDateTimeInput(form.startsOn,viewerTimezone()) : fromDateInput(form.startsOn,viewerTimezone())
  const effectiveBillingAt = form.effectiveBillingAt || undefined
  const endBillingAt = scopeChoice.value === 'bounded' && form.endBillingAt ? form.endBillingAt : undefined
  const input = { name:form.name, category:form.category||'', categoryId:form.categoryId, amountMinor:subscriptionMinor.value, currency:currency.value as Subscription['currency'], rateMode:form.rateMode, exchangeRate:form.exchangeRate, paidBy:form.paidBy||auth.record?.id||'', splitMode:form.splitMode, splits:personal.value&&!editing.value?.groupId?undefined:canonicalSplits(), revisionScope:form.revisionScope, effectiveBillingAt, endBillingAt, billingCycle:form.billingCycle, billingInterval:needsInterval.value ? Number(form.billingInterval) : 1, ...(!editingId.value||startsOnTouched.value?{startsOn}:{}), status:form.status, notes:form.notes }
  const ok = editingId.value ? await workspace.updateSubscription(editingId.value,input) : personal.value ? await workspace.addPersonalSubscription(input, showBackfillOption.value && form.backfillOnCreate) : await workspace.addSubscription(input, showBackfillOption.value && form.backfillOnCreate)
  if (!ok) { formError.value = workspace.localizedError || tr('requestFailed'); return }
  await reloadCurrentPage(page)
  drawer.value = false
  reset()
}
// A holder of ledger.records.historical_write can also schedule a stop
// date in the past (e.g. migrating in a subscription that actually already
// ended); a personal subscription's owner always can, since there is no
// group permission system to gate against. The default selection must come
// from the returned dates array itself (not stopping.value.nextBilling's
// own string form, which billingDates renders in a different timezone
// offset format and would never string-match any radio's value) — the
// first non-past entry, so the picker still defaults to the upcoming stop
// point once past dates are mixed in, rather than the earliest one.
async function loadDates(more=false) { if(!stopping.value) return; datesLoading.value=true; try { const includePast=!stopping.value.groupId||canEditHistory.value; const result=await workspace.billingDates(stopping.value.id,more?cursor.value:'',includePast); dates.value=more?[...dates.value,...result.dates]:result.dates; cursor.value=result.nextCursor||''; if(!chosenDate.value) chosenDate.value=dates.value.find(date=>!pastStopDate(date))||dates.value[0]||'' } catch (reason) { stopError.value=localizeError(reason,tr) } finally { datesLoading.value=false } }
function pastStopDate(value:string) { return !!stopping.value?.nextBilling && new Date(value)<new Date(stopping.value.nextBilling) }
async function openStop(item: Subscription) { if(!canWrite.value)return; stopError.value=''; stopping.value=item; dates.value=[]; cursor.value=''; chosenDate.value=''; if(item.groupId&&workspace.currentGroupId!==item.groupId) await workspace.selectGroup(item.groupId); await loadDates() }
// The dialog closes only after the stop was saved, so a failure stays next to the chosen date.
async function confirmStop() { if(!stopping.value||!chosenDate.value||stopBusy.value) return; stopBusy.value=true; stopError.value=''; try { if(await workspace.stopSubscription(stopping.value.id,chosenDate.value)) stopping.value=undefined; else stopError.value=workspace.localizedError } finally { stopBusy.value=false } }
async function cancelStop(item: Subscription) { if(canWrite.value) await workspace.cancelSubscriptionStop(item.id) }
async function remove() { if(!pendingDelete.value||!canDelete.value) return; const page = listMeta.value.page; await workspace.deleteSubscription(pendingDelete.value.id); await reloadCurrentPage(page); pendingDelete.value=undefined }
function statusKey(item: Subscription) { return (item.lifecycleStatus||item.status) as 'active' }
function cycleKey(item: Subscription): BillingCycle { return item.billingCycle }
function cycleLabel(item: Subscription) { const key = cycleKey(item); return ['every_n_days','every_n_weeks','every_n_hours'].includes(key) ? tr(key === 'every_n_days' ? 'everyNDaysValue' : key === 'every_n_weeks' ? 'everyNWeeksValue' : 'everyNHoursValue',{count:item.billingInterval||1}) : trMaybe(key) }
function recordCategory(item: Subscription) { return `${categoryGlyph(item.categoryInfo)} ${categoryLabel(item.categoryInfo,item.category,tr)}` }
function itemGroup(item: Subscription) { return workspace.groups.find(group => group.id === item.groupId) }
function viewerDate(value: string) { return formatDate(value,{dateStyle:'medium',timeZone:viewerTimezone()}) }
function originalTime(item: Subscription,value=item.nextBilling) { const group=itemGroup(item); return group?tr('originalTimezone',{date:formatDate(value,{dateStyle:'medium',timeZone:group.timezone}),timezone:timezoneLabel(group.timezone,value)}):'' }
// In a shared group the headline figure is the whole charge, which isn't what
// the viewer actually pays; surface their split alongside it.
function viewerShare(splits: ExpenseSplit[] | undefined) { return splits?.find(split => split.userId === auth.record?.id)?.amountMinor }
function subscriptionShare(item: Subscription) { return item.groupId ? viewerShare(item.splits) : undefined }
function hasFailedPeriod(item: Subscription) { return item.occurrences?.some(occurrence => occurrence.status === 'failed') ?? false }
async function loadPeriods(more = false) {
  if (!periodsFor.value) return
  periodsLoading.value = true
  periodsError.value = ''
  try {
    const result = await workspace.subscriptionPeriods(periodsFor.value.id, more ? periodsCursor.value : '')
    periods.value = more ? [...periods.value, ...result.periods] : result.periods
    periodsCursor.value = result.nextCursor || ''
  } catch (reason) { periodsError.value = localizeError(reason, tr) } finally { periodsLoading.value = false }
}
// The period-history drawer resolves split payer names through
// workspace.members, which only reflects whichever group is currently
// selected — opening it for a subscription paid for from the personal page
// (or from a different group) must load that subscription's own group
// first, or names silently fall back to raw user/placeholder IDs.
async function openPeriods(item: Subscription) { periodsFor.value = item; periods.value = []; periodsCursor.value = ''; if (item.groupId && workspace.currentGroupId !== item.groupId) await workspace.selectGroup(item.groupId); await loadPeriods() }
function periodStatusLabel(status: SubscriptionPeriod['status']) { return tr(status === 'posted' ? 'periodPosted' : status === 'failed' ? 'periodFailed' : 'periodPending') }
// Only counts periods already loaded into the drawer, not the full history —
// matches what the button label promises: pages beyond the current one are
// picked up incrementally as the user loads more and re-triggers a backfill.
// Personal (groupless) subscriptions now post real occurrences too (see
// Service.postSubscriptionOccurrence on the backend), so this applies the
// same way it does for group subscriptions.
const backfillablePeriods = computed(() => periods.value.filter(period => period.status === 'pending' && new Date(period.billingAt) < new Date()).length)
const backfilling = ref(false)
async function runBackfill() {
	if (!periodsFor.value || (!personal.value && (!canWrite.value || !canEditHistory.value))) return
  backfilling.value = true
  try { await workspace.backfillSubscription(periodsFor.value.id); periodsCursor.value = ''; await loadPeriods() } catch (reason) { periodsError.value = localizeError(reason, tr) } finally { backfilling.value = false }
}
function memberName(userId: string) { const member = workspace.members.find(value => value.userId === userId); return member?.user?.name || member?.user?.email || userId }
watch(()=>form.billingCycle, cycle=>{ if(cycle==='every_n_hours'&&form.startsOn.length===10) form.startsOn=`${form.startsOn}T00:00`; if(cycle!=='every_n_hours'&&form.startsOn.length>10) form.startsOn=form.startsOn.slice(0,10); if(!['every_n_days','every_n_weeks','every_n_hours'].includes(cycle)) form.billingInterval=1 })
onMounted(() => { if(personal.value) void workspace.refreshPersonal() })
const fieldId = useId()
</script>

<template>
  <section class="page ledger-page">
    <PersonalLedgerNav v-if="personal" />
    <div class="page-heading"><div><p class="eyebrow">{{ tr('subscriptions') }}</p><h1>{{ tr(personal ? 'subscriptionPersonal' : 'subscriptionGroup') }}</h1><p>{{ tr('subscriptionDesc') }}</p></div><button v-if="canWrite" class="primary" @click="create" type="button">{{ tr('createSubscription') }}</button></div>
    <section class="card data-card">
      <div class="card-title"><h2>{{ tr('allSubscriptions') }}</h2><span>{{ tr('records',{count:listMeta.totalItems}) }}</span><PageSizeSelect :model-value="perPage" @update:model-value="changePageSize"/></div>
      <div v-if="!personal && workspace.groupErrors.subscriptions" class="resource-error"><p>{{ workspace.groupErrors.subscriptions }}</p><button class="ghost" @click="workspace.refreshGroup()" type="button">{{ tr('retry') }}</button></div>
      <div v-else-if="list.length" class="data-table subscription-table">
        <div class="data-table-head"><span>{{tr('name')}}</span><span>{{tr('source')}}</span><span>{{tr('nextBilling')}}</span><span>{{tr('cycle')}}</span><span>{{tr('status')}}</span><span>{{tr('amount')}}</span><span></span></div>
        <article v-for="item in list" :key="item.id" class="data-table-row">
          <div class="item-cell"><span class="service-icon">{{item.name.slice(0,1)}}</span><span><strong>{{item.name}}</strong><small>{{recordCategory(item)}}</small><SyncBadge :pending-sync="item.pendingSync" :sync-error="item.syncError"/></span></div>
          <span><button class="source-badge" :class="{shared:item.groupId}" @click="sourceItem=item" type="button">{{itemGroup(item)?.name||tr('privateRecord')}}</button></span>
          <span class="timezone-date"><strong>{{viewerDate(item.nextBilling)}}</strong><small v-if="item.groupId">{{originalTime(item)}}</small><small v-if="hasFailedPeriod(item)" class="danger-text">⚠ {{tr('periodHasFailures')}}</small></span><span>{{cycleLabel(item)}}</span><span class="pill">{{tr(statusKey(item))}}</span>
          <span class="money-stack"><MoneyValue :amount="item.amountMinor" :currency="item.currency"/><small>{{tr('currentPeriodPrice')}}</small><small v-if="subscriptionShare(item)!==undefined">{{tr('personalShare')}}: <MoneyValue :amount="subscriptionShare(item)!" :currency="item.currency"/></small><small v-if="item.baseCurrency&&item.baseCurrency!==item.currency">{{tr('reportingAmount')}}: <MoneyValue :amount="item.baseAmountMinor" :currency="item.baseCurrency"/></small><small v-if="item.exchangeRate">{{tr('exchangeRate')}} {{item.exchangeRate}}</small></span>
          <span class="row-actions"><button class="ghost" @click="openPeriods(item)" type="button">{{tr('periodHistory')}}</button><button v-if="canManageItem(item)&&item.endsOn&&item.lifecycleStatus==='ending'" class="ghost" @click="cancelStop(item)" type="button">{{tr('cancelStop')}}</button><button v-else-if="canManageItem(item)&&item.lifecycleStatus!=='ended'&&item.lifecycleStatus!=='cancelled'" class="ghost" @click="openStop(item)" type="button">{{tr('stop')}}</button><button v-if="canManageItem(item)" class="icon-button" :aria-label="tr('edit')" @click="edit(item)" type="button">✎</button><button v-if="canDeleteItem(item)" class="icon-button" :aria-label="tr('delete')" @click="pendingDelete=item" type="button">×</button></span>
        </article>
      </div>
      <EmptyState v-else :title="tr('noSubscriptions')" :description="tr('noSubscriptionsDesc')"/>
      <p v-if="hasUnsynced" class="field-help sync-legend"><strong>{{tr('syncLegendTitle')}}</strong> · ☁︎/ {{tr('syncLegendPending')}} · ⚠ {{tr('syncLegendError')}}</p>
      <Pagination :meta="listMeta" @page="goToPage"/>
    </section>
    <AppDrawer :open="drawer" :title="tr(editingId?'editSubscription':'createSubscription')" @close="drawer=false"><form class="form-card ledger-form" @submit.prevent="submit">
      <div v-if="formError" class="notice danger inline">{{formError}}</div><div v-if="editing?.groupId&&personal" class="notice inline">{{tr('sharedRecordWarning',{group:sourceGroup?.name||tr('groups')})}}</div><div v-if="sourceGroup||(!personal&&workspace.currentGroup)" class="timezone-notice">{{tr('yourTimezone',{timezone:timezoneLabel(viewerTimezone())})}}<br>{{tr('groupTimezoneValue',{timezone:timezoneLabel((sourceGroup||workspace.currentGroup)?.timezone||'UTC')})}}</div>
      <section class="ledger-form-section"><div class="ledger-section-heading"><strong>{{tr('name')}}</strong></div><div class="ledger-form-grid"><label :for="`${fieldId}-1`" class="ledger-wide">{{tr('name')}}<input :id="`${fieldId}-1`" v-model="form.name" required :placeholder="tr('namePlaceholder')"></label><div class="semantic-field ledger-wide"><span>{{tr('category')}}</span><CategorySelect v-model="form.categoryId" :categories="workspace.categories" @create="addCategory" :id="a11yId + '-field-1'" :label="tr('category')"/></div></div></section>
      <section class="ledger-form-section"><div class="ledger-section-heading"><strong>{{tr('amount')}} · {{tr('currency')}}</strong></div><div class="ledger-form-grid"><label :for="`${fieldId}-2`">{{tr('amount')}}<input :id="`${fieldId}-2`" v-model="form.amount" type="number" min="0" :step="amountStep(form.currency)" required></label><div class="semantic-field"><span>{{tr('currency')}}</span><CurrencySelect v-model="form.currency" :currencies="workspace.currencies" :id="a11yId + '-field-2'" :label="tr('currency')"/></div><div class="semantic-field" v-if="!personal"><span>{{tr('payer')}}</span><PayerSelect v-model="form.paidBy" :members="selectableMembers" :self-id="auth.record?.id" :id="a11yId + '-field-3'" :label="tr('payer')"/></div></div></section>
      <section class="ledger-form-section"><div class="ledger-section-heading"><strong>{{tr('exchangeRate')}}</strong></div><div class="ledger-form-grid"><label :for="`${fieldId}-3`">{{tr('exchangeRate')}}<select :id="`${fieldId}-3`" v-model="form.rateMode" :disabled="form.currency===reportingCurrency"><option value="automatic">{{tr('automaticRate')}}</option><option value="manual">{{tr('manualRate')}}</option></select></label><label :for="`${fieldId}-4`" v-if="form.rateMode==='manual'&&form.currency!==reportingCurrency">{{tr('manualRate')}}<input :id="`${fieldId}-4`" v-model="form.exchangeRate" inputmode="decimal" required></label><div v-else class="ledger-rate-placeholder"></div><ConversionPreview class="ledger-wide" :from="form.currency" :to="reportingCurrency" :amount="form.amount" :date="form.startsOn.slice(0,10)" :mode="form.rateMode" :manual-rate="form.exchangeRate" @validity="rateValid=$event"/></div></section>
      <section v-if="!personal||editing?.groupId" class="ledger-form-section"><div class="ledger-section-heading"><strong>{{tr('splitMode')}}</strong></div><label :for="`${fieldId}-5`">{{tr('splitMode')}}<select :id="`${fieldId}-5`" v-model="form.splitMode"><option value="equal">{{tr('splitEqual')}}</option><option value="amount">{{tr('splitAmount')}}</option><option value="percentage">{{tr('splitPercentage')}}</option></select></label><fieldset class="split-editor"><legend>{{tr('participants')}}</legend><label :for="`${fieldId}-6-${member.userId}`" v-for="member in selectableMembers" :key="member.userId" class="split-member"><input :id="`${fieldId}-6-${member.userId}`" v-model="form.participants[member.userId]" type="checkbox"><span>{{member.user?.name||member.user?.email}}</span><input v-if="form.participants[member.userId]&&form.splitMode!=='equal'" v-model="form.values[member.userId]" type="number" min="0" :step="form.splitMode==='percentage'?'0.01':amountStep(form.currency)" :aria-label="member.user?.name"></label><p :class="splitValid?'success':'form-error'">{{splitValid?tr('splitValid'):tr(form.splitMode==='percentage'?'splitInvalidPercentage':'splitInvalidAmount')}}</p></fieldset></section>
      <section class="ledger-form-section"><div class="ledger-section-heading"><strong>{{tr('cycle')}}</strong></div><div class="ledger-form-grid"><BaseCombobox v-model="form.billingCycle" :options="cycleOptions" :label="tr('cycle')" :allow-create="false"/><label :for="`${fieldId}-7`" v-if="needsInterval">{{tr('billingInterval')}}<input :id="`${fieldId}-7`" v-model.number="form.billingInterval" type="number" min="1" max="8760" required></label><label :for="`${fieldId}-8`">{{tr('firstBilling')}}<input :id="`${fieldId}-8`" v-model="form.startsOn" :type="hourlyCycle?'datetime-local':'date'" required @change="startsOnTouched=true"></label><label :for="`${fieldId}-9`">{{tr('status')}}<select :id="`${fieldId}-9`" v-model="form.status"><option value="active">{{tr('active')}}</option><option value="paused">{{tr('paused')}}</option><option value="cancelled">{{tr('cancelled')}}</option></select></label></div><template v-if="showBackfillOption"><label :for="`${fieldId}-10`" class="backfill-check"><input :id="`${fieldId}-10`" v-model="form.backfillOnCreate" type="checkbox"><span>{{tr('subscriptionBackfillCheckbox')}}</span></label><p class="field-help">{{tr('subscriptionBackfillCheckboxHelp')}}</p></template></section><section v-if="editing?.groupId" class="ledger-form-section"><div class="ledger-section-heading"><strong>{{tr('subscriptionChangeScope')}}</strong></div><div class="ledger-form-grid"><BaseCombobox v-model="scopeChoice" :options="scopeOptions" :label="tr('subscriptionChangeScope')" :allow-create="false" :help="scopeHelp"/><BaseCombobox v-model="form.effectiveBillingAt" :options="revisionDateOptions" :label="tr('effectiveBillingDate')" :allow-create="false" :disabled="revisionDatesLoading"/><BaseCombobox v-if="scopeChoice==='bounded'" v-model="form.endBillingAt" :options="endBillingDateOptions" :label="tr('endBillingDate')" :allow-create="false" :disabled="revisionDatesLoading"/></div><button v-if="revisionCursor" type="button" class="ghost" :disabled="revisionDatesLoading" @click="editing&&loadRevisionDates(editing,true)">{{tr('loadMore')}}</button></section><section class="ledger-form-section"><label :for="`${fieldId}-11`">{{tr('notes')}}<textarea :id="`${fieldId}-11`" v-model="form.notes" rows="3"></textarea></label></section><div class="form-actions ledger-form-actions"><button type="button" class="ghost" @click="drawer=false">{{tr('cancel')}}</button><button class="primary" :disabled="workspace.loading||!rateValid||!splitValid||(!!editing?.groupId&&!form.effectiveBillingAt)||(scopeChoice==='bounded'&&!form.endBillingAt)" type="submit">{{tr(editingId?'saveChanges':'createSubscription')}}</button></div>
    </form></AppDrawer>
    <AppDrawer :open="!!periodsFor" :title="tr('periodHistory')" @close="periodsFor=undefined">
      <p class="field-help">{{tr('periodHistoryDesc')}}</p>
      <section v-if="periodsFor" class="card form-card"><h3>{{tr('subscriptionSharedAttachments')}}</h3><AttachmentPanel target-type="subscription" :target-id="periodsFor.id" :online="workspace.online"/></section>
      <div v-if="periodsError" class="notice danger inline">{{periodsError}}</div>
      <button v-if="backfillablePeriods>0&&(personal||canWrite&&canEditHistory)" type="button" class="ghost wide" :disabled="backfilling" @click="runBackfill">{{tr('subscriptionBackfillButton',{count:backfillablePeriods})}}</button>
      <div v-if="periods.length" class="data-list">
        <article v-for="period in periods" :key="period.billingAt" class="data-row" :class="{'period-failed':period.status==='failed'}">
          <div class="grow">
            <strong>{{viewerDate(period.billingAt)}}</strong>
            <small>{{periodStatusLabel(period.status)}}<template v-if="period.status==='failed'&&period.error"> · {{localizeErrorCode(period.error,tr)}}</template></small>
            <small v-if="period.splits?.length" class="period-splits"><span v-for="split in period.splits" :key="split.userId">{{memberName(split.userId)}} <MoneyValue :amount="split.amountMinor" :currency="period.currency"/></span></small>
            <AttachmentPanel v-if="periodsFor" target-type="subscription_period" :target-id="periodsFor.id" :billing-at="period.billingAt" :online="workspace.online"/>
          </div>
          <MoneyValue :amount="period.amountMinor" :currency="period.currency"/>
        </article>
      </div>
      <EmptyState v-else-if="!periodsLoading" :title="tr('noPeriods')" :description="tr('periodHistoryDesc')"/>
      <button v-if="periodsCursor" type="button" class="ghost wide" :disabled="periodsLoading" @click="loadPeriods(true)">{{tr('loadMorePeriods')}}</button>
    </AppDrawer>
    <BaseDialog :open="!!stopping" :dismissible="!stopBusy" :aria-labelledby="`${fieldId}-stop-title`" @close="stopping=undefined"><section v-if="stopping" class="billing-dialog"><header><div><h2 :id="`${fieldId}-stop-title`">{{tr('stopSubscription')}}</h2><p>{{stopping.name}} · {{tr('chooseFinalBilling')}}</p></div><button class="icon-button" :aria-label="tr('close')" :disabled="stopBusy" @click="stopping=undefined" type="button">×</button></header><div v-if="dates.length" class="billing-dates"><label :for="`${fieldId}-12-${date}`" v-for="date in dates" :key="date" :class="{selected:chosenDate===date}"><input :id="`${fieldId}-12-${date}`" v-model="chosenDate" type="radio" :value="date"><span><strong>{{viewerDate(date)}}</strong><small>{{pastStopDate(date)?tr('subscriptionPastPeriod'):tr('finalBilling')}}</small><small v-if="stopping.groupId">{{originalTime(stopping,date)}}</small></span></label></div><EmptyState v-else :title="tr('noBillingDates')" :description="tr('subscriptionDesc')"/><button v-if="cursor" class="ghost wide" :disabled="datesLoading" @click="loadDates(true)" type="button">{{tr('loadMore')}}</button><div class="form-actions"><button class="ghost" :disabled="stopBusy" @click="stopping=undefined" type="button">{{tr('cancel')}}</button><p v-if="stopError" class="form-error" role="alert">{{stopError}}</p><button class="primary" :disabled="!chosenDate||stopBusy" @click="confirmStop" type="button">{{stopBusy?tr('processing'):tr('confirm')}}</button></div></section></BaseDialog>
    <SourceDialog :open="!!sourceItem" kind="subscriptions" :group="sourceItem?itemGroup(sourceItem):undefined" :currency="sourceItem?.currency||'TWD'" @close="sourceItem=undefined"/><ConfirmDialog :open="!!pendingDelete" :title="pendingDelete?tr('deleteSubscriptionConfirm',{name:pendingDelete.name}):''" :description="tr('deleteSubscriptionAttachmentsWarning')" danger @cancel="pendingDelete=undefined" @confirm="remove"/>
  </section>
</template>
<style scoped>
.period-failed{background:color-mix(in srgb,var(--danger) 6%,transparent)}
.period-splits{display:flex;flex-wrap:wrap;gap:4px 10px}
.period-splits>span{white-space:nowrap}
.backfill-check{display:flex;align-items:center;gap:8px;margin-top:12px}
.backfill-check input{width:16px;height:16px;margin:0;accent-color:var(--brand)}
</style>
