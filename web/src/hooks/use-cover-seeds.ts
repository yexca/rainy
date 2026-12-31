import { queryOptions, useQuery } from '@tanstack/react-query'

import { coverUrlForPixels } from '@/lib/cover'
import { extractCoverSeeds, type CoverSeeds } from '@/lib/cover-theme'

const SAMPLE_SIZE = 48

async function sampleCover(coverArt: string): Promise<CoverSeeds | null> {
  // `load`, as `decode()` can stay pending while the page is not rendering (a background tab).
  const image = await new Promise<HTMLImageElement | null>((resolve) => {
    const img = new Image()
    img.onload = () => resolve(img)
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

export const MISSING_COVER_STALE_TIME = 60_000

export function coverSeedsQuery(coverArt: string) {
  return queryOptions({
    queryKey: ['cover-seeds', coverArt],
    queryFn: () => sampleCover(coverArt),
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
