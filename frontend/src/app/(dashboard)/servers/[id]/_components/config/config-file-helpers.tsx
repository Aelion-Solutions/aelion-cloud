'use client'

import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { getApiErrorMessage } from '@/lib/api'
import { formatError } from '@/lib/format-error'
import { validateConfigFile } from '@/lib/config-validation'
import { loadServerFileContent, saveServerFileContent } from './load-server-file'

export { loadServerFileContent, saveServerFileContent } from './load-server-file'
import { ActionButton, InlineNotice, TextAreaField } from '@/ui'
import { AlertTriangle } from 'lucide-react'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'

interface UseServerConfigFileOptions {
  serverId: string
  path: string
  enabled?: boolean
}

export function useServerConfigFile({
  serverId,
  path,
  enabled = true,
}: UseServerConfigFileOptions) {
  const [rawContent, setRawContent] = useState('')
  const [existed, setExisted] = useState(true)
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [reloadKey, setReloadKey] = useState(0)

  const reload = useCallback(() => setReloadKey((k) => k + 1), [])

  useEffect(() => {
    if (!enabled) return
    let cancelled = false
    void (async () => {
      try {
        setLoading(true)
        setError(null)
        const result = await loadServerFileContent(serverId, path)
        if (cancelled) return
        setRawContent(result.content)
        setExisted(result.existed)
      } catch (err: unknown) {
        if (cancelled) return
        setError(
          formatError(
            getApiErrorMessage(err, 'Failed to load config file'),
            'Failed to load config file',
          ),
        )
      } finally {
        if (!cancelled) setLoading(false)
      }
    })()
    return () => {
      cancelled = true
    }
  }, [serverId, path, enabled, reloadKey])

  const save = useCallback(
    async (content: string) => {
      const basename = path.split('/').pop() ?? path
      const validation = validateConfigFile(basename, content)
      if (!validation.valid) {
        const first = validation.errors[0]?.message ?? 'Invalid config'
        toast.error(first)
        return false
      }
      try {
        setSaving(true)
        await saveServerFileContent(serverId, path, content)
        setRawContent(content)
        setExisted(true)
        toast.success(`${basename} saved`)
        if (validation.warnings.length > 0) {
          toast.message(validation.warnings[0].message)
        }
        return true
      } catch (err: unknown) {
        toast.error(
          formatError(
            getApiErrorMessage(err, 'Failed to save config file'),
            'Failed to save config file',
          ),
        )
        return false
      } finally {
        setSaving(false)
      }
    },
    [serverId, path],
  )

  return {
    rawContent,
    setRawContent,
    existed,
    loading,
    saving,
    error,
    reload,
    save,
  }
}

interface RawEditorPanelProps {
  content: string
  onContentChange: (value: string) => void
  filename: string
  className?: string
}

export function RawEditorPanel({
  content,
  onContentChange,
  filename,
  className,
}: RawEditorPanelProps) {
  return (
    <div className={cn('space-y-2', className)}>
      <p className="text-[0.75rem] text-[var(--ae-text-muted)]">
        {`Editing ${filename} as plain text`}
      </p>
      <TextAreaField
        aria-label={`Raw ${filename} editor`}
        value={content}
        onChange={(e) => onContentChange(e.target.value)}
        className="min-h-80 font-mono text-[0.8125rem]"
      />
    </div>
  )
}

interface ConfigNoticeProps {
  variant?: 'warning' | 'info'
  children: ReactNode
}

export function ConfigNotice({ variant = 'info', children }: ConfigNoticeProps) {
  return <InlineNotice tone={variant === 'warning' ? 'warn' : 'active'} title={children} />
}

interface ConfigFileNoticesProps {
  existed: boolean
  filename: string
  extra?: string
}

export function ConfigFileNotices({ existed, filename, extra }: ConfigFileNoticesProps) {
  if (existed && !extra) return null
  return (
    <div className="space-y-2">
      {!existed && (
        <ConfigNotice>
          <span className="font-mono font-medium">{filename}</span> was not found on disk. Saving
          will create it
        </ConfigNotice>
      )}
      {extra && <ConfigNotice>{extra}</ConfigNotice>}
    </div>
  )
}

/** @deprecated Use ConfigFileNotices */
export function ConfigFileBanner(props: ConfigFileNoticesProps) {
  return <ConfigFileNotices {...props} />
}

interface ConfigActionBarProps {
  dirty: boolean
  saving: boolean
  isRunning?: boolean
  onReset: () => void
  onSave: () => void
  saveLabel?: string
}

export function ConfigActionBar({
  dirty,
  saving,
  isRunning = false,
  onReset,
  onSave,
  saveLabel = 'Save Changes',
}: ConfigActionBarProps) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--ae-border-subtle)] pt-3">
      <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1 text-[0.75rem]">
        <p className="text-[var(--ae-text-muted)]">
          {dirty ? 'Unsaved changes' : 'No changes'}
        </p>
        {dirty && isRunning ? (
          <span className="inline-flex items-center gap-1.5 text-[var(--ae-status-warn)]">
            <AlertTriangle size={13} strokeWidth={1.5} aria-hidden="true" />
            <span>Server is running — changes may be overwritten on stop</span>
          </span>
        ) : null}
      </div>
      <div className="flex items-center gap-2">
        <ActionButton
          type="button"
          variant="secondary"
          size="sm"
          onClick={onReset}
          disabled={!dirty || saving}
        >
          Reset
        </ActionButton>
        <ActionButton
          type="button"
          variant="primary"
          size="sm"
          onClick={onSave}
          disabled={!dirty || saving}
        >
          {saving ? 'Saving' : saveLabel}
        </ActionButton>
      </div>
    </div>
  )
}
