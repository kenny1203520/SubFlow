<script setup lang="ts">
import './admin.css'
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch , useId} from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ApiClient, ApiError } from '../api/client'
import type { AccessRole, AuditLog, CaptchaFlowConfig, CaptchaProviderSettings, Meta, User } from '../api/types'
import { useAuthStore } from '../stores/auth'
import { useWorkspaceStore } from '../stores/workspace'
import { useI18n } from '../i18n'
import { systemPermissionText } from '../locales/admin'
import CurrencySelect from '../components/CurrencySelect.vue'
import TimezoneSelect from '../components/TimezoneSelect.vue'
import BaseInput from '../components/BaseInput.vue'
import PasswordField from '../components/PasswordField.vue'
import RoleSelect from '../components/RoleSelect.vue'
import BaseCombobox from '../components/BaseCombobox.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import ChatPlatformsAdmin from '../components/ChatPlatformsAdmin.vue'
import { localizeError } from '../api/errorMessage'
import AuditFilterBar, { type AuditFilters } from '../components/AuditFilterBar.vue'
import AuditLogList from '../components/AuditLogList.vue'
import Pagination from '../components/Pagination.vue'
import PageSizeSelect from '../components/PageSizeSelect.vue'
import { defaultPageSize } from '../pageSize'

const a11yId = useId()

const auth = useAuthStore()
const workspace = useWorkspaceStore()
const route = useRoute(), router = useRouter()
const { tr, trMaybe, locale } = useI18n()
const api = new ApiClient(() => auth.token, auth.logout)
const roles = ref<AccessRole[]>([])
const users = ref<User[]>([])
const logs = ref<AuditLog[]>([])
type FailedNotificationEmail = { id: string; notificationId: string; status: string; attempts: number; lastError?: string; createdAt: string }
type TLSCertificateStatus = { source: 'uploaded' | 'self_signed'; expiresAt: string }
const failedEmails = ref<FailedNotificationEmail[]>([])
const failedEmailPage = computed(() => Math.max(1, Number(route.query.page) || 1))
const failedEmailPageSize = computed(() => [10, 25, 50, 100].includes(Number(route.query.perPage)) ? Number(route.query.perPage) : 25)
const failedEmailMeta = ref<Meta>({ page:1, perPage:25, totalItems:0, totalPages:0 })
const failedEmailLoading = ref(false)
const failedEmailError = ref('')
const failedEmailNotice = ref('')
const tlsCertificate = ref<TLSCertificateStatus | null>(null)
const tlsCertificateFile = ref<File>()
const tlsPrivateKeyFile = ref<File>()
const tlsCertificateInput = ref<HTMLInputElement>()
const tlsPrivateKeyInput = ref<HTMLInputElement>()
const tlsCertificateBusy = ref(false)
const tlsCertificateError = ref('')
const tlsCertificateNotice = ref('')
const tlsUploadProgress = ref(0)
const tlsCertificateExpiry = computed(() => tlsCertificate.value?.expiresAt ? new Intl.DateTimeFormat(locale.value).format(new Date(tlsCertificate.value.expiresAt)) : '')
const retryingEmailId = ref('')
let failedEmailRequest = 0
let loadRequest = 0
const logsMeta = ref<Meta>({ page:1, perPage:25, totalItems:0, totalPages:0 })
const auditLoading = ref(false)
const auditError = ref('')
const error = ref('')
const saved = ref(false)
const loading = ref(false)
const query = ref('')
const auditFilters = reactive<AuditFilters>({ q:'', action:'', resource:'', outcome:'', from:'', to:'' })
// Kept in the URL so changing it always changes the route and re-runs load().
const auditPageSize = computed(() => Number(route.query.perPage) || defaultPageSize.value)
const defaultCaptchaFlow = (): CaptchaFlowConfig => ({ enabled: false, trigger: 'load', mode: 'interactive' })
const settings = ref({ initialized: true, siteName: 'SubFlow', defaultTimezone: 'UTC', defaultCurrency: 'TWD', attachmentDefaultMaxSize:20*1048576,attachmentDefaultMaxCount:10,attachmentLimitMaxSize:20*1048576,attachmentLimitMaxCount:10, allowRegistration: true, allowPasswordRegistration: true, allowPasswordReset: false, passwordResetAvailable: false, allowOidcRegistration: true, captchaEnabled:false, captchaProvider: '', captchaProviders:{} as Record<string,CaptchaProviderSettings>, captchaSiteKey: '', captchaChallengeUrl: '', captchaVerifyUrl: '', captchaSecret: '', captchaConfigured: false, captchaFlows: { register: defaultCaptchaFlow(), passwordReset: defaultCaptchaFlow(), otpRequest: defaultCaptchaFlow(), login: defaultCaptchaFlow() } })
function updateAttachmentMiB(field:'attachmentDefaultMaxSize'|'attachmentLimitMaxSize',event:Event){settings.value[field]=Math.round(Number((event.target as HTMLInputElement).value)*1048576)}
const captchaFlowKeys = ['register', 'passwordReset', 'otpRequest', 'login'] as const
const captchaFlowLabel = (key: typeof captchaFlowKeys[number]) => trMaybe(`captchaFlow${key.charAt(0).toUpperCase()}${key.slice(1)}`)
const captchaTriggerOptions = computed(() => [{ value: 'load', label: tr('captchaTriggerLoad') }, { value: 'submit', label: tr('captchaTriggerSubmit') }])
const captchaModeOptions = computed(() => [{ value: 'interactive', label: tr('captchaModeInteractive') }, { value: 'invisible', label: tr('captchaModeInvisible') }])
const editRole = ref<AccessRole | null>(null)
const savingSettings = ref(false)
const savingRole = ref(false)
type PendingConfirm = { title: string; description?: string; danger?: boolean; run: () => Promise<void> }
const pendingConfirm = ref<PendingConfirm | null>(null)
const confirmError = ref('')
function askConfirm(value: PendingConfirm) { confirmError.value = ''; pendingConfirm.value = value }
async function runConfirm() {
  const value = pendingConfirm.value
  if (!value) return
  confirmError.value = ''
  try { await value.run(); pendingConfirm.value = null } catch (reason) { confirmError.value = localizeError(reason, tr) }
}
const allPermissions = ['system.roles.manage', 'system.users.assign', 'system.audit.read', 'system.settings.manage']
const section = computed(() => String(route.params.section || 'overview'))
const adminNav = ref<HTMLElement>()
let navResize: ResizeObserver | undefined
function revealCurrentSection() {
  const nav = adminNav.value
  const active = nav?.querySelector<HTMLElement>('[aria-current="page"]')
  if (!nav || !active) return
  const bounds = nav.getBoundingClientRect(), link = active.getBoundingClientRect()
  if (link.left < bounds.left || link.right > bounds.right) nav.scrollLeft += link.left - bounds.left - (nav.clientWidth - link.width) / 2
}
onMounted(() => {
  if (typeof ResizeObserver !== 'undefined' && adminNav.value) {
    navResize = new ResizeObserver(revealCurrentSection)
    navResize.observe(adminNav.value)
  }
})
onBeforeUnmount(() => navResize?.disconnect())
const roleCategories = computed(() => [...new Set(roles.value.map(role => role.category).filter((value): value is string => !!value))].sort())
const rolesByCategory = computed(() => roles.value.reduce<Record<string, AccessRole[]>>((groups, role) => { const category = role.category || tr('ungroupedRoles'); (groups[category] ||= []).push(role); return groups }, {}))
const can = (permission: string) => auth.permissions.includes(permission)
const pbAdminUrl = computed(() => {
  return new URL('/_/', window.location.origin).toString()
})

function permissionInfo(permission: string) {
  return systemPermissionText[locale.value][permission as keyof typeof systemPermissionText['zh-TW']] ?? { title: permission, description: permission }
}
async function loadRoles() { if (can('system.roles.manage')) roles.value = (await api.get<AccessRole[]>('/system/roles')).data || [] }
async function loadUsers() { if (can('system.users.assign')) users.value = (await api.get<User[]>(`/system/users?perPage=50&q=${encodeURIComponent(query.value)}`)).data || [] }
function readAuditFilters(): AuditFilters { return { q:String(route.query.q || ''), action:String(route.query.action || ''), resource:String(route.query.resource || ''), outcome:String(route.query.outcome || ''), from:String(route.query.from || ''), to:String(route.query.to || '') } }
function auditQuery(page = Number(route.query.page || 1), perPage = auditPageSize.value) { const result:Record<string, string> = {}; for (const [key, value] of Object.entries(auditFilters)) if (value) result[key] = value; if (page > 1) result.page = String(page); if (perPage !== defaultPageSize.value) result.perPage = String(perPage); return result }
async function loadLogs() {
  if (!can('system.audit.read')) return
  auditLoading.value = true
  auditError.value = ''
  try {
    const result = await api.get<AuditLog[]>(`/system/audit-logs?${new URLSearchParams({ ...auditQuery(), perPage:String(auditPageSize.value) }).toString()}`)
    logs.value = result.data || []
    logsMeta.value = result.meta || { page:1, perPage:auditPageSize.value, totalItems:logs.value.length, totalPages:1 }
  } catch {
    auditError.value = tr('requestFailed')
  } finally {
    auditLoading.value = false
  }
}
async function loadSettings() {
  if (!can('system.settings.manage')) return
  const loaded = (await api.get<typeof settings.value>('/system/settings')).data
  const profiles = loaded.captchaProviders || {}
  if (loaded.captchaProvider && !profiles[loaded.captchaProvider]) {
    profiles[loaded.captchaProvider] = { siteKey: loaded.captchaSiteKey, challengeUrl: loaded.captchaChallengeUrl, verifyUrl: loaded.captchaVerifyUrl, configured: loaded.captchaConfigured }
  }
  settings.value = { ...settings.value, ...loaded, captchaProviders: profiles }
}
async function loadTLSCertificate() {
  try { tlsCertificate.value = (await api.get<TLSCertificateStatus>('/system/tls-certificate')).data }
  catch { tlsCertificateError.value = tr('tlsCertificateUnavailable') }
}
function selectTLSCertificate(event: Event) { tlsCertificateFile.value = (event.target as HTMLInputElement).files?.[0] }
function selectTLSPrivateKey(event: Event) { tlsPrivateKeyFile.value = (event.target as HTMLInputElement).files?.[0] }
function clearTLSCertificateFiles() {
  tlsCertificateFile.value = undefined
  tlsPrivateKeyFile.value = undefined
  if (tlsCertificateInput.value) tlsCertificateInput.value.value = ''
  if (tlsPrivateKeyInput.value) tlsPrivateKeyInput.value.value = ''
}
async function uploadTLSCertificate() {
  tlsCertificateError.value = ''
  tlsCertificateNotice.value = ''
  if (!tlsCertificateFile.value || !tlsPrivateKeyFile.value) {
    tlsCertificateError.value = tr('tlsCertificateFilesRequired')
    if (!tlsCertificateFile.value) tlsCertificateInput.value?.focus()
    else tlsPrivateKeyInput.value?.focus()
    return
  }
  const body = new FormData()
  body.append('certificate', tlsCertificateFile.value)
  body.append('privateKey', tlsPrivateKeyFile.value)
  tlsCertificateBusy.value = true
  tlsUploadProgress.value = 0
  try {
    tlsCertificate.value = (await api.upload<TLSCertificateStatus>('/system/tls-certificate', body, value => { tlsUploadProgress.value = value })).data
    clearTLSCertificateFiles()
    tlsCertificateNotice.value = tr('tlsCertificateSaved')
  } catch {
    tlsCertificateError.value = tr('tlsCertificateSaveFailed')
  } finally { tlsCertificateBusy.value = false }
}
function resetTLSCertificate() {
  askConfirm({ title: tr('tlsCertificateResetConfirm'), run: async () => { pendingConfirm.value = null; await performTLSReset() } })
}
async function performTLSReset() {
  tlsCertificateBusy.value = true
  tlsCertificateError.value = ''
  tlsCertificateNotice.value = ''
  try {
    tlsCertificate.value = (await api.delete<TLSCertificateStatus>('/system/tls-certificate')).data
    clearTLSCertificateFiles()
    tlsCertificateNotice.value = tr('tlsCertificateReset')
  } catch {
    tlsCertificateError.value = tr('tlsCertificateSaveFailed')
  } finally { tlsCertificateBusy.value = false }
}
async function loadFailedEmails() {
  if (!can('system.settings.manage') || section.value !== 'notification-emails') return
  const request = ++failedEmailRequest
  const page = failedEmailPage.value, perPage = failedEmailPageSize.value
  failedEmailLoading.value = true
  failedEmailError.value = ''
  try {
    const result = await api.get<FailedNotificationEmail[]>(`/system/notification-emails/failed?page=${page}&perPage=${perPage}&sort=-created`)
    if (request !== failedEmailRequest || section.value !== 'notification-emails') return
    failedEmails.value = result.data || []
    failedEmailMeta.value = result.meta || { page, perPage, totalItems:failedEmails.value.length, totalPages:failedEmails.value.length ? 1 : 0 }
    if (page > Math.max(1, failedEmailMeta.value.totalPages)) setFailedEmailPage(Math.max(1, failedEmailMeta.value.totalPages))
  } catch (reason) {
    if (request === failedEmailRequest && section.value === 'notification-emails') failedEmailError.value = notificationEmailError(reason)
  } finally {
    if (request === failedEmailRequest) failedEmailLoading.value = false
  }
}
function notificationEmailError(reason: unknown) {
  return reason instanceof ApiError && reason.status === 404 ? tr('notificationEmailUnavailable') : tr('requestFailed')
}
function setFailedEmailPage(page: number) { void router.replace({ query:{ ...route.query, page:page > 1 ? String(page) : undefined } }) }
function setFailedEmailPageSize(perPage: number) { void router.replace({ query:{ ...route.query, page:undefined, perPage:perPage === 25 ? undefined : String(perPage) } }) }
async function retryFailedEmail(job: FailedNotificationEmail) {
  if (retryingEmailId.value) return
  retryingEmailId.value = job.id
  failedEmailError.value = ''
  failedEmailNotice.value = ''
  try {
    await api.post(`/system/notification-emails/${job.id}/retry`, {})
    if (section.value !== 'notification-emails') return
    failedEmails.value = failedEmails.value.filter(value => value.id !== job.id)
    failedEmailNotice.value = tr('notificationEmailQueued')
    await loadFailedEmails()
  } catch (reason) { failedEmailError.value = reason instanceof ApiError && reason.status === 404 ? tr('notificationEmailRetryUnavailable') : tr('requestFailed') }
  finally { retryingEmailId.value = '' }
}
async function load() {
  const request = ++loadRequest
  loading.value = true
  error.value = ''
  failedEmailNotice.value = ''
  try {
    switch (section.value) {
      case 'overview': await Promise.all([loadRoles(), loadUsers(), loadSettings()]); break
      case 'settings': await Promise.all([loadSettings(), loadTLSCertificate()]); break
      case 'users': await Promise.all([loadUsers(), loadRoles()]); break
      case 'roles': await loadRoles(); break
      case 'audit': await loadLogs(); break
      case 'notification-emails': await loadFailedEmails(); break
    }
  } catch { if (request === loadRequest) error.value = tr('requestFailed') }
  finally { if (request === loadRequest) loading.value = false }
}
const checkingAccess = ref(false)
async function retryAccessCheck() {
  if (checkingAccess.value) return
  checkingAccess.value = true
  try { await auth.refreshAccess() } finally { checkingAccess.value = false }
  if (!auth.accessCheckFailed) await load()
}
const captchaProviderKeys = ['recaptcha','turnstile','hcaptcha','altcha_community','altcha_sentinel']
function selectCaptchaProvider(provider:string) {
	updateCaptchaDraft()
  settings.value.captchaProvider=provider
  const profile=settings.value.captchaProviders[provider] || {configured:false}
  settings.value.captchaSiteKey=profile.siteKey||''; settings.value.captchaChallengeUrl=profile.challengeUrl||''; settings.value.captchaVerifyUrl=profile.verifyUrl||''; settings.value.captchaSecret=''; settings.value.captchaConfigured=!!profile.configured
}
function updateCaptchaDraft() {
  if(!settings.value.captchaProvider)return
  const profiles=settings.value.captchaProviders||{}
  const old=profiles[settings.value.captchaProvider]||{configured:false}
  profiles[settings.value.captchaProvider]={...old,siteKey:settings.value.captchaSiteKey,challengeUrl:settings.value.captchaChallengeUrl,verifyUrl:settings.value.captchaVerifyUrl,secret:settings.value.captchaSecret||undefined}
  settings.value.captchaProviders=profiles
}
function clearCaptchaProvider() {
  if(!settings.value.captchaProvider)return
  askConfirm({ title: tr('captchaClearConfirm'), danger: true, run: async () => applyCaptchaClear() })
}
function applyCaptchaClear() {
  if(!settings.value.captchaProvider)return
  settings.value.captchaProviders[settings.value.captchaProvider]={configured:false,clear:true}
  settings.value.captchaSecret=''; settings.value.captchaConfigured=false
  settings.value.captchaEnabled=false
}
async function saveSettings() {
  if (savingSettings.value) return
  savingSettings.value = true
  error.value = ''
  try {
    updateCaptchaDraft()
    settings.value = (await api.patch<typeof settings.value>('/system/settings', settings.value)).data
    settings.value = (await api.get<typeof settings.value>('/system/settings')).data
    await auth.refreshAccess()
    saved.value = true
    setTimeout(() => { saved.value = false }, 1800)
  } catch (reason) { error.value = localizeError(reason, tr) }
  finally { savingSettings.value = false }
}
function startRole(role?: AccessRole) {
  editRole.value = role ? { ...role, permissions: [...role.permissions] } : { id: '', scope: 'system', name: '', category: '', key: '', permissions: [], protected: false, createdAt: '', updatedAt: '' }
}
async function saveRole() {
  if (!editRole.value || savingRole.value) return
  savingRole.value = true
  error.value = ''
  try {
    const value = editRole.value
    if (value.id) await api.patch(`/system/roles/${value.id}`, value)
    else await api.post('/system/roles', { name: value.name, category: value.category, permissions: value.permissions })
    editRole.value = null
    await loadRoles()
  } catch (reason) { error.value = localizeError(reason, tr) }
  finally { savingRole.value = false }
}
function deleteRole(role: AccessRole) {
  askConfirm({ title: tr('deleteRoleConfirm', { name: role.name }), danger: true, run: async () => { await api.delete(`/system/roles/${role.id}`); await loadRoles() } })
}
async function assign(user: User, roleId: string) {
  try {
    await api.request(`/system/users/${user.id}/role`, { method: 'PUT', body: JSON.stringify({ roleId }) })
    await loadUsers()
    if (user.id === auth.record?.id) await auth.refreshAccess()
  } catch { error.value = tr('requestFailed') }
}

function applyAuditFilters() { void router.replace({ query:auditQuery(1) }) }
function resetAuditFilters() { void router.replace({ query:{} }) }
function setAuditPage(page:number) { void router.replace({ query:auditQuery(page) }) }
function setAuditPageSize(value:number) { void router.replace({ query:auditQuery(1, value) }) }
watch(() => route.fullPath, () => { Object.assign(auditFilters, readAuditFilters()); void load(); void nextTick(revealCurrentSection) }, { immediate:true })
const fieldId = useId()
</script>

<template>
  <section class="page admin-page">
    <div class="admin-header">
      <div>
        <p class="eyebrow">{{ tr('systemAdministration') }}</p>
        <h1>{{ tr('systemAdministration') }}</h1>
        <p>{{ tr('accountSettings') }}</p>
      </div>
      <a class="admin-console-link" :href="pbAdminUrl" target="_blank" rel="noopener">
        {{ tr('openPocketBase') }} <span aria-hidden="true">↗</span>
      </a>
    </div>
    <nav ref="adminNav" class="admin-tabs" :aria-label="tr('systemAdministration')">
      <RouterLink :to="{ name: 'admin' }">{{ tr('adminOverview') }}</RouterLink>
      <RouterLink v-if="can('system.settings.manage')" :to="{ name: 'admin-section', params: { section: 'settings' } }">{{ tr('settings') }}</RouterLink>
      <RouterLink v-if="can('system.users.assign')" :to="{ name: 'admin-section', params: { section: 'users' } }">{{ tr('userManagement') }}</RouterLink>
      <RouterLink v-if="can('system.roles.manage')" :to="{ name: 'admin-section', params: { section: 'roles' } }">{{ tr('roleManagement') }}</RouterLink>
      <RouterLink v-if="can('system.audit.read')" :to="{ name: 'admin-section', params: { section: 'audit' } }">{{ tr('auditLogs') }}</RouterLink>
      <RouterLink v-if="can('system.settings.manage')" :to="{ name: 'admin-section', params: { section: 'notification-emails' } }">{{ tr('failedNotificationEmails') }}</RouterLink>
      <RouterLink v-if="can('system.settings.manage')" :to="{ name: 'admin-section', params: { section: 'chatbot' } }">{{ tr('chatPlatforms') }}</RouterLink>
    </nav>
    <p v-if="error" class="notice danger">{{ error }}</p>
    <p v-if="loading && section !== 'notification-emails' && section !== 'audit'" class="notice" role="status">{{ tr('processing') }}</p>

    <section v-if="auth.accessCheckFailed" class="card resource-error admin-access-error" role="alert">
      <p>{{ tr('adminAccessCheckFailed') }}</p>
      <button class="ghost" type="button" :disabled="checkingAccess" @click="retryAccessCheck">{{ checkingAccess ? tr('processing') : tr('retry') }}</button>
    </section>
    <template v-else-if="section === 'overview'">
      <div class="admin-grid">
        <section class="card"><h2>{{ tr('settings') }}</h2><p>{{ tr('applicationName') }} · {{ settings.siteName }}</p><RouterLink v-if="can('system.settings.manage')" class="ghost" :to="{ name: 'admin-section', params: { section: 'settings' } }">{{ tr('edit') }}</RouterLink></section>
        <section class="card"><h2>{{ tr('userManagement') }}</h2><p>{{ tr('records', { count: users.length }) }}</p><RouterLink v-if="can('system.users.assign')" class="ghost" :to="{ name: 'admin-section', params: { section: 'users' } }">{{ tr('members') }}</RouterLink></section>
        <section class="card"><h2>{{ tr('roleManagement') }}</h2><p>{{ tr('records', { count: roles.length }) }}</p><RouterLink v-if="can('system.roles.manage')" class="ghost" :to="{ name: 'admin-section', params: { section: 'roles' } }">{{ tr('settings') }}</RouterLink></section>
      </div>
    </template>

    <div v-else-if="section === 'settings' && can('system.settings.manage')" class="admin-stack">
    <form class="card form-card admin-form" @submit.prevent="saveSettings">
      <h2>{{ tr('settings') }}</h2>
      <BaseInput v-model="settings.siteName" :label="tr('applicationName')" :help="tr('applicationNameHelp')" required :maxlength="255" />
      <div class="semantic-field"><span>{{ tr('timezone') }}</span><TimezoneSelect v-model="settings.defaultTimezone"  :id="a11yId + '-field-1'" :label="tr('timezone')"/></div>
      <div class="semantic-field"><span>{{ tr('currency') }}</span><CurrencySelect v-model="settings.defaultCurrency" :currencies="workspace.currencies"  :id="a11yId + '-field-2'" :label="tr('currency')"/></div>
      <fieldset class="settings-section"><legend>{{tr('attachments')}}</legend><p class="field-help">{{tr('attachmentSystemLimitsHelp')}}</p><div class="form-row"><label :for="`${fieldId}-1`">{{tr('attachmentDefaultSizeMiB')}}<input :id="`${fieldId}-1`" type="number" min="1" step="1" :value="Math.round(settings.attachmentDefaultMaxSize/1048576)" @input="updateAttachmentMiB('attachmentDefaultMaxSize',$event)"></label><label :for="`${fieldId}-2`">{{tr('attachmentDefaultCount')}}<input :id="`${fieldId}-2`" v-model.number="settings.attachmentDefaultMaxCount" type="number" min="1" step="1"></label></div><div class="form-row"><label :for="`${fieldId}-3`">{{tr('attachmentMaximumSizeMiB')}}<input :id="`${fieldId}-3`" type="number" min="1" step="1" :value="Math.round(settings.attachmentLimitMaxSize/1048576)" @input="updateAttachmentMiB('attachmentLimitMaxSize',$event)"></label><label :for="`${fieldId}-4`">{{tr('attachmentMaximumCount')}}<input :id="`${fieldId}-4`" v-model.number="settings.attachmentLimitMaxCount" type="number" min="1" step="1"></label></div></fieldset>
      <fieldset class="settings-section"><legend>{{ tr('loginSecurity') }}</legend>
        <label :for="`${fieldId}-5`" class="check"><input :id="`${fieldId}-5`" v-model="settings.allowPasswordRegistration" type="checkbox"><span>{{ tr('allowPasswordRegistration') }}</span></label>
        <label :for="`${fieldId}-6`" class="check"><input :id="`${fieldId}-6`" v-model="settings.allowPasswordReset" type="checkbox"><span>{{ tr('allowCredentialReset') }}</span></label>
        <p class="field-help">{{ tr('allowPasswordResetHelp') }}</p>
        <p class="field-help" role="status">{{ settings.passwordResetAvailable ? tr('resetAvailable') : tr('passwordResetNeedsConfiguration') }} <a :href="pbAdminUrl" target="_blank" rel="noopener">{{ tr('openPocketBase') }}</a></p>
        <label :for="`${fieldId}-7`" class="check"><input :id="`${fieldId}-7`" v-model="settings.allowOidcRegistration" type="checkbox"><span>{{ tr('allowOidcRegistration') }}</span></label>
      </fieldset>
      <fieldset class="settings-section"><legend>{{ tr('captcha') }}</legend>
        <label :for="`${fieldId}-8`" class="check"><input :id="`${fieldId}-8`" v-model="settings.captchaEnabled" type="checkbox"><span>{{ tr('captchaEnabled') }}</span></label>
        <BaseCombobox :model-value="settings.captchaProvider" :label="tr('captchaProvider')" :options="captchaProviderKeys.map(value=>({value,label:value==='recaptcha'?'Google reCAPTCHA':value==='turnstile'?'Cloudflare Turnstile':value==='hcaptcha'?'hCaptcha':value==='altcha_community'?'ALTCHA Community':'ALTCHA Sentinel'}))" @update:model-value="selectCaptchaProvider" />
        <BaseInput v-if="settings.captchaProvider&&settings.captchaProvider!=='altcha_community'&&settings.captchaProvider!=='altcha_sentinel'" v-model="settings.captchaSiteKey" :label="tr('captchaSiteKey')" />
        <BaseInput v-if="settings.captchaProvider==='altcha_sentinel'" v-model="settings.captchaChallengeUrl" :label="tr('captchaChallengeUrl')" :help="tr('captchaChallengeUrlHelp')" />
        <BaseInput v-if="settings.captchaProvider==='altcha_sentinel'" v-model="settings.captchaVerifyUrl" :label="tr('captchaVerifyUrl')" :help="tr('captchaVerifyUrlHelp')" />
        <PasswordField v-if="settings.captchaProvider&&settings.captchaProvider!=='altcha_community'" v-model="settings.captchaSecret" :label="tr('captchaSecret')" autocomplete="off" :help="settings.captchaConfigured ? tr('captchaConfigured') : tr('captchaNotConfigured')" />
        <p v-if="settings.captchaProvider==='turnstile'" class="field-help">{{tr('captchaTurnstileHelp')}}</p>
        <p v-else-if="settings.captchaProvider==='altcha_community'" class="field-help">{{tr('captchaCommunityHelp')}}</p>
        <button v-if="settings.captchaProvider" class="danger-text" type="button" @click="clearCaptchaProvider">{{tr('captchaClearProvider')}}</button>
      </fieldset>
      <fieldset class="settings-section"><legend>{{ tr('captchaFlows') }}</legend>
        <p class="field-help">{{ tr('captchaFlowsHelp') }}</p>
        <div class="captcha-flow-table">
          <div class="captcha-flow-head"><span></span><span>{{ tr('captchaTrigger') }}</span><span>{{ tr('captchaMode') }}</span></div>
          <div v-for="flowKey in captchaFlowKeys" :key="flowKey" class="captcha-flow-row" :class="{ disabled: !settings.captchaFlows[flowKey].enabled }">
            <label :for="`${fieldId}-9-${flowKey}`" class="check"><input :id="`${fieldId}-9-${flowKey}`" v-model="settings.captchaFlows[flowKey].enabled" type="checkbox"><span>{{ captchaFlowLabel(flowKey) }}</span></label>
            <BaseCombobox v-if="settings.captchaFlows[flowKey].enabled" v-model="settings.captchaFlows[flowKey].trigger" :label="tr('captchaTrigger')" :options="captchaTriggerOptions" :allow-create="false" hide-label />
            <span v-else class="captcha-flow-placeholder">—</span>
            <BaseCombobox v-if="settings.captchaFlows[flowKey].enabled" v-model="settings.captchaFlows[flowKey].mode" :label="tr('captchaMode')" :options="captchaModeOptions" :allow-create="false" hide-label />
            <span v-else class="captcha-flow-placeholder">—</span>
          </div>
        </div>
      </fieldset>
      <div class="form-actions"><button class="primary" type="submit" :disabled="savingSettings">{{ savingSettings ? tr('processing') : tr('saveChanges') }}</button><span v-if="saved" class="success">{{ tr('saved') }}</span></div>
    </form>
    <form class="card form-card admin-form" @submit.prevent="uploadTLSCertificate">
      <h2>{{ tr('tlsCertificate') }}</h2>
      <p class="field-help">{{ tr('tlsCertificateHelp') }}</p>
      <p v-if="tlsCertificate" class="field-help" role="status">
        {{ tlsCertificate.source === 'uploaded' ? tr('tlsCertificateUploaded') : tr('tlsCertificateSelfSigned') }}
        {{ tr('tlsCertificateExpires', { date: tlsCertificateExpiry }) }}
      </p>
      <label :for="a11yId + '-tls-certificate'">{{ tr('tlsCertificateFile') }}</label>
      <input ref="tlsCertificateInput" :id="a11yId + '-tls-certificate'" name="certificate" type="file" accept=".pem,.crt,.cer,application/x-pem-file" :aria-describedby="a11yId + '-tls-certificate-help' + (tlsCertificateError ? ' ' + a11yId + '-tls-error' : '')" :aria-invalid="tlsCertificateError ? 'true' : undefined" required @change="selectTLSCertificate">
      <p :id="a11yId + '-tls-certificate-help'" class="field-help">{{ tr('tlsCertificateFileHelp') }}</p>
      <label :for="a11yId + '-tls-private-key'">{{ tr('tlsPrivateKeyFile') }}</label>
      <input ref="tlsPrivateKeyInput" :id="a11yId + '-tls-private-key'" name="privateKey" type="file" accept=".pem,.key,application/x-pem-file" :aria-describedby="a11yId + '-tls-private-key-help' + (tlsCertificateError ? ' ' + a11yId + '-tls-error' : '')" :aria-invalid="tlsCertificateError ? 'true' : undefined" required @change="selectTLSPrivateKey">
      <p :id="a11yId + '-tls-private-key-help'" class="field-help">{{ tr('tlsPrivateKeyHelp') }}</p>
      <p v-if="tlsCertificateError" :id="a11yId + '-tls-error'" class="notice danger" role="alert">{{ tlsCertificateError }}</p>
      <p v-if="tlsCertificateNotice" class="notice success" role="status" aria-live="polite">{{ tlsCertificateNotice }}</p>
      <label v-if="tlsCertificateBusy" class="field-help" :for="a11yId + '-tls-upload-progress'">{{ tr('tlsCertificateProgress', { percent: tlsUploadProgress }) }}</label>
      <progress v-if="tlsCertificateBusy" :id="a11yId + '-tls-upload-progress'" :value="tlsUploadProgress" max="100" :aria-label="tr('tlsCertificateProgress', { percent: tlsUploadProgress })"></progress>
      <div class="form-actions">
        <button class="primary" type="submit" :disabled="tlsCertificateBusy">{{ tlsCertificateBusy ? tr('processing') : tr('uploadTLSCertificate') }}</button>
        <button v-if="tlsCertificate?.source === 'uploaded'" class="ghost" type="button" :disabled="tlsCertificateBusy" @click="resetTLSCertificate">{{ tr('useSelfSignedCertificate') }}</button>
      </div>
    </form>
    </div>

    <section v-else-if="section === 'users' && can('system.users.assign')" class="card admin-form">
      <div class="section-heading"><h2>{{ tr('userManagement') }}</h2><BaseInput v-model="query" :label="tr('search')" @update:model-value="loadUsers" /></div>
      <div class="data-list">
        <article v-for="user in users" :key="user.id" class="data-row">
          <div class="grow"><strong>{{ user.name || tr('unnamedMember') }}</strong><small>{{ user.email }}</small></div>
          <RoleSelect :model-value="user.systemRoleId || ''" :roles="roles" :label="tr('assignRole')" @update:model-value="assign(user, $event)" />
        </article>
        <p v-if="!users.length" class="empty-inline">{{ tr('noUsers') }}</p>
      </div>
    </section>

    <section v-else-if="section === 'notification-emails' && can('system.settings.manage')" class="card admin-form failed-email-panel" :aria-busy="failedEmailLoading">
      <div class="section-heading"><h2>{{ tr('failedNotificationEmails') }}</h2><button class="ghost" :disabled="failedEmailLoading || !!retryingEmailId" @click="loadFailedEmails" type="button">{{ tr('refresh') }}</button></div>
      <p class="field-help">{{ tr('failedNotificationEmailsHelp') }}</p>
      <p v-if="failedEmailNotice" class="notice success" role="status">{{ failedEmailNotice }}</p>
      <div v-if="failedEmailError" class="resource-error failed-email-error" role="alert"><p>{{ failedEmailError }}</p><button class="ghost" :disabled="failedEmailLoading || !!retryingEmailId" @click="loadFailedEmails" type="button">{{ tr('retry') }}</button></div>
      <p v-if="failedEmailLoading" class="empty-inline" role="status">{{ tr('processing') }}</p>
      <div class="failed-email-controls"><span>{{ tr('records', { count: failedEmailMeta.totalItems }) }}</span><PageSizeSelect :model-value="failedEmailPageSize" @update:model-value="setFailedEmailPageSize" /></div>
      <div class="failed-email-list">
        <article v-for="job in failedEmails" :key="job.id" class="failed-email-row">
          <div class="grow"><strong>{{ tr('notificationDeliveryFailed') }}</strong><small>{{ tr('deliveryAttempts', { count: job.attempts }) }} · {{ tr('deliveryErrorCode') }}: {{ job.lastError || 'unknown' }}</small></div>
          <button class="ghost" :disabled="failedEmailLoading || !!retryingEmailId" @click="retryFailedEmail(job)" type="button">{{ retryingEmailId === job.id ? tr('processing') : tr('retryNotificationEmail') }}</button>
        </article>
        <p v-if="!failedEmailLoading && !failedEmailError && !failedEmails.length" class="empty-inline">{{ tr('noFailedNotificationEmails') }}</p>
      </div>
      <Pagination :meta="failedEmailMeta" @page="setFailedEmailPage" />
    </section>

    <section v-else-if="section === 'roles' && can('system.roles.manage')" class="admin-stack">
      <section class="card admin-form">
        <div class="section-heading"><h2>{{ tr('roleManagement') }}</h2><button class="primary" @click="startRole()" type="button">{{ tr('add') }}</button></div>
        <div class="role-category-list">
          <section v-for="(categoryRoles, category) in rolesByCategory" :key="category" class="role-category">
          <h3>{{ category }}</h3>
          <article v-for="role in categoryRoles" :key="role.id" class="data-row">
            <div class="grow">
              <strong>{{ role.name }}</strong>
              <div v-if="role.permissions.length" class="permission-summary">
                <div v-for="permission in role.permissions" :key="permission" class="permission-display">
                  <strong>{{ permissionInfo(permission).title }}</strong><small>{{ permissionInfo(permission).description }}</small>
                </div>
              </div>
              <p v-else class="permission-empty">{{ tr('noSummary') }}</p>
            </div>
            <span v-if="role.protected" class="pill">{{ tr('protectedRole') }}</span>
            <button v-else class="ghost" @click="startRole(role)" type="button">{{ tr('edit') }}</button>
            <button v-if="!role.protected" class="danger-text" @click="deleteRole(role)" type="button">{{ tr('delete') }}</button>
          </article>
          </section>
        </div>
      </section>
      <form v-if="editRole" class="card admin-form role-editor" @submit.prevent="saveRole">
        <section class="form-section">
          <h2>{{ editRole.id ? tr('editRole') : tr('createRole') }}</h2>
          <BaseInput v-model="editRole.name" :label="tr('roleName')" required />
          <BaseCombobox v-model="editRole.category" :options="roleCategories" :label="tr('roleGroup')" :placeholder="tr('ungroupedRoles')" :help="tr('roleGroupHelp')" />
        </section>
        <fieldset class="permission-options form-section">
          <legend>{{ tr('permissions') }}</legend>
          <label :for="`${fieldId}-10-${permission}`" v-for="permission in allPermissions" :key="permission" class="check permission-option">
            <input :id="`${fieldId}-10-${permission}`" v-model="editRole.permissions" type="checkbox" :value="permission">
            <span><strong>{{ permissionInfo(permission).title }}</strong><small>{{ permissionInfo(permission).description }}</small></span>
          </label>
        </fieldset>
        <div class="form-actions"><button class="primary" type="submit" :disabled="savingRole">{{ savingRole ? tr('processing') : tr('save') }}</button><button type="button" class="ghost" @click="editRole = null">{{ tr('cancel') }}</button></div>
      </form>
    </section>

    <section v-else-if="section === 'audit' && can('system.audit.read')" class="admin-audit-stack">
      <AuditFilterBar :model-value="auditFilters" @update:model-value="Object.assign(auditFilters, $event)" @apply="applyAuditFilters" @reset="resetAuditFilters" />
      <AuditLogList :logs="logs" :meta="logsMeta" :page-size="auditPageSize" :loading="auditLoading" :error="auditError" @retry="loadLogs" @page="setAuditPage" @update:page-size="setAuditPageSize" />
    </section>
    <ChatPlatformsAdmin v-else-if="section === 'chatbot' && can('system.settings.manage')" />
    <section v-else class="card resource-error admin-access-denied" role="alert"><p>{{ tr('adminAccessDenied') }}</p></section>
    <ConfirmDialog :open="!!pendingConfirm" :title="pendingConfirm?.title || ''" :danger="pendingConfirm?.danger" :error="confirmError" @cancel="pendingConfirm = null" @confirm="runConfirm" />
  </section>
</template>
