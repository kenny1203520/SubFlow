import { computed, ref, watchEffect } from 'vue'
import { en } from './locales/en'
import { zhTW, type MessageKey } from './locales/zh-TW'
import { adminExtras } from './locales/admin'
import { upgradeMessages } from './locales/upgrades'
import { accountSecurityMessages } from './locales/account-security'
import { importMessages } from './locales/imports'
import { chatMessages } from './locales/chat'

export type Locale = 'zh-TW' | 'en'
const stored = typeof localStorage !== 'undefined' ? localStorage.getItem('subflow-locale') : null
export const locale = ref<Locale>(stored === 'en' ? 'en' : 'zh-TW')
const messages = { 'zh-TW': zhTW, en } as const

// Lookup order matters: the main dictionary wins over the feature dictionaries.
const dictionaries = {
  'zh-TW': [zhTW, accountSecurityMessages['zh-TW'], upgradeMessages['zh-TW'], adminExtras['zh-TW'], importMessages['zh-TW'], chatMessages['zh-TW']],
  en: [en, accountSecurityMessages.en, upgradeMessages.en, adminExtras.en, importMessages.en, chatMessages.en],
} as const satisfies Record<Locale, readonly Record<string, string>[]>

export type TranslationKey = MessageKey | keyof typeof accountSecurityMessages['zh-TW'] | keyof typeof upgradeMessages['zh-TW'] | keyof typeof adminExtras['zh-TW'] | keyof typeof importMessages['zh-TW'] | keyof typeof chatMessages['zh-TW']

export function isTranslationKey(value: string): value is TranslationKey {
  return dictionaries['zh-TW'].some(dictionary => Object.hasOwn(dictionary, value))
}

export function translate(target: Locale, key: TranslationKey, values?: Record<string, string | number>) {
  const replacements = values ?? {}
  const dictionary = dictionaries[target].find(entry => Object.hasOwn(entry, key)) as Record<string, string> | undefined
  const text = dictionary?.[key] ?? key
  return text.replace(/\{(\w+)\}/g, (_, name: string) => String(replacements[name] ?? ''))
}

/** Binary-based KB/MB with locale digits and unit names (e.g. "1.5 MB", "820 kB"). */
export function formatFileSize(bytes: number, target: Locale) {
  const kilobytes = Math.max(0, bytes) / 1024
  const [value, unit] = kilobytes < 1024 ? [kilobytes, 'kilobyte'] : [kilobytes / 1024, 'megabyte']
  return new Intl.NumberFormat(target, { style: 'unit', unit, unitDisplay: 'short', maximumFractionDigits: value < 10 ? 1 : 0 }).format(value)
}

watchEffect(() => {
  if (typeof document === 'undefined') return
  document.documentElement.lang = locale.value
  document.title = translate(locale.value, 'appName')
})

export function useI18n() {
  const t = computed(() => messages[locale.value])
  function tr(key: TranslationKey, values?: Record<string, string | number>) {
    return translate(locale.value, key, values)
  }
  // For keys that come from data (status, type, …): translates known keys and
  // shows anything else as-is.
  function trMaybe(value: string, values?: Record<string, string | number>) {
    return isTranslationKey(value) ? tr(value, values) : value
  }
  function setLocale(next: Locale) {
    locale.value = next
    if (typeof localStorage !== 'undefined') localStorage.setItem('subflow-locale', next)
  }
  function formatDate(value: string | Date, options?: Intl.DateTimeFormatOptions) {
    const dateOptions = options ?? { dateStyle: 'medium' }
    return new Intl.DateTimeFormat(locale.value, dateOptions).format(new Date(value))
  }
  function formatMonth(value: string) {
    return new Intl.DateTimeFormat(locale.value, { year: 'numeric', month: 'long', timeZone: 'UTC' }).format(new Date(`${value}-01T00:00:00Z`))
  }
  function formatNumber(value: number, options?: Intl.NumberFormatOptions) {
    return new Intl.NumberFormat(locale.value, options).format(value)
  }
  function formatSize(bytes: number) {
    return formatFileSize(bytes, locale.value)
  }
  return { locale, t, tr, trMaybe, setLocale, formatDate, formatMonth, formatNumber, formatSize }
}

export type { MessageKey }
