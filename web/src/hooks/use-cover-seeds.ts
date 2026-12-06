import { queryOptions, useQuery } from '@tanstack/react-query'

import { coverUrlForPixels } from '@/lib/cover'
import { extractCoverSeeds, type CoverSeeds } from '@/lib/cover-theme'

/** Side of the square the cover is sampled at. */
const SAMPLE_SIZE = 48

async function sampleCover(coverArt: string): Promise<CoverSeeds | null> {
  // `load` rather than `decode()`: decode() can stay pending while the page is not rendering
  // (a background tab), which would leave the page uncoloured.
  const image = await new Promise<HTMLImageElement | null>((resolve) => {
    const img = new Image()
    img.onload = () => resolve(img)
    // An item without artwork still has a cover id (its image answers 404). Its seeds are a
    // cached `null`, not an error: a failed query has no data, so `keepPrevious` would bring
    // back the last cover that loaded (not the colours on screen) each time it is sampled again.
    img.onerror = () => resolve(null)
    img.src = coverUrlForPixels(coverArt, 64)
  })
  if (!image) return null
  const canvas = document.createElement('canvas')
  canvas.width = SAMPLE_SIZE
  canvas.height = SAMPLE_SIZE
  const context = canvas.getContext('2d', { willReadFrequently: true })
  if (!context) return null
  context.drawImage(image, 0, 0, SAMPLE_SIZE, SAMPLE_SIZE)
  return extractCoverSeeds(context.getImageData(0, 0, SAMPLE_SIZE, SAMPLE_SIZE).data, SAMPLE_SIZE)
}

/**
 * How long a cover that did not load (`null` seeds) is trusted: the image may also have failed
 * on a passing network error, so it is sampled again when next used after this.
 */
export const MISSING_COVER_STALE_TIME = 60_000

/**
 * The cover's background / accent seeds (`extractCoverSeeds`), sampled once per cover and cached
 * (a cover that did not load for `MISSING_COVER_STALE_TIME`).
 * Every cover colour derives from them: immersive mode's theme, the Now Playing gradient and the
 * phone mini player's tint. Album cards prefetch them in immersive mode, so the page they open
 * takes on its colours as soon as it shows; the player prefetches the next song's.
 */
export function coverSeedsQuery(coverArt: string) {
  return queryOptions({
    queryKey: ['cover-seeds', coverArt],
    queryFn: () => sampleCover(coverArt),
    staleTime: (query) => (query.state.data === null ? MISSING_COVER_STALE_TIME : Number.POSITIVE_INFINITY),
    gcTime: 30 * 60_000,
    retry: false,
  })
}

/** The cover's seeds (`coverSeedsQuery`). `keepPrevious` keeps the previous cover's while the next one is sampled. */
export function useCoverSeeds(coverArt: string | undefined, enabled = true, keepPrevious = false): CoverSeeds | null {
  const { data } = useQuery({
    ...coverSeedsQuery(coverArt ?? ''),
    enabled: enabled && !!coverArt,
    placeholderData: keepPrevious ? (previous) => previous : undefined,
  })
  return (enabled && coverArt && data) || null
}
