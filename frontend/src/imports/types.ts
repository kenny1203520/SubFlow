import type { SplitMode } from '../api/types'

export const importFields = ['date', 'title', 'amount', 'currency', 'payer', 'participants', 'splitMode', 'exchangeRate', 'category', 'notes'] as const
export type ImportField = typeof importFields[number]
export const requiredImportFields: readonly ImportField[] = ['date', 'title', 'amount']

export interface ImportOptions {
  preset?: 'subflow' | 'generic'
  mapping?: Partial<Record<ImportField, string>>
  members?: Record<string, string>
  categories?: Record<string, string>
  defaultSplitMode?: SplitMode
  includeRows?: number[]
  fileHash?: string
}
export interface ImportRow {
  line: number
  kind?: 'expense' | 'settlement'
  status: 'ready' | 'error' | 'duplicate' | 'possible_duplicate' | 'skipped'
  possibleDuplicate?: boolean
  date: string
  title: string
  amount: string
  currency: string
  payer: string
  receiver?: string
  participants?: string
  errors?: string[]
  warnings?: string[]
}
export interface ImportMember { name: string; userId?: string; action: 'match' | 'create' | 'unresolved'; error?: string }
export interface ImportCategory { name: string; categoryId?: string; action: 'match' | 'default' }
export interface ImportPreview {
  preset: 'subflow' | 'generic'
  fileHash: string
  headers: string[]
  needsMapping: boolean
  rows: ImportRow[]
  members: ImportMember[]
  categories: ImportCategory[]
  counts: { rows: number; expenses: number; settlements: number; errors: number; duplicates: number; skipped: number; newMembers: number; possibleDuplicates: number; includedDuplicates: number }
  canCommit: boolean
}
export interface ImportResult { expenses: number; settlements: number; membersCreated: number; duplicates: number; skipped: number; possibleDuplicates: number }
