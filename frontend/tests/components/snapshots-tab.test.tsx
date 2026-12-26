import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'

const snapshotApiMocks = vi.hoisted(() => ({
  getSettings: vi.fn(),
  updateSettings: vi.fn(),
  getSnapshots: vi.fn(),
  createSnapshot: vi.fn(),
  deleteSnapshot: vi.fn(),
  getSnapshotStats: vi.fn(),
  restoreSnapshot: vi.fn(),
}))

vi.mock('@/lib/api', () => ({
  api: {
    get: vi.fn(),
    post: vi.fn(),
    put: vi.fn(),
    delete: vi.fn(),
  },
  snapshotApi: snapshotApiMocks,
  getApiErrorMessage: (_e: unknown, fallback: string) => fallback,
}))

import { SnapshotsTab } from '@/app/(dashboard)/servers/[id]/_components/snapshots-tab'

describe('SnapshotsTab', () => {
  const { toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    snapshotApiMocks.getSnapshots.mockResolvedValue({
      data: {
        data: [
          {
            id: 'snap-1',
            timestamp: '2026-06-24T10:00:00.000Z',
            size: 2048 * 1024,
            status: 'completed',
            offsiteStatus: 'uploaded',
            includeWorlds: true,
            includeLogs: true,
            includeCache: false,
          },
          {
            id: 'snap-2',
            createdAt: '2026-06-23T10:00:00.000Z',
            sizeBytes: 512,
            status: 'failed',
            offsiteStatus: 'failed',
            includeWorlds: false,
            includeLogs: false,
            includeCache: true,
          },
        ],
      },
    })
    snapshotApiMocks.getSettings.mockResolvedValue({
      data: {
        data: {
          scheduleEnabled: true,
          intervalMinutes: 360,
          includeWorlds: true,
          includeLogs: false,
          includeCache: false,
          offsiteEnabled: false,
        },
      },
    })
    snapshotApiMocks.getSnapshotStats.mockResolvedValue({
      data: {
        data: {
          totalSize: 2048 * 1024 + 512,
          lastBackup: '2026-06-24T10:00:00.000Z',
        },
      },
    })
    snapshotApiMocks.createSnapshot.mockResolvedValue({ data: { success: true } })
    snapshotApiMocks.updateSettings.mockResolvedValue({ data: { success: true } })
    snapshotApiMocks.deleteSnapshot.mockResolvedValue({ data: { success: true } })
  })

  it('lists snapshots, creates and deletes a snapshot, and edits schedule & offsite settings', async () => {
    renderWithProviders(<SnapshotsTab serverId="srv-1" />)

    expect(await screen.findByText('Completed')).toBeInTheDocument()
    expect(screen.getAllByText('Failed')).toHaveLength(2)
    expect(screen.getByText('Uploaded')).toBeInTheDocument()
    expect(screen.getAllByText('2.0 MB').length).toBeGreaterThanOrEqual(1)
    expect(screen.getByText('Worlds')).toBeInTheDocument()

    // Restore button is enabled for completed snapshots and disabled for failed snapshots
    const initialRows = screen.getAllByRole('row')
    expect(within(initialRows[1]!).getByRole('button', { name: 'Restore snapshot' })).toBeEnabled()
    expect(within(initialRows[2]!).getByRole('button', { name: 'Restore snapshot' })).toBeDisabled()

    // Open Create dialog and create snapshot
    fireEvent.click(screen.getByRole('button', { name: /^Create$/i }))
    expect(await screen.findByText('Create Snapshot')).toBeInTheDocument()
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: /^Create$/i }))
    await waitFor(() => {
      expect(snapshotApiMocks.createSnapshot).toHaveBeenCalledWith('srv-1', expect.any(Object))
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Snapshot created')

    // Delete snapshot flow
    const rows = screen.getAllByRole('row')
    const firstRowButtons = rows[1]!.querySelectorAll('button')
    fireEvent.click(firstRowButtons[1]!)
    expect(await screen.findByText('Delete Snapshot?')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /^Delete$/i }))
    await waitFor(() => {
      expect(snapshotApiMocks.deleteSnapshot).toHaveBeenCalledWith('srv-1', 'snap-1')
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Snapshot deleted')

    // Switch to Schedule tab, edit and save
    fireEvent.mouseDown(screen.getByRole('tab', { name: /Schedule/i }))
    fireEvent.click(screen.getByRole('tab', { name: /Schedule/i }))
    expect(await screen.findByText(/every 360 minutes/i)).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Edit schedule/i }))
    const intervalInput = await screen.findByLabelText(/Interval \(minutes\)/i)
    fireEvent.change(intervalInput, { target: { value: '720' } })
    fireEvent.click(screen.getByRole('button', { name: /^Save$/i }))
    await waitFor(() => {
      expect(snapshotApiMocks.updateSettings).toHaveBeenCalled()
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Snapshot settings updated')

    // Switch to Offsite tab and open configuration form
    fireEvent.mouseDown(screen.getByRole('tab', { name: /Offsite/i }))
    fireEvent.click(screen.getByRole('tab', { name: /Offsite/i }))
    fireEvent.click(await screen.findByRole('button', { name: /Configure/i }))
    expect(await screen.findByText(/Enable offsite backup uploads/i)).toBeInTheDocument()
  })
})
