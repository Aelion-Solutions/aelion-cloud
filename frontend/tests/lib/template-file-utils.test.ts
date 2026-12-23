import { describe, expect, it } from 'vitest'
import {
  buildFileTree,
  countChildren,
  findNodeByPath,
} from '@/components/file-browser/utils'
import type { FileBrowserEntry } from '@/components/file-browser/types'
import { joinPath, parentDir, renamePath } from '@/components/file-browser/types'

function file(path: string, isDirectory: boolean, size: number): FileBrowserEntry {
  return { name: path.split('/').pop() || path, path, isDirectory, size }
}

const files: FileBrowserEntry[] = [
  file('plugins', true, 0),
  file('plugins/Essentials.jar', false, 1024),
  file('server.properties', false, 256),
]

describe('buildFileTree', () => {
  it('builds nested template paths used by the editor tree', () => {
    const tree = buildFileTree(files)
    const plugins = findNodeByPath(tree, 'plugins')

    expect(plugins?.isDirectory).toBe(true)
    expect(plugins?.dirSize).toBe(1024)
    expect(findNodeByPath(tree, 'plugins/Essentials.jar')?.file?.size).toBe(1024)
    expect(findNodeByPath(tree, 'server.properties')?.file?.size).toBe(256)
  })

  it('handles out-of-order API paths by sorting depth-first', () => {
    const shuffled: FileBrowserEntry[] = [
      file('configs/paper.yml', false, 100),
      file('configs', true, 0),
    ]

    const tree = buildFileTree(shuffled)
    const configs = findNodeByPath(tree, 'configs')

    expect(configs?.isDirectory).toBe(true)
    expect(findNodeByPath(tree, 'configs/paper.yml')?.file?.size).toBe(100)
  })
})

describe('countChildren', () => {
  it('counts nested files and folders', () => {
    const tree = buildFileTree(files)
    const plugins = findNodeByPath(tree, 'plugins')
    expect(plugins).toBeTruthy()
    expect(countChildren(plugins!)).toEqual({ files: 1, folders: 0 })
  })
})

describe('path helpers', () => {
  it('renames within the same parent', () => {
    expect(parentDir('plugins/a.jar')).toBe('plugins')
    expect(joinPath('plugins', 'b.jar')).toBe('plugins/b.jar')
    expect(renamePath('plugins/a.jar', 'c.jar')).toBe('plugins/c.jar')
  })
})
