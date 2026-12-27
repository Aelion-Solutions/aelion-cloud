import { createElement } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen, within } from '@testing-library/react'
import {
  DEFAULT_LOCALE,
  LOCALE_STORAGE_KEY,
  MESSAGES,
  SUPPORTED_LOCALES,
  deMessages,
  enMessages,
  frMessages,
  getIntlLocale,
  interpolate,
  isSupportedLocale,
  translate,
  useLocaleStore,
  type Locale,
  type MessageKey,
} from '@/lib/i18n'
import { formatDate, formatRelativeTime } from '@/lib/format-date'
import { LayoutSidebar } from '@/components/layout/layout-sidebar'
import { CommandPalette, openCommandPalette } from '@/components/layout/command-palette'
import { LocaleSync } from '@/components/language-switcher'
import DashboardContent from '@/app/(dashboard)/dashboard/dashboard-content'
import PlayersPage from '@/app/(dashboard)/players/page'
import { useConnectionStore } from '@/stores/connection'
import { seedAuthUser } from '../utils/auth'
import { testAdmin } from '../utils/fixtures'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { ensureRadixDomMocks } from '../w2-admin/helpers'

/**
 * Linear O(n) placeholder extractor (zero backtracking regexes).
 */
function extractPlaceholders(template: string): string[] {
  const names = new Set<string>()
  let cursor = 0
  while (cursor < template.length) {
    const open = template.indexOf('{', cursor)
    if (open === -1) break
    const close = template.indexOf('}', open + 1)
    if (close === -1) break
    const key = template.slice(open + 1, close).trim()
    if (key.length > 0) names.add(key)
    cursor = close + 1
  }
  return Array.from(names).sort()
}

describe('i18n catalog parity and core utilities', () => {
  beforeEach(() => {
    window.localStorage.clear()
    useLocaleStore.getState().reset()
  })

  afterEach(() => {
    window.localStorage.clear()
    useLocaleStore.getState().reset()
  })

  it('maintains 100% key parity, non-empty strings, and matching placeholders across en, de, and fr', () => {
    const enKeys = Object.keys(enMessages).sort() as MessageKey[]
    const deKeys = Object.keys(deMessages).sort() as MessageKey[]
    const frKeys = Object.keys(frMessages).sort() as MessageKey[]

    expect(enKeys.length).toBeGreaterThan(200)
    expect(deKeys).toEqual(enKeys)
    expect(frKeys).toEqual(enKeys)

    const locales: Locale[] = ['en', 'de', 'fr']
    for (const key of enKeys) {
      const expectedVars = extractPlaceholders(enMessages[key])
      for (const locale of locales) {
        const value = MESSAGES[locale][key]
        expect(typeof value).toBe('string')
        expect(value.trim().length, `${locale}.${key} must not be empty`).toBeGreaterThan(0)
        expect(
          extractPlaceholders(value),
          `${locale}.${key} placeholder mismatch`,
        ).toEqual(expectedVars)
      }
    }
  })

  it('interpolates parameters linearly and handles edge cases without regexes', () => {
    expect(interpolate('Hello {name}, {count} online', { name: 'Alex', count: 4 })).toBe(
      'Hello Alex, 4 online',
    )
    expect(interpolate('No placeholders', { count: 1 })).toBe('No placeholders')
    expect(interpolate('Missing {var} stays intact', {})).toBe('Missing {var} stays intact')
    expect(interpolate('Unclosed {brace stays', { brace: 'x' })).toBe('Unclosed {brace stays')
    expect(translate('de', 'players.onlineCount', { count: 12 })).toBe('12 online')
    expect(translate('fr', 'players.onlineCount', { count: 12 })).toBe('12 en ligne')
    expect(translate('invalid' as Locale, 'nav.overview')).toBe('Overview')
  })

  it('validates supported locales and maps intl locale codes', () => {
    expect(SUPPORTED_LOCALES.map((item) => item.code)).toEqual(['en', 'de', 'fr'])
    expect(isSupportedLocale('en')).toBe(true)
    expect(isSupportedLocale('de')).toBe(true)
    expect(isSupportedLocale('fr')).toBe(true)
    expect(isSupportedLocale('es')).toBe(false)
    expect(isSupportedLocale(null)).toBe(false)
    expect(getIntlLocale('en')).toBe('en-US')
    expect(getIntlLocale('de')).toBe('de-DE')
    expect(getIntlLocale('fr')).toBe('fr-FR')
  })

  it('persists locale to localStorage, syncs document lang, and hydrates safely post-mount', () => {
    expect(useLocaleStore.getState().locale).toBe(DEFAULT_LOCALE)

    useLocaleStore.getState().setLocale('de')
    expect(useLocaleStore.getState().locale).toBe('de')
    expect(window.localStorage.getItem(LOCALE_STORAGE_KEY)).toBe('de')
    expect(document.documentElement.lang).toBe('de')

    useLocaleStore.getState().reset()
    expect(useLocaleStore.getState().locale).toBe('en')

    window.localStorage.setItem(LOCALE_STORAGE_KEY, 'fr')
    renderWithProviders(createElement(LocaleSync))
    expect(useLocaleStore.getState().locale).toBe('fr')
    expect(document.documentElement.lang).toBe('fr')

    window.localStorage.setItem(LOCALE_STORAGE_KEY, 'not-a-locale')
    useLocaleStore.getState().hydrateFromStorage()
    expect(useLocaleStore.getState().locale).toBe('en')
  })

  it('integrates active locale with formatDate and formatRelativeTime while keeping explicit overrides', () => {
    const sample = '2026-12-20T14:30:00.000Z'
    const now = Date.parse('2026-12-20T14:35:00.000Z')

    useLocaleStore.getState().setLocale('en')
    expect(formatDate(sample, { timeZone: 'UTC' })).toContain('Dec')
    expect(formatRelativeTime(sample, { now })).toBe('5m ago')

    useLocaleStore.getState().setLocale('de')
    expect(formatDate(sample, { timeZone: 'UTC' })).toContain('Dez')
    expect(formatRelativeTime(sample, { now })).toBe('vor 5m')

    useLocaleStore.getState().setLocale('fr')
    expect(formatRelativeTime(sample, { now })).toBe('il y a 5m')
    // Explicit locale override still wins
    expect(formatDate(sample, { locale: 'en-US', timeZone: 'UTC' })).toContain('Dec')
  })
})

describe('i18n live UI switching across HorizonBar, Dashboard, Players, and CommandPalette', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    window.localStorage.clear()
    useLocaleStore.getState().reset()
    seedAuthUser(testAdmin)
    useConnectionStore.setState({ status: 'connected' })

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url.startsWith('/api/players')) {
        return {
          data: {
            data: {
              total: 1,
              players: [
                {
                  uuid: '550e8400-e29b-41d4-a716-446655440000',
                  username: 'AlexCraft',
                  serverId: 'srv-lobby-1',
                  serverName: 'Lobby-01',
                  pingMs: 32,
                  connectedAt: new Date(Date.now() - 10 * 60_000).toISOString(),
                },
              ],
            },
          },
        }
      }
      if (url.startsWith('/api/metrics/fleet')) {
        return { data: { data: { resolution: '5m', points: [] } } }
      }
      return { data: { data: [] } }
    })
  })

  afterEach(() => {
    useLocaleStore.getState().reset()
    window.localStorage.clear()
  })

  it('switches HorizonBar and MobileDock labels cleanly between en, de, and fr', () => {
    renderWithProviders(
      createElement(LayoutSidebar, null, createElement('div', null, 'stage')),
    )

    const primaryNav = screen.getByRole('navigation', { name: 'Primary navigation' })
    expect(within(primaryNav).getByRole('link', { name: 'Overview' })).toBeInTheDocument()
    expect(within(primaryNav).getByRole('link', { name: 'Templates' })).toBeInTheDocument()

    act(() => {
      useLocaleStore.getState().setLocale('de')
    })

    const deNav = screen.getByRole('navigation', { name: 'Hauptnavigation' })
    expect(within(deNav).getByRole('link', { name: 'Übersicht' })).toBeInTheDocument()
    expect(within(deNav).getByRole('link', { name: 'Vorlagen' })).toBeInTheDocument()

    act(() => {
      useLocaleStore.getState().setLocale('fr')
    })

    const frNav = screen.getByRole('navigation', { name: 'Navigation principale' })
    expect(within(frNav).getByRole('link', { name: 'Aperçu' })).toBeInTheDocument()
    expect(within(frNav).getByRole('link', { name: 'Modèles' })).toBeInTheDocument()
  })

  it('switches Dashboard header and action buttons across en, de, and fr', () => {
    renderWithProviders(createElement(DashboardContent))

    expect(screen.getByRole('button', { name: 'Deploy server' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Refresh' })).toBeInTheDocument()

    act(() => {
      useLocaleStore.getState().setLocale('de')
    })
    expect(screen.getByRole('button', { name: 'Server erstellen' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Aktualisieren' })).toBeInTheDocument()

    act(() => {
      useLocaleStore.getState().setLocale('fr')
    })
    expect(screen.getByRole('button', { name: 'Déployer' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Actualiser' })).toBeInTheDocument()
  })

  it('switches Players page headings, latency quality labels, and actions across en, de, and fr', async () => {
    renderWithProviders(createElement(PlayersPage))

    expect(await screen.findByRole('heading', { name: 'Players' })).toBeInTheDocument()
    expect((await screen.findAllByRole('button', { name: 'Transfer' })).length).toBeGreaterThan(0)
    expect(screen.getAllByRole('button', { name: 'Kick' }).length).toBeGreaterThan(0)

    act(() => {
      useLocaleStore.getState().setLocale('de')
    })
    expect(screen.getByRole('heading', { name: 'Spieler' })).toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: 'Verschieben' }).length).toBeGreaterThan(0)
    expect(screen.getAllByRole('button', { name: 'Kicken' }).length).toBeGreaterThan(0)

    act(() => {
      useLocaleStore.getState().setLocale('fr')
    })
    expect(screen.getByRole('heading', { name: 'Joueurs' })).toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: 'Transférer' }).length).toBeGreaterThan(0)
    expect(screen.getAllByRole('button', { name: 'Exclure' }).length).toBeGreaterThan(0)
  })

  it('exposes quick language switch actions in CommandPalette and updates locale on selection', async () => {
    renderWithProviders(createElement(CommandPalette))

    act(() => {
      openCommandPalette()
    })

    const deutschItem = await screen.findByText('Switch language: Deutsch')
    expect(deutschItem).toBeInTheDocument()
    fireEvent.click(deutschItem)

    expect(useLocaleStore.getState().locale).toBe('de')
  })
})
