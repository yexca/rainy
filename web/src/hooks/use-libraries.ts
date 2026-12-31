import { useQuery } from '@tanstack/react-query'

import { useAuth } from '@/hooks/use-auth'
import { DEFAULT_RENAME_PATTERN, librariesQuery, manageLibrariesQuery, settingsQuery } from '@/lib/admin-queries'
import type { LibraryInfo, Settings } from '@/lib/api/types'

export interface LibrariesState {
  libraries: LibraryInfo[]
  isLoading: boolean
  error: unknown
}

export function useLibraries(): LibrariesState {
  const { isAdmin } = useAuth()
  const admin = useQuery({ ...librariesQuery, enabled: isAdmin })
  const manager = useQuery({ ...manageLibrariesQuery, enabled: !isAdmin })
  const query = isAdmin ? admin : manager
  return { libraries: query.data ?? [], isLoading: query.isPending, error: query.error }
}

export function useOptionalSettings(): Settings | undefined {
  const { isAdmin } = useAuth()
  return useQuery({ ...settingsQuery, enabled: isAdmin, staleTime: 5 * 60_000 }).data
}

export function useDefaultRenamePattern(): string {
  return useOptionalSettings()?.renamePattern || DEFAULT_RENAME_PATTERN
}
