import { describe, expect, it } from 'vitest'
import { readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'

const root = join(process.cwd(), 'src')
const vueFiles = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap(entry => entry.isDirectory() ? vueFiles(join(dir, entry.name)) : entry.name.endsWith('.vue') ? [join(dir, entry.name)] : [])

describe('form label association', () => {
  it('gives every label that wraps a control an explicit for/id pair', () => {
    const offenders: string[] = []
    for (const file of vueFiles(root)) {
      const source = readFileSync(file, 'utf8')
      const template = source.slice(source.indexOf('<template'))
      for (const match of template.matchAll(/<label\b([^>]*)>([\s\S]*?)<\/label>/g)) {
        if (!/<(input|select|textarea)\b/.test(match[2]!)) continue
        if (!/\s:?for=/.test(match[1]!)) offenders.push(`${relative(root, file)}: ${match[0].slice(0, 80)}`)
      }
    }
    expect(offenders).toEqual([])
  })
})
