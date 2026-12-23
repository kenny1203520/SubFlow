import { ApiClient } from '../api/client'
import type { BaseSplit, Category, Currency, Expense, Meta, RateMode, SplitMode } from '../api/types'
import type { SessionRequest } from './entry'
import { ChatSessionStore, type ChatWebSession } from './session'

export const CHAT_TOKEN_HEADER = 'X-SubFlow-Chat-Token'

/** Stands for the user in a new expense: before their first one they have no member id. */
export const SELF_MEMBER_ID = 'me'

export interface ChatMember { id: string; name: string; placeholder: boolean }
export interface ChatContext {
  group: { id: string; name: string; currency: Currency; timezone: string }
  me: { memberId: string; name: string; linked: boolean }
  members: ChatMember[]
  categories: Category[]
}
export interface ChatBalance { userId: string; name: string; amountMinor: number }
export interface ChatSuggestion { fromUserId: string; fromName: string; toUserId: string; toName: string; amountMinor: number; currency: Currency }
export interface ChatBalances { balances: ChatBalance[]; suggestions: ChatSuggestion[] }
export type ChatExpense = Expense & { editable: boolean; categoryInfo?: Category }
export interface ChatExpensePage { items: ChatExpense[]; meta?: Meta }
export interface ChatExpenseInput {
  title: string
  amountMinor: number
  currency: Currency
  paidBy?: string
  splitMode?: SplitMode
  splits?: BaseSplit[]
  incurredOn?: string
  notes?: string
  categoryId?: string
  rateMode?: RateMode
  exchangeRate?: string
}

/** The chat page's API: it authenticates with the chat token, never a login. */
export class ChatWebClient {
  private api: ApiClient
  private sessions: ChatSessionStore

  constructor(onExpired: () => void, sessions = new ChatSessionStore()) {
    this.sessions = sessions
    this.api = new ApiClient(() => '', () => { if (this.sessions.load()) { this.sessions.clear(); onExpired() } })
  }

  get hasSession() { return this.sessions.load() !== null }

  private send<T>(path: string, options: RequestInit = {}) {
    const headers = new Headers(options.headers)
    const session = this.sessions.load()
    if (session) headers.set(CHAT_TOKEN_HEADER, session.token)
    return this.api.request<T>(path, { ...options, headers, cache: 'no-store', credentials: 'omit' })
  }

  /** Trades what the chat platform handed the page for a session. */
  async open(request: SessionRequest) {
    this.sessions.clear()
    const session = (await this.send<ChatWebSession>(request.path, { method: 'POST', body: JSON.stringify(request.body) })).data
    this.sessions.save(session)
  }

  async context() { return (await this.send<ChatContext>('/chat-web/group')).data }

  async balances() {
    const data = (await this.send<ChatBalances>('/chat-web/balances')).data
    return { balances: data.balances ?? [], suggestions: data.suggestions ?? [] }
  }

  async expenses(page: number): Promise<ChatExpensePage> {
    const result = await this.send<ChatExpense[] | null>(`/chat-web/expenses?page=${page}&perPage=20`)
    return { items: result.data ?? [], meta: result.meta }
  }

  async createExpense(input: ChatExpenseInput) {
    await this.send('/chat-web/expenses', { method: 'POST', body: JSON.stringify(input) })
  }

  async updateExpense(id: string, input: ChatExpenseInput) {
    await this.send(`/chat-web/expenses/${encodeURIComponent(id)}`, { method: 'PATCH', body: JSON.stringify(input) })
  }
}
