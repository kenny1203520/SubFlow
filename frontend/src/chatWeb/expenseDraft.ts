import { majorToMinor, minorToInput } from '../api/money'
import { buildSplits, splitError, splitValues } from '../api/splitStrategies'
import type { Currency, RateMode, SplitMode } from '../api/types'
import { toDateInput, todayInput } from '../dateInput'
import type { ChatContext, ChatExpense, ChatExpenseInput } from './client'

export interface ExpenseDraft {
  title: string
  amount: string | number
  currency: Currency
  /** Empty means whoever is using the page, who may not be a member yet. */
  paidBy: string
  date: string
  notes: string
  categoryId: string
  rateMode: RateMode
  exchangeRate: string
  splitMode: SplitMode
  participants: Record<string, boolean>
  values: Record<string, string>
}

/** Everyone the split editor lists: the members, plus anyone already in the split. */
export function draftMemberIds(context: ChatContext, expense?: ChatExpense) {
  return [...new Set([...context.members.map(member => member.id), ...(expense?.splits ?? []).map(split => split.userId)])]
}

export function newDraft(context: ChatContext, expense?: ChatExpense): ExpenseDraft {
  const { group, me } = context
  const ids = draftMemberIds(context, expense)
  if (!expense) {
    return {
      title: '', amount: '', currency: group.currency, paidBy: me.memberId, date: todayInput(group.timezone), notes: '', categoryId: '',
      rateMode: 'automatic', exchangeRate: '', splitMode: 'equal', participants: Object.fromEntries(ids.map(id => [id, true])), values: {},
    }
  }
  const mode = expense.splitMode || 'equal'
  const sharing = new Set((expense.splits ?? []).map(split => split.userId))
  return {
    title: expense.title, amount: minorToInput(expense.amountMinor, expense.currency), currency: expense.currency, paidBy: expense.paidBy,
    date: toDateInput(expense.incurredOn, group.timezone), notes: expense.notes ?? '', categoryId: expense.categoryId ?? '',
    rateMode: expense.rateMode ?? 'automatic', exchangeRate: expense.rateMode === 'manual' ? expense.exchangeRate ?? '' : '',
    splitMode: mode, participants: Object.fromEntries(ids.map(id => [id, sharing.has(id)])), values: splitValues(mode, expense.splits, expense.currency),
  }
}

/**
 * Someone without a member id cannot name themselves in a split, so an equal
 * split of everyone is left to the server, which counts them in.
 */
export function splitsWithEveryone(draft: ExpenseDraft, context: ChatContext) {
  return !context.me.memberId && draft.splitMode === 'equal' && context.members.every(member => draft.participants[member.id])
}

const selected = (draft: ExpenseDraft) => Object.keys(draft.participants).filter(id => draft.participants[id])

/** The message key explaining why the draft cannot be saved, or null. */
export function draftError(draft: ExpenseDraft, context: ChatContext) {
  if (!draft.title.trim()) return 'invalidRequest' as const
  const total = majorToMinor(draft.amount || 0, draft.currency)
  if (!(total > 0)) return 'invalidRequest' as const
  if (draft.currency !== context.group.currency && draft.rateMode === 'manual' && !(Number(draft.exchangeRate) > 0)) return 'invalidRequest' as const
  if (splitsWithEveryone(draft, context)) return null
  return splitError(draft.splitMode, selected(draft), draft.values, total, draft.currency, draft.paidBy)
}

export function draftInput(draft: ExpenseDraft, context: ChatContext, expense?: ChatExpense): ChatExpenseInput {
  const input: ChatExpenseInput = {
    title: draft.title.trim(), amountMinor: majorToMinor(draft.amount || 0, draft.currency), currency: draft.currency,
    notes: draft.notes, categoryId: draft.categoryId || undefined, paidBy: draft.paidBy || undefined,
  }
  // An unchanged date is left out so the stored time of day survives an edit.
  if (!expense || draft.date !== toDateInput(expense.incurredOn, context.group.timezone)) input.incurredOn = draft.date
  if (draft.currency !== context.group.currency) {
    input.rateMode = draft.rateMode
    if (draft.rateMode === 'manual') input.exchangeRate = String(draft.exchangeRate)
  }
  if (!splitsWithEveryone(draft, context)) {
    input.splitMode = draft.splitMode
    input.splits = buildSplits(draft.splitMode, selected(draft), draft.values, draft.currency)
  }
  return input
}
