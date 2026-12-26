import {
  SERVER_SOFTWARE_OPTIONS,
  SERVER_TYPE_OPTIONS,
  TEMPLATE_CATEGORY_OPTIONS,
  supportsRemoteVersionLookup,
  ServerSoftware,
  ServerType,
  TemplateCategory,
  templateCategoryFromJSON,
} from '@aelion/shared'

export {
  SERVER_SOFTWARE_OPTIONS,
  SERVER_TYPE_OPTIONS,
  TEMPLATE_CATEGORY_OPTIONS,
  supportsRemoteVersionLookup,
}

const SERVER_SOFTWARE_LABELS: Partial<Record<ServerSoftware, string>> = {
  [ServerSoftware.PAPER]: 'Paper',
  [ServerSoftware.VELOCITY]: 'Velocity (Proxy)',
  [ServerSoftware.BUNGEECORD]: 'BungeeCord (Proxy)',
  [ServerSoftware.FORGE]: 'Forge',
  [ServerSoftware.FABRIC]: 'Fabric',
  [ServerSoftware.VANILLA]: 'Vanilla',
  [ServerSoftware.CUSTOM]: 'Custom',
}

const SERVER_TYPE_LABELS: Partial<Record<ServerType, string>> = {
  [ServerType.JAVA]: 'Java',
  [ServerType.PROXY]: 'Proxy',
  [ServerType.LOBBY]: 'Lobby',
  [ServerType.GAME]: 'Game',
  [ServerType.CUSTOM]: 'Custom',
}

const TEMPLATE_CATEGORY_LABELS: Partial<Record<TemplateCategory, string>> = {
  [TemplateCategory.LOBBY]: 'Lobby',
  [TemplateCategory.GAME]: 'Game',
  [TemplateCategory.SURVIVAL]: 'Survival',
  [TemplateCategory.CREATIVE]: 'Creative',
  [TemplateCategory.PROXY]: 'Proxy',
  [TemplateCategory.CUSTOM]: 'Custom',
}

export function getServerSoftwareLabel(software: ServerSoftware): string {
  return SERVER_SOFTWARE_LABELS[software] ?? 'Unknown'
}

export function getServerTypeLabel(type: ServerType): string {
  return SERVER_TYPE_LABELS[type] ?? 'Unknown'
}

export function getTemplateCategoryLabel(
  category: TemplateCategory | string | null | undefined,
): string {
  if (typeof category === 'number') {
    return TEMPLATE_CATEGORY_LABELS[category] ?? 'Unknown'
  }
  if (typeof category === 'string') {
    const trimmed = category.trim()
    if (!trimmed) return 'Unknown'
    const normalized = templateCategoryFromJSON(trimmed)
    const mapped = TEMPLATE_CATEGORY_LABELS[normalized]
    if (mapped) return mapped
    return `${trimmed.charAt(0).toUpperCase()}${trimmed.slice(1).toLowerCase()}`
  }
  return 'Unknown'
}

