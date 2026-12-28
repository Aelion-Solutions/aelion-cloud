'use client'

import { useState, useEffect, useCallback, useMemo, useRef } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { getApiErrorMessage } from '@/lib/api'
import { toast } from 'sonner'
import {
  ActionButton,
  ConfirmModal,
  InlineNotice,
  SelectField,
  SkeletonBlock,
  Tag,
  VantageDrawer,
  VantageTooltip,
} from '@/ui'
import {
  CodeEditor,
  getLanguageFromFilename,
  SupportedLanguage,
  type CodeEditorHandle,
} from '@/components/code-editor'
import { validateConfigFile, ValidationResult } from '@/lib/config-validation'
import {
  createTemplateFileContentAdapter,
  type FileContentAdapter,
} from '@/components/file-browser/file-content-adapter'
import {
  AlertCircle,
  AlertTriangle,
  CheckCircle2,
  Download,
  Eye,
  FileCode,
  FileWarning,
  GitCompare,
  Maximize2,
  Minimize2,
  RotateCcw,
  Save,
  X,
} from 'lucide-react'
import { cn } from '@/lib/utils'
import { TemplateVariablesPanel } from '@/components/template-variables-panel'
import { replaceVariables, getPreviewValues, findVariablesInContent } from '@/lib/template-variables'
import { SimpleDiffView } from '@/components/simple-diff-view'
import { ValidationResultsPanel } from '@/components/validation-results-panel'

export interface FileEditorDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  templateId?: string
  adapter?: FileContentAdapter
  filePath: string
  fileName: string
  readOnly?: boolean
  onSaveSuccess?: () => void
  initialContent?: string
  isNewFile?: boolean
  embedded?: boolean
}

const LANGUAGE_OPTIONS: { value: SupportedLanguage; label: string }[] = [
  { value: 'yaml', label: 'YAML' },
  { value: 'json', label: 'JSON' },
  { value: 'properties', label: 'Properties' },
  { value: 'xml', label: 'XML' },
  { value: 'toml', label: 'TOML' },
  { value: 'ini', label: 'INI/Config' },
  { value: 'shell', label: 'Shell' },
  { value: 'bat', label: 'Batch' },
  { value: 'markdown', label: 'Markdown' },
  { value: 'log', label: 'Log' },
  { value: 'plaintext', label: 'Plain Text' },
]

export function FileEditorDialog({
  open,
  onOpenChange,
  templateId,
  adapter,
  filePath,
  fileName,
  readOnly = false,
  onSaveSuccess,
  initialContent,
  isNewFile = false,
  embedded = false,
}: FileEditorDialogProps) {
  const queryClient = useQueryClient()
  const editorRef = useRef<CodeEditorHandle>(null)
  const [content, setContent] = useState<string>(initialContent || '')
  const [originalContent, setOriginalContent] = useState<string>(initialContent || '')
  const [isBinary, setIsBinary] = useState(false)
  const [isLoading, setIsLoading] = useState(!isNewFile)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [hasChanges, setHasChanges] = useState(isNewFile)
  const [showDiscardDialog, setShowDiscardDialog] = useState(false)
  const [isFullscreen, setIsFullscreen] = useState(false)
  const [selectedLanguage, setSelectedLanguage] = useState<SupportedLanguage>(
    getLanguageFromFilename(fileName),
  )
  const [isPreviewMode, setIsPreviewMode] = useState(false)
  const [showDiff, setShowDiff] = useState(false)

  const resolvedAdapter = useMemo<FileContentAdapter | null>(() => {
    if (adapter) return adapter
    if (templateId && filePath) {
      return createTemplateFileContentAdapter(templateId, filePath)
    }
    return null
  }, [adapter, templateId, filePath])

  const supportsTemplateVariables =
    resolvedAdapter?.supportsTemplateVariables ?? Boolean(templateId)
  const effectiveReadOnly = readOnly || isBinary

  const previewValues = useMemo(() => getPreviewValues(), [])

  const previewContent = useMemo(() => {
    if (!isPreviewMode || !supportsTemplateVariables) return content
    return replaceVariables(content, previewValues)
  }, [content, isPreviewMode, supportsTemplateVariables, previewValues])

  const variablesInContent = useMemo(
    () => (supportsTemplateVariables ? findVariablesInContent(content) : []),
    [content, supportsTemplateVariables],
  )

  const handleInsertVariable = useCallback(
    (placeholder: string) => {
      if (isPreviewMode || effectiveReadOnly) return
      if (editorRef.current) {
        editorRef.current.insertAtCursor(placeholder)
        return
      }
      setContent((prev) => prev + placeholder)
    },
    [isPreviewMode, effectiveReadOnly],
  )

  const loadSeqRef = useRef(0)

  const loadFile = useCallback(async () => {
    if (!open || !resolvedAdapter || !filePath) return

    const requestSeq = ++loadSeqRef.current
    setIsLoading(true)
    setLoadError(null)
    setIsBinary(false)

    try {
      const loaded = await resolvedAdapter.loadContent()
      if (requestSeq !== loadSeqRef.current) return
      const binary = Boolean(loaded.isBinary)
      const fileContent = binary ? '' : loaded.content
      setIsBinary(binary)
      setContent(fileContent)
      setOriginalContent(fileContent)
      setHasChanges(false)
    } catch (error: unknown) {
      if (requestSeq !== loadSeqRef.current) return
      const message = getApiErrorMessage(error, 'Failed to load file')
      setLoadError(message)
      toast.error('Failed to load file', { description: message })
    } finally {
      if (requestSeq === loadSeqRef.current) {
        setIsLoading(false)
      }
    }
  }, [open, resolvedAdapter, filePath])

  useEffect(() => {
    if (open && !isNewFile) {
      void loadFile()
    }
    if (open) {
      setSelectedLanguage(getLanguageFromFilename(fileName))
      setIsPreviewMode(false)
      setShowDiff(false)
    }
    return () => {
      loadSeqRef.current += 1
    }
  }, [open, loadFile, fileName, isNewFile])

  useEffect(() => {
    setHasChanges(isBinary ? false : isNewFile ? true : content !== originalContent)
  }, [content, originalContent, isNewFile, isBinary])

  const validation = useMemo<ValidationResult>(() => {
    if (!content || isBinary) return { valid: true, errors: [], warnings: [] }
    return validateConfigFile(fileName, content)
  }, [content, fileName, isBinary])

  const hasErrors = validation.errors.length > 0
  const hasWarnings = validation.warnings.length > 0

  const saveMutation = useMutation({
    mutationFn: async (newContent: string) => {
      if (!resolvedAdapter) {
        throw new Error('No file adapter configured')
      }
      await resolvedAdapter.saveContent(newContent)
    },
    onSuccess: (_data, savedContent) => {
      toast.success('File saved')
      setOriginalContent(savedContent)
      for (const queryKey of resolvedAdapter?.invalidateKeys ?? []) {
        void queryClient.invalidateQueries({ queryKey })
      }
      onSaveSuccess?.()
    },
    onError: (error: unknown) => {
      const message = getApiErrorMessage(error, 'Failed to save file')
      toast.error('Save failed', { description: message })
    },
  })

  const handleSave = useCallback(
    (overrideContent?: string) => {
      if (effectiveReadOnly || isPreviewMode) return
      const payload = typeof overrideContent === 'string' ? overrideContent : content
      const dirty = isNewFile ? true : payload !== originalContent
      if (!dirty) return
      saveMutation.mutate(payload)
    },
    [content, originalContent, isNewFile, effectiveReadOnly, isPreviewMode, saveMutation],
  )

  const handleClose = useCallback(() => {
    if (hasChanges) {
      setShowDiscardDialog(true)
    } else {
      onOpenChange(false)
    }
  }, [hasChanges, onOpenChange])

  const handleDiscard = useCallback(() => {
    setContent(originalContent)
    setHasChanges(false)
    setShowDiscardDialog(false)
    onOpenChange(false)
  }, [originalContent, onOpenChange])

  const handleReset = useCallback(() => {
    setContent(originalContent)
    setHasChanges(false)
  }, [originalContent])

  const handleDownload = useCallback(() => {
    if (isBinary && resolvedAdapter?.downloadFile) {
      void resolvedAdapter.downloadFile().catch(() => {
        toast.error('Download failed')
      })
      return
    }
    if (isBinary && resolvedAdapter?.downloadUrl) {
      const link = document.createElement('a')
      link.href = resolvedAdapter.downloadUrl
      link.download = fileName
      document.body.appendChild(link)
      link.click()
      document.body.removeChild(link)
      return
    }
    const blob = new Blob([content], { type: 'text/plain' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = fileName
    document.body.appendChild(a)
    a.click()
    document.body.removeChild(a)
    URL.revokeObjectURL(url)
  }, [content, fileName, isBinary, resolvedAdapter])

  const statusBadges = (
    <>
      {hasChanges ? <Tag tone="warn">Unsaved</Tag> : null}
      {effectiveReadOnly && !isBinary ? <Tag tone="neutral">Read Only</Tag> : null}
      {isBinary ? <Tag tone="neutral">Binary</Tag> : null}
      {!isLoading && !loadError && !isBinary && content ? (
        hasErrors ? (
          <VantageTooltip content="Config has validation errors">
            <Tag tone="fault">
              <AlertCircle size={12} strokeWidth={1.5} aria-hidden="true" />
              {validation.errors.length} {validation.errors.length === 1 ? 'error' : 'errors'}
            </Tag>
          </VantageTooltip>
        ) : hasWarnings ? (
          <VantageTooltip content="Config has warnings">
            <Tag tone="warn">
              <AlertTriangle size={12} strokeWidth={1.5} aria-hidden="true" />
              {validation.warnings.length} {validation.warnings.length === 1 ? 'warning' : 'warnings'}
            </Tag>
          </VantageTooltip>
        ) : (
          <VantageTooltip content="Config is valid">
            <Tag tone="live">
              <CheckCircle2 size={12} strokeWidth={1.5} aria-hidden="true" />
              Valid
            </Tag>
          </VantageTooltip>
        )
      ) : null}
    </>
  )

  const headerToolbar = (
    <div className="flex flex-wrap items-center gap-2">
      {!isBinary ? (
        <SelectField
          aria-label="Language"
          value={selectedLanguage}
          onValueChange={(value) => setSelectedLanguage(value as SupportedLanguage)}
          options={LANGUAGE_OPTIONS}
          className="w-32"
          triggerClassName="h-8 text-[0.8125rem]"
        />
      ) : null}
      {supportsTemplateVariables && !isBinary && !isPreviewMode ? (
        <TemplateVariablesPanel content={content} onInsert={handleInsertVariable} />
      ) : null}
      {supportsTemplateVariables && !isBinary && variablesInContent.length > 0 ? (
        <VantageTooltip
          content={isPreviewMode ? 'Exit preview mode' : 'Preview with sample values'}
        >
          <ActionButton
            variant={isPreviewMode ? 'secondary' : 'outline'}
            size="sm"
            leadingIcon={<Eye size={14} strokeWidth={1.5} />}
            onClick={() => setIsPreviewMode(!isPreviewMode)}
          >
            Preview
          </ActionButton>
        </VantageTooltip>
      ) : null}
      {!embedded ? (
        <ActionButton
          variant="ghost"
          size="icon"
          className="h-8 w-8"
          aria-label={isFullscreen ? 'Exit fullscreen' : 'Enter fullscreen'}
          onClick={() => setIsFullscreen(!isFullscreen)}
        >
          {isFullscreen ? (
            <Minimize2 size={16} strokeWidth={1.5} aria-hidden="true" />
          ) : (
            <Maximize2 size={16} strokeWidth={1.5} aria-hidden="true" />
          )}
        </ActionButton>
      ) : null}
    </div>
  )

  const editorBody = (
    <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
      <div className="flex min-h-0 flex-1 flex-col overflow-auto">
        {isPreviewMode && supportsTemplateVariables ? (
          <div className="shrink-0 border-b border-[var(--ae-border-subtle)] px-4 py-2">
            <InlineNotice
              tone="warn"
              title="Preview mode - Variables replaced with sample values"
              action={
                <ActionButton
                  variant="ghost"
                  size="sm"
                  onClick={() => setIsPreviewMode(false)}
                >
                  Exit Preview
                </ActionButton>
              }
            />
          </div>
        ) : null}

        {isLoading ? (
          <div className="space-y-2.5 p-5">
            <SkeletonBlock className="h-4 w-3/4" />
            <SkeletonBlock className="h-4 w-1/2" />
            <SkeletonBlock className="h-4 w-2/3" />
            <SkeletonBlock className="h-4 w-1/4" />
          </div>
        ) : loadError ? (
          <div className="flex h-full flex-col items-center justify-center gap-4 p-8 text-center">
            <p className="text-[0.875rem] text-[var(--ae-status-fault)]">{loadError}</p>
            <ActionButton
              variant="outline"
              size="sm"
              leadingIcon={<RotateCcw size={14} strokeWidth={1.5} />}
              onClick={() => void loadFile()}
            >
              Retry
            </ActionButton>
          </div>
        ) : isBinary ? (
          <div className="m-5 flex flex-col items-center justify-center gap-3 rounded-[var(--ae-radius-md)] border border-dashed border-[var(--ae-border-control)] bg-[var(--ae-bg-recessed)] px-6 py-12 text-center">
            <FileWarning
              size={28}
              strokeWidth={1.5}
              className="text-[var(--ae-text-muted)]"
              aria-hidden="true"
            />
            <div className="space-y-1">
              <p className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                Binary file cannot be edited as text
              </p>
              <p className="text-[0.75rem] text-[var(--ae-text-muted)]">
                Download this file to inspect or modify it locally
              </p>
            </div>
            <ActionButton
              variant="outline"
              size="sm"
              leadingIcon={<Download size={14} strokeWidth={1.5} />}
              onClick={handleDownload}
            >
              Download file
            </ActionButton>
          </div>
        ) : (
          <CodeEditor
            ref={editorRef}
            value={isPreviewMode ? previewContent : content}
            onChange={isPreviewMode ? undefined : setContent}
            language={selectedLanguage}
            readOnly={effectiveReadOnly || isPreviewMode}
            height="100%"
            onSave={handleSave}
            className="h-full min-h-[220px] flex-1 rounded-none border-0"
            validationErrors={validation.errors}
            validationWarnings={validation.warnings}
          />
        )}
      </div>

      {!isLoading && !loadError && !isBinary && content ? (
        <div className="shrink-0">
          <ValidationResultsPanel validation={validation} isFullscreen={isFullscreen} />
        </div>
      ) : null}

      {showDiff && hasChanges && !isNewFile && !isBinary ? (
        <div className="max-h-[36vh] shrink-0 overflow-y-auto border-t border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-5 py-3">
          <div className="mb-2 flex items-center justify-between">
            <span className="flex items-center gap-2 text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
              <GitCompare
                size={15}
                strokeWidth={1.5}
                className="text-[var(--ae-text-secondary)]"
                aria-hidden="true"
              />
              Review Changes
            </span>
            <ActionButton variant="ghost" size="sm" onClick={() => setShowDiff(false)}>
              Hide
            </ActionButton>
          </div>
          <SimpleDiffView
            originalContent={originalContent}
            modifiedContent={content}
            maxHeight={isFullscreen ? '240px' : '180px'}
          />
        </div>
      ) : null}
    </div>
  )

  const editorFooter = (
    <div className="flex w-full flex-wrap items-center justify-between gap-2">
      <div className="flex flex-wrap items-center gap-2">
        <ActionButton
          variant="outline"
          size="sm"
          leadingIcon={<Download size={14} strokeWidth={1.5} />}
          onClick={handleDownload}
        >
          Download
        </ActionButton>
        {hasChanges && !effectiveReadOnly ? (
          <ActionButton
            variant="ghost"
            size="sm"
            leadingIcon={<RotateCcw size={14} strokeWidth={1.5} />}
            onClick={handleReset}
          >
            Reset
          </ActionButton>
        ) : null}
        {hasChanges && !isNewFile && !effectiveReadOnly ? (
          <ActionButton
            variant={showDiff ? 'secondary' : 'ghost'}
            size="sm"
            leadingIcon={<GitCompare size={14} strokeWidth={1.5} />}
            onClick={() => setShowDiff(!showDiff)}
          >
            {showDiff ? 'Hide Diff' : 'Review'}
          </ActionButton>
        ) : null}
      </div>

      <div className="flex items-center gap-2">
        {hasChanges || embedded ? (
          <ActionButton
            variant="outline"
            size="sm"
            leadingIcon={<X size={14} strokeWidth={1.5} />}
            onClick={handleClose}
          >
            {hasChanges ? 'Cancel' : 'Close'}
          </ActionButton>
        ) : null}
        {!effectiveReadOnly ? (
          <ActionButton
            variant="primary"
            size="sm"
            loading={saveMutation.isPending}
            leadingIcon={<Save size={14} strokeWidth={1.5} />}
            onClick={() => handleSave()}
            disabled={!hasChanges || saveMutation.isPending || isPreviewMode}
          >
            {saveMutation.isPending ? 'Saving...' : 'Save'}
          </ActionButton>
        ) : null}
      </div>
    </div>
  )

  return (
    <>
      {embedded ? (
        <div className="flex h-full min-h-0 min-w-0 flex-1 flex-col bg-[var(--ae-bg-surface)]">
          <div className="flex shrink-0 flex-wrap items-center justify-between gap-3 border-b border-[var(--ae-border-subtle)] px-4 py-3">
            <div className="flex min-w-0 items-center gap-2.5">
              <FileCode
                size={18}
                strokeWidth={1.5}
                className="shrink-0 text-[var(--ae-text-secondary)]"
                aria-hidden="true"
              />
              <div className="min-w-0">
                <h3 className="flex flex-wrap items-center gap-2 text-[0.9375rem] font-medium text-[var(--ae-text-primary)]">
                  <span>{fileName}</span>
                  {statusBadges}
                </h3>
                <p className="mt-0.5 truncate font-mono text-[0.75rem] text-[var(--ae-text-muted)]">
                  {filePath}
                </p>
              </div>
            </div>
            {headerToolbar}
          </div>

          {editorBody}

          <div className="shrink-0 border-t border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-4 py-3">
            {editorFooter}
          </div>
        </div>
      ) : (
        <VantageDrawer
          open={open}
          onOpenChange={(nextOpen) => {
            if (!nextOpen) handleClose()
          }}
          size="4xl"
          className={cn(isFullscreen && 'sm:max-w-none! max-w-none! w-screen!')}
          bodyClassName="flex flex-col overflow-hidden p-0"
          title={
            <span className="flex flex-wrap items-center gap-2">
              <FileCode
                size={16}
                strokeWidth={1.5}
                className="shrink-0 text-[var(--ae-text-secondary)]"
                aria-hidden="true"
              />
              <span>{fileName}</span>
              {statusBadges}
            </span>
          }
          description={
            <span className="block truncate font-mono text-[0.75rem] text-[var(--ae-text-muted)]">
              {filePath}
            </span>
          }
          headerExtra={headerToolbar}
          footer={editorFooter}
        >
          {editorBody}
        </VantageDrawer>
      )}

      <ConfirmModal
        open={showDiscardDialog}
        onOpenChange={setShowDiscardDialog}
        title="Discard changes?"
        description="You have unsaved changes. Are you sure you want to discard them?"
        cancelLabel="Keep Editing"
        confirmLabel="Discard"
        destructive
        onConfirm={handleDiscard}
      />
    </>
  )
}
