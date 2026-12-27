import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import { JobStatus, ServerStatus, TemplateCategory } from '@aelion/shared'
import GroupsPage from '@/app/(dashboard)/groups/page'
import {
  countUnhealthyGroupMembers,
  formatScaleEventTime,
  formatScalingMetric,
  groupStatusBadgeVariant,
  isGroupCapacityDraining,
  isGroupMemberDisplayUnhealthy,
  normalizeGroupStatus,
  scaleActionLabel,
} from '@/app/(dashboard)/groups/_components/group-helpers'
import TemplatesPage from '@/app/(dashboard)/templates/page'
import { PluginsTab } from '@/app/(dashboard)/admin/_components/plugins-tab'
import { HealthTab } from '@/app/(dashboard)/admin/_components/health-tab'
import { BackupTab } from '@/app/(dashboard)/admin/_components/backup-tab'
import {
  DEFAULT_BRANDING,
  DEFAULT_MAIL,
  DEFAULT_SECURITY,
  DEFAULT_SERVER_DEFAULTS,
} from '@/app/(dashboard)/admin/_components/types'
import { useAuthStore } from '@/stores/auth'
import { useRuntimeSettingsStore } from '@/stores/runtime-settings'
import { useConnectionStore } from '@/stores/connection'
import { useUIPreferencesStore } from '@/stores/ui-preferences'
import { renderWithProviders } from '../utils/render'
import { seedAuthUser } from '../utils/auth'
import { makeServer, testAdmin, testUser } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'
import { createFastQueryClient, ensureRadixDomMocks } from './helpers'

const jobMockState = vi.hoisted(() => ({
  job: null as { id: string; status: JobStatus; progress?: number; error?: string; result?: unknown } | null,
}))

vi.mock('@/hooks/use-job', () => ({
  useJob: () => ({ data: jobMockState.job }),
}))

vi.mock('@/components/providers', () => ({
  useAuthReady: () => ({ isReady: true }),
}))

vi.mock('next/image', () => ({
  default: (props: Record<string, unknown>) => (
    // eslint-disable-next-line @next/next/no-img-element
    <img alt={String(props.alt ?? '')} src={String(props.src ?? '')} />
  ),
}))

import LoginPage from '@/app/login/page'

describe('GroupsPage mutations, GroupCard alerts & group-helpers edge cases', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
    seedAuthUser(testAdmin)
    useUIPreferencesStore.setState({
      groupsViewMode: 'grid',
      groupsStatusFilter: 'all',
      groupsModeFilter: 'all',
    })
  })

  it('covers group-helpers fallback paths', () => {
    expect(formatScalingMetric(undefined)).toBe('utilization')
    expect(formatScalingMetric('player_count')).toBe('player count')
    expect(normalizeGroupStatus(undefined as never)).toBe('paused')
    expect(formatScaleEventTime('not-a-date')).toBe('not-a-date')
    expect(scaleActionLabel('scale_up')).toBe('scale up')
    expect(groupStatusBadgeVariant('scaling')).toBe('secondary')
    expect(groupStatusBadgeVariant('error')).toBe('destructive')
    expect(groupStatusBadgeVariant('paused')).toBe('outline')
    expect(
      isGroupCapacityDraining({
        scaling: { lastScaleEvent: { message: 'Capacity drain in progress' } },
      } as never),
    ).toBe(true)
    expect(
      isGroupCapacityDraining({
        scaling: { lastScaleEvent: { message: 'Capacity drain complete' } },
      } as never),
    ).toBe(false)
    expect(isGroupMemberDisplayUnhealthy({ status: 'restarting', liveStatus: 'stopped' })).toBe(false)
    expect(isGroupMemberDisplayUnhealthy({ status: ServerStatus.CRASHED })).toBe(true)
    expect(
      countUnhealthyGroupMembers(
        [
          { groupId: 'g-1', status: ServerStatus.CRASHED },
          { groupId: 'g-2', status: ServerStatus.CRASHED },
          { groupId: 'g-1', status: ServerStatus.RUNNING },
        ],
        'g-1',
      ),
    ).toBe(1)
  })

  it('pauses scaling, cancels capacity drain, syncs template, and handles empty groups without permission', async () => {
    const richGroups = [
      {
        id: 'grp-1',
        name: 'Lobby Drift',
        description: 'Needs template sync',
        type: 'lobby',
        templateId: 'tpl-1',
        status: 'active',
        mode: 'autoscaled',
        servers: ['srv-1'],
        scaling: {
          enabled: true,
          minInstances: 1,
          maxInstances: 4,
          cooldownPeriod: 120,
          lastScaleEvent: {
            action: 'error',
            message: 'Insufficient capacity',
            at: '2026-06-24T10:00:00.000Z',
            utilization: 92,
            currentInstances: 2,
            desiredInstances: 3,
          },
        },
        template: { id: 'tpl-1', name: 'Lobby Tpl', revision: 3, fileCount: 0 },
        templateDrift: {
          detected: true,
          templateEmpty: true,
          deployedRevision: 2,
          currentRevision: 3,
          rolloutActive: false,
          staleServerCount: 1,
        },
        templateSync: {
          ready: false,
          requiredNodeIds: ['node-1'],
          nodes: [
            { nodeId: 'node-1', nodeName: 'EU-01', status: 'outdated', error: 'Checksum mismatch' },
            { nodeId: 'node-2', nodeName: 'US-01', status: 'syncing', progress: 45 },
          ],
        },
      },
      {
        id: 'grp-2',
        name: 'Draining Pool',
        type: 'game',
        templateId: 'tpl-2',
        status: 'paused',
        mode: 'autoscaled',
        servers: ['srv-2'],
        scaling: {
          enabled: true,
          minInstances: 0,
          maxInstances: 2,
          capacityDrain: { startedAt: '2026-06-24T09:00:00.000Z' },
        },
        template: { id: 'tpl-2', name: 'Game Tpl', revision: 1, fileCount: 2 },
        templateDrift: {
          detected: false,
          rolloutActive: true,
          rolloutMode: 'gradual',
          deployedRevision: 1,
          currentRevision: 1,
          staleServerCount: 1,
        },
      },
    ]

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/groups') return { data: { data: richGroups } }
      if (url === '/api/servers') {
        return {
          data: {
            data: [
              makeServer({ id: 'srv-1', groupId: 'grp-1', status: ServerStatus.RUNNING }),
              makeServer({ id: 'srv-2', groupId: 'grp-2', status: ServerStatus.CRASHED }),
            ],
          },
        }
      }
      return { data: { data: [] } }
    })
    apiMocks.put.mockResolvedValue({ data: { success: true } })
    apiMocks.post.mockResolvedValue({ data: { data: { id: 'grp-2', jobId: 'job-sync-1' } } })

    const { unmount } = renderWithProviders(<GroupsPage />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('Lobby Drift')).toBeInTheDocument()
    expect(screen.getByText('Insufficient capacity')).toBeInTheDocument()
    expect(screen.getByText('Checksum mismatch')).toBeInTheDocument()
    expect(screen.getByText('45%')).toBeInTheDocument()
    expect(screen.getByText(/Template rollout in progress/i)).toBeInTheDocument()

    // Pause scaling
    fireEvent.click(screen.getByRole('button', { name: /Pause/i }))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/groups/grp-1', { status: 'paused' })
      expect(toastMocks.success).toHaveBeenCalledWith('Scaling paused')
    })

    // Sync template to nodes
    fireEvent.click(screen.getByRole('button', { name: /Sync template to nodes/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/templates/tpl-1/sync', { nodeIds: ['node-1'] })
      expect(toastMocks.info).toHaveBeenCalledWith('Template sync started', expect.any(Object))
    })

    // Cancel drain
    fireEvent.click(screen.getByRole('button', { name: /Cancel drain/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/groups/grp-2/drain-capacity/cancel')
      expect(toastMocks.success).toHaveBeenCalledWith('Capacity drain cancelled')
    })

    // Status & mode filter branches + error toasts on mutations
    act(() => {
      useUIPreferencesStore.setState({ groupsStatusFilter: 'paused', groupsModeFilter: 'autoscaled' })
    })
    await waitFor(() => {
      expect(screen.queryByText('Lobby Drift')).not.toBeInTheDocument()
      expect(screen.getByText('Draining Pool')).toBeInTheDocument()
    })
    act(() => {
      useUIPreferencesStore.setState({ groupsStatusFilter: 'all', groupsModeFilter: 'static' })
    })
    expect(await screen.findByText('No groups match your filters')).toBeInTheDocument()
    act(() => {
      useUIPreferencesStore.setState({ groupsStatusFilter: 'all', groupsModeFilter: 'all' })
    })
    expect(await screen.findByText('Lobby Drift')).toBeInTheDocument()

    apiMocks.put.mockRejectedValueOnce(new Error('pause err'))
    fireEvent.click(screen.getByRole('button', { name: /Pause/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to update scaling status')
    })

    apiMocks.post.mockRejectedValueOnce(new Error('sync err'))
    fireEvent.click(screen.getByRole('button', { name: /Sync template to nodes/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to sync template')
    })

    apiMocks.post.mockRejectedValueOnce(new Error('cancel drain err'))
    fireEvent.click(screen.getByRole('button', { name: /Cancel drain/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to cancel capacity drain')
    })
    unmount()

    // Empty state without create permission
    seedAuthUser({ ...testUser, permissions: ['server_groups.read'] })
    apiMocks.get.mockResolvedValue({ data: { data: [] } })
    renderWithProviders(<GroupsPage />, { queryClient: createFastQueryClient() })
    expect(await screen.findByText('No server groups created')).toBeInTheDocument()
    expect(screen.getByText('Contact an Administrator to create groups')).toBeInTheDocument()
  })
})

describe('TemplatesPage sync job lifecycle & PluginsTab/HealthTab/BackupTab edge branches', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    apiMocks.get.mockReset()
    apiMocks.post.mockReset()
    apiMocks.put.mockReset()
    apiMocks.delete.mockReset()
    ensureRadixDomMocks()
    jobMockState.job = null
  })

  it('handles TemplatesPage sync job completion, failure, and error toasts', async () => {
    seedAuthUser(testAdmin)
    const sampleTpl = {
      id: 'tpl-1',
      name: 'Paper Base',
      serverSoftware: 'paper',
      minecraftVersion: '1.21.4',
      category: TemplateCategory.LOBBY,
      allowedNodeIds: [],
      fileCount: 4,
      totalSize: 1024,
      revision: 2,
      defaultConfig: { memory: 2048, maxPlayers: 40 },
      updatedAt: '2026-06-24T10:00:00.000Z',
      nodeSync: [{ nodeId: 'n-1', status: 'outdated' }],
    }
    apiMocks.get.mockResolvedValue({ data: { data: [sampleTpl] } })
    apiMocks.post
      .mockResolvedValueOnce({ data: { data: {} } })
      .mockRejectedValueOnce(new Error('sync err'))
      .mockResolvedValueOnce({ data: { data: { jobId: 'job-tpl-1' } } })

    const { rerender } = renderWithProviders(<TemplatesPage />, {
      queryClient: createFastQueryClient(),
    })

    expect(await screen.findByText('Paper Base')).toBeInTheDocument()

    // Missing jobId -> error toast
    fireEvent.click(screen.getByRole('button', { name: /Sync now/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to queue template sync')
    })

    // Mutation rejection -> error toast
    fireEvent.click(screen.getByRole('button', { name: /Sync now/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to sync template')
    })

    // Start job then complete it
    fireEvent.click(screen.getByRole('button', { name: /Sync now/i }))
    await waitFor(() => {
      expect(toastMocks.info).toHaveBeenCalledWith('Template sync started', expect.any(Object))
    })

    jobMockState.job = { id: 'job-tpl-1', status: JobStatus.COMPLETED, progress: 100 }
    rerender(<TemplatesPage />)
    await waitFor(() => {
      expect(toastMocks.success).toHaveBeenCalledWith('Template sync completed')
    })

    // Start another sync job that FAILS
    apiMocks.post.mockResolvedValueOnce({ data: { data: { jobId: 'job-tpl-2' } } })
    jobMockState.job = null
    fireEvent.click(screen.getByRole('button', { name: /Sync now/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/templates/tpl-1/sync', { syncAll: true })
    })
    jobMockState.job = { id: 'job-tpl-2', status: JobStatus.FAILED, error: 'Disk full' }
    rerender(<TemplatesPage />)
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Disk full')
    })

    // Click synced badge to open sync status dialog, close it, then click Create Template button
    fireEvent.click(screen.getByText('0/1 nodes'))
    fireEvent.keyDown(document.body, { key: 'Escape' })
    fireEvent.click(screen.getByRole('button', { name: /Create Template/i }))
  })

  it('exercises PluginsTab prefetch progress/failure, cache delete/clear, and delivery settings', async () => {
    const catalogData = {
      packages: [
        {
          id: 'aero',
          displayName: 'Aelion Aero',
          description: 'Core bridge plugin',
          role: 'required',
          availability: 'available',
          defaultGithubRepo: 'Aelion-Solutions/aelion-aero',
          softwares: ['paper', 'velocity'],
          artifacts: [],
          status: {
            enabled: true,
            pinnedVersion: '0.2.1',
            tracking: 'pinned',
            selectedVersion: '0.2.1',
            latestRemoteVersion: '0.3.0',
            githubRepo: 'Aelion-Solutions/aelion-aero',
            tokenConfigured: true,
            cachePath: '/var/cache/aero',
            cachedVersions: ['0.2.1', '0.1.9'],
            cachedVersionSummaries: [
              { version: '0.2.1', jarCount: 2, totalBytes: 2_097_152, modifiedAt: null },
              { version: '0.1.9', jarCount: 1, totalBytes: 512, modifiedAt: null },
            ],
            remoteError: 'Rate limited',
          },
        },
        {
          id: 'extra',
          displayName: 'Aelion Extra',
          description: 'Optional add-on',
          role: 'planned',
          availability: 'coming_soon',
          defaultGithubRepo: 'Aelion-Solutions/aelion-extra',
          softwares: [],
          artifacts: [],
          status: null,
        },
      ],
      aero: null,
    }

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/plugins/aelion') return { data: { data: catalogData } }
      if (url === '/api/settings/category/aero') {
        return {
          data: {
            data: {
              'plugins.enabled': true,
              pluginVersion: '0.2.1',
              githubRepo: 'Aelion-Solutions/aelion-aero',
              controlPort: 25580,
              panelInsecureSsl: false,
            },
          },
        }
      }
      return { data: { data: {} } }
    })
    apiMocks.post.mockResolvedValue({ data: { data: { jobId: 'job-pre-1' } } })
    apiMocks.delete
      .mockResolvedValueOnce({ data: { data: { packageId: 'aero', version: '0.1.9', deleted: true } } })
      .mockResolvedValueOnce({
        data: { data: { packageId: 'aero', mode: 'unused', keptVersion: '0.2.1', deletedVersions: ['0.1.9'] } },
      })
    apiMocks.put.mockResolvedValue({ data: { success: true } })

    const { rerender } = renderWithProviders(<PluginsTab enabled />, {
      queryClient: createFastQueryClient(),
    })

    const catalogTable = await screen.findByRole('table', { name: /Aelion plugin catalog/i })
    expect(within(catalogTable).getByText('Aelion Aero')).toBeInTheDocument()
    expect(within(catalogTable).getByText('GitHub: Rate limited')).toBeInTheDocument()
    expect(within(catalogTable).getByText('Coming soon')).toBeInTheDocument()
    const cacheTable = screen.getByRole('table', { name: /Cached plugin versions/i })
    expect(within(cacheTable).getByText('2 MiB')).toBeInTheDocument()
    expect(within(cacheTable).getByText('512 B')).toBeInTheDocument()

    // Prefetch with processing progress then completed with failedCount > 0
    jobMockState.job = {
      id: 'job-pre-1',
      status: JobStatus.PROCESSING,
      progress: 40,
      result: { stage: 'downloading' },
    }
    fireEvent.click(within(catalogTable).getByRole('button', { name: 'Prefetch' }))
    expect(await screen.findByText(/Stage: downloading/i)).toBeInTheDocument()

    jobMockState.job = {
      id: 'job-pre-1',
      status: JobStatus.COMPLETED,
      progress: 100,
      result: { data: { message: 'Partial failure', failedCount: 1 } },
    }
    rerender(<PluginsTab enabled />)
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Partial failure')
    })

    // Delete a cached version via confirm dialog
    const deleteBtns = within(cacheTable).getAllByRole('button', { name: 'Delete' })
    fireEvent.click(deleteBtns[1]!)
    const deleteDialog = await screen.findByRole('alertdialog')
    expect(within(deleteDialog).getByText('Delete cached v0.1.9?')).toBeInTheDocument()
    fireEvent.click(within(deleteDialog).getByRole('button', { name: 'Delete' }))
    await waitFor(() => {
      expect(toastMocks.success).toHaveBeenCalledWith('Deleted cached v0.1.9')
    })

    // Clear unused cache
    fireEvent.click(screen.getByRole('button', { name: 'Clear unused' }))
    const clearDialog = await screen.findByRole('alertdialog')
    expect(within(clearDialog).getByText('Clear unused cache?')).toBeInTheDocument()
    fireEvent.click(within(clearDialog).getByRole('button', { name: 'Clear unused' }))
    await waitFor(() => {
      expect(toastMocks.success).toHaveBeenCalledWith('Cleared 1 unused version(s); kept v0.2.1')
    })

    // Toggle switches, edit inputs, & save settings (success then error)
    fireEvent.click(screen.getByRole('switch', { name: /Auto-install on provision\/start/i }))
    fireEvent.click(screen.getByRole('switch', { name: /Allow insecure panel TLS/i }))
    fireEvent.change(screen.getByLabelText('Pinned version'), { target: { value: '0.3.0' } })
    fireEvent.change(screen.getByLabelText('GitHub repo'), {
      target: { value: 'Aelion-Solutions/aelion-aero' },
    })
    fireEvent.change(screen.getByLabelText('Default control port fallback'), {
      target: { value: '25581' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Save plugin settings' }))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/settings/category/aero', expect.any(Object))
      expect(toastMocks.success).toHaveBeenCalledWith('Plugin settings saved')
    })

    apiMocks.put.mockRejectedValueOnce(new Error('save err'))
    fireEvent.click(screen.getByRole('button', { name: 'Save plugin settings' }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to save plugin settings')
    })

    // Failed prefetch job & mutation error
    apiMocks.post
      .mockResolvedValueOnce({ data: { data: {} } })
      .mockRejectedValueOnce(new Error('prefetch err'))
      .mockResolvedValueOnce({ data: { data: { jobId: 'job-pre-fail' } } })
    jobMockState.job = null
    fireEvent.click(within(catalogTable).getByRole('button', { name: 'Prefetch' }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to queue plugin prefetch')
    })
    fireEvent.click(within(catalogTable).getByRole('button', { name: 'Prefetch' }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to prefetch plugin JARs')
    })
    fireEvent.click(within(catalogTable).getByRole('button', { name: 'Prefetch' }))
    jobMockState.job = { id: 'job-pre-fail', status: JobStatus.FAILED, error: 'GitHub 500' }
    rerender(<PluginsTab enabled />)
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('GitHub 500')
    })
  })

  it('exercises HealthTab empty/server-error branches and BackupTab invalid backup & failure branches', async () => {
    // HealthTab server error response (with response object -> toast error)
    apiMocks.get.mockRejectedValueOnce({ response: { status: 500 } })
    const { unmount } = renderWithProviders(<HealthTab enabled />)
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to fetch health stats')
    })
    unmount()

    // HealthTab empty breakdowns & events
    apiMocks.get.mockResolvedValueOnce({
      data: {
        success: true,
        data: {
          period: '24h',
          summary: {
            totalEvents: 0,
            errorEvents: 0,
            warningEvents: 0,
            uniqueClients: 0,
            serverErrors: 0,
            clientErrors: 0,
            errorRate: 0,
            serverErrorRate: 0,
          },
          statusCodeBreakdown: [],
          topErrorEndpoints: [],
          recentEvents: [],
          hourlyTrend: [],
        },
      },
    })
    const { unmount: unmount2 } = renderWithProviders(<HealthTab enabled />)
    expect(await screen.findByText('No error status codes recorded')).toBeInTheDocument()
    expect(screen.getByText('No endpoint errors recorded')).toBeInTheDocument()
    expect(screen.getByText('No events recorded in this period')).toBeInTheDocument()
    unmount2()

    // BackupTab invalid backup validation, create backup failure, toggle checkboxes & restore failure
    apiMocks.get.mockRejectedValueOnce(new Error('backup fail'))
    apiMocks.post
      .mockResolvedValueOnce({
        data: { data: { valid: false, errors: ['Corrupt schema'] } },
      })
      .mockResolvedValueOnce({
        data: {
          data: {
            valid: true,
            errors: [],
            exportedAt: '2026-06-24T10:00:00.000Z',
            exportedBy: 'admin',
            version: 1,
            counts: { settings: 5, roles: 2, nodes: 1, templates: 2, groups: 2 },
          },
        },
      })
      .mockRejectedValueOnce(new Error('restore err'))
    const { container } = renderWithProviders(
      <BackupTab
        branding={DEFAULT_BRANDING}
        mail={DEFAULT_MAIL}
        security={DEFAULT_SECURITY}
        serverDefaults={DEFAULT_SERVER_DEFAULTS}
        onImport={vi.fn()}
      />,
      { queryClient: createFastQueryClient() },
    )
    fireEvent.click(screen.getByRole('button', { name: /Download Backup/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to create backup')
    })

    const fileInput = container.querySelector('#restore-file') as HTMLInputElement
    const invalidBackup = new File([JSON.stringify({ version: 0 })], 'invalid.aebak')
    Object.defineProperty(invalidBackup, 'text', { value: async () => JSON.stringify({ version: 0 }) })
    fireEvent.change(fileInput, { target: { files: [invalidBackup] } })
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Invalid backup file: Corrupt schema')
    })

    const validBackup = new File([JSON.stringify({ version: 1 })], 'valid.aebak')
    Object.defineProperty(validBackup, 'text', { value: async () => JSON.stringify({ version: 1 }) })
    fireEvent.change(fileInput, { target: { files: [validBackup] } })
    expect(await screen.findByText('Backup Information')).toBeInTheDocument()

    // Toggle all 4 restore option checkboxes and trigger restore error
    fireEvent.click(screen.getByLabelText(/Restore settings/i))
    fireEvent.click(screen.getByLabelText(/Restore custom roles/i))
    fireEvent.click(screen.getByLabelText(/Restore server groups/i))
    fireEvent.click(screen.getByLabelText(/Restore templates/i))
    fireEvent.click(screen.getByRole('button', { name: /Restore Selected Data/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to restore backup')
    })
  })
})

describe('LoginPage extra branches', () => {
  const { apiMocks, toastMocks, navigationMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    document.elementFromPoint = vi.fn(() => null)
    navigationMocks.searchParams = new URLSearchParams()
    useAuthStore.setState({
      user: null,
      accessToken: null,
      sessionId: null,
      accessTokenExpiresAt: null,
      refreshTokenExpiresAt: null,
      isAuthenticated: false,
      isHydrated: true,
      requiresTwoFactorSetup: false,
    })
    useConnectionStore.setState({ status: 'connected', consecutiveFailures: 0, errorMessage: null })
    useRuntimeSettingsStore.setState((state) => ({
      settings: {
        ...state.settings,
        branding: {
          ...DEFAULT_BRANDING,
          siteName: 'Custom Cloud',
          logoUrl: 'https://example.com/logo.png',
        },
      },
    }))
    apiMocks.get.mockResolvedValue({ data: { data: { setupRequired: false } } })
  })

  it('renders custom logo, handles 2FA wrong code + expired token, and redirects authenticated users', async () => {
    apiMocks.post
      .mockResolvedValueOnce({
        data: { data: { requiresTwoFactor: true, twoFactorToken: '2fa-t', user: { username: 'admin' } } },
      })
      .mockRejectedValueOnce({
        response: { data: { error: { code: 'INVALID_CODE', message: 'Wrong TOTP' } } },
      })
      .mockRejectedValueOnce({
        response: { data: { error: { code: '2FA_TOKEN_EXPIRED', message: 'Expired' } } },
      })

    const { unmount } = renderWithProviders(<LoginPage />)
    expect(await screen.findByAltText('Custom Cloud')).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText(/Username or email/i), { target: { value: 'admin' } })
    fireEvent.change(screen.getByLabelText(/^Password$/i), { target: { value: 'Pass123!' } })
    fireEvent.click(screen.getByRole('checkbox'))
    fireEvent.click(screen.getByRole('button', { name: /Sign In/i }))

    await waitFor(() => {
      expect(document.querySelector('input[autocomplete="one-time-code"]')).not.toBeNull()
    })

    const otpInput = document.querySelector('input[autocomplete="one-time-code"]') as HTMLInputElement
    fireEvent.change(otpInput, { target: { value: '111111' } })
    expect(await screen.findByText('Wrong TOTP')).toBeInTheDocument()

    fireEvent.change(otpInput, { target: { value: '222222' } })
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Verification expired. Please sign in again.')
    })
    unmount()

    // Already authenticated redirects immediately
    seedAuthUser(testAdmin)
    navigationMocks.searchParams = new URLSearchParams('redirect=/servers/srv-99')
    renderWithProviders(<LoginPage />)
    await waitFor(() => {
      expect(navigationMocks.replace).toHaveBeenCalledWith('/servers/srv-99')
    })
  })
})
