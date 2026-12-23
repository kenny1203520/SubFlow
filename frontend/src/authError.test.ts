import { describe, expect, it } from 'vitest'
import { authErrorKey } from './authError'

const pbError = (status: number, message = 'Something went wrong.', data: Record<string, { code: string }> = {}) => ({ status, message, response: { message, data } })

describe('authErrorKey', () => {
  it('matches SubFlow hook codes exactly', () => {
    expect(authErrorKey(pbError(400, 'captcha_verification_failed'), 'login')).toBe('captchaVerificationFailed')
    expect(authErrorKey(pbError(400, 'oidc_verified_email_required'), 'oauth')).toBe('oidcVerifiedEmailRequired')
    // Free text that merely mentions a keyword no longer changes the outcome.
    expect(authErrorKey(pbError(400, 'Invalid captcha token format in email'), 'login')).toBe('invalidCredentials')
  })

  it('maps rejected requests by the action that failed', () => {
    expect(authErrorKey(pbError(400, 'Failed to authenticate.'), 'login')).toBe('invalidCredentials')
    expect(authErrorKey(pbError(400), 'otp-verify')).toBe('otpInvalidOrExpired')
    expect(authErrorKey(pbError(401), 'mfa-verify')).toBe('mfaExpired')
    expect(authErrorKey(pbError(400, 'Invalid or expired MFA challenge.'), 'mfa-request')).toBe('mfaExpired')
    expect(authErrorKey(pbError(400), 'reset-confirm')).toBe('accountLinkExpired')
    expect(authErrorKey(pbError(400, 'x', { password: { code: 'validation_invalid_password' } }), 'email-change-confirm')).toBe('invalidCredentials')
    expect(authErrorKey(pbError(500), 'otp-request')).toBe('otpRequestFailed')
  })

  it('uses status for throttling and disabled registration', () => {
    expect(authErrorKey(pbError(429), 'login')).toBe('errorRateLimited')
    expect(authErrorKey(pbError(403, 'New user registration is disabled'), 'register')).toBe('registrationDisabled')
    expect(authErrorKey(pbError(403), 'oauth')).toBe('registrationDisabled')
    expect(authErrorKey(pbError(400, 'x', { email: { code: 'validation_required' } }), 'oauth')).toBe('oidcVerifiedEmailRequired')
    expect(authErrorKey(new Error('network'), 'login')).toBe('authenticationUnavailable')
  })
})
