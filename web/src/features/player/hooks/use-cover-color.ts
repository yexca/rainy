import { keepPreviousData, queryOptions, useQuery } from '@tanstack/react-query'

import { coverSeedsQuery, MISSING_COVER_STALE_TIME } from '@/hooks/use-cover-seeds'
import { nowPlayingPalette, type NowPlayingPalette } from '@/lib/cover-theme'
import { queryClient } from '@/lib/query-client'

export type CoverPalette = NowPlayingPalette

export const DEFAULT_PALETTE: CoverPalette = { top: 'hsl(222 18% 30%)', bottom: 'hsl(222 20% 12%)' }

export function coverColorQuery(coverArt: string | undefined) {
  return queryOptions({
    queryKey: ['player', 'cover-color', coverArt ?? ''],
    queryFn: async () => {
      const seeds = await queryClient.fetchQuery(coverSeedsQuery(coverArt ?? ''))
      return seeds ? nowPlayingPalette(seeds) : DEFAULT_PALETTE
    },
    enabled: !!coverArt,
    staleTime: (query) => (query.state.data === DEFAULT_PALETTE ? MISSING_COVER_STALE_TIME : Number.POSITIVE_INFINITY),
    gcTime: 30 * 60_000,
    retry: false,
  })
}

export function useCoverPalette(coverArt: string | undefined): { palette: CoverPalette; ready: boolean } {
  const { data, isPending, isPlaceholderData } = useQuery({ ...coverColorQuery(coverArt), placeholderData: keepPreviousData })
  if (!coverArt) return { palette: DEFAULT_PALETTE, ready: true }
  return { palette: data ?? DEFAULT_PALETTE, ready: !isPending && !isPlaceholderData }
}

export function useCoverColor(coverArt: string | undefined): CoverPalette {
  return useCoverPalette(coverArt).palette
}
