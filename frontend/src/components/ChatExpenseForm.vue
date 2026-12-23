<script setup lang="ts">
import { computed, reactive, ref, useId } from 'vue'
import { amountStep } from '../api/money'
import { localizeError } from '../api/errorMessage'
import { splitStrategies } from '../api/splitStrategies'
import type { Membership } from '../api/types'
import type { ChatContext, ChatExpense, ChatExpenseInput } from '../chatWeb/client'
import { draftError, draftInput, draftMemberIds, newDraft, selfMemberId } from '../chatWeb/expenseDraft'
import { useI18n } from '../i18n'
import CategorySelect from './CategorySelect.vue'
import CurrencySelect from './CurrencySelect.vue'
import PayerSelect from './PayerSelect.vue'

const props = defineProps<{ context: ChatContext; expense?: ChatExpense; save: (input: ChatExpenseInput) => Promise<void> }>()
const emit = defineEmits<{ saved: []; cancel: [] }>()
const { tr } = useI18n()
const id = useId()

const draft = reactive(newDraft(props.context, props.expense))
const names = computed(() => new Map(props.context.members.map(member => [member.id, member.name])))
const selfId = selfMemberId(props.context)
const memberName = (memberId: string) => names.value.get(memberId) ?? (memberId === selfId ? tr('chatWebMe') : tr('chatWebUnknownMember'))
const memberIds = draftMemberIds(props.context, props.expense)
// A newcomer is offered as a payer too, though not yet in the member list.
const payers = computed(() => (props.context.me.memberId ? memberIds : [selfId, ...props.context.members.map(member => member.id)])
  .filter(memberId => names.value.has(memberId) || memberId === selfId)
  .map(memberId => ({ userId: memberId, user: { name: memberName(memberId) } }) as unknown as Membership))
const currencies = computed(() => [...new Set([props.context.group.currency, draft.currency, 'TWD', 'USD', 'JPY', 'EUR', 'CNY', 'HKD', 'KRW', 'GBP', 'SGD', 'THB', 'AUD', 'CAD', 'CHF', 'VND', 'MYR'])].map(code => ({ code, digits: 2 })))
const strategy = computed(() => splitStrategies[draft.splitMode])
const problem = computed(() => draftError(draft, props.context))

const saving = ref(false), error = ref(''), attempted = ref(false)
async function submit() {
  if (saving.value) return
  attempted.value = true
  error.value = ''
  if (problem.value) return
  saving.value = true
  try {
    await props.save(draftInput(draft, props.context, props.expense))
    emit('saved')
  } catch (reason) { error.value = localizeError(reason, tr) }
  finally { saving.value = false }
}
</script>

<template>
  <form class="card form-card chat-expense-form" novalidate :aria-labelledby="`${id}-heading`" @submit.prevent="submit">
    <h2 :id="`${id}-heading`">{{ expense ? tr('chatWebEdit') : tr('chatWebAdd') }}</h2>
    <label :for="`${id}-title`">{{ tr('item') }}<input :id="`${id}-title`" v-model="draft.title" required maxlength="200" autocomplete="off"></label>
    <label :for="`${id}-amount`">{{ tr('amount') }}<input :id="`${id}-amount`" v-model="draft.amount" type="number" inputmode="decimal" required :min="amountStep(draft.currency)" :step="amountStep(draft.currency)"></label>
    <div class="semantic-field"><span>{{ tr('currency') }}</span><CurrencySelect :id="`${id}-currency`" v-model="draft.currency" :currencies="currencies" :label="tr('currency')" /></div>
    <template v-if="draft.currency !== context.group.currency">
      <label :for="`${id}-rate-mode`">{{ tr('exchangeRate') }}<select :id="`${id}-rate-mode`" v-model="draft.rateMode"><option value="automatic">{{ tr('automaticRate') }}</option><option value="manual">{{ tr('manualRate') }}</option></select></label>
      <label v-if="draft.rateMode === 'manual'" :for="`${id}-rate`">{{ tr('manualRate') }} (1 {{ draft.currency }} = ? {{ context.group.currency }})<input :id="`${id}-rate`" v-model="draft.exchangeRate" inputmode="decimal" autocomplete="off"></label>
    </template>
    <div class="semantic-field"><span>{{ tr('payer') }}</span><PayerSelect :id="`${id}-payer`" v-model="draft.paidBy" :members="payers" :self-id="selfId" :label="tr('payer')" /></div>
    <label :for="`${id}-date`">{{ tr('date') }}<input :id="`${id}-date`" v-model="draft.date" type="date" required></label>
    <div class="semantic-field"><span>{{ tr('category') }}</span><CategorySelect :id="`${id}-category`" v-model="draft.categoryId" :categories="context.categories" :label="tr('category')" :allow-create="false" /></div>
    <label :for="`${id}-split`">{{ tr('splitMode') }}<select :id="`${id}-split`" v-model="draft.splitMode" @change="draft.values = {}"><option v-for="(option, mode) in splitStrategies" :key="mode" :value="mode">{{ tr(option.labelKey) }}</option></select></label>
    <fieldset class="split-editor">
      <legend>{{ tr('participants') }}</legend>
      <label v-for="memberId in memberIds" :key="memberId" :for="`${id}-member-${memberId}`" class="split-member">
        <input :id="`${id}-member-${memberId}`" v-model="draft.participants[memberId]" type="checkbox">
        <span>{{ memberName(memberId) }}</span>
        <input v-if="draft.participants[memberId] && strategy.hasInput" v-model="draft.values[memberId]" type="number" inputmode="decimal" :min="strategy.min" :placeholder="strategy.placeholder" :step="strategy.step(draft.currency)" :aria-label="memberName(memberId)">
      </label>
    </fieldset>
    <label :for="`${id}-notes`">{{ tr('notes') }}<textarea :id="`${id}-notes`" v-model="draft.notes" rows="3" maxlength="2000"></textarea></label>
    <p v-if="attempted && problem" class="form-error" role="alert">{{ tr(problem) }}</p>
    <p v-if="error" class="form-error" role="alert">{{ error }}</p>
    <div class="form-actions">
      <button type="button" class="ghost" :disabled="saving" @click="emit('cancel')">{{ tr('cancel') }}</button>
      <button type="submit" class="primary" :disabled="saving">{{ saving ? tr('processing') : tr('saveRecord') }}</button>
    </div>
  </form>
</template>
