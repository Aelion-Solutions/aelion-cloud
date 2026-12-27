import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { PropertiesEditor } from '@/app/(dashboard)/servers/[id]/_components/config/properties-editor'
import { ProxyConfigEditor } from '@/app/(dashboard)/servers/[id]/_components/config/proxy-config-editor'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'

describe('PropertiesEditor and ProxyConfigEditor', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('loads server.properties, enforces behindProxy online-mode guard, edits form/raw, resets and saves', async () => {
    const fullProps = [
      'motd=Hello World',
      'max-players=20',
      'gamemode=survival',
      'difficulty=easy',
      'online-mode=true',
      'white-list=false',
      'enforce-whitelist=false',
      'pvp=true',
      'view-distance=10',
      'simulation-distance=10',
      'spawn-protection=16',
      'hardcore=false',
      'level-name=world',
      'server-port=25565',
    ].join('\n')
    apiMocks.get.mockResolvedValue({
      data: {
        data: {
          content: fullProps,
        },
      },
    })
    apiMocks.put.mockResolvedValue({ data: { success: true } })

    const { rerender } = renderWithProviders(
      <PropertiesEditor serverId="srv-1" isRunning behindProxy editMode="form" />,
    )

    expect(
      await screen.findByText(/Behind a proxy - online-mode stays false/i),
    ).toBeInTheDocument()
    // No ambient running-server banner while just viewing
    expect(screen.queryByText(/Server is running/i)).not.toBeInTheDocument()

    // Edit MOTD input in form mode -> running-server caution appears at action-time
    const motdInput = screen.getByDisplayValue('Hello World')
    fireEvent.change(motdInput, { target: { value: 'New MOTD' } })
    expect(screen.getByText('Unsaved changes')).toBeInTheDocument()
    expect(
      screen.getByText(/Server is running — changes may be overwritten on stop/i),
    ).toBeInTheDocument()

    // Reset restores original value and hides action-time caution
    fireEvent.click(screen.getByRole('button', { name: /^Reset$/i }))
    expect(screen.getByDisplayValue('Hello World')).toBeInTheDocument()
    expect(screen.queryByText(/Server is running/i)).not.toBeInTheDocument()

    // Edit again and save
    fireEvent.change(motdInput, { target: { value: 'Saved MOTD' } })
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))

    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith(
        '/api/servers/srv-1/files/content',
        expect.objectContaining({
          path: 'server.properties',
          content: expect.stringContaining('motd=Saved MOTD'),
        }),
      )
    })
    expect(toastMocks.success).toHaveBeenCalledWith('server.properties saved')

    // Switch to raw mode and attempt online-mode=true while behindProxy -> blocked with error toast
    rerender(<PropertiesEditor serverId="srv-1" isRunning behindProxy editMode="raw" />)
    const textarea = screen.getByRole('textbox')
    fireEvent.change(textarea, {
      target: { value: 'motd=Raw\nonline-mode=true\n' },
    })
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))
    expect(toastMocks.error).toHaveBeenCalledWith(
      expect.stringContaining('Cannot set online-mode=true while this server is behind a proxy'),
    )

    // Fix online-mode=false in raw mode and save
    fireEvent.change(textarea, {
      target: { value: 'motd=RawOK\nonline-mode=false\n' },
    })
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith(
        '/api/servers/srv-1/files/content',
        expect.objectContaining({ content: 'motd=RawOK\nonline-mode=false\n' }),
      )
    })
  })

  it('loads and saves Velocity TOML and BungeeCord YAML in form and raw modes', async () => {
    apiMocks.get.mockResolvedValueOnce({
      data: {
        data: {
          content:
            'bind = "localhost:25577"\nmotd = "Edge Proxy"\nshow-max-players = 200\nonline-mode = true\nplayer-info-forwarding-mode = "modern"\n',
        },
      },
    })
    apiMocks.put.mockResolvedValue({ data: { success: true } })

    const { unmount } = renderWithProviders(
      <ProxyConfigEditor serverId="srv-v" software="velocity" isRunning editMode="form" />,
    )

    const motdInput = await screen.findByDisplayValue('Edge Proxy')
    expect(screen.queryByText(/Server is running/i)).not.toBeInTheDocument()
    fireEvent.change(motdInput, { target: { value: 'Updated Proxy' } })
    expect(
      screen.getByText(/Server is running — changes may be overwritten on stop/i),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))

    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith(
        '/api/servers/srv-v/files/content',
        expect.objectContaining({
          path: 'velocity.toml',
          content: expect.stringContaining('Updated Proxy'),
        }),
      )
    })
    unmount()

    // BungeeCord config.yml in form + raw mode
    apiMocks.get.mockResolvedValueOnce({
      data: {
        data: {
          content: 'online_mode: true\nip_forward: true\nplayer_limit: 100\nlisteners:\n  - motd: "Bungee"\n    host: localhost:25577\n',
        },
      },
    })

    const { rerender } = renderWithProviders(
      <ProxyConfigEditor serverId="srv-b" software="bungeecord" editMode="form" />,
    )
    expect(await screen.findByDisplayValue('Bungee')).toBeInTheDocument()

    rerender(<ProxyConfigEditor serverId="srv-b" software="bungeecord" editMode="raw" />)
    const rawBox = screen.getByRole('textbox')
    fireEvent.change(rawBox, {
      target: { value: 'online_mode: true\nip_forward: true\nplayer_limit: 250\n' },
    })
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith(
        '/api/servers/srv-b/files/content',
        expect.objectContaining({
          path: 'config.yml',
          content: expect.stringContaining('player_limit: 250'),
        }),
      )
    })
  })
})
