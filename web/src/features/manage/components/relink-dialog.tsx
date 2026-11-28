import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { ResponsiveDialog } from '@/components/responsive-dialog'
import { PageLoader, Spinner } from '@/components/spinner'
import { Button } from '@/components/ui/button'
import { api } from '@/lib/api/endpoints'
import type { Track } from '@/lib/api/types'
import { toastError } from '@/lib/batch'
import { formatDuration } from '@/lib/format'
import { cn } from '@/lib/utils'

import { invalidateLibrary, manageKeys } from '../queries'

export interface RelinkDialogProps {
  /** The missing track; `null` closes the dialog. */
  track: Track | null
  onOpenChange: (open: boolean) => void
}

/** Picks the file a missing track takes over: the track keeps its id, favorites, plays and playlist entries. */
export function RelinkDialog({ track, onOpenChange }: RelinkDialogProps) {
  const { t } = useTranslation('manage')
  return (
    <ResponsiveDialog
      open={track !== null}
      onOpenChange={onOpenChange}
      title={t('relink.title', { title: track?.title ?? '' })}
      description={t('relink.description')}
    >
      {track ? <RelinkForm key={track.id} track={track} onClose={() => onOpenChange(false)} /> : null}
    </ResponsiveDialog>
  )
}

function RelinkForm({ track, onClose }: { track: Track; onClose: () => void }) {
  const { t } = useTranslation('manage')
  const queryClient = useQueryClient()
  const candidates = useQuery({
    queryKey: manageKeys.relinkCandidates(track.id),
    queryFn: ({ signal }) => api.manage.relinkCandidates(track.id, { signal }),
  })
  const list = candidates.data ?? []
  const [chosen, setChosen] = useState<string | null>(null)
  const selected = chosen ?? list[0]?.track.id ?? null

  const relink = useMutation({
    mutationFn: (fileTrackId: string) => api.manage.relink(track.id, fileTrackId),
    onSuccess: (kept) => {
      toast.success(t('relink.done', { title: kept.title }))
      void invalidateLibrary(queryClient)
      onClose()
    },
    onError: toastError,
  })

  if (candidates.isPending) return <PageLoader className="min-h-32" />
  if (candidates.isError) return <ErrorState error={candidates.error} onRetry={() => void candidates.refetch()} size="compact" />

  return (
    <div className="grid gap-4">
      <p className="truncate font-mono text-xs text-muted-foreground" title={track.path}>
        {track.path}
      </p>
      {list.length === 0 ? (
        <EmptyState icon={Link2} size="compact" title={t('relink.none')} description={t('relink.noneDescription')} />
      ) : (
        <div role="radiogroup" aria-label={t('relink.candidates')} className="grid gap-2">
          {list.map(({ track: c, libraryName, sameAlbum }) => {
            const checked = c.id === selected
            return (
              <button
                key={c.id}
                type="button"
                role="radio"
                aria-checked={checked}
                onClick={() => setChosen(c.id)}
                className={cn(
                  'grid min-h-14 gap-0.5 rounded-lg border px-3 py-2 text-left transition-colors hover:bg-accent/40 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none',
                  checked && 'border-primary bg-primary/5',
                )}
              >
                <span className="truncate text-sm font-medium">
                  {c.title}
                  {c.artist ? <span className="font-normal text-muted-foreground"> — {c.artist}</span> : null}
                </span>
                <span className="truncate text-xs text-muted-foreground">
                  {c.album} · {sameAlbum ? t('relink.sameAlbum') : t('relink.sameArtist')}
                </span>
                <span className="truncate font-mono text-[11px] text-muted-foreground" title={c.path}>
                  {libraryName} · {c.path}
                </span>
                <span className="tnum text-[11px] text-muted-foreground">
                  {c.suffix.toUpperCase()} · {formatDuration(c.duration)}
                </span>
              </button>
            )
          })}
        </div>
      )}
      <div className="flex flex-col-reverse gap-2 pt-1 sm:flex-row sm:justify-end [&_button]:max-sm:h-11">
        <Button type="button" variant="outline" onClick={onClose} disabled={relink.isPending}>
          {t('common:actions.cancel')}
        </Button>
        <Button type="button" disabled={!selected || relink.isPending} onClick={() => selected && relink.mutate(selected)}>
          {relink.isPending ? <Spinner size="sm" /> : <Link2 />}
          {t('relink.confirm')}
        </Button>
      </div>
    </div>
  )
}
