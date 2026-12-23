'use client'

import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { api, getApiErrorMessage } from '@/lib/api'
import { PanelShell, PanelToolbar, PanelBody, PanelFooter, PanelNotice } from '@/components/shell'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { Download, Upload, AlertTriangle, CheckCircle2, Database, Shield, Users, Server, Package, Layers, Loader2 } from 'lucide-react'
import { toast } from 'sonner'
import type { 
  BrandingSettings, 
  SecuritySettings, 
  ServerDefaultSettings, 
  MailSettings 
} from './types'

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
      toast.error(getApiErrorMessage(error, 'Failed to create backup'))
    },
  })

  const validateBackupMutation = useMutation({
    mutationFn: async (backup: unknown) => {
      const { data } = await api.post('/api/backup/validate', { backup })
      return data.data
    },
    onSuccess: (validation: BackupValidationResult) => {
      setBackupValidation(validation)
      if (validation.valid) {
        toast.success('Backup file is valid and ready to restore')
      } else {
        toast.error(`Invalid backup file: ${validation.errors.join(', ')}`)
      }
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to validate backup'))
      setBackupValidation(null)
    },
  })

  const restoreBackupMutation = useMutation({
    mutationFn: async ({ backup, options }: { backup: BackupValidationResult; options: RestoreOptions }) => {
      const { data } = await api.post('/api/backup/restore', { backup, options })
      return data.data
    },
    onSuccess: () => {
      toast.success('Backup restored successfully!')
      setBackupValidation(null)
      
      // If only settings were restored, notify to save changes
      if (restoreOptions.restoreSettings && !restoreOptions.restoreRoles && !restoreOptions.restoreGroups && !restoreOptions.restoreTemplates) {
        toast.info('Settings imported! Refresh the page to see changes.')
      }
    },
    onError: (error: unknown) => {
      toast.error(getApiErrorMessage(error, 'Failed to restore backup'))
    },
  })
  
  const handleFileSelect = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file) return
    
    try {
      const text = await file.text()
      const backup = JSON.parse(text)
      
      // Validate the backup
      validateBackupMutation.mutate(backup)
    } catch {
      toast.error('Failed to parse backup file')
      setBackupValidation(null)
    }
    
    e.target.value = ''
  }

  const handleRestore = () => {
    if (!backupValidation || !backupValidation.valid) {
      toast.error('Please upload and validate a backup file first')
      return
    }

    restoreBackupMutation.mutate({
      backup: backupValidation,
      options: restoreOptions,
    })
  }

  return (
    <div className="space-y-3">
      <h2 className="sr-only">Backup & Restore</h2>

      <PanelShell>
        <PanelToolbar>
          <p className="flex items-center gap-2 text-sm font-medium">
            <Download className="h-4 w-4" />
            Create Full Backup
          </p>
        </PanelToolbar>
        <PanelBody className="space-y-3">
          <div className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
            <span className="inline-flex items-center gap-1.5">
              <Shield className="h-3.5 w-3.5" /> Settings
            </span>
            <span className="inline-flex items-center gap-1.5">
              <Users className="h-3.5 w-3.5" /> Roles
            </span>
            <span className="inline-flex items-center gap-1.5">
              <Server className="h-3.5 w-3.5" /> Nodes
            </span>
            <span className="inline-flex items-center gap-1.5">
              <Package className="h-3.5 w-3.5" /> Templates
            </span>
            <span className="inline-flex items-center gap-1.5">
              <Layers className="h-3.5 w-3.5" /> Groups
            </span>
          </div>
          <PanelNotice variant="warning">
            <strong>Security:</strong> Passwords, auth tokens, and other sensitive data are automatically excluded from backups.
          </PanelNotice>
        </PanelBody>
        <PanelFooter>
          <Button 
            onClick={() => createBackupMutation.mutate()}
            disabled={createBackupMutation.isPending}
            size="sm"
          >
            {createBackupMutation.isPending ? (
              <><Loader2 className="mr-2 h-4 w-4 animate-spin" /> Creating Backup...</>
            ) : (
              <><Download className="mr-2 h-4 w-4" /> Download Backup (.aebak)</>
            )}
          </Button>
        </PanelFooter>
      </PanelShell>
      
      <PanelShell>
        <PanelToolbar>
          <p className="flex items-center gap-2 text-sm font-medium">
            <Upload className="h-4 w-4" />
            Restore from Backup
          </p>
        </PanelToolbar>
        <PanelBody className="space-y-3">
          <div className="border-2 border-dashed rounded-lg p-4 text-center">
            <input
              type="file"
              accept=".aebak,.aecnf,.json"
              className="hidden"
              id="restore-file"
              onChange={handleFileSelect}
              disabled={validateBackupMutation.isPending || restoreBackupMutation.isPending}
            />
            <label
              htmlFor="restore-file"
              className="cursor-pointer flex flex-col items-center gap-1.5"
            >
              {validateBackupMutation.isPending ? (
                <Loader2 className="h-7 w-7 animate-spin text-muted-foreground" />
              ) : backupValidation ? (
                <CheckCircle2 className="h-7 w-7 text-success" />
              ) : (
                <Upload className="h-7 w-7 text-muted-foreground" />
              )}
              <span className="text-sm font-medium">
                {backupValidation ? 'Backup loaded and validated' : 'Click to upload backup file'}
              </span>
              <span className="text-xs text-muted-foreground">
                Supports .aebak or .aecnf formats
              </span>
            </label>
          </div>

          {backupValidation && backupValidation.valid && (
            <div className="space-y-3 rounded-lg border bg-muted/50 p-3">
              <div className="space-y-2">
                <h4 className="font-medium text-sm">Backup Information</h4>
                <div className="grid grid-cols-2 gap-2 text-xs">
                  <div>
                    <span className="text-muted-foreground">Exported:</span>{' '}
                    {new Date(backupValidation.exportedAt).toLocaleString()}
                  </div>
                  <div>
                    <span className="text-muted-foreground">By:</span>{' '}
                    {backupValidation.exportedBy}
                  </div>
                  <div>
                    <span className="text-muted-foreground">Version:</span>{' '}
                    {backupValidation.productVersion || 'Unknown'}
                  </div>
                  <div>
                    <span className="text-muted-foreground">Format:</span>{' '}
                    v{backupValidation.version}
                  </div>
                </div>
              </div>

              <div className="space-y-2">
                <h4 className="font-medium text-sm">Backup Contents</h4>
                <div className="grid grid-cols-2 gap-2 text-xs">
                  <div><Database className="h-3 w-3 inline mr-1" />Settings: {backupValidation.counts.settings}</div>
                  <div><Users className="h-3 w-3 inline mr-1" />Roles: {backupValidation.counts.roles}</div>
                  <div><Server className="h-3 w-3 inline mr-1" />Nodes: {backupValidation.counts.nodes}</div>
                  <div><Package className="h-3 w-3 inline mr-1" />Templates: {backupValidation.counts.templates}</div>
                  <div><Layers className="h-3 w-3 inline mr-1" />Groups: {backupValidation.counts.groups}</div>
                </div>
              </div>

              {backupValidation.warnings && backupValidation.warnings.length > 0 && (
                <div className="space-y-2">
                  {backupValidation.warnings.map((warning: string, i: number) => (
                    <PanelNotice key={i} variant="warning">{warning}</PanelNotice>
                  ))}
                </div>
              )}

              <div className="space-y-3 pt-2">
                <Label className="text-sm font-medium">Restore Options</Label>
                <div className="space-y-2">
                  <div className="flex items-center space-x-2">
                    <Checkbox
                      id="restore-settings"
                      checked={restoreOptions.restoreSettings}
                      onCheckedChange={(checked) =>
                        setRestoreOptions((prev) => ({ ...prev, restoreSettings: checked as boolean }))
                      }
                    />
                    <label htmlFor="restore-settings" className="text-sm cursor-pointer">
                      Restore settings (branding, mail, security, server defaults)
                    </label>
                  </div>
                  <div className="flex items-center space-x-2">
                    <Checkbox
                      id="restore-roles"
                      checked={restoreOptions.restoreRoles}
                      onCheckedChange={(checked) =>
                        setRestoreOptions((prev) => ({ ...prev, restoreRoles: checked as boolean }))
                      }
                      disabled={!backupValidation.counts.roles}
                    />
                    <label htmlFor="restore-roles" className="text-sm cursor-pointer">
                      Restore custom roles ({backupValidation.counts.roles} available)
                    </label>
                  </div>
                  <div className="flex items-center space-x-2">
                    <Checkbox
                      id="restore-groups"
                      checked={restoreOptions.restoreGroups}
                      onCheckedChange={(checked) =>
                        setRestoreOptions((prev) => ({ ...prev, restoreGroups: checked as boolean }))
                      }
                      disabled={!backupValidation.counts.groups}
                    />
                    <label htmlFor="restore-groups" className="text-sm cursor-pointer">
                      Restore server groups ({backupValidation.counts.groups} available)
                    </label>
                  </div>
                  <div className="flex items-center space-x-2">
                    <Checkbox
                      id="restore-templates"
                      checked={restoreOptions.restoreTemplates}
                      onCheckedChange={(checked) =>
                        setRestoreOptions((prev) => ({ ...prev, restoreTemplates: checked as boolean }))
                      }
                      disabled={!backupValidation.counts.templates}
                    />
                    <label htmlFor="restore-templates" className="text-sm cursor-pointer">
                      Restore templates - metadata only ({backupValidation.counts.templates} available)
                    </label>
                  </div>
                </div>
              </div>

              <Button 
                onClick={handleRestore}
                disabled={restoreBackupMutation.isPending}
                className="w-full"
              >
                {restoreBackupMutation.isPending ? (
                  <><Loader2 className="mr-2 h-4 w-4 animate-spin" /> Restoring...</>
                ) : (
                  <><Upload className="mr-2 h-4 w-4" /> Restore Selected Data</>
                )}
              </Button>
            </div>
          )}
        </PanelBody>
      </PanelShell>
      
      <PanelShell>
        <PanelToolbar>
          <p className="flex items-center gap-2 text-sm font-medium">
            <AlertTriangle className="h-4 w-4" />
            Important Notes
          </p>
        </PanelToolbar>
        <PanelBody className="space-y-2">
          <PanelNotice variant="warning"><strong>Security:</strong> Users and node authentication are never restored from backups for security reasons.</PanelNotice>
          <PanelNotice variant="warning"><strong>Template Files:</strong> Only template metadata is restored. Template files must be re-uploaded manually.</PanelNotice>
          <PanelNotice variant="warning"><strong>Atomic Restore:</strong> All selected data is restored in a single transaction. If any part fails, nothing is changed.</PanelNotice>
          <PanelNotice variant="warning"><strong>Refresh Required:</strong> After restore, refresh the page to see changes in the UI.</PanelNotice>
        </PanelBody>
      </PanelShell>
    </div>
  )
}
