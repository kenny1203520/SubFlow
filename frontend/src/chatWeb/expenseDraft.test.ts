import { describe, expect, it } from 'vitest'
import type { ChatContext, ChatExpense } from './client'
import { draftError, draftInput, newDraft } from './expenseDraft'

const context: ChatContext = {
  group: { id: 'g1', name: 'Trip', currency: 'TWD', timezone: 'Asia/Taipei' },
  me: { memberId: 'u1', name: 'Amy', linked: true },
  members: [{ id: 'u1', name: 'Amy', placeholder: false }, { id: 'u2', name: 'Bo', placeholder: true }],
  categories: [],
}
const expense = {
  id: 'e1', title: 'Dinner', amountMinor: 30000, currency: 'TWD', paidBy: 'u2', incurredOn: '2026-01-01T17:00:00Z', notes: 'n', categoryId: 'c1',
  splitMode: 'shares', splits: [{ userId: 'u1', amountMinor: 20000, shares: 2 }, { userId: 'u2', amountMinor: 10000, shares: 1 }], editable: true,
} as unknown as ChatExpense

describe('chat expense draft', () => {
  it.each([
    ['equal', {}, [{ userId: 'u1', amountMinor: 0 }, { userId: 'u2', amountMinor: 0 }]],
    ['amount', { u1: '200', u2: '100' }, [{ userId: 'u1', amountMinor: 20000 }, { userId: 'u2', amountMinor: 10000 }]],
    ['percentage', { u1: '60', u2: '40' }, [{ userId: 'u1', amountMinor: 0, percentageBasisPoints: 6000 }, { userId: 'u2', amountMinor: 0, percentageBasisPoints: 4000 }]],
    ['shares', { u1: '2' }, [{ userId: 'u1', amountMinor: 0, shares: 2 }, { userId: 'u2', amountMinor: 0, shares: 1 }]],
  ] as const)('sends %s splits', (splitMode, values, splits) => {
    const draft = { ...newDraft(context), title: ' Lunch ', amount: '300', splitMode, values: { ...values } }
    expect(draftError(draft, context)).toBeNull()
    expect(draftInput(draft, context)).toMatchObject({ title: 'Lunch', amountMinor: 30000, paidBy: 'u1', splitMode, splits })
  })

  it('explains a split that cannot be saved', () => {
    const draft = { ...newDraft(context), title: 'x', amount: '300', splitMode: 'percentage' as const, values: { u1: '10' } }
    expect(draftError(draft, context)).toBe('splitInvalidPercentage')
    expect(draftError({ ...newDraft(context), title: 'x' }, context)).toBe('invalidRequest')
  })

  it('lets someone who is not yet a member pay and share as themselves', () => {
    const newcomer = { ...context, me: { memberId: '', name: 'Cy', linked: false } }
    const draft = { ...newDraft(newcomer), title: 'x', amount: '300' }
    expect(draftInput(draft, newcomer)).toMatchObject({ paidBy: 'me', splitMode: 'equal', splits: [{ userId: 'me' }, { userId: 'u1' }, { userId: 'u2' }] })
    const custom = { ...draft, splitMode: 'amount' as const, participants: { me: true, u1: true, u2: false }, values: { me: '100', u1: '200' } }
    expect(draftError(custom, newcomer)).toBeNull()
    expect(draftInput(custom, newcomer).splits).toEqual([{ userId: 'me', amountMinor: 10000 }, { userId: 'u1', amountMinor: 20000 }])
  })

  it('round-trips an existing expense and only sends a date the user changed', () => {
    const draft = newDraft(context, expense)
    // 17:00 UTC is already the next day in the group's timezone.
    expect(draft).toMatchObject({ date: '2026-01-02', amount: '300.00', splitMode: 'shares', values: { u1: '2', u2: '1' }, paidBy: 'u2' })
    expect(draftInput(draft, context, expense)).not.toHaveProperty('incurredOn')
    expect(draftInput({ ...draft, date: '2026-01-05' }, context, expense).incurredOn).toBe('2026-01-05')
  })

  it('sends a rate only for a foreign currency', () => {
    const draft = { ...newDraft(context), title: 'x', amount: '5', currency: 'USD', rateMode: 'manual' as const }
    expect(draftError(draft, context)).toBe('invalidRequest')
    expect(draftInput({ ...draft, exchangeRate: '32' }, context)).toMatchObject({ currency: 'USD', rateMode: 'manual', exchangeRate: '32' })
    expect(draftInput({ ...draft, currency: 'TWD' }, context)).not.toHaveProperty('rateMode')
  })
})
