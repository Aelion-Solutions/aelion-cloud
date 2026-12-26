'use client'

import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import type { SnapshotApiItem } from '@/types/api-responses'
import { snapshotApi, getApiErrorMessage } from '@/lib/api'
import {
  flatToSnapshotForms,
  scheduleFormToFlatPayload,
  offsiteFormToFlatPayload,
  formatOffsiteTargetLabel,
  type SnapshotSettingsRestResponse,
} from '@/lib/snapshot-settings'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Badge } from '@/components/ui/badge'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  Archive,
  RotateCcw,
  Trash2,
  Plus,
  Clock,
  Upload,
  AlertCircle,
  CheckCircle,
  RefreshCw,
  Settings as SettingsIcon,
} from 'lucide-react'
import { toast } from 'sonner'
import { RestoreSnapshotDialog } from '@/components/dialogs/restore-snapshot-dialog'
import {
  SNAPSHOT_INTERVAL_MIN,
  SNAPSHOT_INTERVAL_MAX,
  type SnapshotScheduleFormData,
  type SnapshotOffsiteFormData,
} from '@/types/snapshots'
import {
  TabBody,
  TabEmpty,
  TabFooter,
  TabSectionTitle,
  TabShell,
  TabToolbar,
} from './tab-shell'

interface SnapshotsTabProps {
  serverId: string
}

interface SnapshotStatsResponse {
  totalSize: number
  lastBackup?: string | Date | null
}

function getSnapshotSizeBytes(snapshot: SnapshotApiItem): number {
  if (typeof snapshot.size === 'number') {
    return snapshot.size
  }

  if (typeof snapshot.sizeBytes === 'bigint') {
    return Number(snapshot.sizeBytes)
  }

  if (typeof snapshot.sizeBytes === 'number') {
    return snapshot.sizeBytes
  }

  return 0
}

function formatSnapshotStatusLabel(status?: string): string {
  const normalized = (status ?? '').trim().toLowerCase()
  if (!normalized) return 'Unknown'
  return normalized
    .split(/[_\s-]+/)
    .filter(Boolean)
    .map((part) => `${part.charAt(0).toUpperCase()}${part.slice(1)}`)
    .join(' ')
}

function canRestoreSnapshotStatus(status?: string): boolean {
  const normalized = (status ?? '').trim().toLowerCase()
  return normalized !== 'failed' && normalized !== 'corrupted' && normalized !== 'pending' && normalized !== 'in_progress'
}

function getSnapshotStatusVariant(status?: string): 'default' | 'destructive' | 'secondary' {
  const normalizedStatus = (status ?? '').toLowerCase()
  if (normalizedStatus === 'failed' || normalizedStatus === 'corrupted') {
    return 'destructive'
  }

  if (
    normalizedStatus === 'available' ||
    normalizedStatus === 'restored' ||
    normalizedStatus === 'completed'
  ) {
    return 'default'
  }

  return 'secondary'
}

export function SnapshotsTab({ serverId }: SnapshotsTabProps) {
  const queryClient = useQueryClient()
  const [activeTab, setActiveTab] = useState<'backups' | 'schedule' | 'offsite'>('backups')
  const [restoreDialogOpen, setRestoreDialogOpen] = useState(false)
  const [selectedSnapshotId, setSelectedSnapshotId] = useState<string | null>(null)
  const [deleteConfirmId, setDeleteConfirmId] = useState<string | null>(null)
  const [scheduleEditing, setScheduleEditing] = useState(false)
  const [offsiteEditing, setOffsiteEditing] = useState(false)
  const [createDialogOpen, setCreateDialogOpen] = useState(false)
  const [createOptions, setCreateOptions] = useState({
    compress: true,
    includeWorlds: true,
    includeLogs: false,
    includeCache: false,
  })

  const [scheduleForm, setScheduleForm] = useState<SnapshotScheduleFormData>({
    enabled: false,
    intervalMinutes: 1440,
    includeWorlds: true,
    includeLogs: false,
    includeCache: false,
  })

  const [offsiteForm, setOffsiteForm] = useState<SnapshotOffsiteFormData>({
    enabled: false,
    provider: '' as 'S3' | 'MinIO' | '',
    bucket: '',
    region: 'us-east-1',
    endpoint: '',
    accessKeyId: '',
    secretAccessKey: '',
  })

  const {
    data: snapshots,
    isLoading: snapshotsLoading,
    isError: snapshotsError,
    error: snapshotsErrorObj,
    refetch: refetchSnapshots,
  } = useQuery<SnapshotApiItem[]>({
    queryKey: ['server-backups', serverId],
    queryFn: async () => {
      const response = await snapshotApi.getSnapshots(serverId)
      return response.data.data || []
    },
    refetchInterval: 30000,
  })

  const { data: settings } = useQuery<SnapshotSettingsRestResponse>({
    queryKey: ['backup-settings', serverId],
    queryFn: async () => {
      const response = await snapshotApi.getSettings(serverId)
      const data = response.data.data as SnapshotSettingsRestResponse
      const forms = flatToSnapshotForms(data)
      setScheduleForm(forms.schedule)
      setOffsiteForm(forms.offsite)
      return data
    },
  })

  const { data: stats } = useQuery<SnapshotStatsResponse>({
    queryKey: ['backup-stats', serverId],
    queryFn: async () => {
      const response = await snapshotApi.getSnapshotStats(serverId)
      return response.data.data
    },
    refetchInterval: 60000,
  })

  const createSnapshotMutation = useMutation({
    mutationFn: async () => {
      return await snapshotApi.createSnapshot(serverId, { options: createOptions })
    },
    onSuccess: () => {
      toast.success('Snapshot created')
      setCreateDialogOpen(false)
      void queryClient.invalidateQueries({ queryKey: ['server-backups', serverId] })
      void queryClient.invalidateQueries({ queryKey: ['backup-stats', serverId] })
    },
    onError: (error: unknown) => {
      toast.error(
        `Failed to create snapshot: ${getApiErrorMessage(error, 'Failed to create snapshot')}`,
      )
    },
  })

  const updateSettingsMutation = useMutation({
    mutationFn: async () => {
      const payload = {
        ...(scheduleEditing ? scheduleFormToFlatPayload(scheduleForm) : {}),
        ...(offsiteEditing ? offsiteFormToFlatPayload(offsiteForm) : {}),
      }
      return await snapshotApi.updateSettings(serverId, payload)
    },
    onSuccess: () => {
      toast.success('Snapshot settings updated')
      setScheduleEditing(false)
      setOffsiteEditing(false)
      void queryClient.invalidateQueries({ queryKey: ['backup-settings', serverId] })
    },
    onError: (error: unknown) => {
      toast.error(
        `Failed to update settings: ${getApiErrorMessage(error, 'Failed to update settings')}`,
      )
    },
  })

  const deleteSnapshotMutation = useMutation({
    mutationFn: async (snapshotId: string) => {
      return await snapshotApi.deleteSnapshot(serverId, snapshotId)
    },
    onSuccess: () => {
      toast.success('Snapshot deleted')
      setDeleteConfirmId(null)
      void queryClient.invalidateQueries({ queryKey: ['server-backups', serverId] })
      void queryClient.invalidateQueries({ queryKey: ['backup-stats', serverId] })
    },
    onError: (error: unknown) => {
      toast.error(
        `Failed to delete snapshot: ${getApiErrorMessage(error, 'Failed to delete snapshot')}`,
      )
    },
  })

  const formatBytes = (bytes: number | bigint) => {
    const value = typeof bytes === 'bigint' ? Number(bytes) : bytes
    if (value < 1024) return `${value} B`
    if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KB`
    if (value < 1024 * 1024 * 1024) return `${(value / (1024 * 1024)).toFixed(1)} MB`
    return `${(value / (1024 * 1024 * 1024)).toFixed(1)} GB`
  }

  const formatDate = (date: string | Date | undefined) => {
    if (!date) return 'Unknown'
    const parsed = new Date(date)
    if (Number.isNaN(parsed.getTime())) return 'Unknown'
    return parsed.toLocaleString()
  }

  const getOffsiteStatusBadge = (status?: string) => {
    switch ((status ?? '').toLowerCase()) {
      case 'uploaded':
        return (
          <Badge className="bg-success/10 text-success border-success/20">
            <CheckCircle className="h-3 w-3 mr-1" />
            Uploaded
          </Badge>
        )
      case 'pending':
        return (
          <Badge className="bg-warning/10 text-warning border-warning/20">
            <Clock className="h-3 w-3 mr-1" />
            Pending
          </Badge>
        )
      case 'failed':
        return (
          <Badge className="bg-destructive/10 text-destructive border-destructive/20">
            <AlertCircle className="h-3 w-3 mr-1" />
            Failed
          </Badge>
        )
      default:
        return <Badge variant="secondary">Not configured</Badge>
    }
  }

  const renderSnapshotsList = () => {
    if (snapshotsLoading) {
      return <p className="py-8 text-center text-sm text-muted-foreground">Loading snapshots…</p>
    }
    if (snapshotsError) {
      return (
        <div className="py-8 text-center space-y-3">
          <p className="text-sm text-destructive">
            {getApiErrorMessage(snapshotsErrorObj, 'Failed to load snapshots')}
          </p>
          <Button variant="outline" size="sm" onClick={() => void refetchSnapshots()}>
            <RefreshCw className="h-3.5 w-3.5 mr-1.5" />
            Retry
          </Button>
        </div>
      )
    }
    if (!snapshots || snapshots.length === 0) {
      return (
        <TabEmpty
          icon={Archive}
          title="No snapshots yet"
          description="Create your first snapshot or enable scheduled snapshots to get started."
          action={
            <Button size="sm" onClick={() => setCreateDialogOpen(true)}>
              <Plus className="h-3.5 w-3.5 mr-1.5" />
              Create Snapshot
            </Button>
          }
        />
      )
    }
    return (
      <div className="ae-panel overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Created</TableHead>
              <TableHead>Size</TableHead>
              <TableHead>Status</TableHead>
              <TableHead>Offsite</TableHead>
              <TableHead>Inclusions</TableHead>
              <TableHead className="text-right">Actions</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {snapshots.map((snapshot) => {
              const restorable = canRestoreSnapshotStatus(snapshot.status)
              return (
              <TableRow key={snapshot.id}>
                <TableCell className="text-xs whitespace-nowrap text-muted-foreground">
                  {formatDate(snapshot.timestamp ?? snapshot.createdAt ?? '')}
                </TableCell>
                <TableCell className="text-sm tabular-nums">
                  {formatBytes(getSnapshotSizeBytes(snapshot))}
                </TableCell>
                <TableCell>
                  <Badge variant={getSnapshotStatusVariant(snapshot.status)}>
                    {formatSnapshotStatusLabel(snapshot.status)}
                  </Badge>
                </TableCell>
                <TableCell>{getOffsiteStatusBadge(snapshot.offsiteStatus)}</TableCell>
                <TableCell className="text-sm">
                  <div className="flex gap-1">
                    {snapshot.includeWorlds && (
                      <Badge variant="outline" className="text-xs">
                        Worlds
                      </Badge>
                    )}
                    {snapshot.includeLogs && (
                      <Badge variant="outline" className="text-xs">
                        Logs
                      </Badge>
                    )}
                    {snapshot.includeCache && (
                      <Badge variant="outline" className="text-xs">
                        Cache
                      </Badge>
                    )}
                  </div>
                </TableCell>
                <TableCell className="text-right">
                  <div className="flex justify-end gap-1">
                    <Button
                      variant="outline"
                      size="sm"
                      className="h-7 w-7 px-0"
                      aria-label="Restore snapshot"
                      title={restorable ? 'Restore snapshot' : 'Cannot restore an unavailable or failed snapshot'}
                      disabled={!restorable}
                      onClick={() => {
                        setSelectedSnapshotId(snapshot.id)
                        setRestoreDialogOpen(true)
                      }}
                    >
                      <RotateCcw className="h-3.5 w-3.5" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      className="h-7 w-7 px-0"
                      aria-label="Delete snapshot"
                      title="Delete snapshot"
                      onClick={() => setDeleteConfirmId(snapshot.id)}
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
              )
            })}
          </TableBody>
        </Table>
      </div>
    )
  }

  return (
    <TabShell>
      <Tabs
        value={activeTab}
        onValueChange={(v) => setActiveTab(v as typeof activeTab)}
        className="gap-0"
      >
        <TabToolbar>
          <TabsList className="h-8">
            <TabsTrigger value="backups" className="h-7 px-2.5 text-xs">
              <Archive className="h-3.5 w-3.5 mr-1.5" />
              Snapshots ({snapshots?.length || 0})
            </TabsTrigger>
            <TabsTrigger value="schedule" className="h-7 px-2.5 text-xs">
              <Clock className="h-3.5 w-3.5 mr-1.5" />
              Schedule
            </TabsTrigger>
            <TabsTrigger value="offsite" className="h-7 px-2.5 text-xs">
              <Upload className="h-3.5 w-3.5 mr-1.5" />
              Offsite
            </TabsTrigger>
          </TabsList>
          {activeTab === 'backups' && (
            <Button
              size="sm"
              className="h-7"
              onClick={() => setCreateDialogOpen(true)}
              disabled={createSnapshotMutation.isPending}
            >
              <Plus className="h-3.5 w-3.5 mr-1.5" />
              {createSnapshotMutation.isPending ? 'Creating…' : 'Create'}
            </Button>
          )}
        </TabToolbar>

        <TabsContent value="backups" className="mt-0">
          <TabBody className="space-y-3 pt-3">
            <div className="flex divide-x divide-border/60 rounded-md border border-border/70 text-sm">
              <div className="flex-1 px-3 py-2">
                <p className="text-[10px] font-medium uppercase tracking-wide text-muted-foreground">
                  Snapshots
                </p>
                <p className="font-semibold tabular-nums">{snapshots?.length || 0}</p>
              </div>
              <div className="flex-1 px-3 py-2">
                <p className="text-[10px] font-medium uppercase tracking-wide text-muted-foreground">
                  Total size
                </p>
                <p className="font-semibold tabular-nums">{formatBytes(stats?.totalSize || 0)}</p>
              </div>
              <div className="flex-1 px-3 py-2">
                <p className="text-[10px] font-medium uppercase tracking-wide text-muted-foreground">
                  Last snapshot
                </p>
                <p className="truncate font-semibold text-xs sm:text-sm">
                  {stats?.lastBackup ? formatDate(stats.lastBackup) : 'Never'}
                </p>
              </div>
            </div>

            {renderSnapshotsList()}
          </TabBody>
        </TabsContent>

        <TabsContent value="schedule" className="mt-0">
          {!scheduleEditing ? (
            <TabBody className="space-y-4 pt-3">
              <section className="space-y-2.5">
                <TabSectionTitle>Snapshot schedule</TabSectionTitle>
                <p className="text-sm text-muted-foreground">
                  {settings?.scheduleEnabled ? (
                    <span className="text-success">
                      Enabled - every {settings.intervalMinutes} minutes
                    </span>
                  ) : (
                    <span className="text-warning">Disabled</span>
                  )}
                </p>
              </section>
              <Button
                size="sm"
                className="h-8"
                variant="outline"
                onClick={() => setScheduleEditing(true)}
              >
                <SettingsIcon className="h-3.5 w-3.5 mr-1.5" />
                Edit schedule
              </Button>
            </TabBody>
          ) : (
            <form
              onSubmit={(e) => {
                e.preventDefault()
                updateSettingsMutation.mutate()
              }}
            >
              <TabBody className="space-y-4 pt-3">
                <section className="space-y-2.5">
                  <TabSectionTitle>Schedule</TabSectionTitle>
                  <label className="flex items-center gap-2">
                    <Checkbox
                      checked={scheduleForm.enabled}
                      onCheckedChange={(checked) =>
                        setScheduleForm((prev) => ({ ...prev, enabled: checked as boolean }))
                      }
                    />
                    <span className="text-sm font-medium">Enable scheduled snapshots</span>
                  </label>

                  {scheduleForm.enabled && (
                    <div className="space-y-1">
                      <Label htmlFor="interval" className="text-xs text-muted-foreground">
                        Interval (minutes)
                      </Label>
                      <Input
                        id="interval"
                        type="number"
                        min={SNAPSHOT_INTERVAL_MIN}
                        max={SNAPSHOT_INTERVAL_MAX}
                        className="h-8 w-36"
                        value={scheduleForm.intervalMinutes}
                        onChange={(e) =>
                          setScheduleForm((prev) => ({
                            ...prev,
                            intervalMinutes: Math.max(
                              SNAPSHOT_INTERVAL_MIN,
                              Number.parseInt(e.target.value, 10) || SNAPSHOT_INTERVAL_MIN,
                            ),
                          }))
                        }
                      />
                      <p className="text-xs text-muted-foreground">
                        {SNAPSHOT_INTERVAL_MIN}–{SNAPSHOT_INTERVAL_MAX} min (5 min to 7 days)
                      </p>
                    </div>
                  )}
                </section>

                {scheduleForm.enabled && (
                  <section className="space-y-2.5">
                    <TabSectionTitle>Include in snapshot</TabSectionTitle>
                    <div className="flex flex-wrap gap-4">
                      <label className="flex items-center gap-2">
                        <Checkbox
                          checked={scheduleForm.includeWorlds}
                          onCheckedChange={(checked) =>
                            setScheduleForm((prev) => ({
                              ...prev,
                              includeWorlds: checked as boolean,
                            }))
                          }
                        />
                        <span className="text-sm">Worlds</span>
                      </label>
                      <label className="flex items-center gap-2">
                        <Checkbox
                          checked={scheduleForm.includeLogs}
                          onCheckedChange={(checked) =>
                            setScheduleForm((prev) => ({
                              ...prev,
                              includeLogs: checked as boolean,
                            }))
                          }
                        />
                        <span className="text-sm">Logs</span>
                      </label>
                      <label className="flex items-center gap-2">
                        <Checkbox
                          checked={scheduleForm.includeCache}
                          onCheckedChange={(checked) =>
                            setScheduleForm((prev) => ({
                              ...prev,
                              includeCache: checked as boolean,
                            }))
                          }
                        />
                        <span className="text-sm">Cache</span>
                      </label>
                    </div>
                  </section>
                )}
              </TabBody>
              <TabFooter>
                <div className="flex gap-2">
                  <Button
                    type="submit"
                    size="sm"
                    className="h-8"
                    disabled={updateSettingsMutation.isPending}
                  >
                    {updateSettingsMutation.isPending ? 'Saving…' : 'Save'}
                  </Button>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    className="h-8"
                    onClick={() => setScheduleEditing(false)}
                    disabled={updateSettingsMutation.isPending}
                  >
                    Cancel
                  </Button>
                </div>
              </TabFooter>
            </form>
          )}
        </TabsContent>

        <TabsContent value="offsite" className="mt-0">
          {!offsiteEditing ? (
            <TabBody className="space-y-4 pt-3">
              <section className="space-y-2.5">
                <TabSectionTitle>Offsite storage</TabSectionTitle>
                <p className="text-sm text-muted-foreground">
                  {settings?.offsiteEnabled ? (
                    <span className="text-success">
                      Enabled -{' '}
                      {formatOffsiteTargetLabel(
                        true,
                        settings.offsiteTarget,
                        typeof settings.offsiteConfig?.bucket === 'string'
                          ? settings.offsiteConfig.bucket
                          : undefined,
                      )}
                    </span>
                  ) : (
                    <span className="text-warning">Disabled</span>
                  )}
                </p>
              </section>
              <Button
                size="sm"
                className="h-8"
                variant="outline"
                onClick={() => setOffsiteEditing(true)}
              >
                <SettingsIcon className="h-3.5 w-3.5 mr-1.5" />
                Configure
              </Button>
            </TabBody>
          ) : (
            <form
              onSubmit={(e) => {
                e.preventDefault()
                updateSettingsMutation.mutate()
              }}
            >
              <TabBody className="space-y-4 pt-3">
                <section className="space-y-2.5">
                  <TabSectionTitle>Offsite uploads</TabSectionTitle>
                  <label className="flex items-center gap-2">
                    <Checkbox
                      checked={offsiteForm.enabled}
                      onCheckedChange={(checked) =>
                        setOffsiteForm((prev) => ({ ...prev, enabled: checked as boolean }))
                      }
                    />
                    <span className="text-sm font-medium">Enable offsite backup uploads</span>
                  </label>
                </section>

                {offsiteForm.enabled && (
                  <section className="space-y-3">
                    <TabSectionTitle>Provider</TabSectionTitle>
                    <div className="flex flex-wrap gap-3">
                      <div className="space-y-1">
                        <Label htmlFor="provider" className="text-xs text-muted-foreground">
                          Provider
                        </Label>
                        <Select
                          value={offsiteForm.provider}
                          onValueChange={(value: SnapshotOffsiteFormData['provider']) =>
                            setOffsiteForm((prev) => ({ ...prev, provider: value }))
                          }
                        >
                          <SelectTrigger id="provider" className="h-8 w-40">
                            <SelectValue placeholder="Select provider" />
                          </SelectTrigger>
                          <SelectContent>
                            <SelectItem value="S3">Amazon S3</SelectItem>
                            <SelectItem value="MinIO">MinIO</SelectItem>
                          </SelectContent>
                        </Select>
                      </div>

                      {offsiteForm.provider === 'MinIO' && (
                        <div className="space-y-1">
                          <Label htmlFor="endpoint" className="text-xs text-muted-foreground">
                            Endpoint
                          </Label>
                          <Input
                            id="endpoint"
                            className="h-8 w-56"
                            placeholder="minio.example.com:9000"
                            value={offsiteForm.endpoint}
                            onChange={(e) =>
                              setOffsiteForm((prev) => ({ ...prev, endpoint: e.target.value }))
                            }
                          />
                        </div>
                      )}

                      <div className="space-y-1">
                        <Label htmlFor="bucket" className="text-xs text-muted-foreground">
                          Bucket
                        </Label>
                        <Input
                          id="bucket"
                          className="h-8 w-44"
                          placeholder="my-backups"
                          value={offsiteForm.bucket}
                          onChange={(e) =>
                            setOffsiteForm((prev) => ({ ...prev, bucket: e.target.value }))
                          }
                        />
                      </div>

                      {offsiteForm.provider === 'S3' && (
                        <div className="space-y-1">
                          <Label htmlFor="region" className="text-xs text-muted-foreground">
                            Region
                          </Label>
                          <Input
                            id="region"
                            className="h-8 w-36"
                            placeholder="us-east-1"
                            value={offsiteForm.region}
                            onChange={(e) =>
                              setOffsiteForm((prev) => ({ ...prev, region: e.target.value }))
                            }
                          />
                        </div>
                      )}
                    </div>

                    <div className="flex flex-wrap gap-3">
                      <div className="space-y-1">
                        <Label htmlFor="accessKey" className="text-xs text-muted-foreground">
                          Access key ID
                        </Label>
                        <Input
                          id="accessKey"
                          className="h-8 w-52"
                          placeholder="AKIA..."
                          value={offsiteForm.accessKeyId}
                          onChange={(e) =>
                            setOffsiteForm((prev) => ({ ...prev, accessKeyId: e.target.value }))
                          }
                        />
                      </div>
                      <div className="space-y-1">
                        <Label htmlFor="secretKey" className="text-xs text-muted-foreground">
                          Secret access key
                        </Label>
                        <Input
                          id="secretKey"
                          type="password"
                          className="h-8 w-52"
                          placeholder="••••••••"
                          value={offsiteForm.secretAccessKey}
                          onChange={(e) =>
                            setOffsiteForm((prev) => ({
                              ...prev,
                              secretAccessKey: e.target.value,
                            }))
                          }
                        />
                      </div>
                    </div>
                  </section>
                )}
              </TabBody>
              <TabFooter>
                <div className="flex gap-2">
                  <Button
                    type="submit"
                    size="sm"
                    className="h-8"
                    disabled={updateSettingsMutation.isPending}
                  >
                    {updateSettingsMutation.isPending ? 'Saving…' : 'Save'}
                  </Button>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    className="h-8"
                    onClick={() => setOffsiteEditing(false)}
                    disabled={updateSettingsMutation.isPending}
                  >
                    Cancel
                  </Button>
                </div>
              </TabFooter>
            </form>
          )}
        </TabsContent>
      </Tabs>

      {selectedSnapshotId && (
        <RestoreSnapshotDialog
          open={restoreDialogOpen}
          onOpenChange={setRestoreDialogOpen}
          serverId={serverId}
          snapshotId={selectedSnapshotId}
          onSuccess={() => {
            void queryClient.invalidateQueries({ queryKey: ['server-backups', serverId] })
          }}
        />
      )}

      <AlertDialog
        open={deleteConfirmId !== null}
        onOpenChange={(open) => !open && setDeleteConfirmId(null)}
      >
        <AlertDialogContent>
          <AlertDialogTitle>Delete Snapshot?</AlertDialogTitle>
          <AlertDialogDescription>
            This action cannot be undone. The snapshot will be permanently deleted.
          </AlertDialogDescription>
          <div className="flex gap-3 justify-end pt-4">
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => deleteConfirmId && deleteSnapshotMutation.mutate(deleteConfirmId)}
              disabled={deleteSnapshotMutation.isPending}
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
            >
              {deleteSnapshotMutation.isPending ? 'Deleting...' : 'Delete'}
            </AlertDialogAction>
          </div>
        </AlertDialogContent>
      </AlertDialog>

      <Dialog open={createDialogOpen} onOpenChange={setCreateDialogOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Create Snapshot</DialogTitle>
          </DialogHeader>
          <div className="space-y-3 py-2">
            <label className="flex items-center gap-3">
              <Checkbox
                checked={createOptions.compress}
                onCheckedChange={(checked) =>
                  setCreateOptions((p) => ({ ...p, compress: checked === true }))
                }
              />
              <span className="text-sm">Compress archive</span>
            </label>
            <label className="flex items-center gap-3">
              <Checkbox
                checked={createOptions.includeWorlds}
                onCheckedChange={(checked) =>
                  setCreateOptions((p) => ({ ...p, includeWorlds: checked === true }))
                }
              />
              <span className="text-sm">Include worlds</span>
            </label>
            <label className="flex items-center gap-3">
              <Checkbox
                checked={createOptions.includeLogs}
                onCheckedChange={(checked) =>
                  setCreateOptions((p) => ({ ...p, includeLogs: checked === true }))
                }
              />
              <span className="text-sm">Include logs</span>
            </label>
            <label className="flex items-center gap-3">
              <Checkbox
                checked={createOptions.includeCache}
                onCheckedChange={(checked) =>
                  setCreateOptions((p) => ({ ...p, includeCache: checked === true }))
                }
              />
              <span className="text-sm">Include cache</span>
            </label>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setCreateDialogOpen(false)}>
              Cancel
            </Button>
            <Button
              onClick={() => createSnapshotMutation.mutate()}
              disabled={createSnapshotMutation.isPending}
            >
              {createSnapshotMutation.isPending ? 'Creating...' : 'Create'}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </TabShell>
  )
}
