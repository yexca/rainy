import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Loader2, Search } from 'lucide-react'
import { useId, useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { api } from '@/lib/api/endpoints'
import type { Artist, ArtistMember, GroupCandidate } from '@/lib/api/types'
import { errorMessage } from '@/lib/errors'
import { queryKeys } from '@/lib/query-keys'

import { ResponsiveDialog } from './responsive-dialog'

/** The group whose members are edited: an artist with songs, with its current members. */
export type ArtistMembersTarget = Pick<Artist, 'id' | 'name'> & { members: readonly Pick<ArtistMember, 'name'>[] }

export interface ArtistMembersDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  artist: ArtistMembersTarget
  /** After the members are saved (the dialog has closed). */
  onSaved?: () => void
}

/**
 * Edit a group's members: one artist name per line, in order (managers). A cross-feature
 * contract (docs/architecture/contract.md §9.2): Library tools › Groups opens it too.
 */
export function ArtistMembersDialog({ open, onOpenChange, artist, onSaved }: ArtistMembersDialogProps) {
  const { t } = useTranslation()
  return (
    <ResponsiveDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('library:artist.membersDialog.title', { name: artist.name })}
      description={t('library:artist.membersDialog.description', { name: artist.name })}
    >
      {open ? (
        <MembersForm
          artist={artist}
          onDone={() => onOpenChange(false)}
          onSaved={() => {
            onOpenChange(false)
            onSaved?.()
          }}
        />
      ) : null}
    </ResponsiveDialog>
  )
}

function MembersForm({
  artist,
  onDone,
  onSaved,
}: {
  artist: ArtistMembersTarget
  onDone: () => void
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const id = useId()
  const [text, setText] = useState(() => artist.members.map((member) => member.name).join('\n'))
  // MusicBrainz suggestions are offered only while an administrator allows online lookups, and
  // looked up only when the manager asks.
  const online = useQuery({
    // The tag editor's online dialog shares this key.
    queryKey: ['manage', 'metadata', 'status'],
    queryFn: ({ signal }) => api.manage.metadata.status({ signal }),
    staleTime: 0,
  })
  const lookup = useMutation({
    mutationFn: () => api.manage.artistMembersMusicBrainz(artist.id),
    onError: (error) => toast.error(errorMessage(error, t)),
  })

  const save = useMutation({
    mutationFn: () =>
      api.manage.setArtistMembers(
        artist.id,
        text.split('\n').map((name) => name.trim()).filter(Boolean),
      ),
    onSuccess: () => {
      toast.success(t('library:toast.membersSaved'))
      // The group's page and every member's page show the link.
      void queryClient.invalidateQueries({ queryKey: queryKeys.artists })
      onSaved()
    },
    onError: (error) => toast.error(errorMessage(error, t)),
  })

  const onSubmit = (event: FormEvent) => {
    event.preventDefault()
    if (!save.isPending) save.mutate()
  }

  return (
    <form onSubmit={onSubmit} className="flex flex-col gap-5" noValidate>
      <div className="grid gap-2">
        <Label htmlFor={`${id}-members`}>{t('library:artist.membersDialog.label')}</Label>
        <Textarea
          id={`${id}-members`}
          value={text}
          rows={5}
          autoFocus
          autoComplete="off"
          spellCheck={false}
          onChange={(event) => setText(event.target.value)}
          className="max-h-64 text-base md:text-sm"
        />
      </div>
      {online.data?.enabled ? (
        <div className="grid gap-3">
          <Button
            type="button"
            variant="outline"
            onClick={() => lookup.mutate()}
            disabled={lookup.isPending}
            className="h-11 justify-self-start md:h-9"
          >
            {lookup.isPending ? <Loader2 className="animate-spin" aria-hidden /> : <Search aria-hidden />}
            {t('library:artist.membersDialog.findOnMusicBrainz')}
          </Button>
          {lookup.data ? (
            lookup.data.candidates.length === 0 ? (
              <p className="text-sm text-muted-foreground">{t('library:artist.membersDialog.noMatch', { name: artist.name })}</p>
            ) : (
              <ul className="grid gap-2" aria-label={t('library:artist.membersDialog.suggestions')}>
                {lookup.data.candidates.map((candidate) => (
                  <Candidate key={candidate.mbid} candidate={candidate} onUse={(names) => setText(names.join('\n'))} />
                ))}
              </ul>
            )
          ) : null}
        </div>
      ) : null}
      <div className="flex flex-col-reverse gap-2 pb-1 sm:flex-row sm:justify-end">
        <Button type="button" variant="outline" onClick={onDone} className="h-11 md:h-9">
          {t('common:actions.cancel')}
        </Button>
        <Button type="submit" disabled={save.isPending} className="h-11 md:h-9">
          {save.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
          {t('common:actions.save')}
        </Button>
      </div>
    </form>
  )
}

/** One MusicBrainz group that matches the artist, with buttons that fill the list in. */
function Candidate({ candidate, onUse }: { candidate: GroupCandidate; onUse: (names: string[]) => void }) {
  const { t } = useTranslation()
  const current = candidate.members.filter((member) => !member.former).map((member) => member.name)
  const former = candidate.members.filter((member) => member.former).map((member) => member.name)
  const meta = [candidate.disambiguation, candidate.country, candidate.type].filter(Boolean).join(' · ')

  return (
    <li className="grid gap-2 rounded-md border p-3 text-sm">
      <div className="min-w-0">
        <p className="truncate font-medium">{candidate.name}</p>
        {meta ? <p className="truncate text-muted-foreground">{meta}</p> : null}
      </div>
      {candidate.members.length === 0 ? (
        <p className="text-muted-foreground">{t('library:artist.membersDialog.noMembers')}</p>
      ) : (
        <>
          {current.length > 0 ? <p className="break-words">{current.join(', ')}</p> : null}
          {former.length > 0 ? (
            <p className="break-words text-muted-foreground">
              {t('library:artist.membersDialog.former', { names: former.join(', ') })}
            </p>
          ) : null}
          <div className="flex flex-wrap gap-2">
            {current.length > 0 ? (
              <Button type="button" variant="secondary" onClick={() => onUse(current)} className="h-11 md:h-8">
                {t('library:artist.membersDialog.useCurrent')}
              </Button>
            ) : null}
            {former.length > 0 ? (
              <Button type="button" variant="ghost" onClick={() => onUse([...current, ...former])} className="h-11 md:h-8">
                {t('library:artist.membersDialog.useAll')}
              </Button>
            ) : null}
          </div>
        </>
      )}
    </li>
  )
}
