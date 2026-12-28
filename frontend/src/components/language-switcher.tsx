'use client'

import { useEffect } from 'react'
import { Globe } from 'lucide-react'
import { SelectField } from '@/ui'
import { useMounted } from '@/hooks'
import { SUPPORTED_LOCALES, useI18n, useLocaleStore, type Locale } from '@/lib/i18n'
import { cn } from '@/lib/utils'

/**
 * Post-mount locale hydrator mounted inside `<Providers />`.
 * Keeps SSR HTML strictly `'en'` during initial hydration (0 React #418 errors),
 * then restores persisted `aelion-locale` from `localStorage` and syncs `<html lang>`.
 */
export function LocaleSync() {
  const locale = useLocaleStore((state) => state.locale)
  const hydrateFromStorage = useLocaleStore((state) => state.hydrateFromStorage)

  useEffect(() => {
    hydrateFromStorage()
  }, [hydrateFromStorage])

  useEffect(() => {
    if (typeof document !== 'undefined' && document.documentElement) {
      document.documentElement.lang = locale
    }
  }, [locale])

  return null
}

export interface LanguageSwitcherProps {
  variant?: 'segmented' | 'select' | 'compact'
  id?: string
  className?: string
}

export function LanguageSwitcher({
  variant = 'segmented',
  id = 'interface-language',
  className,
}: LanguageSwitcherProps = {}) {
  const { locale, setLocale, t } = useI18n()
  const mounted = useMounted()
  const activeLocale: Locale = mounted ? locale : 'en'

  if (variant === 'select') {
    return (
      <SelectField
        id={id}
        label={t('account.profile.language')}
        hint={t('account.profile.languageHint')}
        aria-label={t('nav.language')}
        value={activeLocale}
        onValueChange={(value) => setLocale(value as Locale)}
        options={SUPPORTED_LOCALES.map((item) => ({
          value: item.code,
          label: `${item.nativeLabel} (${item.shortLabel})`,
        }))}
        className={className}
      />
    )
  }

  if (variant === 'compact') {
    return (
      <div
        role="group"
        aria-label={t('nav.language')}
        data-slot="language-switcher-compact"
        className={cn('inline-flex items-center gap-1', className)}
      >
        <Globe
          size={13}
          strokeWidth={1.5}
          aria-hidden="true"
          className="text-[var(--ae-text-muted)]"
        />
        {SUPPORTED_LOCALES.map((item) => {
          const active = activeLocale === item.code
          return (
            <button
              key={item.code}
              type="button"
              aria-pressed={active}
              aria-label={item.nativeLabel}
              onClick={() => setLocale(item.code)}
              className={cn(
                'rounded-[var(--ae-radius-xs)] px-1.5 py-0.5 text-[0.75rem] font-medium transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                active
                  ? 'bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)]'
                  : 'text-[var(--ae-text-muted)] hover:text-[var(--ae-text-primary)]',
              )}
            >
              {item.shortLabel}
            </button>
          )
        })}
      </div>
    )
  }

  return (
    <div
      role="group"
      aria-label={t('nav.language')}
      data-slot="language-switcher-segmented"
      className={cn(
        'inline-flex w-full items-center gap-0.5 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-0.5',
        className,
      )}
    >
      {SUPPORTED_LOCALES.map((item) => {
        const active = activeLocale === item.code
        return (
          <button
            key={item.code}
            type="button"
            aria-pressed={active}
            aria-label={item.nativeLabel}
            title={item.nativeLabel}
            onClick={() => setLocale(item.code)}
            className={cn(
              'flex h-7 flex-1 items-center justify-center gap-1 rounded-[var(--ae-radius-xs)] px-2 text-[0.75rem] font-medium whitespace-nowrap',
              'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
              active
                ? 'bg-[var(--ae-bg-surface)] text-[var(--ae-text-primary)] shadow-xs'
                : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
            )}
          >
            <span>{item.shortLabel}</span>
          </button>
        )
      })}
    </div>
  )
}
