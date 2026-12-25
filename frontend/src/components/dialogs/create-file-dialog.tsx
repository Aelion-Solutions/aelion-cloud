'use client'

import { useState, useCallback } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api, getApiErrorMessage } from '@/lib/api'
import { toast } from 'sonner'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Badge } from '@/components/ui/badge'
import { getDefaultTemplate } from '@/lib/config-validation'
import { FilePlus, Folder, FileCode, AlertCircle } from 'lucide-react'
import { cn } from '@/lib/utils'

interface CreateFileDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  templateId: string
  currentPath?: string
  directories: string[]
  onFileCreated?: (filePath: string, fileName: string) => void
}

const FILE_TEMPLATES = [
  { value: 'server.properties', label: 'server.properties', description: 'Vanilla server config' },
  { value: 'eula.txt', label: 'eula.txt', description: 'EULA acceptance file' },
  { value: 'bukkit.yml', label: 'bukkit.yml', description: 'Bukkit configuration' },
  { value: 'spigot.yml', label: 'spigot.yml', description: 'Spigot configuration' },
  { value: 'paper-global.yml', label: 'paper-global.yml', description: 'Paper global config' },
  { value: 'config.yml', label: 'config.yml', description: 'Generic YAML config' },
  { value: 'permissions.yml', label: 'permissions.yml', description: 'Permissions config' },
  { value: 'whitelist.json', label: 'whitelist.json', description: 'Player whitelist' },
  { value: 'ops.json', label: 'ops.json', description: 'Server operators' },
  { value: 'custom', label: 'Custom file...', description: 'Create any file' },
]

const EDITABLE_EXTENSIONS = [
  '.yml', '.yaml', '.json', '.properties', '.xml', '.toml',
  '.ini', '.conf', '.cfg', '.sh', '.bat', '.cmd', '.txt', '.md'
]

export function CreateFileDialog({
  open,
  onOpenChange,
  templateId,
  currentPath = '',
  directories,
  onFileCreated,
}: CreateFileDialogProps) {
  const queryClient = useQueryClient()
  const [selectedTemplate, setSelectedTemplate] = useState<string>('custom')
  const [fileName, setFileName] = useState('')
  const [targetDir, setTargetDir] = useState(currentPath)
  const [error, setError] = useState<string | null>(null)

  const validateFileName = useCallback((name: string): string | null => {
    if (!name.trim()) {
      return 'File name is required'
    }
    
    // Check for invalid characters
    const invalidChars = /[<>:"|?*\x00-\x1f]/
    if (invalidChars.test(name)) {
      return 'File name contains invalid characters'
    }
    
    // Check for path traversal
    if (name.includes('..') || name.startsWith('/') || name.startsWith('\\')) {
      return 'Invalid file name'
    }
    
    // Check extension is editable
    const ext = name.substring(name.lastIndexOf('.')).toLowerCase()
    if (!ext || ext === name) {
      return 'File must have an extension (e.g., .yml, .json, .properties)'
    }
    
    if (!EDITABLE_EXTENSIONS.includes(ext)) {
      return `Extension "${ext}" is not supported. Use: ${EDITABLE_EXTENSIONS.join(', ')}`
    }
    
    return null
  }, [])

  const createMutation = useMutation({
    mutationFn: async () => {
      const fullPath = targetDir ? `${targetDir}/${fileName}` : fileName
      const content = getDefaultTemplate(fileName)
      
      const response = await api.put(
        `/api/templates/${templateId}/files/${fullPath}/content`,
        { content }
      )
      return { response: response.data, fullPath }
    },
    onSuccess: ({ fullPath }) => {
      toast.success('File created')
      void queryClient.invalidateQueries({ queryKey: ['template-files', templateId] })
      onOpenChange(false)
      onFileCreated?.(fullPath, fileName)
    },
    onError: (error: unknown) => {
      const message = getApiErrorMessage(error, 'Failed to create file')
      toast.error('Creation failed', { description: message })
    },
  })

  const handleCreate = useCallback(() => {
    const validationError = validateFileName(fileName)
    if (validationError) {
      setError(validationError)
      return
    }
    setError(null)
    createMutation.mutate()
  }, [fileName, validateFileName, createMutation])

  const handleFileNameChange = useCallback((value: string) => {
    setFileName(value)
    setError(null)
  }, [])

  const handleTemplateChange = useCallback((value: string) => {
    setSelectedTemplate(value)
    if (value !== 'custom') {
      setFileName(value)
    }
    setError(null)
  }, [])

  const fullPath = targetDir ? `${targetDir}/${fileName}` : fileName

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent key={`${templateId}:${currentPath}:${open ? 'open' : 'closed'}`} className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <FilePlus className="h-5 w-5" />
            Create New File
          </DialogTitle>
          <DialogDescription>
            Create a new configuration file in the template
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-3 py-4">
          {/* Template Selection */}
          <div className="space-y-2">
            <Label>File Template</Label>
            <Select value={selectedTemplate} onValueChange={handleTemplateChange}>
              <SelectTrigger>
                <SelectValue placeholder="Select a template" />
              </SelectTrigger>
              <SelectContent>
                {FILE_TEMPLATES.map((template) => (
                  <SelectItem key={template.value} value={template.value}>
                    <div className="flex items-center gap-2">
                      <FileCode className="h-4 w-4 text-muted-foreground" />
                      <span>{template.label}</span>
                      {template.value !== 'custom' && (
                        <span className="text-xs text-muted-foreground">
                          - {template.description}
                        </span>
                      )}
                    </div>
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>

          {/* File Name */}
          <div className="space-y-2">
            <Label htmlFor="fileName">File Name</Label>
            <Input
              id="fileName"
              value={fileName}
              onChange={(e) => handleFileNameChange(e.target.value)}
              placeholder="e.g., config.yml"
              className={cn(error && 'border-destructive')}
            />
            {error && (
              <p className="text-sm text-destructive flex items-center gap-1">
                <AlertCircle className="h-3 w-3" />
                {error}
              </p>
            )}
          </div>

          {/* Target Directory */}
          <div className="space-y-2">
            <Label>Target Directory</Label>
            <Select value={targetDir || '__root__'} onValueChange={(val) => setTargetDir(val === '__root__' ? '' : val)}>
              <SelectTrigger>
                <SelectValue placeholder="Root directory" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="__root__">
                  <div className="flex items-center gap-2">
                    <Folder className="h-4 w-4 text-warning" />
                    <span>/ (root)</span>
                  </div>
                </SelectItem>
                {directories.map((dir) => (
                  <SelectItem key={dir} value={dir}>
                    <div className="flex items-center gap-2">
                      <Folder className="h-4 w-4 text-warning" />
                      <span>/{dir}</span>
                    </div>
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>

          {/* Preview */}
          {fileName && !error && (
            <div className="rounded-md bg-muted p-3">
              <Label className="text-xs text-muted-foreground">File will be created at:</Label>
              <p className="font-mono text-sm mt-1">/{fullPath}</p>
              {selectedTemplate !== 'custom' && (
                <Badge variant="secondary" className="mt-2 text-xs">
                  Pre-filled with default content
                </Badge>
              )}
            </div>
          )}
        </div>

        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button 
            onClick={handleCreate} 
            disabled={!fileName || !!error || createMutation.isPending}
          >
            {createMutation.isPending ? 'Creating...' : 'Create File'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
