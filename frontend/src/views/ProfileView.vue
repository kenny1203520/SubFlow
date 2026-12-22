<script setup lang="ts">
import { computed, onMounted, reactive, ref , useId} from 'vue'
import { ProviderLinkedElsewhereError, useAuthStore } from '../stores/auth'
import { useSetupStore } from '../stores/setup'
import { useI18n } from '../i18n'
import { useTheme } from '../theme'
import TimezoneSelect from '../components/TimezoneSelect.vue'
import CurrencySelect from '../components/CurrencySelect.vue'
import { useWorkspaceStore } from '../stores/workspace'
import { useToastStore } from '../stores/toast'
import CategoryManagement from '../components/CategoryManagement.vue'
import { pb } from '../pocketbase'
import { ApiClient } from '../api/client'
import type { Contact } from '../api/types'
import CaptchaChallenge from '../components/CaptchaChallenge.vue'
import OAuthProviderLogo from '../components/OAuthProviderLogo.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import ChatAccountsPanel from '../components/ChatAccountsPanel.vue'
import { localizeError } from '../api/errorMessage'
import type { OAuthProviderInfo } from '../stores/auth'

const a11yId = useId()
const auth = useAuthStore(), setup = useSetupStore(), workspace=useWorkspaceStore(), toast = useToastStore(), saved = ref(false), resetSent = ref(false), resetBusy = ref(false), resetError = ref(''), resetCaptchaToken = ref(''), newEmail = ref(''), emailChangeBusy = ref(false), emailChangeSent = ref(false), emailChangeError = ref(''), { t, tr } = useI18n(), { preference, setTheme } = useTheme()
const form = reactive({ name: String(auth.record?.name || ''), timezone: String(auth.record?.timezone || Intl.DateTimeFormat().resolvedOptions().timeZone), default_currency:String(auth.record?.defaultCurrency||'TWD') })
const profileBusy = ref(false), profileError = ref('')
async function submit() {
  if (profileBusy.value) return
  profileBusy.value = true
  profileError.value = ''
  try { await auth.updateProfile(form); saved.value = true; setTimeout(() => saved.value = false, 1800) }
  catch (reason) { profileError.value = localizeError(reason, tr) }
  finally { profileBusy.value = false }
}
const passwordResetCaptcha = computed(()=>setup.status.captchaFlows?.passwordReset)
const passwordResetCaptchaEnabled = computed(()=>!!passwordResetCaptcha.value?.enabled)
const resetCaptchaRef = ref<{ solve: () => Promise<string>; reset: () => void } | null>(null)
async function resetPassword() {
  if (!auth.record?.email) return
  resetBusy.value = true
  resetError.value = ''
  resetSent.value = false
  try {
    const token = passwordResetCaptchaEnabled.value ? (passwordResetCaptcha.value?.trigger === 'submit' ? await (resetCaptchaRef.value?.solve() || Promise.resolve('')) : resetCaptchaToken.value) : ''
    await auth.requestPasswordReset(String(auth.record.email), token)
    resetSent.value = true
  } catch {
    resetError.value = tr('resetEmailRequestFailed')
  } finally {
    resetCaptchaToken.value = ''
    resetCaptchaRef.value?.reset()
    resetBusy.value = false
  }
}
async function requestEmailChange() {
  emailChangeBusy.value = true
  emailChangeError.value = ''
  emailChangeSent.value = false
  try {
    await auth.requestEmailChange(newEmail.value.trim())
    emailChangeSent.value = true
    newEmail.value = ''
  } catch {
    emailChangeError.value = tr('emailChangeRequestFailed')
  } finally { emailChangeBusy.value = false }
}

const contactClient = new ApiClient(() => pb.authStore.token, () => {})
const contacts = ref<Contact[]>([])
const contactForm = reactive({ id: '', name: '', email: '' })
const contactNameId = useId(), contactEmailId = useId(), contactSearchId = useId()
const contactBusy = ref(false)
const contactSearch = ref('')
const filteredContacts = computed(() => contacts.value.filter(contact => !contactSearch.value || (contact.name + contact.email).toLowerCase().includes(contactSearch.value.toLowerCase())))
const contactError = ref(''), contactsFailed = ref(false)
async function loadContacts() {
  contactError.value = ''
  contactsFailed.value = false
  try { contacts.value = (await contactClient.get<Contact[]>('/personal/contacts')).data }
  catch (reason) { contactsFailed.value = true; contactError.value = localizeError(reason, tr) }
}
function editContact(contact: Contact) { Object.assign(contactForm, { id: contact.id, name: contact.name, email: contact.email }) }
function resetContact() { Object.assign(contactForm, { id: '', name: '', email: '' }) }
async function saveContact() { contactBusy.value = true; try { const result = contactForm.id ? await contactClient.patch<Contact>('/personal/contacts/' + contactForm.id, { name: contactForm.name, email: contactForm.email }) : await contactClient.post<Contact>('/personal/contacts', { name: contactForm.name, email: contactForm.email }); const index = contacts.value.findIndex(value => value.id === result.data.id); if (index >= 0) contacts.value[index] = result.data; else contacts.value.push(result.data); resetContact(); contactError.value = '' } catch (reason) { contactError.value = localizeError(reason, tr, 'contactSaveFailed') } finally { contactBusy.value = false } }
const pendingContactDelete = ref<Contact | null>(null), contactDeleteError = ref('')
function deleteContact(contact: Contact) { contactDeleteError.value = ''; pendingContactDelete.value = contact }
async function confirmDeleteContact() {
  const contact = pendingContactDelete.value
  if (!contact) return
  contactDeleteError.value = ''
  try {
    await contactClient.delete('/personal/contacts/' + contact.id)
    contacts.value = contacts.value.filter(value => value.id !== contact.id)
    pendingContactDelete.value = null
  } catch (reason) { contactDeleteError.value = localizeError(reason, tr) }
}
const providers = ref<OAuthProviderInfo[]>([])
const linkedProviders = ref<Set<string>>(new Set())
const providerBusy = reactive<Record<string, boolean>>({})
async function loadProviders() {
  try {
    providers.value = await auth.oauthProviders()
    linkedProviders.value = new Set((await auth.listLinkedProviders()).map(p => p.provider))
  } catch { /* provider list is a nice-to-have; leave the card empty on failure */ }
}
onMounted(async()=>{ try { await setup.refresh() } finally { await loadProviders(); await loadContacts() } })
async function toggleProvider(name: string) {
  providerBusy[name] = true
  const wasLinked = linkedProviders.value.has(name)
  try {
    if (wasLinked) {
      await auth.unlinkProvider(name)
      linkedProviders.value.delete(name)
      toast.push('success', t.value.providerUnlinked)
    } else {
      await auth.linkOAuth(name)
      linkedProviders.value.add(name)
      toast.push('success', t.value.providerLinked)
    }
  } catch (reason) {
    toast.push('error', reason instanceof ProviderLinkedElsewhereError ? t.value.providerLinkedElsewhere : (wasLinked ? t.value.providerUnlinkFailed : t.value.providerLinkFailed))
  } finally {
    providerBusy[name] = false
  }
}
</script>
<template>
    <section class="page profile-page">
        <div class="page-heading">
            <div>
                <p class="eyebrow">{{t.profile}}</p>
                <h1>{{ t.profile }}</h1>
                <p>{{ t.profileDesc }}</p>
            </div>
        </div>
        <div class="profile-layout">
            <form class="card form-card profile-account" @submit.prevent="submit">
                <h2>{{t.accountInfo}}</h2><label :for="a11yId + '-email'">{{ t.email }}<input :id="a11yId + '-email'" :value="auth.record?.email" type="email" autocomplete="email"
                        disabled></label><label :for="a11yId + '-display-name'">{{ t.displayName }}<input :id="a11yId + '-display-name'" v-model="form.name"
                        required></label><div class="semantic-field"><span>{{ t.timezone }}</span><TimezoneSelect v-model="form.timezone"  :id="a11yId + '-field-1'" :label="t.timezone"/>
                </div><div class="semantic-field"><span>{{t.currency}}</span><CurrencySelect v-model="form.default_currency" :currencies="workspace.currencies" :id="a11yId + '-field-2'" :label="t.currency"/></div><button class="primary" type="submit" :disabled="profileBusy">{{ profileBusy ? t.processing : t.save }}</button><span v-if="saved" class="success">{{ t.saved }}</span><p v-if="profileError" class="form-error" role="alert">{{ profileError }}</p>
            </form>
            <section class="card form-card profile-appearance">
                <div>
                    <p class="eyebrow">{{t.appearance}}</p>
                    <h2>{{ t.theme }}</h2>
                    <p class="setting-description">{{ t.themeDesc }}</p>
                </div>
                <div class="theme-options"><button type="button" :class="{ selected: preference === 'system' }"
                        @click="setTheme('system')"><span
                            class="theme-preview system-preview"></span><strong>{{ t.systemTheme }}</strong></button><button
                        type="button" :class="{ selected: preference === 'light' }" @click="setTheme('light')"><span
                            class="theme-preview light-preview"></span><strong>{{ t.lightTheme }}</strong></button><button
                        type="button" :class="{ selected: preference === 'dark' }" @click="setTheme('dark')"><span
                            class="theme-preview dark-preview"></span><strong>{{ t.darkTheme }}</strong></button></div>
            </section>
            <section class="card form-card profile-security">
                <div><p class="eyebrow">{{t.loginSecurity}}</p><h2>{{ t.loginSecurity }}</h2><p class="setting-description">{{ setup.status.passwordResetAvailable ? tr('passwordResetAvailableDesc') : t.passwordResetUnavailable }}</p></div>
                <CaptchaChallenge v-if="setup.status.passwordResetAvailable && passwordResetCaptchaEnabled" ref="resetCaptchaRef" v-model="resetCaptchaToken" flow="passwordReset" :trigger="passwordResetCaptcha?.trigger || 'load'" :mode="passwordResetCaptcha?.mode || 'interactive'" />
                <button v-if="setup.status.passwordResetAvailable" type="button" class="ghost" :disabled="!auth.record?.email || resetBusy" @click="resetPassword">{{ resetBusy ? t.processing : t.resetPassword }}</button>
                <p v-if="resetSent" class="success">{{ t.resetPasswordSent }}</p>
                <p v-if="resetError" class="form-error" role="alert">{{ resetError }}</p>
                <form class="email-change-form" @submit.prevent="requestEmailChange">
                    <label :for="a11yId + '-new-email'">{{ tr('newLoginEmail') }}<input :id="a11yId + '-new-email'" v-model="newEmail" type="email" autocomplete="email" required></label>
                    <p class="field-help">{{ tr('emailChangePasswordHelp') }} <RouterLink v-if="setup.status.passwordResetAvailable" to="/auth/reset-password">{{ tr('resetPassword') }}</RouterLink></p>
                    <button class="ghost" type="submit" :disabled="emailChangeBusy || !newEmail.trim()">{{ emailChangeBusy ? t.processing : tr('sendEmailChange') }}</button>
                </form>
                <p v-if="emailChangeSent" class="success" role="status">{{ tr('emailChangeSent') }}</p>
                <p v-if="emailChangeError" class="form-error" role="alert">{{ emailChangeError }}</p>
            </section>
            <section id="profile-categories" class="card form-card profile-categories"><CategoryManagement scope="personal" /></section>            <section id="profile-contacts" class="card form-card profile-contacts">
                <div><p class="eyebrow">{{ tr('contacts') }}</p><h2>{{ tr('contactManagement') }}</h2><p class="setting-description">{{ tr('contactManagementDesc') }}</p></div>
                <div class="contact-form"><label class="sr-only" :for="contactNameId">{{ tr('contactName') }}</label><input :id="contactNameId" v-model="contactForm.name" autocomplete="name" :placeholder="tr('contactName')"><label class="sr-only" :for="contactEmailId">{{ tr('contactEmail') }}</label><input :id="contactEmailId" v-model="contactForm.email" type="email" autocomplete="email" :placeholder="tr('contactEmail')"><div class="form-actions"><button class="primary" :disabled="contactBusy || !contactForm.name || !contactForm.email" @click="saveContact" type="button">{{ tr('contactSave') }}</button><button v-if="contactForm.id" type="button" class="ghost" @click="resetContact">{{ tr('cancel') }}</button></div></div>
                <label class="sr-only" :for="contactSearchId">{{ tr('contactSearch') }}</label><input :id="contactSearchId" v-model="contactSearch" type="search" autocomplete="off" :placeholder="tr('contactSearch')">
                <p v-if="contactError" class="form-error contact-error" role="alert">{{ contactError }} <button v-if="contactsFailed" type="button" class="ghost" @click="loadContacts">{{ tr('retry') }}</button></p>
                <div class="rows"><div v-for="contact in filteredContacts" :key="contact.id" class="row"><div class="grow"><strong>{{ contact.name }}</strong><small>{{ contact.email }}</small></div><button type="button" class="ghost" @click="editContact(contact)">{{ tr('edit') }}</button><button type="button" class="ghost danger-text" @click="deleteContact(contact)">{{ tr('deleteContactAction') }}</button></div><p v-if="!filteredContacts.length" class="empty-inline">{{ tr('noContacts') }}</p></div>
            </section>
            <ChatAccountsPanel />
            <section v-if="providers.length" class="card form-card profile-providers">
                <div><p class="eyebrow">{{t.connectedProviders}}</p><h2>{{ t.connectedProviders }}</h2><p class="setting-description">{{ t.connectedProvidersDesc }}</p></div>
                <div class="rows">
                    <div v-for="provider in providers" :key="provider.name" class="row">
                        <div class="grow"><span class="profile-provider-name"><OAuthProviderLogo size="small" :provider="provider" /><strong>{{ provider.displayName || provider.name }}</strong></span></div>
                        <span class="pill">{{ linkedProviders.has(provider.name) ? t.providerConnected : t.providerNotConnected }}</span>
                        <button type="button" class="ghost" :disabled="providerBusy[provider.name]" @click="toggleProvider(provider.name)">{{ linkedProviders.has(provider.name) ? t.disconnectProvider : t.connectProvider }}</button>
                    </div>
                </div>
            </section>
            <section class="card form-card profile-account-actions">
                <div><p class="eyebrow">{{t.accountActions}}</p><h2>{{ t.accountActions }}</h2><p class="setting-description">{{ t.accountActionsDesc }}</p></div>
                <div class="form-actions">
                    <RouterLink v-if="auth.canAdminister" class="ghost" :to="{ name: 'admin' }">{{ tr('systemAdministration') }}</RouterLink>
                    <button type="button" class="ghost danger-text" :disabled="auth.signingOut" @click="auth.signOut">{{ t.logout }}</button>
                </div>
            </section>
        </div>
        <ConfirmDialog :open="!!pendingContactDelete" :title="tr('deleteContactConfirm')" :description="pendingContactDelete ? `${pendingContactDelete.name} · ${pendingContactDelete.email}` : ''" :error="contactDeleteError" danger @cancel="pendingContactDelete = null" @confirm="confirmDeleteContact" />
    </section>
</template>

<style scoped>
.profile-provider-name {
  display: inline-flex;
  min-width: 0;
  align-items: center;
  gap: 10px;
}

/* A real basis lets the status pill and button wrap below the name instead of crushing it. */
.profile-providers .grow {
  flex: 1 1 10rem;
}

.profile-provider-name strong {
  min-width: 0;
  overflow: visible;
  overflow-wrap: break-word;
  text-overflow: clip;
  white-space: normal;
}
</style>
