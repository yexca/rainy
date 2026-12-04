import { coverSrcSet, coverUrlForPixels } from '@/lib/cover'
import { cn } from '@/lib/utils'

/**
 * A disc's printed face (`album.discArt`), cut to a circle. While `spinning` it turns like a
 * record on a player; when it stops it holds its angle, so a pause does not snap it back. Keyed by
 * the art, a different disc starts upright. Position, size and shadow belong to the caller (a
 * shadow on the turning element would turn with it); under reduced motion it stays still.
 */
export function DiscFace({
  coverArt,
  size,
  spinning,
  onError,
  className,
}: {
  coverArt: string
  /** Rendered width in CSS px: picks the image resolution. */
  size: number
  spinning: boolean
  onError?: () => void
  className?: string
}) {
  return (
    <img
      key={coverArt}
      src={coverUrlForPixels(coverArt, size)}
      srcSet={coverSrcSet(coverArt, size)}
      alt=""
      aria-hidden
      decoding="async"
      draggable={false}
      onError={onError}
      data-spinning={spinning || undefined}
      className={cn(
        'aspect-square animate-disc-spin rounded-full object-cover',
        !spinning && '[animation-play-state:paused]',
        className,
      )}
    />
  )
}
