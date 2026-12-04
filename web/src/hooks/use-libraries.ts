/** Library and server-settings hooks shared by the admin and manage areas. */
import { useQuery } from '@tanstack/react-query'

import { useAuth } from '@/hooks/use-auth'
import { DEFAULT_RENAME_PATTERN, librariesQuery, manageLibrariesQuery, settingsQuery } from '@/lib/admin-queries'
import type { LibraryInfo, Settings } from '@/lib/api/types'

export interface LibrariesState {
  /** The active libraries; empty until an administrator adds one. */
  libraries: LibraryInfo[]
  isLoading: boolean
  error: unknown
}

/**
 * Active libraries for pickers (upload target, folder browser). Admins read the admin list,
 * which the Libraries page refreshes; managers read `/api/manage/libraries` (no host paths).
 */
export function useLibraries(): LibrariesState {
  const { isAdmin } = useAuth()
  const admin = useQuery({ ...librariesQuery, enabled: isAdmin })
  const manager = useQuery({ ...manageLibrariesQuery, enabled: !isAdmin })
  const query = isAdmin ? admin : manager
  return { libraries: query.data ?? [], isLoading: query.isPending, error: query.error }
}

/** Server settings when readable (admins); `undefined` otherwise. */
export function useOptionalSettings(): Settings | undefined {
  const { isAdmin } = useAuth()
  return useQuery({ ...settingsQuery, enabled: isAdmin, staleTime: 5 * 60_000 }).data
}

/** The configured rename pattern, or the built-in default for non-admins. */
export function useDefaultRenamePattern(): string {
  return useOptionalSettings()?.renamePattern || DEFAULT_RENAME_PATTERN
}
