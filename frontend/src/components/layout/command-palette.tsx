'use client'

import { Fragment, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import { useRouter } from 'next/navigation'
import { QueryClientContext } from '@tanstack/react-query'
import { useTheme } from 'next-themes'
import {
  BookOpen,
  FileCode,
  Globe,
  Layers,
  Moon,
  Network,
  Server,
  Sun,
  User,
  Wrench,
  type LucideIcon,
} from 'lucide-react'
import {
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandPlayerItem,
  CommandSeparator,
  CommandShortcut,
} from '@/ui'
import {
  canAccessNavItem,
  getAccessibleAdminTabs,
  hasPermission,
  navigationSections,
} from '@/components/layout/navigation-config'
import { api } from '@/lib/api'
import { SUPPORTED_LOCALES, useI18n, type MessageKey } from '@/lib/i18n'
import { createSearchIndex, type SearchDocument } from '@/lib/search-index'
import { useAuthStore } from '@/stores/auth'
import { useUnsavedChangesStore } from '@/stores/unsaved-changes'
import type { LivePlayer, LivePlayersResponse } from '@/types/api-responses'

export const OPEN_COMMAND_PALETTE_EVENT = 'aelion:open-command-palette'

export function openCommandPalette(): void {
  if (typeof window === 'undefined') return
  window.dispatchEvent(new CustomEvent(OPEN_COMMAND_PALETTE_EVENT))
}

const INDEXED_PALETTE_QUERY_KEYS = new Set(['servers', 'nodes', 'groups', 'templates', 'players'])
const MAX_PALETTE_PLAYERS = 25

interface IndexedEntity {
  id: string
  name: string
  subtitle?: string
}

interface IndexedPlayer {
  uuid: string
  username: string
  serverId: string
  serverName: string
  subtitle?: string
}

type PaletteSectionId =
  | 'navigation'
  | 'players'
  | 'servers'
  | 'nodes'
  | 'groups'
  | 'templates'
  | 'admin'
  | 'actions'

const SECTION_HEADING_KEYS: Record<PaletteSectionId, MessageKey> = {
  navigation: 'command.section.navigation',
  players: 'command.section.players',
  servers: 'command.section.servers',
  nodes: 'command.section.nodes',
  groups: 'command.section.groups',
  templates: 'command.section.templates',
  admin: 'command.section.admin',
  actions: 'command.section.actions',
}

const NAV_HREF_LABEL_KEYS: Record<string, MessageKey> = {
  '/dashboard': 'nav.dashboard',
  '/servers': 'nav.servers',
  '/players': 'nav.players',
  '/nodes': 'nav.nodes',
  '/groups': 'nav.gameServerGroups',
  '/templates': 'nav.templates',
  '/users': 'nav.users',
  '/admin': 'nav.administration',
}

const ADMIN_TAB_LABEL_KEYS: Record<string, MessageKey> = {
  overview: 'admin.tab.overview',
  branding: 'admin.tab.branding',
  mail: 'admin.tab.mail',
  notifications: 'admin.tab.notifications',
  schedules: 'admin.tab.schedules',
  security: 'admin.tab.security',
  roles: 'admin.tab.roles',
  servers: 'admin.tab.servers',
  plugins: 'admin.tab.plugins',
  nodes: 'admin.tab.nodes',
  updates: 'admin.tab.updates',
  'api-keys': 'admin.tab.api-keys',
  jobs: 'admin.tab.jobs',
  logs: 'admin.tab.logs',
  health: 'admin.tab.health',
  backup: 'admin.tab.backup',
}

const DEFAULT_SECTION_ORDER: readonly PaletteSectionId[] = [
  'navigation',
  'players',
  'servers',
  'nodes',
  'groups',
  'templates',
  'admin',
  'actions',
]

type PaletteItemEntry =
  | {
      kind: 'standard'
      id: string
      section: PaletteSectionId
      value: string
      label: string
      subtitle?: string
      subtitleMono?: boolean
      shortcut?: string
      icon: LucideIcon
      onSelect: () => void
    }
  | {
      kind: 'player'
      id: string
      section: 'players'
      value: string
      uuid: string
      username: string
      subtitle?: string
      onSelect: () => void
    }

function extractPlayerList(raw: unknown): IndexedPlayer[] {
  let list: unknown[] = []
  if (Array.isArray(raw)) {
    list = raw
  } else if (raw && typeof raw === 'object' && Array.isArray((raw as LivePlayersResponse).players)) {
    list = (raw as LivePlayersResponse).players
  }

  const result: IndexedPlayer[] = []
  for (const item of list) {
    if (result.length >= MAX_PALETTE_PLAYERS) break
    if (!item || typeof item !== 'object') continue
    const record = item as Partial<LivePlayer>
    const uuid = typeof record.uuid === 'string' ? record.uuid : ''
    const username = typeof record.username === 'string' ? record.username : ''
    if (!uuid || !username) continue
    const serverId = typeof record.serverId === 'string' ? record.serverId : ''
    const serverName = typeof record.serverName === 'string' ? record.serverName : ''
    const subtitleParts: string[] = []
    if (serverName) subtitleParts.push(serverName)
    if (typeof record.groupName === 'string' && record.groupName) {
      subtitleParts.push(record.groupName)
    }
    if (typeof record.pingMs === 'number' && record.pingMs >= 0) {
      subtitleParts.push(`${record.pingMs}ms`)
    }
    result.push({
      uuid,
      username,
      serverId,
      serverName,
      subtitle: subtitleParts.length > 0 ? subtitleParts.join(' · ') : undefined,
    })
  }
  return result
}

function extractEntityList(raw: unknown): IndexedEntity[] {
  if (!Array.isArray(raw)) return []
  const result: IndexedEntity[] = []
  for (const item of raw) {
    if (!item || typeof item !== 'object') continue
    const record = item as Record<string, unknown>
    const id = typeof record.id === 'string' ? record.id : ''
    const name = typeof record.name === 'string' ? record.name : ''
    if (!id || !name) continue
    const subtitleParts: string[] = []
    if (typeof record.hostname === 'string' && record.hostname) {
      subtitleParts.push(record.hostname)
    }
    if (typeof record.software === 'string' && record.software) {
      subtitleParts.push(record.software)
    }
    if (typeof record.statusRaw === 'string' && record.statusRaw) {
      subtitleParts.push(record.statusRaw)
    } else if (typeof record.liveStatus === 'string' && record.liveStatus) {
      subtitleParts.push(record.liveStatus)
    } else if (typeof record.type === 'string' && record.type) {
      subtitleParts.push(record.type)
    }
    result.push({
      id,
      name,
      subtitle: subtitleParts.length > 0 ? subtitleParts.join(' · ') : undefined,
    })
  }
  return result
}

export function CommandPalette() {
  const router = useRouter()
  const queryClient = useContext(QueryClientContext)
  const { resolvedTheme, setTheme } = useTheme()
  const { locale, setLocale, t } = useI18n()
  const user = useAuthStore((state) => state.user)
  const tryNavigate = useUnsavedChangesStore((state) => state.tryNavigate)
  const [open, setOpen] = useState(false)
  const [search, setSearch] = useState('')
  const [cacheVersion, setCacheVersion] = useState(0)

  const handleOpenChange = useCallback((nextOpen: boolean) => {
    setOpen(nextOpen)
    if (!nextOpen) {
      setSearch('')
    }
  }, [])

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault()
        setOpen((prev) => {
          const next = !prev
          if (!next) setSearch('')
          return next
        })
      }
    }

    const handleOpenEvent = () => {
      setOpen(true)
    }

    document.addEventListener('keydown', handleKeyDown)
    window.addEventListener(OPEN_COMMAND_PALETTE_EVENT, handleOpenEvent)
    return () => {
      document.removeEventListener('keydown', handleKeyDown)
      window.removeEventListener(OPEN_COMMAND_PALETTE_EVENT, handleOpenEvent)
    }
  }, [])

  useEffect(() => {
    if (!open || !queryClient) return
    return queryClient.getQueryCache().subscribe((event) => {
      if (event.type !== 'updated' && event.type !== 'removed') return
      const key = event.query.queryKey
      if (
        key.length === 1 &&
        typeof key[0] === 'string' &&
        INDEXED_PALETTE_QUERY_KEYS.has(key[0])
      ) {
        setCacheVersion((prev) => prev + 1)
      }
    })
  }, [open, queryClient])

  const navigate = useCallback(
    (href: string) => {
      setOpen(false)
      setSearch('')
      if (!tryNavigate(href)) {
        return
      }
      router.push(href)
    },
    [router, tryNavigate],
  )

  const navItems = useMemo(
    () =>
      navigationSections
        .flatMap((section) => section.items)
        .filter((item) => !item.disabled && canAccessNavItem(user, item)),
    [user],
  )

  const adminTabs = useMemo(() => getAccessibleAdminTabs(user), [user])

  const canReadServers = hasPermission(user, 'servers.read')
  const canReadNodes = hasPermission(user, 'nodes.read')
  const canReadGroups = hasPermission(user, 'server_groups.read')
  const canReadTemplates = hasPermission(user, 'templates.read')

  useEffect(() => {
    if (!open || !queryClient || !canReadServers) return
    const existing = queryClient.getQueryState(['players'])
    const isFresh =
      existing?.data !== undefined && Date.now() - (existing.dataUpdatedAt ?? 0) < 10_000
    if (isFresh || existing?.fetchStatus === 'fetching') return

    void queryClient
      .fetchQuery<LivePlayersResponse>({
        queryKey: ['players'],
        staleTime: 10_000,
        retry: false,
        queryFn: async () => {
          try {
            const response = await api.get<{ data?: LivePlayersResponse }>('/api/players')
            const data = response?.data?.data
            if (data && Array.isArray(data.players)) {
              return data
            }
            return { total: 0, players: [] }
          } catch {
            return { total: 0, players: [] }
          }
        },
      })
      .catch(() => {
        // Palette player lookup is best-effort
      })
  }, [open, queryClient, canReadServers])

  const cachedEntities = useMemo(() => {
    if (!open || !queryClient) {
      return { servers: [], nodes: [], groups: [], templates: [], players: [] }
    }
    return {
      servers: canReadServers ? extractEntityList(queryClient.getQueryData(['servers'])) : [],
      nodes: canReadNodes ? extractEntityList(queryClient.getQueryData(['nodes'])) : [],
      groups: canReadGroups ? extractEntityList(queryClient.getQueryData(['groups'])) : [],
      templates: canReadTemplates ? extractEntityList(queryClient.getQueryData(['templates'])) : [],
      players: canReadServers ? extractPlayerList(queryClient.getQueryData(['players'])) : [],
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps -- cacheVersion triggers re-read of live query cache
  }, [open, cacheVersion, queryClient, canReadServers, canReadNodes, canReadGroups, canReadTemplates])

  const nextTheme = resolvedTheme === 'dark' ? 'light' : 'dark'

  const handleToggleTheme = useCallback(() => {
    setTheme(nextTheme)
    setOpen(false)
    setSearch('')
  }, [nextTheme, setTheme])

  const paletteDocuments = useMemo<SearchDocument<PaletteItemEntry>[]>(() => {
    const docs: SearchDocument<PaletteItemEntry>[] = []

    for (const item of navItems) {
      const id = `nav:${item.href}`
      const labelKey = NAV_HREF_LABEL_KEYS[item.href]
      const label = labelKey ? t(labelKey) : item.name
      docs.push({
        id,
        title: label,
        subtitle: t('command.section.navigation'),
        keywords: ['nav', 'page', item.href, item.name],
        item: {
          kind: 'standard',
          id,
          section: 'navigation',
          value: id,
          label,
          icon: item.icon,
          onSelect: () => navigate(item.href),
        },
      })
    }

    for (const player of cachedEntities.players) {
      const playerId = `player:${player.uuid}`
      docs.push({
        id: playerId,
        title: player.username,
        subtitle: [t('command.section.players'), player.subtitle].filter(Boolean).join(' · '),
        keywords: ['player', player.uuid, player.serverName],
        item: {
          kind: 'player',
          id: playerId,
          section: 'players',
          value: playerId,
          uuid: player.uuid,
          username: player.username,
          subtitle: player.subtitle,
          onSelect: () => navigate(`/players?search=${encodeURIComponent(player.username)}`),
        },
      })

      if (player.serverId && player.serverName) {
        const playerServerId = `player-server:${player.uuid}`
        docs.push({
          id: playerServerId,
          title: `${player.username} → ${player.serverName}`,
          subtitle: `${t('command.section.players')} · ${t('command.openServer')}`,
          keywords: ['player', 'server', player.username, player.serverName, player.serverId],
          item: {
            kind: 'standard',
            id: playerServerId,
            section: 'players',
            value: playerServerId,
            label: `${player.username} → ${player.serverName}`,
            subtitle: t('command.openServer'),
            icon: Server,
            onSelect: () => navigate(`/servers/${player.serverId}`),
          },
        })
      }
    }

    for (const server of cachedEntities.servers) {
      const id = `server:${server.id}`
      docs.push({
        id,
        title: server.name,
        subtitle: [t('command.section.servers'), server.subtitle].filter(Boolean).join(' · '),
        keywords: ['server', server.id],
        item: {
          kind: 'standard',
          id,
          section: 'servers',
          value: id,
          label: server.name,
          subtitle: server.subtitle,
          subtitleMono: true,
          icon: Server,
          onSelect: () => navigate(`/servers/${server.id}`),
        },
      })
    }

    for (const node of cachedEntities.nodes) {
      const id = `node:${node.id}`
      docs.push({
        id,
        title: node.name,
        subtitle: [t('command.section.nodes'), node.subtitle].filter(Boolean).join(' · '),
        keywords: ['node', node.id],
        item: {
          kind: 'standard',
          id,
          section: 'nodes',
          value: id,
          label: node.name,
          subtitle: node.subtitle,
          subtitleMono: true,
          icon: Network,
          onSelect: () => navigate(`/nodes/${node.id}`),
        },
      })
    }

    for (const group of cachedEntities.groups) {
      const id = `group:${group.id}`
      docs.push({
        id,
        title: group.name,
        subtitle: [t('command.section.groups'), group.subtitle].filter(Boolean).join(' · '),
        keywords: ['group', group.id],
        item: {
          kind: 'standard',
          id,
          section: 'groups',
          value: id,
          label: group.name,
          subtitle: group.subtitle,
          icon: Layers,
          onSelect: () => navigate(`/servers?groupId=${encodeURIComponent(group.id)}`),
        },
      })
    }

    for (const template of cachedEntities.templates) {
      const id = `template:${template.id}`
      docs.push({
        id,
        title: template.name,
        subtitle: [t('command.section.templates'), template.subtitle].filter(Boolean).join(' · '),
        keywords: ['template', template.id],
        item: {
          kind: 'standard',
          id,
          section: 'templates',
          value: id,
          label: template.name,
          subtitle: template.subtitle,
          icon: FileCode,
          onSelect: () => navigate('/templates'),
        },
      })
    }

    for (const tab of adminTabs) {
      const id = `admin:${tab.id}`
      const tabLabelKey = ADMIN_TAB_LABEL_KEYS[tab.id]
      const tabLabel = tabLabelKey ? t(tabLabelKey) : tab.label
      const fullLabel = t('command.adminPrefix', { tab: tabLabel })
      docs.push({
        id,
        title: fullLabel,
        subtitle: t('command.section.admin'),
        keywords: ['admin', 'administration', tab.id, tab.label, tabLabel],
        item: {
          kind: 'standard',
          id,
          section: 'admin',
          value: id,
          label: fullLabel,
          icon: Wrench,
          onSelect: () => navigate(`/admin?tab=${encodeURIComponent(tab.id)}`),
        },
      })
    }

    docs.push(
      {
        id: 'action:toggle-theme',
        title: t('command.toggleTheme'),
        subtitle: t('command.section.actions'),
        keywords: ['action', 'dark', 'light', 'appearance', 'theme'],
        item: {
          kind: 'standard',
          id: 'action:toggle-theme',
          section: 'actions',
          value: 'action:toggle-theme',
          label: t('command.toggleTheme'),
          shortcut: nextTheme === 'dark' ? t('nav.theme.dark') : t('nav.theme.light'),
          icon: resolvedTheme === 'dark' ? Sun : Moon,
          onSelect: handleToggleTheme,
        },
      },
      ...SUPPORTED_LOCALES.map((loc) => {
        const label = t('command.switchLanguage', { language: loc.nativeLabel })
        return {
          id: `action:locale:${loc.code}`,
          title: label,
          subtitle: t('command.section.actions'),
          keywords: [
            'action',
            'language',
            'locale',
            'sprache',
            'langue',
            'i18n',
            loc.code,
            loc.label,
            loc.nativeLabel,
          ],
          item: {
            kind: 'standard' as const,
            id: `action:locale:${loc.code}`,
            section: 'actions' as const,
            value: `action:locale:${loc.code}`,
            label,
            shortcut: locale === loc.code ? `${loc.shortLabel} ✓` : loc.shortLabel,
            icon: Globe,
            onSelect: () => {
              setLocale(loc.code)
              setOpen(false)
              setSearch('')
            },
          },
        }
      }),
      {
        id: 'action:documentation',
        title: t('nav.documentation'),
        subtitle: t('command.section.actions'),
        keywords: ['action', 'docs', 'help', 'guide'],
        item: {
          kind: 'standard',
          id: 'action:documentation',
          section: 'actions',
          value: 'action:documentation',
          label: t('nav.documentation'),
          icon: BookOpen,
          onSelect: () => navigate('/docs'),
        },
      },
      {
        id: 'action:account-settings',
        title: t('nav.accountSettings'),
        subtitle: t('command.section.actions'),
        keywords: ['action', 'profile', 'security', '2fa', 'api keys'],
        item: {
          kind: 'standard',
          id: 'action:account-settings',
          section: 'actions',
          value: 'action:account-settings',
          label: t('nav.accountSettings'),
          icon: User,
          onSelect: () => navigate('/account'),
        },
      },
    )

    return docs
  }, [
    navItems,
    cachedEntities,
    adminTabs,
    resolvedTheme,
    nextTheme,
    navigate,
    handleToggleTheme,
    locale,
    setLocale,
    t,
  ])

  const searchIndex = useMemo(() => createSearchIndex(paletteDocuments), [paletteDocuments])

  const visibleSections = useMemo(() => {
    const trimmed = search.trim()
    const grouped = new Map<PaletteSectionId, PaletteItemEntry[]>()

    if (!trimmed) {
      for (const doc of paletteDocuments) {
        const list = grouped.get(doc.item.section)
        if (list) {
          list.push(doc.item)
        } else {
          grouped.set(doc.item.section, [doc.item])
        }
      }
      return DEFAULT_SECTION_ORDER.flatMap((sectionId) => {
        const items = grouped.get(sectionId)
        return items && items.length > 0 ? [{ id: sectionId, items }] : []
      })
    }

    const hits = searchIndex.search(trimmed)
    const sectionOrder: PaletteSectionId[] = []

    for (const hit of hits) {
      const sectionId = hit.item.section
      const list = grouped.get(sectionId)
      if (list) {
        list.push(hit.item)
      } else {
        grouped.set(sectionId, [hit.item])
        sectionOrder.push(sectionId)
      }
    }

    return sectionOrder.map((sectionId) => ({
      id: sectionId,
      items: grouped.get(sectionId)!,
    }))
  }, [search, paletteDocuments, searchIndex])

  return (
    <CommandDialog
      open={open}
      onOpenChange={handleOpenChange}
      shouldFilter={false}
      title={t('command.title')}
      description={t('command.description')}
    >
      <CommandInput
        value={search}
        onValueChange={setSearch}
        placeholder={t('command.placeholder')}
      />
      <CommandList>
        <CommandEmpty>{t('command.empty')}</CommandEmpty>

        {visibleSections.map((section, sectionIdx) => (
          <Fragment key={section.id}>
            {sectionIdx > 0 ? <CommandSeparator alwaysRender /> : null}
            <CommandGroup heading={t(SECTION_HEADING_KEYS[section.id])}>
              {section.items.map((entry) => {
                if (entry.kind === 'player') {
                  return (
                    <CommandPlayerItem
                      key={entry.id}
                      uuid={entry.uuid}
                      username={entry.username}
                      subtitle={entry.subtitle}
                      value={entry.value}
                      onSelect={entry.onSelect}
                    />
                  )
                }

                const Icon = entry.icon
                return (
                  <CommandItem key={entry.id} value={entry.value} onSelect={entry.onSelect}>
                    <Icon
                      size={16}
                      strokeWidth={1.5}
                      className="text-[var(--ae-text-secondary)]"
                      aria-hidden="true"
                    />
                    <span className="truncate">{entry.label}</span>
                    {entry.shortcut ? <CommandShortcut>{entry.shortcut}</CommandShortcut> : null}
                    {entry.subtitle ? (
                      <span
                        className={
                          entry.subtitleMono
                            ? 'ml-auto truncate font-mono text-[0.75rem] text-[var(--ae-text-muted)]'
                            : 'ml-auto truncate text-[0.75rem] text-[var(--ae-text-muted)]'
                        }
                      >
                        {entry.subtitle}
                      </span>
                    ) : null}
                  </CommandItem>
                )
              })}
            </CommandGroup>
          </Fragment>
        ))}
      </CommandList>
    </CommandDialog>
  )
}
