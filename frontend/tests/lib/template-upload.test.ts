import { beforeEach, describe, expect, it, vi } from 'vitest'
import { uploadTemplateFiles } from '@/lib/template-upload'
import { getTestMocks } from '../vitest.mocks'

describe('template-upload', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('throws when no files are selected', async () => {
    await expect(uploadTemplateFiles('tpl-1', [])).rejects.toThrow('No files selected for upload')
  })

  it('resolves directory vs file targetPath and reports progress across batches', async () => {
    const progressEvents: Array<{ uploadedFiles: number; totalFiles: number; percent: number }> = []
    apiMocks.post.mockImplementation(
      async (
        _url: string,
        _body: FormData,
        cfg?: { onUploadProgress?: (e: { loaded: number; total?: number }) => void },
      ) => {
        cfg?.onUploadProgress?.({ loaded: 50, total: 100 })
        cfg?.onUploadProgress?.({ loaded: 50 }) // missing total ignored
        return { data: { data: { uploadedCount: 2 } } }
      },
    )

    const entries = [
      { file: new File(['a'], 'a.yml'), relativePath: 'a.yml' },
      { file: new File(['b'], 'b.yml'), relativePath: 'sub/b.yml' },
    ]

    const result = await uploadTemplateFiles('tpl-1', entries, {
      selectedPath: 'plugins/foo/config.yml',
      existingFiles: [{ path: 'plugins/foo/config.yml', isDirectory: false }],
      onProgress: (p) => progressEvents.push(p),
    })

    expect(result).toEqual({ uploadedCount: 2 })
    expect(apiMocks.post).toHaveBeenCalledTimes(1)
    const [url, formData] = apiMocks.post.mock.calls[0] as [string, FormData]
    expect(url).toBe('/api/templates/tpl-1/files')
    expect(formData.get('targetPath')).toBe('plugins/foo')
    expect(formData.get('relativePaths')).toBe(JSON.stringify(['a.yml', 'sub/b.yml']))
    expect(progressEvents.at(-1)).toEqual({ uploadedFiles: 2, totalFiles: 2, percent: 100 })
  })

  it('keeps directory selectedPath, unknown selectedPath, and root-level file parent', async () => {
    apiMocks.post.mockResolvedValue({ data: { data: {} } })
    const entry = [{ file: new File(['a'], 'a.yml'), relativePath: 'a.yml' }]

    await uploadTemplateFiles('tpl-2', entry, {
      selectedPath: 'plugins',
      existingFiles: [{ path: 'plugins', isDirectory: true }],
    })
    expect((apiMocks.post.mock.calls[0]?.[1] as FormData).get('targetPath')).toBe('plugins')

    await uploadTemplateFiles('tpl-2', entry, {
      selectedPath: 'custom/dir',
      existingFiles: [],
    })
    expect((apiMocks.post.mock.calls[1]?.[1] as FormData).get('targetPath')).toBe('custom/dir')

    await uploadTemplateFiles('tpl-2', entry, {
      selectedPath: 'server.properties',
      existingFiles: [{ path: 'server.properties', isDirectory: false }],
    })
    expect((apiMocks.post.mock.calls[2]?.[1] as FormData).get('targetPath')).toBeNull()
  })
})
