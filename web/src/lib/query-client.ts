import { QueryClient } from '@tanstack/react-query'

import { usePlayer } from '@/features/player/store'
import { isApiError, setUnauthorizedHandler } from '@/lib/api/client'
import { queryKeys } from '@/lib/query-keys'
import { clearRecentSearches } from '@/lib/recent-searches'
import { runSessionReset } from '@/lib/session-reset'

/** `['auth']` — the auth status query (see `useAuth`). */
export const authQueryKey = queryKeys.auth

/** Clears all user-scoped cached queries, player queue, and registered feature state. */
export function clearUserSessionState(client: QueryClient = queryClient): void {
  usePlayer.getState().clearQueue()
  usePlayer.getState().setNowPlayingOpen(false)
  clearRecentSearches()
  runSessionReset()
  client.removeQueries({ predicate: (q) => q.queryKey[0] !== authQueryKey[0] })
}

const MAX_RETRIES = 1

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      refetchOnWindowFocus: false,
      // Client errors (4xx) are final; anything else gets one more attempt.
      retry: (failureCount, error) => {
        if (isApiError(error) && error.isClientError) return false
        return failureCount < MAX_RETRIES
      },
    },
    mutations: {
      retry: false,
    },
  },
})

// A 401 from any (non-auth) endpoint means the session is gone: purge user-scoped client
// state immediately so a subsequent login on the same tab cannot inherit cached data or the
// previous user's queue, then refresh auth status so the router guard sends the user to /login.
setUnauthorizedHandler(() => {
  clearUserSessionState(queryClient)
  void queryClient.invalidateQueries({ queryKey: authQueryKey })
})
