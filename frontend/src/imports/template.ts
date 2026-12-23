import { importFields, type ImportField } from './types'

/** The template's headers are the field names, so its columns match by themselves. */
export function importTemplate(today = new Date().toISOString().slice(0, 10)) {
  const rows = [
    importFields.join(','),
    `${today},Dinner,900,TWD,Alex,Alex; Sam,equal,,Food & dining,`,
    `${today},Taxi,100,USD,Sam,Alex:40; Sam:60,percentage,31.5,Transport,Airport`,
  ]
  // The byte order mark keeps non-ASCII names readable when Excel opens the file.
  return `\uFEFF${rows.join('\r\n')}\r\n`
}

export function downloadImportTemplate() {
  const url = URL.createObjectURL(new Blob([importTemplate()], { type: 'text/csv;charset=utf-8' }))
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = 'subflow-import-template.csv'
  document.body.appendChild(anchor)
  anchor.click()
  anchor.remove()
  URL.revokeObjectURL(url)
}

/** Pre-selects columns whose header is the field's name or its translated label. */
export function guessMapping(headers: readonly string[], labels: Record<ImportField, string>): Partial<Record<ImportField, string>> {
  const mapping: Partial<Record<ImportField, string>> = {}
  for (const field of importFields) {
    const header = headers.find(value => [field.toLowerCase(), labels[field].toLowerCase()].includes(value.trim().toLowerCase()))
    if (header) mapping[field] = header
  }
  return mapping
}
