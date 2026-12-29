import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  createServerFileAdapter,
  createTemplateFileAdapter,
} from '@/components/file-browser/adapters'
import { getTestMocks } from '../vitest.mocks'

describe('file-browser adapters', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    vi.stubGlobal('URL', {
      createObjectURL: vi.fn(() => 'blob:mock-url'),
      revokeObjectURL: vi.fn(),
    })
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('supports full template file adapter operations (array & object list, CRUD, upload, download, ZIP)', async () => {
    const adapter = createTemplateFileAdapter('tpl-1')

    // Object shape list
    apiMocks.get.mockResolvedValueOnce({
      data: {
        data: {
          files: [
            { path: 'plugins', isDirectory: true, size: 0 },
            { path: 'plugins/a.yml', isDirectory: false, size: 120, uploadedAt: '2026-06-01', checksum: 'abc' },
          ],
          fileCount: 1,
          totalSize: 120,
        },
      },
    })
    const objList = await adapter.list()
    expect(objList.fileCount).toBe(1)
    expect(objList.files[1]).toMatchObject({ name: 'a.yml', size: 120, checksum: 'abc' })

    // Array shape list
    apiMocks.get.mockResolvedValueOnce({
      data: {
        data: [{ path: 'eula.txt', size: 10, modifiedAt: '2026-06-02' }],
      },
    })
    const arrList = await adapter.list()
    expect(arrList.fileCount).toBe(1)
    expect(arrList.totalSize).toBe(10)

    apiMocks.get.mockResolvedValueOnce({ data: { data: { content: 'eula=true' } } })
    expect(await adapter.readContent('eula.txt')).toEqual({ content: 'eula=true' })

    apiMocks.put.mockResolvedValueOnce({ data: {} })
    await adapter.writeContent('eula.txt', 'eula=true')
    expect(apiMocks.put).toHaveBeenCalledWith('/api/templates/tpl-1/files/eula.txt/content', {
      content: 'eula=true',
    })

    apiMocks.post.mockResolvedValue({ data: { data: { uploadedCount: 1 } } })
    await adapter.mkdir('plugins')
    await adapter.move('a.txt', 'b.txt')
    await adapter.copy('b.txt', 'c.txt')
    expect(apiMocks.post).toHaveBeenCalledWith('/api/templates/tpl-1/files/folder', { path: 'plugins' })
    expect(apiMocks.post).toHaveBeenCalledWith('/api/templates/tpl-1/files/move', {
      sourcePath: 'a.txt',
      destPath: 'b.txt',
      targetPath: 'b.txt',
    })
    expect(apiMocks.post).toHaveBeenCalledWith('/api/templates/tpl-1/files/copy', {
      sourcePath: 'b.txt',
      destPath: 'c.txt',
      targetPath: 'c.txt',
    })

    apiMocks.delete.mockResolvedValueOnce({ data: {} })
    await adapter.delete('c.txt')
    expect(apiMocks.delete).toHaveBeenCalledWith('/api/templates/tpl-1/files/c.txt')

    const progress = vi.fn()
    const uploadResult = await adapter.upload(
      [{ file: new File(['x'], 'x.yml'), relativePath: 'x.yml' }],
      {
        selectedPath: 'plugins',
        existingFiles: [{ name: 'plugins', path: 'plugins', isDirectory: true, size: 0 }],
        onProgress: progress,
      },
    )
    expect(uploadResult).toEqual({ uploadedCount: 1 })
    expect(progress).toHaveBeenCalledWith({ uploadedFiles: 1, totalFiles: 1, percent: 100 })

    apiMocks.get.mockResolvedValueOnce({ data: 'blob-bytes' })
    await adapter.download('plugins/x.yml')
    expect(URL.createObjectURL).toHaveBeenCalled()
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:mock-url')

    apiMocks.post.mockResolvedValueOnce({ data: 'zip-bytes' })
    await adapter.downloadZip(['plugins/x.yml'])
    apiMocks.post.mockResolvedValueOnce({ data: 'zip-bytes' })
    await adapter.downloadZip(['a.yml', 'b.yml'])

    apiMocks.post.mockResolvedValueOnce({ data: {} })
    await adapter.extractZip(new File(['zip'], 'pack.zip'), 'plugins', { clearExisting: true })
    expect(apiMocks.post).toHaveBeenLastCalledWith(
      '/api/templates/tpl-1/files/extract-zip',
      expect.any(FormData),
      expect.any(Object),
    )
  })

  it('lists one server directory per request and supports mutations', async () => {
    const adapter = createServerFileAdapter('srv-9')

    apiMocks.get.mockResolvedValueOnce({
      data: {
        data: [
          { name: 'plugins', path: 'plugins', type: 'directory', size: 0 },
          { name: 'eula.txt', path: 'eula.txt', type: 'file', size: 12, modified: '2026-06-01' },
        ],
      },
    })
    const root = await adapter.list()
    expect(root.files.map((f) => [f.path, f.isDirectory])).toEqual([
      ['plugins', true],
      ['eula.txt', false],
    ])
    expect(apiMocks.get).toHaveBeenCalledTimes(1)

    apiMocks.get.mockResolvedValueOnce({
      data: {
        data: [{ name: 'luckperms.jar', path: 'plugins/luckperms.jar', type: 'file', size: 500 }],
      },
    })
    const plugins = await adapter.list('plugins')
    expect(plugins.files.map((f) => f.path)).toEqual(['plugins/luckperms.jar'])
    expect(apiMocks.get).toHaveBeenLastCalledWith('/api/servers/srv-9/files', {
      params: { path: 'plugins' },
    })

    apiMocks.get.mockResolvedValueOnce({ data: { data: { content: 'pvp=true' } } })
    expect(await adapter.readContent('server.properties')).toEqual({ content: 'pvp=true' })

    apiMocks.put.mockResolvedValueOnce({ data: {} })
    await adapter.writeContent('server.properties', 'pvp=false')
    expect(apiMocks.put).toHaveBeenCalledWith('/api/servers/srv-9/files/content', {
      path: 'server.properties',
      content: 'pvp=false',
      encoding: 'utf-8',
    })

    apiMocks.post.mockResolvedValue({ data: { data: { uploadedCount: 1 } } })
    await adapter.mkdir('worlds')
    await adapter.move('a', 'b')
    await adapter.copy('b', 'c')
    expect(apiMocks.post).toHaveBeenCalledWith('/api/servers/srv-9/files/directories', { path: 'worlds' })

    apiMocks.delete.mockResolvedValueOnce({ data: {} })
    await adapter.delete('c')
    expect(apiMocks.delete).toHaveBeenCalledWith('/api/servers/srv-9/files', { params: { path: 'c' } })

    await adapter.upload([{ file: new File(['x'], 'x.yml'), relativePath: 'x.yml' }], {})
    apiMocks.get.mockResolvedValueOnce({ data: 'bytes' })
    await adapter.download('eula.txt')
    apiMocks.post.mockResolvedValueOnce({ data: 'zip' })
    await adapter.downloadZip(['eula.txt'])
    apiMocks.post.mockResolvedValueOnce({ data: {} })
    await adapter.extractZip(new File(['z'], 'z.zip'), 'worlds', { clearExisting: true })
  })
})
