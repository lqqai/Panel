import React, { createContext, useCallback, useContext, useEffect, useState } from 'react'
import { EN_DICT, ERROR_CODE_EN } from './locales/en'
import { EN_PATTERNS } from './locales/en.extra'
import { JA_DICT, JA_ERROR_CODE, JA_PATTERNS } from './locales/ja'
import { KEYED_MESSAGES, SupportedLocale } from './locales/messages'
import { toTraditionalZh } from './locales/zhTW'

export type Lang = SupportedLocale

/** Collapse extended locales to the legacy 'zh' | 'en' pair for binary dictionaries. */
export function biLang(lang: Lang): 'zh' | 'en' {
  return lang === 'en' || lang === 'ja' ? 'en' : 'zh'
}

export const LANG_KEY = 'panel-lang'

const HAN_RE = /[\u3400-\u9fff]/

const hasOwn = (o: object, k: string) => Object.prototype.hasOwnProperty.call(o, k)

/**
 * Resolve the UI language.
 * 1. An explicit choice stored in localStorage ('panel-lang') always wins.
 * 2. Otherwise follow the browser locale: zh-TW/zh-HK -> zh-TW, ja -> ja, zh -> zh, others -> en.
 * 3. Fall back to zh when no navigator is available (SSR / tests).
 */
export function detectLang(): Lang {
  try {
    const stored = localStorage.getItem(LANG_KEY)
    if (stored === 'en' || stored === 'zh' || stored === 'zh-TW' || stored === 'ja') return stored
  } catch {
    // ignore storage errors
  }
  try {
    if (typeof navigator === 'undefined') return 'zh'
    const first = String((navigator.languages && navigator.languages[0]) || navigator.language || '').toLowerCase()
    if (!first) return 'zh'
    if (first.startsWith('zh-tw') || first.startsWith('zh-hk') || first.startsWith('zh-mo') || first.startsWith('zh-hant')) return 'zh-TW'
    if (first.startsWith('zh')) return 'zh'
    if (first.startsWith('ja')) return 'ja'
    return 'en'
  } catch {
    return 'zh'
  }
}

function interpolate(tpl: string, vars?: Record<string, string | number>): string {
  if (!vars) return tpl
  return tpl.replace(/\{(\w+)\}/g, (_, k) => (k in vars ? String(vars[k]) : `{${k}}`))
}

// ---------------------------------------------------------------------------
// Dynamic message translation (backend messages, task titles, alert events)
// ---------------------------------------------------------------------------

/** Placeholders with these names only capture numbers, keeping short patterns like '{m} 分钟' precise. */
const NUMERIC_VARS = new Set(['n', 'm', 'h', 'v', 'ms', 'days', 'limit', 'left', 'max', 'port', 'status'])

interface CompiledPattern {
  re: RegExp
  names: string[]
  out: string
  literalLen: number
}

function compilePatternTable(table: Record<string, string>): CompiledPattern[] {
  const list: CompiledPattern[] = []
  for (const [zh, target] of Object.entries(table)) {
    const names: string[] = []
    let literalLen = 0
    const src = zh
      .split(/(\{\w+\})/)
      .map((part) => {
        const m = /^\{(\w+)\}$/.exec(part)
        if (m) {
          names.push(m[1])
          return NUMERIC_VARS.has(m[1]) ? '(-?\\d+(?:\\.\\d+)?)' : '([\\s\\S]+?)'
        }
        literalLen += part.length
        return part.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
      })
      .join('')
    list.push({ re: new RegExp(`^${src}$`), names, out: target, literalLen })
  }
  list.sort((a, b) => b.literalLen - a.literalLen)
  return list
}

let compiledEnPatterns: CompiledPattern[] | null = null
let compiledJaPatterns: CompiledPattern[] | null = null

function getEnPatterns(): CompiledPattern[] {
  if (!compiledEnPatterns) compiledEnPatterns = compilePatternTable(EN_PATTERNS)
  return compiledEnPatterns
}

function getJaPatterns(): CompiledPattern[] {
  if (!compiledJaPatterns) compiledJaPatterns = compilePatternTable(JA_PATTERNS)
  return compiledJaPatterns
}

function matchPatterns(patterns: CompiledPattern[], msg: string, lang: 'en' | 'ja', depth: number): string | undefined {
  for (const p of patterns) {
    const m = p.re.exec(msg)
    if (!m) continue
    const vars: Record<string, string> = {}
    p.names.forEach((name, i) => {
      const raw = m[i + 1]
      vars[name] = name.endsWith('Msg') && depth < 3 ? translateDynamic(lang, raw, depth + 1) : raw
    })
    return p.out.replace(/\{(\w+)\}/g, (_, k) => (k in vars ? vars[k] : `{${k}}`))
  }
  return undefined
}

/**
 * Translate a Chinese message coming from the backend or built dynamically.
 */
export function translateDynamic(lang: Lang, msg: string, depth = 0): string {
  if (lang === 'zh' || !msg) return msg
  if (lang === 'zh-TW') return toTraditionalZh(msg)
  const trimmed = msg.trim()
  if (lang === 'ja') {
    if (hasOwn(JA_DICT, msg)) return JA_DICT[msg]
    if (trimmed !== msg && hasOwn(JA_DICT, trimmed)) return JA_DICT[trimmed]
    const jaHit = matchPatterns(getJaPatterns(), trimmed, 'ja', depth)
    if (jaHit) return jaHit
    if (!HAN_RE.test(trimmed)) return msg
    return translateDynamic('en', msg, depth)
  }
  if (hasOwn(EN_DICT, msg)) return EN_DICT[msg]
  if (trimmed !== msg && hasOwn(EN_DICT, trimmed)) return EN_DICT[trimmed]
  if (!HAN_RE.test(trimmed)) return msg
  return matchPatterns(getEnPatterns(), trimmed, 'en', depth) ?? msg
}

/**
 * Pick the message to show for an API error.
 */
export function translateErrorCode(lang: Lang, code?: number, fallback?: string): string {
  if (lang === 'zh-TW') {
    return toTraditionalZh(fallback || '请求失败')
  }
  if (lang === 'ja') {
    const fb = (fallback || '').trim()
    if (fb) {
      const tr = translateDynamic('ja', fb)
      if (tr !== fb) return tr
      if (!HAN_RE.test(tr)) return tr
    }
    if (code && JA_ERROR_CODE[code]) return JA_ERROR_CODE[code]
    return translateErrorCode('en', code, fallback)
  }
  if (lang === 'en') {
    const fb = (fallback || '').trim()
    if (fb) {
      const translated = translateDynamic('en', fb)
      if (!HAN_RE.test(translated)) return translated
    }
    if (code && ERROR_CODE_EN[code]) return ERROR_CODE_EN[code]
    return fb || 'Request failed'
  }
  return fallback || '请求失败'
}

interface I18nCtx {
  lang: Lang
  setLang: (l: Lang) => void
  toggleLang: () => void
  t: (zh: string, enOrVars?: string | Record<string, string | number>, vars?: Record<string, string | number>) => string
  tk: (key: string, vars?: Record<string, string | number>) => string
}

const I18nContext = createContext<I18nCtx>({
  lang: 'zh',
  setLang: () => {},
  toggleLang: () => {},
  t: (zh, enOrVars, vars) => interpolate(zh, typeof enOrVars === 'string' ? vars : enOrVars),
  tk: (key, vars) => interpolate(KEYED_MESSAGES.zh[key] ?? key, vars),
})

export function I18nProvider({ children }: { children: React.ReactNode }) {
  const [lang, setLangState] = useState<Lang>(() => detectLang())

  useEffect(() => {
    document.documentElement.lang = lang === 'en' ? 'en' : lang === 'ja' ? 'ja' : lang === 'zh-TW' ? 'zh-TW' : 'zh-CN'
  }, [lang])

  const setLang = useCallback((l: Lang) => {
    setLangState(l)
    try {
      localStorage.setItem(LANG_KEY, l)
    } catch {
      // ignore storage errors
    }
  }, [])

  const toggleLang = useCallback(() => {
    const order: Lang[] = ['zh', 'zh-TW', 'en', 'ja']
    const next = order[(order.indexOf(lang) + 1) % order.length]
    setLang(next)
  }, [lang, setLang])

  const t = useCallback(
    (zh: string, enOrVars?: string | Record<string, string | number>, vars?: Record<string, string | number>) => {
      const actualVars = typeof enOrVars === 'string' ? vars : enOrVars
      if (lang === 'zh') {
        return interpolate(zh, actualVars)
      }
      if (lang === 'zh-TW') {
        return interpolate(toTraditionalZh(zh), actualVars)
      }
      if (lang === 'ja') {
        if (hasOwn(JA_DICT, zh)) {
          return interpolate(JA_DICT[zh], actualVars)
        }
        if (hasOwn(JA_PATTERNS, zh)) {
          return interpolate(JA_PATTERNS[zh], actualVars)
        }
        const fallbackEn = typeof enOrVars === 'string' ? enOrVars : (EN_DICT[zh] ?? zh)
        return interpolate(fallbackEn, actualVars)
      }
      if (typeof enOrVars === 'string') {
        return interpolate(enOrVars, vars)
      }
      const base = EN_DICT[zh] ?? zh
      return interpolate(base, enOrVars)
    },
    [lang],
  )

  const tk = useCallback(
    (key: string, vars?: Record<string, string | number>) => {
      const msg = KEYED_MESSAGES[lang]?.[key] ?? KEYED_MESSAGES.en[key] ?? KEYED_MESSAGES.zh[key] ?? key
      return interpolate(msg, vars)
    },
    [lang],
  )

  return <I18nContext.Provider value={{ lang, setLang, toggleLang, t, tk }}>{children}</I18nContext.Provider>
}

export function useI18n() {
  return useContext(I18nContext)
}
