import { describe, expect, it } from 'vitest'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { ApiError } from './client'
import { errorCodeKeys, errorKey, localizeError, localizeErrorCode } from './errorMessage'
import { isTranslationKey, translate, type TranslationKey } from '../i18n'

const en = (key: TranslationKey, values?: Record<string, string | number>) => translate('en', key, values)
const zh = (key: TranslationKey, values?: Record<string, string | number>) => translate('zh-TW', key, values)

describe('error localizer', () => {
  it('maps every code to a key that exists in both languages', () => {
    for (const [code, key] of Object.entries(errorCodeKeys)) {
      expect(isTranslationKey(key), code).toBe(true)
      expect(en(key), code).not.toBe(key)
      expect(zh(key), code).not.toBe(key)
    }
  })

  it('covers every error code the HTTP API writes through fail()', () => {
    const source = readFileSync(join(process.cwd(), '../backend/internal/transport/httpapi/api.go'), 'utf8').split('func fail(')[1]!.split('\n}')[0]!
    const codes = new Set([...source.matchAll(/code(?:, message)? = [^"\n]*"([a-z_]+)"/g)].map(match => match[1]!))
    for (const match of source.matchAll(/status, code(?:, message)? = [^,]+, "([a-z_]+)"/g)) codes.add(match[1]!)
    expect(codes.size).toBeGreaterThan(10)
    for (const code of codes) expect(errorCodeKeys[code], code).toBeTruthy()
  })

  it('covers every code an import can be rejected with', () => {
    const backend = join(process.cwd(), '../backend/internal')
    const read = (path: string) => readFileSync(join(backend, path), 'utf8')
    const sources = ['application/import_file.go', 'application/import_preset.go', 'application/import_service.go'].map(read).join('')
    const codes = new Set([
      ...[...sources.matchAll(/importError\("([a-z0-9_]+)"\)/g)].map(match => match[1]!),
      ...[...read('transport/httpapi/imports.go').matchAll(/return upload, "([a-z_]+)"/g)].map(match => match[1]!),
    ])
    expect(codes.size).toBeGreaterThan(10)
    for (const code of codes) expect(errorCodeKeys[`import_${code}`], code).toBeTruthy()
  })

  it('never echoes the raw server message', () => {
    const reason = new ApiError(503, 'audit_unavailable', '稽核紀錄暫時無法寫入，操作未完成')
    expect(localizeError(reason, en)).toBe(en('errorAuditUnavailable'))
    expect(localizeError(new ApiError(400, 'something_new', 'raw backend text'), en)).toBe(en('requestFailed'))
    expect(localizeError(new Error('boom'), en, 'unexpectedError')).toBe(en('unexpectedError'))
  })

  it('prefers known details and handles TLS codes by prefix', () => {
    expect(errorKey('configuration_error', 'share_key_missing')).toBe('errorShareKeyMissing')
    expect(errorKey('tls_certificate_update_failed')).toBe('tlsCertificateSaveFailed')
  })

  it('localizes stored outbox codes and falls back for legacy text', () => {
    expect(localizeErrorCode('conflict', zh)).toBe(zh('conflict'))
    expect(localizeErrorCode('資料狀態衝突', zh)).toBe(zh('requestFailed'))
  })

  it('leaves no view showing a raw Error.message', () => {
    const files = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap(entry => entry.isDirectory() ? files(join(dir, entry.name)) : /\.(vue)$/.test(entry.name) ? [join(dir, entry.name)] : [])
    const offenders = files(join(process.cwd(), 'src')).filter(file => /(\w+) instanceof Error ?\? ?\1\.message/.test(readFileSync(file, 'utf8')))
    expect(offenders).toEqual([])
  })
})
