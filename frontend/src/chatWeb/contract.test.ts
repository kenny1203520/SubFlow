import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'
import { chatFieldKeys, type ChatPlatform, type ChatPlatformField } from '../api/chat'
import { chatMessages } from '../locales/chat'
import { SELF_MEMBER_ID } from './client'
import { readChatEntry } from './entry'

// Written and checked by the Go test chat_contract_test.go.
const contract = JSON.parse(readFileSync(join(process.cwd(), '..', 'backend', 'internal', 'chatbot', 'testdata', 'web_contract.json'), 'utf8')) as {
  platforms: Record<string, ChatPlatformField[]>
  platformResponseKeys: string[]
  bindingId: string
  selfMemberId: string
  miniApps: Record<string, string>
}

const fields = [...new Set(Object.values(contract.platforms).flat().map(field => field.key))]

/** How each platform turns the address the bot sends into the page it opens. */
const landings: Record<string, (address: URL) => { search: string; hash: string }[]> = {
  // Telegram opens the registered page and signs startapp into start_param.
  telegram: address => {
    const initData = new URLSearchParams({ user: '{"id":1}', start_param: address.searchParams.get('startapp')!, hash: 'x' }).toString()
    return [{ search: '', hash: `#${new URLSearchParams({ tgWebAppData: initData, tgWebAppVersion: '8.0' })}` }]
  },
  // LIFF wraps the query in liff.state, then restores it after liff.init.
  line: address => [
    { search: `?${new URLSearchParams({ 'liff.state': address.search })}`, hash: '' },
    { search: address.search, hash: '' },
  ],
}

describe('contract with the chat adapters', () => {
  it.each(fields)('labels and explains the %s setting in every locale', field => {
    const keys = chatFieldKeys(field)
    for (const [locale, messages] of Object.entries(chatMessages)) {
      expect(Object.keys(messages), locale).toEqual(expect.arrayContaining([keys.label, keys.help]))
    }
  })

  it('reads exactly the settings response the server sends', () => {
    const expected: Record<keyof ChatPlatform, true> = { platform: true, fields: true, enabled: true, settings: true, secretsSet: true, webhookPath: true, webhookUrl: true }
    expect(contract.platformResponseKeys).toEqual(Object.keys(expected).sort())
  })

  it.each(Object.entries(contract.miniApps))('signs in from the %s mini app link', (platform, link) => {
    for (const { search, hash } of landings[platform]!(new URL(link))) {
      const entry = readChatEntry(hash, search)
      expect(entry).toMatchObject({ kind: 'platform', platform, binding: contract.bindingId })
      if (platform === 'line' && entry?.kind === 'platform') expect(entry.params.get('liffId')).toBe(new URL(link).pathname.slice(1))
    }
  })

  it('names the user themselves as the server expects', () => {
    expect(SELF_MEMBER_ID).toBe(contract.selfMemberId)
  })

  it('never takes a linking code from the query', () => {
    expect(readChatEntry('', '?code=oauth-callback-code')).toBeNull()
  })
})
