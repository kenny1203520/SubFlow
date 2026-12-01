import { ApiError } from './api/client'
import type { TranslationKey } from './i18n'

export type AuthAction = 'login' | 'register' | 'otp-request' | 'otp-verify' | 'mfa-request' | 'mfa-verify' | 'reset-request' | 'reset-confirm' | 'email-change-confirm' | 'oauth'

type FieldErrors = Record<string, { code?: string } | undefined>
type AuthFailure = { status?: number; isAbort?: boolean; message?: string; response?: { message?: string; data?: FieldErrors }; data?: { message?: string; data?: FieldErrors } }

// Machine-readable messages that SubFlow's PocketBase hooks return verbatim.
const exactMessages: Record<string, TranslationKey> = {
  captcha_verification_failed: 'captchaVerificationFailed',
  oidc_verified_email_required: 'oidcVerifiedEmailRequired',
}

const rejectedKeys: Record<AuthAction, TranslationKey> = {
  login: 'invalidCredentials',
  register: 'invalidRequest',
  'otp-request': 'otpRequestFailed',
  'otp-verify': 'otpInvalidOrExpired',
  'mfa-request': 'mfaExpired',
  'mfa-verify': 'otpInvalidOrExpired',
  'reset-request': 'resetEmailRequestFailed',
  'reset-confirm': 'accountLinkExpired',
  'email-change-confirm': 'accountLinkExpired',
  oauth: 'authenticationUnavailable',
}

/** Picks localized copy for a sign-in failure from its status, the action, and exact hook codes only. */
export function authErrorKey(reason: unknown, action: AuthAction): TranslationKey {
  if (reason instanceof ApiError) return reason.code === 'rate_limited' ? 'errorRateLimited' : reason.code === 'maintenance' ? 'errorMaintenance' : 'authenticationUnavailable'
  const value = (reason ?? {}) as AuthFailure
  for (const message of [value.response?.message, value.data?.message, value.message]) {
    const key = message ? exactMessages[message.trim()] : undefined
    if (key) return key
  }
  const fields = value.response?.data ?? value.data?.data ?? {}
  const status = value.status ?? 0
  if (action === 'oauth' && fields.email?.code === 'validation_required') return 'oidcVerifiedEmailRequired'
  if (action === 'email-change-confirm' && fields.password) return 'invalidCredentials'
  if (status === 429) return 'errorRateLimited'
  if (status === 403) return action === 'register' || action === 'oauth' ? 'registrationDisabled' : 'authenticationUnavailable'
  if (status === 401 && action === 'mfa-verify') return 'mfaExpired'
  if (status === 400 || status === 401 || status === 404) return rejectedKeys[action]
  if (status >= 500 && (action === 'otp-request' || action === 'mfa-request' || action === 'reset-request')) return rejectedKeys[action]
  return 'authenticationUnavailable'
}
