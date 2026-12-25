'use client'

import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { getApiErrorMessage } from '@/lib/api'
import { validateConfigFile } from '@/lib/config-validation'
import { loadServerFileContent, saveServerFileContent } from './load-server-file'

export { loadServerFileContent, saveServerFileContent } from './load-server-file'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { toast } from 'sonner'
import { AlertTriangle, Info } from 'lucide-react'
import { cn } from '@/lib/utils'

interface UseServerConfigFileOptions {
  serverId: string
  path: string
  enabled?: boolean
}

export function useServerConfigFile({ serverId, path, enabled = true }: UseServerConfigFileOptions) {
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
        setError(getApiErrorMessage(err, 'Failed to load config file'))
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
        toast.error(getApiErrorMessage(err, 'Failed to save config file'))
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
      <p className="text-xs text-muted-foreground">Editing {filename} as plain text.</p>
      <Textarea
        value={content}
        onChange={(e) => onContentChange(e.target.value)}
        className="min-h-80 font-mono text-sm"
      />
    </div>
  )
}

interface ConfigNoticeProps {
  variant?: 'warning' | 'info'
  children: ReactNode
}

export function ConfigNotice({ variant = 'info', children }: ConfigNoticeProps) {
  const Icon = variant === 'warning' ? AlertTriangle : Info
  return (
    <div
      className={cn(
        'flex items-start gap-2 rounded-md border px-3 py-2 text-xs leading-relaxed',
        variant === 'warning'
          ? 'border-warning/35 bg-warning/10 text-warning'
          : 'border-border/70 bg-muted/40 text-muted-foreground',
      )}
    >
      <Icon className="mt-0.5 h-3.5 w-3.5 shrink-0" />
      <div className="min-w-0">{children}</div>
    </div>
  )
}

interface ConfigFileNoticesProps {
  existed: boolean
  filename: string
  isRunning?: boolean
  extra?: string
}

export function ConfigFileNotices({ existed, filename, isRunning, extra }: ConfigFileNoticesProps) {
  if (existed && !isRunning && !extra) return null
  return (
    <div className="space-y-2">
      {!existed && (
        <ConfigNotice>
          <span className="font-medium text-foreground">{filename}</span> was not found on disk.
          Saving will create it.
        </ConfigNotice>
      )}
      {isRunning && (
        <ConfigNotice variant="warning">
          Server is running - some software rewrites config on stop. Prefer editing while stopped.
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
  onReset: () => void
  onSave: () => void
  saveLabel?: string
}

export function ConfigActionBar({
  dirty,
  saving,
  onReset,
  onSave,
  saveLabel = 'Save Changes',
}: ConfigActionBarProps) {
  return (
    <div className="flex items-center justify-between gap-3 border-t border-border/60 pt-3">
      <p className="text-xs text-muted-foreground">
        {dirty ? 'Unsaved changes' : 'No changes'}
      </p>
      <div className="flex items-center gap-2">
        <Button type="button" variant="outline" size="sm" onClick={onReset} disabled={!dirty || saving}>
          Reset
        </Button>
        <Button type="button" size="sm" onClick={onSave} disabled={!dirty || saving}>
          {saving ? 'Saving…' : saveLabel}
        </Button>
      </div>
    </div>
  )
}
