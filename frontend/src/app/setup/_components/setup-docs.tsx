import Link from 'next/link'
import { BookOpen, ExternalLink } from 'lucide-react'

export const SETUP_DOCS = {
  offline: '/docs/setup/backend-connection',
  connect: '/docs/setup/admin-account',
  account: '/docs/setup/admin-account',
  panel: '/docs/setup/urls',
  complete: '/docs/first-network',
} as const

export type SetupDocsStep = keyof typeof SETUP_DOCS

/** Link to the docs page that covers the current step. */
export function SetupDocsLink({ step }: { step: SetupDocsStep }) {
  return (
    <Link
      href={SETUP_DOCS[step]}
      target="_blank"
      rel="noopener noreferrer"
      className="ae-hit-target inline-flex items-center gap-1.5 text-[0.8125rem] text-[var(--ae-text-secondary)] transition-colors duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
    >
      <BookOpen size={14} strokeWidth={1.5} aria-hidden="true" />
      <span>{step === 'complete' ? 'Guide: your first network' : 'Help with this step'}</span>
      <ExternalLink size={12} strokeWidth={1.5} className="opacity-75" aria-hidden="true" />
    </Link>
  )
}
