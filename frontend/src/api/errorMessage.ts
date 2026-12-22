import { ApiError } from './client'
import type { TranslationKey } from '../i18n'
import { chatReasonKeys } from '../locales/chat'

type Translate = (key: TranslationKey, values?: Record<string, string | number>) => string

// Backend `error.message` text is a single-language developer hint, so the UI
// only ever shows copy chosen from the stable `error.code` (or `details`).
export const errorCodeKeys: Readonly<Record<string, TranslationKey>> = {
  ...chatReasonKeys,
  network_error: 'networkError',
  invalid_response: 'invalidResponse',
  request_failed: 'requestFailed',
  invalid_request: 'invalidRequest',
  conflict: 'conflict',
  not_found: 'notFound',
  internal_error: 'internalError',
  forbidden: 'forbiddenError',
  unauthorized: 'attachmentSessionExpired',
  rate_unavailable: 'rateUnavailable',
  rate_limited: 'errorRateLimited',
  audit_unavailable: 'errorAuditUnavailable',
  audit_log_unavailable: 'errorAuditUnavailable',
  configuration_error: 'errorConfigurationError',
  setup_disabled: 'errorSetupDisabled',
  setup_token_invalid: 'errorSetupTokenInvalid',
  client_update_required: 'errorClientUpdateRequired',
  maintenance: 'errorMaintenance',
  invalid_upload: 'errorInvalidUpload',
  attachment_format: 'attachmentFormatInvalid',
  attachment_name: 'attachmentNameInvalid',
  attachment_size: 'attachmentSizeLimit',
  attachment_count: 'attachmentCountLimit',
  attachment_storage: 'attachmentStorageFailed',
  invalid_certificate: 'tlsCertificateSaveFailed',
  certificate_storage_failed: 'tlsCertificateSaveFailed',
  certificate_manager_unavailable: 'tlsCertificateUnavailable',
  tls_certificate_unavailable: 'tlsCertificateUnavailable',
  subscription_version_missing: 'errorSubscriptionVersionMissing',
  subscription_split_invalid: 'errorSubscriptionSplitInvalid',
  subscription_post_failed: 'errorSubscriptionPostFailed',
  import_file_too_large: 'importErrorFileTooLarge',
  import_too_many_rows: 'importErrorTooManyRows',
  import_not_utf8: 'importErrorNotUtf8',
  import_invalid_csv: 'importErrorInvalidCsv',
  import_no_rows: 'importErrorNoRows',
  import_missing_header: 'importErrorMissingHeader',
  import_unknown_preset: 'importErrorInvalidMapping',
  import_invalid_mapping: 'importErrorInvalidMapping',
  import_needs_mapping: 'importErrorInvalidMapping',
  import_missing_file: 'importErrorMissingFile',
  import_file_changed: 'importErrorFileChanged',
  import_invalid_rows: 'importErrorInvalidRows',
  import_invalid_upload: 'errorInvalidUpload',
}

const detailKeys: Readonly<Record<string, TranslationKey>> = {
  share_url_unreadable: 'shareUrlUnreadable',
  share_key_missing: 'errorShareKeyMissing',
}

export function errorCode(reason: unknown) {
  return reason instanceof ApiError ? reason.code : 'internal_error'
}

export function errorKey(code: string, details = '', fallback: TranslationKey = 'requestFailed'): TranslationKey {
  if (details && detailKeys[details]) return detailKeys[details]
  if (errorCodeKeys[code]) return errorCodeKeys[code]
  if (code.startsWith('tls_certificate_')) return 'tlsCertificateSaveFailed'
  return fallback
}

/** Localized text for any thrown value; never echoes the raw server message. */
export function localizeError(reason: unknown, tr: Translate, fallback: TranslationKey = 'requestFailed') {
  return reason instanceof ApiError ? tr(errorKey(reason.code, reason.details, fallback)) : tr(fallback)
}

/** Localized text for a stored error code (e.g. an offline outbox failure). */
export function localizeErrorCode(code: string, tr: Translate, fallback: TranslationKey = 'requestFailed') {
  return tr(errorKey(code, '', fallback))
}
