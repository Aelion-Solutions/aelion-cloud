'use client'

import Link from 'next/link'
import {
  supportsProxyMode,
  type Node,
  type SoftwareVersionOption,
} from '@aelion/shared'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Checkbox } from '@/components/ui/checkbox'
import { ResourceSlider, memoryPresets, playerPresets, formatMemory } from '@/components/ui/resource-slider'
import { ProxyRegistrationFields } from '@/components/proxy-registration-fields'
import type { EditableServer, EditServerFormData } from './edit-server-types'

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
  return (
    <div className="grid gap-3 py-3">
      <div className="grid gap-2">
        <Label htmlFor="name">Server Name</Label>
        <Input
          id="name"
          value={formData.name}
          onChange={(e) => setFormData({ ...formData, name: e.target.value })}
          required
        />
      </div>

      <div className="grid grid-cols-2 gap-4">
        <div className="grid gap-2">
          <Label>Software</Label>
          <div className="rounded-lg border bg-muted/40 px-3 py-2 text-sm text-muted-foreground">
            {software}
          </div>
        </div>

        <div className="grid gap-2">
          <Label htmlFor="node">Node</Label>
          <Select
            value={formData.nodeId || '__none__'}
            onValueChange={(value) => setFormData({ ...formData, nodeId: value === '__none__' ? '' : value })}
          >
            <SelectTrigger className="w-full">
              <SelectValue placeholder="Auto-select" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="__none__">Auto-select</SelectItem>
              {nodes?.map((node) => (
                <SelectItem key={node.id} value={node.id}>
                  {node.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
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
        <div className="rounded-lg border bg-muted/40 p-3 text-sm text-muted-foreground">
          This software cannot register under a Velocity/Bungee proxy.
        </div>
      )}

      {groupManaged && server.groupId && (
        <GroupMembershipInfo
          groupId={server.groupId}
          currentGroupName={currentGroupName}
        />
      )}

      <div className="space-y-3 rounded-lg border p-4">
        <h4 className="text-sm font-medium">Resource Allocation</h4>

        <ResourceSlider
          label="Memory"
          value={formData.memory}
          onChange={(value) => setFormData({ ...formData, memory: value })}
          min={512}
          max={Math.max(selectedNode?.availableMemory || 16384, formData.memory)}
          step={256}
          presets={memoryPresets}
          formatValue={formatMemory}
          unit="MB"
          description={
            selectedNode
              ? `Available on ${selectedNode.name}: ${formatMemory(selectedNode.availableMemory)}`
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
          presets={playerPresets}
          description="Maximum concurrent players"
        />
      </div>

      <div className="grid gap-2">
        <Label htmlFor="port">Port</Label>
        <Input
          id="port"
          type="number"
          min={1024}
          max={65535}
          value={formData.port}
          onChange={(e) => setFormData({ ...formData, port: Number.parseInt(e.target.value) || 0 })}
        />
        <p className="text-xs text-muted-foreground">
          Changing port requires a server restart. JVM args and lifecycle toggles live under the Advanced tab.
        </p>
      </div>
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
  return (
    <div className="grid gap-2">
      <Label htmlFor="version">Version</Label>
      {groupManaged ? (
        <div className="rounded-lg border bg-muted/40 px-3 py-2 text-sm text-muted-foreground">
          Current: {server?.version || 'unknown'}. Change version via group / template rollout.
        </div>
      ) : isCustom ? (
        <>
          <Input
            id="customJarUrl"
            value={formData.customJarUrl}
            onChange={(e) => setFormData({ ...formData, customJarUrl: e.target.value })}
            placeholder="https://example.com/server.jar"
          />
          <p className="text-xs text-muted-foreground">
            Replaces server.jar from this URL. The server is stopped automatically if running.
          </p>
        </>
      ) : (
        <>
          <Select
            value={formData.version || '__none__'}
            onValueChange={(value) => setFormData({ ...formData, version: value === '__none__' ? '' : value })}
            disabled={versionsLoading}
          >
            <SelectTrigger id="version" className="w-full">
              <SelectValue placeholder={versionsLoading ? 'Loading versions…' : 'Select version'} />
            </SelectTrigger>
            <SelectContent>
              {formData.version
                && !(availableVersions ?? []).some((v) => v.version === formData.version) && (
                <SelectItem value={formData.version}>
                  {formData.version} (current)
                </SelectItem>
              )}
              {(availableVersions ?? []).map((option) => (
                <SelectItem key={option.version} value={option.version}>
                  {option.label || option.version}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <p className="text-xs text-muted-foreground">
            Replaces the JAR only. Major Minecraft bumps may be incompatible with existing worlds.
            The server is stopped automatically if running.
          </p>
        </>
      )}
      {!groupManaged && versionChanged && (
        <div className="flex items-start gap-3 rounded-lg border p-3">
          <Checkbox
            id="startAfterVersionChange"
            checked={formData.startAfterVersionChange}
            onCheckedChange={(checked) =>
              setFormData({ ...formData, startAfterVersionChange: checked === true })
            }
          />
          <div className="space-y-1">
            <Label htmlFor="startAfterVersionChange" className="cursor-pointer">
              Start after version change
            </Label>
            <p className="text-xs text-muted-foreground">
              Launch the server once the new JAR is installed.
            </p>
          </div>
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
    <div className="grid gap-2">
      <Label>Game Server Group</Label>
      <div className="rounded-lg border bg-muted/40 p-3 text-sm text-muted-foreground">
        Ephemeral member of{' '}
        <Link href={`/servers?groupId=${groupId}`} className="font-medium text-foreground underline-offset-4 hover:underline">
          {currentGroupName || groupId}
        </Link>
        . Group membership is managed by the scaler.
      </div>
    </div>
  )
}
