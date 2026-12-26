'use client'

import Link from 'next/link'
import {
  supportsProxyMode,
  type Node,
  type SoftwareVersionOption,
} from '@aelion/shared'
import {
  CheckboxControl,
  Field,
  ResourceSlider,
  SelectField,
  type ResourceSliderPreset,
  type SelectOption,
} from '@/ui'
import { formatMemoryMiB } from '@/lib/format-memory'
import { ProxyRegistrationFields } from '@/components/proxy-registration-fields'
import type { EditableServer, EditServerFormData } from './edit-server-types'

const MEMORY_PRESETS: readonly ResourceSliderPreset[] = [
  { label: '512 MiB', value: 512 },
  { label: '1 GiB', value: 1024 },
  { label: '2 GiB', value: 2048 },
  { label: '4 GiB', value: 4096 },
  { label: '8 GiB', value: 8192 },
  { label: '16 GiB', value: 16384 },
]

const PLAYER_PRESETS: readonly ResourceSliderPreset[] = [
  { label: '10', value: 10 },
  { label: '20', value: 20 },
  { label: '50', value: 50 },
  { label: '100', value: 100 },
  { label: '200', value: 200 },
]

interface EditServerFormFieldsProps {
  server: EditableServer
  formData: EditServerFormData
  setFormData: React.Dispatch<React.SetStateAction<EditServerFormData>>
  software: string
  groupManaged: boolean
  isCustom: boolean
  nodes?: Node[]
  availableVersions?: SoftwareVersionOption[]
  versionsLoading: boolean
  selectedNode: {
    name: string
    totalMemory: number
    allocatedMemory: number
    availableMemory: number
  } | null
  currentGroupName?: string
  versionChanged: boolean
}

export function EditServerFormFields({
  server,
  formData,
  setFormData,
  software,
  groupManaged,
  isCustom,
  nodes,
  availableVersions,
  versionsLoading,
  selectedNode,
  currentGroupName,
  versionChanged,
}: EditServerFormFieldsProps) {
  const nodeOptions: SelectOption[] = [
    { value: '__none__', label: 'Auto-select' },
    ...(nodes ?? []).map((node) => ({ value: node.id, label: node.name })),
  ]

  return (
    <div className="space-y-4">
      <Field
        id="name"
        label="Server Name"
        value={formData.name}
        onChange={(e) => setFormData({ ...formData, name: e.target.value })}
        required
      />

      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div className="flex flex-col gap-1.5">
          <span className="text-[0.8125rem] font-medium leading-5 text-[var(--ae-text-primary)]">
            Software
          </span>
          <div className="flex h-9 items-center rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3 text-[0.875rem] text-[var(--ae-text-secondary)]">
            {software}
          </div>
        </div>

        <SelectField
          id="node"
          label="Node"
          value={formData.nodeId || '__none__'}
          onValueChange={(value) =>
            setFormData({ ...formData, nodeId: value === '__none__' ? '' : value })
          }
          placeholder="Auto-select"
          options={nodeOptions}
        />
      </div>

      <VersionField
        server={server}
        formData={formData}
        setFormData={setFormData}
        groupManaged={groupManaged}
        isCustom={isCustom}
        availableVersions={availableVersions}
        versionsLoading={versionsLoading}
        versionChanged={versionChanged}
      />

      {supportsProxyMode(server.software) ? (
        <ProxyRegistrationFields
          value={{
            proxyServerId: formData.proxyServerId,
            proxyRole: formData.proxyRole,
          }}
          onChange={(next) => setFormData({ ...formData, ...next })}
          excludeServerId={server.id}
          disabled={groupManaged}
          description={
            groupManaged
              ? 'Proxy registration for group members is managed by the group settings.'
              : undefined
          }
        />
      ) : (
        <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-3 text-[0.8125rem] text-[var(--ae-text-secondary)]">
          This software cannot register under a Velocity/Bungee proxy.
        </div>
      )}

      {groupManaged && server.groupId && (
        <GroupMembershipInfo
          groupId={server.groupId}
          currentGroupName={currentGroupName}
        />
      )}

      <div className="space-y-4 rounded-[var(--ae-radius-md)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-surface)] p-4">
        <h4 className="text-[0.875rem] font-medium text-[var(--ae-text-primary)]">
          Resource Allocation
        </h4>

        <ResourceSlider
          label="Memory"
          value={formData.memory}
          onChange={(value) => setFormData({ ...formData, memory: value })}
          min={512}
          max={Math.max(selectedNode?.availableMemory || 16384, formData.memory)}
          step={256}
          presets={MEMORY_PRESETS}
          formatValue={(value) => formatMemoryMiB(value)}
          unit="MB"
          description={
            selectedNode
              ? `Available on ${selectedNode.name}: ${formatMemoryMiB(selectedNode.availableMemory)}`
              : undefined
          }
        />

        <ResourceSlider
          label="Max Players"
          value={formData.maxPlayers}
          onChange={(value) => setFormData({ ...formData, maxPlayers: value })}
          min={1}
          max={200}
          step={1}
          presets={PLAYER_PRESETS}
          description="Maximum concurrent players"
        />
      </div>

      <Field
        id="port"
        label="Port"
        type="number"
        min={1024}
        max={65535}
        value={formData.port}
        onChange={(e) => setFormData({ ...formData, port: Number.parseInt(e.target.value, 10) || 0 })}
        hint="Changing port requires a server restart. JVM args and lifecycle toggles live under the Advanced tab."
      />
    </div>
  )
}

function VersionField({
  server,
  formData,
  setFormData,
  groupManaged,
  isCustom,
  availableVersions,
  versionsLoading,
  versionChanged,
}: Pick<
  EditServerFormFieldsProps,
  'server' | 'formData' | 'setFormData' | 'groupManaged' | 'isCustom' | 'availableVersions' | 'versionsLoading' | 'versionChanged'
>) {
  const versionOptions: SelectOption[] = []
  if (
    formData.version &&
    !(availableVersions ?? []).some((v) => v.version === formData.version)
  ) {
    versionOptions.push({
      value: formData.version,
      label: `${formData.version} (current)`,
    })
  }
  for (const option of availableVersions ?? []) {
    versionOptions.push({
      value: option.version,
      label: option.label || option.version,
    })
  }

  return (
    <div className="space-y-3">
      {groupManaged ? (
        <div className="flex flex-col gap-1.5">
          <span className="text-[0.8125rem] font-medium leading-5 text-[var(--ae-text-primary)]">
            Version
          </span>
          <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] px-3 py-2 text-[0.8125rem] text-[var(--ae-text-secondary)]">
            Current: {server?.version || 'unknown'}. Change version via group / template rollout.
          </div>
        </div>
      ) : isCustom ? (
        <Field
          id="customJarUrl"
          label="Version"
          value={formData.customJarUrl}
          onChange={(e) => setFormData({ ...formData, customJarUrl: e.target.value })}
          placeholder="https://example.com/server.jar"
          hint="Replaces server.jar from this URL. The server is stopped automatically if running."
        />
      ) : (
        <SelectField
          id="version"
          label="Version"
          value={formData.version || '__none__'}
          onValueChange={(value) =>
            setFormData({ ...formData, version: value === '__none__' ? '' : value })
          }
          disabled={versionsLoading}
          placeholder={versionsLoading ? 'Loading versions' : 'Select version'}
          options={versionOptions}
          hint="Replaces the JAR only. Major Minecraft bumps may be incompatible with existing worlds. The server is stopped automatically if running."
        />
      )}

      {!groupManaged && versionChanged && (
        <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-3">
          <CheckboxControl
            id="startAfterVersionChange"
            label="Start after version change"
            description="Launch the server once the new JAR is installed."
            checked={formData.startAfterVersionChange}
            onCheckedChange={(checked) =>
              setFormData({ ...formData, startAfterVersionChange: checked === true })
            }
          />
        </div>
      )}
    </div>
  )
}

function GroupMembershipInfo({
  groupId,
  currentGroupName,
}: {
  groupId: string
  currentGroupName?: string
}) {
  return (
    <div className="flex flex-col gap-1.5">
      <span className="text-[0.8125rem] font-medium leading-5 text-[var(--ae-text-primary)]">
        Game Server Group
      </span>
      <div className="rounded-[var(--ae-radius-sm)] border border-[var(--ae-border-subtle)] bg-[var(--ae-bg-recessed)] p-3 text-[0.8125rem] text-[var(--ae-text-secondary)]">
        Ephemeral member of{' '}
        <Link
          href={`/servers?groupId=${groupId}`}
          className="font-medium text-[var(--ae-text-primary)] underline-offset-4 hover:underline"
        >
          {currentGroupName || groupId}
        </Link>
        . Group membership is managed by the scaler.
      </div>
    </div>
  )
}
