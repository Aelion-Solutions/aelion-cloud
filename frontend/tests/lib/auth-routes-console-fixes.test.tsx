import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import axios from 'axios'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { useAuthStore } from '@/stores/auth'
import { classifyLogLines, inferConsoleLogLevel } from '@/lib/rpc'
import { formatRelativeTime } from '@/lib/format-date'
import { frMessages } from '@/lib/i18n/messages/fr'
import { deMessages } from '@/lib/i18n/messages/de'
import { SimpleDiffView } from '@/components/simple-diff-view'
import { ForbiddenState } from '@/components/forbidden-state'
import { BackupTab } from '@/app/(dashboard)/admin/_components/backup-tab'
import { LogsTab } from '@/app/(dashboard)/admin/_components/logs-tab'
import { DeleteNodeDialog } from '@/components/dialogs/delete-node-dialog'
import { DEFAULT_BRANDING, DEFAULT_MAIL, DEFAULT_SECURITY, DEFAULT_SERVER_DEFAULTS } from '@/app/(dashboard)/admin/_components'
import { getTestMocks } from '../vitest.mocks'
import { seedAuthUser, resetAuthStore } from '../utils/auth'
import { testAdmin } from '../utils/fixtures'
import { renderWithProviders } from '../utils/render'

describe('Auth, core routes, console classification, diff guard, and i18n regression checks', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    resetAuthStore()
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('clears auth store and localStorage synchronously during logout before network request settles', async () => {
    seedAuthUser(testAdmin, 'tok-before-logout')
    let resolveLogout!: () => void
    const pendingFetch = new Promise<Response>((resolve) => {
      resolveLogout = () =>
        resolve(new Response(JSON.stringify({ success: true }), { status: 200 }))
    })
    vi.spyOn(axios, 'get').mockResolvedValueOnce({
      data: { data: { csrfToken: 'csrf-1' } },
    })
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(() => pendingFetch)

    const logoutPromise = useAuthStore.getState().logout()

    // State & persisted storage are ALREADY cleared synchronously before logout fetch completes
    expect(useAuthStore.getState().isAuthenticated).toBe(false)
    expect(useAuthStore.getState().accessToken).toBeNull()
    const persisted = JSON.parse(localStorage.getItem('aelion-auth') || '{}') as {
      state?: { isAuthenticated?: boolean; accessToken?: string | null }
    }
    expect(persisted.state?.isAuthenticated).toBe(false)
    expect(persisted.state?.accessToken).toBeNull()

    resolveLogout()
    await logoutPromise
    expect(fetchSpy).toHaveBeenCalled()
  })

  it('classifies [INFO] lines with Error:/Warning: body as info and resets error/warn continuation on blank or plain stdout lines', () => {
    expect(inferConsoleLogLevel('[12:00:00 INFO]: [Plugin] Warning: config migrated')).toBe('info')
    expect(inferConsoleLogLevel('[12:00:00] [Server thread/INFO]: Error: player not found')).toBe('info')
    expect(inferConsoleLogLevel('[12:00:00 WARN]: Watchdog slow tick')).toBe('warn')
    expect(inferConsoleLogLevel('[12:00:00 ERROR]: Boom')).toBe('error')

    const classified = classifyLogLines([
      { type: 'info', content: '[12:00:00 ERROR]: Failed to load', timestamp: '2026-01-01T00:00:00Z' },
      { type: 'info', content: '\tat com.example.Plugin.onEnable(Plugin.java:10)', timestamp: '2026-01-01T00:00:01Z' },
      { type: 'info', content: '', timestamp: '2026-01-01T00:00:02Z' },
      { type: 'info', content: 'Unrelated stdout banner line', timestamp: '2026-01-01T00:00:03Z' },
      { type: 'info', content: '[12:00:04 ERROR]: Another error', timestamp: '2026-01-01T00:00:04Z' },
      { type: 'info', content: 'Non-indented plain stdout line', timestamp: '2026-01-01T00:00:05Z' },
      { type: 'info', content: '[12:00:06 INFO]: [Plugin] Warning: safe message', timestamp: '2026-01-01T00:00:06Z' },
    ])

    expect(classified.map((c) => c.effectiveLevel)).toEqual([
      'error',
      'error',
      'info',
      'info',
      'error',
      'info',
      'info',
    ])
  })

  it('submits actual parsed backup payload (not validation metadata) to POST /api/backup/restore', async () => {
    const rawBackup = {
      version: '2.0',
      exportedAt: '2026-12-20T12:00:00Z',
      settings: { branding: { siteName: 'Restored Cloud' } },
    }
    apiMocks.post.mockImplementation(async (url: string) => {
      if (url === '/api/backup/validate') {
        return {
          data: {
            data: {
              valid: true,
              errors: [],
              exportedAt: '2026-12-20T12:00:00Z',
              version: '2.0',
              counts: { settings: 1, roles: 0, nodes: 0, templates: 0, groups: 0 },
            },
          },
        }
      }
      if (url === '/api/backup/restore') {
        return { data: { data: { restored: true } } }
      }
      return { data: { data: {} } }
    })

    const { container } = renderWithProviders(
      <BackupTab
        branding={DEFAULT_BRANDING}
        mail={DEFAULT_MAIL}
        security={DEFAULT_SECURITY}
        serverDefaults={DEFAULT_SERVER_DEFAULTS}
        onImport={vi.fn()}
      />,
    )

    const input = container.querySelector('input[type="file"]') as HTMLInputElement
    const file = new File([JSON.stringify(rawBackup)], 'cluster.aebak', {
      type: 'application/json',
    })
    Object.defineProperty(file, 'text', {
      value: async () => JSON.stringify(rawBackup),
    })

    fireEvent.change(input, { target: { files: [file] } })

    const restoreBtn = await screen.findByRole('button', { name: /Restore Selected Data/i })
    fireEvent.click(restoreBtn)

    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith(
        '/api/backup/restore',
        expect.objectContaining({ backup: rawBackup }),
      )
    })
  })

  it('wires LogsTab export to POST /api/logs/export and cleanup to DELETE /api/logs/system', async () => {
    apiMocks.get.mockResolvedValue({
      data: {
        data: {
          logs: [],
          total: 0,
          totalLogs: 10,
          recentErrors: 0,
          recentWarnings: 0,
          byLevel: {},
          bySource: {},
          totalActions: 0,
          recentActions: 0,
          byAction: {},
          byUser: [],
        },
      },
    })
    apiMocks.post.mockResolvedValue({ data: { data: { exportedAt: '2026-12-20T00:00:00Z', systemLogs: [] } } })
    apiMocks.delete.mockResolvedValue({ data: { data: { deleted: 7 } } })

    vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:mock')
    vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => {})

    renderWithProviders(<LogsTab enabled canReadSystem canReadAudit canDeleteLogs />)

    fireEvent.click(await screen.findByRole('button', { name: /^Export$/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith(
        '/api/logs/export',
        expect.objectContaining({ format: 'json', includeSystem: true, includeAudit: false }),
      )
    })

    fireEvent.click(screen.getByRole('button', { name: /^Cleanup$/i }))
    fireEvent.click(await screen.findByRole('button', { name: /Delete logs/i }))
    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/logs/system')
    })
  })

  it('does not invoke onDeleted when DeleteNodeDialog is canceled', () => {
    const onOpenChange = vi.fn()
    const onDeleted = vi.fn()
    renderWithProviders(
      <DeleteNodeDialog
        node={{ id: 'node-1', name: 'eu-west-1' }}
        open
        onOpenChange={onOpenChange}
        onDeleted={onDeleted}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: /Cancel/i }))
    expect(onOpenChange).toHaveBeenCalledWith(false)
    expect(onDeleted).not.toHaveBeenCalled()
  })

  it('copies the exact displayed base-36 reference code in ForbiddenState', () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })

    const fixedDate = new Date('2026-12-20T12:00:00.000Z')
    const expectedCode = `ERR-${fixedDate.getTime().toString(36).toUpperCase()}`

    renderWithProviders(<ForbiddenState timestamp={fixedDate} />)
    expect(screen.getByText(expectedCode)).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Copy reference code/i }))
    expect(writeText).toHaveBeenCalledWith(expectedCode)
  })

  it('guards SimpleDiffView against huge O(m*n) inputs without crashing', () => {
    const original = Array.from({ length: 1200 }, (_, i) => `old-line-${i}`).join('\n')
    const modified = Array.from({ length: 1200 }, (_, i) => `new-line-${i}`).join('\n')
    renderWithProviders(<SimpleDiffView originalContent={original} modifiedContent={modified} />)
    expect(screen.getByText(/too large for inline diff/i)).toBeInTheDocument()
  })

  it('uses localized day units in formatRelativeTime and fixes French/German catalog wording', () => {
    const now = new Date('2026-12-20T14:30:00Z')
    const twoDaysAgo = new Date('2026-12-18T14:30:00Z')

    expect(formatRelativeTime(twoDaysAgo, { now, locale: 'en-US' })).toBe('2d ago')
    expect(formatRelativeTime(twoDaysAgo, { now, locale: 'de-DE' })).toBe('vor 2T')
    expect(formatRelativeTime(twoDaysAgo, { now, locale: 'fr-FR' })).toBe('il y a 2j')

    expect(frMessages['admin.tab.servers']).toBe('Serveur (défaut)')
    expect(frMessages['admin.tab.nodes']).toBe('Nœud (défaut)')
    expect(frMessages['dashboard.telemetry.emptyRange']).not.toContain('dernières')
    expect(deMessages['dashboard.telemetry.emptyRange']).not.toContain('letzten')
  })
})
