'use client'

import { useMemo, useState } from 'react'
import {
  isProxySoftware,
  serverSoftwareFromJSON,
  serverSoftwareToJSON,
  type ServerSoftware,
} from '@aelion/shared'
import { Sightline } from '@/ui'
import { cn } from '@/lib/utils'
import { PropertiesEditor } from './config/properties-editor'
import { PlayerListEditor } from './config/player-list-editor'
import { ProxyConfigEditor } from './config/proxy-config-editor'
import { TabBody, TabShell, TabToolbar } from './tab-shell'

interface ConfigTabProps {
  serverId: string
  software: ServerSoftware | string
  isRunning?: boolean
  behindProxy?: boolean
}

function softwareKey(software: ServerSoftware | string): string {
  if (typeof software === 'string') {
    try {
      return serverSoftwareToJSON(serverSoftwareFromJSON(software))
    } catch {
      return software.toLowerCase()
    }
  }
  return serverSoftwareToJSON(software)
}

function softwareIsProxy(software: ServerSoftware | string): boolean {
  try {
    if (typeof software === 'string') {
      return isProxySoftware(serverSoftwareFromJSON(software))
    }
    return isProxySoftware(software)
  } catch {
    const key = String(software).toLowerCase()
    return key === 'velocity' || key === 'bungeecord'
  }
}

export function ConfigTab({ serverId, software, isRunning, behindProxy = false }: ConfigTabProps) {
  const isProxy = softwareIsProxy(software)
  const soft = softwareKey(software)
  const defaultPanel = isProxy ? 'proxy' : 'properties'
  const [panel, setPanel] = useState(defaultPanel)
  const [editMode, setEditMode] = useState<'form' | 'raw'>('form')

  const panels = useMemo(() => {
    if (isProxy) {
      return [{ value: 'proxy', label: 'Proxy config' }] as const
    }
    return [
      { value: 'properties', label: 'Properties' },
      { value: 'ops', label: 'Ops' },
      { value: 'whitelist', label: 'Whitelist' },
      { value: 'bans', label: 'Bans' },
    ] as const
  }, [isProxy])

  const activePanel = panels.some((p) => p.value === panel) ? panel : defaultPanel

  return (
    <TabShell>
      <TabToolbar>
        <div role="tablist" aria-label="Configuration sections" className="flex items-center gap-4">
          {panels.map((p) => {
            const active = activePanel === p.value
            return (
              <button
                key={p.value}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => setPanel(p.value)}
                className={cn(
                  'ae-sightline-host relative py-1 text-[0.8125rem] font-medium',
                  active
                    ? 'text-[var(--ae-text-primary)]'
                    : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
                )}
              >
                {p.label}
                {active && (
                  <span className="pointer-events-none absolute inset-x-0 -bottom-2.5 flex justify-center">
                    <Sightline orientation="horizontal" tone="accent" />
                  </span>
                )}
              </button>
            )
          })}
        </div>

        <div
          role="tablist"
          aria-label="Editor mode"
          className="inline-flex items-center gap-0.5 rounded-[var(--ae-radius-seg)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-0.5"
        >
          {(
            [
              { value: 'form', label: 'Form' },
              { value: 'raw', label: 'Raw Editor' },
            ] as const
          ).map((mode) => {
            const active = editMode === mode.value
            return (
              <button
                key={mode.value}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => setEditMode(mode.value)}
                className={cn(
                  'h-6 rounded-[var(--ae-radius-sm)] px-2.5 text-[0.75rem] font-medium',
                  'transition-[background-color,color] duration-[var(--ae-duration-fast)] ease-[var(--ae-ease)]',
                  active
                    ? 'bg-[var(--ae-bg-elevated)] text-[var(--ae-text-primary)] shadow-xs'
                    : 'text-[var(--ae-text-secondary)] hover:text-[var(--ae-text-primary)]',
                )}
              >
                {mode.label}
              </button>
            )
          })}
        </div>
      </TabToolbar>

      <TabBody>
        {isProxy ? (
          <ProxyConfigEditor
            serverId={serverId}
            software={soft}
            isRunning={isRunning}
            editMode={editMode}
          />
        ) : activePanel === 'properties' ? (
          <PropertiesEditor
            serverId={serverId}
            isRunning={isRunning}
            behindProxy={behindProxy}
            editMode={editMode}
          />
        ) : activePanel === 'ops' ? (
          <PlayerListEditor
            serverId={serverId}
            kind="ops"
            isRunning={isRunning}
            editMode={editMode}
          />
        ) : activePanel === 'whitelist' ? (
          <PlayerListEditor
            serverId={serverId}
            kind="whitelist"
            isRunning={isRunning}
            editMode={editMode}
          />
        ) : (
          <PlayerListEditor
            serverId={serverId}
            kind="banned-players"
            isRunning={isRunning}
            editMode={editMode}
          />
        )}
      </TabBody>
    </TabShell>
  )
}
