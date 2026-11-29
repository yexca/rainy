/**
 * Random-access pages of the artist list sorted by name for the A–Z view: only the pages
 * around the visible rows load, so jumping to a letter loads from its offset rather than
 * everything before it.
 */
import { useQueries, useQueryClient } from '@tanstack/react-query'
import { useCallback, useState } from 'react'

import type { ArtistIndexParams } from '@/lib/api/endpoints'
import type { Artist, Page } from '@/lib/api/types'

import { pagesForRange } from './artist-rows'
import { ARTIST_PAGE_SIZE, artistNamePageQuery } from './queries'

export interface ArtistPages {
  /** The artist at list index `index`, `undefined` while its page loads. */
  artistAt: (index: number) => Artist | undefined
  /** Report the visible artists `[from, to]`; the pages around them load. */
  setVisible: (from: number, to: number) => void
}

/** `total`: the artist count from the index (`undefined` while it loads: page 0 then loads alongside). */
export function useArtistPages(params: ArtistIndexParams, total: number | undefined, enabled: boolean): ArtistPages {
  const queryClient = useQueryClient()
  const [visible, setVisibleState] = useState<readonly [number, number]>([0, 0])
  const pages = enabled ? pagesForRange(visible[0], visible[1], ARTIST_PAGE_SIZE, total ?? 0) : []
  // Subscribing re-renders the list when a visible page arrives.
  useQueries({ queries: pages.map((page) => artistNamePageQuery(params, page)) })

  const artistAt = useCallback(
    (index: number) => {
      const page = queryClient.getQueryData<Page<Artist>>(
        artistNamePageQuery(params, Math.floor(index / ARTIST_PAGE_SIZE)).queryKey,
      )
      return page?.items[index % ARTIST_PAGE_SIZE]
    },
    [queryClient, params],
  )

  const setVisible = useCallback((from: number, to: number) => {
    setVisibleState((prev) => (prev[0] === from && prev[1] === to ? prev : [from, to]))
  }, [])

  return { artistAt, setVisible }
}
