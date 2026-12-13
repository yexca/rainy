import { useQuery } from '@tanstack/react-query'
import { CalendarDays, ChevronDown, Disc3, ListOrdered, Podcast } from 'lucide-react'
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Navigate, useLocation, useMatch, useParams } from 'react-router'

import { ArtistLinks } from '@/components/artist-links'
import { DiscFace } from '@/components/disc-face'
import { Page } from '@/components/page'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { usePlayer } from '@/features/player/store'
import type { AlbumDetail, Track } from '@/lib/api/types'
import { formatDurationLong } from '@/lib/format'
import { currentLocale, resolveLocale } from '@/lib/i18n'
import { albumPath } from '@/lib/paths'

import { AlbumCard } from '../components/album-card'
import { AlbumActionsMenu } from '../components/collection-actions'
import { ArtworkBackdrop, CollectionHero, CollectionHeroSkeleton } from '../components/collection-hero'
import { DetailNavBar } from '../components/detail-nav-bar'
import { HorizontalShelf } from '../components/horizontal-shelf'
import { PlayShuffleButtons } from '../components/play-shuffle-buttons'
import { EpisodeProgressMark, ProgramPlayButton } from '../components/program-episodes'
import { QueryError } from '../components/query-error'
import { StarButton } from '../components/star-button'
import { TrackList, TrackListSkeleton, type TrackSection } from '../components/track-list'
import { formatGenres, formatQuality, formatReleaseDate, totalDuration } from '../lib/format'
import { useEpisodePositions } from '../lib/programs'
import { albumListQuery, albumQuery } from '../lib/queries'
import { useAlbumLayout, type AlbumLayout } from '../lib/album-layout'
import { dateKey, dateSpan, hasEpisodeDates, offersTimeline, timelineOrder, trackDate, type TrackDate } from '../lib/timeline'
import { useCoverTheme } from '../lib/use-cover-theme'

const NO_TRACKS: Track[] = []

export default function AlbumPage() {
  const { t } = useTranslation('library')
  const { id = '' } = useParams()
  const query = useQuery(albumQuery(id))
  const album = query.data
  const [titleEl, setTitleEl] = useState<HTMLHeadingElement | null>(null)
  const coverTheme = useCoverTheme(album?.coverArt, query.isPending)
  const { search, hash } = useLocation()
  const asProgram = useMatch('/radio/programs/:id') !== null

  // A program show lives under Radio and other albums under Albums, whichever route a link took.
  if (album && album.program !== asProgram) {
    return <Navigate to={albumPath(album) + search + hash} replace />
  }

  return (
    // In immersive mode the whole app takes on the album's colours.
    <Page {...coverTheme}>
      <div className="relative isolate">
        {album ? <ArtworkBackdrop key={album.coverArt} coverArt={album.coverArt} phoneHeight="34rem" className="bleed-x h-[26rem]" /> : null}
        <DetailNavBar title={album?.name ?? ''} watch={titleEl} parent={asProgram ? '/radio' : '/albums'} />
        {query.isPending ? (
          <>
            <CollectionHeroSkeleton />
            <TrackListSkeleton rows={10} art={false} />
          </>
        ) : query.isError ? (
          <QueryError
            error={query.error}
            onRetry={() => void query.refetch()}
            retrying={query.isFetching}
            notFound={
              asProgram
                ? { icon: Podcast, title: t('programs.notFound'), backTo: '/radio', backLabel: t('programs.backToRadio') }
                : { icon: Disc3, title: t('album.notFound'), backTo: '/albums', backLabel: t('album.backToAlbums') }
            }
          />
        ) : (
          <AlbumContent album={query.data} titleRef={setTitleEl} />
        )}
      </div>
    </Page>
  )
}

function AlbumContent({
  album,
  titleRef,
}: {
  album: AlbumDetail
  titleRef: (el: HTMLHeadingElement | null) => void
}) {
  const { t, i18n } = useTranslation('library')
  const multiDisc = album.discs.length > 1 || album.discCount > 1
  // A program show plays in order and resumes episodes where the listener stopped.
  const { positions, loading: positionsLoading } = useEpisodePositions(album.program ? album.tracks : NO_TRACKS)
  const progressOf = useCallback(
    (track: Track) => <EpisodeProgressMark track={track} positionMs={positions.get(track.id)} />,
    [positions],
  )

  // Episodes and uploads that each carry their own date read better by date than by number: a
  // program show always (once its episodes have dates), another album when the listener picks it.
  const offered = useMemo(() => !album.program && offersTimeline(album.tracks), [album.program, album.tracks])
  const [layout, setLayout] = useAlbumLayout(album.id)
  const timeline = album.program ? hasEpisodeDates(album.tracks) : offered && layout === 'timeline'
  // The timeline lists (and plays) the songs by date, so each year heads one section.
  const tracks = useMemo(() => (timeline ? timelineOrder(album.tracks) : album.tracks), [timeline, album.tracks])
  const span = useMemo(() => (timeline ? dateSpan(tracks) : null), [timeline, tracks])
  const multiYear = !!span && span.first.year !== span.last.year
  const yearSectionOf = useCallback((track: Track): TrackSection => {
    const year = trackDate(track)?.year ?? 0
    return { key: String(year), label: year > 0 ? String(year) : t('album.undated') }
  }, [t])
  const language = i18n.resolvedLanguage ?? i18n.language
  const monthFormat = useMemo(
    () => new Intl.DateTimeFormat(resolveLocale(language), { month: 'short', timeZone: 'UTC' }),
    [language],
  )
  // A song without a month shows a dash rather than its track number, so the column holds dates only.
  const dateOf = useCallback((track: Track) => {
    const date = trackDate(track)
    return date && date.month > 0 ? <DateMark date={date} monthFormat={monthFormat} /> : '–'
  }, [monthFormat])

  const discArt = useMemo(() => new Map(album.discArt.map((d) => [d.disc, d.coverArt])), [album.discArt])
  const sectionOf = useCallback(
    (track: Track): TrackSection => {
      const disc = track.discNumber || 1
      const art = discArt.get(disc)
      return {
        key: String(disc),
        label: (
          <span className="flex items-center gap-2">
            {art ? (
              <SectionDisc albumId={album.id} disc={disc} art={art} />
            ) : (
              <Disc3 className="size-4" strokeWidth={1.75} aria-hidden />
            )}
            {t('album.disc', { number: disc })}
            {track.discSubtitle ? <span className="font-normal">· {track.discSubtitle}</span> : null}
          </span>
        ),
      }
    },
    [t, discArt, album.id],
  )
  // The disc in the player, when it is one of this album's and has a picture: it turns in the hero.
  const playingDisc = usePlayingDisc(album.id)
  const playingArt = playingDisc ? discArt.get(playingDisc.disc) : undefined
  const discState = playingArt ? playingDisc?.state : undefined

  const years = multiYear ? `${span.first.year}–${span.last.year}` : album.year > 0 ? String(album.year) : ''
  const meta = [formatGenres(album.genre), years].filter(Boolean).join(' · ')
  const quality = useMemo(() => formatQuality(tracks), [tracks])
  const summary = t('songsAndDuration', {
    songs: album.program
      ? t('programs.episodes', { count: album.tracks.length })
      : t('common:count.songs', { count: album.tracks.length }),
    duration: formatDurationLong(album.duration || totalDuration(album.tracks)),
  })

  return (
    <>
      <CollectionHero
        // Without a cover the album shows its disc (the one playing, if it has a picture); otherwise
        // that disc slides out from behind the cover.
        coverArt={album.coverIsDisc ? (playingArt ?? album.coverArt) : album.coverArt}
        shape={album.coverIsDisc ? 'circle' : 'square'}
        disc={album.coverIsDisc ? undefined : (playingArt ?? album.discArt[0]?.coverArt)}
        discState={discState}
        kind={album.program ? t('programs.kind') : album.compilation ? t('album.compilation') : t('album.kind')}
        title={album.name}
        titleRef={titleRef}
        byline={<ArtistLinks display={album.artist} artists={album.artists} fallbackId={album.artistId} className="hover:underline" />}
        meta={<span className="uppercase md:normal-case">{meta}</span>}
        playButtons={(layout) =>
          album.program ? (
            <ProgramPlayButton tracks={tracks} positions={positions} loading={positionsLoading} layout={layout} />
          ) : (
          <PlayShuffleButtons
            layout={layout}
            disabled={tracks.length === 0}
            onPlay={() => usePlayer.getState().playTracks(tracks, undefined, { shuffle: false })}
            onShuffle={() => usePlayer.getState().playTracks(tracks, undefined, { shuffle: true })}
          />
          )
        }
        leading={<StarButton type="album" item={album} />}
        trailing={<AlbumActionsMenu album={album} className="md:size-9" />}
      />

      {offered ? (
        // The list's heading: what the album holds, and the order its songs are in.
        <div className="mb-1 flex items-center justify-between gap-3 md:px-2">
          <p className="min-w-0 truncate text-[13px] text-muted-foreground">{summary}</p>
          <LayoutMenu value={layout} onChange={setLayout} />
        </div>
      ) : null}

      <TrackList
        tracks={tracks}
        variant="album"
        albumArtist={album.artist}
        sectionOf={timeline ? (multiYear ? yearSectionOf : undefined) : multiDisc ? sectionOf : undefined}
        progressOf={album.program ? progressOf : undefined}
        numberOf={timeline ? dateOf : undefined}
      />

      <AlbumFooter album={album} summary={summary} quality={quality} span={span} />
      <MoreByArtist album={album} />
    </>
  )
}

const LAYOUT_ICON = { album: ListOrdered, timeline: CalendarDays } as const

/**
 * A small "Album ▾" chip over the songs that picks their order. Its `after:` box stretches the
 * touch target to 44px on phones.
 */
function LayoutMenu({ value, onChange }: { value: AlbumLayout; onChange: (layout: AlbumLayout) => void }) {
  const { t } = useTranslation('library')
  const label = (layout: AlbumLayout) => t(layout === 'timeline' ? 'album.layoutTimeline' : 'album.layoutAlbum')
  const Icon = LAYOUT_ICON[value]
  return (
    <DropdownMenu>
      <DropdownMenuTrigger className="relative inline-flex h-8 shrink-0 items-center gap-1.5 rounded-full bg-muted px-3 text-[13px] font-medium whitespace-nowrap transition-colors outline-none after:absolute after:inset-x-0 after:-inset-y-1.5 after:content-[''] hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50 data-[state=open]:bg-accent md:after:hidden">
        <Icon className="size-4 text-muted-foreground" strokeWidth={1.75} aria-hidden />
        <span>
          <span className="sr-only">{t('album.layoutWithColon')}</span>
          {label(value)}
        </span>
        <ChevronDown className="size-3.5 text-muted-foreground" aria-hidden />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="min-w-44 rounded-xl">
        <DropdownMenuLabel className="text-xs text-muted-foreground">{t('album.layout')}</DropdownMenuLabel>
        <DropdownMenuRadioGroup value={value} onValueChange={(v) => onChange(v === 'timeline' ? 'timeline' : 'album')}>
          {(['album', 'timeline'] as const).map((layout) => {
            const ItemIcon = LAYOUT_ICON[layout]
            return (
              <DropdownMenuRadioItem key={layout} value={layout} className="h-10 md:h-8">
                <ItemIcon className="text-muted-foreground" strokeWidth={1.75} aria-hidden />
                {label(layout)}
              </DropdownMenuRadioItem>
            )
          })}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

/** A song's month and day in place of its track number; the year heads its section. */
function DateMark({ date, monthFormat }: { date: TrackDate; monthFormat: Intl.DateTimeFormat }) {
  const key = dateKey(date)
  return (
    <time
      dateTime={key}
      title={formatReleaseDate(key, currentLocale())}
      className="flex flex-col items-center leading-none whitespace-nowrap"
    >
      <span className="text-[10px] font-medium uppercase">{monthFormat.format(new Date(Date.UTC(date.year, date.month - 1, 1)))}</span>
      {date.day > 0 ? <span className="mt-0.5 text-[15px] md:text-[13px]">{date.day}</span> : null}
    </time>
  )
}

/**
 * `October 22, 2016 – January 29, 2023`: the first and last dates of a timeline. (Not
 * `Intl.DateTimeFormat#formatRange`, which some browsers turn numeric for Chinese and Japanese.)
 */
function formatSpan({ first, last }: { first: TrackDate; last: TrackDate }): string {
  const locale = currentLocale()
  const a = formatReleaseDate(dateKey(first), locale)
  const b = formatReleaseDate(dateKey(last), locale)
  return a === b ? a : `${a} – ${b}`
}

function AlbumFooter({
  album,
  summary,
  quality,
  span,
}: {
  album: AlbumDetail
  /** "12 songs, 48 minutes". */
  summary: string
  quality: string
  /** Timeline layout: the songs' first and last dates replace the release date and the ℗ line. */
  span: { first: TrackDate; last: TrackDate } | null
}) {
  const released = span
    ? formatSpan(span)
    : album.releaseDate
    ? formatReleaseDate(album.releaseDate, currentLocale())
    : album.year > 0
      ? String(album.year)
      : ''
  return (
    <footer className="mt-6 space-y-0.5 text-[13px] text-muted-foreground md:px-2">
      {released ? <p>{released}</p> : null}
      <p>{summary}</p>
      {quality ? <p>{quality}</p> : null}
      {!span && album.year > 0 && album.artist ? (
        <p className="pt-2 text-xs">
          ℗ {album.year} {album.artist}
        </p>
      ) : null}
    </footer>
  )
}

function MoreByArtist({ album }: { album: AlbumDetail }) {
  const { t } = useTranslation('library')
  const more = useQuery({
    ...albumListQuery({ artistId: album.artistId, sort: 'year', order: 'desc', limit: 16 }),
    enabled: !!album.artistId,
  })
  const others = (more.data?.items ?? []).filter((a) => a.id !== album.id)
  if (others.length === 0) return null
  return (
    <HorizontalShelf
      // The shelf lists the first album artist's albums, so it names only that artist.
      title={t('album.moreBy', { artist: album.artists[0]?.name || album.artist })}
      to={`/artists/${album.artistId}`}
      className="mt-12 md:mt-14"
    >
      {others.map((other) => (
        <AlbumCard key={other.id} album={other} subtitle="year" />
      ))}
    </HorizontalShelf>
  )
}

/**
 * The disc of this album in the player, and whether it is playing or paused; `null` while the
 * player has another album's song (or a radio station) or nothing.
 */
function usePlayingDisc(albumId: string): { disc: number; state: 'playing' | 'paused' } | null {
  const disc = usePlayer((s) => {
    const track = s.index >= 0 ? s.queue[s.index] : undefined
    return track && !track.isRadio && track.albumId === albumId ? track.discNumber || 1 : 0
  })
  const playing = usePlayer((s) => s.isPlaying)
  return disc ? { disc, state: playing ? 'playing' : 'paused' } : null
}

/** A disc's picture in its section heading, turning while that disc plays. */
function SectionDisc({ albumId, disc, art }: { albumId: string; disc: number; art: string }) {
  const playing = usePlayingDisc(albumId)
  const inPlayer = playing?.disc === disc
  return (
    <DiscFace
      key={inPlayer ? 'in-player' : 'idle'}
      coverArt={art}
      size={28}
      spinning={inPlayer && playing.state === 'playing'}
      className="-my-1 size-7 ring-1 ring-black/5 dark:ring-white/10"
    />
  )
}
