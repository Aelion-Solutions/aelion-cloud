import type * as React from 'react'
import { codeToTokens, type BundledLanguage } from 'shiki'
import { cn } from '@/lib/utils'

export type DocsCodeLang =
  | 'bash'
  | 'shell'
  | 'nginx'
  | 'env'
  | 'json'
  | 'toml'
  | 'properties'
  | 'text'
  | 'caddyfile'
  | 'yaml'
  | 'javascript'

export type DocsCodeProps = {
  code: string
  lang?: DocsCodeLang
  filename?: string
  className?: string
}

function resolveShikiLang(lang: DocsCodeLang): BundledLanguage | 'text' {
  if (lang === 'env') return 'dotenv'
  if (lang === 'caddyfile') return 'nginx'
  if (lang === 'text') return 'text'
  return lang
}

/**
 * Syntax-highlighted code block for docs (Shiki dual-theme CSS variables -> React).
 * Adapts seamlessly to Chalk Slate Light (`--ae-bg-console`) and Obsidian Dark.
 */
export async function DocsCode({
  code,
  lang = 'bash',
  filename,
  className,
}: DocsCodeProps) {
  const source = code.replace(/^\n/, '').replace(/\n$/, '')
  const shikiLang = resolveShikiLang(lang)

  const { tokens } = await codeToTokens(source, {
    lang: shikiLang,
    themes: {
      light: 'github-light-default',
      dark: 'github-dark-default',
    },
    defaultColor: false,
  })

  return (
    <div
      data-slot="docs-code"
      className={cn(
        'overflow-hidden rounded-[var(--ae-radius-md)] border border-[var(--ae-console-border)] bg-[var(--ae-bg-console)] text-[var(--ae-console-text)]',
        className,
      )}
    >
      {filename ? (
        <div className="border-b border-[var(--ae-console-border)] bg-[var(--ae-bg-console-header)] px-3.5 py-2 font-mono text-[0.75rem] font-medium text-[var(--ae-console-ts)]">
          {filename}
        </div>
      ) : null}
      <div className="overflow-x-auto">
        <pre className="m-0 overflow-x-auto bg-transparent px-4 py-3 font-mono text-[0.8125rem] leading-[1.25rem] text-[var(--ae-console-text)]">
          <code className="bg-transparent font-mono text-inherit">
            {tokens.map((line, lineIndex) => (
              <span key={lineIndex} className="block min-h-[1.25rem]">
                {line.map((token, tokenIndex) => {
                  const style =
                    token.htmlStyle && typeof token.htmlStyle === 'object'
                      ? (token.htmlStyle as React.CSSProperties)
                      : undefined
                  return (
                    <span key={tokenIndex} className="ae-shiki-token" style={style}>
                      {token.content}
                    </span>
                  )
                })}
                {lineIndex < tokens.length - 1 ? '\n' : null}
              </span>
            ))}
          </code>
        </pre>
      </div>
    </div>
  )
}
