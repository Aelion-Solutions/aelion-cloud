'use client'

import { forwardRef, useCallback, useRef, useState, useEffect, useImperativeHandle } from 'react'
import Editor, { Monaco, OnMount, OnChange } from '@monaco-editor/react'
import { useTheme } from 'next-themes'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from '@/lib/utils'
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
  '.txt': 'plaintext',
}

export function getLanguageFromFilename(filename: string): SupportedLanguage {
  const ext = filename.substring(filename.lastIndexOf('.')).toLowerCase()
  return FILE_EXTENSION_TO_LANGUAGE[ext] || 'plaintext'
}

export const CodeEditor = forwardRef<CodeEditorHandle, CodeEditorProps>(function CodeEditor({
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
  fontSize = 14,
  validationErrors = [],
  validationWarnings = [],
}, ref) {
  const { resolvedTheme } = useTheme()
  const editorRef = useRef<editor.IStandaloneCodeEditor | null>(null)
  const monacoRef = useRef<Monaco | null>(null)
  const [isLoading, setIsLoading] = useState(true)

  useImperativeHandle(ref, () => ({
    insertAtCursor: (text: string) => {
      const ed = editorRef.current
      if (!ed || readOnly) return
      const selection = ed.getSelection()
      const model = ed.getModel()
      const insertRange = selection ?? (model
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
  }), [readOnly])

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
        endColumn: (error.column || 1) + 100, // Highlight to end of line
      })
    }

    for (const warning of validationWarnings) {
      markers.push({
        severity: monacoRef.current.MarkerSeverity.Warning,
        message: warning.suggestion ? `${warning.message}\n\nSuggestion: ${warning.suggestion}` : warning.message,
        startLineNumber: warning.line || 1,
        startColumn: warning.column || 1,
        endLineNumber: warning.line || 1,
        endColumn: (warning.column || 1) + 100,
      })
    }

    monacoRef.current.editor.setModelMarkers(model, 'validation', markers)
  }, [validationErrors, validationWarnings])

  const handleMount: OnMount = useCallback((editor, monaco) => {
    editorRef.current = editor
    monacoRef.current = monaco
    setIsLoading(false)

    // Configure keyboard shortcuts
    editor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyCode.KeyS, () => {
      if (onSave && !readOnly) {
        onSave(editor.getValue())
      }
    })

    // Focus the editor
    editor.focus()
  }, [onSave, readOnly])

  const handleChange: OnChange = useCallback((newValue) => {
    if (readOnly || !onChange || newValue === undefined) return
    onChange(newValue)
  }, [onChange, readOnly])

  const handleBeforeMount = useCallback((monaco: Monaco) => {
    monaco.editor.defineTheme('aelion-dark', {
      base: 'vs-dark',
      inherit: true,
      rules: [],
      colors: {
        'editor.background': '#0a0a0a',
        'editor.foreground': '#fafafa',
        'editorLineNumber.foreground': '#666666',
        'editorLineNumber.activeForeground': '#fafafa',
        'editor.selectionBackground': '#3b82f680',
        'editor.lineHighlightBackground': '#1a1a1a',
      },
    })

    monaco.editor.defineTheme('aelion-light', {
      base: 'vs',
      inherit: true,
      rules: [],
      colors: {
        'editor.background': '#ffffff',
        'editor.foreground': '#0a0a0a',
        'editorLineNumber.foreground': '#999999',
        'editorLineNumber.activeForeground': '#0a0a0a',
        'editor.selectionBackground': '#3b82f640',
        'editor.lineHighlightBackground': '#f5f5f5',
      },
    })
  }, [])

  return (
    <div className={cn('relative rounded-md border overflow-hidden', className)}>
      {isLoading && (
        <div className="absolute inset-0 z-10">
          <Skeleton className="h-full w-full rounded-none" />
        </div>
      )}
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
    </div>
  )
})

export function getEditorInstance() {
  return null
}
