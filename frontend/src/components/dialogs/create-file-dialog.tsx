'use client'

import { useCallback, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api, getApiErrorMessage } from '@/lib/api'
import { toast } from 'sonner'
import {
  ActionButton,
  Field,
  SelectField,
  Tag,
  VantageModal,
  type SelectOption,
} from '@/ui'
import { getDefaultTemplate } from '@/lib/config-validation'
import { FilePlus } from 'lucide-react'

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
  { value: 'custom', label: 'Custom file', description: 'Create any file' },
] as const

const FILE_TEMPLATE_OPTIONS: readonly SelectOption[] = FILE_TEMPLATES.map((template) => ({
  value: template.value,
  label:
    template.value === 'custom'
      ? template.label
      : `${template.label} - ${template.description}`,
}))

const EDITABLE_EXTENSIONS = [
  '.yml',
  '.yaml',
  '.json',
  '.properties',
  '.xml',
  '.toml',
  '.ini',
  '.conf',
  '.cfg',
  '.sh',
  '.bat',
  '.cmd',
  '.txt',
  '.md',
]

export function CreateFileDialog(props: CreateFileDialogProps) {
  const { templateId, currentPath = '', open } = props

  return (
    <CreateFileDialogContent
      key={`${templateId}:${currentPath}:${open ? 'open' : 'closed'}`}
      {...props}
      currentPath={currentPath}
    />
  )
}

function CreateFileDialogContent({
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

    const invalidChars = /[<>:"|?*\x00-\x1f]/
    if (invalidChars.test(name)) {
      return 'File name contains invalid characters'
    }

    if (name.includes('..') || name.startsWith('/') || name.startsWith('\\')) {
      return 'Invalid file name'
    }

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
        { content },
      )
      return { response: response.data, fullPath }
    },
    onSuccess: ({ fullPath }) => {
      toast.success('File created')
      void queryClient.invalidateQueries({ queryKey: ['template-files', templateId] })
      onOpenChange(false)
      onFileCreated?.(fullPath, fileName)
    },
    onError: (err: unknown) => {
      const message = getApiErrorMessage(err, 'Failed to create file')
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

  const directoryOptions: SelectOption[] = [
    { value: '__root__', label: '/ (root)' },
    ...directories.map((dir) => ({ value: dir, label: `/${dir}` })),
  ]

  const fullPath = targetDir ? `${targetDir}/${fileName}` : fileName
  const formId = `create-file-form-${templateId}`

  return (
    <VantageModal
      open={open}
      onOpenChange={onOpenChange}
      size="sm"
      icon={
        <FilePlus
          size={18}
          strokeWidth={1.5}
          className="text-[var(--ae-text-secondary)]"
          aria-hidden="true"
        />
      }
      title="Create New File"
      description="Create a new configuration file in the template"
      footer={
        <>
          <ActionButton type="button" variant="outline" onClick={() => onOpenChange(false)}>
            Cancel
          </ActionButton>
          <ActionButton
            type="submit"
            form={formId}
            variant="primary"
            loading={createMutation.isPending}
            disabled={!fileName || !!error}
          >
            {createMutation.isPending ? 'Creating' : 'Create File'}
          </ActionButton>
        </>
      }
    >
      <form
        id={formId}
        onSubmit={(e) => {
          e.preventDefault()
          handleCreate()
        }}
      >
        <div className="space-y-4">
          <SelectField
            id="fileTemplate"
            label="File Template"
            value={selectedTemplate}
            onValueChange={handleTemplateChange}
            placeholder="Select a template"
            options={FILE_TEMPLATE_OPTIONS}
          />

          <Field
            id="fileName"
            label="File Name"
            value={fileName}
            onChange={(e) => handleFileNameChange(e.target.value)}
            placeholder="e.g., config.yml"
            error={error ?? undefined}
          />

          <SelectField
            id="targetDirectory"
            label="Target Directory"
            value={targetDir || '__root__'}
            onValueChange={(val) => setTargetDir(val === '__root__' ? '' : val)}
            placeholder="Root directory"
            options={directoryOptions}
          />

          {fileName && !error && (
            <div className="space-y-2 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-3">
              <p className="text-[0.75rem] text-[var(--ae-text-muted)]">File will be created at:</p>
              <p className="break-all font-mono text-[0.8125rem] text-[var(--ae-text-primary)]">
                /{fullPath}
              </p>
              {selectedTemplate !== 'custom' && (
                <div>
                  <Tag tone="neutral">Pre-filled with default content</Tag>
                </div>
              )}
            </div>
          )}
        </div>
      </form>
    </VantageModal>
  )
}
