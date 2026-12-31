import { apiUrl, seg } from '@/lib/api/client'

export const COVER_SIZES = [64, 128, 256, 512, 1024] as const
export type CoverSize = (typeof COVER_SIZES)[number]

export function snapCoverSize(px: number): CoverSize {
  for (const size of COVER_SIZES) {
    if (px <= size) return size
  }
  return COVER_SIZES[COVER_SIZES.length - 1]
}

function devicePixelRatio(): number {
  return typeof window === 'undefined' ? 1 : Math.min(window.devicePixelRatio || 1, 3)
}

export function coverUrlForPixels(coverArt: string, px: number): string {
  if (!coverArt) return ''
  return apiUrl(`/cover/${seg(coverArt)}`, { size: snapCoverSize(px) })
}

export function coverUrl(coverArt: string, size: number): string {
  return coverUrlForPixels(coverArt, Math.ceil(size * devicePixelRatio()))
}

export function preloadImage(src: string, srcSet = ''): Promise<void> {
  if (!src || typeof Image === 'undefined') return Promise.resolve()
  const img = new Image()
  img.decoding = 'async'
  if (srcSet) img.srcset = srcSet
  img.src = src
  return img.decode().catch(() => undefined)
}

export function coverSrcSet(coverArt: string, size: number): string {
  if (!coverArt) return ''
  const x1 = coverUrlForPixels(coverArt, size)
  const x2 = coverUrlForPixels(coverArt, size * 2)
  return x1 === x2 ? x1 : `${x1} 1x, ${x2} 2x`
}
