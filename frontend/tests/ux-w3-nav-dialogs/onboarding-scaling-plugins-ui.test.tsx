import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen, waitFor, within } from '@testing-library/react'
import type { RestServerGroup } from '@aelion/shared'
import type { PanelSubscriptionCallbacks, PanelSubscriptionOptions } from '@/lib/rpc'
import { CreateNodeDialog } from '@/components/dialogs/create-node-dialog'
import { NodeAuthDialog } from '@/components/dialogs/node-auth-dialog'
import { CreateGroupDialog, buildAutoScalingSummary } from '@/components/dialogs/create-group-dialog'
import { EditGroupDialog } from '@/components/dialogs/edit-group-dialog'
import { QueryClient } from '@tanstack/react-query'
import {
  CustomSourcesSection,
  getProviderLabel,
  normalizeProvider,
  validateCustomSourceForm,
} from '@/app/(dashboard)/admin/_components/custom-sources-section'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { clickTab, installRadixDomMocks } from '../w2-dialogs/helpers'

const rpcCapture = vi.hoisted(() => ({
  lastOptions: null as PanelSubscriptionOptions | null,
  lastCallbacks: null as PanelSubscriptionCallbacks | null,
}))

vi.mock('@/lib/rpc', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/rpc')>()
  return {
    ...actual,
    usePanelSubscription: (
      options: PanelSubscriptionOptions,
      callbacks: PanelSubscriptionCallbacks,
    ) => {
      rpcCapture.lastOptions = options
      rpcCapture.lastCallbacks = callbacks
    },
  }
})

describe('Live Node Onboarding Status (CreateNodeDialog & NodeAuthDialog)', () => {
  const { apiMocks, navigationMocks } = getTestMocks()

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
    rpcCapture.lastOptions = null
    rpcCapture.lastCallbacks = null
  })

  it('tracks Waiting -> Registered -> Registered & Connected with hardware + Go to Node CTA in CreateNodeDialog', async () => {
    apiMocks.post
      .mockResolvedValueOnce({
        data: { data: { id: 'node-live-1', name: 'Live-Edge', hostname: 'edge.example.com' } },
      })
      .mockResolvedValueOnce({
        data: { data: { token: 'reg-tok-live', expiresAt: '2026-12-30T00:00:00.000Z' } },
      })

    const onOpenChange = vi.fn()
    renderWithProviders(<CreateNodeDialog open onOpenChange={onOpenChange} />)

    fireEvent.change(screen.getByLabelText(/Node Name/i), { target: { value: 'Live-Edge' } })
    fireEvent.change(screen.getByLabelText(/Hostname \/ IP/i), {
      target: { value: 'edge.example.com' },
    })
    fireEvent.click(screen.getByRole('button', { name: /Create & Continue/i }))

    expect(await screen.findByText('Waiting for daemon connection...')).toBeInTheDocument()
    expect(rpcCapture.lastOptions).toEqual({ nodeIds: ['node-live-1'], enabled: true })

    // Node registers
    act(() => {
      rpcCapture.lastCallbacks?.onNodeRegistered?.({ nodeId: 'node-live-1' })
    })
    expect(
      screen.getByText('Registered — waiting for daemon connection...'),
    ).toBeInTheDocument()

    // Node connects and reports hardware
    act(() => {
      rpcCapture.lastCallbacks?.onNodeConnected?.('node-live-1')
      rpcCapture.lastCallbacks?.onNodeUpdated?.({
        id: 'node-live-1',
        isRegistered: true,
        isConnected: true,
        hardware: { cpu: { cores: 16 }, memory: { total: 32768 } },
      } as never)
      rpcCapture.lastCallbacks?.onNodeHardware?.()
    })

    expect(screen.getByText('Registered & Connected!')).toBeInTheDocument()
    expect(screen.getByText(/Detected: 16 CPU cores · 32\.0 GB RAM/i)).toBeInTheDocument()

    // Go to Node CTA navigates and closes dialog
    fireEvent.click(screen.getByRole('button', { name: /Go to Node/i }))
    expect(onOpenChange).toHaveBeenCalledWith(false)
    expect(navigationMocks.push).toHaveBeenCalledWith('/nodes/node-live-1')

    // Heartbeat & disconnect events + cache fallback
    act(() => {
      rpcCapture.lastCallbacks?.onNodeHeartbeat?.({
        nodeId: 'node-live-1',
        resources: { cpu: 1, memory: 4096 },
      } as never)
      rpcCapture.lastCallbacks?.onNodeDisconnected?.('node-live-1')
    })
    expect(
      screen.getByText('Registered — waiting for daemon connection...'),
    ).toBeInTheDocument()
  })

  it('tracks live onboarding connection inside NodeAuthDialog Register tab and handles all RPC callbacks', async () => {
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    queryClient.setQueryData(['node', 'node-auth-1'], {
      id: 'node-auth-1',
      hardware: { cpu: { cores: 4 }, memory: { total: 8192 } },
    })
    apiMocks.get.mockResolvedValue({
      data: {
        data: {
          nodeId: 'node-auth-1',
          nodeName: 'Edge-Auth',
          isRegistered: false,
          keyFingerprint: null,
          keyCreatedAt: null,
          keyRotationDue: null,
          keyRotationOverdue: false,
          lastAuthAt: null,
          authFailures: 0,
          isLocked: false,
          lockedUntil: null,
          hasPendingToken: false,
          tokenExpiresAt: null,
        },
      },
    })
    apiMocks.post.mockResolvedValueOnce({
      data: { data: { token: 'auth-tok-1', expiresAt: '2026-12-30T00:00:00.000Z' } },
    })

    const onOpenChange = vi.fn()
    renderWithProviders(
      <NodeAuthDialog
        node={{ id: 'node-auth-1', name: 'Edge-Auth', hostname: 'edge-auth.example.com' }}
        open
        onOpenChange={onOpenChange}
      />,
      { queryClient },
    )

    expect(await screen.findByText('Not Registered')).toBeInTheDocument()
    clickTab(/^Register$/i)
    fireEvent.click(await screen.findByRole('button', { name: /Generate Registration Token/i }))

    expect(await screen.findByText('Waiting for daemon connection...')).toBeInTheDocument()

    // Ignore unrelated node events
    act(() => {
      rpcCapture.lastCallbacks?.onNodeRegistered?.({ nodeId: 'other-node' })
      rpcCapture.lastCallbacks?.onNodeConnected?.('other-node')
      rpcCapture.lastCallbacks?.onNodeDisconnected?.('other-node')
      rpcCapture.lastCallbacks?.onNodeUpdated?.({ id: 'other-node', isConnected: true } as never)
      rpcCapture.lastCallbacks?.onNodeHeartbeat?.({ nodeId: 'other-node' } as never)
    })
    expect(screen.getByText('Waiting for daemon connection...')).toBeInTheDocument()

    // Matching node registers -> connects -> hardware/updated/heartbeat
    act(() => {
      rpcCapture.lastCallbacks?.onNodeRegistered?.({ nodeId: 'node-auth-1' })
    })
    expect(
      screen.getByText('Registered — waiting for daemon connection...'),
    ).toBeInTheDocument()

    act(() => {
      rpcCapture.lastCallbacks?.onNodeConnected?.('node-auth-1')
      rpcCapture.lastCallbacks?.onNodeHardware?.()
      rpcCapture.lastCallbacks?.onNodeUpdated?.({
        id: 'node-auth-1',
        isRegistered: true,
        isConnected: true,
        hardware: { cpu: { cores: 8 }, memory: { total: 16384 } },
      } as never)
      rpcCapture.lastCallbacks?.onNodeHeartbeat?.({
        nodeId: 'node-auth-1',
        hardware: { cpu: { cores: 8 }, memory: { total: 16384 } },
      } as never)
    })

    expect(screen.getByText('Registered & Connected!')).toBeInTheDocument()
    expect(screen.getByText(/Detected: 8 CPU cores · 16\.0 GB RAM/i)).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Go to Node/i }))
    expect(onOpenChange).toHaveBeenCalledWith(false)
    expect(navigationMocks.push).toHaveBeenCalledWith('/nodes/node-auth-1')

    act(() => {
      rpcCapture.lastCallbacks?.onNodeDisconnected?.('node-auth-1')
    })
    expect(
      screen.getByText('Registered — waiting for daemon connection...'),
    ).toBeInTheDocument()
  })
})

describe('Tabbed Auto-Scaling Rule Builder & Plain-English Summary', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/templates') {
        return { data: { data: [{ id: 'tpl-1', name: 'Paper Lobby' }] } }
      }
      return { data: { data: [] } }
    })
  })

  it('builds plain-English summaries for disabled, active, paused, equal min/max, and minNonEmpty rules', () => {
    expect(
      buildAutoScalingSummary({
        enabled: false,
        minInstances: 1,
        maxInstances: 5,
        minNonEmpty: 0,
        scaleUpThreshold: 75,
        scaleDownThreshold: 25,
        evaluationPeriod: 60,
        cooldownPeriod: 60,
        scaleUpIncrement: 1,
        scaleDownIncrement: 1,
      }),
    ).toContain('Auto-scaling is off')

    expect(
      buildAutoScalingSummary({
        enabled: true,
        minInstances: 1,
        maxInstances: 5,
        minNonEmpty: 0,
        scaleUpThreshold: 75,
        scaleDownThreshold: 25,
        evaluationPeriod: 60,
        cooldownPeriod: 60,
        scaleUpIncrement: 1,
        scaleDownIncrement: 1,
      }),
    ).toBe(
      'Maintains 1–5 instances; adds 1 when player utilization exceeds 75% for 60s; scales down by 1 below 25% with 60s cooldown.',
    )

    expect(
      buildAutoScalingSummary({
        enabled: true,
        active: false,
        minInstances: 1,
        maxInstances: 1,
        minNonEmpty: 1,
        scaleUpThreshold: 80,
        scaleDownThreshold: 20,
        evaluationPeriod: 45,
        cooldownPeriod: 90,
        scaleUpIncrement: 2,
        scaleDownIncrement: 1,
      }),
    ).toBe(
      'Paused — Maintains 1 instance; adds 2 when player utilization exceeds 80% for 45s; scales down by 1 below 20% with 90s cooldown. Keeps at least 1 server with active players.',
    )
  })

  it('renders 3 tabs and live plain-English summary in CreateGroupDialog and EditGroupDialog with validation', async () => {
    const { unmount } = renderWithProviders(
      <CreateGroupDialog open onOpenChange={vi.fn()} />,
    )

    expect(screen.getByRole('tab', { name: /General & Template/i })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: /Resources & Placement/i })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: /Auto-Scaling/i })).toBeInTheDocument()

    clickTab(/Auto-Scaling/i)
    expect(screen.getByTestId('autoscaling-summary')).toHaveTextContent('Auto-scaling is off')

    fireEvent.click(screen.getByLabelText(/Scaling off/i))
    expect(screen.getByTestId('autoscaling-summary')).toHaveTextContent(
      'Maintains 1–5 instances; adds 1 when player utilization exceeds 75% for 60s; scales down by 1 below 25% with 60s cooldown.',
    )

    // Invalid min > max displays error summary & disables submit
    fireEvent.change(screen.getByLabelText(/Min Instances/i), { target: { value: '9' } })
    expect(screen.getByTestId('autoscaling-summary')).toHaveTextContent(
      'Fix the validation errors below before saving auto-scaling rules.',
    )

    // Switch across Resources & Placement and General & Template tabs
    clickTab(/Resources & Placement/i)
    expect(screen.getByText('Server Configuration')).toBeInTheDocument()
    clickTab(/General & Template/i)
    expect(screen.getByLabelText(/Group Name/i)).toBeInTheDocument()
    unmount()

    // EditGroupDialog shows tabs, live paused/active summary, and validation errors
    const group: RestServerGroup = {
      id: 'grp-edit',
      name: 'Minigames',
      type: 'minigame',
      templateId: 'tpl-1',
      status: 'paused',
      scaling: {
        enabled: true,
        minInstances: 2,
        maxInstances: 6,
        minNonEmpty: 1,
        scaleUpThreshold: 80,
        scaleDownThreshold: 20,
        evaluationPeriod: 45,
        cooldownPeriod: 90,
        scaleUpIncrement: 1,
        scaleDownIncrement: 1,
      },
      serverConfig: { memory: 2048, cores: 1, maxPlayers: 30 },
    }
    renderWithProviders(<EditGroupDialog group={group} open onOpenChange={vi.fn()} />)
    clickTab(/Resources & Placement/i)
    expect(screen.getByText('Server Configuration')).toBeInTheDocument()
    clickTab(/Auto-Scaling/i)
    expect(screen.getByTestId('autoscaling-summary')).toHaveTextContent(
      'Paused — Maintains 2–6 instances; adds 1 when player utilization exceeds 80% for 45s; scales down by 1 below 20% with 90s cooldown. Keeps at least 1 server with active players.',
    )

    fireEvent.change(screen.getByLabelText(/Scale Down Threshold/i), { target: { value: '90' } })
    expect(
      screen.getByText(/Scale down threshold must be lower than scale up threshold/i),
    ).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /Save Changes/i })).toBeDisabled()

    // Clearing numeric inputs in EditGroupDialog falls back safely without NaN
    fireEvent.change(screen.getByLabelText(/Min Instances/i), { target: { value: '' } })
    fireEvent.change(screen.getByLabelText(/Max Instances/i), { target: { value: '' } })
    expect(screen.getByLabelText(/Min Instances/i)).toHaveValue(0)
    expect(screen.getByLabelText(/Max Instances/i)).toHaveValue(1)
  })
})

describe('Custom Plugin Providers UI (GitHub, Forgejo/Gitea, Maven/Reposilite)', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
  })

  it('normalizes provider labels and lists existing sources with provider badges, prefetch, edit, and delete', async () => {
    expect(normalizeProvider(undefined)).toBe('github')
    expect(getProviderLabel('forgejo')).toBe('Forgejo / Gitea')
    expect(getProviderLabel('maven')).toBe('Maven / Reposilite')

    apiMocks.get.mockResolvedValue({
      data: {
        data: {
          sources: [
            {
              id: 'gh-plugin',
              displayName: 'GH Plugin',
              provider: 'github',
              githubRepo: 'example-org/gh-plugin',
              assetPrefixes: { PAPER: 'gh-plugin-' },
              softwares: ['PAPER'],
              tokenEnv: 'GH_PLUGIN_TOKEN',
              tokenConfigured: true,
              enabled: true,
              autoInstall: true,
            },
            {
              id: 'fj-plugin',
              displayName: 'Forgejo Plugin',
              provider: 'forgejo',
              baseUrl: 'https://git.example.com',
              repo: 'team/fj-plugin',
              assetPrefixes: { VELOCITY: 'fj-vel-' },
              softwares: ['VELOCITY'],
              pinnedVersion: '1.4.0',
              tokenConfigured: false,
              enabled: true,
              autoInstall: false,
            },
            {
              id: 'mv-plugin',
              displayName: 'Maven Plugin',
              provider: 'maven',
              mavenRepoUrl: 'https://repo.example.com/releases',
              groupId: 'com.example.mc',
              artifacts: { PAPER: 'maven-plugin' },
              classifier: 'shaded',
              softwares: ['PAPER'],
              usernameConfigured: true,
              tokenConfigured: true,
              enabled: false,
              autoInstall: false,
            },
          ],
        },
      },
    })

    apiMocks.post.mockResolvedValueOnce({
      data: { data: { sourceId: 'gh-plugin', results: [{ software: 'PAPER', success: true }] } },
    })
    apiMocks.put.mockResolvedValueOnce({ data: { data: { source: { id: 'mv-plugin' } } } })
    apiMocks.delete.mockResolvedValueOnce({ data: { success: true } })

    renderWithProviders(<CustomSourcesSection enabled />)

    const customTable = await screen.findByRole('table', { name: 'Custom plugin sources' })
    expect(within(customTable).getByText('GH Plugin')).toBeInTheDocument()
    expect(within(customTable).getByText('GitHub Releases')).toBeInTheDocument()
    expect(within(customTable).getByText('Forgejo / Gitea')).toBeInTheDocument()
    expect(within(customTable).getByText('Maven / Reposilite')).toBeInTheDocument()
    expect(within(customTable).getByText('https://git.example.com · team/fj-plugin')).toBeInTheDocument()
    expect(within(customTable).getByText('https://repo.example.com/releases · com.example.mc')).toBeInTheDocument()

    // Prefetch enabled source
    const ghRow = within(customTable).getByText('GH Plugin').closest('tr')!
    fireEvent.click(within(ghRow).getByRole('button', { name: 'Prefetch' }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/plugins/custom/gh-plugin/prefetch')
      expect(toastMocks.success).toHaveBeenCalledWith('Custom plugin artifacts prefetched')
    })

    // Edit Maven source & clear saved inline token/username
    fireEvent.click(within(customTable).getByRole('button', { name: 'Edit Maven Plugin' }))
    expect(await screen.findByText('Edit Custom Plugin Source')).toBeInTheDocument()
    fireEvent.click(screen.getByLabelText(/Clear saved inline username/i))
    fireEvent.click(screen.getByLabelText(/Clear saved inline token/i))
    fireEvent.click(screen.getByRole('button', { name: 'Save Source' }))

    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith(
        '/api/plugins/custom/mv-plugin',
        expect.objectContaining({
          id: 'mv-plugin',
          provider: 'maven',
          mavenRepoUrl: 'https://repo.example.com/releases',
          groupId: 'com.example.mc',
          artifacts: { PAPER: 'maven-plugin' },
          classifier: 'shaded',
          clearToken: true,
          clearUsername: true,
        }),
      )
      expect(toastMocks.success).toHaveBeenCalledWith('Custom plugin source updated')
    })

    // Delete Forgejo source via ConfirmModal
    fireEvent.click(within(customTable).getByRole('button', { name: 'Delete Forgejo Plugin' }))
    const confirmDialog = await screen.findByRole('alertdialog')
    fireEvent.click(within(confirmDialog).getByRole('button', { name: 'Delete' }))

    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/plugins/custom/fj-plugin')
      expect(toastMocks.success).toHaveBeenCalledWith('Custom plugin source deleted')
    })
  })

  it('validates and creates GitHub, Forgejo/Gitea, and Maven/Reposilite custom sources', async () => {
    apiMocks.get.mockResolvedValue({ data: { data: { sources: [] } } })
    apiMocks.post.mockResolvedValue({ data: { data: { source: { id: 'created' } } } })

    renderWithProviders(<CustomSourcesSection enabled />)
    expect(await screen.findByText('No custom plugin sources')).toBeInTheDocument()

    // 1. Open dialog and trigger validation errors
    fireEvent.click(screen.getByRole('button', { name: /Add source/i }))
    fireEvent.click(screen.getByRole('button', { name: 'Add Source' }))
    expect(screen.getByRole('alert')).toHaveTextContent(/Source ID must be lowercase/i)

    // Switch to Forgejo / Gitea and submit valid source
    fireEvent.click(screen.getByRole('button', { name: 'Forgejo / Gitea' }))
    fireEvent.change(screen.getByLabelText('Source ID'), { target: { value: 'custom-fj' } })
    fireEvent.change(screen.getByLabelText('Display Name'), { target: { value: 'Custom FJ' } })
    fireEvent.change(screen.getByLabelText('Forgejo / Gitea Base URL'), {
      target: { value: 'https://code.example.org' },
    })
    fireEvent.change(screen.getByLabelText('Repository'), { target: { value: 'org/my-plugin' } })
    fireEvent.change(screen.getByLabelText('Asset prefix 1'), { target: { value: 'my-plugin-' } })
    fireEvent.change(screen.getByLabelText('Token Env Variable (Optional)'), {
      target: { value: 'FORGEJO_PLUGIN_TOKEN' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Add Source' }))

    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith(
        '/api/plugins/custom',
        expect.objectContaining({
          id: 'custom-fj',
          displayName: 'Custom FJ',
          provider: 'forgejo',
          baseUrl: 'https://code.example.org',
          repo: 'org/my-plugin',
          assetPrefixes: { PAPER: 'my-plugin-' },
          softwares: ['PAPER'],
          tokenEnv: 'FORGEJO_PLUGIN_TOKEN',
          enabled: true,
          autoInstall: false,
        }),
      )
    })

    // 2. Open dialog, switch to Maven / Reposilite, test bad usernameEnv validation, then succeed
    fireEvent.click(screen.getByRole('button', { name: /Add source/i }))
    fireEvent.click(screen.getByRole('button', { name: 'Maven / Reposilite' }))
    fireEvent.change(screen.getByLabelText('Source ID'), { target: { value: 'custom-mvn' } })
    fireEvent.change(screen.getByLabelText('Display Name'), { target: { value: 'Custom Maven' } })
    fireEvent.change(screen.getByLabelText('Maven / Reposilite URL'), {
      target: { value: 'https://repo.example.org/releases' },
    })
    fireEvent.change(screen.getByLabelText('Group ID'), { target: { value: 'org.example.mc' } })
    fireEvent.change(screen.getByLabelText('Classifier (Optional)'), { target: { value: 'all' } })
    fireEvent.change(screen.getByLabelText('Artifact ID 1'), { target: { value: 'core-paper' } })
    fireEvent.change(screen.getByLabelText('Username Env Variable (Optional)'), {
      target: { value: 'BAD_ENV' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Add Source' }))
    expect(screen.getByRole('alert')).toHaveTextContent(/ending in _USER or _USERNAME/i)

    fireEvent.change(screen.getByLabelText('Username Env Variable (Optional)'), {
      target: { value: 'REPOSILITE_USER' },
    })
    fireEvent.change(screen.getByLabelText('Token Env Variable (Optional)'), {
      target: { value: 'REPOSILITE_TOKEN' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Add Source' }))

    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith(
        '/api/plugins/custom',
        expect.objectContaining({
          id: 'custom-mvn',
          provider: 'maven',
          mavenRepoUrl: 'https://repo.example.org/releases',
          groupId: 'org.example.mc',
          artifacts: { PAPER: 'core-paper' },
          classifier: 'all',
          usernameEnv: 'REPOSILITE_USER',
          tokenEnv: 'REPOSILITE_TOKEN',
        }),
      )
    })

    // 3. Exercise GitHub creation with add/remove mapping rows, inline token, toggles, pinned version, and error paths
    fireEvent.click(screen.getByRole('button', { name: /Add source/i }))
    fireEvent.change(screen.getByLabelText('Source ID'), { target: { value: 'custom-gh' } })
    fireEvent.change(screen.getByLabelText('Display Name'), { target: { value: 'Custom GH' } })
    fireEvent.change(screen.getByLabelText('GitHub Repository'), { target: { value: 'org/gh-repo' } })
    fireEvent.change(screen.getByLabelText('Software 1'), { target: { value: 'PAPER' } })
    fireEvent.change(screen.getByLabelText('Asset prefix 1'), { target: { value: 'gh-paper-' } })
    fireEvent.click(screen.getByRole('button', { name: /Add mapping/i }))
    fireEvent.change(screen.getByLabelText('Software 2'), { target: { value: 'VELOCITY' } })
    fireEvent.change(screen.getByLabelText('Asset prefix 2'), { target: { value: 'gh-vel-' } })
    fireEvent.click(screen.getByRole('button', { name: 'Remove mapping 2' }))
    fireEvent.change(screen.getByLabelText('Pinned Version (Optional)'), { target: { value: 'v2.0.0' } })
    fireEvent.change(screen.getByLabelText('Inline Token (Optional)'), { target: { value: 'example-token-value' } })
    fireEvent.click(screen.getByLabelText('Auto-install'))
    fireEvent.click(screen.getByLabelText('Enabled'))
    fireEvent.click(screen.getByLabelText('Enabled'))

    apiMocks.post.mockRejectedValueOnce(new Error('conflict'))
    fireEvent.click(screen.getByRole('button', { name: 'Add Source' }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to save custom plugin source')
    })

    apiMocks.post.mockResolvedValueOnce({ data: { data: { source: { id: 'custom-gh' } } } })
    fireEvent.click(screen.getByRole('button', { name: 'Add Source' }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith(
        '/api/plugins/custom',
        expect.objectContaining({
          id: 'custom-gh',
          provider: 'github',
          githubRepo: 'org/gh-repo',
          pinnedVersion: '2.0.0',
          token: 'example-token-value',
          autoInstall: true,
        }),
      )
    })

    // 4. Direct validation coverage across all invalid branches
    const baseValid = {
      id: 'valid-id',
      displayName: 'Valid Name',
      provider: 'github' as const,
      githubRepo: 'owner/repo',
      baseUrl: 'https://git.example.com',
      repo: 'owner/repo',
      mavenRepoUrl: 'https://repo.example.com/releases',
      groupId: 'com.example.plugins',
      classifier: '',
      pinnedVersion: '',
      tokenEnv: '',
      token: '',
      clearToken: false,
      usernameEnv: '',
      username: '',
      clearUsername: false,
      mappings: [{ software: 'PAPER', value: 'prefix-' }],
      enabled: true,
      autoInstall: false,
    }
    expect(validateCustomSourceForm({ ...baseValid, displayName: '' })).toContain('Display name')
    expect(validateCustomSourceForm({ ...baseValid, githubRepo: 'bad' })).toContain('owner/repo')
    expect(validateCustomSourceForm({ ...baseValid, provider: 'forgejo', baseUrl: 'not-a-url' })).toContain('base URL')
    expect(validateCustomSourceForm({ ...baseValid, provider: 'forgejo', repo: 'bad' })).toContain('owner/repo')
    expect(validateCustomSourceForm({ ...baseValid, provider: 'maven', mavenRepoUrl: 'ftp://bad' })).toContain('http(s) URL')
    expect(validateCustomSourceForm({ ...baseValid, provider: 'maven', groupId: 'bad..group' })).toContain('Group ID')
    expect(validateCustomSourceForm({ ...baseValid, tokenEnv: 'bad_env' })).toContain('_TOKEN or _PAT')
    expect(validateCustomSourceForm({ ...baseValid, mappings: [{ software: '', value: '' }] })).toContain('asset-prefix')
    expect(validateCustomSourceForm({ ...baseValid, provider: 'maven', mappings: [{ software: '', value: '' }] })).toContain('artifact')
  })

  it('handles custom plugin prefetch partial failures and delete/prefetch API errors', async () => {
    apiMocks.get.mockResolvedValue({
      data: {
        data: {
          sources: [
            {
              id: 'err-src',
              displayName: 'Err Source',
              provider: 'github',
              githubRepo: 'org/err-src',
              assetPrefixes: { PAPER: 'err-' },
              softwares: ['PAPER'],
              enabled: true,
              autoInstall: false,
            },
          ],
        },
      },
    })
    apiMocks.post
      .mockResolvedValueOnce({
        data: { data: { sourceId: 'err-src', results: [{ software: 'PAPER', success: false, error: 'Asset not found' }] } },
      })
      .mockRejectedValueOnce(new Error('network'))
    apiMocks.delete.mockRejectedValueOnce(new Error('delete boom'))

    renderWithProviders(<CustomSourcesSection enabled />)
    const errTable = await screen.findByRole('table', { name: 'Custom plugin sources' })
    const row = within(errTable).getByText('Err Source').closest('tr')!

    // Partial prefetch failure toast
    fireEvent.click(within(row).getByRole('button', { name: 'Prefetch' }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Asset not found')
    })

    // Prefetch network error toast
    fireEvent.click(within(row).getByRole('button', { name: 'Prefetch' }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to prefetch custom plugin')
    })

    // Delete error toast
    fireEvent.click(within(errTable).getByRole('button', { name: 'Delete Err Source' }))
    const dialog = await screen.findByRole('alertdialog')
    fireEvent.click(within(dialog).getByRole('button', { name: 'Delete' }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to delete custom plugin source')
    })
  })
})
