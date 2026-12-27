import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { UpdatesTab } from '@/app/(dashboard)/admin/_components/updates-tab'
import { PluginsTab } from '@/app/(dashboard)/admin/_components/plugins-tab'
import {
  PluginScopeDialog,
  draftToScope,
  formatPluginScopeSummary,
  scopeToDraft,
} from '@/app/(dashboard)/admin/_components/plugin-scope-dialog'
import { PluginInventorySection } from '@/app/(dashboard)/admin/_components/plugin-inventory-section'
import { CustomSourcesSection } from '@/app/(dashboard)/admin/_components/custom-sources-section'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { createFastQueryClient, ensureRadixDomMocks } from '../w2-admin/helpers'

describe('F5 — Admin UpdatesTab', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
  })

  it('handles disabled, 404/empty, and error states cleanly', async () => {
    const { unmount } = renderWithProviders(<UpdatesTab enabled={false} />)
    expect(screen.queryByRole('heading', { name: 'Fleet Updates' })).not.toBeInTheDocument()
    unmount()

    apiMocks.get.mockRejectedValueOnce({ response: { status: 404 } })
    const emptyView = renderWithProviders(<UpdatesTab enabled />, {
      queryClient: createFastQueryClient(),
    })
    expect(await screen.findByText('No update status reported')).toBeInTheDocument()
    emptyView.unmount()

    apiMocks.get.mockRejectedValueOnce({ response: { status: 500 } })
    renderWithProviders(<UpdatesTab enabled />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('Update status unavailable')).toBeInTheDocument()
  })

  it('displays Panel + Daemon version matrix, runs dry-run previews, and triggers Panel & Daemon updates', async () => {
    apiMocks.get.mockResolvedValue({
      data: {
        data: {
          channel: 'stable',
          currentVersion: '0.8.0',
          latestVersion: '0.9.0',
          updateAvailable: true,
          nodes: [
            {
              nodeId: 'node-1',
              nodeName: 'EU-West-01',
              status: 'online',
              currentVersion: '0.8.0',
              latestVersion: '0.9.0',
              updateAvailable: true,
            },
            {
              nodeId: 'node-2',
              nodeName: 'US-East-01',
              status: 'offline',
              currentVersion: '0.9.0',
              latestVersion: '0.9.0',
              updateAvailable: false,
            },
          ],
        },
      },
    })
    apiMocks.post.mockImplementation(async (url: string, body?: { dryRun?: boolean }) => {
      if (url === '/api/system/update') {
        return {
          data: {
            data: {
              dryRun: body?.dryRun,
              targetVersion: '0.9.0',
              message: body?.dryRun ? 'Verified signature for v0.9.0' : 'Panel restart initiated',
            },
          },
        }
      }
      if (url === '/api/nodes/node-1/update') {
        return {
          data: {
            data: {
              dryRun: body?.dryRun,
              targetVersion: '0.9.0',
              message: body?.dryRun ? 'Daemon v0.9.0 ready' : 'Daemon update dispatched',
            },
          },
        }
      }
      return { data: { data: {} } }
    })

    renderWithProviders(<UpdatesTab enabled />, { queryClient: createFastQueryClient() })

    expect(await screen.findByText('Aelion Panel')).toBeInTheDocument()
    expect(screen.getByText('Update available: v0.9.0')).toBeInTheDocument()
    const matrixTable = screen.getByRole('table', { name: 'Daemon fleet version matrix' })
    expect(within(matrixTable).getByText('EU-West-01')).toBeInTheDocument()
    expect(within(matrixTable).getByText('US-East-01')).toBeInTheDocument()

    // Offline node update button is disabled
    const offlineRow = within(matrixTable).getByText('US-East-01').closest('tr')!
    expect(within(offlineRow).getByRole('button', { name: 'Update Daemon' })).toBeDisabled()

    // Open Panel update confirmation dialog -> dry-run preview -> confirm
    fireEvent.click(screen.getByRole('button', { name: /Update Panel/i }))
    expect(await screen.findByText('Update Aelion Panel')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Dry-Run Preview' }))
    expect(await screen.findByText('Verified signature for v0.9.0')).toBeInTheDocument()
    expect(apiMocks.post).toHaveBeenCalledWith('/api/system/update', {
      channel: 'stable',
      dryRun: true,
    })

    fireEvent.click(screen.getByRole('button', { name: 'Confirm Update' }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/system/update', {
        channel: 'stable',
        dryRun: false,
      })
      expect(toastMocks.success).toHaveBeenCalledWith('Panel restart initiated')
    })

    // Open Daemon update dialog -> dry-run -> toggle drainFirst -> confirm
    const onlineRow = within(matrixTable).getByText('EU-West-01').closest('tr')!
    fireEvent.click(within(onlineRow).getByRole('button', { name: 'Update Daemon' }))
    expect(await screen.findByText('Update Daemon: EU-West-01')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Dry-Run Check' }))
    expect(await screen.findByText('Daemon v0.9.0 ready')).toBeInTheDocument()

    fireEvent.click(screen.getByLabelText(/Drain node before updating/i))
    fireEvent.click(screen.getByRole('button', { name: 'Start Daemon Update' }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/nodes/node-1/update', {
        channel: 'stable',
        drainFirst: false,
        dryRun: false,
      })
      expect(toastMocks.success).toHaveBeenCalledWith('Daemon update dispatched')
    })

    // Exercise Check Now + error toasts
    fireEvent.click(screen.getByRole('button', { name: /Check Now/i }))
    apiMocks.post.mockRejectedValueOnce(new Error('panel update fail'))
    fireEvent.click(screen.getByRole('button', { name: /Update Panel/i }))
    fireEvent.click(screen.getByRole('button', { name: 'Confirm Update' }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to run panel update')
    })
  })

  it('renders up-to-date panel and empty daemon matrix cleanly', async () => {
    apiMocks.get.mockResolvedValue({
      data: {
        data: {
          channel: 'stable',
          currentVersion: '0.9.0',
          latestVersion: '0.9.0',
          updateAvailable: false,
          nodes: [],
        },
      },
    })
    renderWithProviders(<UpdatesTab enabled canTriggerUpdate={false} />, {
      queryClient: createFastQueryClient(),
    })
    expect(await screen.findByText('Up to date')).toBeInTheDocument()
    expect(screen.getByText('No daemon version data available')).toBeInTheDocument()
  })
})

describe('F7 & R3 — Plugin Updates, Pinning, Rollback, Scope & Drift Inventory', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
  })

  it('converts PluginScope drafts & summaries and submits PUT /api/plugins/aelion/{id}/scope', async () => {
    expect(formatPluginScopeSummary({ mode: 'global' })).toBe('Global')
    expect(formatPluginScopeSummary({ mode: 'manual' })).toBe('Manual')
    expect(
      formatPluginScopeSummary({ mode: 'scoped', groupTypes: ['LOBBY'], tags: ['hub'] }),
    ).toBe('Scoped (LOBBY · tags: hub)')

    const draft = scopeToDraft({
      mode: 'scoped',
      groupTypes: ['lobby'],
      groupIds: ['grp-1'],
      tags: ['hub'],
      excludeGroupIds: ['grp-dev'],
      excludeTags: ['no-signs'],
    })
    expect(draftToScope(draft)).toEqual({
      mode: 'scoped',
      groupTypes: ['LOBBY'],
      groupIds: ['grp-1'],
      tags: ['hub'],
      excludeGroupIds: ['grp-dev'],
      excludeTags: ['no-signs'],
    })

    apiMocks.put.mockResolvedValue({ data: { success: true } })
    const onOpenChange = vi.fn()
    renderWithProviders(
      <PluginScopeDialog
        open
        onOpenChange={onOpenChange}
        packageId="signs"
        packageName="Aelion Signs"
        initialScope={{ mode: 'scoped', groupTypes: ['LOBBY'] }}
      />,
      { queryClient: createFastQueryClient() },
    )

    expect(screen.getByText('Edit Plugin Scope: Aelion Signs')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Global/i }))
    fireEvent.click(screen.getByRole('button', { name: /Manual/i }))
    fireEvent.click(screen.getByRole('button', { name: /Scoped/i }))
    fireEvent.change(screen.getByLabelText(/Include Group IDs/i), { target: { value: 'grp-1' } })
    fireEvent.change(screen.getByLabelText(/Include Tags/i), { target: { value: 'hub, spawn' } })
    fireEvent.change(screen.getByLabelText(/Exclude Group IDs/i), { target: { value: 'grp-x' } })
    fireEvent.change(screen.getByLabelText(/Exclude Tags/i), { target: { value: 'dev' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save Scope' }))

    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/plugins/aelion/signs/scope', {
        mode: 'scoped',
        groupTypes: ['LOBBY'],
        groupIds: ['grp-1'],
        tags: ['hub', 'spawn'],
        excludeGroupIds: ['grp-x'],
        excludeTags: ['dev'],
      })
      expect(onOpenChange).toHaveBeenCalledWith(false)
    })
  })

  it('renders PluginInventorySection drift highlights and filters drifted JARs', async () => {
    apiMocks.get.mockResolvedValue({
      data: {
        data: {
          servers: [
            {
              serverId: 'srv-1',
              serverName: 'Lobby-01',
              nodeId: 'node-1',
              plugins: [
                {
                  filename: 'aero-paper-0.7.0.jar',
                  name: 'AelionAero',
                  version: '0.7.0',
                  expectedVersion: '0.8.0',
                  sizeBytes: 250000,
                  drifted: true,
                },
                {
                  filename: 'signs-0.3.0.jar',
                  name: 'AelionSigns',
                  version: '0.3.0',
                  expectedVersion: '0.3.0',
                  sizeBytes: 102400,
                  drifted: false,
                },
              ],
            },
          ],
        },
      },
    })

    renderWithProviders(<PluginInventorySection enabled />, {
      queryClient: createFastQueryClient(),
    })

    expect(await screen.findByText('1 drifted')).toBeInTheDocument()
    const invTable = screen.getByRole('table', { name: 'Fleet plugin JAR inventory' })
    expect(within(invTable).getByText('AelionAero')).toBeInTheDocument()
    expect(within(invTable).getByText('AelionSigns')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Drifted only' }))
    expect(within(invTable).getByText('AelionAero')).toBeInTheDocument()
    expect(within(invTable).queryByText('AelionSigns')).not.toBeInTheDocument()
  })

  it('triggers Check for Updates, Pin Version, 1-Click Rollback, and Custom Source Rollback', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/plugins/aelion') {
        return {
          data: {
            data: {
              packages: [
                {
                  id: 'aero',
                  displayName: 'Aelion Aero',
                  description: 'Core bridge',
                  role: 'required',
                  availability: 'available',
                  defaultGithubRepo: 'Aelion-Solutions/aelion-aero',
                  softwares: ['PAPER'],
                  artifacts: [],
                  scope: { mode: 'global' },
                  status: {
                    enabled: true,
                    pinnedVersion: '0.7.0',
                    tracking: 'pinned',
                    selectedVersion: '0.7.0',
                    latestRemoteVersion: '0.8.0',
                    githubRepo: 'Aelion-Solutions/aelion-aero',
                    tokenConfigured: true,
                    cachePath: 'data/aero-plugins/aero',
                    cachedVersions: ['0.7.0', '0.6.5'],
                    cachedVersionSummaries: [
                      { version: '0.7.0', jarCount: 1, totalBytes: 100000, modifiedAt: null },
                      { version: '0.6.5', jarCount: 1, totalBytes: 98000, modifiedAt: null },
                    ],
                    remoteError: null,
                  },
                },
              ],
              aero: null,
            },
          },
        }
      }
      if (url === '/api/settings/category/aero') {
        return { data: { data: { 'plugins.enabled': true } } }
      }
      if (url === '/api/plugins/custom') {
        return {
          data: {
            data: {
              sources: [
                {
                  id: 'my-plugin',
                  displayName: 'My Plugin',
                  provider: 'github',
                  githubRepo: 'org/my-plugin',
                  softwares: ['PAPER'],
                  enabled: true,
                  autoInstall: true,
                  scope: { mode: 'scoped', groupTypes: ['GAME'] },
                },
              ],
            },
          },
        }
      }
      if (url === '/api/plugins/inventory') {
        return { data: { data: { servers: [] } } }
      }
      return { data: { data: {} } }
    })

    apiMocks.post.mockImplementation(async (url: string) => {
      if (url === '/api/plugins/check-updates') {
        return { data: { data: { checked: 2, updatesAvailable: 1 } } }
      }
      if (url.endsWith('/rollback')) {
        return { data: { data: { rolledBackTo: '0.6.5' } } }
      }
      return { data: { data: {} } }
    })
    apiMocks.put.mockResolvedValue({ data: { success: true } })

    renderWithProviders(<PluginsTab enabled />, { queryClient: createFastQueryClient() })

    // Check for Updates & verify labeled Actions header in catalog table
    fireEvent.click(await screen.findByRole('button', { name: /Check for Updates/i }))
    const catalogTable = screen.getByRole('table', { name: 'Aelion plugin catalog' })
    expect(within(catalogTable).getByRole('columnheader', { name: 'Actions' })).toBeInTheDocument()
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/plugins/check-updates')
      expect(toastMocks.success).toHaveBeenCalledWith(
        'Update check complete: 1 update(s) available',
      )
    })

    // Pin Version dialog -> pick cached v0.6.5 -> Save Pin
    fireEvent.click(within(catalogTable).getByRole('button', { name: 'Pin Aelion Aero' }))
    const pinDialog = await screen.findByRole('dialog')
    fireEvent.click(within(pinDialog).getByRole('button', { name: 'v0.6.5' }))
    fireEvent.click(within(pinDialog).getByRole('button', { name: 'Save Pin' }))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/plugins/aelion/aero/pin', {
        version: '0.6.5',
      })
    })

    // Rollback dialog -> Confirm Rollback with rolloutAffectedGroups: true
    fireEvent.click(within(catalogTable).getByRole('button', { name: 'Rollback Aelion Aero' }))
    const rbDialog = await screen.findByRole('alertdialog')
    fireEvent.click(within(rbDialog).getByRole('button', { name: 'Confirm Rollback' }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/plugins/aero/rollback', {
        rolloutAffectedGroups: true,
      })
      expect(toastMocks.success).toHaveBeenCalledWith('Rolled back plugin to v0.6.5')
    })

    // Custom source rollback button
    const customTable = screen.getByRole('table', { name: 'Custom plugin sources' })
    const customRbBtn = within(customTable).getByRole('button', { name: 'Rollback My Plugin' })
    fireEvent.click(customRbBtn)
    const customRbDialog = await screen.findByRole('alertdialog')
    fireEvent.click(within(customRbDialog).getByRole('button', { name: 'Confirm Rollback' }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/plugins/my-plugin/rollback', {
        rolloutAffectedGroups: true,
      })
    })
  })

  it('shows scope summary on custom sources', async () => {
    apiMocks.get.mockResolvedValue({
      data: {
        data: {
          sources: [
            {
              id: 'scoped-src',
              displayName: 'Scoped Plugin',
              provider: 'github',
              githubRepo: 'org/scoped',
              softwares: ['PAPER'],
              enabled: true,
              autoInstall: true,
              scope: { mode: 'scoped', groupTypes: ['LOBBY'] },
            },
          ],
        },
      },
    })

    renderWithProviders(<CustomSourcesSection enabled />, {
      queryClient: createFastQueryClient(),
    })
    const customTable = await screen.findByRole('table', { name: 'Custom plugin sources' })
    expect(within(customTable).getByText('Scoped (LOBBY)')).toBeInTheDocument()
  })
})
