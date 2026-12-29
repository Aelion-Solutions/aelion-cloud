import { fireEvent, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { FileBrowser } from '@/components/file-browser/FileBrowser'
import type { FileBrowserEntry } from '@/components/file-browser/types'
import { renderWithProviders } from '../utils/render'
import { installRadixDomMocks, makeFileAdapter } from '../w2-dialogs/helpers'

const dir = (path: string): FileBrowserEntry => ({
  name: path.split('/').pop() ?? path,
  path,
  isDirectory: true,
  size: 0,
})
const file = (path: string, size = 10): FileBrowserEntry => ({ ...dir(path), isDirectory: false, size })

function setup(tree: Record<string, FileBrowserEntry[]>) {
  const adapter = {
    ...makeFileAdapter([]),
    lazy: true,
    list: vi.fn(async (path = '') => {
      if (!tree[path]) throw new Error(`no such folder: ${path}`)
      return { files: tree[path] }
    }),
  }
  renderWithProviders(<FileBrowser adapter={adapter} queryKey={['server-files', 's1']} />)
  const requested = () => adapter.list.mock.calls.map(([path]) => path ?? '')
  return { adapter, requested }
}

/** The row in the tree. The name can also be in the breadcrumbs and in the status line. */
function row(name: string): HTMLElement {
  const match = screen.getAllByText(name).find((el) => el.closest('[draggable]'))
  if (!match) throw new Error(`no row ${name}`)
  return match
}

describe('FileBrowser with folders loaded on demand', () => {
  beforeEach(() => {
    installRadixDomMocks()
    vi.clearAllMocks()
  })

  it('requests a folder only when it is opened', async () => {
    const { requested } = setup({
      '': [dir('world'), dir('plugins'), file('eula.txt')],
      plugins: [dir('plugins/LuckPerms'), file('plugins/lp.jar')],
    })
    expect(await screen.findByText('eula.txt')).toBeInTheDocument()
    expect(requested()).toEqual([''])

    fireEvent.click(screen.getByText('plugins'))
    expect(await screen.findByText('lp.jar')).toBeInTheDocument()
    expect(requested()).toEqual(['', 'plugins'])

    // Closing and opening again uses what is already loaded.
    fireEvent.click(row('plugins'))
    await waitFor(() => expect(screen.queryByText('lp.jar')).not.toBeInTheDocument())
    fireEvent.click(row('plugins'))
    expect(await screen.findByText('lp.jar')).toBeInTheDocument()
    expect(requested()).toEqual(['', 'plugins'])
  })

  it('refreshes the root and every opened folder', async () => {
    const tree = { '': [dir('plugins')], plugins: [file('plugins/a.jar')] }
    setup(tree)
    fireEvent.click(await screen.findByText('plugins'))
    expect(await screen.findByText('a.jar')).toBeInTheDocument()

    tree[''] = [dir('plugins'), file('new.txt')]
    tree.plugins = [file('plugins/b.jar')]
    fireEvent.click(screen.getByRole('button', { name: 'Refresh files' }))
    expect(await screen.findByText('b.jar')).toBeInTheDocument()
    expect(await screen.findByText('new.txt')).toBeInTheDocument()
    expect(screen.queryByText('a.jar')).not.toBeInTheDocument()
  })

  it('keeps the rest usable when one folder fails and retries only that folder', async () => {
    const tree: Record<string, FileBrowserEntry[]> = { '': [dir('locked'), file('eula.txt')] }
    const { requested } = setup(tree)
    fireEvent.click(await screen.findByText('locked'))
    expect(await screen.findByText('Failed to load this folder')).toBeInTheDocument()
    expect(screen.getByText('eula.txt')).toBeInTheDocument()

    tree.locked = [file('locked/inside.txt')]
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }))
    expect(await screen.findByText('inside.txt')).toBeInTheDocument()
    expect(requested().filter((path) => path === '')).toHaveLength(1)
  })

  it('shows empty folders as empty and does not claim totals it does not know', async () => {
    setup({ '': [dir('logs'), file('eula.txt')], logs: [] })
    fireEvent.click(await screen.findByText('logs'))
    expect(await screen.findByText('This folder is empty')).toBeInTheDocument()
    expect(screen.queryByText('Size')).not.toBeInTheDocument()
  })

  it('stops requesting a folder after it was deleted', async () => {
    const tree: Record<string, FileBrowserEntry[]> = {
      '': [dir('old'), file('eula.txt')],
      old: [file('old/a.txt')],
    }
    const { adapter, requested } = setup(tree)
    adapter.delete = vi.fn(async () => {
      delete tree.old
      tree[''] = [file('eula.txt')]
    })
    fireEvent.click(await screen.findByText('old'))
    expect(await screen.findByText('a.txt')).toBeInTheDocument()

    fireEvent.contextMenu(row('old'))
    fireEvent.click(await screen.findByRole('menuitem', { name: 'Delete' }))
    fireEvent.click(await screen.findByRole('button', { name: 'Delete' }))
    await waitFor(() => expect(screen.queryByText('a.txt')).not.toBeInTheDocument())
    await waitFor(() => expect(requested().filter((path) => path === '')).toHaveLength(2))
    expect(requested().filter((path) => path === 'old')).toHaveLength(1)

    // A new folder with the same name starts closed and loads when it is opened.
    tree[''] = [dir('old'), file('eula.txt')]
    tree.old = [file('old/b.txt')]
    fireEvent.click(screen.getByRole('button', { name: 'Refresh files' }))
    fireEvent.click(await screen.findByText('old'))
    expect(await screen.findByText('b.txt')).toBeInTheDocument()
  })

  it('says that the filter covers opened folders only', async () => {
    setup({ '': [dir('plugins'), file('eula.txt')] })
    await screen.findByText('eula.txt')
    fireEvent.change(screen.getByLabelText('Filter files'), { target: { value: 'eula' } })
    expect(screen.getByText('The filter covers the folders you have opened')).toBeInTheDocument()
  })
})
