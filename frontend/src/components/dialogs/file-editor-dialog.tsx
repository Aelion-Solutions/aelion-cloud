'use client'

import { useState, useEffect, useCallback, useMemo, useRef } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { getApiErrorMessage } from '@/lib/api'
import { toast } from 'sonner'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Skeleton } from '@/components/ui/skeleton'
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
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import {
  Save,
  X,
  FileCode,
  FileWarning,
  ChevronDown,
  RotateCcw,
  Download,
  Maximize2,
  Minimize2,
  AlertCircle,
  AlertTriangle,
  CheckCircle2,
  Eye,
  GitCompare,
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

  const loadFile = useCallback(async () => {
    if (!open || !resolvedAdapter || !filePath) return

    setIsLoading(true)
    setLoadError(null)
    setIsBinary(false)

    try {
      const loaded = await resolvedAdapter.loadContent()
      const binary = Boolean(loaded.isBinary)
      const fileContent = binary ? '' : loaded.content
      setIsBinary(binary)
      setContent(fileContent)
      setOriginalContent(fileContent)
      setHasChanges(false)
    } catch (error: unknown) {
      const message = getApiErrorMessage(error, 'Failed to load file')
      setLoadError(message)
      toast.error('Failed to load file', { description: message })
    } finally {
      setIsLoading(false)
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
  }, [open, loadFile, fileName, isNewFile])

  useEffect(() => {
    setHasChanges(isBinary ? false : isNewFile ? true : content !== originalContent)
  }, [content, originalContent, isNewFile, isBinary])

  // Validation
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
    onSuccess: () => {
      toast.success('File saved')
      setOriginalContent(content)
      setHasChanges(false)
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

  const handleSave = useCallback(() => {
    if (!hasChanges || effectiveReadOnly || isPreviewMode) return
    saveMutation.mutate(content)
  }, [content, hasChanges, effectiveReadOnly, isPreviewMode, saveMutation])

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
      {hasChanges && (
        <Badge variant="secondary" className="text-xs">
          Unsaved
        </Badge>
      )}
      {effectiveReadOnly && !isBinary && (
        <Badge variant="outline" className="text-xs">
          Read Only
        </Badge>
      )}
      {isBinary && (
        <Badge variant="outline" className="text-xs">
          Binary
        </Badge>
      )}
      {!isLoading && !loadError && !isBinary && content && (
        hasErrors ? (
          <Tooltip>
            <TooltipTrigger asChild>
              <Badge variant="destructive" className="text-xs gap-1">
                <AlertCircle className="h-3 w-3" />
                {validation.errors.length} {validation.errors.length === 1 ? 'error' : 'errors'}
              </Badge>
            </TooltipTrigger>
            <TooltipContent>Config has validation errors</TooltipContent>
          </Tooltip>
        ) : hasWarnings ? (
          <Tooltip>
            <TooltipTrigger asChild>
              <Badge variant="outline" className="text-xs gap-1 border-warning text-warning">
                <AlertTriangle className="h-3 w-3" />
                {validation.warnings.length} {validation.warnings.length === 1 ? 'warning' : 'warnings'}
              </Badge>
            </TooltipTrigger>
            <TooltipContent>Config has warnings</TooltipContent>
          </Tooltip>
        ) : (
          <Tooltip>
            <TooltipTrigger asChild>
              <Badge variant="outline" className="text-xs gap-1 border-success text-success">
                <CheckCircle2 className="h-3 w-3" />
                Valid
              </Badge>
            </TooltipTrigger>
            <TooltipContent>Config is valid</TooltipContent>
          </Tooltip>
        )
      )}
    </>
  )

  const editorPane = (
    <>
      <div className="px-4 py-3 border-b space-y-0 shrink-0">
        <div className="flex items-center justify-between gap-3">
          <div className="flex items-center gap-3 min-w-0">
            <FileCode className="h-5 w-5 text-muted-foreground shrink-0" />
            {embedded ? (
              <div className="min-w-0">
                <h3 className="text-base font-medium flex items-center gap-2 flex-wrap">
                  {fileName}
                  {statusBadges}
                </h3>
                <p className="text-xs text-muted-foreground mt-0.5 truncate">{filePath}</p>
              </div>
            ) : (
              <DialogHeader className="min-w-0 p-0 pr-0 text-left gap-0">
                <DialogTitle className="text-base font-medium flex items-center gap-2 flex-wrap leading-normal">
                  {fileName}
                  {statusBadges}
                </DialogTitle>
                <DialogDescription className="text-xs text-muted-foreground mt-0.5 truncate">
                  {filePath}
                </DialogDescription>
              </DialogHeader>
            )}
          </div>
          <div className="flex items-center gap-2 shrink-0">
            {!isBinary && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button type="button" variant="outline" size="sm" className="h-8">
                    {LANGUAGE_OPTIONS.find((l) => l.value === selectedLanguage)?.label || 'Language'}
                    <ChevronDown className="h-3 w-3 ml-1" />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  {LANGUAGE_OPTIONS.map((lang) => (
                    <DropdownMenuItem
                      key={lang.value}
                      onClick={() => setSelectedLanguage(lang.value)}
                      className={cn(selectedLanguage === lang.value && 'bg-accent')}
                    >
                      {lang.label}
                    </DropdownMenuItem>
                  ))}
                </DropdownMenuContent>
              </DropdownMenu>
            )}
            {supportsTemplateVariables && !isBinary && !isPreviewMode && (
              <TemplateVariablesPanel
                content={content}
                onInsert={handleInsertVariable}
              />
            )}
            {supportsTemplateVariables && !isBinary && variablesInContent.length > 0 && (
              <Tooltip>
                <TooltipTrigger asChild>
                  <Button
                    type="button"
                    variant={isPreviewMode ? 'secondary' : 'outline'}
                    size="sm"
                    className="h-8 gap-2"
                    onClick={() => setIsPreviewMode(!isPreviewMode)}
                  >
                    <Eye className="h-3.5 w-3.5" />
                    Preview
                  </Button>
                </TooltipTrigger>
                <TooltipContent>
                  {isPreviewMode ? 'Exit preview mode' : 'Preview with sample values'}
                </TooltipContent>
              </Tooltip>
            )}
            {!embedded && (
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="h-8 w-8"
                aria-label={isFullscreen ? 'Exit fullscreen' : 'Enter fullscreen'}
                onClick={() => setIsFullscreen(!isFullscreen)}
              >
                {isFullscreen ? (
                  <Minimize2 className="h-4 w-4" />
                ) : (
                  <Maximize2 className="h-4 w-4" />
                )}
              </Button>
            )}
          </div>
        </div>
      </div>

      <div
        className={cn(
          'flex-1 overflow-auto min-h-0 flex flex-col',
          !embedded && !isBinary && !isFullscreen && !showDiff && 'min-h-[360px]',
        )}
      >
        {isPreviewMode && supportsTemplateVariables && (
          <div className="bg-warning/10 border-b border-warning/30 px-4 py-1.5 flex items-center gap-2 text-sm">
            <Eye className="h-4 w-4 text-warning" />
            <span className="text-warning">
              Preview mode - Variables replaced with sample values
            </span>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="h-6 ml-auto text-xs"
              onClick={() => setIsPreviewMode(false)}
            >
              Exit Preview
            </Button>
          </div>
        )}
        {isLoading ? (
          <div className="p-4 space-y-2">
            <Skeleton className="h-4 w-3/4" />
            <Skeleton className="h-4 w-1/2" />
            <Skeleton className="h-4 w-2/3" />
            <Skeleton className="h-4 w-1/4" />
          </div>
        ) : loadError ? (
          <div className="flex flex-col items-center justify-center h-full p-8 text-center">
            <p className="text-destructive mb-4">{loadError}</p>
            <Button type="button" onClick={() => void loadFile()} variant="outline">
              <RotateCcw className="h-4 w-4 mr-2" />
              Retry
            </Button>
          </div>
        ) : isBinary ? (
          <div className="flex flex-col items-center justify-center gap-3 rounded-lg border border-dashed bg-muted/30 m-4 py-12 px-6 text-center">
            <FileWarning className="h-8 w-8 text-muted-foreground" />
            <div className="space-y-1">
              <p className="text-sm font-medium">Binary file cannot be edited as text</p>
              <p className="text-xs text-muted-foreground">
                Download this file to inspect or modify it locally.
              </p>
            </div>
            <Button type="button" variant="outline" size="sm" onClick={handleDownload}>
              <Download className="h-4 w-4 mr-2" />
              Download file
            </Button>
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
            className="border-0 rounded-none flex-1 min-h-[220px] h-full"
            validationErrors={validation.errors}
            validationWarnings={validation.warnings}
          />
        )}
      </div>

      {!isLoading && !loadError && !isBinary && content && (
        <ValidationResultsPanel
          validation={validation}
          isFullscreen={isFullscreen}
        />
      )}

      {showDiff && hasChanges && !isNewFile && !isBinary && (
        <div className="border-t px-4 py-3 shrink-0 max-h-[38vh] overflow-y-auto">
          <div className="flex items-center justify-between mb-2">
            <span className="text-sm font-medium flex items-center gap-2">
              <GitCompare className="h-4 w-4 text-muted-foreground" />
              Review Changes
            </span>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="h-6 text-xs"
              onClick={() => setShowDiff(false)}
            >
              Hide
            </Button>
          </div>
          <SimpleDiffView
            originalContent={originalContent}
            modifiedContent={content}
            maxHeight={isFullscreen ? '250px' : '180px'}
          />
        </div>
      )}

      <div className="px-4 py-3 border-t flex flex-row justify-between shrink-0">
        <div className="flex items-center gap-2">
          <Button type="button" variant="outline" size="sm" onClick={handleDownload}>
            <Download className="h-4 w-4 mr-2" />
            Download
          </Button>
          {hasChanges && !effectiveReadOnly && (
            <Button type="button" variant="ghost" size="sm" onClick={handleReset}>
              <RotateCcw className="h-4 w-4 mr-2" />
              Reset
            </Button>
          )}
          {hasChanges && !isNewFile && !effectiveReadOnly && (
            <Button
              type="button"
              variant={showDiff ? 'secondary' : 'ghost'}
              size="sm"
              onClick={() => setShowDiff(!showDiff)}
            >
              <GitCompare className="h-4 w-4 mr-2" />
              {showDiff ? 'Hide Diff' : 'Review'}
            </Button>
          )}
        </div>
        <div className="flex items-center gap-2">
          <Button type="button" variant="outline" size="sm" onClick={handleClose}>
            <X className="h-4 w-4 mr-2" />
            {hasChanges ? 'Cancel' : 'Close'}
          </Button>
          {!effectiveReadOnly && (
            <Button
              type="button"
              size="sm"
              onClick={handleSave}
              disabled={!hasChanges || saveMutation.isPending || isPreviewMode}
            >
              <Save className="h-4 w-4 mr-2" />
              {saveMutation.isPending ? 'Saving...' : 'Save'}
            </Button>
          )}
        </div>
      </div>
    </>
  )

  return (
    <>
      {embedded ? (
        <div className="flex flex-col h-full min-h-0 min-w-0 flex-1 bg-background">
          {editorPane}
        </div>
      ) : (
        <Dialog open={open} onOpenChange={handleClose}>
          <DialogContent
            showCloseButton={false}
            size="2xl"
            className={cn(
              'flex flex-col gap-0 p-0 overflow-hidden [&>button]:hidden',
              isFullscreen
                ? 'max-w-none! w-screen! h-screen! max-h-screen! rounded-none! top-0! left-0! translate-x-0! translate-y-0!'
                : cn(
                    'w-[90vw] max-h-[85vh]',
                    !isBinary && !isLoading && !loadError && 'h-[85vh]',
                  ),
            )}
            onInteractOutside={(e) => {
              if (hasChanges) e.preventDefault()
            }}
          >
            {editorPane}
          </DialogContent>
        </Dialog>
      )}

      <AlertDialog open={showDiscardDialog} onOpenChange={setShowDiscardDialog}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Discard changes?</AlertDialogTitle>
            <AlertDialogDescription>
              You have unsaved changes. Are you sure you want to discard them?
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Keep Editing</AlertDialogCancel>
            <AlertDialogAction
              onClick={handleDiscard}
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
            >
              Discard
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}
