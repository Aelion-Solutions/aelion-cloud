import { cn } from '@/lib/utils'

export type DocsUrlProps = {
  children: string
  /** Block layout (default) vs inline chip */
  variant?: 'block' | 'inline'
  className?: string
}

type UrlToken =
  | { kind: 'scheme'; value: string }
  | { kind: 'sep'; value: string }
  | { kind: 'host'; value: string }
  | { kind: 'port'; value: string }
  | { kind: 'path'; value: string }
  | { kind: 'query'; value: string }
  | { kind: 'plain'; value: string }

const URL_RE =
  /^(https?)(:\/\/)([^/:?#]+)(?::(\d+))?([^?#]*)(\?[^#]*)?(#.*)?$/i

export function tokenizeUrl(raw: string): UrlToken[] {
  const value = raw.trim()
  const match = URL_RE.exec(value)
  if (!match) {
    return [{ kind: 'plain', value }]
  }

  const [, scheme, slashes, host, port, path, query, hash] = match
  const tokens: UrlToken[] = [
    { kind: 'scheme', value: scheme },
    { kind: 'sep', value: slashes },
    { kind: 'host', value: host },
  ]

  if (port) {
    tokens.push({ kind: 'sep', value: ':' }, { kind: 'port', value: port })
  }
  if (path) {
    tokens.push({ kind: 'path', value: path })
  }
  if (query) {
    tokens.push({ kind: 'query', value: query })
  }
  if (hash) {
    tokens.push({ kind: 'query', value: hash })
  }

  return tokens
}

function tokenClass(kind: UrlToken['kind']): string {
  switch (kind) {
    case 'scheme':
      return 'docs-url__scheme'
    case 'sep':
      return 'docs-url__sep'
    case 'host':
      return 'docs-url__host'
    case 'port':
      return 'docs-url__port'
    case 'path':
      return 'docs-url__path'
    case 'query':
      return 'docs-url__query'
    default:
      return 'docs-url__plain'
  }
}

/** Highlighted URL sample for docs (scheme / host / port / path). */
export function DocsUrl({ children, variant = 'block', className }: DocsUrlProps) {
  const tokens = tokenizeUrl(children)

  return (
    <code
      className={cn(
        'docs-url',
        variant === 'block' ? 'docs-url--block' : 'docs-url--inline',
        className,
      )}
    >
      {tokens.map((token, index) => (
        <span key={`${token.kind}-${index}`} className={tokenClass(token.kind)}>
          {token.value}
        </span>
      ))}
    </code>
  )
}
