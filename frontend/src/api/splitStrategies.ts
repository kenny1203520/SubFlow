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
  // Proportion each participant gets, used to mirror the server's allocation.
  weight: (value: FormValue, currency: Currency | string) => number
  // Whether a zero entry means "not sharing", as it does on the server.
  zeroExcludes?: boolean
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
    weight: () => 1,
    toSplit: () => ({ amountMinor: 0 }),
    fromSplit: (split, currency) => minorToInput(split.amountMinor, currency),
    isValid: () => true,
  },
  amount: {
    labelKey: 'splitAmount', invalidKey: 'splitInvalidAmount', hasInput: true, zeroExcludes: true, min: '0', step: amountStep,
    weight: (value, currency) => majorToMinor(value || '0', currency),
    toSplit: (value, currency) => ({ amountMinor: majorToMinor(value || '0', currency) }),
    fromSplit: (split, currency) => minorToInput(split.amountMinor, currency),
    isValid: (values, totalMinor, currency) => sum(values.map(value => majorToMinor(value || '0', currency))) === totalMinor,
  },
  percentage: {
    labelKey: 'splitPercentage', invalidKey: 'splitInvalidPercentage', hasInput: true, zeroExcludes: true, min: '0', step: () => '0.01',
    weight: basisPoints,
    toSplit: value => ({ amountMinor: 0, percentageBasisPoints: basisPoints(value) }),
    fromSplit: split => String((split.percentageBasisPoints || 0) / 100),
    isValid: values => sum(values.map(basisPoints)) === 10000,
  },
  shares: {
    labelKey: 'splitShares', invalidKey: 'splitInvalidShares', hasInput: true, min: '1', placeholder: '1', step: () => '1',
    weight: shareCount,
    toSplit: value => ({ amountMinor: 0, shares: shareCount(value) }),
    fromSplit: split => String(split.shares || 1),
    isValid: values => values.map(shareCount).every(count => Number.isInteger(count) && count >= 1 && count <= MAX_SPLIT_SHARES),
  },
}

export function buildSplits(mode: SplitMode, userIds: string[], values: SplitFormValues, currency: Currency | string): BaseSplit[] {
  return userIds.map(userId => ({ userId, ...splitStrategies[mode].toSplit(values[userId], currency) }))
}

// Mirrors the server: round each share down, hand the remainder to the payer
// (else the first participant by ID), and require everyone sharing to owe
// something.
function hasEmptyShare(weights: number[], totalMinor: number, payerIndex: number) {
  if (totalMinor <= 0) return false
  const weightSum = sum(weights)
  const amounts = weights.map(weight => Math.floor(totalMinor * weight / weightSum))
  amounts[Math.max(payerIndex, 0)]! += totalMinor - sum(amounts)
  return amounts.some(amount => amount <= 0)
}

/** The message key explaining why a split cannot be saved, or null when it can. */
export function splitError(mode: SplitMode, userIds: string[], values: SplitFormValues, totalMinor: number, currency: Currency | string, payerId: string) {
  const strategy = splitStrategies[mode]
  // Code-unit order, not locale order: the server hands out remainder units in this order.
  const ids = [...userIds].sort((a, b) => (a < b ? -1 : a > b ? 1 : 0))
  const entered = ids.map(id => values[id])
  if (!ids.length || !strategy.isValid(entered, totalMinor, currency)) return strategy.invalidKey
  const sharing = ids
    .map(id => ({ id, weight: strategy.weight(values[id], currency) }))
    .filter(entry => !(strategy.zeroExcludes && entry.weight === 0))
  if (!sharing.length) return totalMinor > 0 ? strategy.invalidKey : null
  return hasEmptyShare(sharing.map(entry => entry.weight), totalMinor, sharing.findIndex(entry => entry.id === payerId)) ? 'splitZeroShare' as const : null
}

export function splitValues(mode: SplitMode, splits: BaseSplit[] | undefined, currency: Currency | string): Record<string, string> {
  return Object.fromEntries((splits || []).map(split => [split.userId, splitStrategies[mode].fromSplit(split, currency)]))
}
