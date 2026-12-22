import { amountStep, majorToMinor, minorToInput } from './money'
import type { BaseSplit, Currency, SplitMode } from './types'

export const MAX_SPLIT_SHARES = 1_000_000

// A form value is a string until <input type="number"> v-model casts it.
type FormValue = string | number | undefined
export type SplitFormValues = Record<string, FormValue>

// One object per split mode: how its input behaves, what it sends and when it
// is valid. The server re-validates and does the actual allocation.
export interface SplitStrategy {
  labelKey: 'splitEqual' | 'splitAmount' | 'splitPercentage' | 'splitShares'
  invalidKey: 'splitInvalidAmount' | 'splitInvalidPercentage' | 'splitInvalidShares'
  hasInput: boolean
  min: string
  placeholder?: string
  step: (currency: Currency | string) => string
  toSplit: (value: FormValue, currency: Currency | string) => Omit<BaseSplit, 'userId'>
  fromSplit: (split: BaseSplit, currency: Currency | string) => string
  isValid: (values: FormValue[], totalMinor: number, currency: Currency | string) => boolean
}

const sum = (values: number[]) => values.reduce((total, value) => total + value, 0)
const basisPoints = (value: FormValue) => Math.round(Number(value || 0) * 100)
// A blank shares field counts as one share, as its placeholder shows.
const shareCount = (value: FormValue) => Number(value === undefined || value === '' ? 1 : value)

export const splitStrategies: Record<SplitMode, SplitStrategy> = {
  equal: {
    labelKey: 'splitEqual', invalidKey: 'splitInvalidAmount', hasInput: false, min: '0', step: amountStep,
    toSplit: () => ({ amountMinor: 0 }),
    fromSplit: (split, currency) => minorToInput(split.amountMinor, currency),
    isValid: () => true,
  },
  amount: {
    labelKey: 'splitAmount', invalidKey: 'splitInvalidAmount', hasInput: true, min: '0', step: amountStep,
    toSplit: (value, currency) => ({ amountMinor: majorToMinor(value || '0', currency) }),
    fromSplit: (split, currency) => minorToInput(split.amountMinor, currency),
    isValid: (values, totalMinor, currency) => sum(values.map(value => majorToMinor(value || '0', currency))) === totalMinor,
  },
  percentage: {
    labelKey: 'splitPercentage', invalidKey: 'splitInvalidPercentage', hasInput: true, min: '0', step: () => '0.01',
    toSplit: value => ({ amountMinor: 0, percentageBasisPoints: basisPoints(value) }),
    fromSplit: split => String((split.percentageBasisPoints || 0) / 100),
    isValid: values => sum(values.map(basisPoints)) === 10000,
  },
  shares: {
    labelKey: 'splitShares', invalidKey: 'splitInvalidShares', hasInput: true, min: '1', placeholder: '1', step: () => '1',
    toSplit: value => ({ amountMinor: 0, shares: shareCount(value) }),
    fromSplit: split => String(split.shares || 1),
    isValid: values => values.map(shareCount).every(count => Number.isInteger(count) && count >= 1 && count <= MAX_SPLIT_SHARES),
  },
}

export function buildSplits(mode: SplitMode, userIds: string[], values: SplitFormValues, currency: Currency | string): BaseSplit[] {
  return userIds.map(userId => ({ userId, ...splitStrategies[mode].toSplit(values[userId], currency) }))
}

export function splitsValid(mode: SplitMode, userIds: string[], values: SplitFormValues, totalMinor: number, currency: Currency | string) {
  return userIds.length > 0 && splitStrategies[mode].isValid(userIds.map(id => values[id]), totalMinor, currency)
}

export function splitValues(mode: SplitMode, splits: BaseSplit[] | undefined, currency: Currency | string): Record<string, string> {
  return Object.fromEntries((splits || []).map(split => [split.userId, splitStrategies[mode].fromSplit(split, currency)]))
}
