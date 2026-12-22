import React, { useMemo, useRef, useState } from 'react'
import { AlertCircle, CheckCircle2 } from 'lucide-react'
import { parse as parseYAML } from 'yaml'
import { useI18n } from '../lib/i18n'

export type CodeLang = 'yaml' | 'nginx' | 'json' | 'env' | 'shell' | 'plain'

export function detectCodeLang(filename?: string): CodeLang {
  const f = (filename || '').toLowerCase()
  if (f.endsWith('.yml') || f.endsWith('.yaml')) return 'yaml'
  if (f.endsWith('.json')) return 'json'
  if (f.endsWith('.conf') || f.includes('nginx')) return 'nginx'
  if (f.endsWith('.env') || f.startsWith('.env')) return 'env'
  if (f.endsWith('.sh') || f.endsWith('.bash') || f.endsWith('.zsh')) return 'shell'
  return 'plain'
}

export function validateCodeSyntax(value: string, lang: CodeLang): string | null {
  const text = (value || '').trim()
  if (!text) return null
  if (lang === 'yaml') {
    try {
      parseYAML(value)
      return null
    } catch (e) {
      return e instanceof Error ? e.message.split('\n')[0] : 'Invalid YAML'
    }
  }
  if (lang === 'json') {
    try {
      JSON.parse(value)
      return null
    } catch (e) {
      return e instanceof Error ? e.message : 'Invalid JSON'
    }
  }
  if (lang === 'nginx') {
    let depth = 0
    for (let i = 0; i < value.length; i++) {
      if (value[i] === '{') depth++
      else if (value[i] === '}') depth--
      if (depth < 0) return 'Unmatched closing brace "}"'
    }
    if (depth !== 0) return 'Unclosed brace "{"'
  }
  return null
}

function renderHighlightedLine(line: string, lang: CodeLang): React.ReactNode {
  if (!line) return ' '
  const trimmed = line.trimStart()
  if (lang !== 'plain' && lang !== 'json' && trimmed.startsWith('#')) {
    return <span className="code-tok-comment">{line}</span>
  }
  if (lang === 'yaml' || lang === 'env') {
    const m = line.match(/^(\s*-?\s*)([A-Za-z_][A-Za-z0-9_.-]*)(\s*[:=])(.*)$/)
    if (m) {
      const [, indent, key, sep, rest] = m
      return (
        <>
          {indent}
          <span className="code-tok-key">{key}</span>
          {sep}
          {renderScalar(rest)}
        </>
      )
    }
  }
  if (lang === 'nginx') {
    const m = line.match(/^(\s*)([a-z_][a-z0-9_]*)(\s+)(.*)$/i)
    if (m) {
      const [, indent, dir, sp, rest] = m
      const isBlock = /^(server|location|http|events|upstream|if|map|types|stream)$/.test(dir)
      return (
        <>
          {indent}
          <span className={isBlock ? 'code-tok-kw' : 'code-tok-key'}>{dir}</span>
          {sp}
          {renderScalar(rest)}
        </>
      )
    }
  }
  if (lang === 'json') {
    const m = line.match(/^(\s*)("(?:\\.|[^"\\])*")(\s*:\s*)(.*)$/)
    if (m) {
      return (
        <>
          {m[1]}
          <span className="code-tok-key">{m[2]}</span>
          {m[3]}
          {renderScalar(m[4])}
        </>
      )
    }
  }
  return line
}

function renderScalar(raw: string): React.ReactNode {
  const s = raw.trim()
  if (!s) return raw
  if (/^["'].*["'][,;]?$/.test(s)) {
    return <span className="code-tok-str">{raw}</span>
  }
  if (/^(true|false|null|on|off)[,;]?$/i.test(s)) {
    return <span className="code-tok-kw">{raw}</span>
  }
  if (/^-?\d+(\.\d+)?[a-zA-Z%]*[,;]?$/.test(s)) {
    return <span className="code-tok-num">{raw}</span>
  }
  return raw
}

export function CodeEditor({
  value,
  onChange,
  language = 'plain',
  placeholder,
  readOnly = false,
  className = '',
  minHeightClass = 'min-h-[220px]',
  maxHeightClass = 'max-h-[58vh]',
  validate = true,
  ariaLabel,
}: {
  value: string
  onChange: (next: string) => void
  language?: CodeLang
  placeholder?: string
  readOnly?: boolean
  className?: string
  minHeightClass?: string
  maxHeightClass?: string
  validate?: boolean
  ariaLabel?: string
}) {
  const { t } = useI18n()
  const taRef = useRef<HTMLTextAreaElement>(null)
  const preRef = useRef<HTMLPreElement>(null)
  const gutterRef = useRef<HTMLDivElement>(null)
  const [scrollPos, setScrollPos] = useState({ top: 0, left: 0 })

  const lines = useMemo(() => (value || '').split('\n'), [value])
  const syntaxError = useMemo(
    () => (validate && language !== 'plain' && language !== 'shell' ? validateCodeSyntax(value, language) : null),
    [validate, language, value],
  )

  const syncScroll = () => {
    const ta = taRef.current
    if (!ta) return
    if (preRef.current) {
      preRef.current.scrollTop = ta.scrollTop
      preRef.current.scrollLeft = ta.scrollLeft
    }
    if (gutterRef.current) {
      gutterRef.current.scrollTop = ta.scrollTop
    }
    setScrollPos({ top: ta.scrollTop, left: ta.scrollLeft })
  }

  const handleKeyDown = (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
    if (readOnly) return
    if (e.key === 'Tab') {
      e.preventDefault()
      const ta = e.currentTarget
      const start = ta.selectionStart
      const end = ta.selectionEnd
      const next = `${value.slice(0, start)}  ${value.slice(end)}`
      onChange(next)
      window.requestAnimationFrame(() => {
        if (taRef.current) {
          taRef.current.selectionStart = taRef.current.selectionEnd = start + 2
        }
      })
    }
  }

  const showValidateBar = validate && (language === 'yaml' || language === 'json' || language === 'nginx') && value.trim().length > 0

  return (
    <div className={`code-editor-shell flex flex-col w-full ${className}`}>
      <div className={`relative flex flex-1 ${minHeightClass} ${maxHeightClass} overflow-hidden`}>
        <div
          ref={gutterRef}
          aria-hidden="true"
          className="code-editor-gutter w-10 shrink-0 overflow-hidden py-2.5 pr-2 text-right font-mono text-[11.5px] leading-[1.6]"
        >
          {lines.map((_, idx) => (
            <div key={idx}>{idx + 1}</div>
          ))}
        </div>

        <div className="relative flex-1 min-w-0 overflow-hidden">
          <pre
            ref={preRef}
            aria-hidden="true"
            className="pointer-events-none m-0 py-2.5 px-3 font-mono text-[12px] leading-[1.6] whitespace-pre overflow-hidden text-[var(--text)]"
            style={{
              transform: `translate(${-scrollPos.left}px, ${-scrollPos.top}px)`,
            }}
          >
            {lines.map((ln, idx) => (
              <div key={idx}>{renderHighlightedLine(ln, language)}</div>
            ))}
          </pre>

          <textarea
            ref={taRef}
            aria-label={ariaLabel || `Code editor (${language})`}
            value={value}
            readOnly={readOnly}
            spellCheck={false}
            autoCapitalize="off"
            autoComplete="off"
            autoCorrect="off"
            placeholder={placeholder}
            onScroll={syncScroll}
            onKeyDown={handleKeyDown}
            onChange={(e) => onChange(e.target.value)}
            className="absolute inset-0 w-full h-full m-0 py-2.5 px-3 font-mono text-[12px] leading-[1.6] whitespace-pre overflow-auto resize-none bg-transparent text-transparent caret-[var(--text)] placeholder:text-[var(--text-subtle)] focus:outline-none selection:bg-sky-500/25"
          />
        </div>
      </div>

      {showValidateBar && (
        <div className="shrink-0 px-3 py-1.5 border-t border-[var(--border)] bg-[var(--surface-2)]/60 flex items-center justify-between gap-2 text-[11px] font-mono">
          {syntaxError ? (
            <span className="inline-flex items-center gap-1.5 text-red-600 dark:text-red-400 truncate">
              <AlertCircle className="w-3.5 h-3.5 shrink-0" />
              <span className="truncate">{syntaxError}</span>
            </span>
          ) : (
            <span className="inline-flex items-center gap-1.5 text-emerald-600 dark:text-emerald-400">
              <CheckCircle2 className="w-3.5 h-3.5 shrink-0" />
              {t(`${language.toUpperCase()} 语法正常`, `${language.toUpperCase()} valid`)}
            </span>
          )}
          <span className="text-[var(--text-subtle)] shrink-0">
            {lines.length} {t('行', 'ln')}
          </span>
        </div>
      )}
    </div>
  )
}
