import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'

const ROOT = join(__dirname, '..')

function sourceFiles(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const full = join(dir, name)
    if (statSync(full).isDirectory()) return sourceFiles(full)
    return full.endsWith('.tsx') ? [full] : []
  })
}

const files = [...sourceFiles(join(ROOT, 'app')), ...sourceFiles(join(ROOT, 'components'))]

/** Every opening <TextInput ...> tag, up to the end of its props. */
function textInputs(source: string): string[] {
  const tags: string[] = []
  let at = source.indexOf('<TextInput')
  while (at >= 0) {
    tags.push(source.slice(at, source.indexOf('/>', at)))
    at = source.indexOf('<TextInput', at + 1)
  }
  return tags
}

describe('screen reader names', () => {
  it('every text field has an accessibilityLabel', () => {
    const unlabelled = files.flatMap((file) =>
      textInputs(readFileSync(file, 'utf8'))
        .filter((tag) => !tag.includes('accessibilityLabel'))
        .map((tag) => `${file.slice(ROOT.length + 1)}: ${tag.split('\n')[0]}`),
    )
    expect(unlabelled).toEqual([])
  })

  it('show/hide password buttons say what they do', () => {
    for (const file of files) {
      const source = readFileSync(file, 'utf8')
      if (!source.includes('setShowPassword(!showPassword)')) continue
      expect(source, file).toContain("accessibilityLabel={showPassword ? 'Hide password' : 'Show password'}")
    }
  })
})
