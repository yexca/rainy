import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Contact, Pencil, Plus, Search, Trash2 } from 'lucide-react'
import { useDeferredValue, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { ArtistNamesDialog, type ArtistNamesTarget } from '@/components/artist-names-dialog'
import { CoverArt } from '@/components/cover-art'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { Page } from '@/components/page'
import { PageHeader } from '@/components/page-header'
import { ResponsiveDialog } from '@/components/responsive-dialog'
import { PageLoader } from '@/components/spinner'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useImeValue } from '@/hooks/use-ime-value'
import { MAINTENANCE_SECTION } from '@/layouts/nav'
import { SectionTabs } from '@/layouts/section-tabs'
import { useSectionHeader } from '@/layouts/use-section-header'
import { api } from '@/lib/api/endpoints'
import type { MergedArtist } from '@/lib/api/types'
import { toastError } from '@/lib/batch'

import { ArtistPicker } from '../components/artist-picker'
import { invalidateLibrary, manageKeys } from '../queries'

/** Maintenance › Names: every artist with other names merged into it, to review, edit and split them in one place. */
export default function NamesPage() {
  const { t } = useTranslation('manage')
  const header = useSectionHeader(MAINTENANCE_SECTION)
  const queryClient = useQueryClient()
  const [search, setSearch] = useState('')
  const searchIme = useImeValue(search, setSearch)
  const q = useDeferredValue(search.trim().toLowerCase())
  const [adding, setAdding] = useState(false)
  const [editing, setEditing] = useState<ArtistNamesTarget | null>(null)
  const [splitting, setSplitting] = useState<MergedArtist | null>(null)

  const merged = useQuery({ queryKey: manageKeys.mergedArtists, queryFn: ({ signal }) => api.manage.mergedArtists({ signal }) })
  const list = useMemo(() => merged.data ?? [], [merged.data])
  const shown = useMemo(
    () =>
      q === ''
        ? list
        : list.filter((artist) => [artist.names.name, ...artist.names.aliases].some((name) => name.toLowerCase().includes(q))),
    [list, q],
  )

  // Songs, albums and artists all move: refresh every library view (this list included).
  const refresh = () => void invalidateLibrary(queryClient)

  const split = useMutation({
    mutationFn: (artist: MergedArtist) => api.manage.deleteArtistAliases(artist.id),
    onSuccess: (_, artist) => {
      toast.success(t('names.split', { name: artist.name }))
      refresh()
    },
    onError: toastError,
  })

  return (
    <Page centered>
      <PageHeader
        {...header}
        subtitle={list.length > 0 ? t('names.count', { count: list.length, formatted: list.length }) : undefined}
        actions={
          <Button onClick={() => setAdding(true)}>
            <Plus />
            {t('names.add')}
          </Button>
        }
      >
        <SectionTabs section={MAINTENANCE_SECTION} />
      </PageHeader>

      {merged.isPending ? (
        <PageLoader />
      ) : merged.isError ? (
        <ErrorState error={merged.error} onRetry={() => void merged.refetch()} retrying={merged.isFetching} />
      ) : list.length === 0 ? (
        <EmptyState icon={Contact} title={t('names.emptyTitle')} description={t('names.emptyDescription')} />
      ) : (
        <div className="grid gap-3">
          <div className="relative sm:max-w-xs">
            <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" aria-hidden />
            <Input
              type="search"
              value={searchIme.value}
              onChange={(event) => searchIme.change(event.target.value, event.nativeEvent)}
              {...searchIme.handlers}
              placeholder={t('names.search')}
              aria-label={t('names.search')}
              className="pl-9"
              autoComplete="off"
              spellCheck={false}
            />
          </div>
          {shown.length === 0 ? (
            <EmptyState size="compact" icon={Search} title={t('names.noMatches')} />
          ) : (
            <ul className="grid" aria-label={t('names.title')}>
              {shown.map((artist) => (
                <MergedRow
                  key={artist.id}
                  artist={artist}
                  onEdit={() => setEditing(artist)}
                  onSplit={() => setSplitting(artist)}
                />
              ))}
            </ul>
          )}
        </div>
      )}

      <ResponsiveDialog
        open={adding}
        onOpenChange={setAdding}
        title={t('names.add')}
        description={t('names.addDescription')}
        size="sm"
      >
        {adding ? (
          <ArtistPicker
            placeholder={t('groups.pickArtist')}
            onPick={(picked) => {
              setAdding(false)
              setEditing(list.find((artist) => artist.id === picked.id) ?? { ...picked, names: null })
            }}
          />
        ) : null}
      </ResponsiveDialog>
      {editing ? (
        <ArtistNamesDialog
          open
          onOpenChange={(open) => {
            if (!open) setEditing(null)
          }}
          artist={editing}
          onSaved={refresh}
        />
      ) : null}
      <ConfirmDialog
        open={splitting !== null}
        onOpenChange={(open) => {
          if (!open) setSplitting(null)
        }}
        title={t('names.splitTitle', { name: splitting?.name ?? '' })}
        description={t('names.splitDescription')}
        confirmLabel={t('names.splitConfirm')}
        destructive
        onConfirm={() => (splitting ? split.mutateAsync(splitting) : undefined)}
      />
    </Page>
  )
}

function MergedRow({ artist, onEdit, onSplit }: { artist: MergedArtist; onEdit: () => void; onSplit: () => void }) {
  const { t } = useTranslation('manage')
  const others = [artist.names.name, ...artist.names.aliases].filter((name) => name !== artist.name)
  return (
    <li className="hairline-b flex items-center gap-3 py-3">
      <CoverArt coverArt={artist.hasPage ? artist.coverArt : null} size={48} shape="circle" alt={artist.name} />
      <div className="grid min-w-0 flex-1 gap-0.5">
        <div className="flex min-w-0 items-center gap-2">
          {artist.hasPage ? (
            <Link
              to={`/artists/${encodeURIComponent(artist.id)}`}
              className="truncate rounded-sm font-medium underline-offset-4 outline-none hover:underline focus-visible:ring-[3px] focus-visible:ring-ring/50"
            >
              {artist.name}
            </Link>
          ) : (
            <span className="truncate font-medium">{artist.name}</span>
          )}
          {artist.hasPage ? null : (
            <Badge variant="secondary" className="shrink-0">
              {t('groups.noSongs')}
            </Badge>
          )}
        </div>
        <p className="line-clamp-2 text-sm text-muted-foreground">{others.join(' · ')}</p>
      </div>
      {artist.hasPage ? (
        <Button
          variant="ghost"
          size="icon"
          className="size-11 shrink-0 md:size-9"
          onClick={onEdit}
          aria-label={t('names.edit', { name: artist.name })}
          title={t('names.edit', { name: artist.name })}
        >
          <Pencil />
        </Button>
      ) : null}
      <Button
        variant="ghost"
        size="icon"
        className="size-11 shrink-0 text-muted-foreground hover:text-destructive md:size-9"
        onClick={onSplit}
        aria-label={t('names.splitLabel', { name: artist.name })}
        title={t('names.splitLabel', { name: artist.name })}
      >
        <Trash2 />
      </Button>
    </li>
  )
}
