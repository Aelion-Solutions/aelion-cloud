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

/** Syntax-highlighted code block for docs (Shiki tokens → React). */
export async function DocsCode({
  code,
  lang = 'bash',
  filename,
  className,
}: DocsCodeProps) {
  const source = code.replace(/^\n/, '').replace(/\n$/, '')
  const shikiLang = resolveShikiLang(lang)

  const { tokens, fg, bg } = await codeToTokens(source, {
    lang: shikiLang,
    theme: 'github-dark-default',
  })

  return (
    <div className={cn('docs-code', className)}>
      {filename ? <div className="docs-code__filename">{filename}</div> : null}
      <div className="docs-code__body">
        <pre style={{ color: fg, backgroundColor: bg || 'transparent' }}>
          <code>
            {tokens.map((line, lineIndex) => (
              <span key={lineIndex} className="docs-code__line">
                {line.map((token, tokenIndex) => (
                  <span
                    key={tokenIndex}
                    style={token.color ? { color: token.color } : undefined}
                  >
                    {token.content}
                  </span>
                ))}
                {lineIndex < tokens.length - 1 ? '\n' : null}
              </span>
            ))}
          </code>
        </pre>
      </div>
    </div>
  )
}
