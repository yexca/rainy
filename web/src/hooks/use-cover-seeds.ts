import { queryOptions, useQuery } from '@tanstack/react-query'

import { api } from '@/lib/api/endpoints'
import type { CoverSeeds } from '@/lib/cover-theme'

export const MISSING_COVER_STALE_TIME = 60_000

export function coverSeedsQuery(coverArt: string) {
  return queryOptions({
    queryKey: ['cover-seeds', coverArt],
    queryFn: (): Promise<CoverSeeds | null> => api.coverColors(coverArt).catch(() => null),
    staleTime: (query) => (query.state.data === null ? MISSING_COVER_STALE_TIME : Number.POSITIVE_INFINITY),
    gcTime: 30 * 60_000,
    retry: false,
  })
}

export function useCoverSeeds(coverArt: string | undefined, enabled = true, keepPrevious = false): CoverSeeds | null {
  const { data } = useQuery({
    ...coverSeedsQuery(coverArt ?? ''),
    enabled: enabled && !!coverArt,
    placeholderData: keepPrevious ? (previous) => previous : undefined,
  })
  return (enabled && coverArt && data) || null
}
