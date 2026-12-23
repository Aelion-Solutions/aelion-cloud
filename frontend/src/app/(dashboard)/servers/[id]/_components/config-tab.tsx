'use client'

import { useMemo, useState } from 'react'
import {
  isProxySoftware,
  serverSoftwareFromJSON,
  serverSoftwareToJSON,
  type ServerSoftware,
} from '@aelion/shared'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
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
      <Tabs value={activePanel} onValueChange={setPanel} className="gap-0">
        <TabToolbar>
          <TabsList className="h-8">
            {panels.map((p) => (
              <TabsTrigger key={p.value} value={p.value} className="h-7 px-2.5 text-xs">
                {p.label}
              </TabsTrigger>
            ))}
          </TabsList>

          <Tabs value={editMode} onValueChange={(value) => setEditMode(value as 'form' | 'raw')}>
            <TabsList className="h-8">
              <TabsTrigger value="form" className="h-7 px-2.5 text-xs">
                Form
              </TabsTrigger>
              <TabsTrigger value="raw" className="h-7 px-2.5 text-xs">
                Raw Editor
              </TabsTrigger>
            </TabsList>
          </Tabs>
        </TabToolbar>

        <TabBody>
          {isProxy ? (
            <TabsContent value="proxy" className="mt-0">
              <ProxyConfigEditor
                serverId={serverId}
                software={soft}
                isRunning={isRunning}
                editMode={editMode}
              />
            </TabsContent>
          ) : (
            <>
              <TabsContent value="properties" className="mt-0">
                <PropertiesEditor
                  serverId={serverId}
                  isRunning={isRunning}
                  behindProxy={behindProxy}
                  editMode={editMode}
                />
              </TabsContent>
              <TabsContent value="ops" className="mt-0">
                <PlayerListEditor
                  serverId={serverId}
                  kind="ops"
                  isRunning={isRunning}
                  editMode={editMode}
                />
              </TabsContent>
              <TabsContent value="whitelist" className="mt-0">
                <PlayerListEditor
                  serverId={serverId}
                  kind="whitelist"
                  isRunning={isRunning}
                  editMode={editMode}
                />
              </TabsContent>
              <TabsContent value="bans" className="mt-0">
                <PlayerListEditor
                  serverId={serverId}
                  kind="banned-players"
                  isRunning={isRunning}
                  editMode={editMode}
                />
              </TabsContent>
            </>
          )}
        </TabBody>
      </Tabs>
    </TabShell>
  )
}
