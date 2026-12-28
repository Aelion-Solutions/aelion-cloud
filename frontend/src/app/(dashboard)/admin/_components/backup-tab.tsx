'use client'

import { useState } from 'react'
import Link from 'next/link'
import { useMutation } from '@tanstack/react-query'
import {
  ArrowUpRight,
  BookOpen,
  Download,
  Upload,
  CheckCircle2,
  Database,
  Shield,
  Users,
  Server,
  Package,
  Layers,
  Loader2,
} from 'lucide-react'
import { toast } from 'sonner'
import { api } from '@/lib/api'
import { formatDateTime } from '@/lib/format-date'
import {
  ActionButton,
  CheckboxControl,
  InlineNotice,
  KeyValueRow,
  Tag,
} from '@/ui'
import type {
  BrandingSettings,
  SecuritySettings,
  ServerDefaultSettings,
  MailSettings,
} from './types'
import {
  AdminPanel,
  AdminPanelBody,
  AdminPanelFooter,
  AdminPanelHeader,
  formatAdminError,
} from './admin-surface'

interface BackupTabProps {
  branding: BrandingSettings
  mail: MailSettings
  security: SecuritySettings
  serverDefaults: ServerDefaultSettings
  onImport: (data: {
    branding?: Partial<BrandingSettings>
    mail?: Partial<MailSettings>
    security?: Partial<SecuritySettings>
    serverDefaults?: Partial<ServerDefaultSettings>
  }) => void
}

interface RestoreOptions {
  restoreSettings: boolean
  restoreRoles: boolean
  restoreGroups: boolean
  restoreTemplates: boolean
}

interface BackupCounts {
  settings: number
  roles: number
  nodes: number
  templates: number
  groups: number
}

interface BackupValidationResult {
  valid: boolean
  errors: string[]
  warnings?: string[]
  exportedAt: string
  exportedBy?: string
  productVersion?: string
  version: string | number
  counts: BackupCounts
}

export function BackupTab(props: BackupTabProps) {
  void props
  const [parsedBackup, setParsedBackup] = useState<Record<string, unknown> | null>(null)
  const [backupValidation, setBackupValidation] = useState<BackupValidationResult | null>(null)
  const [restoreOptions, setRestoreOptions] = useState<RestoreOptions>({
    restoreSettings: true,
    restoreRoles: false,
    restoreGroups: false,
    restoreTemplates: false,
  })

  const createBackupMutation = useMutation({
    mutationFn: async () => {
      const { data } = await api.get('/api/backup/full')
      return data.data
    },
    onSuccess: (backupData) => {
      const blob = new Blob([JSON.stringify(backupData, null, 2)], { type: 'application/json' })
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = `aelion-backup-${new Date().toISOString().split('T')[0]}.aebak`
      document.body.appendChild(a)
      a.click()
      document.body.removeChild(a)
      URL.revokeObjectURL(url)
      toast.success('Backup created and downloaded successfully')
    },
    onError: (error: unknown) => {
      toast.error(formatAdminError(error, 'Failed to create backup'))
    },
  })

  const validateBackupMutation = useMutation({
    mutationFn: async (backup: Record<string, unknown>) => {
      const { data } = await api.post('/api/backup/validate', { backup })
      return data.data as BackupValidationResult
    },
    onSuccess: (validation: BackupValidationResult, backup) => {
      setBackupValidation(validation)
      if (validation.valid) {
        setParsedBackup(backup)
        toast.success('Backup file is valid and ready to restore')
      } else {
        setParsedBackup(null)
        toast.error(`Invalid backup file: ${validation.errors.join(', ')}`)
      }
    },
    onError: (error: unknown) => {
      toast.error(formatAdminError(error, 'Failed to validate backup'))
      setBackupValidation(null)
      setParsedBackup(null)
    },
  })

  const restoreBackupMutation = useMutation({
    mutationFn: async ({
      backup,
      options,
    }: {
      backup: Record<string, unknown>
      options: RestoreOptions
    }) => {
      const { data } = await api.post('/api/backup/restore', { backup, options })
      return data.data
    },
    onSuccess: () => {
      toast.success('Backup restored successfully')
      setBackupValidation(null)
      setParsedBackup(null)

      if (
        restoreOptions.restoreSettings &&
        !restoreOptions.restoreRoles &&
        !restoreOptions.restoreGroups &&
        !restoreOptions.restoreTemplates
      ) {
        toast.info('Settings imported — refresh the page to see changes')
      }
    },
    onError: (error: unknown) => {
      toast.error(formatAdminError(error, 'Failed to restore backup'))
    },
  })

  const handleFileSelect = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file) return

    try {
      const text = await file.text()
      const parsed: unknown = JSON.parse(text)
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
        toast.error('Failed to parse backup file')
        setBackupValidation(null)
        setParsedBackup(null)
      } else {
        validateBackupMutation.mutate(parsed as Record<string, unknown>)
      }
    } catch {
      toast.error('Failed to parse backup file')
      setBackupValidation(null)
      setParsedBackup(null)
    }

    e.target.value = ''
  }

  const handleRestore = () => {
    if (!backupValidation || !backupValidation.valid || !parsedBackup) {
      toast.error('Upload and validate a backup file first')
      return
    }

    restoreBackupMutation.mutate({
      backup: parsedBackup,
      options: restoreOptions,
    })
  }

  return (
    <div className="space-y-4">
      <h2 className="sr-only">Backup and restore</h2>

      <AdminPanel>
        <AdminPanelHeader
          icon={Download}
          title="Create Full Backup"
          description="Exports settings, roles, nodes, templates, and groups without passwords or secrets"
        />
        <AdminPanelBody>
          <div className="flex flex-wrap gap-2">
            {[
              { icon: Shield, label: 'Settings' },
              { icon: Users, label: 'Roles' },
              { icon: Server, label: 'Nodes' },
              { icon: Package, label: 'Templates' },
              { icon: Layers, label: 'Groups' },
            ].map(({ icon: Icon, label }) => (
              <Tag key={label} tone="neutral">
                <Icon size={13} strokeWidth={1.5} aria-hidden="true" />
                <span>{label}</span>
              </Tag>
            ))}
          </div>
        </AdminPanelBody>
        <AdminPanelFooter>
          <ActionButton
            variant="primary"
            size="sm"
            loading={createBackupMutation.isPending}
            leadingIcon={<Download size={14} strokeWidth={1.5} />}
            onClick={() => createBackupMutation.mutate()}
          >
            {createBackupMutation.isPending ? 'Creating backup' : 'Download Backup (.aebak)'}
          </ActionButton>
        </AdminPanelFooter>
      </AdminPanel>

      <AdminPanel>
        <AdminPanelHeader icon={Upload} title="Restore from backup" />
        <AdminPanelBody className="space-y-4">
          <div className="rounded-[var(--ae-radius-md)] border border-dashed border-[var(--ae-border-control)] bg-[var(--ae-bg-recessed)]/40 p-5 text-center">
            <input
              type="file"
              accept=".aebak,.aecnf,.json"
              className="hidden"
              id="restore-file"
              onChange={(e) => void handleFileSelect(e)}
              disabled={validateBackupMutation.isPending || restoreBackupMutation.isPending}
            />
            <label
              htmlFor="restore-file"
              className="flex cursor-pointer flex-col items-center gap-1.5"
            >
              {validateBackupMutation.isPending ? (
                <Loader2
                  size={24}
                  strokeWidth={1.5}
                  className="animate-spin text-[var(--ae-text-muted)]"
                  aria-hidden="true"
                />
              ) : backupValidation ? (
                <CheckCircle2
                  size={24}
                  strokeWidth={1.5}
                  className="text-[var(--ae-status-live)]"
                  aria-hidden="true"
                />
              ) : (
                <Upload
                  size={24}
                  strokeWidth={1.5}
                  className="text-[var(--ae-text-muted)]"
                  aria-hidden="true"
                />
              )}
              <span className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                {backupValidation ? 'Backup loaded and validated' : 'Select backup file to upload'}
              </span>
              <span className="text-[0.75rem] text-[var(--ae-text-muted)]">
                Supports .aebak or .aecnf formats
              </span>
            </label>
          </div>

          {backupValidation && backupValidation.valid ? (
            <div className="space-y-4 rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)]/40 p-4">
              <div className="space-y-1.5">
                <h4 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                  Backup Information
                </h4>
                <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] px-3">
                  <KeyValueRow
                    label="Exported"
                    value={formatDateTime(backupValidation.exportedAt, { includeSeconds: true })}
                    mono
                  />
                  <KeyValueRow label="By" value={backupValidation.exportedBy || '—'} />
                  <KeyValueRow
                    label="Version"
                    value={backupValidation.productVersion || 'Unknown'}
                    mono
                  />
                  <KeyValueRow label="Format" value={`v${backupValidation.version}`} mono />
                </div>
              </div>

              <div className="space-y-2">
                <h4 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
                  Backup contents
                </h4>
                <div className="flex flex-wrap gap-2">
                  <Tag tone="mono">
                    <Database size={12} strokeWidth={1.5} aria-hidden="true" />
                    Settings: {backupValidation.counts.settings}
                  </Tag>
                  <Tag tone="mono">
                    <Users size={12} strokeWidth={1.5} aria-hidden="true" />
                    Roles: {backupValidation.counts.roles}
                  </Tag>
                  <Tag tone="mono">
                    <Server size={12} strokeWidth={1.5} aria-hidden="true" />
                    Nodes: {backupValidation.counts.nodes}
                  </Tag>
                  <Tag tone="mono">
                    <Package size={12} strokeWidth={1.5} aria-hidden="true" />
                    Templates: {backupValidation.counts.templates}
                  </Tag>
                  <Tag tone="mono">
                    <Layers size={12} strokeWidth={1.5} aria-hidden="true" />
                    Groups: {backupValidation.counts.groups}
                  </Tag>
                </div>
              </div>

              {backupValidation.warnings && backupValidation.warnings.length > 0 ? (
                <div className="space-y-2">
                  {backupValidation.warnings.map((warning, i) => (
                    <InlineNotice key={i} tone="warn" title={warning} />
                  ))}
                </div>
              ) : null}

              <div className="space-y-2.5">
                <p className="text-[0.8125rem] font-medium text-[var(--ae-text-primary)]">
                  Restore options
                </p>
                <div className="space-y-2">
                  <CheckboxControl
                    id="restore-settings"
                    label="Restore settings (branding, mail, security, server defaults)"
                    checked={restoreOptions.restoreSettings}
                    onCheckedChange={(checked) =>
                      setRestoreOptions((prev) => ({ ...prev, restoreSettings: checked === true }))
                    }
                  />
                  <CheckboxControl
                    id="restore-roles"
                    label={`Restore custom roles (${backupValidation.counts.roles} available)`}
                    checked={restoreOptions.restoreRoles}
                    onCheckedChange={(checked) =>
                      setRestoreOptions((prev) => ({ ...prev, restoreRoles: checked === true }))
                    }
                    disabled={!backupValidation.counts.roles}
                  />
                  <CheckboxControl
                    id="restore-groups"
                    label={`Restore server groups (${backupValidation.counts.groups} available)`}
                    checked={restoreOptions.restoreGroups}
                    onCheckedChange={(checked) =>
                      setRestoreOptions((prev) => ({ ...prev, restoreGroups: checked === true }))
                    }
                    disabled={!backupValidation.counts.groups}
                  />
                  <CheckboxControl
                    id="restore-templates"
                    label={`Restore templates — metadata only (${backupValidation.counts.templates} available)`}
                    checked={restoreOptions.restoreTemplates}
                    onCheckedChange={(checked) =>
                      setRestoreOptions((prev) => ({ ...prev, restoreTemplates: checked === true }))
                    }
                    disabled={!backupValidation.counts.templates}
                  />
                </div>
              </div>

              <ActionButton
                variant="primary"
                className="w-full"
                loading={restoreBackupMutation.isPending}
                leadingIcon={<Upload size={15} strokeWidth={1.5} />}
                onClick={handleRestore}
              >
                {restoreBackupMutation.isPending ? 'Restoring' : 'Restore Selected Data'}
              </ActionButton>
            </div>
          ) : null}
        </AdminPanelBody>
        <AdminPanelFooter className="justify-between">
          <span className="text-[0.75rem] text-[var(--ae-text-muted)]">
            Restore behavior &amp; limits
          </span>
          <Link
            href="/docs/backups"
            className="inline-flex items-center gap-1.5 text-[0.75rem] font-medium text-[var(--ae-text-secondary)] transition-[color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)] hover:text-[var(--ae-text-primary)]"
          >
            <BookOpen size={14} strokeWidth={1.5} aria-hidden="true" />
            <span>Read backup guide</span>
            <ArrowUpRight size={13} strokeWidth={1.5} aria-hidden="true" />
          </Link>
        </AdminPanelFooter>
      </AdminPanel>
    </div>
  )
}
