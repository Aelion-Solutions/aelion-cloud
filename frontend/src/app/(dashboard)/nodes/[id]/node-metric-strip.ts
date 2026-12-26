import { formatDuration } from '@aelion/shared'
import {
  Activity,
  Boxes,
  Clock,
  Cpu,
  HardDrive,
  MemoryStick,
  Server,
  type LucideIcon,
} from 'lucide-react'
import { formatMemoryMiB } from '@/lib/format-memory'
import { getNodeAllocatableMemoryMb } from '@/lib/node-capacity'
import { formatNodeSessionUptime } from '@/lib/node-session'
import type { NodeApiResponse } from '@/types'

export interface NodeMetricStripItem {
  key: string
  icon: LucideIcon
  value: string | number
  label: string
  tone?: 'default' | 'success' | 'warning' | 'destructive'
}

interface ServerStats {
  total: number
  running: number
  stopped: number
  totalPlayers: number
  maxPlayers: number
}

interface ResourceUsage {
  cpu: number
}

interface BuildMetricStripItemsParams {
  node: NodeApiResponse
  serverStats: ServerStats
  resourceUsage: ResourceUsage
  liveMemoryUsage: number
  liveDiskUsage: number
}

function buildBaseMetricItems(
  node: NodeApiResponse,
  serverStats: ServerStats,
): NodeMetricStripItem[] {
  return [
    {
      key: 'servers',
      icon: Server,
      value: serverStats.total,
      label: `${serverStats.running} running · ${serverStats.stopped} stopped`,
    },
    {
      key: 'players',
      icon: Activity,
      value: serverStats.totalPlayers,
      label: `of ${serverStats.maxPlayers} max`,
    },
    {
      key: 'memory',
      icon: MemoryStick,
      value: formatMemoryMiB(node.allocatedResources.memory),
      label: `of ${formatMemoryMiB(getNodeAllocatableMemoryMb(node))} allocatable`,
    },
    {
      key: 'session',
      icon: Clock,
      value: formatNodeSessionUptime(node) ?? (node.isConnected ? 'N/A' : 'Offline'),
      label: node.sessionConnectedAt
        ? 'session uptime'
        : node.lastHeartbeat
          ? 'last seen'
          : 'never connected',
    },
  ]
}

function buildHardwareMetricItems(
  node: NodeApiResponse,
  resourceUsage: ResourceUsage,
  liveMemoryUsage: number,
  liveDiskUsage: number,
): NodeMetricStripItem[] {
  const items: NodeMetricStripItem[] = []
  const hardware = node.hardware
  if (!hardware) return items

  items.push({
    key: 'cpu',
    icon: Cpu,
    value: `${resourceUsage.cpu.toFixed(0)}%`,
    label: `${Math.max(0, node.allocatedResources.cpu)} of ${node.resources.cpu} cores`,
    tone: resourceUsage.cpu > 80 ? 'warning' : 'default',
  })

  if (hardware.memory) {
    items.push({
      key: 'ram',
      icon: MemoryStick,
      value: formatMemoryMiB(hardware.memory.available),
      label: `${liveMemoryUsage.toFixed(0)}% RAM used`,
    })
  }

  if (hardware.storage) {
    items.push({
      key: 'disk',
      icon: HardDrive,
      value: formatMemoryMiB(hardware.storage.available),
      label: `${liveDiskUsage.toFixed(0)}% disk used`,
    })
  }

  if (hardware.system?.uptime !== undefined) {
    items.push({
      key: 'sys-uptime',
      icon: Clock,
      value: formatDuration(hardware.system.uptime),
      label: 'system uptime',
    })
  }

  if (hardware.java && hardware.java.length > 0) {
    const defaultJava = hardware.java.find((j) => j.isDefault) ?? hardware.java[0]
    items.push({
      key: 'java',
      icon: Boxes,
      value: defaultJava.version,
      label: defaultJava.vendor,
    })
  }

  return items
}

export function buildNodeMetricStripItems(params: BuildMetricStripItemsParams): NodeMetricStripItem[] {
  const { node, serverStats, resourceUsage, liveMemoryUsage, liveDiskUsage } = params
  const items = buildBaseMetricItems(node, serverStats)
  if (node.isConnected && node.hardware) {
    items.push(...buildHardwareMetricItems(node, resourceUsage, liveMemoryUsage, liveDiskUsage))
  }
  return items
}
