import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { ModulesTab } from '@/app/(dashboard)/servers/[id]/_components/modules-tab'
import { GroupModulesDialog } from '@/components/dialogs/group-modules-dialog'
import { TemplateModulesDialog } from '@/components/dialogs/template-modules-dialog'
import {
  applyModuleOverrides,
  diffModuleOverrides,
  sameModuleList,
  type GroupModules,
  type ModuleOption,
  type ServerModules,
} from '@/lib/modules'
import { resetAuthStore, seedAuthUser } from '../utils/auth'
import { testAdmin } from '../utils/fixtures'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'

const signs = { id: 'aelion-signs', required: false }
const party = { id: 'aelion-party', required: true }
const nick = { id: 'aelion-nick', required: false }

const option = (id: string, name: string, extra: Partial<ModuleOption> = {}): ModuleOption => ({
  id,
  name,
  description: '',
  custom: false,
  softwares: ['paper'],
  approvedVersion: '1.0.0',
  latestVersion: '1.0.0',
  updateAvailable: false,
  ...extra,
})

const options = [
  option('aelion-signs', 'Signs', { latestVersion: '1.1.0', updateAvailable: true }),
  option('aelion-party', 'Party'),
  option('aelion-nick', 'Nick'),
]

const serverModules = (extra: Partial<ServerModules> = {}): ServerModules => ({
  managed: true,
  groupId: null,
  templateId: null,
  templateName: null,
  list: [signs],
  modules: [],
  pending: false,
  syncedAt: '',
  error: '',
  report: null,
  ...extra,
})

const { apiMocks } = getTestMocks()

function mockApi(path: string, data: unknown) {
  apiMocks.get.mockImplementation((url: string) => {
    if (url === '/api/plugins/modules') {
      return Promise.resolve({ data: { success: true, data: { modules: options } } })
    }
    if (url === path) return Promise.resolve({ data: { success: true, data } })
    return Promise.reject(new Error(`unexpected ${url}`))
  })
  apiMocks.put.mockResolvedValue({ data: { success: true, data } })
}

beforeEach(() => {
  vi.clearAllMocks()
  resetAuthStore()
  seedAuthUser(testAdmin)
})

describe('module lists of a group', () => {
  it('saves only what differs from the template', () => {
    expect(diffModuleOverrides([signs, party], [signs, nick])).toEqual({
      add: [nick],
      remove: ['aelion-party'],
    })
    const required = { ...signs, required: true }
    expect(diffModuleOverrides([signs], [required])).toEqual({ add: [required], remove: [] })
    expect(diffModuleOverrides([signs, party], [party, signs])).toBeNull()
  })

  it('gives back the selection it was made from', () => {
    const base = [signs, party]
    const selection = [{ ...signs, required: true }, nick]
    const result = applyModuleOverrides(base, diffModuleOverrides(base, selection))
    expect(sameModuleList(result, selection)).toBe(true)
  })

  it('tells an empty list from no list', () => {
    expect(sameModuleList([], null)).toBe(false)
    expect(sameModuleList(null, null)).toBe(true)
  })
})

describe('ModulesTab', () => {
  const path = '/api/servers/srv-1/modules'

  it('shows the chosen version next to the one on the server', async () => {
    mockApi(
      path,
      serverModules({
        pending: true,
        modules: [
          {
            id: 'aelion-party',
            name: 'Party',
            required: true,
            version: '2.0.0',
            runningVersion: '1.9.0',
            origin: 'server',
            status: 'pending',
            reason: '',
          },
          {
            id: 'aelion-signs',
            name: 'Signs',
            required: false,
            version: '1.0.0',
            runningVersion: '1.0.0',
            origin: 'server',
            status: 'failed',
            reason: 'needs aelion-npcs',
          },
        ],
        report: { aeroVersion: '0.7.0', moduleApi: 1, reportedAt: '' },
      }),
    )
    renderWithProviders(<ModulesTab serverId="srv-1" />)

    const row = (await screen.findByText('2.0.0')).closest('tr')
    expect(row).toHaveTextContent('1.9.0')
    expect(row).toHaveTextContent('At next start')
    expect(screen.getByText('needs aelion-npcs')).toBeInTheDocument()
    expect(screen.getByText('Failed to load')).toBeInTheDocument()
    expect(screen.getByText(/Aero 0\.7\.0/)).toBeInTheDocument()
    expect(screen.getByText(/Restart the server/)).toBeInTheDocument()
  })

  it('saves a changed list, and removes it with null', async () => {
    mockApi(path, serverModules())
    renderWithProviders(<ModulesTab serverId="srv-1" />)

    expect(screen.queryByText('Save changes')).not.toBeInTheDocument()
    fireEvent.click(await screen.findByLabelText('Nick'))
    fireEvent.click(screen.getByText('Save changes'))
    await waitFor(() => expect(apiMocks.put).toHaveBeenCalledWith(path, { modules: [signs, nick] }))

    await waitFor(() => expect(screen.queryByText('Save changes')).not.toBeInTheDocument())
    fireEvent.click(screen.getByText('Remove list'))
    fireEvent.click(screen.getByText('Save changes'))
    await waitFor(() => expect(apiMocks.put).toHaveBeenLastCalledWith(path, { modules: null }))
  })

  it('has no list to edit for a server in a group', async () => {
    mockApi(path, serverModules({ groupId: 'group-1', list: null }))
    renderWithProviders(<ModulesTab serverId="srv-1" />)

    expect(await screen.findByText(/gets its modules from its group/)).toBeInTheDocument()
    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument()
    expect(screen.queryByText('Create module list')).not.toBeInTheDocument()
  })

  it('is read-only without the update permission', async () => {
    seedAuthUser({ ...testAdmin, role: 'viewer', permissions: ['servers.read'] })
    mockApi(path, serverModules())
    renderWithProviders(<ModulesTab serverId="srv-1" />)

    expect(await screen.findByLabelText('Signs')).toBeDisabled()
    expect(screen.queryByText('Remove list')).not.toBeInTheDocument()
    expect(screen.queryByText('Update to 1.1.0')).not.toBeInTheDocument()
  })

  it('approves a new version', async () => {
    mockApi(path, serverModules())
    renderWithProviders(<ModulesTab serverId="srv-1" />)

    fireEvent.click(await screen.findByText('Update to 1.1.0'))
    await waitFor(() =>
      expect(apiMocks.put).toHaveBeenCalledWith('/api/plugins/modules/aelion-signs/version', {
        version: '1.1.0',
      }),
    )
  })
})

describe('GroupModulesDialog', () => {
  it('marks differences, lists servers and saves the overrides', async () => {
    const path = '/api/groups/group-1/modules'
    const data: GroupModules = {
      managed: true,
      templateId: 'tpl-1',
      templateName: 'Lobby',
      templateModules: [signs, party],
      overrides: { add: [], remove: ['aelion-party'] },
      base: [signs, party],
      servers: [
        { id: 'srv-1', name: 'lobby-1', pending: false, error: '', problems: ['Signs'] },
        { id: 'srv-2', name: 'lobby-2', pending: false, error: '', problems: [] },
      ],
    }
    mockApi(path, data)
    renderWithProviders(
      <GroupModulesDialog groupId="group-1" groupName="Lobbies" open onOpenChange={vi.fn()} />,
    )

    expect(await screen.findByText('Removed in this group')).toBeInTheDocument()
    expect(screen.getAllByText('Paper')).toHaveLength(options.length)
    expect(screen.getByLabelText('Party')).not.toBeChecked()
    expect(screen.getByText('Problem with Signs')).toBeInTheDocument()
    expect(screen.getByText('Up to date')).toBeInTheDocument()

    fireEvent.click(screen.getByLabelText('Nick'))
    fireEvent.click(screen.getByText('Save changes'))
    await waitFor(() =>
      expect(apiMocks.put).toHaveBeenCalledWith(path, {
        overrides: { add: [nick], remove: ['aelion-party'] },
      }),
    )
  })

  it('clears the overrides when the group matches the template again', async () => {
    const path = '/api/groups/group-1/modules'
    mockApi(path, {
      managed: true,
      templateId: 'tpl-1',
      templateName: 'Lobby',
      templateModules: [party],
      overrides: { add: [], remove: ['aelion-party'] },
      base: [party],
      servers: [],
    } satisfies GroupModules)
    renderWithProviders(
      <GroupModulesDialog groupId="group-1" groupName="Lobbies" open onOpenChange={vi.fn()} />,
    )

    fireEvent.click(await screen.findByLabelText('Party'))
    fireEvent.click(screen.getByText('Save changes'))
    await waitFor(() => expect(apiMocks.put).toHaveBeenCalledWith(path, { overrides: null }))
  })
})

describe('GroupModulesDialog after a template change', () => {
  it('can drop a difference that the template now has itself', async () => {
    const path = '/api/groups/group-1/modules'
    mockApi(path, {
      managed: true,
      templateId: 'tpl-1',
      templateName: 'Lobby',
      templateModules: [signs],
      overrides: { add: [signs], remove: [] },
      base: [signs],
      servers: [],
    } satisfies GroupModules)
    renderWithProviders(
      <GroupModulesDialog groupId="group-1" groupName="Lobbies" open onOpenChange={vi.fn()} />,
    )

    await screen.findByLabelText('Signs')
    fireEvent.click(screen.getByText('Save changes'))
    await waitFor(() => expect(apiMocks.put).toHaveBeenCalledWith(path, { overrides: null }))
  })
})

describe('TemplateModulesDialog', () => {
  it('starts a list for a template that has none', async () => {
    const path = '/api/templates/tpl-1/modules'
    mockApi(path, { modules: null })
    renderWithProviders(
      <TemplateModulesDialog templateId="tpl-1" templateName="Lobby" open onOpenChange={vi.fn()} />,
    )

    expect(await screen.findByText(/has no module list/)).toBeInTheDocument()
    fireEvent.click(screen.getByText('Create module list'))
    fireEvent.click(await screen.findByLabelText('Party'))
    fireEvent.click(screen.getByLabelText('Party is required'))
    fireEvent.click(screen.getByText('Save changes'))
    await waitFor(() => expect(apiMocks.put).toHaveBeenCalledWith(path, { modules: [party] }))
  })
})
