// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { nextTick } from 'vue'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { formatFileSize, translate, useI18n } from './i18n'
import { formatMoney } from './api/money'

describe('locale formatting', () => {
  it('formats file sizes with locale digits and KB/MB units', () => {
    expect(formatFileSize(512 * 1024, 'en')).toBe('512 kB')
    expect(formatFileSize(1.5 * 1024 * 1024, 'en')).toBe('1.5 MB')
    expect(formatFileSize(25 * 1024 * 1024, 'zh-TW')).toMatch(/^25\s?MB$/)
  })

  it('keeps zero-decimal currencies whole instead of dividing by 100', () => {
    expect(formatMoney(1500, 'JPY', 'en')).toBe('¥1,500')
    expect(formatMoney(1500, 'USD', 'en')).toBe('$15.00')
  })

  it('updates <html lang> and the document title with the locale', async () => {
    const { setLocale } = useI18n()
    setLocale('en')
    await nextTick()
    expect(document.documentElement.lang).toBe('en')
    expect(document.title).toBe(translate('en', 'appName'))
    setLocale('zh-TW')
    await nextTick()
    expect(document.documentElement.lang).toBe('zh-TW')
  })

  it('does not divide ledger or share amounts by a fixed 100', () => {
    for (const file of ['views/GroupLedgerView.vue', 'views/PersonalLedgerView.vue', 'views/ShareView.vue']) {
      expect(readFileSync(join(process.cwd(), 'src', file), 'utf8'), file).not.toMatch(/format\([^)]*\/ ?100\)/)
    }
  })
})
