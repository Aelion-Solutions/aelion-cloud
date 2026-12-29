import type { ApiResponse } from '@aelion/shared'
import type { TagTone } from '@/ui'
import type { MessageKey } from '@/lib/i18n'
import { api } from '@/lib/api'

export interface ModuleEntry {
  id: string
  required: boolean
  version?: string
}

export interface ModuleOverrides {
  add: ModuleEntry[]
  remove: string[]
}

export interface ModuleOption {
  id: string
  name: string
  description: string
  custom: boolean
  softwares: string[]
  approvedVersion: string
  latestVersion: string
  updateAvailable: boolean
}

export interface ServerModule {
  id: string
  name: string
  required: boolean
  version: string
  runningVersion: string
  origin: string
  status: string
  reason: string
}

export interface ModuleReport {
  aeroVersion: string
  moduleApi: number
  error?: string
  reportedAt: string
}

export interface ServerModules {
  managed: boolean
  groupId: string | null
  templateId: string | null
  templateName: string | null
  list: ModuleEntry[] | null
  modules: ServerModule[]
  pending: boolean
  syncedAt: string
  error: string
  report: ModuleReport | null
}

export interface GroupModuleServer {
  id: string
  name: string
  pending: boolean
  error: string
  problems: string[]
}

export interface GroupModules {
  managed: boolean
  templateId: string | null
  templateName: string | null
  templateModules: ModuleEntry[] | null
  overrides: ModuleOverrides | null
  base: ModuleEntry[] | null
  servers: GroupModuleServer[]
}

export interface TemplateModules {
  modules: ModuleEntry[] | null
}

export const moduleQueryKeys = {
  options: ['module-options'] as const,
  server: (id: string) => ['server-modules', id] as const,
  group: (id: string) => ['group-modules', id] as const,
  template: (id: string) => ['template-modules', id] as const,
}

export async function fetchModuleOptions(): Promise<ModuleOption[]> {
  const response = await api.get<ApiResponse<{ modules: ModuleOption[] }>>('/api/plugins/modules')
  return response.data.data?.modules ?? []
}

export async function fetchModules<T>(resource: string, id: string): Promise<T> {
  const response = await api.get<ApiResponse<T>>(`/api/${resource}/${id}/modules`)
  if (!response.data.data) throw new Error('Empty module response')
  return response.data.data
}

/** What a group ends up with: the template's list without the removed and with the added ones. */
export function applyModuleOverrides(
  base: ModuleEntry[],
  overrides: ModuleOverrides | null,
): ModuleEntry[] {
  if (!overrides) return base
  const changed = new Set([...overrides.remove, ...overrides.add.map((entry) => entry.id)])
  return [...base.filter((entry) => !changed.has(entry.id)), ...overrides.add]
}

export function sameModuleEntry(a: ModuleEntry, b: ModuleEntry): boolean {
  return a.id === b.id && a.required === b.required && (a.version ?? '') === (b.version ?? '')
}

/** The differences between the template's list and the selection, or null if there are none. */
export function diffModuleOverrides(
  base: ModuleEntry[],
  selection: ModuleEntry[],
): ModuleOverrides | null {
  const add = selection.filter((entry) => !base.some((item) => sameModuleEntry(item, entry)))
  const remove = base
    .filter((entry) => !selection.some((item) => item.id === entry.id))
    .map((entry) => entry.id)
  return add.length === 0 && remove.length === 0 ? null : { add, remove }
}

export function sameModuleList(a: ModuleEntry[] | null, b: ModuleEntry[] | null): boolean {
  if (a === null || b === null) return a === b
  return a.length === b.length && a.every((entry) => b.some((item) => sameModuleEntry(entry, item)))
}

export function sameModuleOverrides(a: ModuleOverrides | null, b: ModuleOverrides | null): boolean {
  if (a === null || b === null) return a === b
  return sameModuleList(a.add, b.add) && [...a.remove].sort().join() === [...b.remove].sort().join()
}

const STATUS_DISPLAY: Record<string, { label: MessageKey; tone: TagTone }> = {
  loaded: { label: 'modules.status.loaded', tone: 'live' },
  installed: { label: 'modules.status.installed', tone: 'live' },
  delivered: { label: 'modules.status.delivered', tone: 'neutral' },
  pending: { label: 'modules.status.pending', tone: 'active' },
  removing: { label: 'modules.status.removing', tone: 'active' },
  kept: { label: 'modules.status.kept', tone: 'warn' },
  unavailable: { label: 'modules.status.unavailable', tone: 'fault' },
  missing: { label: 'modules.status.missing', tone: 'fault' },
  hash_mismatch: { label: 'modules.status.hashMismatch', tone: 'fault' },
  failed: { label: 'modules.status.failed', tone: 'fault' },
  skipped: { label: 'modules.status.skipped', tone: 'warn' },
}

/** Label and colour of a status. A newer Aero may report one that is unknown here. */
export function moduleStatusDisplay(status: string): { label: MessageKey; tone: TagTone } {
  return STATUS_DISPLAY[status] ?? { label: 'modules.status.unknown', tone: 'warn' }
}
