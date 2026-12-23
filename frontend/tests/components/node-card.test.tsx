import { describe, expect, it, vi } from 'vitest'
import { screen } from '@testing-library/react'
import { ServerStatus } from '@aelion/shared'
import { renderWithProviders } from '../utils/render'
import { makeNode, makeServerCard } from '../utils/fixtures'
import { NodeCard } from '@/app/(dashboard)/nodes/_components/node-card'

const noop = vi.fn()

function renderNodeCard(
  node = makeNode(),
  servers = [makeServerCard()],
  permissions = { canUpdate: true, canDelete: true },
) {
  return renderWithProviders(
    <NodeCard
      node={node}
      servers={servers}
      canUpdate={permissions.canUpdate}
      canDelete={permissions.canDelete}
      onInventory={noop}
      onEdit={noop}
      onDelete={noop}
      onAuth={noop}
      onRemoteConfig={noop}
      onResources={noop}
    />,
  )
}

describe('NodeCard', () => {
  it('shows connected status and session uptime', () => {
    renderNodeCard(
      makeNode({
        name: 'Edge-01',
        isConnected: true,
        sessionUptimeSeconds: 3665,
      }),
    )

    expect(screen.getByText('Edge-01')).toBeInTheDocument()
    expect(screen.getByText('online')).toBeInTheDocument()
    expect(screen.getByText(/Session:/)).toBeInTheDocument()
    expect(screen.queryByText(/Daemon offline/)).not.toBeInTheDocument()
  })

  it('shows offline notice when the daemon is disconnected', () => {
    renderNodeCard(
      makeNode({
        name: 'Edge-02',
        isConnected: false,
        liveStatus: 'offline',
        lastHeartbeat: '2026-06-24T12:00:00.000Z',
      }),
    )

    expect(screen.getByText('offline')).toBeInTheDocument()
    expect(screen.getByText(/Daemon offline/)).toBeInTheDocument()
    expect(screen.queryByText(/Session:/)).not.toBeInTheDocument()
  })

  it('counts only running servers in the resource grid', () => {
    renderNodeCard(makeNode(), [
      makeServerCard({ id: 'srv-1', name: 'Lobby', status: ServerStatus.RUNNING }),
      makeServerCard({ id: 'srv-2', name: 'Survival', status: ServerStatus.STOPPED }),
    ])

    expect(
      screen.getByText((_, element) => element?.textContent === '1/2'),
    ).toBeInTheDocument()
    expect(screen.getByText('Lobby')).toBeInTheDocument()
    expect(screen.getByText('Survival')).toBeInTheDocument()
  })

  it('shows a locked auth indicator when the node is locked', () => {
    const { container } = renderNodeCard(
      makeNode({
        name: 'Locked Node',
        isLocked: true,
        authFailures: 3,
        isRegistered: false,
      }),
    )

    expect(container.querySelector('.lucide-shield-alert')).toBeInTheDocument()
  })
})
