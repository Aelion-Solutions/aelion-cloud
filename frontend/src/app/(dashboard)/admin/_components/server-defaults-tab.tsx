'use client'

import { useEffect, useMemo } from 'react'
import { HardDrive, RotateCcw, Server } from 'lucide-react'
import {
  DEFAULT_SOFTWARE_STARTING_RESOURCES,
  SERVER_SOFTWARE_OPTIONS,
  serverSoftwareFromJSON,
  serverSoftwareToJSON,
  type SoftwareStartingResources,
} from '@aelion/shared'
import { getServerSoftwareLabel } from '@/lib/runtime-options'
import { formatMemoryMiB } from '@/lib/format-memory'
import {
  ActionButton,
  Field,
  LedgerTable,
  SkeletonBlock,
  type LedgerColumn,
} from '@/ui'
import { useServerDefaultSettings } from './hooks'
import { BackendOfflineNotice } from './backend-offline-notice'
import { useSettingsContext } from './settings-context'
import { normalizeServerDefaultSettings } from './types'
import { AdminPanel, AdminPanelBody, AdminPanelHeader } from './admin-surface'

interface ServerDefaultsTabProps {
  enabled: boolean
}

interface SoftwareResourceRow {
  key: string
  label: string
  resources: SoftwareStartingResources
}

function ServerDefaultsTabSkeleton() {
  return (
    <div className="space-y-4">
      <AdminPanel>
        <AdminPanelHeader title={<SkeletonBlock className="h-4 w-36" />} />
        <AdminPanelBody className="space-y-3">
          <div className="grid gap-3 md:grid-cols-2">
            <SkeletonBlock className="h-14 w-full" />
            <SkeletonBlock className="h-14 w-full" />
            <SkeletonBlock className="h-14 w-full" />
            <SkeletonBlock className="h-14 w-full" />
          </div>
          <SkeletonBlock className="h-14 w-full" />
        </AdminPanelBody>
      </AdminPanel>
      <AdminPanel>
        <AdminPanelHeader
          title={<SkeletonBlock className="h-4 w-52" />}
          actions={<SkeletonBlock className="h-8 w-28" />}
        />
        <AdminPanelBody className="space-y-2">
          {Array.from({ length: 5 }).map((_, i) => (
            <SkeletonBlock key={i} className="h-9 w-full" />
          ))}
        </AdminPanelBody>
      </AdminPanel>
    </div>
  )
}

export function ServerDefaultsTab({ enabled }: ServerDefaultsTabProps) {
  const { data, isLoading, isError, refetch, isFetching } = useServerDefaultSettings(enabled)
  const { settings, updateSettings, setOriginalSettings } = useSettingsContext()
  const serverDefaults = settings.serverDefaults

  useEffect(() => {
    if (data) {
      setOriginalSettings('serverDefaults', normalizeServerDefaultSettings(data))
    }
  }, [data, setOriginalSettings])

  const handleChange = (field: string, value: string | number) => {
    updateSettings('serverDefaults', { [field]: value })
  }

  const handleStartingResourceChange = (
    softwareKey: string,
    field: keyof SoftwareStartingResources,
    value: number,
  ) => {
    const current =
      serverDefaults.softwareStartingResources[softwareKey] ??
      DEFAULT_SOFTWARE_STARTING_RESOURCES[softwareKey]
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

  const rows = useMemo<SoftwareResourceRow[]>(
    () =>
      SERVER_SOFTWARE_OPTIONS.map((software) => {
        const key = serverSoftwareToJSON(software)
        return {
          key,
          label: getServerSoftwareLabel(serverSoftwareFromJSON(key)),
          resources:
            serverDefaults.softwareStartingResources[key] ??
            DEFAULT_SOFTWARE_STARTING_RESOURCES[key],
        }
      }),
    [serverDefaults.softwareStartingResources],
  )

  const columns = useMemo<LedgerColumn<SoftwareResourceRow>[]>(
    () => [
      {
        id: 'software',
        header: 'Software',
        render: (row) => (
          <span className="font-medium text-[var(--ae-text-primary)]">{row.label}</span>
        ),
      },
      {
        id: 'memory',
        header: 'Memory (MiB)',
        render: (row) => (
          <div className="flex items-center gap-2">
            <Field
              type="number"
              min={512}
              aria-label={`${row.label} starting memory in MiB`}
              wrapperClassName="w-28"
              className="h-8 font-mono tabular-nums"
              value={row.resources.memory}
              onChange={(e) =>
                handleStartingResourceChange(
                  row.key,
                  'memory',
                  Number.parseInt(e.target.value, 10) || 512,
                )
              }
            />
            <span className="hidden font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)] sm:inline">
              {formatMemoryMiB(row.resources.memory)}
            </span>
          </div>
        ),
      },
      {
        id: 'disk',
        header: 'Disk (MiB)',
        render: (row) => (
          <div className="flex items-center gap-2">
            <Field
              type="number"
              min={256}
              aria-label={`${row.label} starting disk in MiB`}
              wrapperClassName="w-28"
              className="h-8 font-mono tabular-nums"
              value={row.resources.disk}
              onChange={(e) =>
                handleStartingResourceChange(
                  row.key,
                  'disk',
                  Number.parseInt(e.target.value, 10) || 256,
                )
              }
            />
            <span className="hidden font-mono text-[0.75rem] tabular-nums text-[var(--ae-text-muted)] sm:inline">
              {formatMemoryMiB(row.resources.disk)}
            </span>
          </div>
        ),
      },
      {
        id: 'cores',
        header: 'Cores',
        render: (row) => (
          <Field
            type="number"
            min={1}
            aria-label={`${row.label} starting CPU cores`}
            wrapperClassName="w-20"
            className="h-8 font-mono tabular-nums"
            value={row.resources.cores}
            onChange={(e) =>
              handleStartingResourceChange(
                row.key,
                'cores',
                Number.parseInt(e.target.value, 10) || 1,
              )
            }
          />
        ),
      },
    ],
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [serverDefaults.softwareStartingResources],
  )

  if (isLoading) {
    return <ServerDefaultsTabSkeleton />
  }

  return (
    <div className="space-y-4">
      <h2 className="sr-only">Server Defaults</h2>

      {isError ? (
        <BackendOfflineNotice onRetry={() => void refetch()} isRetrying={isFetching} />
      ) : null}

      <AdminPanel>
        <AdminPanelHeader icon={Server} title="Resource Defaults" />
        <AdminPanelBody className="space-y-4">
          <div className="grid gap-4 md:grid-cols-2">
            <Field
              id="defaultMemory"
              label="Default Memory (MiB)"
              type="number"
              value={serverDefaults.defaultMemory}
              onChange={(e) => handleChange('defaultMemory', Number.parseInt(e.target.value, 10) || 2048)}
              placeholder="2048"
              hint={`Allocated as ${formatMemoryMiB(serverDefaults.defaultMemory)}`}
            />
            <Field
              id="maxMemory"
              label="Max Memory (MiB)"
              type="number"
              value={serverDefaults.maxMemory}
              onChange={(e) => handleChange('maxMemory', Number.parseInt(e.target.value, 10) || 8192)}
              placeholder="8192"
              hint={`Upper limit ${formatMemoryMiB(serverDefaults.maxMemory)}`}
            />
          </div>

          <div className="grid gap-4 md:grid-cols-2">
            <Field
              id="defaultDisk"
              label="Default Disk Space (MiB)"
              type="number"
              value={serverDefaults.defaultDisk}
              onChange={(e) => handleChange('defaultDisk', Number.parseInt(e.target.value, 10) || 10240)}
              placeholder="10240"
              hint={`Allocated as ${formatMemoryMiB(serverDefaults.defaultDisk)}`}
            />
            <Field
              id="backupRetention"
              label="Backup Retention (days)"
              type="number"
              value={serverDefaults.backupRetention}
              onChange={(e) => handleChange('backupRetention', Number.parseInt(e.target.value, 10) || 7)}
              placeholder="7"
            />
          </div>

          <Field
            id="defaultJavaPath"
            label="Default Java Path"
            value={serverDefaults.defaultJavaPath}
            onChange={(e) => handleChange('defaultJavaPath', e.target.value)}
            placeholder="java"
            hint='Path to Java executable (use "java" for system default)'
          />

          <div className="grid gap-4 md:grid-cols-2">
            <Field
              id="defaultMinecraftVersion"
              label="Default Minecraft Version"
              value={serverDefaults.defaultMinecraftVersion}
              onChange={(e) => handleChange('defaultMinecraftVersion', e.target.value)}
              placeholder="1.21.1"
              hint="Used when template and group do not override"
            />
            <Field
              id="defaultServerSoftware"
              label="Default Server Software"
              value={serverDefaults.defaultServerSoftware}
              onChange={(e) => handleChange('defaultServerSoftware', e.target.value)}
              placeholder="paper"
            />
          </div>
        </AdminPanelBody>
      </AdminPanel>

      <AdminPanel>
        <AdminPanelHeader
          icon={HardDrive}
          title="Starting resources by software"
          actions={
            <ActionButton
              type="button"
              variant="outline"
              size="sm"
              leadingIcon={<RotateCcw size={14} strokeWidth={1.5} />}
              onClick={resetStartingResources}
            >
              Reset built-ins
            </ActionButton>
          }
        />
        <AdminPanelBody className="p-0">
          <LedgerTable
            rows={rows}
            columns={columns}
            getRowKey={(row) => row.key}
            caption="Starting resources by server software"
            className="rounded-none border-0"
          />
        </AdminPanelBody>
      </AdminPanel>
    </div>
  )
}
