'use client'

import { useEffect } from 'react'
import { PanelShell, PanelToolbar, PanelBody } from '@/components/shell'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { HardDrive, RotateCcw, Server } from 'lucide-react'
import {
  DEFAULT_SOFTWARE_STARTING_RESOURCES,
  SERVER_SOFTWARE_OPTIONS,
  serverSoftwareFromJSON,
  serverSoftwareToJSON,
  type SoftwareStartingResources,
} from '@aelion/shared'
import { getServerSoftwareLabel } from '@/lib/runtime-options'
import { useServerDefaultSettings } from './hooks'
import { BackendOfflineNotice } from './backend-offline-notice'
import { useSettingsContext } from './settings-context'
import { normalizeServerDefaultSettings } from './types'

interface ServerDefaultsTabProps {
  enabled: boolean
}

function ServerDefaultsTabSkeleton() {
  return (
    <div className="space-y-3">
      <PanelShell>
        <PanelToolbar>
          <Skeleton className="h-4 w-36" />
        </PanelToolbar>
        <PanelBody className="space-y-3">
          <div className="grid gap-3 md:grid-cols-2">
            <div className="space-y-2"><Skeleton className="h-3.5 w-32" /><Skeleton className="h-9 w-full" /></div>
            <div className="space-y-2"><Skeleton className="h-3.5 w-28" /><Skeleton className="h-9 w-full" /></div>
          </div>
          <div className="grid gap-3 md:grid-cols-2">
            <div className="space-y-2"><Skeleton className="h-3.5 w-36" /><Skeleton className="h-9 w-full" /></div>
            <div className="space-y-2"><Skeleton className="h-3.5 w-36" /><Skeleton className="h-9 w-full" /></div>
          </div>
          <Skeleton className="h-9 w-full" />
        </PanelBody>
      </PanelShell>
      <PanelShell>
        <PanelToolbar>
          <Skeleton className="h-4 w-52" />
          <Skeleton className="h-8 w-28" />
        </PanelToolbar>
        <PanelBody className="space-y-2">
          {Array.from({ length: 5 }).map((_, i) => (
            <Skeleton key={i} className="h-8 w-full" />
          ))}
        </PanelBody>
      </PanelShell>
    </div>
  )
}

export function ServerDefaultsTab({ enabled }: ServerDefaultsTabProps) {
  const { data, isLoading, isError, refetch, isFetching } = useServerDefaultSettings(enabled)
  const { settings, updateSettings, setOriginalSettings } = useSettingsContext()
  const serverDefaults = settings.serverDefaults
  
  // Sync loaded data to context
  useEffect(() => {
    if (data) {
      setOriginalSettings('serverDefaults', normalizeServerDefaultSettings(data))
    }
  }, [data, setOriginalSettings])
  
  if (isLoading) {
    return <ServerDefaultsTabSkeleton />
  }

  const handleChange = (field: string, value: string | number) => {
    updateSettings('serverDefaults', { [field]: value })
  }

  const handleStartingResourceChange = (
    softwareKey: string,
    field: keyof SoftwareStartingResources,
    value: number,
  ) => {
    const current = serverDefaults.softwareStartingResources[softwareKey]
      ?? DEFAULT_SOFTWARE_STARTING_RESOURCES[softwareKey]
    updateSettings('serverDefaults', {
      softwareStartingResources: {
        ...serverDefaults.softwareStartingResources,
        [softwareKey]: {
          ...current,
          [field]: value,
        },
      },
    })
  }

  const resetStartingResources = () => {
    updateSettings('serverDefaults', {
      softwareStartingResources: { ...DEFAULT_SOFTWARE_STARTING_RESOURCES },
    })
  }

  return (
    <div className="space-y-3">
      <h2 className="sr-only">Server Defaults</h2>
      
      {isError && (
        <BackendOfflineNotice onRetry={() => refetch()} isRetrying={isFetching} />
      )}
      
      <PanelShell>
        <PanelToolbar>
          <p className="flex items-center gap-2 text-sm font-medium">
            <Server className="h-4 w-4" />
            Resource Defaults
          </p>
        </PanelToolbar>
        <PanelBody className="space-y-3">
          <div className="grid gap-3 md:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="defaultMemory">Default Memory (MB)</Label>
              <Input
                id="defaultMemory"
                type="number"
                value={serverDefaults.defaultMemory}
                onChange={(e) => handleChange('defaultMemory', Number.parseInt(e.target.value) || 2048)}
                placeholder="2048"
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="maxMemory">Max Memory (MB)</Label>
              <Input
                id="maxMemory"
                type="number"
                value={serverDefaults.maxMemory}
                onChange={(e) => handleChange('maxMemory', Number.parseInt(e.target.value) || 8192)}
                placeholder="8192"
              />
            </div>
          </div>
          
          <div className="grid gap-3 md:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="defaultDisk">Default Disk Space (MB)</Label>
              <Input
                id="defaultDisk"
                type="number"
                value={serverDefaults.defaultDisk}
                onChange={(e) => handleChange('defaultDisk', Number.parseInt(e.target.value) || 10240)}
                placeholder="10240"
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="backupRetention">Backup Retention (days)</Label>
              <Input
                id="backupRetention"
                type="number"
                value={serverDefaults.backupRetention}
                onChange={(e) => handleChange('backupRetention', Number.parseInt(e.target.value) || 7)}
                placeholder="7"
              />
            </div>
          </div>
          
          <div className="space-y-2">
            <Label htmlFor="defaultJavaPath">Default Java Path</Label>
            <Input
              id="defaultJavaPath"
              value={serverDefaults.defaultJavaPath}
              onChange={(e) => handleChange('defaultJavaPath', e.target.value)}
              placeholder="java"
            />
            <p className="text-xs text-muted-foreground">Path to Java executable (use &quot;java&quot; for system default)</p>
          </div>

          <div className="grid gap-3 md:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="defaultMinecraftVersion">Default Minecraft Version</Label>
              <Input
                id="defaultMinecraftVersion"
                value={serverDefaults.defaultMinecraftVersion}
                onChange={(e) => handleChange('defaultMinecraftVersion', e.target.value)}
                placeholder="1.21.1"
              />
              <p className="text-xs text-muted-foreground">Used when template and group do not override</p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="defaultServerSoftware">Default Server Software</Label>
              <Input
                id="defaultServerSoftware"
                value={serverDefaults.defaultServerSoftware}
                onChange={(e) => handleChange('defaultServerSoftware', e.target.value)}
                placeholder="paper"
              />
            </div>
          </div>
        </PanelBody>
      </PanelShell>

      <PanelShell>
        <PanelToolbar>
          <p className="flex items-center gap-2 text-sm font-medium">
            <HardDrive className="h-4 w-4" />
            Starting Resources by Software
          </p>
          <Button type="button" variant="outline" size="sm" onClick={resetStartingResources}>
            <RotateCcw className="h-4 w-4 mr-2" />
            Reset built-ins
          </Button>
        </PanelToolbar>
        <PanelBody className="p-0">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Software</TableHead>
                <TableHead>Memory (MB)</TableHead>
                <TableHead>Disk (MB)</TableHead>
                <TableHead>Cores</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {SERVER_SOFTWARE_OPTIONS.map((software) => {
                const key = serverSoftwareToJSON(software)
                const resources = serverDefaults.softwareStartingResources[key]
                  ?? DEFAULT_SOFTWARE_STARTING_RESOURCES[key]
                return (
                  <TableRow key={key}>
                    <TableCell className="font-medium">
                      {getServerSoftwareLabel(serverSoftwareFromJSON(key))}
                    </TableCell>
                    <TableCell>
                      <Input
                        type="number"
                        min={512}
                        className="h-7 w-28"
                        value={resources.memory}
                        onChange={(e) =>
                          handleStartingResourceChange(
                            key,
                            'memory',
                            Number.parseInt(e.target.value, 10) || 512,
                          )
                        }
                      />
                    </TableCell>
                    <TableCell>
                      <Input
                        type="number"
                        min={256}
                        className="h-7 w-28"
                        value={resources.disk}
                        onChange={(e) =>
                          handleStartingResourceChange(
                            key,
                            'disk',
                            Number.parseInt(e.target.value, 10) || 256,
                          )
                        }
                      />
                    </TableCell>
                    <TableCell>
                      <Input
                        type="number"
                        min={1}
                        className="h-7 w-20"
                        value={resources.cores}
                        onChange={(e) =>
                          handleStartingResourceChange(
                            key,
                            'cores',
                            Number.parseInt(e.target.value, 10) || 1,
                          )
                        }
                      />
                    </TableCell>
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
        </PanelBody>
      </PanelShell>
    </div>
  )
}
