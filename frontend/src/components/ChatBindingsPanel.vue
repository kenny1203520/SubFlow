<script setup lang="ts">
import { ref, useId, watch } from 'vue'
import { ApiClient } from '../api/client'
import { ChatSettingsApi, chatPlatformName, type ChatBinding } from '../api/chat'
import { localizeError } from '../api/errorMessage'
import { useAuthStore } from '../stores/auth'
import { useI18n } from '../i18n'
import ConfirmDialog from './ConfirmDialog.vue'

const props = defineProps<{ groupId: string; canManage: boolean }>()
const auth = useAuthStore()
const { tr, formatDate } = useI18n()
const api = new ChatSettingsApi(new ApiClient(() => auth.token, auth.logout))
const titleId = useId(), fieldId = useId()

const bindings = ref<ChatBinding[]>([]), loading = ref(false), error = ref(''), busy = ref('')
let request = 0

async function load() {
  const current = ++request
  bindings.value = []
  error.value = ''
  if (!props.groupId) return
  loading.value = true
  try {
    const result = await api.bindings(props.groupId)
    if (current === request) bindings.value = result
  } catch (reason) { if (current === request) error.value = localizeError(reason, tr) }
  finally { if (current === request) loading.value = false }
}

async function togglePush(binding: ChatBinding, event: Event) {
  const input = event.target as HTMLInputElement
  busy.value = binding.id
  error.value = ''
  try { binding.pushEnabled = (await api.setPush(binding.groupId, binding.id, input.checked)).pushEnabled }
  catch (reason) { error.value = localizeError(reason, tr) }
  finally { input.checked = binding.pushEnabled; busy.value = '' }
}

const pending = ref<ChatBinding | null>(null), removeError = ref('')
function askRemove(binding: ChatBinding) { removeError.value = ''; pending.value = binding }
async function remove() {
  const binding = pending.value
  if (!binding) return
  removeError.value = ''
  try {
    await api.unbind(binding.groupId, binding.id)
    bindings.value = bindings.value.filter(value => value.id !== binding.id)
    pending.value = null
  } catch (reason) { removeError.value = localizeError(reason, tr) }
}

watch(() => props.groupId, () => { pending.value = null; void load() }, { immediate: true })
</script>

<template>
  <section class="card form-card settings-form" :aria-labelledby="titleId">
    <div><h2 :id="titleId">{{ tr('chatGroupChats') }}</h2><p class="setting-description">{{ tr('chatGroupChatsDesc') }}</p></div>
    <p v-if="loading" role="status">{{ tr('processing') }}</p>
    <p v-if="error" class="form-error" role="alert">{{ error }} <button type="button" class="ghost" @click="load">{{ tr('retry') }}</button></p>
    <div class="rows">
      <div v-for="binding in bindings" :key="binding.id" class="row chat-binding">
        <div class="grow"><strong>{{ chatPlatformName(binding.platform) }}</strong><small>{{ tr('chatBoundOn', { date: formatDate(binding.createdAt) }) }}</small></div>
        <label :for="`${fieldId}-${binding.id}`" class="check"><input :id="`${fieldId}-${binding.id}`" type="checkbox" :checked="binding.pushEnabled" :disabled="!canManage || busy === binding.id" @change="togglePush(binding, $event)"><span>{{ tr('chatPush') }}</span></label>
        <button v-if="canManage" type="button" class="ghost danger-text" @click="askRemove(binding)">{{ tr('chatUnbind') }}</button>
      </div>
      <p v-if="!bindings.length && !loading && !error" class="empty-inline">{{ tr('chatNoBindings') }}</p>
    </div>
    <ConfirmDialog :open="!!pending" :title="tr('chatUnbindConfirm', { platform: chatPlatformName(pending?.platform ?? '') })" :confirm-label="tr('chatUnbind')" :error="removeError" danger @cancel="pending = null" @confirm="remove" />
  </section>
</template>

<style scoped>
.chat-binding { flex-wrap: wrap; }
.chat-binding .grow { flex: 1 1 10rem; }
</style>
