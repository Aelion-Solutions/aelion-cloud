'use client'

import { useCallback, useContext, useEffect, useMemo, useState } from 'react'
import { useRouter } from 'next/navigation'
import { QueryClientContext } from '@tanstack/react-query'
import { useTheme } from 'next-themes'
import {
  BookOpen,
  FileCode,
  Gamepad2,
  Layers,
  Moon,
  Network,
  Server,
  Sun,
  User,
  Wrench,
} from 'lucide-react'
import {
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
  CommandShortcut,
} from '@/components/ui/command'
import {
  canAccessNavItem,
  getAccessibleAdminTabs,
  hasPermission,
  navigationSections,
} from '@/components/layout/navigation-config'
import { api } from '@/lib/api'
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
  const user = useAuthStore((state) => state.user)
  const tryNavigate = useUnsavedChangesStore((state) => state.tryNavigate)
  const [open, setOpen] = useState(false)
  const [cacheVersion, setCacheVersion] = useState(0)

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault()
        setOpen((prev) => !prev)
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
      existing?.data !== undefined &&
      Date.now() - (existing.dataUpdatedAt ?? 0) < 10_000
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

  const handleToggleTheme = () => {
    setTheme(nextTheme)
    setOpen(false)
  }

  return (
    <CommandDialog
      open={open}
      onOpenChange={setOpen}
      title="Command Palette"
      description="Jump to pages, players, servers, nodes, groups, templates, or quick actions."
    >
      <CommandInput placeholder="Jump to page, server, node, admin tab, or action (or search players)..." />
      <CommandList>
        <CommandEmpty>No matching results found.</CommandEmpty>

        {navItems.length > 0 && (
          <CommandGroup heading="Navigation">
            {navItems.map((item) => {
              const Icon = item.icon
              return (
                <CommandItem
                  key={item.href}
                  value={`nav ${item.name} ${item.href}`}
                  onSelect={() => navigate(item.href)}
                >
                  <Icon className="h-4 w-4" />
                  <span>{item.name}</span>
                </CommandItem>
              )
            })}
          </CommandGroup>
        )}

        {cachedEntities.players.length > 0 && (
          <>
            <CommandSeparator />
            <CommandGroup heading="Players">
              {cachedEntities.players.flatMap((player) => {
                const items = [
                  <CommandItem
                    key={`player-${player.uuid}`}
                    value={`player ${player.username} ${player.uuid} ${player.subtitle ?? ''}`}
                    onSelect={() =>
                      navigate(`/players?search=${encodeURIComponent(player.username)}`)
                    }
                  >
                    <Gamepad2 className="h-4 w-4" />
                    <span className="truncate">{player.username}</span>
                    {player.subtitle && (
                      <span className="ml-auto text-xs text-muted-foreground truncate">
                        {player.subtitle}
                      </span>
                    )}
                  </CommandItem>,
                ]
                if (player.serverId && player.serverName) {
                  items.push(
                    <CommandItem
                      key={`player-server-${player.uuid}`}
                      value={`player server ${player.username} ${player.serverName} ${player.serverId}`}
                      onSelect={() => navigate(`/servers/${player.serverId}`)}
                    >
                      <Server className="h-4 w-4" />
                      <span className="truncate">
                        {player.username} → {player.serverName}
                      </span>
                      <span className="ml-auto text-xs text-muted-foreground truncate">
                        Open server
                      </span>
                    </CommandItem>,
                  )
                }
                return items
              })}
            </CommandGroup>
          </>
        )}

        {cachedEntities.servers.length > 0 && (
          <>
            <CommandSeparator />
            <CommandGroup heading="Servers">
              {cachedEntities.servers.map((server) => (
                <CommandItem
                  key={server.id}
                  value={`server ${server.name} ${server.id} ${server.subtitle ?? ''}`}
                  onSelect={() => navigate(`/servers/${server.id}`)}
                >
                  <Server className="h-4 w-4" />
                  <span className="truncate">{server.name}</span>
                  {server.subtitle && (
                    <span className="ml-auto text-xs text-muted-foreground truncate">
                      {server.subtitle}
                    </span>
                  )}
                </CommandItem>
              ))}
            </CommandGroup>
          </>
        )}

        {cachedEntities.nodes.length > 0 && (
          <>
            <CommandSeparator />
            <CommandGroup heading="Nodes">
              {cachedEntities.nodes.map((node) => (
                <CommandItem
                  key={node.id}
                  value={`node ${node.name} ${node.id} ${node.subtitle ?? ''}`}
                  onSelect={() => navigate(`/nodes/${node.id}`)}
                >
                  <Network className="h-4 w-4" />
                  <span className="truncate">{node.name}</span>
                  {node.subtitle && (
                    <span className="ml-auto text-xs text-muted-foreground truncate">
                      {node.subtitle}
                    </span>
                  )}
                </CommandItem>
              ))}
            </CommandGroup>
          </>
        )}

        {cachedEntities.groups.length > 0 && (
          <>
            <CommandSeparator />
            <CommandGroup heading="Game Server Groups">
              {cachedEntities.groups.map((group) => (
                <CommandItem
                  key={group.id}
                  value={`group ${group.name} ${group.id} ${group.subtitle ?? ''}`}
                  onSelect={() => navigate(`/servers?groupId=${encodeURIComponent(group.id)}`)}
                >
                  <Layers className="h-4 w-4" />
                  <span className="truncate">{group.name}</span>
                  {group.subtitle && (
                    <span className="ml-auto text-xs text-muted-foreground truncate">
                      {group.subtitle}
                    </span>
                  )}
                </CommandItem>
              ))}
            </CommandGroup>
          </>
        )}

        {cachedEntities.templates.length > 0 && (
          <>
            <CommandSeparator />
            <CommandGroup heading="Templates">
              {cachedEntities.templates.map((template) => (
                <CommandItem
                  key={template.id}
                  value={`template ${template.name} ${template.id} ${template.subtitle ?? ''}`}
                  onSelect={() => navigate('/templates')}
                >
                  <FileCode className="h-4 w-4" />
                  <span className="truncate">{template.name}</span>
                  {template.subtitle && (
                    <span className="ml-auto text-xs text-muted-foreground truncate">
                      {template.subtitle}
                    </span>
                  )}
                </CommandItem>
              ))}
            </CommandGroup>
          </>
        )}

        {adminTabs.length > 0 && (
          <>
            <CommandSeparator />
            <CommandGroup heading="Administration">
              {adminTabs.map((tab) => (
                <CommandItem
                  key={tab.id}
                  value={`admin administration ${tab.label} ${tab.id}`}
                  onSelect={() => navigate(`/admin?tab=${encodeURIComponent(tab.id)}`)}
                >
                  <Wrench className="h-4 w-4" />
                  <span>Administration: {tab.label}</span>
                </CommandItem>
              ))}
            </CommandGroup>
          </>
        )}

        <CommandSeparator />
        <CommandGroup heading="Quick Actions">
          <CommandItem
            value="action toggle theme dark light appearance"
            onSelect={handleToggleTheme}
          >
            {resolvedTheme === 'dark' ? (
              <Sun className="h-4 w-4" />
            ) : (
              <Moon className="h-4 w-4" />
            )}
            <span>Toggle Theme</span>
            <CommandShortcut>{nextTheme === 'dark' ? 'Dark' : 'Light'}</CommandShortcut>
          </CommandItem>
          <CommandItem
            value="action documentation docs help guide"
            onSelect={() => navigate('/docs')}
          >
            <BookOpen className="h-4 w-4" />
            <span>Documentation</span>
          </CommandItem>
          <CommandItem
            value="action account settings profile security 2fa api keys"
            onSelect={() => navigate('/account')}
          >
            <User className="h-4 w-4" />
            <span>Account Settings</span>
          </CommandItem>
        </CommandGroup>
      </CommandList>
    </CommandDialog>
  )
}
