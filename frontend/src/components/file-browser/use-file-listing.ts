import { useCallback, useMemo, useState } from 'react'
import { useQueries, useQuery, useQueryClient, type UseQueryResult } from '@tanstack/react-query'
import type { FileBrowserAdapter, FileBrowserEntry, FileBrowserListResult } from './types'
import { isPathAffectedByDeletion } from './utils'

export type DirectoryStatus = 'loading' | 'error' | 'loaded'

interface OpenedDirectory {
  path: string
  status: DirectoryStatus
  files: FileBrowserEntry[]
}

/** Root entries plus the contents of opened folders that still exist in their parent. */
function collectEntries(
  rootFiles: FileBrowserEntry[],
  opened: OpenedDirectory[],
): FileBrowserEntry[] {
  const filesByDir = new Map(opened.map((dir) => [dir.path, dir.files]))
  const out: FileBrowserEntry[] = []
  const walk = (entries: FileBrowserEntry[]) => {
    for (const entry of entries) {
      out.push(entry)
      if (entry.isDirectory) walk(filesByDir.get(entry.path) ?? [])
    }
  }
  walk(rootFiles)
  return out
}

/**
 * Loads the entries of a file browser. Lazy adapters are asked for the root first and
 * for every other folder once `openDirectories` names it.
 */
export function useFileListing(adapter: FileBrowserAdapter, queryKey: unknown[]) {
  const queryClient = useQueryClient()
  const lazy = adapter.lazy === true
  const [openedPaths, setOpenedPaths] = useState<string[]>([])

  const { data, isLoading, isError, error, refetch } = useQuery({
    queryKey,
    queryFn: () => adapter.list(),
    staleTime: 0,
    refetchOnMount: 'always',
  })

  const combine = useCallback(
    (results: UseQueryResult<FileBrowserListResult>[]): OpenedDirectory[] =>
      results.map((result, index) => ({
        path: openedPaths[index],
        status: result.data ? 'loaded' : result.isError ? 'error' : 'loading',
        files: result.data?.files ?? [],
      })),
    [openedPaths],
  )

  const opened = useQueries({
    queries: openedPaths.map((path) => ({
      queryKey: [...queryKey, path],
      queryFn: () => adapter.list(path),
      staleTime: 0,
    })),
    combine,
  })

  const files = useMemo(() => {
    const rootFiles = data?.files ?? []
    return lazy ? collectEntries(rootFiles, opened) : rootFiles
  }, [data?.files, lazy, opened])

  const statusByPath = useMemo(
    () => new Map(opened.map((dir) => [dir.path, dir.status])),
    [opened],
  )

  const openDirectories = useCallback(
    (paths: string[]) => {
      if (!lazy) return
      setOpenedPaths((prev) => {
        const added = paths.filter((path) => path && !prev.includes(path))
        return added.length > 0 ? [...prev, ...new Set(added)] : prev
      })
    },
    [lazy],
  )

  /** Drops folders that were moved or deleted, so that they are not requested again. */
  const forgetDirectories = useCallback(
    (paths: string[]) => {
      const gone = openedPaths.filter((path) => isPathAffectedByDeletion(path, paths))
      if (gone.length === 0) return
      for (const path of gone) {
        queryClient.removeQueries({ queryKey: [...queryKey, path], exact: true })
      }
      setOpenedPaths((prev) => prev.filter((path) => !gone.includes(path)))
    },
    [openedPaths, queryClient, queryKey],
  )

  const refresh = useCallback(() => {
    if (!lazy) {
      void refetch()
      return
    }
    void queryClient.invalidateQueries({ queryKey })
  }, [lazy, queryClient, queryKey, refetch])

  const retryDirectory = useCallback(
    (path: string) => {
      void queryClient.refetchQueries({ queryKey: [...queryKey, path], exact: true })
    },
    [queryClient, queryKey],
  )

  return {
    lazy,
    data,
    files,
    isLoading,
    isError,
    error,
    statusByPath,
    openDirectories,
    forgetDirectories,
    refresh,
    retryDirectory,
  }
}
