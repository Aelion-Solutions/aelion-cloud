'use client'

import { useState, useEffect, useCallback, useMemo, useRef } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api, getApiErrorMessage } from '@/lib/api'
import { toast } from 'sonner'
import {
  Dialog,
  DialogContent,
} from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Skeleton } from '@/components/ui/skeleton'
import { CodeEditor, getLanguageFromFilename, SupportedLanguage, type CodeEditorHandle } from '@/components/code-editor'
import { validateConfigFile, ValidationResult } from '@/lib/config-validation'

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

interface FileEditorDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  templateId: string
  filePath: string
  fileName: string
  readOnly?: boolean
  onSaveSuccess?: () => void
  initialContent?: string
  isNewFile?: boolean
  embedded?: boolean
}

export function FileEditorDialog({
  open,
  onOpenChange,
  templateId,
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
  const [isLoading, setIsLoading] = useState(!isNewFile)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [hasChanges, setHasChanges] = useState(isNewFile)
  const [showDiscardDialog, setShowDiscardDialog] = useState(false)
  const [isFullscreen, setIsFullscreen] = useState(false)
  const [selectedLanguage, setSelectedLanguage] = useState<SupportedLanguage>(
    getLanguageFromFilename(fileName)
  )
  const [isPreviewMode, setIsPreviewMode] = useState(false)
  const previewValues = useMemo(() => getPreviewValues(), [])

  const previewContent = useMemo(() => {
    if (!isPreviewMode) return content
    return replaceVariables(content, previewValues)
  }, [content, isPreviewMode, previewValues])

  const variablesInContent = useMemo(() => findVariablesInContent(content), [content])
  const [showDiff, setShowDiff] = useState(false)

  const handleInsertVariable = useCallback((placeholder: string) => {
    if (isPreviewMode || readOnly) return
    if (editorRef.current) {
      editorRef.current.insertAtCursor(placeholder)
      return
    }
    setContent(prev => prev + placeholder)
  }, [isPreviewMode, readOnly])

  const loadFile = useCallback(async () => {
    if (!open || !templateId || !filePath) return

    setIsLoading(true)
    setLoadError(null)

    try {
      const response = await api.get(`/api/templates/${templateId}/files/${filePath}/content`)
      const fileContent = response.data.data?.content || ''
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
  }, [open, templateId, filePath])

  useEffect(() => {
    if (open && !isNewFile) {
      void loadFile()
    }
    if (open) {
      setSelectedLanguage(getLanguageFromFilename(fileName))
    }
  }, [open, loadFile, fileName, isNewFile])

  useEffect(() => {
    setHasChanges(isNewFile ? true : content !== originalContent)
  }, [content, originalContent, isNewFile])

  // Validation
  const validation = useMemo<ValidationResult>(() => {
    if (!content) return { valid: true, errors: [], warnings: [] }
    return validateConfigFile(fileName, content)
  }, [content, fileName])

  const hasErrors = validation.errors.length > 0
  const hasWarnings = validation.warnings.length > 0

  const saveMutation = useMutation({
    mutationFn: async (newContent: string) => {
      const response = await api.put(
        `/api/templates/${templateId}/files/${filePath}/content`,
        { content: newContent }
      )
      return response.data
    },
    onSuccess: () => {
      toast.success('File saved')
      setOriginalContent(content)
      setHasChanges(false)
      void queryClient.invalidateQueries({ queryKey: ['template', templateId] })
      void queryClient.invalidateQueries({ queryKey: ['template-files', templateId] })
      onSaveSuccess?.()
    },
    onError: (error: unknown) => {
      const message = getApiErrorMessage(error, 'Failed to save file')
      toast.error('Save failed', { description: message })
    },
  })

  const handleSave = useCallback(() => {
    if (!hasChanges || readOnly || isPreviewMode) return
    saveMutation.mutate(content)
  }, [content, hasChanges, readOnly, isPreviewMode, saveMutation])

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
    const blob = new Blob([content], { type: 'text/plain' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = fileName
    document.body.appendChild(a)
    a.click()
    document.body.removeChild(a)
    URL.revokeObjectURL(url)
  }, [content, fileName])

  const languageOptions: { value: SupportedLanguage; label: string }[] = [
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

  const editorPane = (
        <>
          <div className="px-4 py-3 border-b space-y-0">
            <div className="flex items-center justify-between gap-3">
              <div className="flex items-center gap-3 min-w-0">
                <FileCode className="h-5 w-5 text-muted-foreground shrink-0" />
                <div className="min-w-0">
                  <h3 className="text-base font-medium flex items-center gap-2 flex-wrap">
                    {fileName}
                    {hasChanges && (
                      <Badge variant="secondary" className="text-xs">
                        Unsaved
                      </Badge>
                    )}
                    {readOnly && (
                      <Badge variant="outline" className="text-xs">
                        Read Only
                      </Badge>
                    )}
                    {!isLoading && !loadError && content && (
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
                  </h3>
                  <p className="text-xs text-muted-foreground mt-0.5 truncate">{filePath}</p>
                </div>
              </div>
              <div className="flex items-center gap-2 shrink-0">
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button variant="outline" size="sm" className="h-8">
                      {languageOptions.find(l => l.value === selectedLanguage)?.label || 'Language'}
                      <ChevronDown className="h-3 w-3 ml-1" />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    {languageOptions.map((lang) => (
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
                {!isPreviewMode && (
                  <TemplateVariablesPanel
                    content={content}
                    onInsert={handleInsertVariable}
                  />
                )}
                {variablesInContent.length > 0 && (
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Button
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
                    variant="ghost"
                    size="icon"
                    className="h-8 w-8"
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

          <div className={cn('flex-1 overflow-hidden min-h-0', !embedded && (isFullscreen ? 'grow' : 'min-h-[500px]'))}>
            {isPreviewMode && (
              <div className="bg-warning/10 border-b border-warning/30 px-4 py-1.5 flex items-center gap-2 text-sm">
                <Eye className="h-4 w-4 text-warning" />
                <span className="text-warning">
                  Preview mode - Variables replaced with sample values
                </span>
                <Button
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
                <Button onClick={loadFile} variant="outline">
                  <RotateCcw className="h-4 w-4 mr-2" />
                  Retry
                </Button>
              </div>
            ) : (
              <CodeEditor
                ref={editorRef}
                value={isPreviewMode ? previewContent : content}
                onChange={isPreviewMode ? undefined : setContent}
                language={selectedLanguage}
                readOnly={readOnly || isPreviewMode}
                height={embedded ? '100%' : isFullscreen ? 'calc(100vh - 180px)' : '60vh'}
                onSave={handleSave}
                className="border-0 rounded-none h-full"
                validationErrors={validation.errors}
                validationWarnings={validation.warnings}
              />
            )}
          </div>

          {!isLoading && !loadError && content && (
            <ValidationResultsPanel
              validation={validation}
              isFullscreen={isFullscreen}
            />
          )}

          {showDiff && hasChanges && !isNewFile && (
            <div className="border-t px-4 py-3">
              <div className="flex items-center justify-between mb-2">
                <span className="text-sm font-medium flex items-center gap-2">
                  <GitCompare className="h-4 w-4 text-muted-foreground" />
                  Review Changes
                </span>
                <Button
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
                maxHeight={isFullscreen ? '250px' : '200px'}
              />
            </div>
          )}

          <div className="px-4 py-3 border-t flex flex-row justify-between">
            <div className="flex items-center gap-2">
              <Button variant="outline" size="sm" onClick={handleDownload}>
                <Download className="h-4 w-4 mr-2" />
                Download
              </Button>
              {hasChanges && !readOnly && (
                <Button variant="ghost" size="sm" onClick={handleReset}>
                  <RotateCcw className="h-4 w-4 mr-2" />
                  Reset
                </Button>
              )}
              {hasChanges && !isNewFile && !readOnly && (
                <Button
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
              <Button variant="outline" size="sm" onClick={handleClose}>
                <X className="h-4 w-4 mr-2" />
                {hasChanges ? 'Cancel' : 'Close'}
              </Button>
              {!readOnly && (
                <Button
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
            className={cn(
              'flex flex-col gap-0 p-0 [&>button]:hidden',
              isFullscreen
                ? 'max-w-none! w-screen! h-screen! max-h-screen! rounded-none! top-0! left-0! translate-x-0! translate-y-0!'
                : 'max-w-5xl w-[90vw] max-h-[85vh]'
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
            <AlertDialogAction onClick={handleDiscard} className="bg-destructive text-destructive-foreground hover:bg-destructive/90">
              Discard
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}
