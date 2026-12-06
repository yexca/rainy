import { keepPreviousData, queryOptions, useQuery } from '@tanstack/react-query'

import { coverSeedsQuery, MISSING_COVER_STALE_TIME } from '@/hooks/use-cover-seeds'
import { nowPlayingPalette, type NowPlayingPalette } from '@/lib/cover-theme'
import { queryClient } from '@/lib/query-client'

/** The Now Playing background gradient (`nowPlayingPalette`). */
export type CoverPalette = NowPlayingPalette

/** Neutral fallback (no cover / not loaded yet / nothing to sample). */
export const DEFAULT_PALETTE: CoverPalette = { top: 'hsl(222 18% 30%)', bottom: 'hsl(222 20% 12%)' }

/**
 * Background palette derived from a cover, cached per cover id: `nowPlayingPalette` of the
 * cover's seeds, which immersive mode and the mini player tint share (`coverSeedsQuery`, sampled
 * once). Shared by {@link useCoverPalette} and the picture-in-picture lyrics canvas.
 */
export function coverColorQuery(coverArt: string | undefined) {
  return queryOptions({
    queryKey: ['player', 'cover-color', coverArt ?? ''],
    queryFn: async () => {
      const seeds = await queryClient.fetchQuery(coverSeedsQuery(coverArt ?? ''))
      return seeds ? nowPlayingPalette(seeds) : DEFAULT_PALETTE
    },
    enabled: !!coverArt,
    // The neutral palette of a cover that did not load is sampled again like its seeds.
    staleTime: (query) => (query.state.data === DEFAULT_PALETTE ? MISSING_COVER_STALE_TIME : Number.POSITIVE_INFINITY),
    gcTime: 30 * 60_000,
    retry: false,
  })
}

/**
 * Background palette derived from a cover (cached per cover id). While the next cover's colour
 * is computed it keeps the previous palette instead of falling back to the neutral one; `ready`
 * turns true once the palette belongs to `coverArt`.
 */
export function useCoverPalette(coverArt: string | undefined): { palette: CoverPalette; ready: boolean } {
  const { data, isPending, isPlaceholderData } = useQuery({ ...coverColorQuery(coverArt), placeholderData: keepPreviousData })
  if (!coverArt) return { palette: DEFAULT_PALETTE, ready: true }
  return { palette: data ?? DEFAULT_PALETTE, ready: !isPending && !isPlaceholderData }
}

/** {@link useCoverPalette}'s palette alone. */
export function useCoverColor(coverArt: string | undefined): CoverPalette {
  return useCoverPalette(coverArt).palette
}
