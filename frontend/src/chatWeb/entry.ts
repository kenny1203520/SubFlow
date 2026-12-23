// How the chat page was opened, and how each way proves who opened it. One
// strategy per platform; adding a platform adds an entry to credentialProviders.

export interface SessionRequest { path: string; body: Record<string, string> }

export type ChatEntry =
  | { kind: 'code'; code: string }
  | { kind: 'platform'; platform: string; binding: string; params: URLSearchParams }

/** A failure to sign in that happens in the browser, before any request. */
export class ChatEntryError extends Error {
  reason: 'unsupported' | 'line_unavailable' | 'credential'
  constructor(reason: 'unsupported' | 'line_unavailable' | 'credential') {
    super(reason)
    this.reason = reason
  }
}

export interface CredentialProvider {
  /** True when the SDK must still read the address, so it cannot be cleared yet. */
  readsAddress: boolean
  credential(params: URLSearchParams): Promise<string>
}

const fragment = (hash: string) => new URLSearchParams(hash.replace(/^#/, ''))

/** The query values a mini app link may carry. A linking code never travels in one. */
const queryKeys = ['platform', 'binding', 'liffId']

/** The fragment's values, the mini app's query values, and those LINE's first redirect wraps in liff.state. */
function addressParams(hash: string, search: string) {
  const params = fragment(hash)
  const query = new URLSearchParams(search)
  for (const key of queryKeys) {
    const value = query.get(key)
    if (value && !params.has(key)) params.set(key, value)
  }
  const state = query.get('liff.state')
  if (state) {
    const [before = '', after = ''] = state.split('#')
    const query = before.includes('?') ? before.slice(before.indexOf('?') + 1) : ''
    for (const part of [new URLSearchParams(query), fragment(after)]) {
      for (const [key, value] of part) if (!params.has(key)) params.set(key, value)
    }
  }
  return params
}

export function readChatEntry(hash: string, search = ''): ChatEntry | null {
  const params = addressParams(hash, search)
  const code = params.get('code')
  if (code) return { kind: 'code', code }
  const platform = params.get('platform') ?? (params.has('tgWebAppData') ? 'telegram' : params.has('liffId') ? 'line' : '')
  const binding = params.get('binding') ?? new URLSearchParams(params.get('tgWebAppData') ?? '').get('start_param') ?? ''
  if (!binding) return null
  return { kind: 'platform', platform, binding, params }
}

// Telegram appends the signed init data to the fragment itself, so its script
// is not needed and no third-party code runs.
const telegram: CredentialProvider = {
  readsAddress: false,
  async credential(params) {
    const initData = params.get('tgWebAppData')
    if (!initData) throw new ChatEntryError('credential')
    return initData
  },
}

export const LIFF_SDK_URL = 'https://static.line-scdn.net/liff/edge/2/sdk.js'

export interface Liff {
  init(config: { liffId: string }): Promise<void>
  isLoggedIn(): boolean
  login(config?: { redirectUri?: string }): void
  getIDToken(): string | null
}

function loadLiff(): Promise<Liff> {
  const global = window as { liff?: Liff }
  if (global.liff) return Promise.resolve(global.liff)
  return new Promise((resolve, reject) => {
    const script = document.createElement('script')
    const fail = () => { script.remove(); reject(new ChatEntryError('line_unavailable')) }
    script.src = LIFF_SDK_URL
    script.onload = () => global.liff ? resolve(global.liff) : fail()
    script.onerror = fail
    document.head.append(script)
  })
}

// LINE only gives an ID token through its SDK, loaded for this platform alone.
const line: CredentialProvider = {
  readsAddress: true,
  async credential(params) {
    const liffId = params.get('liffId') ?? ''
    if (!/^\d+-\w+$/.test(liffId)) throw new ChatEntryError('credential')
    const liff = await loadLiff()
    try { await liff.init({ liffId }) } catch { throw new ChatEntryError('line_unavailable') }
    if (!liff.isLoggedIn()) {
      liff.login({ redirectUri: window.location.href })
      // The page is leaving for LINE's login.
      return new Promise<string>(() => {})
    }
    const token = liff.getIDToken()
    if (!token) throw new ChatEntryError('credential')
    return token
  },
}

export const credentialProviders: Readonly<Record<string, CredentialProvider>> = { telegram, line }

/**
 * Turns an entry into the session request, calling clearAddress as soon as the
 * secrets in the address are no longer needed, even when signing in fails.
 */
export async function sessionRequest(entry: ChatEntry, clearAddress: () => void | Promise<unknown>): Promise<SessionRequest> {
  if (entry.kind === 'code') {
    await clearAddress()
    return { path: '/chat-web/sessions', body: { code: entry.code } }
  }
  const provider = Object.hasOwn(credentialProviders, entry.platform) ? credentialProviders[entry.platform] : undefined
  if (!provider?.readsAddress) await clearAddress()
  if (!provider) throw new ChatEntryError('unsupported')
  try {
    const credential = await provider.credential(entry.params)
    return { path: '/chat-web/sessions/platform', body: { platform: entry.platform, binding: entry.binding, credential } }
  } finally {
    if (provider.readsAddress) await clearAddress()
  }
}
