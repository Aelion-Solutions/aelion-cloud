'use client'

import { Label } from '@/components/ui/label'
import { Input } from '@/components/ui/input'
import { Separator } from '@/components/ui/separator'
import { Clock, Terminal } from 'lucide-react'
import type { RemoteConfigTabProps } from './types'

export function PerformanceTab({ config, onUpdate }: RemoteConfigTabProps) {
  return (
    <div className="space-y-3">
      <div className="space-y-3">
        <h4 className="text-sm font-medium flex items-center gap-2">
          <Clock className="h-4 w-4" />
          Heartbeat Settings
        </h4>

        <div className="space-y-2">
          <Label htmlFor="heartbeatInterval">Heartbeat Interval (seconds)</Label>
          <Input
            id="heartbeatInterval"
            type="number"
            min={5}
            max={120}
            value={Math.round((config.heartbeat?.interval ?? 30000) / 1000)}
            onChange={(e) => onUpdate('heartbeat', 'interval', Number.parseInt(e.target.value) * 1000)}
          />
          <p className="text-xs text-muted-foreground">
            How often the daemon reports status
          </p>
        </div>

        <div className="space-y-2">
          <Label htmlFor="heartbeatTimeout">Heartbeat Timeout (seconds)</Label>
          <Input
            id="heartbeatTimeout"
            type="number"
            min={30}
            max={300}
            value={Math.round((config.heartbeat?.timeout ?? 90000) / 1000)}
            onChange={(e) => onUpdate('heartbeat', 'timeout', Number.parseInt(e.target.value) * 1000)}
          />
          <p className="text-xs text-muted-foreground">
            Node marked offline after this many seconds without heartbeat
          </p>
        </div>
      </div>

      <Separator />

      <div className="space-y-3">
        <h4 className="text-sm font-medium flex items-center gap-2">
          <Terminal className="h-4 w-4" />
          Console Settings
        </h4>

        <div className="space-y-2">
          <Label htmlFor="bufferSize">Console Buffer Size</Label>
          <Input
            id="bufferSize"
            type="number"
            min={100}
            max={10000}
            value={config.console?.bufferSize ?? 1000}
            onChange={(e) => onUpdate('console', 'bufferSize', Number.parseInt(e.target.value))}
          />
          <p className="text-xs text-muted-foreground">
            Number of console lines to keep in memory
          </p>
        </div>

        <div className="space-y-2">
          <Label htmlFor="flushInterval">Flush Interval (ms)</Label>
          <Input
            id="flushInterval"
            type="number"
            min={50}
            max={1000}
            value={config.console?.flushInterval ?? 100}
            onChange={(e) => onUpdate('console', 'flushInterval', Number.parseInt(e.target.value))}
          />
          <p className="text-xs text-muted-foreground">
            How often to send console output batches
          </p>
        </div>
      </div>
    </div>
  )
}
