import React, { useState } from 'react'
import { Button, Spinner } from '@heroui/react'
import { Check, Copy, Play } from 'lucide-react'
import { copyText } from '../../lib/api'
import { useI18n } from '../../lib/i18n'
import { InlineToken, parseInlineTokens, parseMarkdownBlocks } from './aiMarkdownParser'

function RenderInlineTokens({ tokens }: { tokens: InlineToken[] }) {
  return (
    <>
      {tokens.map((tok, i) => {
        if (tok.kind === 'code') {
          return (
            <code
              key={i}
              className="mono text-[11.5px] px-1 py-0.5 rounded bg-[var(--surface-2)] border border-[var(--border)] break-all"
            >
              {tok.value}
            </code>
          )
        }
        if (tok.kind === 'bold') {
          return (
            <strong key={i} className="font-semibold text-[var(--text)]">
              <RenderInlineTokens tokens={tok.children} />
            </strong>
          )
        }
        if (tok.kind === 'italic') {
          return (
            <em key={i}>
              <RenderInlineTokens tokens={tok.children} />
            </em>
          )
        }
        if (tok.kind === 'link') {
          return (
            <a
              key={i}
              href={tok.href}
              target="_blank"
              rel="noopener noreferrer"
              className="underline decoration-[var(--border-strong)] hover:decoration-[var(--text)]"
            >
              {tok.label}
            </a>
          )
        }
        const lines = tok.value.split('\n')
        return (
          <React.Fragment key={i}>
            {lines.map((ln, li) => (
              <React.Fragment key={li}>
                {li > 0 && <br />}
                {ln}
              </React.Fragment>
            ))}
          </React.Fragment>
        )
      })}
    </>
  )
}

function InlineContent({ text }: { text: string }) {
  return <RenderInlineTokens tokens={parseInlineTokens(text)} />
}

function CodeBlock({
  lang,
  content,
  runnable,
  activeNode,
  isViewer,
  isRunning,
  onRunCommand,
}: {
  lang: string
  content: string
  runnable: boolean
  activeNode: string
  isViewer: boolean
  isRunning: boolean
  onRunCommand: (cmd: string) => void
}) {
  const { t } = useI18n()
  const [copied, setCopied] = useState(false)

  const handleCopy = async () => {
    await copyText(content)
    setCopied(true)
    window.setTimeout(() => setCopied(false), 1400)
  }

  return (
    <div className="rounded-lg border border-[var(--border)] bg-[var(--bg-elevated)] overflow-hidden">
      <div className="px-2.5 py-1 border-b border-[var(--border)] bg-[var(--surface-2)] flex items-center justify-between gap-2">
        <span className="mono text-[10px] uppercase tracking-wider text-[var(--text-subtle)]">
          {lang || 'text'}
        </span>
        <div className="flex items-center gap-1.5">
          <Button size="sm" variant="outline" onPress={() => void handleCopy()}>
            {copied ? <Check className="w-3 h-3 mr-1" /> : <Copy className="w-3 h-3 mr-1" />}
            {copied ? t('已复制', 'Copied') : t('复制', 'Copy')}
          </Button>
          {runnable && !isViewer && (
            <Button size="sm" variant="primary" isDisabled={isRunning} onPress={() => onRunCommand(content)}>
              {isRunning ? <Spinner size="sm" color="current" /> : <Play className="w-3 h-3 mr-1" />}
              {isRunning ? t('执行中...', 'Running...') : t(`在 ${activeNode} 执行`, `Run on ${activeNode}`)}
            </Button>
          )}
        </div>
      </div>
      <pre className="p-2.5 mono text-[12px] overflow-auto max-h-72 whitespace-pre">{content}</pre>
    </div>
  )
}

export function AiMarkdown({
  content,
  activeNode,
  isViewer,
  runningCmd,
  onRunCommand,
}: {
  content: string
  activeNode: string
  isViewer: boolean
  runningCmd?: string
  onRunCommand: (cmd: string) => void
}) {
  const blocks = parseMarkdownBlocks(content)

  return (
    <div className="space-y-2 leading-relaxed">
      {blocks.map((blk, idx) => {
        if (blk.kind === 'code') {
          return (
            <CodeBlock
              key={idx}
              lang={blk.lang}
              content={blk.content}
              runnable={blk.runnable}
              activeNode={activeNode}
              isViewer={isViewer}
              isRunning={Boolean(runningCmd && runningCmd === blk.content)}
              onRunCommand={onRunCommand}
            />
          )
        }
        if (blk.kind === 'heading') {
          const cls =
            blk.level === 1
              ? 'text-[15px] font-bold pt-1'
              : blk.level === 2
                ? 'text-[14px] font-semibold pt-1'
                : 'text-[13px] font-semibold pt-0.5'
          return (
            <div key={idx} className={cls}>
              <InlineContent text={blk.text} />
            </div>
          )
        }
        if (blk.kind === 'hr') {
          return <hr key={idx} className="border-t border-[var(--border)] my-2" />
        }
        if (blk.kind === 'blockquote') {
          return (
            <blockquote
              key={idx}
              className="border-l-2 border-[var(--border-strong)] pl-3 py-0.5 text-[var(--text-muted)] space-y-1"
            >
              {blk.lines.map((ln, li) => (
                <div key={li}>
                  <InlineContent text={ln} />
                </div>
              ))}
            </blockquote>
          )
        }
        if (blk.kind === 'list') {
          const Tag = blk.ordered ? 'ol' : 'ul'
          return (
            <Tag
              key={idx}
              className={`${blk.ordered ? 'list-decimal' : 'list-disc'} pl-5 space-y-1 text-[13px]`}
            >
              {blk.items.map((it, li) => (
                <li key={li}>
                  <InlineContent text={it} />
                </li>
              ))}
            </Tag>
          )
        }
        if (blk.kind === 'table') {
          return (
            <div key={idx} className="overflow-x-auto rounded-lg border border-[var(--border)]">
              <table className="w-full text-[12px] border-collapse">
                <thead className="bg-[var(--surface-2)]">
                  <tr>
                    {blk.headers.map((h, hi) => (
                      <th key={hi} className="text-left font-semibold px-2.5 py-1.5 border-b border-[var(--border)] whitespace-nowrap">
                        <InlineContent text={h} />
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {blk.rows.map((row, ri) => (
                    <tr key={ri} className="border-b last:border-b-0 border-[var(--border)]">
                      {row.map((cell, ci) => (
                        <td key={ci} className="px-2.5 py-1.5 align-top">
                          <InlineContent text={cell} />
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )
        }
        return (
          <p key={idx} className="break-words">
            <InlineContent text={blk.text} />
          </p>
        )
      })}
    </div>
  )
}
