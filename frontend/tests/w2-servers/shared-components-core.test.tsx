import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { createRef } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { AxiosError } from 'axios'
import { renderWithProviders } from '../utils/render'
import { resetAuthStore, seedAuthUser } from '../utils/auth'
import { testAdmin } from '../utils/fixtures'
import { getTestMocks } from '../vitest.mocks'
import { installRadixDomPolyfills } from './helpers'
import { useRuntimeSettingsStore } from '@/stores/runtime-settings'
import { useConnectionStore } from '@/stores/connection'
import { useAuthStore } from '@/stores/auth'

const monacoMockState = vi.hoisted(() => ({
  defineTheme: vi.fn(),
  setModelMarkers: vi.fn(),
  executeEdits: vi.fn(),
  setValue: vi.fn(),
  getValue: vi.fn(() => 'initial-code'),
  focus: vi.fn(),
  addCommand: vi.fn(),
  getSelection: vi.fn(() => ({
    startLineNumber: 1,
    startColumn: 1,
    endLineNumber: 1,
    endColumn: 1,
  })),
  getModel: vi.fn(() => ({
    getLineCount: () => 2,
    getLineMaxColumn: () => 5,
  })),
  lastOnChange: undefined as ((v: string | undefined) => void) | undefined,
  savedCommandCallback: undefined as (() => void) | undefined,
}))

vi.mock('@/lib/monaco-loader', () => ({
  isLocalMonacoReady: () => true,
  ensureLocalMonaco: vi.fn().mockResolvedValue({}),
}))

vi.mock('@monaco-editor/react', () => ({
  default: ({
    beforeMount,
    onMount,
    onChange,
    value,
  }: {
    beforeMount?: (m: unknown) => void
    onMount?: (e: unknown, m: unknown) => void
    onChange?: (v: string | undefined) => void
    value: string
  }) => {
    monacoMockState.lastOnChange = onChange
    const monacoStub = {
      editor: {
        defineTheme: monacoMockState.defineTheme,
        setModelMarkers: monacoMockState.setModelMarkers,
      },
      MarkerSeverity: { Error: 8, Warning: 4 },
      KeyMod: { CtrlCmd: 2048 },
      KeyCode: { KeyS: 49 },
    }
    const editorStub = {
      getSelection: monacoMockState.getSelection,
      getModel: monacoMockState.getModel,
      executeEdits: monacoMockState.executeEdits,
      setValue: monacoMockState.setValue,
      getValue: monacoMockState.getValue,
      focus: monacoMockState.focus,
      addCommand: (_keybinding: number, handler: () => void) => {
        monacoMockState.addCommand(_keybinding, handler)
        monacoMockState.savedCommandCallback = handler
      },
    }
    return (
      <div data-testid="monaco-mock">
        <button
          type="button"
          onClick={() => {
            beforeMount?.(monacoStub)
            onMount?.(editorStub, monacoStub)
          }}
        >
          Mount Monaco
        </button>
        <textarea
          aria-label="Monaco Input"
          value={value}
          onChange={(e) => onChange?.(e.target.value)}
        />
      </div>
    )
  },
}))

import { BrandingStyles } from '@/components/branding-styles'
import { DynamicHead } from '@/components/dynamic-head'
import { DevConsoleEasterEgg } from '@/components/dev-console-easter-egg'
import { CodeEditor, getEditorInstance, getLanguageFromFilename, type CodeEditorHandle } from '@/components/code-editor'
import { PermissionChecklist, type PermissionCategory } from '@/components/permission-checklist'
import { BugReporter } from '@/components/bug-reporter'
import { UIErrorBoundary } from '@/components/ui-error-boundary'
import { ResourceTagEditor, TagChip } from '@/components/tags/resource-tag-editor'
import { Providers, useAuthReady } from '@/components/providers'

describe('Core shared components (BrandingStyles, DynamicHead, DevConsoleEasterEgg, Providers)', () => {
  const { apiMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    installRadixDomPolyfills()
    resetAuthStore()
    useConnectionStore.setState({ status: 'connected', consecutiveFailures: 0, isRetrying: false })
  })

  afterEach(() => {
    vi.restoreAllMocks()
    document.getElementById('aelion-custom-css')?.remove()
  })

  it('applies non-default branding CSS variables, injects/removes custom CSS, and updates DynamicHead', () => {
    const defaultSettings = useRuntimeSettingsStore.getState().settings
    useRuntimeSettingsStore.setState({
      isReady: false,
      settings: {
        ...defaultSettings,
        branding: {
          ...defaultSettings.branding,
          siteName: 'Aelion Test Panel',
          siteDescription: 'Cloud control plane',
          faviconUrl: 'https://panel.example.com/favicon.ico',
          primaryColor: '#123456',
          accentColor: '#abcdef',
          successColor: '#11aa22',
          warningColor: '#ee9900',
          dangerColor: '#cc1122',
          customCss: '.custom-rule { color: red; }',
        },
      },
    })

    const { rerender } = render(
      <>
        <BrandingStyles />
        <DynamicHead />
      </>,
    )
    expect(document.getElementById('aelion-custom-css')).toBeNull()
    expect(document.title).toBe('Aelion Test Panel')
    expect(document.querySelector('link[rel="icon"]')?.getAttribute('href')).toBe(
      'https://panel.example.com/favicon.ico',
    )
    expect(document.querySelector('meta[name="description"]')?.getAttribute('content')).toBe(
      'Cloud control plane',
    )

    // Flip isReady to true -> applies Vantage --ae-* CSS variable overrides and customCss
    act(() => {
      useRuntimeSettingsStore.setState({ isReady: true })
    })
    rerender(<BrandingStyles />)
    const brandCss = document.getElementById('aelion-vantage-branding')?.textContent ?? ''
    expect(brandCss).toContain('--ae-action-primary-bg:')
    expect(brandCss).toContain('--ae-accent:')
    expect(brandCss).toContain('--ae-status-live:')
    expect(brandCss).toContain('--ae-status-warn:')
    expect(brandCss).toContain('--ae-status-fault:')
    expect(document.getElementById('aelion-custom-css')?.textContent).toBe('.custom-rule { color: red; }')

    // Clearing customCss removes style element
    act(() => {
      const curr = useRuntimeSettingsStore.getState().settings
      useRuntimeSettingsStore.setState({
        settings: { ...curr, branding: { ...curr.branding, customCss: '' } },
      })
    })
    rerender(<BrandingStyles />)
    expect(document.getElementById('aelion-custom-css')).toBeNull()
  })

  it('registers DevConsoleEasterEgg helpers on window.__aelion', () => {
    const logSpy = vi.spyOn(console, 'log').mockImplementation(() => {})
    const groupSpy = vi.spyOn(console, 'groupCollapsed').mockImplementation(() => {})
    const tableSpy = vi.spyOn(console, 'table').mockImplementation(() => {})
    const endSpy = vi.spyOn(console, 'groupEnd').mockImplementation(() => {})

    render(<DevConsoleEasterEgg />)
    expect(window.__aelion).toBeDefined()
    window.__aelion?.debug()
    expect(localStorage.getItem('aelion_debug')).toBe('true')
    window.__aelion?.party()
    window.__aelion?.help()

    expect(logSpy).toHaveBeenCalled()
    expect(groupSpy).toHaveBeenCalled()
    expect(tableSpy).toHaveBeenCalled()
    expect(endSpy).toHaveBeenCalled()
  })

  it('wires Providers auth readiness, visibility refresh, and settings recovery', async () => {
    vi.spyOn(console, 'log').mockImplementation(() => {})
    vi.spyOn(console, 'groupCollapsed').mockImplementation(() => {})
    vi.spyOn(console, 'table').mockImplementation(() => {})
    vi.spyOn(console, 'groupEnd').mockImplementation(() => {})
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(new Response(null, { status: 200 }))

    const validateSpy = vi.fn().mockResolvedValue(true)
    const refreshSpy = vi.fn().mockResolvedValue(true)
    const initSpy = vi.fn().mockResolvedValue(undefined)
    const refetchSpy = vi.fn().mockResolvedValue(undefined)

    seedAuthUser(testAdmin, 'tok')
    useAuthStore.setState({
      validateSession: validateSpy,
      refreshAccessToken: refreshSpy,
    })
    useRuntimeSettingsStore.setState({
      initialize: initSpy,
      refetch: refetchSpy,
      backendOnline: false,
    })
    apiMocks.get.mockResolvedValue({ data: { data: {} } })

    function Probe() {
      const { isReady } = useAuthReady()
      const qc = useQueryClient()
      const retryFn = qc.getDefaultOptions().queries?.retry
      const results =
        typeof retryFn === 'function'
          ? [
              retryFn(0, new Error('generic')),
              retryFn(0, new AxiosError('404', 'ERR_BAD_REQUEST', undefined, undefined, { status: 404 } as AxiosError['response'])),
              retryFn(0, new AxiosError('network', 'ERR_NETWORK')),
              retryFn(0, new AxiosError('500', 'ERR_BAD_RESPONSE', undefined, undefined, { status: 500 } as AxiosError['response'])),
              retryFn(2, new AxiosError('500', 'ERR_BAD_RESPONSE', undefined, undefined, { status: 500 } as AxiosError['response'])),
            ]
          : []
      return <div data-testid="auth-ready">{`${String(isReady)}:${results.join(',')}`}</div>
    }

    const { unmount } = render(
      <Providers>
        <Probe />
      </Providers>,
    )

    await waitFor(() => {
      expect(screen.getByTestId('auth-ready')).toHaveTextContent('true:true,false,false,true,false')
    })
    expect(initSpy).toHaveBeenCalled()
    expect(validateSpy).toHaveBeenCalled()
    expect(refetchSpy).toHaveBeenCalled()

    Object.defineProperty(document, 'visibilityState', { value: 'visible', configurable: true })
    document.dispatchEvent(new Event('visibilitychange'))
    expect(refreshSpy).toHaveBeenCalled()
    unmount()

    // Unauthenticated path marks isReady immediately without calling validateSession
    resetAuthStore()
    useAuthStore.setState({ isHydrated: true, isAuthenticated: false })
    const unauthView = render(
      <Providers>
        <Probe />
      </Providers>,
    )
    await waitFor(() => {
      expect(screen.getByTestId('auth-ready')).toHaveTextContent('true:')
    })
    unauthView.unmount()
  })
})

describe('CodeEditor, PermissionChecklist, BugReporter, UIErrorBoundary, ResourceTagEditor', () => {
  const { apiMocks, toastMocks } = getTestMocks()

  beforeEach(() => {
    vi.clearAllMocks()
    installRadixDomPolyfills()
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('covers CodeEditor mount, themes, Ctrl+S save, insertAtCursor, validation markers, and language detection', () => {
    expect(getLanguageFromFilename('server.properties')).toBe('properties')
    expect(getLanguageFromFilename('config.yml')).toBe('yaml')
    expect(getLanguageFromFilename('ops.json')).toBe('json')
    expect(getLanguageFromFilename('velocity.toml')).toBe('toml')
    expect(getLanguageFromFilename('start.sh')).toBe('shell')
    expect(getLanguageFromFilename('latest.log')).toBe('log')
    expect(getLanguageFromFilename('unknown.xyz')).toBe('plaintext')
    expect(getEditorInstance()).toBeNull()

    const onChange = vi.fn()
    const onSave = vi.fn()
    const editorRef = createRef<CodeEditorHandle>()

    const { rerender } = renderWithProviders(
      <CodeEditor
        ref={editorRef}
        value="motd=Hi"
        onChange={onChange}
        onSave={onSave}
        language="properties"
        validationErrors={[{ line: 1, column: 2, message: 'Bad value' }]}
        validationWarnings={[{ line: 2, message: 'Weak password', suggestion: 'Use 12+ chars' }]}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: 'Mount Monaco' }))
    expect(monacoMockState.defineTheme).toHaveBeenCalledWith('aelion-dark', expect.any(Object))
    expect(monacoMockState.defineTheme).toHaveBeenCalledWith('aelion-light', expect.any(Object))
    expect(monacoMockState.focus).toHaveBeenCalled()

    // Trigger Ctrl+S callback
    monacoMockState.savedCommandCallback?.()
    expect(onSave).toHaveBeenCalledWith('initial-code')

    // Trigger value change
    fireEvent.change(screen.getByLabelText('Monaco Input'), { target: { value: 'motd=Updated' } })
    expect(onChange).toHaveBeenCalledWith('motd=Updated')

    // insertAtCursor with selection, without selection (uses model), and without model (uses setValue)
    editorRef.current?.insertAtCursor('{{SERVER_NAME}}')
    expect(monacoMockState.executeEdits).toHaveBeenCalled()

    monacoMockState.getSelection.mockReturnValueOnce(null as unknown as ReturnType<typeof monacoMockState.getSelection>)
    editorRef.current?.insertAtCursor('{{PORT}}')
    expect(monacoMockState.executeEdits).toHaveBeenCalledTimes(2)

    monacoMockState.getSelection.mockReturnValueOnce(null as unknown as ReturnType<typeof monacoMockState.getSelection>)
    monacoMockState.getModel.mockReturnValueOnce(null as unknown as ReturnType<typeof monacoMockState.getModel>)
    editorRef.current?.insertAtCursor('{{END}}')
    expect(monacoMockState.setValue).toHaveBeenCalledWith('initial-code{{END}}')

    // Rerender triggers marker updates
    rerender(
      <CodeEditor
        ref={editorRef}
        value="motd=Hi"
        onChange={onChange}
        validationErrors={[{ message: 'Err without line' }]}
        validationWarnings={[{ message: 'Warn without suggestion' }]}
      />,
    )
    expect(monacoMockState.setModelMarkers).toHaveBeenCalled()
  })

  it('filters, expands/collapses, selects all, clears, and toggles items in PermissionChecklist', () => {
    const categories: PermissionCategory[] = [
      {
        slug: 'servers',
        name: 'Servers',
        description: 'Manage game servers',
        icon: 'server',
        sortOrder: 1,
        permissions: [
          { key: 'servers.read', label: 'Read Servers', description: 'View servers' },
          { key: 'servers.update', label: 'Update Servers', description: 'Modify servers' },
        ],
      },
      {
        slug: 'nodes',
        name: 'Nodes',
        description: 'Manage daemon nodes',
        icon: 'cpu',
        sortOrder: 2,
        permissions: [
          { key: 'nodes.read', label: 'Read Nodes', description: 'View nodes' },
        ],
      },
    ]

    const emptyView = renderWithProviders(
      <PermissionChecklist categories={[]} selectedPermissions={[]} onChange={vi.fn()} />,
    )
    expect(screen.getByText(/No grantable permissions/i)).toBeInTheDocument()
    emptyView.unmount()

    const onChange = vi.fn()
    const { rerender } = renderWithProviders(
      <PermissionChecklist
        categories={categories}
        selectedPermissions={['servers.read']}
        onChange={onChange}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: /Select all/i }))
    expect(onChange).toHaveBeenCalledWith(['servers.read', 'servers.update', 'nodes.read'])

    fireEvent.click(screen.getByRole('button', { name: /^Clear$/i }))
    expect(onChange).toHaveBeenCalledWith([])

    // Expand all, toggle a permission on and off, then collapse all
    fireEvent.click(screen.getByRole('button', { name: /Expand all/i }))
    fireEvent.click(screen.getByLabelText('Update Servers'))
    expect(onChange).toHaveBeenCalledWith(['servers.read', 'servers.update'])
    fireEvent.click(screen.getByLabelText('Read Servers'))
    expect(onChange).toHaveBeenCalledWith([])

    fireEvent.click(screen.getByRole('button', { name: /Collapse all/i }))

    rerender(
      <PermissionChecklist categories={categories} selectedPermissions={[]} onChange={onChange} disabled />,
    )
    expect(screen.getByRole('button', { name: /Select all/i })).toBeDisabled()
  })

  it('exercises BugReporter variants (button/floating/minimal), security link, validation, back, and GitHub issue draft', async () => {
    const openSpy = vi.spyOn(window, 'open').mockImplementation(() => null)

    // Floating + minimal variants render triggers
    const floatView = renderWithProviders(<BugReporter variant="floating" position="top-left" />)
    expect(screen.getByText('Report Bug')).toBeInTheDocument()
    floatView.unmount()

    const minView = renderWithProviders(<BugReporter variant="minimal" />)
    expect(screen.getByTitle('Report a bug')).toBeInTheDocument()
    minView.unmount()

    renderWithProviders(<BugReporter variant="button" />)
    fireEvent.click(screen.getByRole('button', { name: /Report Issue/i }))

    // Security issue opens private advisory directly
    fireEvent.click(await screen.findByText('Security Issue'))
    expect(openSpy).toHaveBeenCalledWith(
      expect.stringContaining('security/advisories/new'),
      '_blank',
      'noopener,noreferrer',
    )
    expect(toastMocks.info).toHaveBeenCalled()

    // Reopen, choose Bug Report, test Back, choose Feature Request, test empty validation, then submit
    fireEvent.click(screen.getByRole('button', { name: /Report Issue/i }))
    fireEvent.click(await screen.findByText('Bug Report'))
    fireEvent.click(screen.getByRole('button', { name: /^Back$/i }))
    fireEvent.click(await screen.findByText('Feature Request'))

    fireEvent.click(screen.getByRole('button', { name: /Open on GitHub/i }))
    expect(toastMocks.error).toHaveBeenCalledWith('Please fill in all required fields')

    fireEvent.change(screen.getByLabelText(/Title/i), { target: { value: 'Add dark chart' } })
    fireEvent.change(screen.getByLabelText(/Description/i), { target: { value: 'Would be great' } })
    fireEvent.click(screen.getByRole('button', { name: /Open on GitHub/i }))

    expect(openSpy).toHaveBeenCalledWith(
      expect.stringContaining('labels=enhancement'),
      '_blank',
      'noopener,noreferrer',
    )
    expect(toastMocks.success).toHaveBeenCalledWith('Opened GitHub issue draft', expect.any(Object))
  })

  it('catches normal and chunk-load errors in UIErrorBoundary and handles retry attempts', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    vi.spyOn(console, 'warn').mockImplementation(() => {})

    // 1. Healthy render
    const okView = render(
      <UIErrorBoundary>
        <div>Healthy child</div>
      </UIErrorBoundary>,
    )
    expect(screen.getByText('Healthy child')).toBeInTheDocument()
    okView.unmount()

    // 2. Normal error
    function ThrowGeneric(): React.ReactNode {
      throw new Error('Unexpected crash')
    }
    const errView = render(
      <UIErrorBoundary>
        <ThrowGeneric />
      </UIErrorBoundary>,
    )
    expect(screen.getByText('Something Went Wrong')).toBeInTheDocument()
    expect(screen.getByText('Unexpected crash')).toBeInTheDocument()
    errView.unmount()

    // 3. ChunkLoadError + failed retries -> shows troubleshooting tips at retryCount >= 2
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(new Response(null, { status: 503 }))
      .mockRejectedValueOnce(new Error('offline'))

    function ThrowChunk(): React.ReactNode {
      throw new Error('ChunkLoadError: Loading chunk 42 failed')
    }
    const chunkView = render(
      <UIErrorBoundary>
        <ThrowChunk />
      </UIErrorBoundary>,
    )
    expect(screen.getByText('UI Server Unavailable')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Try Again/i }))
    expect(await screen.findByText(/Still having trouble connecting/i)).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: /Try Again/i }))
    expect(await screen.findByText(/Troubleshooting tips:/i)).toBeInTheDocument()
    expect(fetchSpy).toHaveBeenCalledTimes(2)
    chunkView.unmount()
  })

  it('renders TagChip and manages ResourceTagEditor tag toggle, creation, removal, and errors', async () => {
    const onRemoveChip = vi.fn()
    const chipView = renderWithProviders(
      <>
        <TagChip tag={{ name: 'LightTag', color: '#e4e669' }} onRemove={onRemoveChip} />
        <TagChip tag={{ name: 'DarkTag', color: '#0075ca' }} />
      </>,
    )
    fireEvent.click(screen.getByLabelText('Remove LightTag'))
    expect(onRemoveChip).toHaveBeenCalledTimes(1)
    chipView.unmount()

    apiMocks.get.mockImplementation((url: string) => {
      if (url === '/api/tags') {
        return Promise.resolve({
          data: {
            data: [
              { id: 't1', name: 'Production', color: '#d73a4a' },
              { id: 't2', name: 'EU-West', color: '#0075ca' },
            ],
          },
        })
      }
      if (url === '/api/servers/srv-1/tags') {
        return Promise.resolve({
          data: { data: [{ id: 't1', name: 'Production', color: '#d73a4a' }] },
        })
      }
      return Promise.resolve({ data: { data: [] } })
    })
    apiMocks.put.mockResolvedValue({ data: { data: [] } })
    apiMocks.post.mockResolvedValue({
      data: { data: { id: 't3', name: 'Canary', color: '#008672' } },
    })

    renderWithProviders(<ResourceTagEditor resourceType="servers" resourceId="srv-1" canEdit />)
    expect(await screen.findByText('Production')).toBeInTheDocument()

    // Remove existing tag chip directly
    fireEvent.click(screen.getByLabelText('Remove Production'))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/servers/srv-1/tags', { tagIds: [] })
    })

    // Open popover, toggle EU-West, then create a new tag with custom preset color
    fireEvent.click(screen.getByRole('button', { name: /Tags/i }))
    fireEvent.click(await screen.findByText('EU-West'))
    await waitFor(() => {
      expect(apiMocks.put).toHaveBeenCalledWith('/api/servers/srv-1/tags', {
        tagIds: ['t1', 't2'],
      })
    })

    fireEvent.change(screen.getByLabelText('New tag'), { target: { value: 'Canary' } })
    fireEvent.click(screen.getByLabelText('Color #008672'))
    fireEvent.click(screen.getByRole('button', { name: /Create & apply/i }))

    await waitFor(() => {
      expect(apiMocks.post).toHaveBeenCalledWith('/api/tags', {
        name: 'Canary',
        color: '#008672',
      })
      expect(toastMocks.success).toHaveBeenCalledWith('Tag created')
    })

    // Create failure shows error toast
    apiMocks.post.mockRejectedValueOnce(new Error('duplicate'))
    fireEvent.change(screen.getByLabelText('New tag'), { target: { value: 'Dup' } })
    fireEvent.click(screen.getByRole('button', { name: /Create & apply/i }))
    await waitFor(() => {
      expect(toastMocks.error).toHaveBeenCalledWith('Failed to create tag')
    })
  })
})
