import { describe, expect, it } from 'vitest'
import { buildSplits, MAX_SPLIT_SHARES, splitsValid, splitStrategies, splitValues } from './splitStrategies'

describe('split strategies', () => {
  it('sends only the fields owned by the selected mode', () => {
    expect(buildSplits('shares', ['a', 'b'], { a: '2' }, 'TWD')).toEqual([
      { userId: 'a', amountMinor: 0, shares: 2 },
      { userId: 'b', amountMinor: 0, shares: 1 },
    ])
    expect(buildSplits('percentage', ['a'], { a: '12.5' }, 'TWD')).toEqual([{ userId: 'a', amountMinor: 0, percentageBasisPoints: 1250 }])
    expect(buildSplits('amount', ['a'], { a: '12.5' }, 'TWD')).toEqual([{ userId: 'a', amountMinor: 1250 }])
    expect(buildSplits('equal', ['a'], { a: '12.5' }, 'TWD')).toEqual([{ userId: 'a', amountMinor: 0 }])
  })

  it('accepts whole positive shares, blank meaning one', () => {
    expect(splitsValid('shares', ['a', 'b'], { a: 3 }, 999, 'TWD')).toBe(true)
    for (const value of [0, -1, 1.5, MAX_SPLIT_SHARES + 1, 'x']) expect(splitsValid('shares', ['a'], { a: value as string }, 1, 'TWD')).toBe(false)
    expect(splitsValid('shares', [], {}, 1, 'TWD')).toBe(false)
  })

  it('keeps the existing amount and percentage total rules', () => {
    expect(splitsValid('amount', ['a', 'b'], { a: '1', b: '2' }, 300, 'TWD')).toBe(true)
    expect(splitsValid('amount', ['a'], { a: '1' }, 300, 'TWD')).toBe(false)
    expect(splitsValid('percentage', ['a', 'b'], { a: '33.33', b: '66.67' }, 0, 'TWD')).toBe(true)
    expect(splitsValid('percentage', ['a'], { a: '99' }, 0, 'TWD')).toBe(false)
    expect(splitsValid('equal', ['a'], {}, 0, 'TWD')).toBe(true)
  })

  it('restores the form value from a stored split', () => {
    const stored = [{ userId: 'a', amountMinor: 250, shares: 1, percentageBasisPoints: 2500 }]
    expect(splitValues('shares', stored, 'TWD')).toEqual({ a: '1' })
    expect(splitValues('percentage', stored, 'TWD')).toEqual({ a: '25' })
    expect(splitValues('amount', stored, 'TWD')).toEqual({ a: '2.50' })
    expect(splitValues('amount', undefined, 'TWD')).toEqual({})
  })

  it('offers every mode once', () => {
    expect(Object.keys(splitStrategies)).toEqual(['equal', 'amount', 'percentage', 'shares'])
  })
})
