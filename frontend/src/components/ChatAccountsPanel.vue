<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useId } from 'vue'
import { ApiClient } from '../api/client'
import { ChatSettingsApi, chatPlatformName, type ChatIdentity, type ChatLinkCode } from '../api/chat'
import { localizeError } from '../api/errorMessage'
import { useAuthStore } from '../stores/auth'
import { useI18n } from '../i18n'
import ConfirmDialog from './ConfirmDialog.vue'

const auth = useAuthStore()
const { tr, formatDate } = useI18n()
const api = new ChatSettingsApi(new ApiClient(() => auth.token, auth.logout))
const titleId = useId(), commandId = useId()

const code = ref<ChatLinkCode | null>(null), codeBusy = ref(false), codeError = ref(''), copied = ref(false)
const now = ref(Date.now())
const expired = computed(() => !!code.value && Date.parse(code.value.expiresAt) <= now.value)
let timer: ReturnType<typeof setInterval> | undefined

async function generate() {
  if (codeBusy.value) return
  codeBusy.value = true
  codeError.value = ''
  copied.value = false
  try {
    code.value = await api.issueLinkCode()
    now.value = Date.now()
    timer ??= setInterval(() => { now.value = Date.now() }, 5000)
  } catch (reason) { codeError.value = localizeError(reason, tr) }
  finally { codeBusy.value = false }
}

async function copy() {
  if (!code.value) return
  try { await navigator.clipboard.writeText(code.value.command); copied.value = true } catch { /* the command stays selectable */ }
}

const identities = ref<ChatIdentity[]>([]), loading = ref(false), loadError = ref('')
async function load() {
  loading.value = true
  loadError.value = ''
  try { identities.value = await api.identities() }
  catch (reason) { loadError.value = localizeError(reason, tr) }
  finally { loading.value = false }
}

const pending = ref<ChatIdentity | null>(null), removeError = ref('')
function askRemove(identity: ChatIdentity) { removeError.value = ''; pending.value = identity }
async function remove() {
  const identity = pending.value
  if (!identity) return
  removeError.value = ''
  try {
    await api.removeIdentity(identity.id)
    identities.value = identities.value.filter(value => value.id !== identity.id)
    pending.value = null
  } catch (reason) { removeError.value = localizeError(reason, tr) }
}

onMounted(load)
onBeforeUnmount(() => clearInterval(timer))
</script>

<template>
  <section id="profile-chat" class="card form-card profile-chat" :aria-labelledby="titleId">
    <div>
      <p class="eyebrow">{{ tr('chatAccounts') }}</p>
      <h2 :id="titleId">{{ tr('chatAccounts') }}</h2>
      <p class="setting-description">{{ tr('chatAccountsDesc') }}</p>
    </div>
    <button type="button" class="primary chat-generate" :disabled="codeBusy" @click="generate">{{ codeBusy ? tr('processing') : tr('chatGenerateCode') }}</button>
    <p v-if="codeError" class="form-error" role="alert">{{ codeError }}</p>
    <div v-if="code" class="chat-code" role="status">
      <p v-if="expired" class="form-error">{{ tr('chatCodeExpired') }}</p>
      <template v-else>
        <label :for="commandId">{{ tr('chatCodeLabel') }}</label>
        <div class="chat-command">
          <input :id="commandId" :value="code.command" readonly autocomplete="off" spellcheck="false">
          <button type="button" class="ghost chat-copy" @click="copy">{{ copied ? tr('chatCopied') : tr('chatCopy') }}</button>
        </div>
        <ol>
          <li>{{ tr('chatCodeStep1', { command: code.command }) }}</li>
          <li>{{ tr('chatCodeStep2') }}</li>
          <li>{{ tr('chatCodeStep3', { command: code.command }) }}</li>
        </ol>
        <p class="field-help">{{ tr('chatCodeExpiry', { time: formatDate(code.expiresAt, { timeStyle: 'short' }) }) }}</p>
        <p class="notice">{{ tr('chatCodeWarning') }}</p>
      </template>
    </div>
    <div class="chat-list-heading">
      <h3>{{ tr('chatLinkedList') }}</h3>
      <button type="button" class="ghost chat-refresh" :disabled="loading" @click="load">{{ tr('chatRefresh') }}</button>
    </div>
    <p v-if="loadError" class="form-error" role="alert">{{ loadError }}</p>
    <div v-else class="rows">
      <div v-for="identity in identities" :key="identity.id" class="row">
        <div class="grow"><strong>{{ identity.displayName || chatPlatformName(identity.platform) }}</strong><small>{{ chatPlatformName(identity.platform) }} · {{ tr('chatLinkedOn', { date: formatDate(identity.createdAt) }) }}</small></div>
        <button type="button" class="ghost danger-text" @click="askRemove(identity)">{{ tr('chatUnlink') }}</button>
      </div>
      <p v-if="!identities.length && !loading" class="empty-inline">{{ tr('chatNoIdentities') }}</p>
    </div>
    <ConfirmDialog :open="!!pending" :title="tr('chatUnlinkConfirm', { name: pending?.displayName || chatPlatformName(pending?.platform ?? '') })" :description="tr('chatUnlinkHelp')" :confirm-label="tr('chatUnlink')" :error="removeError" danger @cancel="pending = null" @confirm="remove" />
  </section>
</template>

<style scoped>
.chat-code { display: grid; gap: 8px; min-width: 0; }
.chat-command { display: flex; gap: 8px; flex-wrap: wrap; }
.chat-command input { flex: 1 1 12rem; min-width: 0; font-family: ui-monospace, monospace; }
.chat-code ol { margin: 0; padding-left: 1.25rem; display: grid; gap: 4px; overflow-wrap: anywhere; }
.chat-code p { margin: 0; }
.chat-list-heading { display: flex; justify-content: space-between; align-items: center; gap: 8px; }
.chat-list-heading h3 { margin: 0; font-size: 1rem; }
.chat-generate { justify-self: start; }
</style>
