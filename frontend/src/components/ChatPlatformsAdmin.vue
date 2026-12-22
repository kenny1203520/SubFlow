<script setup lang="ts">
import { onMounted, reactive, ref, useId } from 'vue'
import { ApiClient } from '../api/client'
import { ChatSettingsApi, chatFieldKeys, chatPlatformName, type ChatPlatform, type ChatPlatformField } from '../api/chat'
import { localizeError } from '../api/errorMessage'
import { useAuthStore } from '../stores/auth'
import { useI18n } from '../i18n'
import PasswordField from './PasswordField.vue'

const auth = useAuthStore()
const { tr, trMaybe } = useI18n()
const api = new ChatSettingsApi(new ApiClient(() => auth.token, auth.logout))
const fieldId = useId()

interface PlatformForm {
  platform: ChatPlatform
  enabled: boolean
  values: Record<string, string>
  saving: boolean
  saved: boolean
  error: string
}
const forms = ref<PlatformForm[]>([])
const loading = ref(true), loadError = ref('')

// Secrets always start empty: the server never sends them back.
function toForm(platform: ChatPlatform): PlatformForm {
  const values = Object.fromEntries(platform.fields.map(field => [field.key, field.secret ? '' : platform.settings[field.key] ?? '']))
  return { platform, enabled: platform.enabled, values, saving: false, saved: false, error: '' }
}

function fieldLabel(field: ChatPlatformField) {
  const key = chatFieldKeys(field.key).label
  const label = trMaybe(key)
  return label === key ? field.key : label
}

function fieldHelp(field: ChatPlatformField) {
  const key = chatFieldKeys(field.key).help
  const help = trMaybe(key)
  return help === key ? '' : help
}

const secretHelp = (form: PlatformForm, field: ChatPlatformField) =>
  `${form.platform.secretsSet[field.key] ? tr('chatSecretStored') : tr('chatSecretEmpty')} ${fieldHelp(field)}`.trim()

const webhookUrl = (platform: ChatPlatform) => new URL(platform.webhookPath, window.location.origin).toString()

async function load() {
  loading.value = true
  loadError.value = ''
  try { forms.value = (await api.platforms()).map(platform => reactive(toForm(platform))) }
  catch (reason) { loadError.value = localizeError(reason, tr) }
  finally { loading.value = false }
}

async function save(form: PlatformForm) {
  if (form.saving) return
  form.error = ''
  form.saved = false
  const { fields, secretsSet, platform } = form.platform
  const missing = form.enabled && fields.find(field => field.required && !form.values[field.key]?.trim() && !(field.secret && secretsSet[field.key]))
  if (missing) { form.error = tr('chatSecretRequired', { field: fieldLabel(missing) }); return }
  const secrets: Record<string, string> = {}, settings: Record<string, string> = {}
  for (const field of fields) {
    const value = form.values[field.key]?.trim() ?? ''
    if (!field.secret) settings[field.key] = value
    else if (value) secrets[field.key] = value
  }
  form.saving = true
  try {
    Object.assign(form, toForm(await api.savePlatform(platform, { enabled: form.enabled, secrets, settings })), { saved: true })
  } catch (reason) { form.error = localizeError(reason, tr) }
  finally { form.saving = false }
}

onMounted(load)
</script>

<template>
  <div class="admin-stack">
    <p class="setting-description">{{ tr('chatPlatformsDesc') }}</p>
    <p v-if="loading" class="notice" role="status">{{ tr('processing') }}</p>
    <section v-else-if="loadError" class="card resource-error" role="alert"><p>{{ loadError }}</p><button type="button" class="ghost" @click="load">{{ tr('retry') }}</button></section>
    <p v-else-if="!forms.length" class="card empty-inline">{{ tr('chatNoPlatforms') }}</p>
    <form v-for="form in forms" v-else :key="form.platform.platform" class="card form-card admin-form" :data-platform="form.platform.platform" @submit.prevent="save(form)">
      <h2>{{ chatPlatformName(form.platform.platform) }}</h2>
      <label :for="`${fieldId}-${form.platform.platform}-enabled`" class="check"><input :id="`${fieldId}-${form.platform.platform}-enabled`" v-model="form.enabled" type="checkbox"><span>{{ tr('chatPlatformEnabled') }}</span></label>
      <label :for="`${fieldId}-${form.platform.platform}-webhook`">{{ tr('chatWebhookUrl') }}<input :id="`${fieldId}-${form.platform.platform}-webhook`" :value="webhookUrl(form.platform)" readonly autocomplete="off" spellcheck="false"></label>
      <p class="field-help">{{ tr('chatWebhookHelp') }}</p>
      <template v-for="field in form.platform.fields" :key="field.key">
        <PasswordField v-if="field.secret" v-model="form.values[field.key]!" :label="fieldLabel(field)" autocomplete="off" :help="secretHelp(form, field)" />
        <label v-else :for="`${fieldId}-${form.platform.platform}-${field.key}`">{{ fieldLabel(field) }}<input :id="`${fieldId}-${form.platform.platform}-${field.key}`" v-model="form.values[field.key]" :name="field.key" autocomplete="off" maxlength="2048" :required="form.enabled && field.required"></label>
        <p v-if="!field.secret && fieldHelp(field)" class="field-help">{{ fieldHelp(field) }}</p>
      </template>
      <p v-if="form.error" class="form-error" role="alert">{{ form.error }}</p>
      <div class="form-actions"><button class="primary" type="submit" :disabled="form.saving">{{ form.saving ? tr('processing') : tr('saveChanges') }}</button><span v-if="form.saved" class="success" role="status">{{ tr('saved') }}</span></div>
    </form>
  </div>
</template>
