import { computed, ref, watch } from 'vue'
import { defineStore } from 'pinia'
import { pb } from '../pocketbase'
import { useI18n, type Locale } from '../i18n'
import { ApiClient, ApiError } from '../api/client'
import type { SystemAccess } from '../api/types'
import { useToastStore } from './toast'
import { isMaintenanceBlocked } from '../runtime/maintenance'

export class ProviderLinkedElsewhereError extends Error {}

export type OAuthProviderInfo = { name: string; displayName?: string; logo?: string }

export const useAuthStore = defineStore('auth', () => {
  const { tr, locale } = useI18n()
  const record = ref(pb.authStore.record)
  const authToken = ref(pb.authStore.token)
  const authValid = ref(pb.authStore.isValid)
  const ready = ref(false)
  const permissions = ref<string[]>([])
  // True when the last access check got no definite answer (network or server
  // failure), as opposed to the server denying access.
  const accessCheckFailed = ref(false)
  const signingOut = ref(false)
  const authenticated = computed(() => authValid.value && !!authToken.value && !!record.value)
  const token = computed(() => authToken.value)
  const name = computed(() => String(record.value?.name || record.value?.email || tr('userFallback')))
  const canAdminister = computed(() => permissions.value.some(value => value.startsWith('system.')))
  function assertRuntimeReady() { if (isMaintenanceBlocked()) throw new ApiError(503, 'maintenance', 'SubFlow is in maintenance mode') }

  pb.authStore.onChange((nextToken, nextRecord) => {
    authToken.value = nextToken
    authValid.value = pb.authStore.isValid
    record.value = nextRecord
  })

  async function refreshAccess() {
    if (isMaintenanceBlocked()) return
    if (!pb.authStore.isValid) { permissions.value=[]; return }
    try {
      const api = new ApiClient(() => pb.authStore.token, logout)
      permissions.value = (await api.get<SystemAccess>('/system/access')).data.permissions || []
      accessCheckFailed.value = false
    } catch (reason) {
      permissions.value=[]
      accessCheckFailed.value = !(reason instanceof ApiError && (reason.status === 401 || reason.status === 403))
    }
  }

  async function initialize() {
    if (isMaintenanceBlocked()) return
    if (pb.authStore.isValid) {
      // A network failure (status 0 — the request never reached the server)
      // must not be treated the same as the server rejecting the token:
      // opening the app offline would otherwise clear a perfectly valid
      // session on every launch, defeating offline support before the app
      // shell even renders. Only a genuine server response (expired/revoked
      // token) clears it.
      try { await pb.collection('users').authRefresh() } catch (reason) { if ((reason as { status?: number }).status === 401) pb.authStore.clear() }
    }
    authToken.value = pb.authStore.token
    authValid.value = pb.authStore.isValid
    record.value = pb.authStore.record
    await refreshAccess()
    void syncLocale()
    ready.value = true
  }

  async function login(email: string, password: string, captchaToken = '') {
    assertRuntimeReady()
    await pb.collection('users').authWithPassword(email, password, { headers: captchaToken ? { 'X-SubFlow-Captcha': captchaToken } : {} })
    authToken.value = pb.authStore.token
    authValid.value = pb.authStore.isValid
    record.value = pb.authStore.record
    await refreshAccess()
    ready.value = true
  }

  async function register(input: { email: string; password: string; name: string; captchaToken?: string }) {
    assertRuntimeReady()
    const api = new ApiClient(() => '', () => {})
    await api.post('/auth/register', { email: input.email, password: input.password, adminName: input.name, captchaToken: input.captchaToken || '' })
    await pb.collection('users').requestVerification(input.email)
  }
  async function requestPasswordReset(email: string, captchaToken = '') {
    assertRuntimeReady()
    await pb.collection('users').requestPasswordReset(email, { headers: captchaToken ? { 'X-SubFlow-Captcha': captchaToken } : {} })
  }
  async function requestOTP(email: string, captchaToken = '') {
    assertRuntimeReady()
    return pb.send<{ otpId: string }>('/api/collections/users/request-otp', {
      method: 'POST',
      headers: captchaToken ? { 'X-SubFlow-Captcha': captchaToken } : {},
      body: { email },
    })
  }
  async function requestMFAOTP(mfaId: string, captchaToken = '') {
    assertRuntimeReady()
    return pb.send<{ otpId: string }>('/api/collections/users/request-otp', {
      method: 'POST',
      headers: captchaToken ? { 'X-SubFlow-Captcha': captchaToken } : {},
      body: { mfaId },
    })
  }
  async function confirmPasswordReset(token: string, password: string, passwordConfirm: string) {
    assertRuntimeReady()
    await pb.collection('users').confirmPasswordReset(token, password, passwordConfirm)
    logout()
    ready.value = true
  }
  async function requestEmailChange(newEmail: string) {
    assertRuntimeReady()
    if (!record.value) throw new Error(tr('notSignedIn'))
    await pb.collection('users').requestEmailChange(newEmail)
  }
  async function confirmEmailChange(token: string, password: string) {
    assertRuntimeReady()
    await pb.collection('users').confirmEmailChange(token, password)
    logout()
    ready.value = true
  }
  async function loginOTP(otpId: string, password: string, mfaId = '') {
    assertRuntimeReady()
    await pb.collection('users').authWithOTP(otpId, password, mfaId ? { mfaId } : {})
    authToken.value = pb.authStore.token; authValid.value = pb.authStore.isValid; record.value = pb.authStore.record
    await refreshAccess(); ready.value = true
  }

  async function updateProfile(input: { name?: string; timezone?: string; default_currency?: string; locale?: Locale }) {
    assertRuntimeReady()
    if (!record.value) throw new Error(tr('notSignedIn'))
    record.value = await pb.collection('users').update(record.value.id, input)
  }
  // The profile locale picks the language of invitation and notification
  // emails, so it follows the interface language. A failed sync is retried on
  // the next sign-in or language change; it never blocks the UI.
  let pendingLocale: Locale | undefined
  async function syncLocale(next: Locale = locale.value) {
    if (!authValid.value || !record.value || record.value.locale === next || pendingLocale === next || isMaintenanceBlocked()) return false
    pendingLocale = next
    try { await updateProfile({ locale: next }); return true } catch { return false } finally { if (pendingLocale === next) pendingLocale = undefined }
  }
  watch(() => authValid.value ? record.value?.id : undefined, id => { if (id) void syncLocale() })
  async function oauthProviders() { assertRuntimeReady(); const methods=await pb.collection('users').listAuthMethods(); return (methods.oauth2?.providers||[]) as OAuthProviderInfo[] }
  async function loginOAuth(provider:string) { assertRuntimeReady(); await pb.collection('users').authWithOAuth2({provider,createData:{timezone:Intl.DateTimeFormat().resolvedOptions().timeZone,default_currency:'TWD'}}); await refreshAccess() }
  // Calling authWithOAuth2 while already authenticated makes PocketBase link
  // the provider to the CURRENT record instead of matching/creating by
  // email — unless that provider is already linked to a different account,
  // in which case PocketBase silently authenticates as that other account
  // instead. Detect the mismatch and bail out rather than leaving the
  // session pointed at a stranger's account.
  async function linkOAuth(provider: string) {
    assertRuntimeReady()
    const originalId = record.value?.id
    await pb.collection('users').authWithOAuth2({ provider })
    if (pb.authStore.record?.id !== originalId) {
      logout()
      throw new ProviderLinkedElsewhereError(tr('providerLinkedElsewhere'))
    }
    await refreshAccess()
  }
  async function listLinkedProviders() {
    assertRuntimeReady()
    const api = new ApiClient(() => pb.authStore.token, logout)
    return (await api.get<{ provider: string; created: string }[]>('/auth/external-auths')).data
  }
  async function unlinkProvider(provider: string) {
    assertRuntimeReady()
    const api = new ApiClient(() => pb.authStore.token, logout)
    await api.delete(`/auth/external-auths/${encodeURIComponent(provider)}`)
  }
  function logout() {
    pb.authStore.clear(); authToken.value = ''; authValid.value = false; record.value = null; permissions.value=[]
  }
  async function signOut() {
    if (signingOut.value) return false
    signingOut.value = true
    try {
      const api = new ApiClient(() => pb.authStore.token, logout)
      await api.post('/auth/logout')
      logout()
      return true
    } catch {
      useToastStore().push('error', tr('logoutFailed'))
      return false
    } finally { signingOut.value = false }
  }
  return { record, ready, authenticated, token, name, permissions, accessCheckFailed, canAdminister, initialize, login, register, requestPasswordReset, requestOTP, requestMFAOTP, confirmPasswordReset, requestEmailChange, confirmEmailChange, loginOTP, updateProfile, syncLocale, oauthProviders, loginOAuth, linkOAuth, listLinkedProviders, unlinkProvider, refreshAccess, logout, signOut, signingOut }
})
