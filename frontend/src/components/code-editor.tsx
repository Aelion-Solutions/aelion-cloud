'use client'

import { forwardRef, useCallback, useRef, useState, useEffect, useImperativeHandle } from 'react'
import Editor, { Monaco, OnMount, OnChange } from '@monaco-editor/react'
import { useTheme } from 'next-themes'
import { SkeletonBlock } from '@/ui'
import { cn } from '@/lib/utils'
import { ensureLocalMonaco, isLocalMonacoReady } from '@/lib/monaco-loader'
import type { editor } from 'monaco-editor'
import type { ValidationError, ValidationWarning } from '@/lib/config-validation'

export type SupportedLanguage =
  | 'yaml'
  | 'json'
  | 'properties'
  | 'xml'
  | 'toml'
  | 'ini'
  | 'shell'
  | 'bat'
  | 'markdown'
  | 'log'
  | 'plaintext'

interface CodeEditorProps {
  value: string
  onChange?: (value: string) => void
  language?: SupportedLanguage
  readOnly?: boolean
  height?: string | number
  className?: string
  onSave?: (value: string) => void
  showMinimap?: boolean
  wordWrap?: 'on' | 'off' | 'wordWrapColumn' | 'bounded'
  lineNumbers?: 'on' | 'off' | 'relative' | 'interval'
  fontSize?: number
  validationErrors?: ValidationError[]
  validationWarnings?: ValidationWarning[]
}

export interface CodeEditorHandle {
  insertAtCursor: (text: string) => void
}

const FILE_EXTENSION_TO_LANGUAGE: Record<string, SupportedLanguage> = {
  '.yml': 'yaml',
  '.yaml': 'yaml',
  '.json': 'json',
  '.properties': 'properties',
  '.xml': 'xml',
  '.toml': 'toml',
  '.ini': 'ini',
  '.conf': 'ini',
  '.cfg': 'ini',
  '.sh': 'shell',
  '.bat': 'bat',
  '.cmd': 'bat',
  '.md': 'markdown',
  '.log': 'log',
  '.txt': 'plaintext',
}

export function getLanguageFromFilename(filename: string): SupportedLanguage {
  const ext = filename.substring(filename.lastIndexOf('.')).toLowerCase()
  return FILE_EXTENSION_TO_LANGUAGE[ext] || 'plaintext'
}

export const CodeEditor = forwardRef<CodeEditorHandle, CodeEditorProps>(function CodeEditor(
  {
    value,
    onChange,
    language = 'plaintext',
    readOnly = false,
    height = '400px',
    className,
    onSave,
    showMinimap = false,
    wordWrap = 'on',
    lineNumbers = 'on',
    fontSize = 13,
    validationErrors = [],
    validationWarnings = [],
  },
  ref,
) {
  const { resolvedTheme } = useTheme()
  const editorRef = useRef<editor.IStandaloneCodeEditor | null>(null)
  const monacoRef = useRef<Monaco | null>(null)
  const onSaveRef = useRef(onSave)
  const readOnlyRef = useRef(readOnly)
  const [isMonacoReady, setIsMonacoReady] = useState<boolean>(() => isLocalMonacoReady())
  const [editorMounted, setEditorMounted] = useState(false)
  const [initError, setInitError] = useState<string | null>(null)
  const [isLoading, setIsLoading] = useState(true)

  useEffect(() => {
    onSaveRef.current = onSave
    readOnlyRef.current = readOnly
  }, [onSave, readOnly])

  useEffect(() => {
    if (isMonacoReady) return
    let cancelled = false

    void ensureLocalMonaco()
      .then(() => {
        if (!cancelled) {
          setIsMonacoReady(true)
        }
      })
      .catch((error: unknown) => {
        if (!cancelled) {
          setInitError(error instanceof Error ? error.message : 'Failed to initialize code editor')
          setIsLoading(false)
        }
      })

    return () => {
      cancelled = true
    }
  }, [isMonacoReady])

  useImperativeHandle(
    ref,
    () => ({
      insertAtCursor: (text: string) => {
        const ed = editorRef.current
        if (!ed || readOnly) return
        const selection = ed.getSelection()
        const model = ed.getModel()
        const insertRange =
          selection ??
          (model
            ? {
                startLineNumber: model.getLineCount(),
                startColumn: model.getLineMaxColumn(model.getLineCount()),
                endLineNumber: model.getLineCount(),
                endColumn: model.getLineMaxColumn(model.getLineCount()),
              }
            : null)
        if (!insertRange) {
          ed.setValue((ed.getValue() || '') + text)
          return
        }
        ed.executeEdits('insert-variable', [{ range: insertRange, text, forceMoveMarkers: true }])
        ed.focus()
      },
    }),
    [readOnly],
  )

  useEffect(() => {
    if (!editorRef.current || !monacoRef.current) return

    const model = editorRef.current.getModel()
    if (!model) return

    const markers: editor.IMarkerData[] = []

    for (const error of validationErrors) {
      markers.push({
        severity: monacoRef.current.MarkerSeverity.Error,
        message: error.message,
        startLineNumber: error.line || 1,
        startColumn: error.column || 1,
        endLineNumber: error.line || 1,
        endColumn: (error.column || 1) + 100,
      })
    }

    for (const warning of validationWarnings) {
      markers.push({
        severity: monacoRef.current.MarkerSeverity.Warning,
        message: warning.suggestion
          ? `${warning.message}\n\nSuggestion: ${warning.suggestion}`
          : warning.message,
        startLineNumber: warning.line || 1,
        startColumn: warning.column || 1,
        endLineNumber: warning.line || 1,
        endColumn: (warning.column || 1) + 100,
      })
    }

    monacoRef.current.editor.setModelMarkers(model, 'validation', markers)
  }, [editorMounted, validationErrors, validationWarnings])

  const handleMount: OnMount = useCallback((mountedEditor, monaco) => {
    editorRef.current = mountedEditor
    monacoRef.current = monaco
    setEditorMounted(true)
    setIsLoading(false)

    mountedEditor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyCode.KeyS, () => {
      if (onSaveRef.current && !readOnlyRef.current) {
        onSaveRef.current(mountedEditor.getValue())
      }
    })

    mountedEditor.focus()
  }, [])

  const handleChange: OnChange = useCallback(
    (newValue) => {
      if (readOnly || !onChange || newValue === undefined) return
      onChange(newValue)
    },
    [onChange, readOnly],
  )

  const handleBeforeMount = useCallback((monaco: Monaco) => {
    monaco.editor.defineTheme('aelion-dark', {
      base: 'vs-dark',
      inherit: true,
      rules: [],
      colors: {
        'editor.background': '#0D0E12',
        'editor.foreground': '#E6E9F0',
        'editorLineNumber.foreground': '#8C93A3',
        'editorLineNumber.activeForeground': '#EDEFF4',
        'editor.selectionBackground': '#A98FFF40',
        'editor.lineHighlightBackground': '#181B22',
      },
    })

    monaco.editor.defineTheme('aelion-light', {
      base: 'vs',
      inherit: true,
      rules: [],
      colors: {
        'editor.background': '#FFFFFF',
        'editor.foreground': '#14161B',
        'editorLineNumber.foreground': '#575D6C',
        'editorLineNumber.activeForeground': '#14161B',
        'editor.selectionBackground': '#5835C430',
        'editor.lineHighlightBackground': '#F4F5F8',
      },
    })
  }, [])

  return (
    <div
      className={cn(
        'relative overflow-hidden rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-control)] bg-[var(--ae-bg-surface)]',
        className,
      )}
    >
      {isLoading && initError === null && (
        <div className="absolute inset-0 z-10">
          <SkeletonBlock className="h-full w-full" radius="xs" />
        </div>
      )}
      {initError !== null ? (
        <div
          role="alert"
          className="flex h-full min-h-[220px] items-center justify-center p-6 text-center text-[0.875rem] text-[var(--ae-status-fault)]"
        >
          {initError}
        </div>
      ) : isMonacoReady ? (
        <Editor
          height={height}
          language={language}
          value={value}
          onChange={handleChange}
          onMount={handleMount}
          beforeMount={handleBeforeMount}
          theme={resolvedTheme === 'dark' ? 'aelion-dark' : 'aelion-light'}
          options={{
            readOnly,
            minimap: { enabled: showMinimap },
            wordWrap,
            lineNumbers,
            fontSize,
            scrollBeyondLastLine: false,
            automaticLayout: true,
            tabSize: 2,
            insertSpaces: true,
            folding: true,
            foldingStrategy: 'indentation',
            renderLineHighlight: 'line',
            scrollbar: {
              verticalScrollbarSize: 10,
              horizontalScrollbarSize: 10,
            },
            padding: { top: 8, bottom: 8 },
            quickSuggestions: !readOnly,
            suggestOnTriggerCharacters: !readOnly,
            acceptSuggestionOnEnter: 'smart',
            formatOnPaste: true,
            formatOnType: true,
          }}
          loading={null}
        />
      ) : null}
    </div>
  )
})

export function getEditorInstance() {
  return null
}
