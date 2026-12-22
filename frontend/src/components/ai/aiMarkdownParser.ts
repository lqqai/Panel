export type MarkdownBlock =
  | { kind: 'code'; lang: string; content: string; runnable: boolean }
  | { kind: 'heading'; level: 1 | 2 | 3 | 4; text: string }
  | { kind: 'table'; headers: string[]; rows: string[][] }
  | { kind: 'list'; ordered: boolean; items: string[] }
  | { kind: 'blockquote'; lines: string[] }
  | { kind: 'hr' }
  | { kind: 'paragraph'; text: string }

export type InlineToken =
  | { kind: 'text'; value: string }
  | { kind: 'bold'; children: InlineToken[] }
  | { kind: 'italic'; children: InlineToken[] }
  | { kind: 'code'; value: string }
  | { kind: 'link'; label: string; href: string }

const SHELL_LANGS = new Set(['bash', 'sh', 'shell', 'zsh'])

function splitTableRow(line: string): string[] {
  const trimmed = line.trim().replace(/^\|/, '').replace(/\|$/, '')
  return trimmed.split('|').map((cell) => cell.trim())
}

function isTableSeparator(line: string): boolean {
  const trimmed = line.trim()
  if (!trimmed.includes('-')) return false
  const cells = splitTableRow(trimmed)
  if (cells.length === 0) return false
  return cells.every((c) => /^:?-{2,}:?$/.test(c))
}

function isHorizontalRule(line: string): boolean {
  return /^(?:-{3,}|\*{3,}|_{3,})$/.test(line.trim())
}

function isBlockStart(line: string, nextLine?: string): boolean {
  const trimmed = line.trim()
  if (!trimmed) return true
  if (trimmed.startsWith('```')) return true
  if (/^#{1,4}\s+/.test(trimmed)) return true
  if (trimmed.startsWith('>')) return true
  if (/^[-*+]\s+/.test(trimmed)) return true
  if (/^\d+\.\s+/.test(trimmed)) return true
  if (isHorizontalRule(trimmed)) return true
  if (trimmed.includes('|') && nextLine !== undefined && isTableSeparator(nextLine)) return true
  return false
}

export function parseMarkdownBlocks(raw: string): MarkdownBlock[] {
  const text = raw.replace(/\r\n/g, '\n')
  const lines = text.split('\n')
  const blocks: MarkdownBlock[] = []
  let i = 0

  while (i < lines.length) {
    const line = lines[i]
    const trimmed = line.trim()

    if (!trimmed) {
      i++
      continue
    }

    // Fenced code block
    const fenceMatch = /^```([^\s`]*)\s*$/.exec(trimmed)
    if (fenceMatch) {
      const lang = (fenceMatch[1] || '').toLowerCase()
      const codeLines: string[] = []
      i++
      while (i < lines.length && !/^```\s*$/.test(lines[i].trim())) {
        codeLines.push(lines[i])
        i++
      }
      if (i < lines.length) i++ // skip closing fence
      const content = codeLines.join('\n').replace(/\n+$/, '')
      if (content) {
        blocks.push({
          kind: 'code',
          lang,
          content,
          runnable: SHELL_LANGS.has(lang),
        })
      }
      continue
    }

    // Heading
    const headingMatch = /^(#{1,4})\s+(.*)$/.exec(trimmed)
    if (headingMatch) {
      blocks.push({
        kind: 'heading',
        level: headingMatch[1].length as 1 | 2 | 3 | 4,
        text: headingMatch[2].trim(),
      })
      i++
      continue
    }

    // Horizontal rule
    if (isHorizontalRule(trimmed)) {
      blocks.push({ kind: 'hr' })
      i++
      continue
    }

    // Table
    if (trimmed.includes('|') && i + 1 < lines.length && isTableSeparator(lines[i + 1])) {
      const headers = splitTableRow(trimmed)
      i += 2
      const rows: string[][] = []
      while (i < lines.length) {
        const rowTrim = lines[i].trim()
        if (!rowTrim || !rowTrim.includes('|')) break
        const cells = splitTableRow(rowTrim)
        while (cells.length < headers.length) cells.push('')
        rows.push(cells.slice(0, headers.length))
        i++
      }
      blocks.push({ kind: 'table', headers, rows })
      continue
    }

    // Blockquote
    if (trimmed.startsWith('>')) {
      const quoteLines: string[] = []
      while (i < lines.length && lines[i].trim().startsWith('>')) {
        quoteLines.push(lines[i].trim().replace(/^>\s?/, ''))
        i++
      }
      blocks.push({ kind: 'blockquote', lines: quoteLines })
      continue
    }

    // Unordered list
    if (/^[-*+]\s+/.test(trimmed)) {
      const items: string[] = []
      while (i < lines.length && /^[-*+]\s+/.test(lines[i].trim())) {
        items.push(lines[i].trim().replace(/^[-*+]\s+/, ''))
        i++
      }
      blocks.push({ kind: 'list', ordered: false, items })
      continue
    }

    // Ordered list
    if (/^\d+\.\s+/.test(trimmed)) {
      const items: string[] = []
      while (i < lines.length && /^\d+\.\s+/.test(lines[i].trim())) {
        items.push(lines[i].trim().replace(/^\d+\.\s+/, ''))
        i++
      }
      blocks.push({ kind: 'list', ordered: true, items })
      continue
    }

    // Paragraph (join consecutive non-block lines)
    const paraLines: string[] = [line]
    i++
    while (i < lines.length && !isBlockStart(lines[i], lines[i + 1])) {
      paraLines.push(lines[i])
      i++
    }
    blocks.push({ kind: 'paragraph', text: paraLines.join('\n') })
  }

  return blocks
}

export function isSafeHttpURL(href: string): boolean {
  const s = href.trim()
  return /^https?:\/\/[^\s<>"]+$/i.test(s)
}

export function parseInlineTokens(text: string, depth = 0): InlineToken[] {
  const tokens: InlineToken[] = []
  const re = /(`[^`\n]+`|\*\*[^*\n]+\*\*|\*[^*\n]+\*|\[[^\]\n]+\]\(((?:[^()\s]|\([^()\s]*\))+)\))/g
  let lastIdx = 0
  let m: RegExpExecArray | null

  const pushText = (value: string) => {
    if (!value) return
    const prev = tokens[tokens.length - 1]
    if (prev && prev.kind === 'text') {
      prev.value += value
    } else {
      tokens.push({ kind: 'text', value })
    }
  }

  while ((m = re.exec(text)) !== null) {
    if (m.index > lastIdx) {
      pushText(text.slice(lastIdx, m.index))
    }
    const raw = m[0]
    if (raw.startsWith('`') && raw.endsWith('`')) {
      tokens.push({ kind: 'code', value: raw.slice(1, -1) })
    } else if (raw.startsWith('**') && raw.endsWith('**')) {
      const inner = raw.slice(2, -2)
      tokens.push({
        kind: 'bold',
        children: depth < 3 ? parseInlineTokens(inner, depth + 1) : [{ kind: 'text', value: inner }],
      })
    } else if (raw.startsWith('*') && raw.endsWith('*')) {
      const inner = raw.slice(1, -1)
      tokens.push({
        kind: 'italic',
        children: depth < 3 ? parseInlineTokens(inner, depth + 1) : [{ kind: 'text', value: inner }],
      })
    } else if (raw.startsWith('[')) {
      const labelEnd = raw.indexOf('](')
      const label = raw.slice(1, labelEnd)
      const href = (m[2] || '').trim()
      if (isSafeHttpURL(href)) {
        tokens.push({ kind: 'link', label, href })
      } else {
        pushText(raw)
      }
    } else {
      pushText(raw)
    }
    lastIdx = re.lastIndex
  }

  if (lastIdx < text.length) {
    pushText(text.slice(lastIdx))
  }
  return tokens.length > 0 ? tokens : [{ kind: 'text', value: text }]
}
