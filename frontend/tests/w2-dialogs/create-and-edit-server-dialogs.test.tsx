import { beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, screen, waitFor } from '@testing-library/react'
import { ServerManagementType, ServerSoftware } from '@aelion/shared'
import { CreateServerDialog } from '@/components/dialogs/create-server-dialog'
import { EditServerDialog } from '@/components/dialogs/edit-server-dialog'
import { useConnectionStore } from '@/stores/connection'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { chooseSelectOption, installRadixDomMocks } from './helpers'

describe('CreateServerDialog', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
    useConnectionStore.setState({ status: 'connected' })

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/servers/defaults') {
        return { data: { data: { maxMemory: 16384 } } }
      }
      if (url === '/api/nodes') {
        return {
          data: {
            data: [
              {
                id: 'node-1',
                name: 'Edge-01',
                status: null,
                liveStatus: 'online',
                resources: JSON.stringify({ memory: 16384, cpu: 8 }),
                allocatedResources: JSON.stringify({ memory: 4096, cpu: 2 }),
              },
              {
                id: 'node-2',
                name: 'Edge-02',
                status: null,
                liveStatus: 'offline',
                resources: { memory: 8192, cpu: 4 },
                allocatedResources: { memory: 1024, cpu: 1 },
              },
            ],
          },
        }
      }
      if (url === '/api/templates') {
        return { data: { data: [{ id: 'tpl-1', name: 'Lobby Template' }] } }
      }
      if (url.startsWith('/api/software-versions/')) {
        return {
          data: {
            data: [
              { version: '1.21.4', label: 'Paper 1.21.4' },
              { version: '1.21.1', label: 'Paper 1.21.1' },
            ],
          },
        }
      }
      if (url === '/api/servers') {
        return {
          data: {
            data: [
              { id: 'proxy-1', name: 'Velocity-Main', software: 'velocity' },
              { id: 'srv-other', name: 'Vanilla-1', software: 'vanilla' },
            ],
          },
        }
      }
      return { data: { data: [] } }
    })

    apiMocks.post.mockImplementation(async (url: string) => {
      if (url === '/api/servers/validate-resources') {
        return { data: { data: { availableResources: { ports: [25570] } } } }
      }
      return { data: { data: { id: 'srv-new' } } }
    })
  })

  it('blocks submission when offline and validates name, custom port, memory, and max players', async () => {
    useConnectionStore.setState({ status: 'disconnected' })
    renderWithProviders(<CreateServerDialog open onOpenChange={vi.fn()} />)

    expect(screen.getByText(/Server creation is disabled while the API is offline/i)).toBeInTheDocument()
    const form = screen.getByRole('dialog').querySelector('form')!
    fireEvent.submit(form)
    expect(toastMocks.error).toHaveBeenCalledWith(
      'Cannot create server while offline. Please wait for connection to restore.',
    )

    // Reconnect and test validation rules
    act(() => {
      useConnectionStore.setState({ status: 'connected' })
    })
    const nameInput = screen.getByLabelText(/Server Name/i)

    fireEvent.submit(form)
    expect(await screen.findByText('Server name is required')).toBeInTheDocument()
    expect(toastMocks.error).toHaveBeenCalledWith('Please fix the errors in the form')

    fireEvent.change(nameInput, { target: { value: 'a' } })
    fireEvent.submit(form)
    expect(await screen.findByText('Server name must be at least 2 characters')).toBeInTheDocument()

    fireEvent.change(nameInput, { target: { value: 'x'.repeat(51) } })
    fireEvent.submit(form)
    expect(await screen.findByText('Server name must be less than 50 characters')).toBeInTheDocument()

    fireEvent.change(nameInput, { target: { value: 'bad@name!' } })
    fireEvent.submit(form)
    expect(await screen.findByText(/can only contain letters/i)).toBeInTheDocument()

    fireEvent.change(nameInput, { target: { value: 'Survival-01' } })

    // Enable manual port and validate reserved & out-of-range ports
    fireEvent.click(screen.getByLabelText(/Set custom port/i))
    const portInput = screen.getByPlaceholderText('25565')

    fireEvent.change(portInput, { target: { value: '80' } })
    fireEvent.submit(form)
    expect(await screen.findByText('Ports below 1024 are reserved. Use 1024-65535')).toBeInTheDocument()

    fireEvent.change(portInput, { target: { value: '70000' } })
    fireEvent.submit(form)
    expect(await screen.findByText('Port must be between 1 and 65535')).toBeInTheDocument()

    // Unchecking manual port clears port error
    fireEvent.click(screen.getByLabelText(/Set custom port/i))
    expect(screen.queryByText('Port must be between 1 and 65535')).not.toBeInTheDocument()
  })

  it('switches software (custom JAR & velocity), previews node port, registers proxy, and handles errors', async () => {
    const onOpenChange = vi.fn()
    renderWithProviders(<CreateServerDialog open onOpenChange={onOpenChange} />)

    await waitFor(() => {
      expect(apiMocks.get).toHaveBeenCalledWith('/api/software-versions/paper')
    })

    // Select comboboxes in order: [0] Software, [1] Version, [2] Template, [3] Node, [4] Proxy server, [5] Proxy role
    const combos = screen.getAllByRole('combobox')
    await chooseSelectOption(combos[0]!, /Custom/i)
    expect(await screen.findByLabelText(/Custom JAR URL/i)).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText(/Custom JAR URL/i), {
      target: { value: 'https://downloads.example.com/server.jar' },
    })

    // Switch to Velocity proxy -> shows direct proxy notice
    await chooseSelectOption(screen.getAllByRole('combobox')[0]!, /Velocity/i)
    expect(
      await screen.findByText(/This software provisions a proxy directly/i),
    ).toBeInTheDocument()

    // Switch back to Paper -> restores proxy registration fields and version dropdown
    await chooseSelectOption(screen.getAllByRole('combobox')[0]!, /Paper/i)
    await waitFor(() => {
      expect(screen.getByLabelText(/Proxy server/i)).toBeInTheDocument()
      expect(screen.getAllByRole('combobox').length).toBeGreaterThanOrEqual(6)
    })

    // Select Template & Node by their current button text to avoid index drift
    const templateTrigger = screen
      .getAllByRole('combobox')
      .find((el) => /Custom \(No Template\)/i.test(el.textContent ?? ''))!
    await chooseSelectOption(templateTrigger, 'Lobby Template')

    const nodeTrigger = screen
      .getAllByRole('combobox')
      .find((el) => /Auto-select/i.test(el.textContent ?? ''))!
    await chooseSelectOption(nodeTrigger, /Edge-01/i)

    expect(await screen.findByText(/Estimated port: 25570/i)).toBeInTheDocument()

    // Select Proxy server and role
    await chooseSelectOption(screen.getByLabelText(/Proxy server/i), 'Velocity-Main')
    await chooseSelectOption(screen.getByLabelText(/Proxy role/i), /lobby/i)

    // Adjust memory preset, max players preset, and lifecycle switches
    fireEvent.click(screen.getByRole('button', { name: '4 GiB' }))
    fireEvent.click(screen.getByRole('button', { name: '50' }))
    fireEvent.click(screen.getByLabelText(/Start after provision/i))
    fireEvent.click(screen.getByLabelText(/Auto-start on daemon boot/i))
    fireEvent.click(screen.getByLabelText(/Restart on crash/i))

    fireEvent.change(screen.getByLabelText(/Server Name/i), { target: { value: 'Lobby-01' } })

    // Simulate proxy attach failing after server creation succeeds
    apiMocks.post.mockImplementation(async (url: string) => {
      if (url === '/api/servers') return { data: { data: { id: 'srv-123' } } }
      if (url === '/api/servers/proxy-1/proxy-children') throw new Error('proxy busy')
      return { data: { data: {} } }
    })

    fireEvent.click(screen.getByRole('button', { name: /Create Server/i }))

    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith(
        '/api/servers',
        expect.objectContaining({
          name: 'Lobby-01',
          software: 'paper',
          nodeId: 'node-1',
          templateId: 'tpl-1',
          memory: 4096,
          maxPlayers: 50,
          proxyMode: true,
          autoStart: false,
          autoStartOnBoot: true,
          restartOnCrash: false,
        }),
        expect.objectContaining({
          headers: expect.objectContaining({ 'Idempotency-Key': expect.any(String) }),
        }),
      )
    })
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/servers/proxy-1/proxy-children', {
        childId: 'srv-123',
        role: 'lobby',
      })
    })
    expect(toastMocks.error).toHaveBeenCalledWith(
      'Server created, but registering under the proxy failed. Attach it from the proxy Proxy tab.',
    )
    expect(toastMocks.success).toHaveBeenCalledWith('Server creation started. Track progress in Jobs.')
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it('shows API error message when creation fails and supports Cancel', async () => {
    apiMocks.post.mockImplementation(async (url: string) => {
      if (url === '/api/servers') {
        throw { response: { data: { error: { message: 'Node out of RAM' } } } }
      }
      return { data: { data: {} } }
    })
    const onOpenChange = vi.fn()
    renderWithProviders(<CreateServerDialog open onOpenChange={onOpenChange} />)

    fireEvent.change(screen.getByLabelText(/Server Name/i), { target: { value: 'Alpha-1' } })
    fireEvent.click(screen.getByRole('button', { name: /Create Server/i }))

    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Node out of RAM')
    })

    fireEvent.click(screen.getByRole('button', { name: /Cancel/i }))
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })
})

describe('EditServerDialog & EditServerFormFields', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/nodes') {
        return {
          data: {
            data: [
              {
                id: 'node-1',
                name: 'Edge-01',
                resources: { memory: 16384, cpu: 8, disk: 500_000 },
                allocatedResources: { memory: 4096, cpu: 2, disk: 50_000 },
              },
            ],
          },
        }
      }
      if (url.startsWith('/api/software-versions/')) {
        return {
          data: {
            data: [
              { version: '1.21.4', label: 'Paper 1.21.4' },
              { version: '1.21.1', label: 'Paper 1.21.1' },
            ],
          },
        }
      }
      if (url === '/api/groups') {
        return { data: { data: [{ id: 'grp-1', name: 'Lobby Pool' }] } }
      }
      if (url === '/api/servers') {
        return { data: { data: [{ id: 'proxy-1', name: 'Velocity-01', software: 'velocity' }] } }
      }
      return { data: { data: [] } }
    })
    apiMocks.post.mockResolvedValue({ data: { success: true } })
    apiMocks.put.mockResolvedValue({ data: { success: true } })
  })

  it('returns null when server is null and edits standalone Paper server with version change', async () => {
    const { rerender } = renderWithProviders(
      <EditServerDialog server={null} open onOpenChange={vi.fn()} />,
    )
    expect(screen.queryByText('Edit Server')).not.toBeInTheDocument()

    const onOpenChange = vi.fn()
    const server = {
      id: 'srv-1',
      name: 'Survival-01',
      nodeId: 'node-1',
      software: ServerSoftware.PAPER,
      version: '1.21.1',
      memory: 2048,
      port: 25565,
      maxPlayers: 20,
      managementType: ServerManagementType.STANDALONE,
    } as never

    rerender(<EditServerDialog server={server} open onOpenChange={onOpenChange} />)

    expect(await screen.findByDisplayValue('Survival-01')).toBeInTheDocument()
    await waitFor(() => {
      expect(screen.getByText(/Available on Edge-01/i)).toBeInTheDocument()
    })

    // Change name, port, memory preset, and version
    fireEvent.change(screen.getByLabelText(/Server Name/i), { target: { value: 'Survival-02' } })
    fireEvent.change(screen.getByLabelText(/^Port$/i), { target: { value: '25580' } })
    fireEvent.click(screen.getByRole('button', { name: '4 GiB' }))

    await chooseSelectOption(screen.getByLabelText(/^Version$/i), 'Paper 1.21.4')
    const startAfterCheck = await screen.findByLabelText(/Start after version change/i)
    fireEvent.click(startAfterCheck)

    fireEvent.click(screen.getByRole('button', { name: /Save & Change Version/i }))

    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/servers/srv-1/change-version', {
        version: '1.21.4',
        customJarUrl: undefined,
        startAfter: true,
      })
      expect(apiMocks.put).toHaveBeenCalledWith(
        '/api/servers/srv-1',
        expect.objectContaining({ name: 'Survival-02', memory: 4096, port: 25580 }),
      )
    })
    expect(toastMocks.success).toHaveBeenCalledWith('Server updated and JAR version changed')
    expect(onOpenChange).toHaveBeenCalledWith(false)
  })

  it('renders custom JAR URL field for custom servers and group info for group-managed proxy servers', async () => {
    const customServer = {
      id: 'srv-custom',
      name: 'Modded-01',
      nodeId: 'node-1',
      software: ServerSoftware.CUSTOM,
      customJarUrl: 'https://downloads.example.com/v1.jar',
      memory: 2048,
      port: 25570,
      maxPlayers: 30,
      managementType: ServerManagementType.STANDALONE,
    } as never

    const { unmount } = renderWithProviders(
      <EditServerDialog server={customServer} open onOpenChange={vi.fn()} />,
    )

    const jarInput = await screen.findByDisplayValue('https://downloads.example.com/v1.jar')
    fireEvent.change(jarInput, { target: { value: 'https://downloads.example.com/v2.jar' } })
    expect(screen.getByRole('button', { name: /Save & Change Version/i })).toBeInTheDocument()
    unmount()

    const groupServer = {
      id: 'srv-grp',
      name: 'Velocity-Node',
      nodeId: 'node-1',
      software: ServerSoftware.VELOCITY,
      version: '3.3.0',
      memory: 1024,
      port: 25565,
      maxPlayers: 100,
      managementType: ServerManagementType.GROUP,
      groupId: 'grp-1',
    } as never

    renderWithProviders(<EditServerDialog server={groupServer} open onOpenChange={vi.fn()} />)

    expect(await screen.findByText(/Change version via group \/ template rollout/i)).toBeInTheDocument()
    expect(
      screen.getByText(/This software cannot register under a Velocity\/Bungee proxy/i),
    ).toBeInTheDocument()
    expect(await screen.findByRole('link', { name: 'Lobby Pool' })).toHaveAttribute(
      'href',
      '/servers?groupId=grp-1',
    )
  })
})
