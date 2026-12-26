import Link from 'next/link'
import { BookOpen, ExternalLink } from 'lucide-react'
import { cn } from '@/lib/utils'

export const SETUP_DOCS = {
  welcome: { href: '/docs/setup', label: 'Setup overview' },
  connection: { href: '/docs/setup/backend-connection', label: 'Panel not ready' },
  token: { href: '/docs/setup/admin-account', label: 'Setup token' },
  admin: { href: '/docs/setup/admin-account', label: 'Admin account' },
  branding: { href: '/docs/setup/branding', label: 'Branding' },
  urls: { href: '/docs/setup/urls', label: 'Public panel URL' },
  security: { href: '/docs/setup/security', label: 'Security' },
  complete: { href: '/docs/setup', label: 'Setup overview' },
} as const

export type SetupDocsStep = keyof typeof SETUP_DOCS

interface SetupDocsLinkProps {
  step: SetupDocsStep
  /** Compact inline link (step headers). Default true. */
  compact?: boolean
  className?: string
}

/** Per-step documentation link used in step headers and the wizard rail. */
export function SetupDocsLink({ step, compact = true, className }: SetupDocsLinkProps) {
  const doc = SETUP_DOCS[step]

  if (compact) {
    return (
      <Link
        href={doc.href}
        target="_blank"
        rel="noopener noreferrer"
        className={cn(
          'inline-flex items-center gap-1 text-[0.75rem] text-[var(--ae-text-muted)] transition-colors duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]',
          className,
        )}
      >
        <BookOpen size={13} strokeWidth={1.5} aria-hidden="true" />
        <span>Docs</span>
        <ExternalLink size={12} strokeWidth={1.5} aria-hidden="true" />
      </Link>
    )
  }

  return (
    <Link
      href={doc.href}
      target="_blank"
      rel="noopener noreferrer"
      className={cn(
        'inline-flex items-center gap-1.5 text-[0.75rem] text-[var(--ae-text-muted)] transition-colors duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]',
        className,
      )}
    >
      <BookOpen size={14} strokeWidth={1.5} className="shrink-0" aria-hidden="true" />
      <span className="min-w-0 truncate">{doc.label}</span>
      <ExternalLink
        size={12}
        strokeWidth={1.5}
        className="shrink-0 opacity-75"
        aria-hidden="true"
      />
    </Link>
  )
}
