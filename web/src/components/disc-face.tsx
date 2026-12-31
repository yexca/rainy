import { coverSrcSet, coverUrlForPixels } from '@/lib/cover'
import { cn } from '@/lib/utils'

/** No shadow here: it would turn with the face. */
export function DiscFace({
  coverArt,
  size,
  spinning,
  onError,
  className,
}: {
  coverArt: string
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
