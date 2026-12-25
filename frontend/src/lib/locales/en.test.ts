import { describe, expect, it } from 'vitest'
import ts from 'typescript'
import enSource from './en.ts?raw'
import enExtraSource from './en.extra.ts?raw'
import { EN_DICT, ERROR_CODE_EN } from './en'
import { EN_PATTERNS } from './en.extra'

const HAN = /[\u3400-\u9fff]/

const SOURCES: Record<string, string> = { 'en.ts': enSource, 'en.extra.ts': enExtraSource }

/** Collect `key: value` pairs of the object literal assigned to `varName`, preserving duplicates. */
function readObjectEntries(file: string, varName: string): Array<{ key: string; value: string }> {
  const text = SOURCES[file]
  const sf = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS)
  const entries: Array<{ key: string; value: string }> = []
  const visit = (node: ts.Node) => {
    if (ts.isVariableDeclaration(node) && node.name.getText(sf) === varName && node.initializer) {
      let init = node.initializer
      if (ts.isAsExpression(init)) init = init.expression
      if (ts.isObjectLiteralExpression(init)) {
        for (const p of init.properties) {
          if (ts.isPropertyAssignment(p) && (ts.isStringLiteral(p.name) || ts.isNoSubstitutionTemplateLiteral(p.name))) {
            const v = p.initializer
            if (ts.isStringLiteral(v) || ts.isNoSubstitutionTemplateLiteral(v)) {
              entries.push({ key: p.name.text, value: v.text })
            }
          }
        }
      }
    }
    ts.forEachChild(node, visit)
  }
  visit(sf)
  return entries
}

function placeholders(s: string): string[] {
  return (s.match(/\{(\w+)\}/g) || []).sort()
}

function duplicates(keys: string[]): string[] {
  const seen = new Set<string>()
  const dup = new Set<string>()
  for (const k of keys) {
    if (seen.has(k)) dup.add(k)
    seen.add(k)
  }
  return [...dup]
}

const core = readObjectEntries('en.ts', 'EN_DICT')
const extra = readObjectEntries('en.extra.ts', 'EN_EXTRA')
const patterns = readObjectEntries('en.extra.ts', 'EN_PATTERNS')

describe('EN_DICT', () => {
  it('has entries and the source parser sees them all', () => {
    expect(core.length).toBeGreaterThan(50)
    expect(extra.length).toBeGreaterThan(50)
    // Merged dictionary = core + extra (spread), so sizes must add up.
    expect(Object.keys(EN_DICT).length).toBe(core.length + extra.length)
  })

  it('has no duplicate keys (within and across en.ts / en.extra.ts)', () => {
    expect(duplicates(core.map((e) => e.key))).toEqual([])
    expect(duplicates(extra.map((e) => e.key))).toEqual([])
    expect(duplicates([...core, ...extra].map((e) => e.key))).toEqual([])
  })

  it('has no empty keys or values', () => {
    for (const [k, v] of Object.entries(EN_DICT)) {
      expect(k.trim(), `empty key`).not.toBe('')
      expect(String(v).trim(), `empty value for "${k}"`).not.toBe('')
    }
  })

  it('keeps {placeholders} identical between the Chinese key and the English value', () => {
    const bad = Object.entries(EN_DICT)
      .filter(([k, v]) => placeholders(k).join(',') !== placeholders(v).join(','))
      .map(([k]) => k)
    expect(bad).toEqual([])
  })

  it('has no Chinese characters in English values', () => {
    const bad = Object.entries(EN_DICT)
      .filter(([, v]) => HAN.test(v))
      .map(([k]) => k)
    expect(bad).toEqual([])
  })
})

describe('EN_PATTERNS', () => {
  it('has no duplicate keys, empty values or Chinese in values', () => {
    expect(duplicates(patterns.map((e) => e.key))).toEqual([])
    for (const [k, v] of Object.entries(EN_PATTERNS)) {
      expect(v.trim(), `empty value for "${k}"`).not.toBe('')
      expect(HAN.test(v), `Chinese in value for "${k}"`).toBe(false)
    }
    expect(patterns.length).toBe(Object.keys(EN_PATTERNS).length)
  })

  it('keeps {placeholders} identical and has literal text to anchor the match', () => {
    const bad: string[] = []
    for (const [k, v] of Object.entries(EN_PATTERNS)) {
      if (placeholders(k).join(',') !== placeholders(v).join(',')) bad.push(k)
      const literal = k.replace(/\{\w+\}/g, '').trim()
      if (literal.length < 2) bad.push(`${k} (no literal text)`)
    }
    expect(bad).toEqual([])
  })

  it('does not shadow exact dictionary entries', () => {
    const clash = Object.keys(EN_PATTERNS).filter((k) => k in EN_DICT)
    expect(clash).toEqual([])
  })
})

describe('ERROR_CODE_EN', () => {
  it('has English, non-empty text for every code and covers the codes used by the backend', () => {
    for (const [code, msg] of Object.entries(ERROR_CODE_EN)) {
      expect(msg.trim(), `code ${code}`).not.toBe('')
      expect(HAN.test(msg), `code ${code}`).toBe(false)
    }
    for (const code of [40001, 40101, 40102, 40301, 40302, 40303, 40304, 40305, 40309, 40404, 40901, 40902, 41301, 42901, 50001, 50201, 50401]) {
      expect(ERROR_CODE_EN[code], `missing code ${code}`).toBeTruthy()
    }
  })
})
