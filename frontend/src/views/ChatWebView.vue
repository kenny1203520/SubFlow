<script setup lang="ts">
import { onMounted, ref, useId, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { localizeError } from '../api/errorMessage'
import { categoryLabel } from '../category'
import { ChatWebClient, type ChatBalances, type ChatContext, type ChatExpense, type ChatExpenseInput, type ChatExpensePage } from '../chatWeb/client'
import { ChatEntryError, readChatEntry, sessionRequest } from '../chatWeb/entry'
import { useI18n, type TranslationKey } from '../i18n'
import ChatExpenseForm from '../components/ChatExpenseForm.vue'
import LanguageSwitcher from '../components/LanguageSwitcher.vue'
import MoneyValue from '../components/MoneyValue.vue'
import Pagination from '../components/Pagination.vue'
import ThemeSwitcher from '../components/ThemeSwitcher.vue'

const route = useRoute(), router = useRouter()
const { tr, formatDate } = useI18n()
const tabId = useId()

type Tab = 'balances' | 'expenses'
const tab = ref<Tab>('balances')
const status = ref<'loading' | 'ready' | 'failed'>('loading')
const failure = ref(''), canRetry = ref(false)
const context = ref<ChatContext>()
const balances = ref<ChatBalances>({ balances: [], suggestions: [] })
const expenses = ref<ChatExpensePage>({ items: [] })
const loadError = ref('')
// null: no form open. An undefined expense is a new one.
const editing = ref<{ expense?: ChatExpense } | null>(null)

function end(message: string) {
  context.value = undefined
  editing.value = null
  failure.value = message
  canRetry.value = false
  status.value = 'failed'
}

const client = new ChatWebClient(() => end(tr('chatErrorSessionInvalid')))

const entryErrors: Record<ChatEntryError['reason'], TranslationKey> = {
  unsupported: 'chatWebUnsupported', line_unavailable: 'chatWebLineUnavailable', credential: 'chatErrorCredential',
}

function describe(reason: unknown) {
  if (reason instanceof ChatEntryError) return tr(entryErrors[reason.reason])
  // The generic "unauthorized" text is about attachments; here the platform refused the credential.
  if ((reason as { code?: string })?.code === 'unauthorized') return tr('chatErrorCredential')
  return localizeError(reason, tr)
}

async function refresh() {
  loadError.value = ''
  try {
    const [group, summary, page] = await Promise.all([client.context(), client.balances(), client.expenses(expenses.value.meta?.page ?? 1)])
    context.value = group
    balances.value = summary
    expenses.value = page
    status.value = 'ready'
  } catch (reason) {
    if (!client.hasSession) return
    if (status.value === 'ready') { loadError.value = describe(reason); return }
    failure.value = describe(reason)
    canRetry.value = true
    status.value = 'failed'
  }
}

async function start() {
  status.value = 'loading'
  // Read before anything can change the address.
  const entry = readChatEntry(window.location.hash || route.hash, window.location.search)
  if (entry) {
    try {
      // Drops the fragment and query, and with them the code or credential.
      await client.open(await sessionRequest(entry, () => router.replace({ name: 'chat-web' })))
    } catch (reason) {
      end(describe(reason))
      return
    }
  } else if (!client.hasSession) {
    end(tr('chatWebNoEntry'))
    return
  }
  await refresh()
}

async function showPage(page: number) {
  loadError.value = ''
  try { expenses.value = await client.expenses(page) }
  catch (reason) { loadError.value = describe(reason) }
}

async function saveExpense(input: ChatExpenseInput) {
  const id = editing.value?.expense?.id
  if (id) await client.updateExpense(id, input)
  else await client.createExpense(input)
}

async function saved() {
  editing.value = null
  tab.value = 'expenses'
  if (expenses.value.meta) expenses.value.meta.page = 1
  await refresh()
}

const payerName = (memberId: string) => context.value?.members.find(member => member.id === memberId)?.name ?? tr('chatWebUnknownMember')
const expenseDate = (value: string) => formatDate(value, { dateStyle: 'medium', timeZone: context.value?.group.timezone })

onMounted(start)
// A second link opened in the same tab only changes the fragment.
watch(() => route.hash, hash => { if (hash && status.value !== 'loading' && readChatEntry(hash)) { editing.value = null; context.value = undefined; void start() } })
</script>

<template>
  <main class="chat-web">
    <header class="chat-web-header">
      <div class="chat-web-title">
        <p class="eyebrow">{{ tr('chatWebTitle') }}</p>
        <h1>{{ context?.group.name ?? 'SubFlow' }}</h1>
        <small v-if="context">{{ tr('chatWebSignedInAs', { name: context.me.name }) }}<template v-if="!context.me.linked"> · {{ tr('chatWebGuest') }}</template></small>
      </div>
      <div class="chat-web-actions"><ThemeSwitcher /><LanguageSwitcher /></div>
    </header>

    <p v-if="status === 'loading'" class="notice" role="status">{{ tr('chatWebOpening') }}</p>
    <section v-else-if="status === 'failed'" class="card chat-web-failure" role="alert">
      <p>{{ failure }}</p>
      <button v-if="canRetry" type="button" class="primary" @click="start">{{ tr('retry') }}</button>
      <p v-else class="field-help">{{ tr('chatWebReopen') }}</p>
    </section>

    <template v-else-if="context">
      <ChatExpenseForm v-if="editing" :key="editing.expense?.id ?? 'new'" :context="context" :expense="editing.expense" :save="saveExpense" @saved="saved" @cancel="editing = null" />
      <template v-else>
        <button type="button" class="primary chat-web-add" @click="editing = {}">{{ tr('chatWebAdd') }}</button>
        <nav class="chat-web-tabs" :aria-label="tr('chatWebViews')">
          <button v-for="name in (['balances', 'expenses'] as const)" :id="`${tabId}-${name}`" :key="name" type="button" :class="tab === name ? 'primary' : 'ghost'" :aria-pressed="tab === name" :data-tab="name" @click="tab = name">{{ name === 'balances' ? tr('chatWebBalances') : tr('chatWebExpenses') }}</button>
        </nav>
        <p v-if="loadError" class="form-error" role="alert">{{ loadError }} <button type="button" class="ghost" @click="refresh">{{ tr('retry') }}</button></p>

        <template v-if="tab === 'balances'">
          <section class="card" :aria-labelledby="`${tabId}-balances`">
            <ul class="chat-web-list">
              <li v-for="balance in balances.balances" :key="balance.userId">
                <div><strong>{{ balance.name }}</strong><small>{{ balance.amountMinor > 0 ? tr('receivable') : balance.amountMinor < 0 ? tr('payable') : tr('settled') }}</small></div>
                <MoneyValue :amount="Math.abs(balance.amountMinor)" :currency="context.group.currency" />
              </li>
            </ul>
          </section>
          <section class="card">
            <h2>{{ tr('chatWebSuggestions') }}</h2>
            <ul v-if="balances.suggestions.length" class="chat-web-list">
              <li v-for="suggestion in balances.suggestions" :key="`${suggestion.fromUserId}-${suggestion.toUserId}`">
                <span>{{ tr('chatWebPays', { from: suggestion.fromName, to: suggestion.toName }) }}</span>
                <MoneyValue :amount="suggestion.amountMinor" :currency="suggestion.currency" />
              </li>
            </ul>
            <p v-else class="empty-inline">{{ tr('chatWebNoSuggestions') }}</p>
          </section>
        </template>

        <section v-else class="card" :aria-labelledby="`${tabId}-expenses`">
          <ul v-if="expenses.items.length" class="chat-web-list">
            <li v-for="expense in expenses.items" :key="expense.id">
              <div>
                <strong>{{ expense.title }}</strong>
                <small>{{ expenseDate(expense.incurredOn) }} · {{ tr('chatWebPaidBy', { name: payerName(expense.paidBy) }) }} · {{ categoryLabel(expense.categoryInfo, expense.category, tr) }}</small>
              </div>
              <div class="chat-web-amount">
                <MoneyValue :amount="expense.amountMinor" :currency="expense.currency" />
                <button v-if="expense.editable" type="button" class="ghost chat-web-edit" :aria-label="tr('chatWebEditNamed', { title: expense.title })" @click="editing = { expense }">{{ tr('edit') }}</button>
              </div>
            </li>
          </ul>
          <p v-else class="empty-inline">{{ tr('chatWebNoExpenses') }}</p>
          <Pagination :meta="expenses.meta" @page="showPage" />
        </section>
      </template>
    </template>
  </main>
</template>

<style scoped>
.chat-web { box-sizing: border-box; display: grid; grid-template-columns: minmax(0, 1fr); align-content: start; gap: 12px; width: 100%; max-width: 40rem; min-height: 100vh; margin: 0 auto; padding: max(12px, env(safe-area-inset-top)) max(12px, env(safe-area-inset-right)) max(24px, env(safe-area-inset-bottom)) max(12px, env(safe-area-inset-left)); }
.chat-web-header { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: flex-start; gap: 8px; }
.chat-web-title { min-width: 0; overflow-wrap: anywhere; }
.chat-web-title h1 { margin: 0; font-size: 1.4rem; }
.chat-web-title p { margin: 0; }
.chat-web-title small { color: var(--muted); }
.chat-web-actions { display: flex; gap: 8px; }
.chat-web-tabs { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
.chat-web-list { list-style: none; margin: 0; padding: 0; }
.chat-web-list li { display: flex; justify-content: space-between; align-items: center; gap: 12px; padding: 10px 0; border-top: 1px solid var(--line); }
.chat-web-list li:first-child { border-top: 0; }
.chat-web-list li > div:first-child { min-width: 0; overflow-wrap: anywhere; }
.chat-web-list small { display: block; color: var(--muted); }
.chat-web-amount { display: flex; flex-direction: column; align-items: flex-end; gap: 4px; }
</style>
