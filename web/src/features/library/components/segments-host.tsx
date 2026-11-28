import { useQuery } from '@tanstack/react-query'
import { ListEnd, Play } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { usePlayer } from '@/features/player/store'
import { segmentEntry, type PlayableTrack } from '@/features/player/types'
import { api } from '@/lib/api/endpoints'
import type { Track, TrackSegment } from '@/lib/api/types'
import { formatDuration } from '@/lib/format'
import { queryKeys } from '@/lib/query-keys'
import { cn } from '@/lib/utils'
import { useUI } from '@/stores/ui'

import { PlayingIndicator } from './playing-indicator'
import { ResponsiveDialog } from './responsive-dialog'

/**
 * Mounted once by `<AddToPlaylistHost/>`; opened with `useUI.getState().openSegments(track)`. Lists the
 * songs marked inside one track's file (its `.cue` sheet) and plays one, or all of them in order
 * without what lies between.
 */
export function SegmentsHost() {
  const { t } = useTranslation()
  const { open, track } = useUI((s) => s.segments)
  const close = useUI((s) => s.closeSegments)

  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={(next) => (next ? undefined : close())}
      title={track?.title ?? ''}
      description={track ? t('common:segments.count', { count: track.segmentCount }) : undefined}
    >
      {track ? <SegmentList track={track} onPlayed={close} /> : null}
    </ResponsiveDialog>
  )
}

function useSegments(track: Track) {
  return useQuery({
    queryKey: queryKeys.segments(track.id),
    queryFn: ({ signal }) => api.tracks.segments(track.id, { signal }),
  })
}

function SegmentList({ track, onPlayed }: { track: Track; onPlayed: () => void }) {
  const { t } = useTranslation()
  const { data, error, isPending, isError, refetch } = useSegments(track)
  const current = usePlayer((s) => (s.index >= 0 ? s.queue[s.index] : undefined))
  const playing = usePlayer((s) => s.isPlaying)

  if (isPending) {
    return (
      <div className="space-y-2 pb-2">
        {Array.from({ length: Math.min(track.segmentCount || 3, 6) }, (_, i) => (
          <Skeleton key={i} className="h-12 w-full rounded-lg" />
        ))}
      </div>
    )
  }
  if (isError) return <ErrorState error={error} size="compact" onRetry={() => void refetch()} />
  if (data.length === 0) return <EmptyState size="compact" title={t('library:segments.empty')} />

  const entries: PlayableTrack[] = data.map((s) => segmentEntry(track, s, t('common:segments.untitled', { position: s.position })))
  const play = (index: number) => {
    usePlayer.getState().playTracks(entries, index, { shuffle: false })
    onPlayed()
  }
  const isCurrent = (s: TrackSegment) => current?.segment?.track.id === track.id && current.segment.position === s.position

  return (
    <div className="pb-2">
      <div className="mb-3 flex gap-2">
        <Button className="flex-1 rounded-full" onClick={() => play(0)}>
          <Play className="size-4" fill="currentColor" strokeWidth={0} />
          {t('library:segments.playAll')}
        </Button>
        <Button
          variant="secondary"
          className="flex-1 rounded-full"
          onClick={() => {
            toast(t('common:toast.addedToQueue', { count: usePlayer.getState().addToQueue(entries) }))
            onPlayed()
          }}
        >
          <ListEnd className="size-4" />
          {t('common:actions.addToQueue')}
        </Button>
      </div>
      <ol aria-label={t('library:segments.listLabel')} className="-mx-2">
        {data.map((s, i) => {
          const active = isCurrent(s)
          const entry = entries[i]
          return (
            <li key={s.position}>
              <button
                type="button"
                onClick={() => (active ? usePlayer.getState().togglePlay() : play(i))}
                aria-current={active ? 'true' : undefined}
                className="flex min-h-12 w-full items-center gap-3 rounded-lg px-2 py-1.5 text-left outline-none hover:bg-accent/60 focus-visible:ring-2 focus-visible:ring-ring/50"
              >
                <span className="grid w-6 shrink-0 place-items-center">
                  {active ? (
                    <PlayingIndicator playing={playing} />
                  ) : (
                    <span className="tnum text-[13px] text-muted-foreground">{s.position}</span>
                  )}
                </span>
                <span className="min-w-0 flex-1">
                  <span className={cn('block truncate text-[15px] leading-snug', active && 'text-primary')}>{entry.title}</span>
                  <span className="tnum block truncate text-[13px] leading-snug text-muted-foreground">
                    {[s.artist, formatDuration(s.startMs / 1000)].filter(Boolean).join(' · ')}
                  </span>
                </span>
                <span className="tnum shrink-0 text-[13px] text-muted-foreground">{formatDuration(entry.duration)}</span>
              </button>
            </li>
          )
        })}
      </ol>
    </div>
  )
}
