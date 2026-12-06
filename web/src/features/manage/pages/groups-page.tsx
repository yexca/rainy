import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Pencil, Plus, Search, Trash2, UsersRound } from 'lucide-react'
import { Fragment, useDeferredValue, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { CoverArt } from '@/components/cover-art'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { Page } from '@/components/page'
import { PageHeader } from '@/components/page-header'
import { ResponsiveDialog } from '@/components/responsive-dialog'
import { PageLoader, Spinner } from '@/components/spinner'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from '@/components/ui/command'
import { Input } from '@/components/ui/input'
import { ArtistMembersDialog, type ArtistMembersTarget } from '@/features/library/components/artist-members-dialog'
import { useAuth } from '@/hooks/use-auth'
import { useImeValue } from '@/hooks/use-ime-value'
import { useIsMobile } from '@/hooks/use-media-query'
import { TOOLS_SECTION } from '@/layouts/nav'
import { SectionTabs } from '@/layouts/section-tabs'
import { settingsQuery } from '@/lib/admin-queries'
import { api } from '@/lib/api/endpoints'
import type { ArtistGroup, ArtistMember } from '@/lib/api/types'
import { toastError } from '@/lib/batch'
import { queryKeys } from '@/lib/query-keys'
import { cn } from '@/lib/utils'

import { manageKeys } from '../queries'

/** Library tools › Groups: every group with a member list, to review and edit them in one place. */
export default function GroupsPage() {
  const { t } = useTranslation('manage')
  const isMobile = useIsMobile()
  const queryClient = useQueryClient()
  const [search, setSearch] = useState('')
  const searchIme = useImeValue(search, setSearch)
  const q = useDeferredValue(search.trim().toLowerCase())
  const [adding, setAdding] = useState(false)
  const [editing, setEditing] = useState<ArtistMembersTarget | null>(null)
  const [removing, setRemoving] = useState<ArtistGroup | null>(null)

  const groups = useQuery({ queryKey: manageKeys.artistGroups, queryFn: ({ signal }) => api.manage.artistGroups({ signal }) })
  const list = useMemo(() => groups.data ?? [], [groups.data])
  const shown = useMemo(
    () =>
      q === ''
        ? list
        : list.filter((group) => [group, ...group.members].some((artist) => artist.name.toLowerCase().includes(q))),
    [list, q],
  )

  const refresh = () => {
    void queryClient.invalidateQueries({ queryKey: manageKeys.artistGroups })
    void queryClient.invalidateQueries({ queryKey: queryKeys.artists })
  }

  const remove = useMutation({
    mutationFn: (group: ArtistGroup) => api.manage.deleteArtistMembers(group.id),
    onSuccess: (_, group) => {
      toast.success(t('groups.removed', { name: group.name }))
      refresh()
    },
    onError: toastError,
  })

  return (
    <Page centered>
      <PageHeader
        title={t('groups.title')}
        subtitle={list.length > 0 ? t('groups.count', { count: list.length, formatted: list.length }) : undefined}
        back={isMobile ? '/manage' : undefined}
        actions={
          <Button onClick={() => setAdding(true)}>
            <Plus />
            {t('groups.add')}
          </Button>
        }
      >
        <SectionTabs section={TOOLS_SECTION} />
      </PageHeader>

      {groups.isPending ? (
        <PageLoader />
      ) : groups.isError ? (
        <ErrorState error={groups.error} onRetry={() => void groups.refetch()} retrying={groups.isFetching} />
      ) : list.length === 0 ? (
        <EmptyState icon={UsersRound} title={t('groups.emptyTitle')} description={t('groups.emptyDescription')} />
      ) : (
        <div className="grid gap-3">
          <div className="relative sm:max-w-xs">
            <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" aria-hidden />
            <Input
              type="search"
              value={searchIme.value}
              onChange={(event) => searchIme.change(event.target.value, event.nativeEvent)}
              {...searchIme.handlers}
              placeholder={t('groups.search')}
              aria-label={t('groups.search')}
              className="pl-9"
              autoComplete="off"
              spellCheck={false}
            />
          </div>
          {shown.length === 0 ? (
            <EmptyState size="compact" icon={Search} title={t('groups.noMatches')} />
          ) : (
            <ul className="grid" aria-label={t('groups.title')}>
              {shown.map((group) => (
                <GroupRow
                  key={group.id}
                  group={group}
                  onEdit={() => setEditing(group)}
                  onRemove={() => setRemoving(group)}
                />
              ))}
            </ul>
          )}
        </div>
      )}

      <KeptWholeNames />

      <AddGroupDialog
        open={adding}
        onOpenChange={setAdding}
        onPick={(artist) => {
          setAdding(false)
          setEditing(list.find((group) => group.id === artist.id) ?? { ...artist, members: [] })
        }}
      />
      {editing ? (
        <ArtistMembersDialog
          open
          onOpenChange={(open) => {
            if (!open) setEditing(null)
          }}
          artist={editing}
          onSaved={refresh}
        />
      ) : null}
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => {
          if (!open) setRemoving(null)
        }}
        title={t('groups.removeTitle', { name: removing?.name ?? '' })}
        description={t('groups.removeDescription')}
        confirmLabel={t('groups.remove')}
        destructive
        onConfirm={() => (removing ? remove.mutateAsync(removing) : undefined)}
      />
    </Page>
  )
}

function GroupRow({ group, onEdit, onRemove }: { group: ArtistGroup; onEdit: () => void; onRemove: () => void }) {
  const { t } = useTranslation('manage')
  return (
    <li className="hairline-b flex items-center gap-3 py-3">
      <CoverArt coverArt={group.hasPage ? group.coverArt : null} size={48} shape="circle" alt={group.name} />
      <div className="grid min-w-0 flex-1 gap-0.5">
        <div className="flex min-w-0 items-center gap-2">
          <ArtistName artist={group} className="truncate font-medium" />
          {group.hasPage ? null : (
            <Badge variant="secondary" className="shrink-0">
              {t('groups.noSongs')}
            </Badge>
          )}
        </div>
        <p className="line-clamp-2 text-sm text-muted-foreground">
          {group.members.map((member, i) => (
            <Fragment key={member.id}>
              {i > 0 ? ', ' : null}
              <ArtistName artist={member} />
            </Fragment>
          ))}
        </p>
      </div>
      {group.hasPage ? (
        <Button
          variant="ghost"
          size="icon"
          className="size-11 shrink-0 md:size-9"
          onClick={onEdit}
          aria-label={t('groups.edit', { name: group.name })}
          title={t('groups.edit', { name: group.name })}
        >
          <Pencil />
        </Button>
      ) : null}
      <Button
        variant="ghost"
        size="icon"
        className="size-11 shrink-0 text-muted-foreground hover:text-destructive md:size-9"
        onClick={onRemove}
        aria-label={t('groups.removeLabel', { name: group.name })}
        title={t('groups.removeLabel', { name: group.name })}
      >
        <Trash2 />
      </Button>
    </li>
  )
}

/** An artist's page link, or its name alone when it has no songs the user can see. */
function ArtistName({ artist, className }: { artist: ArtistMember; className?: string }) {
  if (!artist.hasPage) return <span className={className}>{artist.name}</span>
  return (
    <Link
      to={`/artists/${encodeURIComponent(artist.id)}`}
      className={cn(
        'rounded-sm underline-offset-4 outline-none hover:underline focus-visible:ring-[3px] focus-visible:ring-ring/50',
        className,
      )}
    >
      {artist.name}
    </Link>
  )
}

/**
 * Pick the artist that is the group; its members are edited next. The search list sits in the
 * dialog itself (a popover would fall outside the phone sheet and close it).
 */
function AddGroupDialog({
  open,
  onOpenChange,
  onPick,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  onPick: (artist: { id: string; name: string }) => void
}) {
  const { t } = useTranslation('manage')
  return (
    <ResponsiveDialog open={open} onOpenChange={onOpenChange} title={t('groups.add')} description={t('groups.addDescription')} size="sm">
      {open ? <ArtistPicker onPick={onPick} /> : null}
    </ResponsiveDialog>
  )
}

function ArtistPicker({ onPick }: { onPick: (artist: { id: string; name: string }) => void }) {
  const { t } = useTranslation('manage')
  const [search, setSearch] = useState('')
  const searchIme = useImeValue(search, setSearch)
  const q = useDeferredValue(search.trim())
  const artists = useQuery({
    queryKey: ['artists', 'picker', q],
    staleTime: 60_000,
    queryFn: ({ signal }) => api.artists.list({ q: q || undefined, sort: 'name', limit: 30, all: true }, { signal }),
  })

  return (
    <Command shouldFilter={false} className="rounded-md border">
      <CommandInput
        value={searchIme.value}
        onValueChange={(next) => searchIme.change(next)}
        {...searchIme.handlers}
        placeholder={t('groups.pickArtist')}
        aria-label={t('groups.pickArtist')}
        autoFocus
      />
      <CommandList className="max-h-72">
        {artists.isPending ? (
          <div className="flex justify-center py-6">
            <Spinner size="sm" />
          </div>
        ) : (
          <CommandEmpty>{t('filters.noResults')}</CommandEmpty>
        )}
        <CommandGroup>
          {(artists.data?.items ?? []).map((artist) => (
            <CommandItem
              key={artist.id}
              value={artist.id}
              onSelect={() => onPick({ id: artist.id, name: artist.name })}
              className="min-h-11 md:min-h-9"
            >
              <CoverArt coverArt={artist.coverArt} size={28} shape="circle" flat />
              <span className="min-w-0 flex-1 truncate">{artist.name}</span>
            </CommandItem>
          ))}
        </CommandGroup>
      </CommandList>
    </Command>
  )
}

/** Administrators also see the names artist separators never split, which groups often need. */
function KeptWholeNames() {
  const { t } = useTranslation('manage')
  const { isAdmin } = useAuth()
  const settings = useQuery({ ...settingsQuery, enabled: isAdmin })
  if (!isAdmin || !settings.data) return null
  const names = settings.data.artistSplitExceptions
    .split('\n')
    .map((name) => name.trim())
    .filter(Boolean)

  return (
    <section className="mt-10 grid gap-3" aria-labelledby="kept-whole-heading">
      <div className="flex items-center justify-between gap-3">
        <h2 id="kept-whole-heading" className="text-base font-semibold">
          {t('groups.keptWhole')}
        </h2>
        <Button asChild variant="ghost" size="sm">
          <Link to="/admin/settings">
            <Pencil />
            {t('groups.editKeptWhole')}
          </Link>
        </Button>
      </div>
      {names.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t('groups.keptWholeEmpty')}</p>
      ) : (
        <ul className="flex flex-wrap gap-2" aria-labelledby="kept-whole-heading">
          {names.map((name) => (
            <li key={name}>
              <Badge variant="secondary" className="text-sm font-normal">
                {name}
              </Badge>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
