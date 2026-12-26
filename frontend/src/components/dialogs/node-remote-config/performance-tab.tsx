'use client'

import { Divider, Field } from '@/ui'
import { Clock, Terminal } from 'lucide-react'
import type { RemoteConfigTabProps } from './types'

export function PerformanceTab({ config, onUpdate }: RemoteConfigTabProps) {
  return (
    <div className="space-y-4">
      <section className="space-y-3">
        <h4 className="flex items-center gap-2 text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
          <Clock size={16} strokeWidth={1.5} className="text-[var(--ae-text-secondary)]" aria-hidden="true" />
          Heartbeat Settings
        </h4>

        <Field
          id="heartbeatInterval"
          label="Heartbeat Interval (seconds)"
          hint="How often the daemon reports status"
          type="number"
          min={5}
          max={120}
          value={Math.round((config.heartbeat?.interval ?? 30000) / 1000)}
          onChange={(e) => onUpdate('heartbeat', 'interval', Number.parseInt(e.target.value, 10) * 1000)}
        />

        <Field
          id="heartbeatTimeout"
          label="Heartbeat Timeout (seconds)"
          hint="Node marked offline after this many seconds without heartbeat"
          type="number"
          min={30}
          max={300}
          value={Math.round((config.heartbeat?.timeout ?? 90000) / 1000)}
          onChange={(e) => onUpdate('heartbeat', 'timeout', Number.parseInt(e.target.value, 10) * 1000)}
        />
      </section>

      <Divider />

      <section className="space-y-3">
        <h4 className="flex items-center gap-2 text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
          <Terminal size={16} strokeWidth={1.5} className="text-[var(--ae-text-secondary)]" aria-hidden="true" />
          Console Settings
        </h4>

        <Field
          id="bufferSize"
          label="Console Buffer Size"
          hint="Number of console lines to keep in memory"
          type="number"
          min={100}
          max={10000}
          value={config.console?.bufferSize ?? 1000}
          onChange={(e) => onUpdate('console', 'bufferSize', Number.parseInt(e.target.value, 10))}
        />

        <Field
          id="flushInterval"
          label="Flush Interval (ms)"
          hint="How often to send console output batches"
          type="number"
          min={50}
          max={1000}
          value={config.console?.flushInterval ?? 100}
          onChange={(e) => onUpdate('console', 'flushInterval', Number.parseInt(e.target.value, 10))}
        />
      </section>
    </div>
  )
}
