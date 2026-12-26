'use client'

import Link from 'next/link'
import { PanelShell, PanelToolbar, PanelBody } from '@/components/shell'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Progress } from '@/components/ui/progress'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import {
  MoreHorizontal,
  Wifi,
  WifiOff,
  Shield,
  ShieldCheck,
  ShieldAlert,
  Cpu,
  MemoryStick,
  HardDrive,
  Server,
  Key,
  Pencil,
  Trash2,
  Clock,
  Activity,
  MonitorSmartphone,
  ExternalLink,
  Settings2,
  Boxes,
  Ban,
  Droplets,
  Undo2,
} from 'lucide-react'
import { cn } from '@/lib/utils'
import { formatMemory, ServerStatus } from '@aelion/shared'
import { formatNodeSessionUptime } from '@/lib/node-session'
import {
  getNodeAllocatableDiskMb,
  getNodeAllocatableMemoryMb,
  getNodeDiskWarningThreshold,
  getNodeHostDisk,
  getNodeHostMemory,
  getNodeMemoryWarningThreshold,
} from '@/lib/node-capacity'
import { getServerDisplayStatus } from '@/lib/server-normalize'
import { NodeCardApiData, ServerCardApiData } from '@/types'

type NodeData = NodeCardApiData
type ServerData = ServerCardApiData
export type { NodeCardApiData as NodeData, ServerCardApiData as ServerData }

interface NodeCardProps {
  node: NodeData
  servers: ServerData[]
  canUpdate: boolean
  canDelete: boolean
  onInventory: () => void
  onEdit: () => void
  onDelete: () => void
  onAuth: () => void
  onRemoteConfig: () => void
  onResources: () => void
  onCordon?: () => void
  onDrain?: () => void
  onUndrain?: () => void
}

const statusConfig: Record<string | number, { color: string; variant: 'default' | 'secondary' | 'destructive' | 'outline' }> = {
  [ServerStatus.RUNNING]: { color: 'bg-success', variant: 'default' },
  [ServerStatus.STOPPED]: { color: 'bg-muted-foreground', variant: 'secondary' },
  [ServerStatus.STARTING]: { color: 'bg-warning', variant: 'outline' },
  [ServerStatus.STOPPING]: { color: 'bg-warning', variant: 'outline' },
  [ServerStatus.CRASHED]: { color: 'bg-destructive', variant: 'destructive' },
  [ServerStatus.ERROR]: { color: 'bg-destructive', variant: 'destructive' },
  online: { color: 'bg-success', variant: 'default' },
  offline: { color: 'bg-muted-foreground', variant: 'secondary' },
  maintenance: { color: 'bg-warning', variant: 'outline' },
}

function getUsageToneClass(percent: number | null | undefined, warningAt: number): string {
  if (percent == null) return 'text-muted-foreground'
  if (percent >= warningAt + 10) return 'text-destructive'
  if (percent >= warningAt) return 'text-warning'
  return 'text-muted-foreground'
}

function formatNodeStatusLabel(status: string): string {
  const trimmed = status.trim()
  if (!trimmed) return 'Offline'
  return `${trimmed.charAt(0).toUpperCase()}${trimmed.slice(1).toLowerCase()}`
}

export function NodeCard({ node, servers, canUpdate, canDelete, onInventory, onEdit, onDelete, onAuth, onRemoteConfig, onResources, onCordon, onDrain, onUndrain }: NodeCardProps) {
  const runningServers = servers.filter((s) => getServerDisplayStatus(s) === ServerStatus.RUNNING).length
  const sessionUptimeLabel = formatNodeSessionUptime(node)
  
  // Resource calculations - allocation pool, not host RAM
  const memoryUsed = node.allocatedResources?.memory || 0
  const memoryTotal = getNodeAllocatableMemoryMb(node)
  const memoryPercent = memoryTotal > 0 ? (memoryUsed / memoryTotal) * 100 : 0
  const hostMemory = getNodeHostMemory(node)
  const memoryWarningAt = getNodeMemoryWarningThreshold(node)
  
  const diskUsed = node.allocatedResources?.disk || 0
  const diskTotal = getNodeAllocatableDiskMb(node)
  const diskPercent = diskTotal > 0 ? (diskUsed / diskTotal) * 100 : 0
  const hostDisk = getNodeHostDisk(node)
  const diskWarningAt = getNodeDiskWarningThreshold(node)

  const cpuCores = node.resources?.cpu || node.hardware?.cpu?.cores || 0
  const displayStatus = node.liveStatus || (node.isConnected ? 'online' : 'offline')
  const status = statusConfig[displayStatus] || statusConfig.offline

  return (
    <PanelShell className={cn(
      "group relative overflow-hidden hover-subtle",
      node.isConnected 
        ? "border-success/30" 
        : ""
    )}>
      {/* Top accent line */}
      <div className={cn(
        "absolute top-0 left-0 right-0 h-0.5",
        node.isConnected ? "bg-success" : "bg-muted-foreground/20"
      )} />

      <PanelToolbar>
        <div className="flex items-start justify-between gap-4 w-full">
          {/* Left: Icon + Info */}
          <div className="flex items-start gap-3 min-w-0 flex-1">
            {/* Connection Status Icon */}
            <div className={cn(
              "shrink-0 h-11 w-11 rounded-lg flex items-center justify-center transition-colors",
              node.isConnected 
                ? "bg-success/10 text-success" 
                : "bg-muted text-muted-foreground"
            )}>
              {node.isConnected ? (
                <Wifi className="h-5 w-5" />
              ) : (
                <WifiOff className="h-5 w-5" />
              )}
            </div>

            {/* Node Info */}
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-2 flex-wrap">
                <h3 className="font-semibold text-base truncate">{node.name}</h3>
                <Badge variant={status.variant} className="shrink-0 text-xs">
                  {formatNodeStatusLabel(String(displayStatus))}
                </Badge>
                {(node.isDraining || displayStatus === 'maintenance') && (
                  <Badge
                    variant="outline"
                    className="shrink-0 border-amber-500/40 bg-amber-500/15 text-xs text-amber-800 dark:text-amber-300"
                  >
                    Draining
                  </Badge>
                )}
                
                {/* Auth Status Icon */}
                <Tooltip>
                  <TooltipTrigger asChild>
                    <span className="shrink-0">
                      {node.isLocked ? (
                        <ShieldAlert className="h-4 w-4 text-destructive" />
                      ) : node.isRegistered ? (
                        <ShieldCheck className="h-4 w-4 text-success" />
                      ) : (
                        <Shield className="h-4 w-4 text-warning" />
                      )}
                    </span>
                  </TooltipTrigger>
                  <TooltipContent side="top">
                    {node.isLocked 
                      ? `Locked (${node.authFailures} failures)` 
                      : node.isRegistered 
                        ? 'Registered & Authenticated'
                        : 'Awaiting Registration'
                    }
                  </TooltipContent>
                </Tooltip>
              </div>
              
              <p className="text-sm text-muted-foreground font-mono mt-0.5 truncate">
                {node.hostname}
                {node.location && (
                  <span className="ml-2 text-xs">• {node.location}</span>
                )}
              </p>

              <div className="mt-2 flex flex-wrap items-center gap-1.5">
                {node.lastHeartbeat && (
                  <Badge variant="outline" className="text-[10px] px-1.5 py-0 h-5">
                    Last seen {new Date(node.lastHeartbeat).toLocaleTimeString()}
                  </Badge>
                )}
                {(node.missedHeartbeats ?? 0) > 0 && (
                  <Badge variant="destructive" className="text-[10px] px-1.5 py-0 h-5">
                    Missed {node.missedHeartbeats}
                  </Badge>
                )}
              </div>
            </div>
          </div>

          {/* Actions */}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="ghost" size="icon" className="h-8 w-8 shrink-0">
                <MoreHorizontal className="h-4 w-4" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-48">
              <DropdownMenuItem asChild>
                <Link href={`/nodes/${node.id}`}>
                  <ExternalLink className="h-4 w-4 mr-2" />
                  View Details
                </Link>
              </DropdownMenuItem>
              <DropdownMenuItem onClick={onInventory}>
                <Boxes className="h-4 w-4 mr-2" />
                View Inventory
              </DropdownMenuItem>
              <DropdownMenuItem onClick={onResources} disabled={!canUpdate}>
                <Cpu className="h-4 w-4 mr-2" />
                Resource Limits
              </DropdownMenuItem>
              {onCordon && (
                <DropdownMenuItem onClick={onCordon} disabled={!canUpdate}>
                  <Ban className="h-4 w-4 mr-2" />
                  Cordon Node
                </DropdownMenuItem>
              )}
              {onDrain && (
                <DropdownMenuItem onClick={onDrain} disabled={!canUpdate}>
                  <Droplets className="h-4 w-4 mr-2" />
                  Drain (Evacuate)
                </DropdownMenuItem>
              )}
              {onUndrain && (node.isDraining || displayStatus === 'maintenance') && (
                <DropdownMenuItem onClick={onUndrain} disabled={!canUpdate}>
                  <Undo2 className="h-4 w-4 mr-2" />
                  Undrain Node
                </DropdownMenuItem>
              )}
              <DropdownMenuSeparator />
              <DropdownMenuItem onClick={onRemoteConfig} disabled={!canUpdate}>
                <Settings2 className="h-4 w-4 mr-2" />
                Remote Config
              </DropdownMenuItem>
              <DropdownMenuItem onClick={onAuth} disabled={!canUpdate}>
                <Key className="h-4 w-4 mr-2" />
                Authentication
              </DropdownMenuItem>
              <DropdownMenuItem onClick={onEdit} disabled={!canUpdate}>
                <Pencil className="h-4 w-4 mr-2" />
                Edit Node
              </DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem 
                onClick={onDelete} 
                disabled={!canDelete}
                className="text-destructive focus:text-destructive"
              >
                <Trash2 className="h-4 w-4 mr-2" />
                Delete Node
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </PanelToolbar>

      <PanelBody className="space-y-4">
        {/* Resource Grid */}
        <div className="grid grid-cols-4 gap-3">
          {/* CPU */}
          <div className="text-center p-2 rounded-md bg-muted/50">
            <Cpu className="h-4 w-4 mx-auto text-muted-foreground mb-1" />
            <p className="text-sm font-semibold">{cpuCores}</p>
            <p className="text-[10px] text-muted-foreground uppercase">Cores</p>
          </div>

          {/* Allocatable memory pool */}
          <div className="text-center p-2 rounded-md bg-muted/50">
            <MemoryStick className="h-4 w-4 mx-auto text-muted-foreground mb-1" />
            <p className="text-sm font-semibold">{formatMemory(memoryTotal, true)}</p>
            <p className="text-[10px] text-muted-foreground uppercase">Alloc</p>
          </div>

          {/* Disk */}
          <div className="text-center p-2 rounded-md bg-muted/50">
            <HardDrive className="h-4 w-4 mx-auto text-muted-foreground mb-1" />
            <p className="text-sm font-semibold">{formatMemory(diskTotal, true)}</p>
            <p className="text-[10px] text-muted-foreground uppercase">Disk</p>
          </div>

          {/* Servers */}
          <div className="text-center p-2 rounded-md bg-muted/50">
            <Server className="h-4 w-4 mx-auto text-muted-foreground mb-1" />
            <p className="text-sm font-semibold">
              <span className="text-success">{runningServers}</span>
              <span className="text-muted-foreground">/{servers.length}</span>
            </p>
            <p className="text-[10px] text-muted-foreground uppercase">Servers</p>
          </div>
        </div>

        {/* Usage Bars */}
        <div className="space-y-2">
          <div className="flex items-center gap-2">
            <span className="text-xs text-muted-foreground w-16 shrink-0">Alloc</span>
            <Progress value={Math.min(100, memoryPercent)} className="h-1.5 flex-1" />
            <span
              className={cn(
                'w-16 text-right text-xs tabular-nums',
                getUsageToneClass(memoryPercent, memoryWarningAt),
              )}
            >
              {memoryPercent.toFixed(0)}%
            </span>
          </div>
          {hostMemory ? (
            <div className="flex items-center gap-2">
              <span className="text-xs text-muted-foreground w-16 shrink-0">Host</span>
              <Progress value={Math.min(100, hostMemory.usedPercent ?? 0)} className="h-1.5 flex-1" />
              <span
                className={cn(
                  'w-16 text-right text-xs tabular-nums',
                  getUsageToneClass(hostMemory.usedPercent, memoryWarningAt),
                )}
              >
                {hostMemory.usedPercent != null ? `${hostMemory.usedPercent.toFixed(0)}%` : '-'}
              </span>
            </div>
          ) : null}
          <div className="flex items-center gap-2">
            <span className="text-xs text-muted-foreground w-16 shrink-0">Disk</span>
            <Progress value={Math.min(100, diskPercent)} className="h-1.5 flex-1" />
            <span
              className={cn(
                'w-16 text-right text-xs tabular-nums',
                getUsageToneClass(diskPercent, diskWarningAt),
              )}
            >
              {diskPercent.toFixed(0)}%
            </span>
          </div>
          {hostDisk ? (
            <div className="flex items-center gap-2">
              <span className="text-xs text-muted-foreground w-16 shrink-0">Host disk</span>
              <Progress value={Math.min(100, hostDisk.usedPercent ?? 0)} className="h-1.5 flex-1" />
              <span
                className={cn(
                  'w-16 text-right text-xs tabular-nums',
                  getUsageToneClass(hostDisk.usedPercent, diskWarningAt),
                )}
              >
                {hostDisk.usedPercent != null ? `${hostDisk.usedPercent.toFixed(0)}%` : '-'}
              </span>
            </div>
          ) : null}
        </div>

        {/* Live System Info (only when connected) */}
        {node.isConnected && (
          <div className="grid grid-cols-2 gap-x-4 gap-y-2 text-xs rounded-md bg-muted/30 p-2.5">
            {sessionUptimeLabel && (
              <div className="flex items-center gap-1.5">
                <Clock className="h-3 w-3 text-muted-foreground" />
                <span className="text-muted-foreground">Session:</span>
                <span className="font-medium">{sessionUptimeLabel}</span>
              </div>
            )}
            {node.hardware?.system?.os && (
              <div className="flex items-center gap-1.5">
                <MonitorSmartphone className="h-3 w-3 text-muted-foreground" />
                <span className="text-muted-foreground truncate" title={node.hardware.system.os}>
                  {node.hardware.system.os.split(' ').slice(0, 2).join(' ')}
                </span>
              </div>
            )}
            {node.hardware?.memory && (
              <div className="flex items-center gap-1.5">
                <Activity className="h-3 w-3 text-muted-foreground" />
                <span className="text-muted-foreground">Free:</span>
                <span className="font-medium">{formatMemory(node.hardware.memory.available)}</span>
              </div>
            )}
            {hostDisk?.available != null && (
              <div className="flex items-center gap-1.5">
                <HardDrive className="h-3 w-3 text-muted-foreground" />
                <span className="text-muted-foreground">Disk free:</span>
                <span className="font-medium">{formatMemory(hostDisk.available)}</span>
              </div>
            )}
            {node.hardware?.java && node.hardware.java.length > 0 && (
              <div className="flex items-center gap-1.5">
                <span className="h-3 w-3 text-muted-foreground font-bold text-[10px]">J</span>
                <span className="text-muted-foreground">Java:</span>
                <span className="font-medium">
                  {node.hardware.java.find((j: { isDefault: boolean }) => j.isDefault)?.version || node.hardware.java[0].version}
                </span>
              </div>
            )}
          </div>
        )}

        {/* Offline Notice */}
        {!node.isConnected && (
          <div className="flex items-center gap-2 p-2 rounded-md bg-warning/10 text-warning text-xs">
            <WifiOff className="h-3.5 w-3.5 shrink-0" />
            <span>
              Daemon offline
              {node.lastHeartbeat && (
                <span className="text-muted-foreground ml-1">
                  · Last seen {new Date(node.lastHeartbeat).toLocaleString()}
                </span>
              )}
            </span>
          </div>
        )}

        {/* Quick Server List */}
        {servers.length > 0 && (
          <div>
            <div className="flex items-center justify-between mb-2">
              <span className="text-xs font-medium text-muted-foreground uppercase tracking-wide">
                Servers ({servers.length})
              </span>
            </div>
            <div className="space-y-1.5">
              {servers.slice(0, 3).map((server) => (
                <Link
                  key={server.id}
                  href={`/servers/${server.id}`}
                  className="flex items-center justify-between p-2 rounded-md bg-muted/30 hover:bg-muted/50 transition-colors group/server"
                >
                  <div className="flex items-center gap-2 min-w-0">
                    <div className={cn(
                      "h-2 w-2 rounded-full shrink-0",
                      statusConfig[getServerDisplayStatus(server)]?.color || 'bg-muted-foreground'
                    )} />
                    <span className="text-sm truncate">{server.name}</span>
                  </div>
                  <div className="flex items-center gap-3 text-xs text-muted-foreground">
                    <span>{server.onlinePlayers}/{server.maxPlayers}</span>
                    <ExternalLink className="h-3 w-3 opacity-0 group-hover/server:opacity-100 transition-opacity" />
                  </div>
                </Link>
              ))}
              {servers.length > 3 && (
                <p className="text-xs text-muted-foreground text-center py-1">
                  +{servers.length - 3} more servers
                </p>
              )}
            </div>
          </div>
        )}
      </PanelBody>
    </PanelShell>
  )
}
