import { describe, expect, it } from 'vitest'
import {
  collectFilesFromDataTransfer,
  collectFilesFromFileList,
} from '@/lib/collect-dropped-files'

function makeFile(name: string, webkitRelativePath = ''): File {
  const file = new File(['content'], name, { type: 'text/plain' })
  if (webkitRelativePath) {
    Object.defineProperty(file, 'webkitRelativePath', { value: webkitRelativePath })
  }
  return file
}

describe('collect-dropped-files', () => {
  it('recursively collects files from nested FileSystemDirectoryEntry items', async () => {
    const leafFile = makeFile('config.yml')
    const rootFile = makeFile('server.properties')

    const nestedFileEntry = {
      isFile: true,
      isDirectory: false,
      name: 'config.yml',
      file: (cb: (f: File) => void) => cb(leafFile),
    }

    let readCount = 0
    const dirEntry = {
      isFile: false,
      isDirectory: true,
      name: 'plugins',
      createReader: () => ({
        readEntries: (cb: (entries: unknown[]) => void) => {
          readCount += 1
          cb(readCount === 1 ? [nestedFileEntry] : [])
        },
      }),
    }

    const ignoredEntry = { isFile: false, isDirectory: false, name: 'weird' }

    const dataTransfer = {
      items: [
        { kind: 'string', getAsFile: () => null },
        { kind: 'file', webkitGetAsEntry: () => dirEntry, getAsFile: () => null },
        { kind: 'file', webkitGetAsEntry: () => ignoredEntry, getAsFile: () => null },
        { kind: 'file', webkitGetAsEntry: () => null, getAsFile: () => null },
        { kind: 'file', webkitGetAsEntry: () => null, getAsFile: () => rootFile },
      ],
      files: [],
    } as unknown as DataTransfer

    const collected = await collectFilesFromDataTransfer(dataTransfer)
    expect(collected).toEqual([
      { file: leafFile, relativePath: 'plugins/config.yml' },
      { file: rootFile, relativePath: 'server.properties' },
    ])
  })

  it('falls back to dataTransfer.files when items produce no files', async () => {
    const fallbackFile = makeFile('eula.txt', '\\root\\eula.txt')
    const dataTransfer = {
      items: [],
      files: [fallbackFile],
    } as unknown as DataTransfer

    const collected = await collectFilesFromDataTransfer(dataTransfer)
    expect(collected).toEqual([{ file: fallbackFile, relativePath: 'root/eula.txt' }])
  })

  it('normalizes paths from FileList / File[]', () => {
    const f1 = makeFile('a.yml', '/plugins\\a.yml')
    const f2 = makeFile('b.yml')

    expect(collectFilesFromFileList([f1, f2])).toEqual([
      { file: f1, relativePath: 'plugins/a.yml' },
      { file: f2, relativePath: 'b.yml' },
    ])
  })
})
