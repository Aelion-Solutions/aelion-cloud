'use client'

import { PanelShell, PanelToolbar, PanelBody } from '@/components/shell'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { ResourceTagEditor } from '@/components/tags/resource-tag-editor'
import { usePermission } from '@/hooks/use-permission'
import { Alert, AlertDescription } from '@/components/ui/alert'
import {
  MoreVertical,
  Server,
  ArrowUpDown,
  FileBox,
  Info,
  Gauge,
  Clock,
  Pause,
  Play,
  Activity,
  AlertTriangle,
  CloudUpload,
  Users,
  CheckCircle,
  Loader2,
  Droplets,
  RotateCcw,
  ShieldAlert,
  XCircle,
} from 'lucide-react'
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
  formatScalingMetric,
  getLastScaleEvent,
  normalizeGroupStatus,
  formatScaleEventTime,
  scaleActionLabel,
  isGroupAutoscaled,
  groupStatusBadgeVariant,
  unhealthyMembersLabel,
  isGroupCapacityDraining,
  isGroupHealCircuitOpen,
  type GroupListItem,
} from './group-helpers'

function getNodeSyncStatusBadge(status: string) {
  switch (status) {
    case 'synced':
      return <Badge className="bg-success/10 text-success border-success/20 text-xs">Synced</Badge>
    case 'syncing':
      return <Badge className="bg-primary/10 text-primary border-primary/20 text-xs">Syncing</Badge>
    case 'outdated':
      return <Badge className="bg-warning/10 text-warning border-warning/20 text-xs">Outdated</Badge>
    case 'error':
      return <Badge variant="destructive" className="text-xs">Error</Badge>
    default:
      return <Badge variant="outline" className="text-xs capitalize">{status}</Badge>
  }
}

export interface GroupCardActions {
  onAccess: () => void
  onEdit: () => void
  onDelete: () => void
  onViewServers: () => void
  onToggleScaling: (resume: boolean) => void
  onSyncTemplate: () => void
  onRollout: (mode: 'gradual' | 'full') => void
  onCancelRollout?: () => void
  onResetHealCircuit?: () => void
  onDrainCapacity: () => void
  onCancelDrain: () => void
}

export interface GroupCardOptions {
  serverCount: number
  unhealthyCount: number
  canUpdate: boolean
  canDelete: boolean
  isToggleScalingPending: boolean
  isSyncTemplatePending: boolean
  isDrainPending: boolean
  isCancelRolloutPending?: boolean
  isResetHealCircuitPending?: boolean
  actions: GroupCardActions
}

export interface GroupCardProps {
  group: GroupListItem
  options: GroupCardOptions
}

export function GroupCard({ group, options }: GroupCardProps) {
  const { checkPermission } = usePermission()
  const canEditTags = checkPermission('tags.update')
  const {
    serverCount,
    unhealthyCount,
    canUpdate,
    canDelete,
    isToggleScalingPending,
    isSyncTemplatePending,
    isDrainPending,
    isCancelRolloutPending = false,
    isResetHealCircuitPending = false,
    actions: {
      onAccess,
      onEdit,
      onDelete,
      onViewServers,
      onToggleScaling,
      onSyncTemplate,
      onRollout,
      onCancelRollout,
      onResetHealCircuit,
      onDrainCapacity,
      onCancelDrain,
    },
  } = options
  const status = normalizeGroupStatus(group.status)
  const autoscaled = isGroupAutoscaled(group)
  const draining = isGroupCapacityDraining(group)
  const healCircuitOpen = isGroupHealCircuitOpen(group)
  const lastScaleEvent = getLastScaleEvent(group)
  const unhealthyLabel = unhealthyMembersLabel(unhealthyCount)
  const canDrain = canUpdate && status === 'paused' && !draining && serverCount > 0
  const showResume = status === 'paused' || group.scaling?.enabled === false

  return (
    <PanelShell className="flex flex-col hover-subtle">
      <PanelToolbar className="flex-col items-stretch gap-3">
        <div className="flex items-center justify-between w-full">
          <div className="flex items-center gap-2 flex-wrap">
            <p className="text-sm font-medium">{group.name}</p>
            <ResourceTagEditor
              resourceType="groups"
              resourceId={group.id}
              canEdit={canEditTags}
            />
            <Badge variant="outline" className="text-xs text-muted-foreground">
              {autoscaled ? 'Autoscaled' : 'Manual'}
            </Badge>
            <Badge
              variant={groupStatusBadgeVariant(status)}
              className="text-xs capitalize"
              title={
                status === 'error' && lastScaleEvent?.message
                  ? lastScaleEvent.message
                  : undefined
              }
            >
              {status}
            </Badge>
            {draining && (
              <Badge variant="secondary" className="bg-warning/10 text-warning text-xs">
                <Droplets className="h-3 w-3 mr-1" />
                Draining capacity
              </Badge>
            )}
            {healCircuitOpen && (
              <Badge
                variant="outline"
                className="border-amber-500/40 bg-amber-500/15 text-amber-800 dark:text-amber-300 text-xs"
              >
                <ShieldAlert className="h-3 w-3 mr-1" />
                Heal circuit open
              </Badge>
            )}
            {unhealthyLabel && (
              <Badge variant="destructive" className="text-xs">
                {unhealthyLabel}
              </Badge>
            )}
          </div>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="ghost" size="icon">
                <MoreVertical className="h-4 w-4" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem onClick={onAccess}>
                <Users className="h-4 w-4 mr-2" />
                Members
              </DropdownMenuItem>
              <DropdownMenuItem onClick={onEdit} disabled={!canUpdate}>
                Edit
                {!canUpdate && (
                  <span className="ml-auto text-xs text-muted-foreground">No access</span>
                )}
              </DropdownMenuItem>
              <DropdownMenuItem onClick={onViewServers}>View Servers</DropdownMenuItem>
              <DropdownMenuItem
                className="text-destructive"
                onClick={onDelete}
                disabled={!canDelete}
              >
                Delete
                {!canDelete && (
                  <span className="ml-auto text-xs text-muted-foreground">No access</span>
                )}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
        {group.description && (
          <p className="text-sm text-muted-foreground mt-1">{group.description}</p>
        )}
        {group.templateDrift?.templateEmpty && (
          <Alert variant="destructive" className="mt-2 py-2">
            <AlertTriangle className="h-4 w-4" />
            <AlertDescription className="text-xs">
              Template has no files - upload files before rollout or provisioning.
            </AlertDescription>
          </Alert>
        )}
        {group.templateSync && !group.templateSync.ready && (
          <Alert className="mt-2 border-primary/40 bg-primary/10 py-2">
            <CloudUpload className="h-4 w-4 text-primary" />
            <AlertDescription className="text-xs space-y-2">
              <p>
                Template must be synced to {group.templateSync.requiredNodeIds.length} node(s)
                before rollout.
              </p>
              {group.templateSync.nodes.length > 0 && (
                <div className="rounded-md border bg-background/60 overflow-x-auto">
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>Node</TableHead>
                        <TableHead>Status</TableHead>
                        <TableHead className="hidden sm:table-cell">Progress</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {group.templateSync.nodes.map((node) => (
                        <TableRow key={node.nodeId}>
                          <TableCell>
                            <span className="font-medium">{node.nodeName}</span>
                            {node.error && (
                              <p className="text-destructive mt-0.5 line-clamp-2">{node.error}</p>
                            )}
                          </TableCell>
                          <TableCell>{getNodeSyncStatusBadge(node.status)}</TableCell>
                          <TableCell className="hidden sm:table-cell text-muted-foreground">
                            {node.status === 'syncing' && node.progress != null
                              ? `${node.progress}%`
                              : '-'}
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </div>
              )}
              {canUpdate && (
                <Button
                  size="sm"
                  variant="outline"
                  className="h-7 text-xs"
                  disabled={isSyncTemplatePending}
                  onClick={onSyncTemplate}
                >
                  Sync template to nodes
                </Button>
              )}
            </AlertDescription>
          </Alert>
        )}
        {group.templateDrift?.detected && !group.templateDrift.rolloutActive && (
          <Alert className="mt-2 border-warning/40 bg-warning/10 py-2">
            <AlertTriangle className="h-4 w-4 text-warning" />
            <AlertDescription className="text-xs space-y-2">
              <p>
                Template updated (rev {group.templateDrift.deployedRevision} →{' '}
                {group.templateDrift.currentRevision}). Choose a rollout strategy.
              </p>
              {canUpdate && (
                <div className="flex flex-wrap gap-2 pt-1">
                  <Button
                    size="sm"
                    variant="outline"
                    className="h-7 text-xs"
                    disabled={group.templateSync != null && !group.templateSync.ready}
                    onClick={() => onRollout('gradual')}
                  >
                    Gradual rollout
                  </Button>
                  <Button
                    size="sm"
                    variant="destructive"
                    className="h-7 text-xs"
                    disabled={group.templateSync != null && !group.templateSync.ready}
                    onClick={() => onRollout('full')}
                  >
                    Full rollout
                  </Button>
                </div>
              )}
            </AlertDescription>
          </Alert>
        )}
        {healCircuitOpen && (
          <Alert className="mt-2 border-amber-500/40 bg-amber-500/10 py-2">
            <ShieldAlert className="h-4 w-4 text-amber-700 dark:text-amber-300" />
            <AlertDescription className="text-xs space-y-2">
              <p>
                Auto-heal circuit breaker tripped after repeated post-boot crashes. Inspect your
                template or plugins, then reset to resume auto-healing.
              </p>
              {canUpdate && onResetHealCircuit && (
                <Button
                  size="sm"
                  variant="outline"
                  className="h-7 text-xs"
                  disabled={isResetHealCircuitPending}
                  onClick={onResetHealCircuit}
                >
                  {isResetHealCircuitPending ? (
                    <Loader2 className="h-3 w-3 mr-1.5 animate-spin" />
                  ) : (
                    <RotateCcw className="h-3 w-3 mr-1.5" />
                  )}
                  Reset Heal Circuit
                </Button>
              )}
            </AlertDescription>
          </Alert>
        )}
        {group.templateDrift?.rolloutActive && (
          <Alert className="mt-2 py-2">
            <Info className="h-4 w-4" />
            <AlertDescription className="text-xs space-y-1.5">
              <p className="font-medium capitalize">
                Template rollout in progress ({group.templateDrift.rolloutMode})
              </p>
              <p>{group.templateDrift.staleServerCount} stale server(s) remaining.</p>
              <div className="flex flex-wrap items-center gap-2 pt-0.5">
                <Button variant="link" className="h-auto p-0 text-xs" onClick={onViewServers}>
                  View servers
                </Button>
                {canUpdate && onCancelRollout && (
                  <Button
                    size="sm"
                    variant="destructive"
                    className="h-7 text-xs"
                    disabled={isCancelRolloutPending}
                    onClick={onCancelRollout}
                  >
                    {isCancelRolloutPending ? (
                      <Loader2 className="h-3 w-3 mr-1.5 animate-spin" />
                    ) : (
                      <XCircle className="h-3 w-3 mr-1.5" />
                    )}
                    Cancel Rollout
                  </Button>
                )}
              </div>
            </AlertDescription>
          </Alert>
        )}
      </PanelToolbar>
      <PanelBody className="flex-1 space-y-4">
        {group.templateDrift && (
          <div className="flex flex-wrap items-center gap-2 text-xs pb-3 border-b">
            <span className="text-muted-foreground">Template</span>
            <Badge variant="outline" className="font-mono">
              rev {group.templateDrift.deployedRevision}
              {group.templateDrift.deployedRevision !== group.templateDrift.currentRevision && (
                <> → {group.templateDrift.currentRevision}</>
              )}
            </Badge>
            {group.templateSync && (
              <Badge
                variant={group.templateSync.ready ? 'default' : 'secondary'}
                className={
                  group.templateSync.ready
                    ? 'bg-success/10 text-success'
                    : 'bg-warning/10 text-warning'
                }
              >
                {group.templateSync.ready ? (
                  <>
                    <CheckCircle className="h-3 w-3 mr-1" />
                    Nodes synced
                  </>
                ) : (
                  <>
                    <Loader2 className="h-3 w-3 mr-1 animate-spin" />
                    Sync pending
                  </>
                )}
              </Badge>
            )}
            {(group.templateDrift.staleServerCount ?? 0) > 0 && (
              <Badge variant="secondary" className="bg-warning/10 text-warning">
                {group.templateDrift.staleServerCount} stale
              </Badge>
            )}
            {group.templateDrift.rolloutActive && (
              <Badge variant="secondary" className="capitalize">
                Rollout: {group.templateDrift.rolloutMode}
              </Badge>
            )}
          </div>
        )}

        <div className="grid grid-cols-2 gap-3 text-sm">
          <div className="flex items-center gap-2 flex-wrap">
            <Server className="h-4 w-4 text-muted-foreground shrink-0" />
            <span className="text-muted-foreground">Servers:</span>
            <span className="font-medium">{serverCount}</span>
            {unhealthyCount > 0 && (
              <span className="text-destructive text-xs whitespace-nowrap">({unhealthyLabel})</span>
            )}
          </div>
          <div className="flex items-center gap-2">
            <FileBox className="h-4 w-4 text-muted-foreground" />
            <span className="truncate" title={group.template?.name}>
              {group.template?.name || (
                <span className="italic text-muted-foreground">No template</span>
              )}
            </span>
          </div>
        </div>

        {group.scaling?.enabled ? (
          <div className="space-y-3 border-t pt-3">
            <div className="flex items-center justify-between gap-2">
              <span className="text-sm text-muted-foreground">Auto-scaling</span>
              {canUpdate && (
                <div className="flex items-center gap-2">
                  {draining ? (
                    <Button
                      variant="outline"
                      size="sm"
                      className="h-8"
                      disabled={isDrainPending}
                      onClick={onCancelDrain}
                    >
                      {isDrainPending ? (
                        <Loader2 className="h-3.5 w-3.5 mr-1.5 animate-spin" />
                      ) : (
                        <Droplets className="h-3.5 w-3.5 mr-1.5" />
                      )}
                      Cancel drain
                    </Button>
                  ) : canDrain ? (
                    <Button
                      variant="outline"
                      size="sm"
                      className="h-8"
                      disabled={isDrainPending}
                      onClick={onDrainCapacity}
                    >
                      <Droplets className="h-3.5 w-3.5 mr-1.5" />
                      Drain capacity
                    </Button>
                  ) : null}
                  {showResume && draining ? (
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <span className="inline-flex">
                          <Button
                            variant="outline"
                            size="sm"
                            className="h-8"
                            disabled
                          >
                            <Play className="h-3.5 w-3.5 mr-1.5" />
                            Resume
                          </Button>
                        </span>
                      </TooltipTrigger>
                      <TooltipContent>Cancel capacity drain before resuming</TooltipContent>
                    </Tooltip>
                  ) : (
                    <Button
                      variant="outline"
                      size="sm"
                      className="h-8"
                      disabled={isToggleScalingPending || (showResume && draining)}
                      onClick={() => onToggleScaling(showResume)}
                    >
                      {showResume ? (
                        <>
                          <Play className="h-3.5 w-3.5 mr-1.5" />
                          Resume
                        </>
                      ) : (
                        <>
                          <Pause className="h-3.5 w-3.5 mr-1.5" />
                          Pause
                        </>
                      )}
                    </Button>
                  )}
                </div>
              )}
            </div>

            <div className="flex items-center justify-between text-sm">
              <span className="text-muted-foreground flex items-center gap-2">
                <ArrowUpDown className="h-4 w-4" /> Instances
              </span>
              <span className="font-medium">
                {group.scaling.minInstances} – {group.scaling.maxInstances}
              </span>
            </div>

            <div className="flex items-center justify-between text-sm">
              <span className="text-muted-foreground flex items-center gap-2">
                <Gauge className="h-4 w-4" /> Metric
              </span>
              <span className="capitalize">
                {formatScalingMetric(group.scaling?.scalingMetric)}
              </span>
            </div>

            <div className="grid grid-cols-2 gap-2 text-xs">
              <div className="flex items-center gap-1.5 p-2 rounded-md bg-muted/50">
                <span className="text-muted-foreground">Scale up at</span>
                <span className="font-medium">{group.scaling.scaleUpThreshold ?? 80}%</span>
              </div>
              <div className="flex items-center gap-1.5 p-2 rounded-md bg-muted/50">
                <span className="text-muted-foreground">Scale down at</span>
                <span className="font-medium">{group.scaling.scaleDownThreshold ?? 20}%</span>
              </div>
            </div>

            <div className="flex items-center justify-between text-xs text-muted-foreground">
              <span className="flex items-center gap-1">
                <Clock className="h-3 w-3" />
                Eval: {group.scaling.evaluationPeriod ?? 120}s
              </span>
              <span>Cooldown: {group.scaling.cooldownPeriod ?? 300}s</span>
            </div>

            {lastScaleEvent && (
              <div
                className={
                  lastScaleEvent.action === 'error'
                    ? 'rounded-md border border-destructive/40 bg-destructive/10 p-2.5 text-xs space-y-1.5'
                    : 'rounded-md border bg-muted/30 p-2.5 text-xs space-y-1.5'
                }
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="flex items-center gap-1.5 font-medium capitalize">
                    <Activity className="h-3 w-3" />
                    {scaleActionLabel(lastScaleEvent.action)}
                  </span>
                  <span className="text-muted-foreground shrink-0">
                    {formatScaleEventTime(lastScaleEvent.at)}
                  </span>
                </div>
                <p className="text-muted-foreground leading-relaxed">{lastScaleEvent.message}</p>
                {(lastScaleEvent.currentInstances != null ||
                  lastScaleEvent.utilization != null) && (
                  <div className="flex flex-wrap gap-x-3 gap-y-1 text-muted-foreground">
                    {lastScaleEvent.utilization != null && (
                      <span>Utilization: {lastScaleEvent.utilization}%</span>
                    )}
                    {lastScaleEvent.currentInstances != null && (
                      <span>
                        Instances: {lastScaleEvent.currentInstances}
                        {lastScaleEvent.desiredInstances != null
                          ? ` → ${lastScaleEvent.desiredInstances}`
                          : ''}
                      </span>
                    )}
                  </div>
                )}
              </div>
            )}
          </div>
        ) : (
          <div className="space-y-3 border-t pt-3">
            <div className="flex items-center justify-between gap-2 text-sm text-muted-foreground">
              <span className="flex items-center gap-2">
                <ArrowUpDown className="h-4 w-4 opacity-50" />
                Auto-scaling disabled
              </span>
              {canUpdate && (draining || canDrain) && (
                <Button
                  variant="outline"
                  size="sm"
                  className="h-8"
                  disabled={isDrainPending}
                  onClick={draining ? onCancelDrain : onDrainCapacity}
                >
                  {isDrainPending ? (
                    <Loader2 className="h-3.5 w-3.5 mr-1.5 animate-spin" />
                  ) : (
                    <Droplets className="h-3.5 w-3.5 mr-1.5" />
                  )}
                  {draining ? 'Cancel drain' : 'Drain capacity'}
                </Button>
              )}
            </div>
            {draining && (
              <Badge variant="secondary" className="bg-warning/10 text-warning text-xs">
                Draining capacity…
              </Badge>
            )}
          </div>
        )}
      </PanelBody>
    </PanelShell>
  )
}
