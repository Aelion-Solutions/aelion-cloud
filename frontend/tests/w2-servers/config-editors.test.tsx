import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import {
  TEST_PUBLIC_IP,
  installRadixDomPolyfills,
  makeAxiosHttpError,
} from './helpers'
import { PlayerListEditor } from '@/app/(dashboard)/servers/[id]/_components/config/player-list-editor'
import { ProxyConfigEditor } from '@/app/(dashboard)/servers/[id]/_components/config/proxy-config-editor'
import { PropertiesEditor } from '@/app/(dashboard)/servers/[id]/_components/config/properties-editor'
import {
  ConfigFileBanner,
  loadServerFileContent,
} from '@/app/(dashboard)/servers/[id]/_components/config/config-file-helpers'

describe('Config editors (PlayerListEditor, ProxyConfigEditor, PropertiesEditor, helpers)', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    installRadixDomPolyfills()
  })

  it('seeds default template when server config file returns 404 or ENOENT and rethrows other errors', async () => {
    apiMocks.get.mockRejectedValueOnce(makeAxiosHttpError(404, 'Not found'))
    const seededJson = await loadServerFileContent('srv-1', 'whitelist.json')
    expect(seededJson.existed).toBe(false)
    expect(seededJson.content.trim()).toBe('[]')

    apiMocks.get.mockRejectedValueOnce(makeAxiosHttpError(404, 'Not found'))
    const seededProps = await loadServerFileContent('srv-1', 'server.properties')
    expect(seededProps.existed).toBe(false)
    expect(seededProps.content).toContain('motd=')

    apiMocks.get.mockRejectedValueOnce(makeAxiosHttpError(404, 'Not found'))
    const seededUnknown = await loadServerFileContent('srv-1', 'custom.txt')
    expect(seededUnknown).toEqual({ content: '', existed: false })

    apiMocks.get.mockRejectedValueOnce(makeAxiosHttpError(500, 'Disk IO error'))
    await expect(loadServerFileContent('srv-1', 'ops.json')).rejects.toBeDefined()
  })

  it('adds, validates, removes, resets, and saves operators in PlayerListEditor (form & raw modes)', async () => {
    apiMocks.get.mockRejectedValueOnce(makeAxiosHttpError(404, 'No such file'))
    apiMocks.put.mockResolvedValue({ data: { success: true } })

    const { rerender } = renderWithProviders(
      <PlayerListEditor serverId="srv-1" kind="ops" isRunning editMode="form" />,
    )

    expect(await screen.findByText(/was not found on disk/i)).toBeInTheDocument()
    expect(screen.getByText('No entries')).toBeInTheDocument()

    // Open Add dialog and verify empty validation error
    fireEvent.click(screen.getByRole('button', { name: /^Add$/i }))
    const dialog = await screen.findByRole('dialog')
    fireEvent.click(within(dialog).getByRole('button', { name: /^Add$/i }))
    expect(toastMocks.error).toHaveBeenCalledWith('Name or UUID is required')

    // Fill operator entry with custom level and bypass switch
    fireEvent.change(within(dialog).getByLabelText('Name'), { target: { value: 'AlexOp' } })
    fireEvent.change(within(dialog).getByLabelText('UUID'), {
      target: { value: '11111111-2222-3333-4444-555555555555' },
    })
    fireEvent.change(within(dialog).getByLabelText(/Op level/i), { target: { value: '3' } })
    fireEvent.click(within(dialog).getByLabelText(/Bypass player limit/i))
    fireEvent.click(within(dialog).getByRole('button', { name: /^Add$/i }))

    expect(await screen.findByText('AlexOp')).toBeInTheDocument()
    expect(screen.getByText('3')).toBeInTheDocument()
    expect(screen.getByText('Unsaved changes')).toBeInTheDocument()

    // Save in form mode
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))
    await waitFor(() => {
      expect(toastMocks.success).toHaveBeenCalledWith('ops.json saved')
    })
    expect(apiMocks.put).toHaveBeenCalledWith(
      '/api/servers/srv-1/files/content',
      expect.objectContaining({
        path: 'ops.json',
        content: expect.stringContaining('"AlexOp"'),
      }),
    )

    // Remove entry and test Reset restores it
    await waitFor(() => {
      expect(screen.getByLabelText('Remove entry')).not.toBeDisabled()
    })
    fireEvent.click(screen.getByLabelText('Remove entry'))
    expect(await screen.findByText('No entries')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: /^Reset$/i }))
    expect(await screen.findByText('AlexOp')).toBeInTheDocument()

    // Raw mode: invalid JSON blocked by validation, valid JSON saves
    rerender(<PlayerListEditor serverId="srv-1" kind="ops" isRunning editMode="raw" />)
    const textarea = screen.getByRole('textbox')
    fireEvent.change(textarea, { target: { value: '{broken json' } })
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))
    expect(toastMocks.error).toHaveBeenCalled()

    fireEvent.change(textarea, {
      target: { value: '[{"name":"RawOp","uuid":"aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee","level":4,"bypassesPlayerLimit":false}]' },
    })
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith(
        '/api/servers/srv-1/files/content',
        expect.objectContaining({ content: expect.stringContaining('RawOp') }),
      )
    })
  })

  it('supports banned-players reason field, invalid initial JSON fallback, and load error state in PlayerListEditor', async () => {
    // Load error renders error text
    apiMocks.get.mockRejectedValueOnce(makeAxiosHttpError(500, 'Read failed'))
    const errView = renderWithProviders(
      <PlayerListEditor serverId="srv-1" kind="whitelist" editMode="form" />,
    )
    expect(await screen.findByText('Failed to load config file')).toBeInTheDocument()
    errView.unmount()

    // Banned players with malformed initial JSON falls back to empty table and allows adding ban with reason
    apiMocks.get.mockResolvedValueOnce({ data: { data: { content: 'not-valid-json' } } })
    apiMocks.put.mockRejectedValueOnce(makeAxiosHttpError(500, 'Save failed'))

    renderWithProviders(<PlayerListEditor serverId="srv-1" kind="banned-players" editMode="form" />)
    expect(await screen.findByText('No entries')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /^Add$/i }))
    const dialog = await screen.findByRole('dialog')
    fireEvent.change(within(dialog).getByLabelText('Name'), { target: { value: 'Griefer' } })
    fireEvent.change(within(dialog).getByLabelText('Reason'), { target: { value: 'TNT griefing' } })
    fireEvent.click(within(dialog).getByRole('button', { name: /^Add$/i }))

    expect(await screen.findByText('Griefer')).toBeInTheDocument()
    expect(screen.getByText('TNT griefing')).toBeInTheDocument()

    // Trigger save failure toast
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to save config file')
    })
  })

  it('edits all Velocity and BungeeCord fields, handles reset, load errors, and deprecated ConfigFileBanner', async () => {
    // Velocity load error
    apiMocks.get.mockRejectedValueOnce(makeAxiosHttpError(500, 'Oops'))
    const errView = renderWithProviders(
      <ProxyConfigEditor serverId="srv-v" software="velocity" editMode="form" />,
    )
    expect(await screen.findByText('Failed to load config file')).toBeInTheDocument()
    errView.unmount()

    // Velocity form fields: bind, motd, show-max-players, online-mode switch, reset, save
    apiMocks.get.mockResolvedValueOnce({
      data: {
        data: {
          content: `bind = "${TEST_PUBLIC_IP}:25577"\nmotd = "Edge"\nshow-max-players = 100\nonline-mode = true\nplayer-info-forwarding-mode = "modern"\n`,
        },
      },
    })
    apiMocks.put.mockResolvedValue({ data: { success: true } })

    const velView = renderWithProviders(
      <ProxyConfigEditor serverId="srv-v" software="velocity" editMode="form" />,
    )
    const bindInput = await screen.findByDisplayValue(`${TEST_PUBLIC_IP}:25577`)
    fireEvent.change(bindInput, { target: { value: `${TEST_PUBLIC_IP}:25578` } })
    const maxInput = screen.getByDisplayValue('100')
    fireEvent.change(maxInput, { target: { value: '500' } })
    fireEvent.click(screen.getByLabelText('Online mode'))
    fireEvent.click(screen.getByRole('button', { name: /^Reset$/i }))
    expect(screen.getByDisplayValue(`${TEST_PUBLIC_IP}:25577`)).toBeInTheDocument()

    // Save raw Velocity mode
    velView.rerender(<ProxyConfigEditor serverId="srv-v" software="velocity" editMode="raw" />)
    const velRaw = screen.getByRole('textbox')
    fireEvent.change(velRaw, {
      target: {
        value: `bind = "${TEST_PUBLIC_IP}:25579"\nmotd = "RawVel"\nshow-max-players = 300\nonline-mode = false\nplayer-info-forwarding-mode = "legacy"\n`,
      },
    })
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith(
        '/api/servers/srv-v/files/content',
        expect.objectContaining({ content: expect.stringContaining('RawVel') }),
      )
    })
    velView.unmount()

    // BungeeCord form fields: host, motd, max_players, online_mode, ip_forward, save
    apiMocks.get.mockResolvedValueOnce({
      data: {
        data: {
          content: `online_mode: true\nip_forward: false\nlisteners:\n  - motd: "OldBungee"\n    host: ${TEST_PUBLIC_IP}:25577\n    max_players: 50\n`,
        },
      },
    })
    const bungeeView = renderWithProviders(
      <ProxyConfigEditor serverId="srv-b" software="bungeecord" editMode="form" />,
    )
    const hostInput = await screen.findByDisplayValue(`${TEST_PUBLIC_IP}:25577`)
    fireEvent.change(hostInput, { target: { value: `${TEST_PUBLIC_IP}:25580` } })
    fireEvent.change(screen.getByDisplayValue('OldBungee'), { target: { value: 'NewBungee' } })
    fireEvent.change(screen.getByDisplayValue('50'), { target: { value: '120' } })
    fireEvent.click(screen.getByLabelText('Online mode'))
    fireEvent.click(screen.getByLabelText('IP forwarding'))
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))

    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith(
        '/api/servers/srv-b/files/content',
        expect.objectContaining({
          path: 'config.yml',
          content: expect.stringContaining('NewBungee'),
        }),
      )
    })
    bungeeView.unmount()

    // Deprecated ConfigFileBanner wrapper renders notices
    renderWithProviders(<ConfigFileBanner existed={false} filename="demo.yml" isRunning extra="Extra note" />)
    expect(screen.getByText(/was not found on disk/i)).toBeInTheDocument()
    expect(screen.getByText('Extra note')).toBeInTheDocument()
  })

  it('handles PropertiesEditor load error, boolean toggles, and numeric edits', async () => {
    apiMocks.get.mockRejectedValueOnce(makeAxiosHttpError(500, 'Broken'))
    const errView = renderWithProviders(
      <PropertiesEditor serverId="srv-1" editMode="form" />,
    )
    expect(await screen.findByText('Failed to load config file')).toBeInTheDocument()
    errView.unmount()

    apiMocks.get.mockResolvedValueOnce({
      data: {
        data: {
          content: [
            'motd=Classic',
            'max-players=20',
            'pvp=true',
            'online-mode=true',
            'white-list=false',
            'enforce-whitelist=false',
            'hardcore=false',
            'gamemode=survival',
            'difficulty=normal',
            'view-distance=10',
            'simulation-distance=10',
            'spawn-protection=16',
            'server-port=25565',
            'level-name=world',
          ].join('\n'),
        },
      },
    })
    apiMocks.put.mockResolvedValue({ data: { success: true } })

    renderWithProviders(<PropertiesEditor serverId="srv-1" editMode="form" />)
    expect(await screen.findByDisplayValue('Classic')).toBeInTheDocument()
    fireEvent.click(screen.getByLabelText('PvP'))
    fireEvent.change(screen.getByDisplayValue('20'), { target: { value: '64' } })
    fireEvent.click(screen.getByRole('button', { name: /Save Changes/i }))

    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith(
        '/api/servers/srv-1/files/content',
        expect.objectContaining({
          content: expect.stringContaining('pvp=false'),
        }),
      )
    })
  })
})
