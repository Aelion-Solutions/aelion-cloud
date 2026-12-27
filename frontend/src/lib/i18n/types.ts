import type { enMessages } from './messages/en'

export type Locale = 'en' | 'de' | 'fr'

export const DEFAULT_LOCALE: Locale = 'en'

export const LOCALE_STORAGE_KEY = 'aelion-locale'

export interface LocaleMetadata {
  code: Locale
  label: string
  nativeLabel: string
  shortLabel: string
  intlLocale: string
}

export const SUPPORTED_LOCALES: readonly LocaleMetadata[] = [
  {
    code: 'en',
    label: 'English',
    nativeLabel: 'English',
    shortLabel: 'EN',
    intlLocale: 'en-US',
  },
  {
    code: 'de',
    label: 'German',
    nativeLabel: 'Deutsch',
    shortLabel: 'DE',
    intlLocale: 'de-DE',
  },
  {
    code: 'fr',
    label: 'French',
    nativeLabel: 'Français',
    shortLabel: 'FR',
    intlLocale: 'fr-FR',
  },
] as const

const SUPPORTED_LOCALE_SET = new Set<string>(SUPPORTED_LOCALES.map((item) => item.code))

const INTL_LOCALE_BY_CODE: Record<Locale, string> = {
  en: 'en-US',
  de: 'de-DE',
  fr: 'fr-FR',
}

export type MessageKey = keyof typeof enMessages

export type MessageCatalog = Record<MessageKey, string>

export type TranslationParams = Record<string, string | number>

export function isSupportedLocale(value: unknown): value is Locale {
  return typeof value === 'string' && SUPPORTED_LOCALE_SET.has(value)
}

export function getIntlLocale(locale: Locale): string {
  return INTL_LOCALE_BY_CODE[locale] ?? 'en-US'
}
