import { useQuery } from '@tanstack/react-query'
import { MicVocal } from 'lucide-react'
import { useCallback, useEffect, useMemo, useState, type CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate, useParams, useSearchParams } from 'react-router'

import { ArtistNamesDialog } from '@/components/artist-names-dialog'
import { Page } from '@/components/page'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { usePlayer } from '@/features/player/store'
import { useIsDesktop } from '@/hooks/use-media-query'
import type { ArtistDetail, ArtistMember, Track } from '@/lib/api/types'
import { cn } from '@/lib/utils'

import { AlbumCard } from '../components/album-card'
import { ArtistCard } from '../components/artist-card'
import { ArtistMembersDialog } from '../components/artist-members-dialog'
import { CardGrid } from '../components/card-grid'
import { ArtistActionsMenu } from '../components/collection-actions'
import { ArtworkBackdrop, CollectionHero, CollectionHeroSkeleton } from '../components/collection-hero'
import { DetailNavBar } from '../components/detail-nav-bar'
import { HorizontalShelf } from '../components/horizontal-shelf'
import { PlayShuffleButtons } from '../components/play-shuffle-buttons'
import { QueryError } from '../components/query-error'
import { SectionHeader } from '../components/section-header'
import { SectionPills } from '../components/section-pills'
import { SongRow } from '../components/song-shelf'
import { StarButton } from '../components/star-button'
import { TrackList, TrackListSkeleton } from '../components/track-list'
import { artistReleases, matchesRelease, resolveReleaseFilter, type ReleaseFilter } from '../lib/artist-releases'
import { usePlayCollection } from '../lib/play'
import { artistQuery, similarArtistsQuery } from '../lib/queries'
import { useCoverTheme } from '../lib/use-cover-theme'

/** Top songs shown before "Show all" on phones and tablets. */
const TOP_COLLAPSED = 5

export default function ArtistPage() {
  const { t } = useTranslation('library')
  const { id = '' } = useParams()
  const isDesktop = useIsDesktop()
  const query = useQuery(artistQuery(id))
  const artist = query.data
  const [titleEl, setTitleEl] = useState<HTMLHeadingElement | null>(null)
  const coverTheme = useCoverTheme(artist?.coverArt, query.isPending)
  const navigate = useNavigate()
  // The id of a merged name answers with the artist it is merged into: show that artist's own address.
  useEffect(() => {
    if (artist && artist.id !== id) void navigate(`/artists/${encodeURIComponent(artist.id)}`, { replace: true })
  }, [artist, id, navigate])

  return (
    // Like album pages, the app takes on the artwork's colours in immersive mode.
    <Page {...coverTheme}>
      <div className="relative isolate">
        {artist ? (
          <ArtworkBackdrop key={artist.coverArt} coverArt={artist.coverArt} phoneHeight="30rem" className="bleed-x h-[24rem]" />
        ) : null}
        <DetailNavBar title={artist?.name ?? ''} watch={titleEl} parent="/artists" />
        {query.isPending ? (
          <>
            <CollectionHeroSkeleton shape="circle" />
            {isDesktop ? <TopSongsGridSkeleton /> : <TrackListSkeleton rows={5} />}
          </>
        ) : query.isError ? (
          <QueryError
            error={query.error}
            onRetry={() => void query.refetch()}
            retrying={query.isFetching}
            notFound={{
              icon: MicVocal,
              title: t('artist.notFound'),
              backTo: '/artists',
              backLabel: t('artist.backToArtists'),
            }}
          />
        ) : (
          <ArtistContent artist={query.data} titleRef={setTitleEl} />
        )}
      </div>
    </Page>
  )
}

function ArtistContent({
  artist,
  titleRef,
}: {
  artist: ArtistDetail
  titleRef: (el: HTMLHeadingElement | null) => void
}) {
  const { t } = useTranslation('library')
  const play = usePlayCollection()
  const isDesktop = useIsDesktop()
  const [expanded, setExpanded] = useState(false)
  const [membersOpen, setMembersOpen] = useState(false)
  const [namesOpen, setNamesOpen] = useState(false)
  const otherNames = artist.names
    ? [artist.names.name, ...artist.names.aliases].filter((name) => name !== artist.name)
    : []
  const top = artist.topTracks
  const shownTop = expanded ? top : top.slice(0, TOP_COLLAPSED)
  const releases = artist.albums.length > 0 || artist.appearsOn.length > 0 || artist.groupAlbums.length > 0
  const groups = artist.members.length > 0 || artist.memberOf.length > 0
  // The counts cover music only; an artist known only from programs counts its shows instead.
  const meta = [
    artist.albumCount > 0 ? t('common:count.albums', { count: artist.albumCount }) : '',
    artist.songCount > 0 || artist.programs.length === 0 ? t('common:count.songs', { count: artist.songCount }) : '',
    artist.songCount === 0 && artist.programs.length > 0 ? t('programs.count', { count: artist.programs.length }) : '',
  ]
    .filter(Boolean)
    .join(' · ')

  return (
    <>
      <CollectionHero
        coverArt={artist.coverArt}
        shape="circle"
        icon={MicVocal}
        kind={t('artist.kind')}
        title={artist.name}
        titleRef={titleRef}
        meta={meta}
        description={otherNames.length > 0 ? t('artist.alsoKnownAs', { names: otherNames.join(' · ') }) : undefined}
        playButtons={(layout) => (
          <PlayShuffleButtons
            layout={layout}
            // Program episodes are not played with the artist's songs.
            disabled={top.length === 0}
            onPlay={() => play({ kind: 'artist', id: artist.id, name: artist.name }, 'play')}
            onShuffle={() => play({ kind: 'artist', id: artist.id, name: artist.name }, 'shuffle')}
          />
        )}
        leading={<StarButton type="artist" item={artist} />}
        trailing={
          <ArtistActionsMenu
            artist={artist}
            onEditMembers={() => setMembersOpen(true)}
            onEditNames={() => setNamesOpen(true)}
            className="md:size-9"
          />
        }
      />

      {top.length > 0 ? (
        <section className="mt-2">
          <SectionHeader
            title={t('artist.topSongs')}
            actions={
              !isDesktop && top.length > TOP_COLLAPSED ? (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setExpanded((v) => !v)}
                  className="text-primary hover:bg-primary/10 hover:text-primary"
                >
                  {expanded ? t('actions.showLess') : t('actions.showAll', { count: top.length })}
                </Button>
              ) : null
            }
          />
          {isDesktop ? (
            <TopSongsGrid tracks={top} />
          ) : (
            <TrackList
              tracks={shownTop}
              showHeader={false}
              hideArtist
              onPlay={(index) => usePlayer.getState().playTracks(top, index)}
            />
          )}
        </section>
      ) : null}

      <Releases artist={artist} />

      <MemberSection title={t('artist.members')} artists={artist.members} first={!releases && top.length === 0} />
      <MemberSection
        title={t('artist.memberOf')}
        artists={artist.memberOf}
        first={!releases && top.length === 0 && artist.members.length === 0}
      />

      {artist.programs.length > 0 ? (
        <section className={releases || top.length > 0 || groups ? 'mt-10' : 'mt-2'}>
          <SectionHeader title={t('artist.programs')} />
          <CardGrid>
            {artist.programs.map((show) => (
              <AlbumCard key={show.id} album={show} subtitle="year" />
            ))}
          </CardGrid>
        </section>
      ) : null}

      <SimilarArtists id={artist.id} />

      <ArtistMembersDialog open={membersOpen} onOpenChange={setMembersOpen} artist={artist} />
      <ArtistNamesDialog open={namesOpen} onOpenChange={setNamesOpen} artist={artist} />
    </>
  )
}

/** A group's members or a member's groups; an artist without songs the user can see is not a link. */
function MemberSection({ title, artists, first }: { title: string; artists: ArtistMember[]; first: boolean }) {
  if (artists.length === 0) return null
  return (
    <section className={first ? 'mt-2' : 'mt-10'}>
      <SectionHeader title={title} />
      <CardGrid density="artists">
        {artists.map((member) => (
          <ArtistCard key={member.id} artist={member} linked={member.hasPage} showCount={member.hasPage} />
        ))}
      </CardGrid>
    </section>
  )
}

/** Loaded apart from the page, at its end; nothing without similar artists (or when they fail to load). */
function SimilarArtists({ id }: { id: string }) {
  const { t } = useTranslation('library')
  const { data } = useQuery(similarArtistsQuery(id))
  if (!data || data.length === 0) return null
  return (
    <HorizontalShelf title={t('artist.similar')} itemSize="sm">
      {data.map((artist) => (
        <ArtistCard key={artist.id} artist={artist} />
      ))}
    </HorizontalShelf>
  )
}

const RELEASE_LABEL_KEYS: Record<ReleaseFilter, string> = {
  all: 'artist.releases.all',
  albums: 'artist.releases.albums',
  groups: 'artist.releases.groups',
  appearsOn: 'artist.releases.appearsOn',
  compilations: 'artist.releases.compilations',
}

/**
 * The artist's albums, its groups' albums and the ones it appears on in one grid, newest first, filtered by pills
 * (own albums by default). The filter is kept in `?releases=` so going back restores it.
 */
function Releases({ artist }: { artist: ArtistDetail }) {
  const { t } = useTranslation('library')
  const [searchParams, setSearchParams] = useSearchParams()
  const { all, filters } = useMemo(
    () => artistReleases(artist.albums, artist.appearsOn, artist.groupAlbums),
    [artist.albums, artist.appearsOn, artist.groupAlbums],
  )
  const active = resolveReleaseFilter(searchParams.get('releases'), filters)
  if (!active) return null

  const select = (filter: ReleaseFilter) =>
    setSearchParams(
      (params) => {
        const next = new URLSearchParams(params)
        next.set('releases', filter)
        return next
      },
      { replace: true, preventScrollReset: true },
    )
  const shown = all.filter((release) => matchesRelease(active, release))

  return (
    <section className="mt-10">
      <SectionHeader
        title={filters.length > 1 ? t('artist.releases.title') : t(RELEASE_LABEL_KEYS[active])}
        tabs={
          filters.length > 1 ? (
            <SectionPills
              value={active}
              options={filters.map((filter) => ({ value: filter, label: t(RELEASE_LABEL_KEYS[filter]) }))}
              onChange={select}
              label={t('artist.releases.title')}
            />
          ) : undefined
        }
      />
      <CardGrid>
        {shown.map(({ album, source }) => (
          <AlbumCard key={album.id} album={album} subtitle={source === 'own' ? 'year' : 'artistYear'} />
        ))}
      </CardGrid>
    </section>
  )
}

/**
 * Desktop top songs: every song in columns filled top to bottom (two, three on wide screens, like
 * the home song shelves), so the ranks read down one column and then the next. A row plays all
 * top songs from that song.
 */
function TopSongsGrid({ tracks }: { tracks: Track[] }) {
  const play = useCallback((index: number) => usePlayer.getState().playTracks(tracks, index), [tracks])
  const rows = {
    '--rows-2': Math.ceil(tracks.length / 2),
    '--rows-3': Math.ceil(tracks.length / 3),
  } as CSSProperties
  return (
    <ul
      className="grid grid-flow-col grid-cols-2 grid-rows-[repeat(var(--rows-2),auto)] gap-x-5 xl:grid-cols-3 xl:grid-rows-[repeat(var(--rows-3),auto)]"
      style={rows}
    >
      {tracks.map((track, index) => (
        <li key={track.id} className="min-w-0">
          <SongRow
            track={track}
            index={index}
            onPlay={play}
            rank={index + 1}
            subtitle={[track.album, track.year > 0 ? String(track.year) : ''].filter(Boolean).join(' · ')}
            star
          />
        </li>
      ))}
    </ul>
  )
}

function TopSongsGridSkeleton() {
  return (
    <div aria-hidden className="mt-2">
      <Skeleton className="mb-4 h-6 w-36" />
      <div className="grid grid-cols-2 gap-x-5 xl:grid-cols-3">
        {Array.from({ length: 3 }, (_, c) => (
          <div key={c} className={cn(c === 2 && 'hidden xl:block')}>
            {Array.from({ length: 5 }, (_, r) => (
              <div key={r} className={cn('flex h-14 items-center gap-3', r === 4 && 'xl:hidden')}>
                <Skeleton className="h-3 w-5" />
                <Skeleton className="size-11 rounded-md" />
                <div className="flex flex-1 flex-col gap-1.5">
                  <Skeleton className="h-3.5 w-2/5" />
                  <Skeleton className="h-3 w-1/4" />
                </div>
              </div>
            ))}
          </div>
        ))}
      </div>
    </div>
  )
}
