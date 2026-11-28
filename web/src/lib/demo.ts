import type { AuthStatus } from '@/lib/api/types'
import { authQueryKey, queryClient } from '@/lib/query-client'

/**
 * Whether the server is a read-only demo (`RAINY_MODE=demo`), from the cached auth status.
 * Background saves (queue, scrobbles, bookmarks) check it so they never send a write the
 * server would refuse. Components use `useAuth().isDemo` instead.
 */
export function isDemo(): boolean {
  return queryClient.getQueryData<AuthStatus>(authQueryKey)?.demo ?? false
}
