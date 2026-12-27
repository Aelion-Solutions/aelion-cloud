'use client'

import { useCallback, useMemo } from 'react'
import { enMessages } from './messages/en'
import { deMessages } from './messages/de'
import { frMessages } from './messages/fr'
import { useLocaleStore } from './store'
import {
  DEFAULT_LOCALE,
  LOCALE_STORAGE_KEY,
  SUPPORTED_LOCALES,
  getIntlLocale,
  isSupportedLocale,
  type Locale,
  type LocaleMetadata,
  type MessageCatalog,
  type MessageKey,
  type TranslationParams,
} from './types'

export const MESSAGES: Record<Locale, MessageCatalog> = {
  en: enMessages,
  de: deMessages,
  fr: frMessages,
}

/**
 * Strict O(n) linear `{var}` placeholder substitution without regex backtracking (S8786-clean).
 */
export function interpolate(template: string, params?: TranslationParams): string {
  if (!params || !template.includes('{')) {
    return template
  }

  let result = ''
  let cursor = 0
  const len = template.length

  while (cursor < len) {
    const openIdx = template.indexOf('{', cursor)
    if (openIdx === -1) {
      result += template.slice(cursor)
      break
    }

    const closeIdx = template.indexOf('}', openIdx + 1)
    if (closeIdx === -1) {
      result += template.slice(cursor)
      break
    }

    result += template.slice(cursor, openIdx)
    const key = template.slice(openIdx + 1, closeIdx)
    if (Object.prototype.hasOwnProperty.call(params, key)) {
      result += String(params[key])
    } else {
      result += template.slice(openIdx, closeIdx + 1)
    }
    cursor = closeIdx + 1
  }

  return result
}

export function translate(
  locale: Locale,
  key: MessageKey,
  params?: TranslationParams,
): string {
  const catalog = MESSAGES[locale] ?? MESSAGES[DEFAULT_LOCALE]
  const template = catalog[key] ?? MESSAGES[DEFAULT_LOCALE][key] ?? key
  return interpolate(template, params)
}

export type TranslateFn = (key: MessageKey, params?: TranslationParams) => string

export interface UseI18nResult {
  locale: Locale
  intlLocale: string
  setLocale: (locale: Locale) => void
  t: TranslateFn
  locales: readonly LocaleMetadata[]
}

export function useI18n(): UseI18nResult {
  const locale = useLocaleStore((state) => state.locale)
  const setLocale = useLocaleStore((state) => state.setLocale)

  const t = useCallback<TranslateFn>(
    (key, params) => translate(locale, key, params),
    [locale],
  )

  return useMemo(
    () => ({
      locale,
      intlLocale: getIntlLocale(locale),
      setLocale,
      t,
      locales: SUPPORTED_LOCALES,
    }),
    [locale, setLocale, t],
  )
}

export function useT(): TranslateFn {
  const locale = useLocaleStore((state) => state.locale)
  return useCallback<TranslateFn>(
    (key, params) => translate(locale, key, params),
    [locale],
  )
}

export {
  DEFAULT_LOCALE,
  LOCALE_STORAGE_KEY,
  SUPPORTED_LOCALES,
  enMessages,
  deMessages,
  frMessages,
  getIntlLocale,
  isSupportedLocale,
  useLocaleStore,
}

export type {
  Locale,
  LocaleMetadata,
  MessageCatalog,
  MessageKey,
  TranslationParams,
}
