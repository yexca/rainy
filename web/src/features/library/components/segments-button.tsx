import { ListMusic } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { Track } from '@/lib/api/types'
import { cn } from '@/lib/utils'
import { useUI } from '@/stores/ui'

/**
 * "12 songs" on a track whose file holds songs marked by its cue sheet; opens their list
 * (`<SegmentsHost/>`). Renders nothing for other tracks.
 */
export function SegmentsButton({ track, className }: { track: Track; className?: string }) {
  const { t } = useTranslation()
  if (!(track.segmentCount > 0)) return null
  const label = t('common:segments.count', { count: track.segmentCount })
  return (
    <button
      type="button"
      aria-label={t('library:segments.show', { count: track.segmentCount })}
      title={label}
      onClick={(event) => {
        event.stopPropagation()
        useUI.getState().openSegments(track)
      }}
      onDoubleClick={(event) => event.stopPropagation()}
      className={cn(
        'tnum inline-flex shrink-0 items-center gap-1 rounded-full bg-foreground/8 px-2 text-xs leading-5 text-muted-foreground outline-none',
        'hover:bg-foreground/12 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50',
        className,
      )}
    >
      <ListMusic className="size-3" strokeWidth={2} aria-hidden />
      {label}
    </button>
  )
}
