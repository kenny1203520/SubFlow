import { majorToMinor, minorToInput } from '../api/money'
import { buildSplits, splitError, splitValues } from '../api/splitStrategies'
import type { Currency, RateMode, SplitMode } from '../api/types'
import { toDateInput, todayInput } from '../dateInput'
import { SELF_MEMBER_ID, type ChatContext, type ChatExpense, type ChatExpenseInput } from './client'

export interface ExpenseDraft {
  title: string
  amount: string | number
  currency: Currency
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

/** The user's member id, or the stand-in while they are not a member yet. */
export const selfMemberId = (context: ChatContext) => context.me.memberId || SELF_MEMBER_ID

/** Everyone the split editor lists: the members, the user, plus anyone already in the split. */
export function draftMemberIds(context: ChatContext, expense?: ChatExpense) {
  const self = context.me.memberId || expense ? [] : [SELF_MEMBER_ID]
  return [...new Set([...self, ...context.members.map(member => member.id), ...(expense?.splits ?? []).map(split => split.userId)])]
}

export function newDraft(context: ChatContext, expense?: ChatExpense): ExpenseDraft {
  const { group } = context
  const ids = draftMemberIds(context, expense)
  if (!expense) {
    return {
      title: '', amount: '', currency: group.currency, paidBy: selfMemberId(context), date: todayInput(group.timezone), notes: '', categoryId: '',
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

const selected = (draft: ExpenseDraft) => Object.keys(draft.participants).filter(id => draft.participants[id])

/** The message key explaining why the draft cannot be saved, or null. */
export function draftError(draft: ExpenseDraft, context: ChatContext) {
  if (!draft.title.trim()) return 'invalidRequest' as const
  const total = majorToMinor(draft.amount || 0, draft.currency)
  if (!(total > 0)) return 'invalidRequest' as const
  if (draft.currency !== context.group.currency && draft.rateMode === 'manual' && !(Number(draft.exchangeRate) > 0)) return 'invalidRequest' as const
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
  input.splitMode = draft.splitMode
  input.splits = buildSplits(draft.splitMode, selected(draft), draft.values, draft.currency)
  return input
}
