'use client'

import { useState } from 'react'
import Image from 'next/image'
import Link from 'next/link'
import { cn } from '@/lib/utils'
import { LEGAL_INFO, VERSION_INFO, CREDITS_INFO } from '@/lib/constants'
import { Info, ExternalLink, Heart, Code2 } from 'lucide-react'
import { AelionLogo } from '@/components/aelion-logo'
import { useMounted } from '@/hooks/use-mounted'
import { Divider, Tag, VantageModal } from '@/ui'

const FALLBACK_COPYRIGHT_YEAR = 2026

interface CopyrightFooterProps {
  className?: string
  variant?: 'default' | 'minimal' | 'inline'
  showLinks?: boolean
  showInfoButton?: boolean
  showLogo?: boolean
}

function ProductInfoModal({ children }: { children: React.ReactNode }) {
  const [open, setOpen] = useState(false)

  return (
    <VantageModal
      open={open}
      onOpenChange={setOpen}
      trigger={children}
      size="sm"
      icon={<Code2 size={18} strokeWidth={1.5} className="text-[var(--ae-accent)]" aria-hidden="true" />}
      title={LEGAL_INFO.productName}
      description={LEGAL_INFO.tagline}
    >
      <div className="space-y-4">
        <div className="flex items-center gap-2">
          <Tag tone="mono">v{VERSION_INFO.version}</Tag>
          <Tag tone="neutral">{VERSION_INFO.label}</Tag>
        </div>

        <Divider />

        <div className="space-y-2">
          <h4 className="flex items-center gap-2 text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
            <Heart size={15} strokeWidth={1.5} className="text-[var(--ae-status-fault)]" aria-hidden="true" />
            Developed by
          </h4>
          <div className="flex items-center justify-between">
            <span className="text-[0.875rem] text-[var(--ae-text-secondary)]">
              {CREDITS_INFO.developer.name}
            </span>
            <a
              href={CREDITS_INFO.developer.website}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-1 text-[0.8125rem] font-medium text-[var(--ae-accent)] hover:underline underline-offset-2"
            >
              Website
              <ExternalLink size={12} strokeWidth={1.5} aria-hidden="true" />
            </a>
          </div>
        </div>

        <Divider />

        <div className="space-y-2">
          <h4 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
            Legal Information
          </h4>
          <p className="text-[0.75rem] text-[var(--ae-text-secondary)]">{LEGAL_INFO.disclaimer}</p>
          <p className="text-[0.75rem] italic text-[var(--ae-text-muted)]">
            {LEGAL_INFO.trademarkNotice}
          </p>
        </div>

        <Divider />

        <div className="text-center">
          <p className="text-[0.75rem] text-[var(--ae-text-muted)]">
            {LEGAL_INFO.getCopyrightNotice()}
          </p>
          <p className="mt-2 inline-flex items-center justify-center gap-2 text-[0.75rem] text-[var(--ae-text-muted)]">
            <Image
              src="/brand/aelion-solutions-logo.png"
              alt="Aelion Solutions"
              width={40}
              height={40}
              className="h-10 w-10 rounded-[var(--ae-radius-sm)] object-contain"
            />
            <span>
              A product of{' '}
              <a
                href={LEGAL_INFO.company.website}
                target="_blank"
                rel="noopener noreferrer"
                className="font-medium text-[var(--ae-accent)] hover:underline underline-offset-2"
              >
                {LEGAL_INFO.company.name}
              </a>
            </span>
          </p>
        </div>
      </div>
    </VantageModal>
  )
}

function ProductInfoButton() {
  return (
    <ProductInfoModal>
      <button
        type="button"
        className="inline-flex items-center gap-1 text-[var(--ae-text-muted)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
        title="About this software"
        aria-label="About this software"
      >
        <Info size={13} strokeWidth={1.5} aria-hidden="true" />
      </button>
    </ProductInfoModal>
  )
}

export function CopyrightFooter({
  className,
  variant = 'default',
  showLinks = false,
  showInfoButton = false,
  showLogo = true,
}: CopyrightFooterProps) {
  const mounted = useMounted()
  const currentYear = mounted ? new Date().getFullYear() : FALLBACK_COPYRIGHT_YEAR

  if (variant === 'inline') {
    return (
      <span
        className={cn(
          'inline-flex items-center gap-1 text-[0.75rem] text-[var(--ae-text-muted)]',
          className,
        )}
      >
        {LEGAL_INFO.productNameShort} © {currentYear} {LEGAL_INFO.company.name}
        {showInfoButton ? <ProductInfoButton /> : null}
      </span>
    )
  }

  if (variant === 'minimal') {
    return (
      <div className={cn('flex flex-col items-center gap-3 py-2', className)}>
        {showLogo ? <AelionLogo size="sm" variant="wordmark" /> : null}
        <p className="flex items-center gap-1.5 text-[0.75rem] text-[var(--ae-text-muted)]">
          {LEGAL_INFO.productNameShort} © {currentYear} {LEGAL_INFO.company.name}
          {showInfoButton ? <ProductInfoButton /> : null}
        </p>
      </div>
    )
  }

  return (
    <footer className={cn('mt-auto border-t border-[var(--ae-border-subtle)] py-4', className)}>
      <div className="container mx-auto px-4">
        <div className="flex flex-col items-center justify-between gap-3 text-[0.75rem] text-[var(--ae-text-muted)] sm:flex-row">
          <div className="flex flex-col items-center gap-3 sm:items-start">
            {showLogo ? <AelionLogo size="sm" variant="wordmark" /> : null}
            <p className="flex items-center gap-1.5">
              {LEGAL_INFO.productNameShort} © {currentYear} {LEGAL_INFO.company.name}. All rights
              reserved.
              {showInfoButton ? <ProductInfoButton /> : null}
            </p>
          </div>
          {showLinks ? (
            <div className="flex items-center gap-4">
              <Link
                href="/docs"
                className="transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
              >
                Documentation
              </Link>
              <span aria-hidden="true" className="text-[var(--ae-text-muted)]">
                ·
              </span>
              <a
                href={LEGAL_INFO.company.website}
                target="_blank"
                rel="noopener noreferrer"
                className="transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
              >
                {LEGAL_INFO.company.shortName}
              </a>
            </div>
          ) : null}
        </div>
      </div>
    </footer>
  )
}
