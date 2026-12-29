import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { getTestMocks } from '../vitest.mocks'
import { renderWithProviders } from '../utils/render'
import { PluginsTab } from '@/app/(dashboard)/admin/_components/plugins-tab'

const { apiMocks, toastMocks } = getTestMocks()

function makeStatus(overrides: Record<string, unknown> = {}) {
  return {
    enabled: true,
    pinnedVersion: '',
    tracking: 'latest' as const,
    selectedVersion: '0.5.0',
    latestRemoteVersion: '0.5.0',
    githubRepo: 'Aelion-Solutions/aelion-aero',
    tokenConfigured: true,
    cachePath: 'data/aero-plugins/aero',
    cachedVersions: ['0.5.0', '0.4.0', '0.2.1'],
    cachedVersionSummaries: [
      { version: '0.5.0', jarCount: 3, totalBytes: 180000, modifiedAt: '2026-07-01T00:00:00.000Z' },
      { version: '0.4.0', jarCount: 2, totalBytes: 120000, modifiedAt: '2026-06-01T00:00:00.000Z' },
      { version: '0.2.1', jarCount: 1, totalBytes: 40000, modifiedAt: '2026-05-01T00:00:00.000Z' },
    ],
    remoteError: null,
    ...overrides,
  }
}

function mockCatalog(status = makeStatus()) {
  apiMocks.get.mockImplementation((url: string) => {
    if (url === '/api/plugins/aelion') {
      return Promise.resolve({
        data: {
          data: {
            packages: [
              {
                id: 'aero',
                displayName: 'Aelion Aero',
                description: 'Control plane plugin',
                role: 'required',
                availability: 'available',
                defaultGithubRepo: 'Aelion-Solutions/aelion-aero',
                softwares: ['PAPER', 'VELOCITY'],
                artifacts: [{ kind: 'paper', prefix: 'aero-paper' }],
                status,
              },
              {
                id: 'signs',
                displayName: 'Aelion Signs',
                description: 'Sign walls',
                role: 'recommended',
                availability: 'available',
                defaultGithubRepo: 'Aelion-Solutions/aelion-cloud-plugins',
                softwares: ['PAPER'],
                artifacts: [{ kind: 'paper', prefix: 'aelion-signs-paper' }],
                status: makeStatus({
                  selectedVersion: '0.3.0',
                  latestRemoteVersion: '0.3.0',
                  cachePath: 'data/aero-plugins/signs',
                  cachedVersions: ['0.3.0'],
                  cachedVersionSummaries: [
                    { version: '0.3.0', jarCount: 2, totalBytes: 90000, modifiedAt: null },
                  ],
                }),
              },
              {
                id: 'party',
                displayName: 'Aelion Party',
                description: 'Parties',
                role: 'optional',
                availability: 'available',
                defaultGithubRepo: 'Aelion-Solutions/aelion-cloud-plugins',
                softwares: ['VELOCITY'],
                moduleOnly: true,
                artifacts: [{ kind: 'velocity', prefix: 'aelion-party-' }],
                status: makeStatus({ cachedVersions: [], cachedVersionSummaries: [] }),
              },
            ],
            aero: status,
          },
        },
      })
    }
    if (url === '/api/settings/category/aero') {
      return Promise.resolve({
        data: {
          data: {
            'plugins.enabled': true,
            pluginVersion: '',
            githubRepo: 'Aelion-Solutions/aelion-aero',
            controlPort: 25580,
          },
        },
      })
    }
    return Promise.reject(new Error(`unmocked GET ${url}`))
  })
}

describe('PluginsTab local cache', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    apiMocks.get.mockReset()
    apiMocks.post.mockReset()
    apiMocks.put.mockReset()
    apiMocks.delete.mockReset()
    toastMocks.success.mockReset()
    toastMocks.error.mockReset()
    toastMocks.info.mockReset()
  })

  it('offers no scope for packages that only Aero loads', async () => {
    mockCatalog()
    renderWithProviders(<PluginsTab enabled />)

    expect((await screen.findAllByText('Module list')).length).toBeGreaterThan(0)
    expect(screen.getAllByRole('button', { name: 'Pin Aelion Party' }).length).toBeGreaterThan(0)
    expect(screen.queryByRole('button', { name: 'Scope Aelion Party' })).not.toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: 'Scope Aelion Signs' }).length).toBeGreaterThan(0)
  })

  it('renders compact version rows instead of JAR / remote asset dumps', async () => {
    mockCatalog()
    renderWithProviders(<PluginsTab enabled />)

    expect(await screen.findByText('Local cache')).toBeInTheDocument()
    const cacheTable = screen.getByRole('table', { name: 'Cached plugin versions' })
    expect(within(cacheTable).getByText('v0.5.0')).toBeInTheDocument()
    expect(within(cacheTable).getByText('v0.4.0')).toBeInTheDocument()
    expect(within(cacheTable).getByText('v0.2.1')).toBeInTheDocument()
    expect(within(cacheTable).getByText('Active')).toBeInTheDocument()

    expect(screen.queryByText('Remote assets')).not.toBeInTheDocument()
    expect(screen.queryByText('Cached JAR files')).not.toBeInTheDocument()
    expect(screen.queryByText(/aero-paper-1_21/i)).not.toBeInTheDocument()
  })

  it('deletes a cached version after confirm', async () => {
    mockCatalog()
    apiMocks.delete.mockResolvedValue({
      data: { data: { packageId: 'aero', version: '0.2.1', deleted: true } },
    })

    renderWithProviders(<PluginsTab enabled />)
    const cacheTable = await screen.findByRole('table', { name: 'Cached plugin versions' })
    expect(within(cacheTable).getByText('v0.2.1')).toBeInTheDocument()

    const row = within(cacheTable).getByText('v0.2.1').closest('tr')
    expect(row).toBeTruthy()
    fireEvent.click(within(row as HTMLElement).getByRole('button', { name: 'Delete' }))

    const dialog = await screen.findByRole('alertdialog')
    fireEvent.click(within(dialog).getByRole('button', { name: 'Delete' }))

    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/plugins/aelion/aero/cache/0.2.1')
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Deleted cached v0.2.1')
  })

  it('does not delete when confirm is cancelled', async () => {
    mockCatalog()

    renderWithProviders(<PluginsTab enabled />)
    const cacheTable = await screen.findByRole('table', { name: 'Cached plugin versions' })
    expect(within(cacheTable).getByText('v0.4.0')).toBeInTheDocument()

    const row = within(cacheTable).getByText('v0.4.0').closest('tr')
    fireEvent.click(within(row as HTMLElement).getByRole('button', { name: 'Delete' }))

    const dialog = await screen.findByRole('alertdialog')
    fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }))

    await waitFor(() => {
      expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
    })
    expect(apiMocks.delete).not.toHaveBeenCalled()
  })

  it('clears unused versions for the selected package', async () => {
    mockCatalog()
    apiMocks.delete.mockResolvedValue({
      data: {
        data: {
          packageId: 'aero',
          mode: 'unused',
          keptVersion: '0.5.0',
          deletedVersions: ['0.4.0', '0.2.1'],
        },
      },
    })

    renderWithProviders(<PluginsTab enabled />)
    expect(await screen.findByRole('button', { name: 'Clear unused' })).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Clear unused' }))
    const dialog = await screen.findByRole('alertdialog')
    fireEvent.click(within(dialog).getByRole('button', { name: 'Clear unused' }))

    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/plugins/aelion/aero/cache', {
        params: { mode: 'unused' },
      })
    })
    expect(toastMocks.success).toHaveBeenCalledWith(
      'Cleared 2 unused version(s); kept v0.5.0',
    )
  })

  it('toasts without kept version when unused clear kept nothing', async () => {
    mockCatalog()
    apiMocks.delete.mockResolvedValue({
      data: {
        data: {
          packageId: 'aero',
          mode: 'unused',
          keptVersion: null,
          deletedVersions: ['0.4.0', '0.2.1'],
        },
      },
    })

    renderWithProviders(<PluginsTab enabled />)
    fireEvent.click(await screen.findByRole('button', { name: 'Clear unused' }))
    const dialog = await screen.findByRole('alertdialog')
    fireEvent.click(within(dialog).getByRole('button', { name: 'Clear unused' }))

    await waitFor(() => {
      expect(toastMocks.success).toHaveBeenCalledWith('Cleared 2 unused version(s)')
    })
  })

  it('clears all cached versions', async () => {
    mockCatalog()
    apiMocks.delete.mockResolvedValue({
      data: {
        data: {
          packageId: 'aero',
          mode: 'all',
          keptVersion: null,
          deletedVersions: ['0.5.0', '0.4.0', '0.2.1'],
        },
      },
    })

    renderWithProviders(<PluginsTab enabled />)
    fireEvent.click(await screen.findByRole('button', { name: 'Clear all' }))
    const dialog = await screen.findByRole('alertdialog')
    fireEvent.click(within(dialog).getByRole('button', { name: 'Clear all' }))

    await waitFor(() => {
      expect(apiMocks.delete).toHaveBeenCalledWith('/api/plugins/aelion/aero/cache', {
        params: { mode: 'all' },
      })
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Cleared 3 cached version(s)')
  })

  it('toasts an error when a completed prefetch job reports failedCount under data', async () => {
    mockCatalog()
    apiMocks.post.mockResolvedValue({
      data: { data: { jobId: 'job-prefetch-fail' } },
    })
    apiMocks.get.mockImplementation((url: string) => {
      if (url === '/api/jobs/job-prefetch-fail') {
        return Promise.resolve({
          data: {
            data: {
              id: 'job-prefetch-fail',
              type: 'plugin.prefetch',
              status: 3,
              progress: 100,
              result: {
                success: true,
                data: {
                  message: 'Prefetch completed with 2 failure(s)',
                  packageId: 'aero',
                  failedCount: 2,
                  version: null,
                },
                completedAt: '2026-07-27T22:00:00.000Z',
              },
            },
          },
        })
      }
      if (url === '/api/plugins/aelion') {
        return Promise.resolve({
          data: {
            data: {
              packages: [
                {
                  id: 'aero',
                  displayName: 'Aelion Aero',
                  description: 'Control plane plugin',
                  role: 'required',
                  availability: 'available',
                  defaultGithubRepo: 'Aelion-Solutions/aelion-aero',
                  softwares: ['PAPER', 'VELOCITY'],
                  artifacts: [{ kind: 'paper', prefix: 'aero-paper' }],
                  status: makeStatus(),
                },
              ],
              aero: makeStatus(),
            },
          },
        })
      }
      if (url === '/api/settings/category/aero') {
        return Promise.resolve({
          data: {
            data: {
              'plugins.enabled': true,
              pluginVersion: '',
              githubRepo: 'Aelion-Solutions/aelion-aero',
              controlPort: 25580,
            },
          },
        })
      }
      return Promise.reject(new Error(`unmocked GET ${url}`))
    })

    renderWithProviders(<PluginsTab enabled />)
    const catalogTable = await screen.findByRole('table', { name: 'Aelion plugin catalog' })
    fireEvent.click(within(catalogTable).getByRole('button', { name: 'Prefetch' }))

    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Prefetch completed with 2 failure(s)')
    })
    expect(toastMocks.success).not.toHaveBeenCalledWith('Plugin JARs cached')
  })

  it('toasts success from data.message when a completed prefetch job has no failures', async () => {
    mockCatalog()
    apiMocks.post.mockResolvedValue({
      data: { data: { jobId: 'job-prefetch-ok' } },
    })
    apiMocks.get.mockImplementation((url: string) => {
      if (url === '/api/jobs/job-prefetch-ok') {
        return Promise.resolve({
          data: {
            data: {
              id: 'job-prefetch-ok',
              type: 'plugin.prefetch',
              status: 3,
              progress: 100,
              result: {
                success: true,
                data: {
                  message: 'Cached plugin JARs for v0.5.0',
                  packageId: 'aero',
                  failedCount: 0,
                  version: '0.5.0',
                },
                completedAt: '2026-07-27T22:00:00.000Z',
              },
            },
          },
        })
      }
      if (url === '/api/plugins/aelion') {
        return Promise.resolve({
          data: {
            data: {
              packages: [
                {
                  id: 'aero',
                  displayName: 'Aelion Aero',
                  description: 'Control plane plugin',
                  role: 'required',
                  availability: 'available',
                  defaultGithubRepo: 'Aelion-Solutions/aelion-aero',
                  softwares: ['PAPER', 'VELOCITY'],
                  artifacts: [{ kind: 'paper', prefix: 'aero-paper' }],
                  status: makeStatus(),
                },
              ],
              aero: makeStatus(),
            },
          },
        })
      }
      if (url === '/api/settings/category/aero') {
        return Promise.resolve({
          data: {
            data: {
              'plugins.enabled': true,
              pluginVersion: '',
              githubRepo: 'Aelion-Solutions/aelion-aero',
              controlPort: 25580,
            },
          },
        })
      }
      return Promise.reject(new Error(`unmocked GET ${url}`))
    })

    renderWithProviders(<PluginsTab enabled />)
    const catalogTable = await screen.findByRole('table', { name: 'Aelion plugin catalog' })
    fireEvent.click(within(catalogTable).getByRole('button', { name: 'Prefetch' }))

    await waitFor(() => {
      expect(toastMocks.success).toHaveBeenCalledWith('Cached plugin JARs for v0.5.0')
    })
    expect(toastMocks.error).not.toHaveBeenCalled()
  })

  it('queues prefetch as a job', async () => {
    mockCatalog()
    apiMocks.post.mockResolvedValue({
      data: { data: { jobId: 'job-prefetch-1' } },
    })
    apiMocks.get.mockImplementation((url: string) => {
      if (url === '/api/jobs/job-prefetch-1') {
        return Promise.resolve({
          data: {
            data: {
              id: 'job-prefetch-1',
              type: 'plugin.prefetch',
              status: 2,
              progress: 40,
              result: { stage: 'downloading', message: 'Cached aero-paper-26-0.6.1.jar' },
            },
          },
        })
      }
      if (url === '/api/plugins/aelion') {
        return Promise.resolve({
          data: {
            data: {
              packages: [
                {
                  id: 'aero',
                  displayName: 'Aelion Aero',
                  description: 'Control plane plugin',
                  role: 'required',
                  availability: 'available',
                  defaultGithubRepo: 'Aelion-Solutions/aelion-aero',
                  softwares: ['PAPER', 'VELOCITY'],
                  artifacts: [{ kind: 'paper', prefix: 'aero-paper' }],
                  status: makeStatus(),
                },
              ],
              aero: makeStatus(),
            },
          },
        })
      }
      if (url === '/api/settings/category/aero') {
        return Promise.resolve({
          data: {
            data: {
              'plugins.enabled': true,
              pluginVersion: '',
              githubRepo: 'Aelion-Solutions/aelion-aero',
              controlPort: 25580,
            },
          },
        })
      }
      return Promise.reject(new Error(`unmocked GET ${url}`))
    })

    renderWithProviders(<PluginsTab enabled />)
    const catalogTable = await screen.findByRole('table', { name: 'Aelion plugin catalog' })
    fireEvent.click(within(catalogTable).getByRole('button', { name: 'Prefetch' }))

    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/plugins/aelion/aero/prefetch')
    })
    expect(toastMocks.info).toHaveBeenCalledWith('Plugin prefetch started')
    expect(await screen.findByText(/Prefetching Aelion Aero/i)).toBeInTheDocument()
  })

  it('switches cache package and shows that package versions', async () => {
    mockCatalog()
    renderWithProviders(<PluginsTab enabled />)

    expect(await screen.findByRole('button', { name: 'Show Aelion Aero cache' })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    fireEvent.click(screen.getByRole('button', { name: 'Show Aelion Signs cache' }))

    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Show Aelion Signs cache' })).toHaveAttribute(
        'aria-pressed',
        'true',
      )
    })
    // Catalog still lists aero versions; assert the Active badge moved to Signs' v0.3.0 row.
    const cacheTable = screen.getByRole('table', { name: 'Cached plugin versions' })
    const active = within(cacheTable).getByText('Active')
    const activeRow = active.closest('tr')
    expect(activeRow).toHaveTextContent('v0.3.0')
    expect(activeRow).not.toHaveTextContent('v0.5.0')
  })

  it('shows empty cache state', async () => {
    mockCatalog(
      makeStatus({
        cachedVersions: [],
        cachedVersionSummaries: [],
        selectedVersion: null,
      }),
    )

    renderWithProviders(<PluginsTab enabled />)

    expect(
      await screen.findByText(/Nothing cached yet/i),
    ).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Clear unused' })).toBeDisabled()
    expect(screen.getByRole('button', { name: 'Clear all' })).toBeDisabled()
  })
})
