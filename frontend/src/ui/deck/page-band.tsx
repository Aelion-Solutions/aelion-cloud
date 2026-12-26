import * as React from 'react'
import Link from 'next/link'
import { ChevronRight } from 'lucide-react'
import { cn } from '@/lib/utils'

export interface PageBandBreadcrumb {
  label: string
  href?: string
}

export interface PageBandProps extends Omit<React.HTMLAttributes<HTMLDivElement>, 'title'> {
  title: React.ReactNode
  description?: React.ReactNode
  breadcrumbs?: readonly PageBandBreadcrumb[]
  meta?: React.ReactNode
  actions?: React.ReactNode
}

/**
 * Clean page header band: optional breadcrumb trail, sentence-case 24px/22px title,
 * concise description (zero trailing periods), and right-aligned action slots.
 */
export function PageBand({
  title,
  description,
  breadcrumbs,
  meta,
  actions,
  className,
  ...props
}: PageBandProps) {
  return (
    <div
      data-slot="page-band"
      className={cn(
        'flex flex-col gap-3 pb-5 sm:flex-row sm:items-end sm:justify-between',
        className,
      )}
      {...props}
    >
      <div className="min-w-0 space-y-1">
        {breadcrumbs && breadcrumbs.length > 0 ? (
          <nav
            aria-label="Breadcrumb"
            className="flex flex-wrap items-center gap-1 text-[0.75rem] text-[var(--ae-text-muted)]"
          >
            {breadcrumbs.map((crumb, idx) => (
              <React.Fragment key={`${crumb.label}-${idx}`}>
                {idx > 0 ? <ChevronRight size={12} strokeWidth={1.5} aria-hidden="true" /> : null}
                {crumb.href ? (
                  <Link
                    href={crumb.href}
                    className="hover:text-[var(--ae-text-primary)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]"
                  >
                    {crumb.label}
                  </Link>
                ) : (
                  <span className="text-[var(--ae-text-secondary)]">{crumb.label}</span>
                )}
              </React.Fragment>
            ))}
          </nav>
        ) : null}

        <div className="flex flex-wrap items-center gap-2.5">
          <h1 className="text-[var(--ae-type-title)] font-medium leading-tight tracking-[-0.015em] text-[var(--ae-text-primary)]">
            {title}
          </h1>
          {meta}
        </div>

        {description ? (
          <p className="text-[0.875rem] leading-5 text-[var(--ae-text-secondary)]">
            {description}
          </p>
        ) : null}
      </div>

      {actions ? (
        <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div>
      ) : null}
    </div>
  )
}
