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

export function tokenizeUrl(raw: string): UrlToken[] {
  const value = raw.trim()
  const lower = value.toLowerCase()
  let schemeLen = 0
  if (lower.startsWith('https://')) {
    schemeLen = 5
  } else if (lower.startsWith('http://')) {
    schemeLen = 4
  } else {
    return [{ kind: 'plain', value }]
  }

  const scheme = value.slice(0, schemeLen)
  const slashes = '://'
  let pos = schemeLen + 3

  const hostStart = pos
  while (pos < value.length && !'/:?#'.includes(value[pos])) {
    pos++
  }
  if (pos === hostStart) {
    return [{ kind: 'plain', value }]
  }
  const host = value.slice(hostStart, pos)

  let port = ''
  if (pos < value.length && value[pos] === ':') {
    const portStart = pos + 1
    let portEnd = portStart
    while (portEnd < value.length && value[portEnd] >= '0' && value[portEnd] <= '9') {
      portEnd++
    }
    if (portEnd === portStart) {
      return [{ kind: 'plain', value }]
    }
    port = value.slice(portStart, portEnd)
    pos = portEnd
  }

  const pathStart = pos
  while (pos < value.length && value[pos] !== '?' && value[pos] !== '#') {
    pos++
  }
  const path = value.slice(pathStart, pos)

  let query = ''
  if (pos < value.length && value[pos] === '?') {
    const queryStart = pos
    while (pos < value.length && value[pos] !== '#') {
      pos++
    }
    query = value.slice(queryStart, pos)
  }

  const hash = pos < value.length ? value.slice(pos) : ''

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
      return 'text-[var(--ae-status-live)]'
    case 'sep':
      return 'text-[var(--ae-text-muted)]'
    case 'host':
      return 'font-medium text-[var(--ae-text-primary)]'
    case 'port':
      return 'text-[var(--ae-status-warn)]'
    case 'path':
    case 'query':
      return 'text-[var(--ae-text-muted)]'
    default:
      return 'text-[var(--ae-text-secondary)]'
  }
}

/** Highlighted URL sample for docs (scheme / host / port / path) using Vantage tokens. */
export function DocsUrl({ children, variant = 'block', className }: DocsUrlProps) {
  const tokens = tokenizeUrl(children)

  return (
    <code
      data-slot="docs-url"
      className={cn(
        'font-mono text-[0.8125rem] leading-relaxed break-all',
        variant === 'block'
          ? 'mt-2 block rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-elevated)] px-3 py-2'
          : 'inline rounded-[var(--ae-radius-xs)] bg-[var(--ae-bg-elevated)] px-1.5 py-0.5',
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
