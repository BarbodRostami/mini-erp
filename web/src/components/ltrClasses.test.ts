import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative, resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

const COMPONENTS_DIR = resolve(process.cwd(), 'src/components')

const PHYSICAL_CLASS_PATTERN =
  /(?<![\w-])(?:-?(?:ml|mr|pl|pr|left|right)-[\w[\]#%./-]+|text-(?:left|right)\b|border-[lr](?:-[\w[\]#%./-]+)?\b|rounded-[lr](?:-[\w[\]#%./-]+)?\b)/

function collectSourceFiles(dir: string): string[] {
  const files: string[] = []
  for (const entry of readdirSync(dir)) {
    const fullPath = join(dir, entry)
    if (statSync(fullPath).isDirectory()) {
      files.push(...collectSourceFiles(fullPath))
    } else if (/\.tsx?$/.test(entry) && !/\.test\.tsx?$/.test(entry)) {
      files.push(fullPath)
    }
  }
  return files
}

describe('RTL component classes', () => {
  it('does not use physical LTR margin, padding, alignment or border classes', () => {
    const files = collectSourceFiles(COMPONENTS_DIR)
    expect(files.length).toBeGreaterThan(0)

    const offenders: string[] = []
    for (const file of files) {
      const source = readFileSync(file, 'utf8')
      const match = PHYSICAL_CLASS_PATTERN.exec(source)
      if (match) {
        offenders.push(`${relative(COMPONENTS_DIR, file)}: ${match[0]}`)
      }
    }
    expect(offenders).toEqual([])
  })
})
