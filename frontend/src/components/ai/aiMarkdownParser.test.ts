import { describe, expect, it } from 'vitest'
import { isSafeHttpURL, parseInlineTokens, parseMarkdownBlocks } from './aiMarkdownParser'

describe('parseMarkdownBlocks', () => {
  it('parses headings, lists, blockquotes, tables, and code blocks', () => {
    const md = [
      '## 诊断报告',
      '',
      '- **CPU**: 100% 空闲',
      '- **内存**: 4.5GB',
      '',
      '> 系统健康',
      '',
      '| 指标 | 数值 |',
      '| --- | --- |',
      '| 负载 | 0.00 |',
      '',
      '```bash',
      'df -h',
      '```',
      '',
      '```yaml',
      'services:',
      '  app:',
      '    image: nginx',
      '```',
    ].join('\n')

    const blocks = parseMarkdownBlocks(md)
    expect(blocks.map((b) => b.kind)).toEqual(['heading', 'list', 'blockquote', 'table', 'code', 'code'])
    const bash = blocks[4]
    const yaml = blocks[5]
    if (bash.kind === 'code') {
      expect(bash.runnable).toBe(true)
      expect(bash.content).toBe('df -h')
    }
    if (yaml.kind === 'code') {
      expect(yaml.runnable).toBe(false)
      expect(yaml.lang).toBe('yaml')
    }
    const tbl = blocks[3]
    if (tbl.kind === 'table') {
      expect(tbl.headers).toEqual(['指标', '数值'])
      expect(tbl.rows).toEqual([['负载', '0.00']])
    }
  })
})

describe('parseInlineTokens', () => {
  it('parses bold, italic, code, and safe http/https links while rejecting javascript:', () => {
    const tokens = parseInlineTokens(
      '**CPU**: `0.1` *ok* [docs](https://example.com) [bad](javascript:alert(1))',
    )
    expect(tokens).toEqual([
      { kind: 'bold', children: [{ kind: 'text', value: 'CPU' }] },
      { kind: 'text', value: ': ' },
      { kind: 'code', value: '0.1' },
      { kind: 'text', value: ' ' },
      { kind: 'italic', children: [{ kind: 'text', value: 'ok' }] },
      { kind: 'text', value: ' ' },
      { kind: 'link', label: 'docs', href: 'https://example.com' },
      { kind: 'text', value: ' [bad](javascript:alert(1))' },
    ])
    expect(isSafeHttpURL('https://lqq.ai')).toBe(true)
    expect(isSafeHttpURL('javascript:void(0)')).toBe(false)
  })

  it('parses nested inline code inside bold without leaving raw backticks', () => {
    const tokens = parseInlineTokens('**`read_bytes: 233480192` (约 222 MB)**')
    expect(tokens).toEqual([
      {
        kind: 'bold',
        children: [
          { kind: 'code', value: 'read_bytes: 233480192' },
          { kind: 'text', value: ' (约 222 MB)' },
        ],
      },
    ])
  })
})
