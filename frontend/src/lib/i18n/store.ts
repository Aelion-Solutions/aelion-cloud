import { create } from 'zustand'
import {
  DEFAULT_LOCALE,
  LOCALE_STORAGE_KEY,
  isSupportedLocale,
  type Locale,
} from './types'

interface LocaleStoreState {
  locale: Locale
  hasHydrated: boolean
  setLocale: (locale: Locale) => void
  hydrateFromStorage: () => void
  reset: () => void
}

function writeDocumentLang(locale: Locale): void {
  if (typeof document !== 'undefined' && document.documentElement) {
    document.documentElement.lang = locale
  }
}

function readStoredLocale(): Locale | null {
  if (typeof window === 'undefined') return null
  try {
    const raw = window.localStorage.getItem(LOCALE_STORAGE_KEY)
    return isSupportedLocale(raw) ? raw : null
  } catch {
    return null
  }
}

function persistLocale(locale: Locale): void {
  if (typeof window === 'undefined') return
  try {
    window.localStorage.setItem(LOCALE_STORAGE_KEY, locale)
  } catch {
    // Ignore storage quota or private-mode restrictions
  }
}

/**
 * Lightweight Zustand locale store.
 * Starts deterministically at `'en'` so SSR HTML and initial client hydration match 100%,
 * then hydrates from `localStorage` (`aelion-locale`) inside a post-mount effect (`LocaleSync`).
 */
export const useLocaleStore = create<LocaleStoreState>((set) => ({
  locale: DEFAULT_LOCALE,
  hasHydrated: false,

  setLocale: (nextLocale) => {
    const safeLocale = isSupportedLocale(nextLocale) ? nextLocale : DEFAULT_LOCALE
    persistLocale(safeLocale)
    writeDocumentLang(safeLocale)
    set({ locale: safeLocale, hasHydrated: true })
  },

  hydrateFromStorage: () => {
    const stored = readStoredLocale()
    const resolved = stored ?? DEFAULT_LOCALE
    writeDocumentLang(resolved)
    set((state) =>
      state.locale === resolved && state.hasHydrated
        ? state
        : { locale: resolved, hasHydrated: true },
    )
  },

  reset: () => {
    writeDocumentLang(DEFAULT_LOCALE)
    set({ locale: DEFAULT_LOCALE, hasHydrated: false })
  },
}))
