import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'

const loaderConfigMock = vi.fn()
const registerMock = vi.fn()
const setLanguageConfigurationMock = vi.fn()
const setMonarchTokensProviderMock = vi.fn()
const getLanguagesMock = vi.fn<() => Array<{ id: string }>>(() => [{ id: 'yaml' }, { id: 'json' }])

const fakeMonaco = {
  languages: {
    getLanguages: getLanguagesMock,
    register: registerMock,
    setLanguageConfiguration: setLanguageConfigurationMock,
    setMonarchTokensProvider: setMonarchTokensProviderMock,
  },
}

vi.mock('@monaco-editor/react', () => ({
  default: ({ language, value }: { language?: string; value?: string }) => (
    <div data-testid="monaco-editor-ready" data-language={language}>
      {value}
    </div>
  ),
  loader: {
    config: loaderConfigMock,
  },
}))

vi.mock('monaco-editor', () => fakeMonaco)

describe('monaco-loader (local offline bundle)', () => {
  const originalWorker = globalThis.Worker

  beforeEach(() => {
    vi.resetModules()
    vi.clearAllMocks()
    getLanguagesMock.mockReturnValue([{ id: 'yaml' }, { id: 'json' }])
    delete (globalThis as { MonacoEnvironment?: unknown }).MonacoEnvironment
  })

  afterEach(() => {
    globalThis.Worker = originalWorker
    delete (globalThis as { MonacoEnvironment?: unknown }).MonacoEnvironment
    vi.unstubAllGlobals()
  })

  it('configures MonacoEnvironment, registers custom languages, configures @monaco-editor/react loader, and memoizes the promise', async () => {
    const mod = await import('@/lib/monaco-loader')
    expect(mod.isLocalMonacoReady()).toBe(false)

    const p1 = mod.ensureLocalMonaco()
    const p2 = mod.ensureLocalMonaco()
    expect(p1).toBe(p2)

    const loaded = await p1
    expect(loaded.languages).toBe(fakeMonaco.languages)
    expect(mod.isLocalMonacoReady()).toBe(true)

    expect(loaderConfigMock).toHaveBeenCalledTimes(1)
    expect(loaderConfigMock.mock.calls[0]?.[0]?.monaco?.languages).toBe(fakeMonaco.languages)

    expect(registerMock).toHaveBeenCalledWith(expect.objectContaining({ id: 'properties' }))
    expect(registerMock).toHaveBeenCalledWith(expect.objectContaining({ id: 'toml' }))
    expect(registerMock).toHaveBeenCalledWith(expect.objectContaining({ id: 'log' }))
    expect(setLanguageConfigurationMock).toHaveBeenCalledTimes(2)
    expect(setMonarchTokensProviderMock).toHaveBeenCalledTimes(3)

    const env = (globalThis as { MonacoEnvironment?: { getWorker?: (m: string, l: string) => Worker } })
      .MonacoEnvironment
    expect(typeof env?.getWorker).toBe('function')
  })

  it('skips re-registering languages that are already registered', async () => {
    getLanguagesMock.mockReturnValue([
      { id: 'properties' },
      { id: 'toml' },
      { id: 'log' },
    ])
    const mod = await import('@/lib/monaco-loader')
    await mod.ensureLocalMonaco()

    expect(registerMock).not.toHaveBeenCalled()
    expect(setMonarchTokensProviderMock).not.toHaveBeenCalled()
  })

  it('creates json.worker for json label and editor.worker for all other labels', async () => {
    const workerCalls: Array<{ url: string; options: WorkerOptions | undefined }> = []
    class MockWorker {
      constructor(url: string | URL, options?: WorkerOptions) {
        workerCalls.push({ url: String(url), options })
      }
    }
    globalThis.Worker = MockWorker as unknown as typeof Worker

    const mod = await import('@/lib/monaco-loader')
    mod.createMonacoWorker('workerMain.js', 'json')
    mod.createMonacoWorker('workerMain.js', 'yaml')

    expect(workerCalls).toHaveLength(2)
    expect(workerCalls[0].url).toContain('json.worker.js')
    expect(workerCalls[0].options).toEqual({ type: 'module' })
    expect(workerCalls[1].url).toContain('editor.worker.js')
    expect(workerCalls[1].options).toEqual({ type: 'module' })
  })

  it('rejects cleanly when called outside a browser environment', async () => {
    vi.stubGlobal('window', undefined)
    const mod = await import('@/lib/monaco-loader')
    await expect(mod.ensureLocalMonaco()).rejects.toThrow(
      'Monaco editor can only be initialized in a browser environment',
    )
    expect(mod.isLocalMonacoReady()).toBe(false)
  })

  it('resets pending promise on failure so subsequent calls can recover', async () => {
    loaderConfigMock.mockImplementationOnce(() => {
      throw new Error('loader config failed')
    })

    const mod = await import('@/lib/monaco-loader')
    await expect(mod.ensureLocalMonaco()).rejects.toThrow('loader config failed')
    expect(mod.isLocalMonacoReady()).toBe(false)

    // Retry succeeds
    const loaded = await mod.ensureLocalMonaco()
    expect(loaded.languages).toBe(fakeMonaco.languages)
    expect(mod.isLocalMonacoReady()).toBe(true)
  })

  it('renders CodeEditor after async local Monaco initialization and surfaces init errors cleanly', async () => {
    const { CodeEditor } = await import('@/components/code-editor')

    const { unmount } = render(<CodeEditor value="server-port=25565" language="properties" />)
    await waitFor(() => {
      expect(screen.getByTestId('monaco-editor-ready')).toHaveTextContent('server-port=25565')
    })
    expect(screen.getByTestId('monaco-editor-ready')).toHaveAttribute('data-language', 'properties')
    unmount()

    // Now test error path on a fresh module graph
    vi.resetModules()
    loaderConfigMock.mockImplementationOnce(() => {
      throw new Error('Offline bundle unavailable')
    })
    const { CodeEditor: FreshCodeEditor } = await import('@/components/code-editor')
    render(<FreshCodeEditor value="motd=Hello" language="properties" />)

    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent('Offline bundle unavailable')
    })
  })
})
