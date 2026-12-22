import { describe, expect, it } from 'vitest'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { en } from './locales/en'
import { zhTW } from './locales/zh-TW'
import { adminExtras, systemPermissionText } from './locales/admin'
import { upgradeMessages } from './locales/upgrades'
import { accountSecurityMessages } from './locales/account-security'
import { auditText } from './locales/audit'
import { importMessages } from './locales/imports'
import { incomeAttachmentAudit } from './locales/incomeAttachments'
import { chatAudit, chatMessages, chatReasonKeys } from './locales/chat'
import { isTranslationKey, translate } from './i18n'

type Tree = { [key: string]: string | Tree }

function flatten(tree: Tree, prefix = ''): Record<string, string> {
  return Object.fromEntries(Object.entries(tree).flatMap(([key, value]) => typeof value === 'string' ? [[prefix + key, value]] : Object.entries(flatten(value, `${prefix}${key}.`))))
}

const pairs: [string, Tree, Tree][] = [
  ['main', zhTW as Tree, en as Tree],
  ['admin', adminExtras['zh-TW'] as Tree, adminExtras.en as Tree],
  ['systemPermissions', systemPermissionText['zh-TW'] as unknown as Tree, systemPermissionText.en as unknown as Tree],
  ['upgrades', upgradeMessages['zh-TW'] as Tree, upgradeMessages.en as Tree],
  ['accountSecurity', accountSecurityMessages['zh-TW'] as Tree, accountSecurityMessages.en as Tree],
  ['imports', importMessages['zh-TW'] as Tree, importMessages.en as Tree],
  ['chat', chatMessages['zh-TW'] as Tree, chatMessages.en as Tree],
  ['chatAudit', chatAudit['zh-TW'] as unknown as Tree, chatAudit.en as unknown as Tree],
  ['audit', auditText['zh-TW'] as unknown as Tree, auditText.en as unknown as Tree],
  ['incomeAttachmentAudit', incomeAttachmentAudit['zh-TW'] as unknown as Tree, incomeAttachmentAudit.en as unknown as Tree],
]

const placeholders = (text: string) => [...text.matchAll(/\{(\w+)\}/g)].map(match => match[1]).sort()

function sourceFiles(directory: string): string[] {
  return readdirSync(directory, { withFileTypes: true }).flatMap(entry => {
    const path = join(directory, entry.name)
    if (entry.isDirectory()) return entry.name === 'locales' ? [] : sourceFiles(path)
    return /\.(vue|ts)$/.test(entry.name) && !entry.name.endsWith('.test.ts') ? [path] : []
  })
}

describe('locale dictionaries', () => {
  it.each(pairs)('%s has the same keys in zh-TW and en', (_, zh, english) => {
    expect(Object.keys(flatten(english)).sort()).toEqual(Object.keys(flatten(zh)).sort())
  })

  it.each(pairs)('%s uses the same placeholder names in both languages', (_, zh, english) => {
    const zhFlat = flatten(zh), enFlat = flatten(english)
    for (const [key, text] of Object.entries(zhFlat)) expect(placeholders(enFlat[key] ?? ''), key).toEqual(placeholders(text))
  })

  it('does not shadow main-dictionary keys in the admin dictionary', () => {
    expect(Object.keys(adminExtras.en).filter(key => Object.hasOwn(en, key))).toEqual([])
  })

  it('defines every literal translation key used in source', () => {
    const missing: string[] = []
    for (const file of sourceFiles(join(process.cwd(), 'src'))) {
      const text = readFileSync(file, 'utf8')
      for (const match of text.matchAll(/\btr\(\s*['"]([A-Za-z_]\w*)['"]/g)) if (!isTranslationKey(match[1]!)) missing.push(`${file}: tr('${match[1]}')`)
      for (const match of text.matchAll(/(?<![\w.$])t\.(?:value\.)?([A-Za-z_]\w*)\b/g)) if (match[1] !== 'value' && !Object.hasOwn(en, match[1]!)) missing.push(`${file}: t.${match[1]}`)
    }
    expect(missing).toEqual([])
  })

  it('translates every chat reason code', () => {
    expect(Object.values(chatReasonKeys).filter(key => !isTranslationKey(key))).toEqual([])
  })

  it('substitutes placeholders and falls back to the key for unknown values', () => {
    expect(translate('en', 'removeIncomeConfirm', { name: 'Rent' })).toBe('Remove “Rent”?')
    expect(isTranslationKey('definitelyNotAKey')).toBe(false)
  })
})
