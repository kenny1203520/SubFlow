import { describe, expect, it } from 'vitest'
import { buildSplits, MAX_SPLIT_SHARES, splitError, splitStrategies, splitValues } from './splitStrategies'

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
    expect(splitError('shares', ['a', 'b'], { a: 3 }, 999, 'TWD', 'a')).toBeNull()
    for (const value of [0, -1, 1.5, MAX_SPLIT_SHARES + 1, 'x']) expect(splitError('shares', ['a'], { a: value as string }, 1, 'TWD', 'a')).toBe('splitInvalidShares')
    expect(splitError('shares', [], {}, 1, 'TWD', 'a')).toBe('splitInvalidShares')
  })

  it('keeps the existing amount and percentage total rules', () => {
    expect(splitError('amount', ['a', 'b'], { a: '1', b: '2' }, 300, 'TWD', 'a')).toBeNull()
    expect(splitError('amount', ['a'], { a: '1' }, 300, 'TWD', 'a')).toBe('splitInvalidAmount')
    expect(splitError('percentage', ['a', 'b'], { a: '33.33', b: '66.67' }, 0, 'TWD', 'a')).toBeNull()
    expect(splitError('percentage', ['a'], { a: '99' }, 0, 'TWD', 'a')).toBe('splitInvalidPercentage')
    expect(splitError('equal', ['a'], {}, 0, 'TWD', 'a')).toBeNull()
  })

  it('refuses a split that would leave someone owing nothing', () => {
    expect(splitError('shares', ['a', 'b'], { a: 100 }, 50, 'TWD', 'a')).toBe('splitZeroShare')
    expect(splitError('shares', ['b', 'a'], { a: 100 }, 50, 'TWD', 'b')).toBeNull()
    expect(splitError('percentage', ['a', 'b'], { a: '0.01', b: '99.99' }, 100, 'TWD', 'b')).toBe('splitZeroShare')
    expect(splitError('equal', ['a', 'b', 'c'], {}, 2, 'TWD', 'a')).toBe('splitZeroShare')
  })

  it('treats a zero amount or percentage as not sharing', () => {
    expect(splitError('percentage', ['a', 'b'], { a: '100', b: '0' }, 100, 'TWD', 'b')).toBeNull()
    expect(splitError('amount', ['a', 'b'], { a: '1' }, 100, 'TWD', 'a')).toBeNull()
    expect(splitError('amount', ['a', 'b'], {}, 100, 'TWD', 'a')).toBe('splitInvalidAmount')
    expect(splitError('shares', ['a', 'b'], { a: 1, b: 0 }, 100, 'TWD', 'a')).toBe('splitInvalidShares')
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
