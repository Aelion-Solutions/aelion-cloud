import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { ServerSoftware } from '@aelion/shared'
import { ResourceTagEditor, TagChip } from '@/components/tags/resource-tag-editor'
import { GroupNodeSelector } from '@/components/group-node-selector'
import {
  ProxyRegistrationFields,
  readProxyRegistrationRole,
  DEFAULT_PROXY_ROLE,
} from '@/components/proxy-registration-fields'
import {
  GroupProxyRegistrationFields,
  DEFAULT_GROUP_PROXY_ROLE,
} from '@/components/group-proxy-registration-fields'
import { TemplateVariablesPanel } from '@/components/template-variables-panel'
import { renderWithProviders } from '../utils/render'
import { getTestMocks } from '../vitest.mocks'
import { createFastQueryClient, ensureRadixDomMocks } from '../w2-admin/helpers'

describe('Wave F3D Vantage shared components', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    ensureRadixDomMocks()
  })

  it('renders TagChip contrast and ResourceTagEditor create, toggle, remove, and error paths', async () => {
    const onRemove = vi.fn()
    const { unmount } = renderWithProviders(
      <>
        <TagChip tag={{ name: 'LightTag', color: '#fbca04' }} onRemove={onRemove} />
        <TagChip tag={{ name: 'ShortHex', color: '#fff' }} />
      </>,
    )

    expect(screen.getByText('LightTag')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Remove LightTag' }))
    expect(onRemove).toHaveBeenCalledTimes(1)
    unmount()

    const allTags = [
      { id: 't1', name: 'EU', color: '#0075ca' },
      { id: 't2', name: 'Production', color: '#0e8a16' },
    ]
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/tags') return { data: { data: allTags } }
      if (url === '/api/groups/g1/tags') return { data: { data: [allTags[0]] } }
      return { data: { data: [] } }
    })
    apiMocks.put.mockResolvedValue({ data: { data: allTags } })
    apiMocks.post.mockResolvedValue({
      data: { data: { id: 't3', name: 'Canary', color: '#7057ff' } },
    })

    renderWithProviders(
      <ResourceTagEditor resourceType="groups" resourceId="g1" canEdit />,
      { queryClient: createFastQueryClient() },
    )

    expect(await screen.findByText('EU')).toBeInTheDocument()

    // Open tags popover, toggle a tag, pick a color, and create & apply a new tag
    fireEvent.click(screen.getByRole('button', { name: /Tags/i }))
    fireEvent.click(await screen.findByText('Production'))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/groups/g1/tags', { tagIds: ['t1', 't2'] })
    })

    fireEvent.click(screen.getByRole('button', { name: 'Color #7057ff' }))
    fireEvent.change(screen.getByLabelText('New tag'), { target: { value: 'Canary' } })
    fireEvent.click(screen.getByRole('button', { name: /Create & apply/i }))
    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/tags', {
        name: 'Canary',
        color: '#7057ff',
      })
      expect(toastMocks.success).toHaveBeenCalledWith('Tag created')
    })

    // Error handling on create & update
    apiMocks.post.mockRejectedValueOnce(new Error('dup'))
    fireEvent.change(screen.getByLabelText('New tag'), { target: { value: 'Dup' } })
    fireEvent.click(screen.getByRole('button', { name: /Create & apply/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to create tag')
    })

    apiMocks.put.mockRejectedValueOnce(new Error('save err'))
    fireEvent.click(screen.getByRole('button', { name: 'Remove EU' }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to update tags')
    })
  })

  it('filters, selects, and removes nodes in GroupNodeSelector', async () => {
    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/nodes') {
        return {
          data: {
            data: [
              { id: 'n1', name: 'eu-central-01' },
              { id: 'n2', name: 'us-east-01' },
            ],
          },
        }
      }
      return { data: { data: [] } }
    })

    const onChange = vi.fn()
    renderWithProviders(
      <GroupNodeSelector
        value={{ preferredNodes: ['n1'], excludeNodes: [] }}
        onChange={onChange}
      />,
      { queryClient: createFastQueryClient() },
    )

    expect(await screen.findByText('eu-central-01')).toBeInTheDocument()

    // Open preferred nodes popover, filter, and select us-east-01
    const preferredTrigger = screen.getByRole('button', { name: /1 node selected/i })
    fireEvent.click(preferredTrigger)
    const filterInput = await screen.findByLabelText('Filter preferred nodes')
    fireEvent.change(filterInput, { target: { value: 'us-east' } })
    fireEvent.click(screen.getByText('us-east-01'))
    expect(onChange).toHaveBeenCalledWith({
      preferredNodes: ['n1', 'n2'],
      excludeNodes: [],
    })

    // Empty search result message
    fireEvent.change(filterInput, { target: { value: 'nonexistent-node' } })
    expect(screen.getByText('No matching nodes')).toBeInTheDocument()

    // Remove selected chip via explicit aria-label
    fireEvent.click(screen.getByRole('button', { name: 'Remove eu-central-01' }))
    expect(onChange).toHaveBeenCalledWith({ preferredNodes: [], excludeNodes: [] })
  })

  it('selects proxies and roles in ProxyRegistrationFields and GroupProxyRegistrationFields', async () => {
    expect(DEFAULT_PROXY_ROLE).toBe('backend')
    expect(DEFAULT_GROUP_PROXY_ROLE).toBe('lobby')
    expect(readProxyRegistrationRole('try')).toBe('try')

    apiMocks.get.mockImplementation(async (url: string) => {
      if (url === '/api/servers') {
        return {
          data: {
            data: [
              { id: 'px-1', name: 'Velocity-EU', software: ServerSoftware.VELOCITY },
              { id: 'px-2', name: 'Bungee-US', software: 'bungeecord' },
              { id: 'gm-1', name: 'Lobby-01', software: 'paper' },
              { id: 'gm-2', name: 'Broken-01', software: 'invalid_software' },
            ],
          },
        }
      }
      return { data: { data: [] } }
    })

    const onChange = vi.fn()
    renderWithProviders(
      <GroupProxyRegistrationFields
        value={{ proxyServerId: 'px-1', proxyRole: 'lobby' }}
        onChange={onChange}
      />,
      { queryClient: createFastQueryClient() },
    )

    // Switch proxy server after async query resolves
    const proxyTrigger = await screen.findByLabelText('Proxy server')
    await waitFor(() => expect(proxyTrigger).not.toBeDisabled())
    fireEvent.click(proxyTrigger)
    fireEvent.click(await screen.findByRole('option', { name: 'Bungee-US' }))
    expect(onChange).toHaveBeenCalledWith({ proxyServerId: 'px-2', proxyRole: 'lobby' })

    // Clear proxy back to None
    fireEvent.click(proxyTrigger)
    fireEvent.click(await screen.findByRole('option', { name: 'None' }))
    expect(onChange).toHaveBeenCalledWith({ proxyServerId: '', proxyRole: 'lobby' })

    // Change proxy role
    const roleTrigger = screen.getByLabelText('Proxy role')
    fireEvent.click(roleTrigger)
    fireEvent.click(await screen.findByRole('option', { name: /Backend/i }))
    expect(onChange).toHaveBeenCalledWith({ proxyServerId: 'px-1', proxyRole: 'backend' })

    // Direct ProxyRegistrationFields export works cleanly
    renderWithProviders(
      <ProxyRegistrationFields
        value={{ proxyServerId: '', proxyRole: 'backend' }}
        onChange={vi.fn()}
        disabled
      />,
      { queryClient: createFastQueryClient() },
    )
  })

  it('switches categories cleanly in TemplateVariablesPanel', async () => {
    const onInsert = vi.fn()
    renderWithProviders(<TemplateVariablesPanel content="" onInsert={onInsert} />)

    fireEvent.click(screen.getByRole('button', { name: /Variables/i }))
    const networkTab = await screen.findByRole('tab', { name: /Network/i })
    fireEvent.click(networkTab)
    expect(networkTab).toHaveAttribute('aria-selected', 'true')
  })
})
